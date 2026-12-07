package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateKeysAreExclusiveAndRestrictive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.key")
	if err := keygen([]string{"--out", path}); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	before, _ := os.ReadFile(path)
	if err := keygen([]string{"--out", path}); err == nil {
		t.Fatal("key overwritten")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("key changed")
	}
	pubRaw, _ := os.ReadFile(path + ".pub")
	pub, err := base64.StdEncoding.DecodeString(string(pubRaw[:len(pubRaw)-1]))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatal(err)
	}
}
func TestArchiveLayoutDigestAndExternalLinks(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "xggit.app")
	os.MkdirAll(filepath.Join(app, "Contents/MacOS"), 0700)
	os.WriteFile(filepath.Join(app, "Contents/MacOS/xggit"), []byte("executable"), 0755)
	out := filepath.Join(root, "release.tar.gz")
	digest, size, err := archiveBundle(app, out)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	sum := sha256.Sum256(data)
	if string(digest) != string(sum[:]) || int64(len(data)) != size {
		t.Fatal("digest mismatch")
	}
	f, _ := os.Open(out)
	defer f.Close()
	gz, _ := gzip.NewReader(f)
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Name == "xggit.app/Contents/MacOS/xggit" {
			found = true
			if h.Mode&0111 == 0 {
				t.Fatal("lost executable permission")
			}
		}
	}
	if !found {
		t.Fatal("bundle missing from archive")
	}
	outside := filepath.Join(root, "outside")
	os.WriteFile(outside, []byte("no"), 0600)
	os.Symlink(outside, filepath.Join(app, "external"))
	if _, _, err = archiveBundle(app, filepath.Join(root, "bad.tar.gz")); err == nil {
		t.Fatal("external symlink archived")
	}
}
