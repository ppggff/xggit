package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"xggit/internal/selfupdate"
)

func packLocal(args []string) error {
	f := flag.NewFlagSet("pack-local", flag.ContinueOnError)
	app := f.String("app", "build/xggit.app", "signed xggit.app")
	keyPath := f.String("key", "", "private signing key file")
	out := f.String("out", "", "new local release output directory")
	notesPath := f.String("notes", "", "release notes file")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" || *out == "" || filepath.Base(*app) != "xggit.app" || f.NArg() != 0 {
		return fmt.Errorf("--key, --out and a signed xggit.app are required")
	}
	raw, err := os.ReadFile(*keyPath)
	if err != nil {
		return err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid Ed25519 private key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	bundle, err := selfupdate.ReadBundle(ctx, *app)
	if err != nil {
		return err
	}
	if bundle.PublicKey != base64.StdEncoding.EncodeToString(ed25519.PrivateKey(key).Public().(ed25519.PublicKey)) {
		return fmt.Errorf("release key does not match the application's embedded update key")
	}
	if err = selfupdate.VerifyDistributionBundle(ctx, *app, bundle); err != nil {
		return err
	}
	var notes []byte
	if *notesPath != "" {
		notes, err = os.ReadFile(*notesPath)
		if err != nil {
			return err
		}
	}
	if err = os.Mkdir(*out, 0700); err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(*out)
		}
	}()
	release := selfupdate.LocalRelease{Schema: 1, Identity: bundle.Identifier, Target: bundle.Target, Version: bundle.Version, Build: bundle.Build, Notes: string(notes)}
	// Write to a fixed path until the metadata has been validated and signed.
	temp := filepath.Join(*out, "package.zip")
	if output, err := exec.CommandContext(ctx, "/usr/bin/ditto", "-c", "-k", "--sequesterRsrc", "--keepParent", *app, temp).CombinedOutput(); err != nil {
		return fmt.Errorf("creating local update ZIP: %w: %s", err, output)
	}
	digest, size, err := hashFile(temp)
	if err != nil {
		return err
	}
	release.SHA256, release.Size = hex.EncodeToString(digest), size
	manifest, err := selfupdate.SignLocalRelease(release, ed25519.PrivateKey(key))
	if err != nil {
		return err
	}
	if err = os.Rename(temp, filepath.Join(*out, release.ArchiveName())); err != nil {
		return err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err = writeExclusive(filepath.Join(*out, selfupdate.LocalManifestName(release.Target)), append(data, '\n'), 0644); err != nil {
		return err
	}
	published = true
	fmt.Println("Local update artifacts:", *out)
	return nil
}
