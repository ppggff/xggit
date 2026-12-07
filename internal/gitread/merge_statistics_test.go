package gitread

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestLargeMergeStatisticsParityAndValidatedReuse(t *testing.T) {
	dir, g := fixture(t)
	for i := 0; i < 4; i++ {
		if err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("d%d", i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 1030; i++ {
		write(t, dir, fmt.Sprintf("d%d/f%04d", i%4, i), fmt.Sprintf("unique entry %d\nunchanged\n", i))
	}
	write(t, dir, "d0/old\tname", "rename\n")
	write(t, dir, "d1/binary", "\x00before")
	g("add", ".")
	g("commit", "-qm", "base")
	old := g("rev-parse", "HEAD")
	for i := 0; i < 1030; i++ {
		write(t, dir, fmt.Sprintf("d%d/f%04d", i%4, i), fmt.Sprintf("unique entry %d\nadded\nunchanged\n", i))
	}
	g("mv", "d0/old\tname", "d2/new\nname")
	write(t, dir, "d1/binary", "\x00after")
	g("add", ".")
	g("commit", "-qm", "changed")
	ctx := context.Background()
	repo, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	c := Comparison{Old: old, New: repo.Head}
	var cache MergeChanges
	first, pending, err := cache.First(ctx, ctx, repo, c)
	if err != nil || pending == nil || first[0].Stats != nil {
		t.Fatal("expected uncounted paths", pending, err)
	}
	want, err := repo.Changes(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if pending.NeedsPaths() {
		first, pending, err = pending.Expand(ctx, repo, c)
		if err != nil {
			t.Fatal(err)
		}
	}
	parallel, ok := repo.mergeStatistics(ctx, c, first)
	if !ok || !reflect.DeepEqual(want, parallel) {
		t.Fatal("partitioned numstat differs from full Git diff", ok)
	}
	got, err := cache.Complete(ctx, repo, c, pending)
	if err != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("completed result differs", err)
	}
	got[0].Status = "bad"
	got[0].Stats.Added = 999
	hit, pending, err := cache.First(ctx, ctx, repo, c)
	if err != nil || pending != nil || !reflect.DeepEqual(want, hit) {
		t.Fatal("cached result aliases producer", pending, err)
	}
	hit[0].Stats.Deleted = 999
	again, pending, err := cache.First(ctx, ctx, repo, c)
	if err != nil || pending != nil || !reflect.DeepEqual(want, again) {
		t.Fatal("cached result aliases consumer", pending, err)
	}
	write(t, dir, ".git/info/attributes", "d0/f0000 -diff\n")
	_, pending, err = cache.First(ctx, ctx, repo, c)
	if err != nil || pending == nil {
		t.Fatal("new binary attribute did not invalidate", err)
	}
	complete := func(p *PendingMerge) ([]File, error) {
		if p.NeedsPaths() {
			_, all, err := p.Expand(ctx, repo, c)
			if err != nil {
				return nil, err
			}
			p = all
		}
		return cache.Complete(ctx, repo, c, p)
	}
	current, err := complete(pending)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range current {
		if f.Path == "d0/f0000" {
			found = f.Stats != nil && f.Stats.Binary
		}
	}
	if !found {
		t.Fatal("binary count not refreshed")
	}
	g("config", "diff.algorithm", "histogram")
	if _, pending, err = cache.First(ctx, ctx, repo, c); err != nil || pending == nil {
		t.Fatal("changed Git configuration reused counts", err)
	}
	if _, err := complete(pending); err != nil {
		t.Fatal(err)
	}
	g("config", "diff.algorithm", "myers")
	_, stale, err := cache.First(ctx, ctx, repo, c)
	if err != nil || stale == nil {
		t.Fatal(err)
	}
	if stale.NeedsPaths() {
		g("config", "diff.algorithm", "minimal")
		if _, _, err := stale.Expand(ctx, repo, c); err == nil {
			t.Fatal("published a list after its source changed")
		}
		g("config", "diff.algorithm", "myers")
		_, stale, err = stale.Expand(ctx, repo, c)
		if err != nil {
			t.Fatal(err)
		}
	}
	g("config", "diff.algorithm", "minimal")
	if _, err = complete(stale); err == nil {
		t.Fatal("published counts across configuration change")
	}
	g("replace", repo.Head, old)
	afterReplace, pending, err := cache.First(ctx, ctx, repo, c)
	if err != nil || pending != nil || len(afterReplace) != 0 {
		t.Fatal("replacement commit reused old paths", err)
	}
}

// Opt-in read-only stage timings for a real merge. Each run compares the final
// path, status and line counts with a single authoritative Git diff.
func TestMeasureLargeMergeStatistics(t *testing.T) {
	path, id := os.Getenv("XGGIT_BENCH_REPO"), os.Getenv("XGGIT_BENCH_MERGE")
	if path == "" || id == "" {
		t.Skip("opt-in real merge")
	}
	ctx := context.Background()
	r, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	co, err := r.Commit(ctx, id)
	if err != nil || len(co.Parents) < 2 {
		t.Fatal("expected a merge", err)
	}
	c := Comparison{Old: co.Parents[0], New: co.OID}
	start := time.Now()
	paths, err := r.ChangedPaths(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	pathTime := time.Since(start)
	start = time.Now()
	want, err := r.Changes(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	single := time.Since(start)
	start = time.Now()
	got, ok := r.mergeStatistics(ctx, c, paths)
	grouped := time.Since(start)
	if !ok || !reflect.DeepEqual(want, got) {
		t.Fatalf("exact shard comparison: paths=%d accepted=%t", len(paths), ok)
	}
	start = time.Now()
	_, ok = r.changeStamp(ctx, c, paths)
	if !ok {
		t.Fatal("fingerprint unavailable")
	}
	validation := time.Since(start)
	var cache MergeChanges
	start = time.Now()
	first, pending, err := cache.First(ctx, ctx, r, c)
	if err != nil || len(first) == 0 || !sameChange(first[0], want[0]) {
		t.Fatal("first file differs from complete Git diff", err)
	}
	firstTime := time.Since(start)
	if pending.NeedsPaths() {
		_, pending, err = pending.Expand(ctx, r, c)
		if err != nil {
			t.Fatal(err)
		}
	}
	result := first
	if pending != nil {
		result, err = cache.Complete(ctx, r, c, pending)
	}
	if err != nil || !reflect.DeepEqual(result, want) {
		t.Fatal("staged comparison differs from complete Git diff", err)
	}
	t.Logf("paths=%d names=%v complete=%v parallel=%v validation=%v firstPaths=%d firstRead=%v stagedTotal=%v", len(paths), pathTime, single, grouped, validation, len(first), firstTime, time.Since(start))
}
