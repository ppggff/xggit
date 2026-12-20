package gitread

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xggit/internal/diagnostic"
)

func executorWrapper(t *testing.T) (string, string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	real, err = filepath.Abs(real)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "Git with spaces")
	log := filepath.Join(dir, "calls")
	quote := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "'\"'\"'") + "'" }
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + quote(log) + "\nexec " + quote(real) + " \"$@\"\n"
	if err = os.WriteFile(file, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return file, log
}
func TestConfiguredExecutorCoversNormalStreamAndPatchExport(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "a.txt", "first\n")
	g("add", ".")
	g("commit", "-m", "first")
	old := g("rev-parse", "HEAD")
	write(t, d, "a.txt", "second\n")
	g("commit", "-am", "second")
	wrapper, log := executorWrapper(t)
	oldConfig := diagnostic.Default.Config()
	defer diagnostic.Default.Configure(oldConfig)
	cfg := diagnostic.Defaults()
	cfg.Level = "debug"
	cfg.CaptureGit = true
	diagnostic.Default.Configure(cfg)
	info, err := ProbeExecutable(context.Background(), wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if info.Path != wrapper || !strings.HasPrefix(info.Version, "git version ") {
		t.Fatal(info)
	}
	ctx := WithExecutor(context.Background(), info)
	repo, err := Open(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	index, err := repo.HistoryIndex(ctx, Query{Tips: []string{repo.Head}})
	if err != nil {
		t.Fatal(err)
	}
	commits, _, err := index.Read(ctx, 0, 10)
	if err != nil || len(commits) != 2 {
		t.Fatal(commits, err)
	}
	if _, err := repo.Blob(ctx, repo.Head, "a.txt", 4096); err != nil {
		t.Fatal(err)
	}
	patch, err := repo.ComparisonExport(ctx, Comparison{Old: old, New: repo.Head}, true)
	if err != nil || !strings.Contains(string(patch), "+second") {
		t.Fatal(err, string(patch))
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
		for _, flag := range []string{"--no-optional-locks", "--no-lazy-fetch"} {
			if !strings.Contains(call, flag) {
				t.Fatal("missing policy flag", call)
			}
		}
	}
	for _, sub := range []string{" log ", " cat-file ", " diff "} {
		if !strings.Contains(string(calls), sub) {
			t.Fatal("wrapper bypassed", sub, string(calls))
		}
	}
	found := false
	for _, entry := range diagnostic.Default.Snapshot() {
		if entry.Kind == "git" && entry.Detail != nil && entry.Detail.Executable == wrapper {
			found = true
		}
	}
	if !found {
		t.Fatal("configured executable not recorded in detailed diagnostics")
	}
}
func TestGitProbeRejectsMissingReadOnlyCapabilityBeforeOpen(t *testing.T) {
	dir, _ := fixture(t)
	wrapper := filepath.Join(t.TempDir(), "older-git")
	script := `#!/bin/sh
for option; do
    if [ "$option" = "--no-lazy-fetch" ]; then
        echo "unknown option: --no-lazy-fetch" >&2
        exit 129
    fi
done
echo "git version 2.34.1"
`
	if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if !errors.Is(err, ErrGitUnavailable) || !errors.Is(err, ErrGitNoLazyFetch) {
			t.Fatalf("want actionable read-only capability error, got %v", err)
		}
	}
	_, err := ProbeExecutable(t.Context(), wrapper)
	check(err)
	repo, err := Open(WithExecutor(t.Context(), Executor{Path: wrapper}), dir)
	check(err)
	if repo != nil {
		t.Fatal("opened repository without the required guard")
	}
}

func TestExecutorValidationCancellationAndLimits(t *testing.T) {
	for _, value := range []string{"relative/git", "git --help", "/tmp/git\n--exec-path", "\x00"} {
		if _, err := NormalizeExecutable(value); err == nil {
			t.Fatal(value)
		}
	}
	if _, err := ProbeExecutable(context.Background(), filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrGitUnavailable) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "not-git")
	os.WriteFile(bad, []byte("#!/bin/sh\nprintf 'not git\\n'\n"), 0700)
	if _, err := ProbeExecutable(context.Background(), bad); !errors.Is(err, ErrGitUnavailable) {
		t.Fatal(err)
	}
	unsupported := filepath.Join(dir, "unsupported")
	os.WriteFile(unsupported, []byte("#!/bin/sh\nexit 129\n"), 0700)
	if _, err := ProbeExecutable(context.Background(), unsupported); !errors.Is(err, ErrGitUnavailable) {
		t.Fatal(err)
	}
	slow := filepath.Join(dir, "slow")
	os.WriteFile(slow, []byte("#!/bin/sh\nexec /bin/sleep 10\n"), 0700)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := ProbeExecutable(ctx, slow); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	wrapper, _ := executorWrapper(t)
	ctx = WithExecutor(context.Background(), Executor{Executable: wrapper, Path: wrapper})
	if _, err := run(ctx, dir, 1, "--version"); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}

func TestConfiguredWrapperCancellationIncludesChildPipes(t *testing.T) {
	wrapper := filepath.Join(t.TempDir(), "child-wrapper")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\n/bin/sleep 2 &\nwait\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := ProbeExecutable(ctx, wrapper)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("child pipes kept canceled probe alive", time.Since(started))
	}
}
