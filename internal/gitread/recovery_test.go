package gitread

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingPromisorBlobNeverInvokesRemoteAndCanRetry(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file.txt", "base payload\n")
	g("add", ".")
	g("commit", "-m", "initial")
	head, blob := g("rev-parse", "HEAD"), g("rev-parse", "HEAD:file.txt")
	// Fake transport only records a call and exits; no network operation exists.
	bin := t.TempDir()
	marker := filepath.Join(bin, "called")
	helper := filepath.Join(bin, "git-remote-xggitprobe")
	script := "#!/bin/sh\nprintf called > '" + strings.ReplaceAll(marker, "'", "'\\''") + "'\nexit 1\n"
	if err := os.WriteFile(helper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	g("config", "core.repositoryformatversion", "1")
	g("config", "extensions.partialClone", "origin")
	g("config", "remote.origin.promisor", "true")
	g("config", "remote.origin.url", "xggitprobe::unused")
	g("config", "protocol.xggitprobe.allow", "always")
	object := filepath.Join(d, ".git", "objects", blob[:2], blob[2:])
	data, err := os.ReadFile(object)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	// Positive control proves this fixture really requests a lazy fetch without our boundary.
	control := exec.Command("git", "-C", d, "cat-file", "blob", blob)
	control.Env = os.Environ()
	_ = control.Run()
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("positive control did not reach fake transport", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	baseline := map[string][32]byte{}
	for _, name := range []string{"HEAD", "index", "config"} {
		b, _ := os.ReadFile(filepath.Join(d, ".git", name))
		baseline[name] = sha256.Sum256(b)
	}
	if _, err := r.Blob(context.Background(), head, "file.txt", MaxBlob); !errors.Is(err, ErrObjectUnavailable) {
		t.Fatalf("missing blob not explicit: %v", err)
	}
	if _, err := r.Grep(context.Background(), head, "payload"); err == nil {
		t.Fatal("missing blob reported as empty search")
	}
	if _, err := r.Blame(context.Background(), head, "file.txt"); err == nil {
		t.Fatal("missing blame object accepted")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("read invoked remote helper", err)
	}
	if err := os.WriteFile(object, data, 0444); err != nil {
		t.Fatal(err)
	}
	body, err := r.Blob(context.Background(), head, "file.txt", MaxBlob)
	if err != nil || string(body) != "base payload\n" {
		t.Fatal("retry failed", string(body), err)
	}
	for name, before := range baseline {
		b, _ := os.ReadFile(filepath.Join(d, ".git", name))
		if sha256.Sum256(b) != before {
			t.Fatal("read changed", name)
		}
	}
}
func TestShallowBoundaryAndMissingParentAreDifferent(t *testing.T) {
	source, g := fixture(t)
	write(t, source, "file", "one\n")
	g("add", ".")
	g("commit", "-m", "one")
	one := g("rev-parse", "HEAD")
	write(t, source, "file", "two\n")
	g("add", ".")
	g("commit", "-m", "two")
	two := g("rev-parse", "HEAD")
	clone := filepath.Join(t.TempDir(), "shallow")
	cmd := exec.Command("git", "clone", "--depth=1", "--no-local", "file://"+source, clone)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	r, err := Open(context.Background(), clone)
	if err != nil || !r.Shallow {
		t.Fatal(r, err)
	}
	cs, err := r.History(context.Background(), Query{Tips: []string{r.Head}})
	if err != nil || len(cs) != 1 || !cs[0].Shallow {
		t.Fatal(cs, err)
	}
	idx, err := r.HistoryIndex(context.Background(), Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	cs, _, err = idx.Read(context.Background(), 0, 200)
	if err != nil || len(cs) != 1 || !cs[0].Shallow {
		t.Fatal(cs, err)
	}
	// Missing ancestry in a full repository must fail, never masquerade as shallow.
	full, err := Open(context.Background(), source)
	if err != nil || full.Shallow {
		t.Fatal(full, err)
	}
	object := filepath.Join(source, ".git", "objects", one[:2], one[2:])
	data, err := os.ReadFile(object)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	if _, err := full.HistoryIndex(context.Background(), Query{Tips: []string{two}}); !errors.Is(err, ErrObjectUnavailable) {
		t.Fatalf("missing parent not explicit: %v", err)
	}
	if err := os.WriteFile(object, data, 0444); err != nil {
		t.Fatal(err)
	}
	idx, err = full.HistoryIndex(context.Background(), Query{Tips: []string{two}})
	if err != nil || idx.Len() != 2 {
		t.Fatal("ancestry retry failed", idx, err)
	}
}
