package avatar

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func picture(t *testing.T) []byte { return sized(t, 8) }

func sized(t *testing.T, side int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, side, side))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}}
}

func TestLocalPicturesArriveOnTheOwnerThread(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ann.png"), picture(t), 0600); err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 4)
	l := New(func(f func()) { posted <- f })
	defer l.Close()
	l.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		t.Error("local source used the network")
		return nil, errors.New("offline")
	})
	l.Configure(Config{Source: Local, Directory: dir})
	l.Request(Person{Email: "Ann@Example.com", Host: "github.com"})
	l.Request(Person{Email: "ann@example.com"})
	before := l.Images("")
	(<-posted)()
	if before.Len() != 0 || l.Images("github.com").Get("ann@example.com") == nil {
		t.Fatal("picture was not published as a new map")
	}
	select {
	case <-posted:
		t.Fatal("one person was read twice")
	case <-time.After(50 * time.Millisecond):
	}
	l.Configure(Config{Source: Letters})
	if l.Images("").Len() != 0 {
		t.Fatal("a source change kept old pictures")
	}
}

func TestLettersAndUnknownHostsNeverStartALookup(t *testing.T) {
	l := New(func(func()) {})
	defer l.Close()
	for _, config := range []Config{{Source: None}, {Source: Letters}, {Source: Platform}, {Source: Local, Directory: "relative"}} {
		l.Configure(config)
		l.Request(Person{Email: "a@b.c", Host: "git.example.com"})
		if len(l.asked) != 0 {
			t.Fatal("unexpected lookup", config)
		}
	}
}

func TestNetworkSourcesSendOnlyWhatTheyNeedAndCache(t *testing.T) {
	for _, tc := range []struct{ source, host, want string }{
		{Gravatar, "", "www.gravatar.com"}, {Platform, "github.com", "avatars.githubusercontent.com"},
	} {
		calls := 0
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.RawQuery, "example.invalid") {
				return reply(200, sized(t, 9)), nil
			}
			calls++
			if r.URL.Host != tc.want || r.URL.Scheme != "https" {
				t.Error("unexpected address", r.URL.Host)
			}
			if tc.source == Gravatar && strings.Contains(r.URL.String(), "ann") {
				t.Error("Gravatar received the plain address")
			}
			return reply(200, picture(t)), nil
		})}
		config := Config{Source: tc.source, CacheDirectory: filepath.Join(t.TempDir(), "avatars")}
		for range 2 {
			if _, picture, err := load(context.Background(), client, config, Person{Email: "ann@example.com", Host: tc.host}); err != nil || picture == nil {
				t.Fatal(err)
			}
		}
		if calls != 1 {
			t.Fatal("cache was not used", calls)
		}
	}
}

func TestMissingPictureIsRemembered(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { calls++; return reply(404, nil), nil })}
	config := Config{Source: Gravatar, CacheDirectory: t.TempDir()}
	for range 2 {
		if _, _, err := load(context.Background(), client, config, Person{Email: "a@b.c"}); !errors.Is(err, errMissing) {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatal("missing picture requested again", calls)
	}
	failing := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })}
	fresh := Config{Source: Gravatar, CacheDirectory: t.TempDir()}
	if _, _, err := load(context.Background(), failing, fresh, Person{Email: "a@b.c"}); err == nil || errors.Is(err, errMissing) {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(fresh.CacheDirectory); len(files) != 0 {
		t.Fatal("a network failure was cached")
	}
}

func TestGitHubDefaultPictureCountsAsMissing(t *testing.T) {
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.RawQuery, "known") {
			return reply(200, sized(t, 9)), nil
		}
		return reply(200, picture(t)), nil
	})}
	config := Config{Source: Platform, CacheDirectory: t.TempDir()}
	if _, _, err := load(context.Background(), client, config, Person{Email: "nobody@example.com", Host: "github.com"}); !errors.Is(err, errMissing) {
		t.Fatal("default picture was shown", err)
	}
	if _, picture, err := load(context.Background(), client, config, Person{Email: "known@example.com", Host: "github.com"}); err != nil || picture == nil {
		t.Fatal(err)
	}
}

func TestUnreadableRepliesAreNotCachedAndDamagedCacheIsReplaced(t *testing.T) {
	body := []byte("<html>")
	client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })}
	config, person := Config{Source: Gravatar, CacheDirectory: t.TempDir()}, Person{Email: "a@b.c"}
	if _, _, err := load(context.Background(), client, config, person); err == nil {
		t.Fatal("accepted a page as a picture")
	}
	if files, _ := os.ReadDir(config.CacheDirectory); len(files) != 0 {
		t.Fatal("an unreadable reply was cached")
	}
	body = picture(t)
	for range 2 {
		if _, _, err := load(context.Background(), client, config, person); err != nil {
			t.Fatal(err)
		}
		files, _ := os.ReadDir(config.CacheDirectory)
		if len(files) != 1 {
			t.Fatal("temporary files were left", files)
		}
		if err := os.WriteFile(filepath.Join(config.CacheDirectory, files[0].Name()), body[:20], 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRedirectToAnotherSiteIsRefused(t *testing.T) {
	l := New(func(func()) {})
	defer l.Close()
	l.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "gitlab.example.com" {
			t.Error("followed to", r.URL.Host, r.Referer())
		}
		response := reply(302, nil)
		response.Header.Set("Location", "https://sso.example.net/login")
		return response, nil
	})
	if _, _, err := load(context.Background(), l.client, Config{Source: Platform}, Person{Email: "ann@example.com", Host: "gitlab.example.com"}); err == nil || errors.Is(err, errMissing) {
		t.Fatal(err)
	}
}

func TestFailedLookupStartsAgainOnlyAfterAPause(t *testing.T) {
	posted := make(chan func(), 1)
	l := New(func(f func()) { posted <- f })
	defer l.Close()
	calls := 0
	l.client.Transport = transport(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("offline") })
	l.Configure(Config{Source: Gravatar})
	person := Person{Email: "a@b.c"}
	l.Request(person)
	(<-posted)()
	l.Request(person)
	if retry := l.asked[person]; !retry.After(time.Now()) || calls != 1 {
		t.Fatal("retried at once", retry, calls)
	}
	l.asked[person] = time.Now().Add(-time.Second)
	l.Request(person)
	(<-posted)()
	if calls != 2 {
		t.Fatal("never retried", calls)
	}
}

func TestHostOf(t *testing.T) {
	remote := url.URL{
		Scheme: "https", Host: "GitHub.com:443", Path: "/a/b.git",
		User: url.UserPassword("user", "pw"),
	}
	for in, want := range map[string]string{remote.String(): "github.com", "git@gitlab.example.com:a/b": "gitlab.example.com", "ssh://git@gitlab.com:22/a": "gitlab.com", "/srv/a:b": "", "../x": ""} {
		if got := HostOf(in); got != want {
			t.Fatal(in, got, want)
		}
	}
}
