package app

import (
	"context"
	"errors"
	"fmt"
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
	probe.Stdin = strings.NewReader(p.Comparison().New + ":README.md\x00")
	metadata, probeErr := probe.Output()
	fast := probeErr == nil && strings.HasPrefix(string(metadata), "100644 blob ")
	for _, side := range []int{0, 1} {
		// Repeating the load must read afresh; the size table is task-local.
		for repeat := range 2 {
			clearDiagnosticStoreFixture(t)
			data, err := detailread.ReadFile(context.Background(), p.repo, detailread.FileRequest{Comparison: p.Comparison(), Mode: 0, Side: side, Scope: "", File: gitread.File{Path: "README.md", Status: "M"}, Limit: gitread.MaxBlob, Strict: true})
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

func TestSSHFixedDiffPayloadMatchesGit(t *testing.T) {
	_, repo, _ := appSSHFixture(t)
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("before\tname", "rename\n")
	write("binary", "\x00old")
	write("no newline", "old")
	run("add", ".")
	run("commit", "-qm", "old")
	old := run("rev-parse", "HEAD")
	run("mv", "--", "before\tname", "after\nname")
	write("binary", "\x00new")
	write("no newline", "new")
	write("notes.txt", "new text\n")
	run("commit", "-qam", "new")
	comp := gitread.Comparison{Old: old, New: run("rev-parse", "HEAD")}
	ctx := t.Context()
	local, err := gitread.Open(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := local.ChangedPaths(ctx, comp)
	if err != nil || len(paths) != 4 {
		t.Fatal(paths, err)
	}
	stats, err := local.ChangeLineStats(ctx, comp)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range paths {
		paths[i].Stats = stats[f.Path]
	}
	store := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	t.Cleanup(func() { diagnostic.Default = store })
	for _, adapter := range []string{"ssh-helper", "ssh-native"} {
		t.Run(adapter, func(t *testing.T) {
			cfg := gitread.SSHConfig{Host: "fixture", Adapter: adapter}
			r, err := gitread.Open(gitread.WithSSH(ctx, cfg), cfg.Location(repo))
			if err != nil {
				t.Fatal(err)
			}
			clearDiagnosticStoreFixture(t)
			got, err := r.Changes(ctx, comp)
			if err != nil || !reflect.DeepEqual(got, paths) || len(diagnostic.Default.Snapshot()) != 1 {
				t.Fatal("combined diff changed Git results or repeated the traversal", err, got, paths)
			}
			_, _, batch := local.DiffBlobSizes(ctx, comp.New, "notes.txt", comp.Old, "notes.txt")
			for _, f := range got {
				for _, side := range []int{0, 1} {
					req := detailread.FileRequest{Comparison: comp, File: f, Side: side, Limit: gitread.MaxBlob, Strict: true}
					rev, path := detailread.FileSource(local, comp, f, "", side)
					want, err := local.Blob(ctx, rev, path, req.Limit)
					if err != nil {
						t.Fatal(err)
					}
					clearDiagnosticStoreFixture(t)
					data, err := detailread.ReadFile(ctx, r, req)
					if err != nil || string(data.Raw) != string(want) || data.Path != path || data.Revision != rev || len(data.Patch) == 0 {
						t.Fatal(f.Path, side, err, data.Path, data.Raw)
					}
					if batch && f.Path == "notes.txt" && len(diagnostic.Default.Snapshot()) != 3 {
						t.Fatal("expected one metadata query and two patch reads", diagnostic.Default.Snapshot())
					}
				}
			}
			small, err := detailread.ReadFile(ctx, r, detailread.FileRequest{Comparison: comp, File: gitread.File{Path: "notes.txt", Status: "M"}, Limit: 10})
			if err != nil || !small.Large || len(small.Raw)+len(small.Patch) != 0 {
				t.Fatal("larger opposite side exceeded admission", small, err)
			}
		})
	}
	t.Run("fallback", func(t *testing.T) {
		_, _, batch := local.DiffBlobSizes(ctx, comp.New, "notes.txt", comp.Old, "notes.txt")
		for _, tc := range []struct {
			name, pattern  string
			exit, attempts int
		}{
			{"unsupported-batch", "cat-file -Z", 129, 1},
			{"channel-rejected", "--unified=3 ", 255, 2},
			{"git-error", "--unified=3 ", 1, 1},
		} {
			if !batch && tc.exit == 255 {
				continue // The per-entry fallback already reads patches serially.
			}
			program := filepath.Join(t.TempDir(), "git-fixture")
			script := fmt.Sprintf(`#!/bin/sh
case "$* " in
  *"%s"*)
    echo call >> "$0.calls"
    if [ ! -f "$0.failed" ]; then touch "$0.failed"; exit %d; fi ;;
esac
exec git "$@"
`, tc.pattern, tc.exit)
			if err := os.WriteFile(program, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			r := &gitread.Repo{Path: repo, Endpoint: gitread.SSHConfig{Host: "fixture", Git: program}}
			req := detailread.FileRequest{Comparison: comp, File: gitread.File{Path: "notes.txt", Status: "M"}, Limit: gitread.MaxBlob, Strict: true}
			data, err := detailread.ReadFile(ctx, r, req)
			calls, readErr := os.ReadFile(program + ".calls")
			if readErr != nil || strings.Count(string(calls), "call") != tc.attempts || (err != nil) != (tc.exit == 1) {
				t.Fatal(tc.name, string(calls), readErr, err)
			}
			if err == nil && (string(data.Raw) != "new text\n" || len(data.HeaderPatch) == 0) {
				t.Fatal(tc.name, "incomplete fallback", data)
			}
		}
	})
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
	entry, e := p.repo.FileEntry(context.Background(), p.Comparison().New, "README.md")
	if e != nil {
		t.Fatal(e)
	}
	if e := os.Remove(filepath.Join(p.repo.Common, "objects", entry.OID[:2], entry.OID[2:])); e != nil {
		t.Fatal(e)
	}
	p.installPageState(p.WithKind("file"))
	p.installPageState(p.WithOnlyFile(true))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "README.md"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithFollow(false)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	if p.files.Len() != 1 || p.CurrentPath() != "README.md" || p.File().Mode != "100644" || !strings.Contains(p.info.Notice(), "对象不可用") {
		t.Fatal("missing blob erased file-history row", p.files, p.CurrentPath(), p.info.Notice())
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
			req := detailread.FileRequest{Comparison: p.Comparison(), Side: side, File: gitread.File{Path: "README.md", Status: "M"}, Limit: limit, Strict: true}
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
	req := detailread.FileRequest{Comparison: p.Comparison(), File: gitread.File{Path: "README.md", Status: "M"}, Limit: gitread.MaxBlob}
	ctx, cancel := context.WithTimeout(oldGit, 3*time.Second)
	defer cancel()
	failed, err := detailread.ReadFile(ctx, p.repo, req)
	if ctx.Err() != nil || err == nil || failed.Raw != nil || failed.BlobError != nil {
		t.Fatal("failed diff returned speculative file content", err)
	}
}
