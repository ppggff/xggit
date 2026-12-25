package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"xggit/internal/feature/export"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacenav"
)

// Explicit opt-in: reads local Git data and serializes exports in memory only.
func TestRealRepositorySearchWorkflow(t *testing.T) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" {
		t.Skip("set XGGIT_BENCH_REPO")
	}
	ctx := context.Background()
	start := time.Now()
	r, err := gitread.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s := &session{repo: r, refs: refs}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	t.Logf("open_refs_ms=%.1f", float64(time.Since(start).Microseconds())/1000)
	before := map[string][32]byte{}
	for _, name := range []string{"HEAD", "config", "index"} {
		if b, e := os.ReadFile(filepath.Join(r.Common, name)); e == nil {
			before[name] = sha256.Sum256(b)
		}
	}
	co, err := r.Commit(ctx, r.Head)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []gitread.Query{{Tips: s.tips(s.current()), Text: "fix", Kind: "提交信息"}, {Tips: s.tips(s.current()), Text: searchterm.Identity(co.Author, co.Identity().Email), Kind: "作者"}} {
		start = time.Now()
		index, e := r.HistoryIndex(ctx, q)
		if e != nil {
			t.Fatal(e)
		}
		indexMs := float64(time.Since(start).Microseconds()) / 1000
		start = time.Now()
		first, _, e := index.Read(ctx, 0, 200)
		if e != nil {
			t.Fatal(e)
		}
		firstMs := float64(time.Since(start).Microseconds()) / 1000
		start = time.Now()
		_, _, e = index.Read(ctx, len(first), 200)
		if e != nil {
			t.Fatal(e)
		}
		nextMs := float64(time.Since(start).Microseconds()) / 1000
		start = time.Now()
		all, _, e := index.Read(ctx, 0, 0)
		if e != nil {
			t.Fatal(e)
		}
		data, e := export.HistoryFile(path, q, all, "json")
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("kind=%s matches=%d index_ms=%.1f first_ms=%.1f next_ms=%.1f full_export_ms=%.1f json_bytes=%d", q.Kind, index.Len(), indexMs, firstMs, nextMs, float64(time.Since(start).Microseconds())/1000, len(data))
	}
	start = time.Now()
	term := os.Getenv("XGGIT_BENCH_TERM")
	if term == "" {
		term = "example"
	}
	hits, err := r.Grep(ctx, r.Head, term, gitread.SearchOptions{WithRanges: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("code_hits=%d grep_ranges_ms=%.1f", len(hits), float64(time.Since(start).Microseconds())/1000)
	canceled, cancel := context.WithCancel(ctx)
	timer := time.AfterFunc(20*time.Millisecond, cancel)
	start = time.Now()
	_, err = r.HistoryIndex(canceled, gitread.Query{Tips: s.tips(s.current()), Text: "fix", Kind: "提交"})
	timer.Stop()
	cancel()
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	t.Logf("cancel_ms=%.1f canceled=%t", float64(time.Since(start).Microseconds())/1000, errors.Is(err, context.Canceled))
	if _, err = r.HistoryIndex(ctx, gitread.Query{Tips: []string{r.Head}, Limit: 200}); err != nil {
		t.Fatal("read after cancel", err)
	}
	for name, digest := range before {
		data, e := os.ReadFile(filepath.Join(r.Common, name))
		if e != nil || sha256.Sum256(data) != digest {
			t.Fatalf("metadata changed during run: %s %v", name, e)
		}
	}
}
