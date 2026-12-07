package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/detailread"

	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
)

func TestFilePayloadQueriesAndSideIdentity(t *testing.T) {
	_, p, _ := readingFixture(t)
	old := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	t.Cleanup(func() { diagnostic.Default = old })
	// Old Git falls back to the existing per-entry queries.
	probe := exec.Command("git", "-C", p.repo.Path, "cat-file", "-Z", "--batch-check=%(objectmode) %(objecttype) %(objectsize) %(objectname)")
	probe.Stdin = strings.NewReader(p.comparison.New + ":README.md\x00")
	metadata, probeErr := probe.Output()
	fast := probeErr == nil && strings.HasPrefix(string(metadata), "100644 blob ")
	for _, side := range []int{0, 1} {
		// Repeating the load must read afresh; the size table is task-local.
		for repeat := range 2 {
			clearDiagnosticStoreFixture(t)
			data, err := detailread.ReadFile(context.Background(), p.repo, detailread.FileRequest{Comparison: p.comparison, Mode: 0, Side: side, Scope: "", File: gitread.File{Path: "README.md", Status: "M"}, Limit: gitread.MaxBlob, Strict: true})
			if err != nil {
				t.Fatal(err)
			}
			want := "# Second\n\nhello\n"
			if side == 1 {
				want = "# First\n"
			}
			if string(data.Raw) != want || data.File.Mode != "100644" || len(data.Patch) == 0 || len(data.HeaderPatch) == 0 || data.Large {
				t.Fatal(side, repeat, data)
			}
			counts := map[string]int{}
			for _, entry := range diagnostic.Default.Snapshot() {
				counts[entry.Operation]++
			}
			// The metadata batch identifies the selected blob; the full Git patch
			// supplies its verified bytes on either side.
			wantCounts := map[string]int{"cat-file": 1, "diff": 2}
			if !fast {
				wantCounts = map[string]int{"cat-file": 3, "diff": 2, "ls-tree": 1}
			}
			if !reflect.DeepEqual(counts, wantCounts) {
				t.Fatal("redundant queries or missing Git data", side, repeat, counts)
			}
		}
	}
}

func TestFilePayloadMutableSourcesAndCanceledRead(t *testing.T) {
	_, p, _ := readingFixture(t)
	ctx := context.Background()
	f := gitread.File{Path: "other.txt", Mode: "100644", Status: "M"}
	comp := gitread.Comparison{Scope: "unstaged"}
	for _, want := range []string{"first working edit\n", "second working edit, different length\n"} {
		if err := os.WriteFile(filepath.Join(p.repo.Path, f.Path), []byte(want), 0600); err != nil {
			t.Fatal(err)
		}
		data, err := detailread.ReadFile(ctx, p.repo, detailread.FileRequest{Comparison: comp, Mode: 0, Side: 0, Scope: "unstaged", File: f, Limit: gitread.MaxBlob, Strict: true})
		if err != nil || string(data.Raw) != want || data.SelectedSize != int64(len(want)) {
			t.Fatal("stale working payload", data, err)
		}
		index, err := detailread.ReadFile(ctx, p.repo, detailread.FileRequest{Comparison: comp, Mode: 0, Side: 1, Scope: "unstaged", File: f, Limit: gitread.MaxBlob, Strict: true})
		if err != nil || string(index.Raw) != "new\n" || index.Revision != "INDEX" {
			t.Fatal("working data leaked into index side", index, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := detailread.ReadFile(canceled, p.repo, detailread.FileRequest{Comparison: comp, Mode: 0, Side: 0, Scope: "unstaged", File: f, Limit: gitread.MaxBlob, Strict: false}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation became successful preview", err)
	}
	// A canceled attempt cannot poison a later independent load.
	if data, err := detailread.ReadFile(ctx, p.repo, detailread.FileRequest{Comparison: comp, Mode: 1, Side: 0, Scope: "unstaged", File: f, Limit: gitread.MaxBlob, Strict: true}); err != nil || len(data.Raw) == 0 {
		t.Fatal(data, err)
	}
}

func TestFileHistoryMissingBlobRetainsFileRow(t *testing.T) {
	a, p, wait := readingFixture(t)
	entry, e := p.repo.FileEntry(context.Background(), p.comparison.New, "README.md")
	if e != nil {
		t.Fatal(e)
	}
	if e := os.Remove(filepath.Join(p.repo.Common, "objects", entry.OID[:2], entry.OID[2:])); e != nil {
		t.Fatal(e)
	}
	p.kind = "file"
	p.onlyFile = true
	p.queryPath = "README.md"
	p.follow = false
	readRun(t, a, wait, "detail.mode", uiCommandArgs{Mode: "tree"})
	if len(p.files) != 1 || p.currentPath != "README.md" || p.file.Mode != "100644" || !strings.Contains(p.message, "对象不可用") {
		t.Fatal("missing blob erased file-history row", p.files, p.currentPath, p.message)
	}
}

func TestFixedFileSizeFallbackPreservesLimitsAndBytes(t *testing.T) {
	_, p, _ := readingFixture(t)
	dir := t.TempDir()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_QA_REAL_GIT", realGit)
	wrapper := filepath.Join(dir, "git-without-batch-mode")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nfor arg do\ncase \"$arg\" in --batch-check=*) exit 129;; diff) if [ \"$XGGIT_QA_FAIL_DIFF\" = 1 ]; then exit 2; fi;; blob) if [ \"$XGGIT_QA_FAIL_DIFF\" = 1 ]; then exec /bin/sleep 8; fi;; esac\ndone\nexec \"$XGGIT_QA_REAL_GIT\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	oldGit := gitread.WithExecutor(context.Background(), gitread.Executor{Executable: wrapper})
	for _, side := range []int{0, 1} {
		for _, limit := range []int{9, gitread.MaxBlob} {
			req := detailread.FileRequest{Comparison: p.comparison, Side: side, File: gitread.File{Path: "README.md", Status: "M"}, Limit: limit, Strict: true}
			got, err := detailread.ReadFile(context.Background(), p.repo, req)
			if err != nil {
				t.Fatal(err)
			}
			want, err := detailread.ReadFile(oldGit, p.repo, req)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("batch/fallback mismatch", side, limit, err)
			}
			if limit == 9 && (!got.Large || len(got.Raw)+len(got.Patch)+len(got.HeaderPatch) != 0) {
				t.Fatal("large opposite side bypassed admission")
			}
		}
	}
	t.Setenv("XGGIT_QA_FAIL_DIFF", "1")
	req := detailread.FileRequest{Comparison: p.comparison, File: gitread.File{Path: "README.md", Status: "M"}, Limit: gitread.MaxBlob}
	ctx, cancel := context.WithTimeout(oldGit, 3*time.Second)
	defer cancel()
	failed, err := detailread.ReadFile(ctx, p.repo, req)
	if ctx.Err() != nil || err == nil || failed.Raw != nil || failed.BlobError != nil {
		t.Fatal("failed diff returned speculative file content", err)
	}
}
