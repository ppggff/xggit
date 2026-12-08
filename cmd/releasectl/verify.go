package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func verify(args []string) error {
	f := flag.NewFlagSet("verify", flag.ContinueOnError)
	dir := f.String("dir", "", "directory containing the four release files")
	pub := f.String("public-key", "", "base64 Ed25519 public key")
	version := f.String("version", "", "expected release version")
	target := f.String("target", "darwin-arm64", "expected release target")
	if err := f.Parse(args); err != nil {
		return err
	}
	key, err := base64.StdEncoding.DecodeString(*pub)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid Ed25519 public key")
	}
	if *dir == "" || *version == "" || strings.ContainsAny(*version, "/\\") || (*target != "darwin-arm64" && *target != "darwin-amd64") {
		return fmt.Errorf("expected --dir, --version and a supported --target")
	}
	data, err := os.ReadFile(filepath.Join(*dir, "update-"+*target+".json"))
	if err != nil {
		return err
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	if m.Version != *version {
		return fmt.Errorf("manifest version %q does not match %q", m.Version, *version)
	}
	base := "xggit-" + *version + "-" + *target
	archive, zip := base+".tar.gz", base+".zip"
	digest, size, err := hashFile(filepath.Join(*dir, archive))
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil || size != m.Size || !ed25519.Verify(ed25519.PublicKey(key), digest, signature) {
		return fmt.Errorf("update archive size or signature mismatch")
	}
	zipDigest, _, err := hashFile(filepath.Join(*dir, zip))
	if err != nil {
		return err
	}
	sums, err := os.ReadFile(filepath.Join(*dir, "SHA256SUMS"))
	if err != nil {
		return err
	}
	if string(sums) != fmt.Sprintf("%x  %s\n%x  %s\n", digest, archive, zipDigest, zip) {
		return fmt.Errorf("release checksums do not match the archives")
	}
	fmt.Printf("Verified update signature and both archive checksums for %s %s\n", *version, *target)
	return nil
}

func hashFile(path string) ([]byte, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, f)
	return hash.Sum(nil), size, err
}
