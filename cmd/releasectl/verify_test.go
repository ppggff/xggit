package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyReleaseFilesDetectsTamperedArtifacts(t *testing.T) {
	dir := t.TempDir()
	const archive = "xggit-0.1.2-darwin-arm64.tar.gz"
	const installer = "xggit-0.1.2-darwin-arm64.zip"
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{12}, ed25519.SeedSize))
	pub := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	update, zip := []byte("signed archive"), []byte("installer")
	digest := sha256.Sum256(update)
	m := manifest{Version: "0.1.2", Size: int64(len(update)), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, digest[:]))}
	manifestBytes, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	write("update-darwin-arm64.json", manifestBytes)
	write(archive, update)
	write(installer, zip)
	write("SHA256SUMS", fmt.Appendf(nil, "%x  %s\n%x  %s\n", digest, archive, sha256.Sum256(zip), installer))
	args := []string{"--dir", dir, "--version", "0.1.2", "--public-key", pub}
	if err := verify(args); err != nil {
		t.Fatal(err)
	}
	write(installer, []byte("different installer"))
	if err := verify(args); err == nil || !strings.Contains(err.Error(), "checksums") {
		t.Fatalf("changed installer accepted: %v", err)
	}
	write(installer, zip)
	write(archive, bytes.Repeat([]byte{'?'}, len(update)))
	if err := verify(args); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("changed signed archive accepted: %v", err)
	}
}
