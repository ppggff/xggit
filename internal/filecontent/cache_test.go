package filecontent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"xggit/internal/detailread"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
)

type payloadResult struct {
	p   payload
	err error
}

func cacheResult(t *testing.T, ch <-chan payloadResult) payloadResult {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("cache result timeout")
		return payloadResult{}
	}
}
func cacheWait(t *testing.T, condition func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for !condition() {
		if time.Now().After(until) {
			t.Fatal("cache state timeout")
		}
		time.Sleep(time.Millisecond)
	}
}
func readCacheAsync(c *Cache, ctx context.Context, key payloadKey, load func(context.Context, *payload) (payload, error, bool)) <-chan payloadResult {
	ch := make(chan payloadResult, 1)
	go func() { p, e := c.read(ctx, key, load); ch <- payloadResult{p, e} }()
	return ch
}
func TestFileCacheSubscribersCancelIndependently(t *testing.T) {
	var c Cache
	t.Cleanup(c.Close)
	key := payloadKey{Path: "same"}
	entered, release := make(chan struct{}), make(chan struct{})
	var loads atomic.Int32
	load := func(ctx context.Context, p *payload) (payload, error, bool) {
		if p != nil {
			return *p, nil, true
		}
		loads.Add(1)
		close(entered)
		select {
		case <-release:
			return payload{Payload: detailread.Payload{Raw: []byte("shared")}}, nil, false
		case <-ctx.Done():
			return payload{}, ctx.Err(), false
		}
	}
	first, cancel := context.WithCancel(context.Background())
	a := readCacheAsync(&c, first, key, load)
	<-entered
	b := readCacheAsync(&c, context.Background(), key, load)
	cacheWait(t, func() bool { return c.Usage().Subscribers == 2 })
	cancel()
	if r := cacheResult(t, a); !errors.Is(r.err, context.Canceled) {
		t.Fatal(r.err)
	}
	if c.Usage().Subscribers != 1 {
		t.Fatal(c.Usage())
	}
	close(release)
	r := cacheResult(t, b)
	if r.err != nil || string(r.p.Raw) != "shared" || loads.Load() != 1 {
		t.Fatal(r, loads.Load())
	}
	r.p.Raw[0] = 'X'
	got, err := c.read(context.Background(), key, load)
	if err != nil || string(got.Raw) != "shared" {
		t.Fatal("mutable result leaked into cache", got, err)
	}
	if s := c.Usage(); s.Hits != 1 || s.Coalesced != 1 || s.Entries != 1 || s.InFlight != 0 {
		t.Fatal(s)
	}
}
func TestFileCacheAllCancelAndFailureRetry(t *testing.T) {
	var c Cache
	t.Cleanup(c.Close)
	started, stopped := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	key := payloadKey{Path: "cancel"}
	ch := readCacheAsync(&c, ctx, key, func(work context.Context, _ *payload) (payload, error, bool) {
		close(started)
		<-work.Done()
		close(stopped)
		return payload{}, work.Err(), false
	})
	<-started
	cancel()
	if r := cacheResult(t, ch); !errors.Is(r.err, context.Canceled) {
		t.Fatal(r.err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("last reader did not cancel worker")
	}
	if s := c.Usage(); s.Entries != 0 || s.InFlight != 0 {
		t.Fatal(s)
	}
	fail := errors.New("read failure")
	if _, err := c.read(context.Background(), key, func(context.Context, *payload) (payload, error, bool) { return payload{}, fail, false }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if c.Usage().Entries != 0 {
		t.Fatal("failed result cached")
	}
	p, err := c.read(context.Background(), key, func(_ context.Context, p *payload) (payload, error, bool) {
		if p != nil {
			t.Error("failed candidate retained")
		}
		return payload{Payload: detailread.Payload{Raw: []byte("retry")}}, nil, false
	})
	if err != nil || string(p.Raw) != "retry" {
		t.Fatal(p, err)
	}
}
func TestFileCacheClearPreventsOldFillAndCloseCancels(t *testing.T) {
	var c Cache
	key := payloadKey{Path: "epoch"}
	started, release := make(chan struct{}), make(chan struct{})
	old := readCacheAsync(&c, context.Background(), key, func(context.Context, *payload) (payload, error, bool) {
		close(started)
		<-release
		return payload{Payload: detailread.Payload{Raw: []byte("old")}}, nil, false
	})
	<-started
	c.Clear()
	p, err := c.read(context.Background(), key, func(_ context.Context, p *payload) (payload, error, bool) {
		if p != nil {
			t.Error("old epoch candidate")
		}
		return payload{Payload: detailread.Payload{Raw: []byte("new")}}, nil, false
	})
	if err != nil || string(p.Raw) != "new" {
		t.Fatal(p, err)
	}
	close(release)
	if r := cacheResult(t, old); r.err != nil || string(r.p.Raw) != "old" {
		t.Fatal(r)
	}
	p, err = c.read(context.Background(), key, func(_ context.Context, p *payload) (payload, error, bool) {
		if p == nil {
			return payload{}, errors.New("new candidate lost"), false
		}
		return *p, nil, true
	})
	if err != nil || string(p.Raw) != "new" {
		t.Fatal("late old fill", p, err)
	}
	waiting := make(chan struct{})
	pending := readCacheAsync(&c, context.Background(), payloadKey{Path: "owner"}, func(work context.Context, _ *payload) (payload, error, bool) {
		close(waiting)
		<-work.Done()
		return payload{}, work.Err(), false
	})
	<-waiting
	c.Close()
	if r := cacheResult(t, pending); !errors.Is(r.err, context.Canceled) {
		t.Fatal(r.err)
	}
	if _, err := c.read(context.Background(), key, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if s := c.Usage(); !s.Closed || s.Entries != 0 || s.Bytes != 0 {
		t.Fatal(s)
	}
}
func TestFileCacheBoundedLRUAndOversize(t *testing.T) {
	c := Cache{maxBytes: 1400, maxItems: 2}
	t.Cleanup(c.Close)
	load := func(_ context.Context, p *payload) (payload, error, bool) {
		if p != nil {
			return *p, nil, true
		}
		return payload{Payload: detailread.Payload{Raw: make([]byte, 100)}}, nil, false
	}
	for _, name := range []string{"A", "B", "A", "C"} {
		if _, err := c.read(context.Background(), payloadKey{Path: name}, load); err != nil {
			t.Fatal(err)
		}
	}
	if s := c.Usage(); s.Entries != 2 || s.Bytes > 1400 || s.Hits != 1 || s.Evictions != 1 {
		t.Fatal(s)
	}
	if _, err := c.read(context.Background(), payloadKey{Path: "B"}, func(_ context.Context, p *payload) (payload, error, bool) {
		if p != nil {
			t.Error("LRU evicted wrong item")
		}
		return payload{Payload: detailread.Payload{Raw: make([]byte, 2000)}}, nil, false
	}); err != nil {
		t.Fatal(err)
	}
	if s := c.Usage(); s.Entries != 2 || s.Bytes > 1400 {
		t.Fatal("oversize evicted useful entries", s)
	}
}
func TestFileCacheValidatesCurrentGitPatch(t *testing.T) {
	repo, comparison := repository(t)
	ctx := repo.Context(context.Background())
	f := gitread.File{Path: "README.md", Status: "M"}
	var c Cache
	oldStore := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	t.Cleanup(func() { diagnostic.Default = oldStore; c.Close() })
	read := func() payload {
		t.Helper()
		v, e := c.load(ctx, repo, detailread.FileRequest{Comparison: comparison, Mode: 0, Side: 0, Scope: "", File: f, Limit: gitread.MaxBlob, Strict: true})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	first := read()
	diagnostic.Default = diagnostic.New()
	second := read()
	calls := diagnostic.Default.Snapshot()
	seen := map[string]int{}
	for _, call := range calls {
		seen[call.Operation]++
	}
	if string(first.Raw) != string(second.Raw) || string(first.Patch) != string(second.Patch) || len(calls) != 2 || seen["for-each-ref"] != 1 || seen["diff"] != 1 {
		t.Fatal("return did not reuse validated payload", len(calls))
	}
	if err := os.WriteFile(filepath.Join(repo.Path, ".gitattributes"), []byte("README.md -diff\n"), 0600); err != nil {
		t.Fatal(err)
	}
	changed := read()
	if string(changed.HeaderPatch) == string(first.HeaderPatch) || !strings.Contains(string(changed.Patch), "Binary files") {
		t.Fatal("attribute change hidden by cache", string(changed.Patch))
	}
	if err := os.WriteFile(filepath.Join(repo.Path, ".gitattributes"), []byte("README.md diff=cache-test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-C", repo.Path, "config", "diff.cache-test.binary", "true")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	_ = read()
	cmd = exec.Command("git", "-C", repo.Path, "config", "diff.cache-test.binary", "false")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	if got := read(); strings.Contains(string(got.Patch), "Binary files") || string(got.Patch) != string(first.Patch) {
		t.Fatal("driver config change hidden", string(got.Patch))
	}
	before := c.Usage().Misses
	c.Clear()
	_ = read()
	if c.Usage().Misses != before+1 {
		t.Fatal("refresh didn't force miss")
	}
}
func TestFileCacheIdentityAndMutableBypass(t *testing.T) {
	var c Cache
	t.Cleanup(c.Close)
	repo, comparison := repository(t)
	ctx := repo.Context(context.Background())
	f := gitread.File{Path: "README.md", Status: "M"}
	key, ok := keyFor(ctx, repo, comparison, 0, 0, "", f, gitread.MaxBlob, false)
	if !ok {
		t.Fatal("fixed comparison excluded")
	}
	for _, scope := range []string{"unstaged", "staged", "untracked", "conflicts"} {
		if _, ok := keyFor(ctx, repo, comparison, 0, 0, scope, f, gitread.MaxBlob, false); ok {
			t.Fatal(scope)
		}
	}
	for _, rev := range []string{"WORKTREE", "INDEX", "HEAD", "STAGE2"} {
		comp := comparison
		comp.New = rev
		if _, ok := keyFor(ctx, repo, comp, 1, 0, "", f, gitread.MaxBlob, false); ok {
			t.Fatal(rev)
		}
	}
	comp := comparison
	comp.IgnoreSpace = !comp.IgnoreSpace
	other, _ := keyFor(ctx, repo, comp, 0, 0, "", f, gitread.MaxBlob, false)
	if other == key {
		t.Fatal("ignoreSpace shared")
	}
	for _, side := range []int{1, 2} {
		other, _ := keyFor(ctx, repo, comparison, 0, side, "", f, gitread.MaxBlob, false)
		if other == key {
			t.Fatal("sides shared")
		}
	}
	other, _ = keyFor(WithSource(ctx, "another-source"), repo, comparison, 0, 0, "", f, gitread.MaxBlob, false)
	if other == key {
		t.Fatal("source shared")
	}
	cfg := gitread.Executor{Executable: "/other/git"}
	other, _ = keyFor(gitread.WithExecutor(ctx, cfg), repo, comparison, 0, 0, "", f, gitread.MaxBlob, false)
	if other == key {
		t.Fatal("configuration shared")
	}
	// Two workspace reads on the same App must observe each new edit.
	for _, want := range []string{"one\n", "two changed\n"} {
		if e := os.WriteFile(filepath.Join(repo.Path, f.Path), []byte(want), 0600); e != nil {
			t.Fatal(e)
		}
		v, e := c.load(ctx, repo, detailread.FileRequest{Comparison: gitread.Comparison{Scope: "unstaged"}, Mode: 1, Side: 0, Scope: "unstaged", File: f, Limit: gitread.MaxBlob, Strict: true})
		if e != nil || string(v.Raw) != want {
			t.Fatal("cached mutable file", v, e)
		}
	}
}

func TestFileCacheReplaceRefsBypassSourceAndDiff(t *testing.T) {
	dir := t.TempDir()
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Cache", "GIT_AUTHOR_EMAIL=cache@example.test", "GIT_COMMITTER_NAME=Cache", "GIT_COMMITTER_EMAIL=cache@example.test")
		cmd.Stdin = strings.NewReader(input)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(args, e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	git("", "init", "-q")
	lines := make([]string, 120)
	for i := range lines {
		lines[i] = "context " + strings.Repeat("x", i%17)
	}
	lines[49] = "old changed line"
	oldBody := strings.Join(lines, "\n") + "\n"
	if e := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte(oldBody), 0600); e != nil {
		t.Fatal(e)
	}
	git("", "add", ".")
	git("", "commit", "-qm", "old")
	old := git("", "rev-parse", "HEAD")
	oldBlob := git("", "rev-parse", old+":sample.txt")
	lines[49] = "new changed line"
	newBody := strings.Join(lines, "\n") + "\n"
	if e := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte(newBody), 0600); e != nil {
		t.Fatal(e)
	}
	git("", "commit", "-qam", "new")
	newID := git("", "rev-parse", "HEAD")
	newBlob := git("", "rev-parse", newID+":sample.txt")
	r, e := gitread.Open(context.Background(), dir)
	if e != nil {
		t.Fatal(e)
	}
	ctx := r.Context(context.Background())
	var c Cache
	t.Cleanup(c.Close)
	comp := gitread.Comparison{Old: old, New: newID}
	f := gitread.File{Path: "sample.txt", Mode: "100644", Status: "M"}
	read := func(mode int) payload {
		t.Helper()
		p, e := c.load(ctx, r, detailread.FileRequest{Comparison: comp, Mode: mode, Side: 0, Scope: "", File: f, Limit: gitread.MaxBlob, Strict: true})
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	original := read(0)
	_ = read(1)
	if c.Usage().Entries != 2 {
		t.Fatal(c.Usage())
	}
	// Both sides get an identical distant context edit. The compact patch is
	// unchanged, but Git's replacement semantics change source/full context.
	oldReplacement := git(strings.Replace(oldBody, "context "+strings.Repeat("x", 89%17), "replacement context", 1), "hash-object", "-w", "--stdin")
	newReplacement := git(strings.Replace(newBody, "context "+strings.Repeat("x", 89%17), "replacement context", 1), "hash-object", "-w", "--stdin")
	git("", "replace", oldBlob, oldReplacement)
	git("", "replace", newBlob, newReplacement)
	// A fresh strict selection must discard the speculative original-object
	// read even when the compact change itself is identical.
	var cold Cache
	coldPayload, coldErr := cold.load(ctx, r, detailread.FileRequest{Comparison: comp, File: f, Limit: gitread.MaxBlob, Strict: true})
	if coldErr != nil || !coldPayload.uncacheable || !strings.Contains(string(coldPayload.Raw), "replacement context") || cold.Usage().Entries != 0 {
		t.Fatal("cold selection lost the live replacement", coldErr, coldPayload.uncacheable)
	}
	compact, e := r.Patch(ctx, comp, f)
	if e != nil || string(compact) != string(original.HeaderPatch) {
		t.Fatal("fixture compact changed", e)
	}
	for _, mode := range []int{0, 1} {
		p := read(mode)
		if !strings.Contains(string(p.Raw), "replacement context") || !p.uncacheable {
			t.Fatal("replace hidden", mode, p)
		}
		if mode == 0 && !strings.Contains(string(p.Patch), "replacement context") {
			t.Fatal("full context stale")
		}
	}
	if c.Usage().Entries != 0 {
		t.Fatal("replacement result cached", c.Usage())
	}
	git("", "replace", "-d", oldBlob, newBlob)
	if p := read(1); string(p.Raw) != newBody || p.uncacheable {
		t.Fatal("replacement removal not reread")
	}
}

func TestFileCacheFlightBudgetAndClose(t *testing.T) {
	var c Cache
	t.Cleanup(c.Close)
	load := func(ctx context.Context, _ *payload) (payload, error, bool) {
		<-ctx.Done()
		return payload{}, ctx.Err(), false
	}
	var pending []<-chan payloadResult
	for i := 0; i < maxFlights; i++ {
		pending = append(pending, readCacheAsync(&c, context.Background(), payloadKey{Path: strings.Repeat("a", i+1)}, load))
	}
	cacheWait(t, func() bool { return c.Usage().InFlight == maxFlights })
	p, e := c.read(context.Background(), payloadKey{Path: "bypass"}, func(context.Context, *payload) (payload, error, bool) {
		return payload{Payload: detailread.Payload{Raw: []byte("direct")}}, nil, false
	})
	if e != nil || string(p.Raw) != "direct" || c.Usage().InFlight != maxFlights || c.Usage().Bypasses != 1 {
		t.Fatal(p, e, c.Usage())
	}
	c.Close()
	for _, ch := range pending {
		if got := cacheResult(t, ch); !errors.Is(got.err, context.Canceled) {
			t.Fatal(got.err)
		}
	}
}

func TestFileCacheMixedStrictSubscribersKeepErrorSemantics(t *testing.T) {
	repo, comparison := repository(t)
	var c Cache
	t.Cleanup(c.Close)
	dir := t.TempDir()
	started, release := filepath.Join(dir, "started"), filepath.Join(dir, "release")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	wrapper := filepath.Join(dir, "git-wrapper")
	script := "#!/bin/sh\ncase \"$*\" in *for-each-ref*) : > " + quote(started) + "; while [ ! -f " + quote(release) + " ]; do /bin/sleep 0.01; done ;; esac\nexec " + quote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0600) })
	ctx := repo.Context(gitread.WithExecutor(context.Background(), gitread.Executor{Executable: wrapper}))
	f := gitread.File{Path: "missing-blob.txt", Mode: "100644", Status: "M"}
	read := func(strict bool) <-chan payloadResult {
		ch := make(chan payloadResult, 1)
		go func() {
			v, e := c.load(ctx, repo, detailread.FileRequest{Comparison: comparison, Mode: 1, Side: 0, Scope: "", File: f, Limit: gitread.MaxBlob, Strict: strict})
			ch <- payloadResult{v, e}
		}()
		return ch
	}
	strict := read(true)
	cacheWait(t, func() bool { _, e := os.Stat(started); return e == nil })
	nonstrict := read(false)
	cacheWait(t, func() bool { return c.Usage().Subscribers == 2 })
	if e := os.WriteFile(release, nil, 0600); e != nil {
		t.Fatal(e)
	}
	strictResult, previewResult := cacheResult(t, strict), cacheResult(t, nonstrict)
	if strictResult.err == nil || strictResult.p.BlobError == nil {
		t.Fatal("strict selector accepted failed source", strictResult)
	}
	if previewResult.err != nil || previewResult.p.BlobError == nil {
		t.Fatal("non-strict preview lost blob error data", previewResult)
	}
	if s := c.Usage(); s.Coalesced != 1 || s.Entries != 0 || s.Misses != 1 {
		t.Fatal(s)
	}
}

func TestFileCacheChurnBudgetAndClear(t *testing.T) {
	c := Cache{maxBytes: 1 << 20, maxItems: 16}
	t.Cleanup(c.Close)
	for i := range 1000 {
		key := payloadKey{Path: strconv.Itoa(i)}
		_, e := c.read(context.Background(), key, func(context.Context, *payload) (payload, error, bool) {
			return payload{Payload: detailread.Payload{Raw: make([]byte, 64<<10)}}, nil, false
		})
		if e != nil {
			t.Fatal(e)
		}
		if s := c.Usage(); s.Bytes > 1<<20 || s.Entries > 16 || s.InFlight != 0 || s.Subscribers != 0 {
			t.Fatal(i, s)
		}
	}
	if c.Usage().Evictions == 0 {
		t.Fatal("churn didn't exercise eviction")
	}
	c.Clear()
	if s := c.Usage(); s.Bytes != 0 || s.Entries != 0 || s.InFlight != 0 {
		t.Fatal("clear retained live cache payload", s)
	}
}

func TestLocalDiffValidationJoinsCanceledReaders(t *testing.T) {
	repo, comparison := repository(t)
	dir := t.TempDir()
	t.Setenv("XGGIT_QA_WAIT_DIR", dir)
	wrapper := filepath.Join(dir, "git-wait")
	script := "#!/bin/sh\nfor arg do\ncase \"$arg\" in diff|for-each-ref) touch \"$XGGIT_QA_WAIT_DIR/$arg\"; exec /bin/sleep 8;; esac\ndone\nexit 1\n"
	if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(gitread.WithExecutor(context.Background(), gitread.Executor{Executable: wrapper}))
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, _, err := validateDiffPayload(ctx, repo, comparison, gitread.File{Path: "README.md"})
		done <- err
	}()
	deadline := time.Now().Add(4 * time.Second)
	for _, operation := range []string{"diff", "for-each-ref"} {
		for {
			if _, err := os.Stat(filepath.Join(dir, operation)); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("local reads did not overlap", operation)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("read cancellation lost", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled local Git reads did not finish")
	}
}
