// Package avatar finds author pictures. Reads and downloads run in the
// background; the owner thread only sees finished images.
package avatar

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/durablefile"
	"xggit/internal/rowset"
)

const (
	None     = "none"
	Letters  = "letters"
	Local    = "local"
	Gravatar = "gravatar"
	Platform = "platform"

	maxBytes    = 1 << 20
	maxSide     = 4096
	shownSide   = 64
	maxPeople   = 2000
	missingLife = 7 * 24 * time.Hour
	foundLife   = 30 * 24 * time.Hour

	// RetryAfter spaces out lookups that failed for another reason than a
	// missing picture.
	RetryAfter = 5 * time.Minute

	// unassigned can never belong to an account (RFC 2606), so its picture is
	// the one GitHub shows for every unknown address.
	unassigned = "nobody@example.invalid"
)

var errMissing = errors.New("no picture")

func Sources() []string { return []string{None, Letters, Local, Gravatar, Platform} }

// Config selects one source. A change discards what the previous one loaded.
type Config struct{ Source, Directory, CacheDirectory string }

// Person is one author. Host is the hosting site of the open repository.
type Person struct{ Email, Host string }

// Loader belongs to the owner thread; post returns finished work to it.
type Loader struct {
	config  Config
	post    func(func())
	client  *http.Client
	ctx     context.Context
	cancel  context.CancelFunc
	images  map[string]map[string]ui.ImageSource
	asked   map[Person]time.Time
	workers chan struct{}
}

func New(post func(func())) *Loader {
	l := &Loader{post: post, workers: make(chan struct{}, 4)}
	l.client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		// Another site would learn the address from the Referer header.
		if r.URL.Scheme != "https" || r.URL.Host != via[0].URL.Host || len(via) > 4 {
			return errors.New("unexpected redirect")
		}
		return nil
	}}
	l.reset(Config{})
	return l
}

func (l *Loader) reset(config Config) {
	if l.cancel != nil {
		l.cancel()
	}
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.config, l.images, l.asked = config, map[string]map[string]ui.ImageSource{}, map[Person]time.Time{}
}

func (l *Loader) Close() { l.cancel() }

func (l *Loader) Configure(config Config) {
	if config != l.config {
		l.reset(config)
	}
}

func normalize(p Person, source string) Person {
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	if source != Platform {
		p.Host = ""
	}
	return p
}

// Images returns a read-only index keyed by lower-case email.
func (l *Loader) Images(host string) rowset.Lookup[ui.ImageSource] {
	return rowset.Published(l.images[normalize(Person{Host: host}, l.config.Source).Host])
}

// Request starts one lookup for a person until the source changes. A failed one
// may start again after RetryAfter.
func (l *Loader) Request(p Person) {
	config := l.config
	p = normalize(p, config.Source)
	if !strings.Contains(p.Email, "@") || !loadable(config, p) {
		return
	}
	if retry, ok := l.asked[p]; ok && (retry.IsZero() || time.Now().Before(retry)) || !ok && len(l.asked) >= maxPeople {
		return
	}
	l.asked[p] = time.Time{}
	ctx, client, workers, post := l.ctx, l.client, l.workers, l.post
	go func() {
		select {
		case workers <- struct{}{}:
			defer func() { <-workers }()
		case <-ctx.Done():
			return
		}
		_, picture, err := load(ctx, client, config, p)
		if errors.Is(err, errMissing) || ctx.Err() != nil {
			return
		}
		post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				l.asked[p] = time.Now().Add(RetryAfter)
				return
			}
			next := maps.Clone(l.images[p.Host])
			if next == nil {
				next = map[string]ui.ImageSource{}
			}
			next[p.Email] = picture
			l.images[p.Host] = next
		})
	}()
}

func loadable(config Config, p Person) bool {
	switch config.Source {
	case Local:
		return filepath.IsAbs(config.Directory)
	case Gravatar:
		return true
	case Platform:
		return supportedHost(p.Host)
	}
	return false
}

func decode(data []byte) (ui.ImageSource, error) {
	info, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if info.Width <= 0 || info.Height <= 0 || info.Width > maxSide || info.Height > maxSide {
		return nil, errors.New("unsupported picture size")
	}
	return ui.DecodeBitmapScaled(data, shownSide)
}

func load(ctx context.Context, client *http.Client, config Config, p Person) ([]byte, ui.ImageSource, error) {
	if config.Source == Local {
		data, err := readLocal(config.Directory, p.Email)
		if err != nil {
			return nil, nil, err
		}
		picture, err := decode(data)
		return data, picture, err
	}
	sum := sha256.Sum256([]byte(config.Source + "\x00" + p.Host + "\x00" + p.Email))
	path := ""
	if config.CacheDirectory != "" {
		path = filepath.Join(config.CacheDirectory, hex.EncodeToString(sum[:]))
		data, err := readCache(path)
		if errors.Is(err, errMissing) {
			return nil, nil, err
		}
		if err == nil {
			if picture, err := decode(data); err == nil {
				return data, picture, nil
			}
		}
	}
	var data []byte
	var err error
	if config.Source == Gravatar {
		data, err = get(ctx, client, gravatarURL(p.Email))
	} else {
		data, err = platform(ctx, client, p)
		if err == nil && p.Host == "github.com" && p.Email != unassigned {
			var blank []byte
			if blank, _, err = load(ctx, client, config, Person{Email: unassigned, Host: p.Host}); err == nil && bytes.Equal(data, blank) {
				data, err = nil, errMissing
			} else if errors.Is(err, errMissing) {
				err = nil
			}
		}
	}
	var picture ui.ImageSource
	if err == nil {
		picture, err = decode(data)
	}
	if err != nil && !errors.Is(err, errMissing) {
		return nil, nil, err
	}
	if path != "" {
		// An empty file records that this person has no picture.
		writeCache(path, data)
	}
	return data, picture, err
}

// writeCache may fail; the picture is then fetched again next time.
func writeCache(path string, data []byte) {
	if durablefile.MkdirAll(filepath.Dir(path)) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = durablefile.Replace(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
}

func readCache(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	life := foundLife
	if info.Size() == 0 {
		life = missingLife
	}
	if time.Since(info.ModTime()) > life {
		return nil, os.ErrNotExist
	}
	if info.Size() == 0 {
		return nil, errMissing
	}
	return os.ReadFile(path)
}

// readLocal looks for a file named after the full address or its first part.
func readLocal(directory, email string) ([]byte, error) {
	user, _, _ := strings.Cut(email, "@")
	for _, name := range []string{email, user} {
		if name == "" || name != filepath.Base(name) || name == "." || name == ".." {
			continue
		}
		for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif"} {
			f, err := os.Open(filepath.Join(directory, name+ext))
			if err != nil {
				continue
			}
			defer f.Close()
			return limited(f)
		}
	}
	return nil, errMissing
}

func limited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err == nil && len(data) > maxBytes {
		return nil, errors.New("picture is too large")
	}
	return data, err
}

func get(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "https" {
		return nil, errors.New("picture address is not https")
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, errMissing
	}
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("picture request failed: " + response.Status)
	}
	return limited(response.Body)
}

func gravatarURL(email string) string {
	sum := sha256.Sum256([]byte(email))
	return "https://www.gravatar.com/avatar/" + hex.EncodeToString(sum[:]) + "?s=64&d=404"
}

func supportedHost(host string) bool {
	return host == "github.com" || host == "gitlab.com" || strings.HasPrefix(host, "gitlab.")
}

func platform(ctx context.Context, client *http.Client, p Person) ([]byte, error) {
	query := url.QueryEscape(p.Email)
	if p.Host == "github.com" {
		return get(ctx, client, "https://avatars.githubusercontent.com/u/e?s=64&email="+query)
	}
	data, err := get(ctx, client, "https://"+p.Host+"/api/v4/avatar?size=64&email="+query)
	if err != nil {
		return nil, err
	}
	var reply struct {
		URL string `json:"avatar_url"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, err
	}
	if reply.URL == "" {
		return nil, errMissing
	}
	return get(ctx, client, reply.URL)
}

// HostOf returns the site name of a Git remote address without credentials,
// port or path.
func HostOf(remote string) string {
	if u, err := url.Parse(remote); err == nil && u.Host != "" {
		return strings.ToLower(u.Hostname())
	}
	host, _, ok := strings.Cut(remote, ":")
	if !ok || strings.ContainsAny(host, `/\`) {
		return ""
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	return strings.ToLower(host)
}
