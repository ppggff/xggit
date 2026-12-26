package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestReadFreezesMutableWorkerInputs(t *testing.T) {
	s := linear()
	req := historyread.WindowRequest{Query: gitread.Query{Tips: []string{tip}, Limit: 1}, Anchors: []string{mid}, Folds: map[string]bool{tip: true}, Prefix: s.Commits()}
	worker := s.PrepareRead(&gitread.Repo{}, req, Options{Opening: true})
	req.Query.Tips[0] = side
	req.Anchors[0] = side
	req.Folds[tip] = false
	req.Prefix[0].Parents[0] = side
	v := worker.request
	if v.Query.Tips[0] != tip || v.Anchors[0] != mid || !v.Folds[tip] || v.Prefix[0].Parents[0] != mid || !v.ShareCommits || !v.CompactLarge || v.Compact || worker.Progress() != nil {
		t.Fatal("worker aliases caller or changed staging policy", v)
	}
	large := s.PrepareRead(&gitread.Repo{}, req, Options{Large: true, More: true, IncludePrefix: true})
	if !s.CommitKey().Identifies(large.request.Prefix) || !large.request.Compact || large.request.CompactLarge || large.first {
		t.Fatal("continuation must reuse installed prefix")
	}
}
func TestMessageBlocksAndPreviewMembershipKeepOldProjections(t *testing.T) {
	s := linear()
	if !s.CompleteMessages(3) || s.CompleteMessages(2) || s.WithMore(true).CompleteMessages(3) || s.WithStart(4).CompleteMessages(3) {
		t.Fatal("wrong message coverage")
	}
	row := gitread.Commit{OID: tip, Message: "full", Parents: []string{mid}}
	old := MessageBlocks([]map[string]gitread.Commit{nil, {tip: row}})
	newer := old.Extended([]gitread.Commit{{OID: mid, Message: "second"}, {OID: tip, Message: "duplicate"}})
	row.Parents[0] = side
	summary := gitread.Commit{OID: tip, SummaryOnly: true}
	newer.Full(summary).Parents[0] = side
	if old.Len() != 2 || newer.Len() != 3 || newer.Full(summary).Message != "full" || newer.Full(summary).Parents[0] != mid || old.Metadata(1, tip).Parents != nil || !slices.Equal(newer.Index(3, s.RowIndex()), []uint8{2, 3, 0}) || newer.Full(gitread.Commit{OID: tip, Message: "original"}).Message != "original" {
		t.Fatal("published message overwritten")
	}
	ids := []string{tip, mid, base}
	hits := Matched(ids)
	with := hits.WithPreview(row)
	if !with.SharesIDs(hits) || !with.HasPreview(tip) || hits.HasPreview(tip) || hits.Len() != 3 {
		t.Fatal("preview changed original hits")
	}
	if i, n := hits.Position(mid); i != 2 || n != 3 {
		t.Fatal(i, n)
	}
	if i, n := hits.Position(side); i != 0 || n != 3 {
		t.Fatal(i, n)
	}
	for _, test := range []struct {
		hits     []string
		excluded bool
		only     string
	}{{ids[:1], false, tip}, {ids[1:], true, tip}, {ids, false, ""}, {nil, false, ""}} {
		set, excluded, err := Membership(t.Context(), ids, test.hits)
		if err != nil || excluded != test.excluded || test.only == "" && len(set) != 0 || test.only != "" && len(set) != 1 {
			t.Fatal(set, excluded, err)
		}
		if _, present := set[test.only]; present != (test.only != "") {
			t.Fatal("wrong membership", set)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Membership(ctx, ids, ids[:1]); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !DeferHighlights([]gitread.HistoryTerm{{Kind: "日期范围"}}) || DeferHighlights([]gitread.HistoryTerm{{Kind: "提交信息"}}) || !DeferHighlights([]gitread.HistoryTerm{{}, {}}) {
		t.Fatal("bad preview policy")
	}
	hits.IDs()[0] = side
	ids[0] = side
	if hits.ID(0) != tip {
		t.Fatal("hit list escaped")
	}
}

// This fixture exercises the actual Git workers. Every repository, index
// and commit belongs to t.TempDir; no user hooks or signing configuration.
func TestGitWindowLocateScanAndExtension(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Tester", "-c", "user.email=history@example.test"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	var commits []string
	for _, v := range []string{"one", "needle", "three"} {
		if err := os.WriteFile(filepath.Join(dir, "a"), []byte(v+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "a")
		git("commit", "-qm", v)
		commits = append(commits, git("rev-parse", "HEAD"))
	}
	ctx := t.Context()
	repo, err := gitread.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if row, err := ReadPreview(ctx, repo, commits[1]); err != nil || row.OID != commits[1] || row.Subject() != "needle" {
		t.Fatal("preview lost the requested revision", row, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if row, err := ReadPreview(canceled, repo, commits[2]); err == nil || row.OID != "" {
		t.Fatal("canceled preview returned a row")
	}
	if row, err := ReadPreview(ctx, repo, strings.Repeat("0", 40)); err == nil || row.OID != "" {
		t.Fatal("unknown revision became a preview")
	}
	q := gitread.Query{Tips: []string{commits[2]}, Limit: 1}
	s := State{}.WithQuery(q)
	worker := s.PrepareRead(repo, historyread.WindowRequest{Query: q}, Options{})
	result, next, _, err := worker.Load(ctx)
	if err != nil || next != nil || len(result.Commits) != 1 || result.Commits[0].OID != commits[2] || !result.More || result.Index == nil {
		t.Fatal("first window", result, err)
	}
	s = s.Published(result)
	terms := []gitread.HistoryTerm{{Kind: "提交信息", Text: "needle"}}
	candidates := map[string]struct{}{commits[1]: {}}
	scan := s.Scan(result.Index, terms, candidates)
	terms[0].Text = "missing"
	delete(candidates, commits[1])
	hits, err := scan.Read(ctx, repo)
	if err != nil || scan.Progress() != nil || hits.Len() != 1 || hits.ID(0) != commits[1] || !hits.HasPreview(commits[1]) {
		t.Fatal("ordered hits", hits, err)
	}
	jump := s.Jump(commits[1])
	extended, index, err := jump.Extend(ctx, repo, result.Index)
	if err != nil || index == nil {
		t.Fatal(err)
	}
	if v := jump.Applied(s, extended); v.Len() != 2 || v.ID(1) != commits[1] || s.Len() != 1 {
		t.Fatal("wrong extended window", v.Len())
	}
	if _, _, err := s.Jump(side).Extend(ctx, repo, index); err == nil {
		t.Fatal("jump accepted missing revision")
	}
	location := Location{Scope: s.AppliedRange(false).Starting(q, 8), Index: index, Target: commits[1], FromHistory: true}
	got, outside, err := location.Read(ctx, repo)
	if err != nil || outside || got.Position != 1 || got.Commit.OID != commits[1] || len(got.Layout.Rows) != 3 {
		t.Fatal("in scope", got.Position, outside, err)
	}
	location.FromHistory = false
	got, outside, err = location.Read(ctx, repo)
	if err != nil || !outside || !slices.Equal(got.Query.Tips, []string{commits[1]}) || len(got.Commits) != 2 {
		t.Fatal("outside", got.Query, outside, err)
	}
	location.Latest, location.Refresh = true, true
	location.Scope = AllReferences().Starting(q, 8)
	got, outside, err = location.Read(ctx, repo)
	if err != nil || outside || got.Metadata == nil || got.Commit.OID != commits[2] || got.Index == nil {
		t.Fatal("refreshed latest", outside, err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, _, _, err := worker.Load(canceled); err == nil || s.ID(0) != commits[2] {
		t.Fatal("canceled worker changed installed window", err)
	}
}
