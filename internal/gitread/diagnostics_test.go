package gitread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"xggit/internal/diagnostic"
)

func clearDiagnosticFixture(t *testing.T) {
	t.Helper()
	scope, err := diagnostic.Default.CaptureMaintenance("all")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := scope.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	if _, err := lease.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestDiagnosticsBoundedConcurrentAndClearDuringRead(t *testing.T) {
	clearDiagnosticFixture(t)
	late := beginDiagnostic("/private/secret-repo", "log")
	clearDiagnosticFixture(t)
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				done := beginDiagnostic("/private/secret-repo", "log")
				done(nil)
			}
		}()
	}
	wg.Wait()
	late(errors.New("secret contents"))
	entries := Diagnostics()
	if len(entries) != DiagnosticCapacity {
		t.Fatal(len(entries))
	}
	seen := map[uint64]bool{}
	for _, e := range entries {
		if seen[e.ID] || e.Result != "ok" || e.Duration < 0 {
			t.Fatal(e)
		}
		seen[e.ID] = true
	}
	entries[0].Operation = "changed"
	if Diagnostics()[0].Operation == "changed" {
		t.Fatal("snapshot aliases buffer")
	}
	b, _ := json.Marshal(Diagnostics())
	if strings.Contains(string(b), "secret") {
		t.Fatal("private data in logs")
	}
	clearDiagnosticFixture(t)
}
func TestBothGitExecutionPathsAreRecordedWithoutArguments(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "secret-file", "secret content")
	g("add", ".")
	g("commit", "-m", "secret subject")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	clearDiagnosticFixture(t)
	_, _ = run(context.Background(), d, 4096, "rev-parse", "--verify", "secret-ref")
	if _, err = r.HistoryIndex(context.Background(), Query{Tips: []string{r.Head}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = run(ctx, d, 4096, "log", "--grep=secret-search")
	entries := Diagnostics()
	if DiagnosticRepository(d) != entries[0].Repository {
		t.Fatal("current repo token differs from log")
	}
	var failed, stream, canceled bool
	for _, e := range entries {
		failed = failed || e.Operation == "rev-parse" && e.Result == "exit"
		stream = stream || e.Operation == "log" && e.Result == "ok"
		canceled = canceled || e.Result == "canceled"
	}
	if !failed || !stream || !canceled {
		t.Fatal(entries)
	}
	b, _ := json.Marshal(entries)
	for _, private := range []string{d, "secret"} {
		if strings.Contains(string(b), private) {
			t.Fatal("private data retained", private)
		}
	}
}
func TestCapabilitiesAndMissingGit(t *testing.T) {
	d, g := fixture(t)
	r, err := Open(context.Background(), d)
	if err != nil || r.Capabilities.ObjectFormat != "sha1" || !strings.HasPrefix(r.Capabilities.GitVersion, "git version ") || r.Capabilities.PartialClone {
		t.Fatal(r, err)
	}
	if r.EmptyTree != g("hash-object", "-t", "tree", "--stdin") {
		t.Fatal("incorrect SHA-1 empty tree", r.EmptyTree)
	}
	g("config", "remote.origin.promisor", "true")
	r, err = Open(context.Background(), d)
	if err != nil || !r.Capabilities.PartialClone {
		t.Fatal(r, err)
	}
	t.Setenv("PATH", t.TempDir())
	_, err = Open(context.Background(), d)
	if !errors.Is(err, ErrGitUnavailable) {
		t.Fatal(err)
	}
}
func TestSHA256Capabilities(t *testing.T) {
	d := t.TempDir()
	cmd := exec.Command("git", "init", "--object-format=sha256", d)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Skip(fmt.Sprint(err, string(b)))
	}
	r, err := Open(context.Background(), d)
	empty, hashErr := exec.Command("git", "-C", d, "hash-object", "-t", "tree", "--stdin").Output()
	if hashErr != nil || err != nil || r.Capabilities.ObjectFormat != "sha256" || r.EmptyTree != strings.TrimSpace(string(empty)) {
		t.Fatal(r, err)
	}
}

func TestOptionalCapabilitiesFollowIncludesAndNeverBlockOpen(t *testing.T) {
	d, g := fixture(t)
	include := t.TempDir() + "/included.config"
	if err := os.WriteFile(include, []byte("[remote \"origin\"]\n promisor = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	g("config", "include.path", include)
	r, err := Open(context.Background(), d)
	if err != nil || !r.Capabilities.PartialCloneKnown || !r.Capabilities.PartialClone {
		t.Fatal(r, err)
	}
	// A later false overrides the included true for this same remote.
	g("config", "remote.origin.promisor", "false")
	r, err = Open(context.Background(), d)
	if err != nil || !r.Capabilities.PartialCloneKnown || r.Capabilities.PartialClone {
		t.Fatal(r, err)
	}
	// Write only owned fixture config; metadata beyond its cap must not block reading.
	var b strings.Builder
	for i := 0; i < 250; i++ {
		fmt.Fprintf(&b, "[remote \"remote-with-a-long-name-%d\"]\n promisor = true\n", i)
	}
	if err := os.WriteFile(include, []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	r, err = Open(context.Background(), d)
	if err != nil || r.Capabilities.PartialCloneKnown {
		t.Fatal(r, err)
	}
}
