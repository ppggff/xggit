package gitread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// A full merge expansion has enough files to start the path and count
// reads separately. Both fixtures describe the same rename.
func largeMergeFixture() (Comparison, []byte, []byte) {
	oldID, newID, zero := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("0", 40)
	var plain, renamed bytes.Buffer
	for i := 0; i < 1024; i++ {
		record := fmt.Sprintf(":100644 100644 %s %s M\x00a/b/hot/part%d/f%04d\x00", oldID, newID, i%4, i)
		plain.WriteString(record)
		renamed.WriteString(record)
	}
	fmt.Fprintf(&plain, ":100644 000000 %s %s D\x00old\x00:000000 100644 %s %s A\x00renamed\x00", oldID, zero, zero, oldID)
	fmt.Fprintf(&renamed, ":100644 100644 %s %s R100\x00old\x00renamed\x00", oldID, oldID)
	return Comparison{Old: oldID, New: newID}, plain.Bytes(), renamed.Bytes()
}

func TestMergeListReadyWhileCountsRunAcrossTaskContexts(t *testing.T) {
	c, plain, renamed := largeMergeFixture()
	namesStarted, allowNames, countsStarted := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var countOnce sync.Once
	binding := NewBinding(Executor{})
	binding.runner = fakeGitRunner{run: func(ctx context.Context, q gitQuery) gitResult {
		switch {
		case slices.Contains(q.Args, "--numstat"):
			countOnce.Do(func() { close(countsStarted) })
			<-ctx.Done()
			return gitResult{Err: ctx.Err()}
		case slices.Contains(q.Args, "--raw") && slices.Contains(q.Args, "--no-renames"):
			return gitResult{Output: plain}
		case slices.Contains(q.Args, "--raw"):
			close(namesStarted)
			select {
			case <-allowNames:
				return gitResult{Output: renamed}
			case <-ctx.Done():
				return gitResult{Err: ctx.Err()}
			}
		}
		return gitResult{}
	}}
	// The command spans several runTask contexts, each of which is canceled
	// after handing off its result. Only the selection owns the prefetches.
	owner, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	ctx := WithBinding(owner, binding)
	stage, endStage := context.WithCancel(ctx)
	var cache MergeChanges
	repo := &Repo{Path: "/test/merge"}
	first, pending, err := cache.First(stage, owner, repo, c)
	endStage()
	if err != nil || len(first) != 1 || !pending.NeedsPaths() {
		t.Fatalf("first file: %v, %v", first, err)
	}
	select {
	case <-namesStarted:
	case <-owner.Done():
		t.Fatal("global list did not start")
	}
	close(allowNames)
	stage, endStage = context.WithCancel(ctx)
	all, next, err := pending.Expand(stage, repo, c)
	endStage()
	if err != nil || len(all) != 1025 || all[1024].Status != "R100" || next.NeedsPaths() {
		t.Fatal("complete list blocked on counts or lost rename", len(all), err)
	}
	select {
	case <-countsStarted:
	case <-owner.Done():
		t.Fatal("statistics did not start")
	}
	select {
	case <-next.counts.done:
		t.Fatal("ending the list task canceled the selection's counts")
	default:
	}
	stop()
	select {
	case <-next.counts.done:
	case <-time.After(2 * time.Second):
		t.Fatal("count workers survived selection cancellation")
	}
	if _, err := cache.Complete(WithBinding(t.Context(), binding), repo, c, next); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled counts accepted", err)
	}
	if len(cache.entries) != 0 {
		t.Fatal("canceled result cached")
	}
}

// A failed line count must discard the path list both when it runs inline
// and when an earlier selection has already handed the list to the UI.
func TestMergeCountFailureDoesNotPublishPartialFiles(t *testing.T) {
	repo := &Repo{Path: "/test/merge"}
	c := Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}
	b := NewBinding(Executor{})
	b.runner = fakeGitRunner{run: func(_ context.Context, q gitQuery) gitResult {
		if slices.Contains(q.Args, "--numstat") {
			return gitResult{Err: ErrLimit}
		}
		return gitResult{Output: fmt.Appendf(nil, ":100644 100644 %s %s M\x00file\x00", c.Old, c.New)}
	}}
	ctx := WithBinding(t.Context(), b)
	var cache MergeChanges
	if files, next, err := cache.First(ctx, ctx, repo, c); !errors.Is(err, ErrLimit) || files != nil || next != nil {
		t.Fatal("inline count failure", files, next, err)
	}

	counts := startMergeFileRead(ctx, ctx, func(ctx context.Context) ([]File, error) {
		_, err := repo.ChangeLineStats(ctx, c)
		return nil, err
	})
	defer counts.stop()
	pending := &PendingMerge{
		selection: ctx, repo: repo, comparison: c, configuration: b.Info().ConfigurationID,
		paths: []File{{Path: "file", OldPath: "file", Status: "M"}}, counts: counts, releaseStats: func() {},
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if files, err := cache.Complete(canceled, repo, c, pending); !errors.Is(err, context.Canceled) || files != nil {
		t.Fatal("canceled delivery", files, err)
	}
	if files, err := cache.Complete(ctx, repo, c, pending); !errors.Is(err, ErrLimit) || files != nil || len(cache.entries) != 0 {
		t.Fatal("deferred count failure", files, err)
	}
}

func TestEarlyMergeListChecksBothObjectsOfRename(t *testing.T) {
	for _, size := range []int{40, 64} {
		oldID, newID, zero := strings.Repeat("a", size), strings.Repeat("b", size), strings.Repeat("0", size)
		source := "old\tname"
		dest := "new\nname"
		raw := []byte(fmt.Sprintf(":100644 000000 %s %s D\x00%s\x00:000000 100755 %s %s A\x00%s\x00", oldID, zero, source, zero, newID, dest))
		rename := fmt.Sprintf(":100644 100755 %s %s R082\x00%s\x00%s\x00", oldID, newID, source, dest)
		for _, test := range []struct {
			name, record string
			valid        bool
		}{
			{"correct", rename, true},
			{"old object", strings.Replace(rename, oldID, newID, 1), false},
			{"new object", strings.Replace(rename, newID, oldID, 1), false},
			{"mode", strings.Replace(rename, "100755", "100644", 1), false},
			{"omitted", "", false},
			{"duplicate", rename + rename, false},
		} {
			t.Run(fmt.Sprintf("%d/%s", size, test.name), func(t *testing.T) {
				b := NewBinding(Executor{})
				b.runner = fakeGitRunner{run: func(context.Context, gitQuery) gitResult { return gitResult{Output: []byte(test.record)} }}
				files, err := (&Repo{Path: "/test/merge"}).checkedMergePaths(WithBinding(t.Context(), b), Comparison{Old: oldID, New: newID}, raw)
				if (err == nil) != test.valid {
					t.Fatalf("accepted=%t error=%v", err == nil, err)
				}
				if test.valid && (len(files) != 1 || files[0].OldPath != source || files[0].Path != dest || files[0].Status != "R082") {
					t.Fatal("wrong rename", files)
				}
			})
		}
	}
}

func TestMergeCountsRequireCanonicalRenameBeforeReusingOrdinaryRows(t *testing.T) {
	repo := &Repo{Path: "/test/merge"}
	c := Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}
	moved := File{Path: "dest", OldPath: "source", Status: "R083"}
	ordinary := File{Path: "other", OldPath: "other", Status: "M"}
	files := []File{moved, ordinary}
	record := ":100644 100644 a b R083\x00source\x00dest\x00"
	counts := "1\t2\t\x00source\x00dest\x00"
	for _, test := range []struct {
		name, raw string
		accept    bool
	}{
		{"exact", record + counts, true},
		{"missing", "", false},
		{"duplicate", record + record + counts, false},
		{"other source", strings.Replace(record, "source", "another", 1) + counts, false},
		{"other similarity", strings.Replace(record, "R083", "R084", 1) + counts, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := NewBinding(Executor{})
			b.runner = fakeGitRunner{run: func(context.Context, gitQuery) gitResult {
				return gitResult{Output: []byte(test.raw)}
			}}
			renames, ok := repo.mergeRenameCounts(WithBinding(t.Context(), b), c, files)
			if ok != test.accept {
				t.Fatal("unexpected rename validation", ok)
			}
			if !ok {
				return
			}
			modified := ordinary
			modified.Stats = &LineStats{Added: 3}
			plain := []File{{Path: "dest", OldPath: "dest", Status: "A"}, modified}
			got, ok := confirmMergeCounts(files, plain, renames)
			if !ok || len(got) != 2 || got[0].Stats == nil || got[0].Stats.Added != 1 || got[0].Stats.Deleted != 2 || got[1].Stats.Added != 3 || files[0].Stats != nil {
				t.Fatal("combined counts", got)
			}
			if _, ok := confirmMergeCounts(files, plain, nil); ok {
				t.Fatal("unpaired addition used for a rename")
			}
		})
	}
}

func TestMergeStatShardsRefineLargeDirectoryWithinArgumentBudget(t *testing.T) {
	for _, longNames := range []bool{false, true} {
		var files []File
		for i := 0; i < 1200; i++ {
			path := fmt.Sprintf("src/hot/tree/part%d/f%04d", i%6, i)
			if i >= 1000 {
				path = fmt.Sprintf("src/cold/tree/f%04d", i)
			} else if longNames {
				path = fmt.Sprintf("src/hot/tree/%s%04d", strings.Repeat("x", 700), i)
			}
			files = append(files, File{Path: path, OldPath: path, Status: "M"})
		}
		files = append(files, File{Path: "moved", OldPath: "previous", Status: "R100"})
		shards, _ := planStatShards(files, 4, "")
		if len(shards) < 2 || !shards[0].renames || !slices.Equal(shards[0].paths, []string{"moved", "previous"}) {
			t.Fatal("lost rename group", len(shards))
		}
		if longNames && len(shards) > 4 || !longNames && len(shards) <= 4 {
			t.Fatal("unexpected partition count", longNames, len(shards))
		}
		for _, s := range shards {
			if !statPathsFit(s.paths) {
				t.Fatal("argument budget exceeded")
			}
		}
		for _, f := range files {
			n := 0
			for _, s := range shards[1:] {
				for _, p := range s.paths {
					if f.Path == p || strings.HasPrefix(f.Path, p+"/") {
						n++
					}
				}
			}
			if n != 1 {
				t.Fatalf("path matched %d ordinary groups", n)
			}
		}
	}
}

func TestPrefetchedDirectoryHasOneSlotAndKeepsRenameEndpoints(t *testing.T) {
	var files []File
	for i := 0; i < 1200; i++ {
		p := fmt.Sprintf("src/hot/tree/p%d/f%04d", i%6, i)
		if i >= 1000 {
			p = fmt.Sprintf("src/cold/tree/f%04d", i)
		}
		files = append(files, File{Path: p, OldPath: p, Status: "M"})
	}
	prefix := earlyStatPrefix(files)
	if prefix != "src/hot/tree/p0" {
		t.Fatal("unexpected early directory", prefix)
	}
	if p := earlyStatPrefix(slices.Repeat(files, maxStatShardFiles/len(files)+1)); p != "" {
		t.Fatalf("oversized list scheduled a directory read: %q", p)
	}
	old, newName := prefix+"/old", "dst/new"
	files = append(files, File{Path: newName, OldPath: old, Status: "R086"})
	shards, renames := planStatShards(files, 4, prefix)
	if len(shards) < 3 || !slices.Equal(shards[0].paths, []string{prefix}) || !shards[1].renames || !renames[old] || !renames[newName] {
		t.Fatal("lost directory or rename group", shards)
	}
	for _, f := range files {
		n := 0
		for _, group := range shards {
			if group.renames {
				continue
			}
			for _, p := range group.paths {
				if p == f.Path || strings.HasPrefix(f.Path, p+"/") {
					n++
				}
			}
		}
		if n != 1 {
			t.Fatalf("%s is covered by %d ordinary groups", f.Path, n)
		}
	}
}

// The real Git test observes what the page shows after a cancel. Pin the two
// possible interruption points separately so the assertions don't depend on
// how fast Git returns the rename-aware list.
func TestMergeExpansionCancellationStages(t *testing.T) {
	for _, stage := range []string{"selection-ended", "waiting-for-names"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Use the same raw merge format and threshold as the full-list test.
				repo := &Repo{Path: "/test/merge"}
				comparison, raw, _ := largeMergeFixture()
				var listing, counting, countStopped atomic.Bool
				binding := NewBinding(Executor{})
				binding.runner = fakeGitRunner{run: func(ctx context.Context, q gitQuery) gitResult {
					switch {
					case slices.Contains(q.Args, "--numstat"):
						counting.Store(true)
						<-ctx.Done()
						countStopped.Store(true)
						return gitResult{Err: ctx.Err()}
					case slices.Contains(q.Args, "--raw") && slices.Contains(q.Args, "--no-renames"):
						return gitResult{Output: raw}
					case slices.Contains(q.Args, "--raw"):
						listing.Store(true)
						<-ctx.Done()
						return gitResult{Err: ctx.Err()}
					}
					return gitResult{}
				}}
				base := WithBinding(context.Background(), binding)
				selection, stopSelection := context.WithCancel(base)
				defer stopSelection()
				task, cancelTask := context.WithCancel(base)
				defer cancelTask()
				var cache MergeChanges
				first, pending, err := cache.First(base, selection, repo, comparison)
				if err != nil || len(first) != 1 || !pending.NeedsPaths() {
					t.Fatalf("failed to read the first file independently: %v, %v", first, err)
				}
				names := pending.names
				defer names.stop()
				synctest.Wait()
				if !listing.Load() {
					t.Fatal("name prefetch did not start")
				}
				if stage == "selection-ended" {
					stopSelection()
				}
				type result struct {
					files []File
					next  *PendingMerge
					err   error
				}
				answer := make(chan result, 1)
				go func() {
					files, next, err := pending.Expand(task, repo, comparison)
					answer <- result{files, next, err}
				}()
				synctest.Wait()
				if stage == "waiting-for-names" {
					if !counting.Load() || countStopped.Load() {
						t.Fatal("count worker not pending while waiting for names")
					}
					select {
					case got := <-answer:
						t.Fatalf("expansion finished without the file list: %v", got.err)
					default:
					}
					cancelTask()
					synctest.Wait()
					if !countStopped.Load() {
						t.Fatal("count worker survived a canceled expansion")
					}
					select {
					case <-names.done:
						t.Fatal("canceling the list task also stopped the selection's prefetch")
					default:
					}
				}
				select {
				case got := <-answer:
					if !errors.Is(got.err, context.Canceled) || got.files != nil || got.next != nil {
						t.Fatalf("canceled expansion published a result: %+v", got)
					}
				default:
					t.Fatal("expansion did not finish after cancellation")
				}
				if stage == "selection-ended" && counting.Load() {
					t.Fatal("started counting after the selection ended")
				}
				stopSelection()
				synctest.Wait()
				select {
				case <-names.done:
				default:
					t.Fatal("prefetch survived the end of its selection")
				}
			})
		})
	}
}
