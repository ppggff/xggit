package historyread

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestLoadedFilterMatchesGitAndKeepsPagination(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Committer", "-c", "user.email=commit@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-qb", "main")
	git("commit", "--allow-empty", "-qm", "base", "-m", "body 你好 cache")
	git("switch", "-qc", "topic")
	git("commit", "--allow-empty", "--author=Old Name <old@example.invalid>", "-qm", "other")
	git("switch", "-q", "main")
	git("commit", "--allow-empty", "-qm", "Cache branch")
	git("merge", "--no-ff", "-qm", "merge", "topic")
	git("tag", "-am", "test tag", "checkpoint", "HEAD~1")
	if err := os.WriteFile(filepath.Join(dir, ".mailmap"), []byte("Mapped Name <new@example.invalid> Old Name <old@example.invalid>\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	req := WindowRequest{All: true, Query: gitread.Query{Tips: []string{repo.Head}, Limit: 1}}
	stamp := repo.LoadedHistoryStamp(ctx)
	full, err := ReadWindow(ctx, repo, req)
	if err != nil {
		t.Fatal(err)
	}
	base := RememberLoadedFilter(ctx, repo, stamp, req, full)
	if base == nil {
		t.Fatal("full local history did not qualify")
	}
	// The first and last records alone cannot certify a complete body set.
	mixed := full
	mixed.Commits = slices.Clone(full.Commits)
	mixed.Commits[1].SummaryOnly = true
	if RememberLoadedFilter(ctx, repo, stamp, req, mixed) != nil {
		t.Fatal("mixed window accepted as full text")
	}
	for _, tc := range []struct{ kind, text string }{
		{"提交信息", "CaChE"}, {"提交信息", "你好"}, {"提交信息", "unknown"},
		{"提交", "cache"}, {"提交", "commit@example"}, {"提交", "mapped name"}, {"提交", "checkpoint"},
		{"提交", repo.Head[:8]}, {"提交", "2026"}, {"提交", "HEAD"}, {"提交", ""},
	} {
		for _, all := range []bool{true, false} {
			q := req.Query
			q.Kind, q.Text = tc.kind, tc.text
			request := WindowRequest{All: all, Query: q}
			got, ok := base.Read(ctx, repo, request)
			if ok && got.More {
				if cap(got.Commits) != len(got.Commits) {
					t.Fatal("filtered prefix has unused capacity", tc)
				}
				rest, more, err := got.Index.Read(ctx, len(got.Commits), 0)
				if err != nil || more || len(got.Commits)+len(rest) != got.Index.Len() {
					t.Fatal("cannot continue a filtered prefix", tc, err)
				}
				complete, ok := base.Read(ctx, repo, WindowRequest{All: true, Query: q})
				if !ok || !gitread.EqualCommitWindows(append(got.Commits, rest...), complete.Commits) {
					t.Fatal("pagination changed the complete filtered order", tc)
				}
			}
			want, err := ReadWindow(ctx, repo, request)
			if err != nil || !ok || got.More != want.More || got.Index.Len() != want.Index.Len() || !reflect.DeepEqual(got.Commits, want.Commits) {
				t.Fatalf("%+v all=%v: want %+v (%v) got %+v (%v) err=%v", tc, all, want.Commits, want.More, got.Commits, got.More, err)
			}
		}
	}
	// Snapshot probes may run Git, but an eligible message search must never
	// start a log process or reread the already loaded commit records.
	last := uint64(0)
	for _, entry := range gitread.Diagnostics() {
		last = max(last, entry.ID)
	}
	if _, ok := base.Read(ctx, repo, WindowRequest{All: true, Query: gitread.Query{Tips: req.Query.Tips, Kind: "提交信息", Text: "cache"}}); !ok {
		t.Fatal("message search missed the loaded window")
	}
	id := gitread.DiagnosticRepository(repo.Path)
	observed := false
	for _, entry := range gitread.Diagnostics() {
		if entry.Repository != id || entry.ID <= last {
			continue
		}
		observed = true
		if entry.Operation == "log" {
			t.Fatal("message search read history again")
		}
	}
	if id == "" || !observed {
		t.Fatal("missing diagnostics for the loaded history source")
	}
	q := req.Query
	q.Kind, q.Text, q.Regexp = "提交信息", "cache", true
	if _, ok := base.Read(ctx, repo, WindowRequest{Query: q}); ok {
		t.Fatal("regex must use Git")
	}
	q.Regexp, q.Path = false, "a"
	if _, ok := base.Read(ctx, repo, WindowRequest{Query: q}); ok {
		t.Fatal("file history must use Git")
	}
	q.Path = ""
	git("branch", "changed", "HEAD~1")
	if _, ok := base.Read(ctx, repo, WindowRequest{Query: q}); ok {
		t.Fatal("old refs accepted")
	}
}
