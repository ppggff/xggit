// releasectl creates private signing keys and public macOS update artifacts.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"xggit/internal/selfupdate"
)

type manifest struct {
	Version   string `json:"version"`
	Notes     string `json:"notes,omitempty"`
	Date      string `json:"date"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: releasectl keygen|pack|pack-local|verify [flags]")
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1:])
	case "pack":
		return pack(args[1:])
	case "pack-local":
		return packLocal(args[1:])
	case "verify":
		return verify(args[1:])
	default:
		return fmt.Errorf("unknown release command")
	}
}
func keygen(args []string) error {
	f := flag.NewFlagSet("keygen", flag.ContinueOnError)
	out := f.String("out", "", "private key path (will not overwrite)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("--out is required")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(*out), 0700); err != nil {
		return err
	}
	if err = writeExclusive(*out, []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0600); err != nil {
		return err
	}
	if err = writeExclusive(*out+".pub", []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0644); err != nil {
		return err
	}
	fmt.Println("Public key:", *out+".pub")
	return nil
}
func writeExclusive(path string, data []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	ce := f.Close()
	if err == nil {
		err = ce
	}
	return err
}
func pack(args []string) error {
	f := flag.NewFlagSet("pack", flag.ContinueOnError)
	app := f.String("app", "build/xggit.app", "signed macOS app")
	key := f.String("key", "", "private signing key file")
	base := f.String("base-url", "", "public artifact directory URL")
	out := f.String("out", "", "new release output directory")
	notes := f.String("notes", "", "release notes file")
	loopback := f.Bool("allow-loopback", false, "allow a loopback HTTP source for isolated testing")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *key == "" || *out == "" || *base == "" {
		return fmt.Errorf("--key, --out and --base-url are required")
	}
	u, err := url.Parse(*base)
	if err != nil {
		return err
	}
	local := u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")
	if u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && !(*loopback && local) {
		return fmt.Errorf("artifact base URL must use HTTPS")
	}
	raw, err := os.ReadFile(*key)
	if err != nil {
		return err
	}
	private, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(private) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid Ed25519 private key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	bundle, err := selfupdate.ReadBundle(ctx, *app)
	if err != nil {
		return err
	}
	if bundle.PublicKey != base64.StdEncoding.EncodeToString(ed25519.PrivateKey(private).Public().(ed25519.PublicKey)) {
		return fmt.Errorf("release key does not match the application's embedded update key")
	}
	if err = selfupdate.VerifyDistributionBundle(ctx, *app, bundle); err != nil {
		return err
	}
	if err = os.Mkdir(*out, 0700); err != nil {
		return err
	} // never overwrite a release
	archiveName := "xggit-" + bundle.Version + "-" + bundle.Target + ".tar.gz"
	archive := filepath.Join(*out, archiveName)
	digest, size, err := archiveBundle(*app, archive)
	if err != nil {
		return err
	}
	text := ""
	if *notes != "" {
		data, e := os.ReadFile(*notes)
		if e != nil {
			return e
		}
		if len(data) > 128<<10 {
			return fmt.Errorf("release notes too large")
		}
		text = string(data)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + archiveName
	m := manifest{bundle.Version, text, time.Now().UTC().Format(time.RFC3339), u.String(), size, base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(private), digest))}
	data, _ := json.MarshalIndent(m, "", "  ")
	if err = writeExclusive(filepath.Join(*out, "update-"+bundle.Target+".json"), append(data, '\n'), 0644); err != nil {
		return err
	}
	zip := filepath.Join(*out, "xggit-"+bundle.Version+"-"+bundle.Target+".zip")
	if outBytes, e := exec.CommandContext(ctx, "/usr/bin/ditto", "-c", "-k", "--sequesterRsrc", "--keepParent", *app, zip).CombinedOutput(); e != nil {
		return fmt.Errorf("creating installation ZIP: %w: %s", e, outBytes)
	}
	zipFile, err := os.Open(zip)
	if err != nil {
		return err
	}
	zipHash := sha256.New()
	_, hashErr := io.Copy(zipHash, zipFile)
	zipFile.Close()
	if hashErr != nil {
		return hashErr
	}
	if err = writeExclusive(filepath.Join(*out, "SHA256SUMS"), []byte(hex.EncodeToString(digest)+"  "+archiveName+"\n"+hex.EncodeToString(zipHash.Sum(nil))+"  "+filepath.Base(zip)+"\n"), 0644); err != nil {
		return err
	}
	fmt.Println("Release artifacts:", *out)
	return nil
}
func archiveBundle(app, out string) ([]byte, int64, error) {
	app, err := filepath.Abs(app)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return nil, 0, err
	}
	hash := sha256.New()
	gz := gzip.NewWriter(io.MultiWriter(f, hash))
	tw := tar.NewWriter(gz)
	err = filepath.WalkDir(app, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(app, resolved)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("release contains an external symlink")
			}
		}
		if !info.Mode().IsRegular() && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("unsupported release entry")
		}
		h, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(filepath.Dir(app), path)
		h.Name = filepath.ToSlash(rel)
		if err = tw.WriteHeader(h); err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			in, err := os.Open(path)
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, in)
			ce := in.Close()
			if err == nil {
				err = ce
			}
			return err
		}
		return nil
	})
	if e := tw.Close(); err == nil {
		err = e
	}
	if e := gz.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return nil, 0, err
	}
	info, err := os.Stat(out)
	if err != nil {
		return nil, 0, err
	}
	if info.Size() > 1<<30 {
		return nil, 0, fmt.Errorf("update archive exceeds limit")
	}
	return hash.Sum(nil), info.Size(), nil
}
