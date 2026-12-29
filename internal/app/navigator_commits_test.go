package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestNavigatorCompactCommitsMatchFullCandidates(t *testing.T) {
	a := navFixture()
	s := a.current()
	s.repo.Path = "/tree/目录<&>"
	s.displayName = "Project🌏"
	rows := make([]gitread.Commit, 128)
	for i := range rows {
		rows[i] = gitread.Commit{OID: fmt.Sprintf("%040x", len(rows)-i), Message: "Fix same title", Author: "test author"}
	}
	rows[3].OID = strings.Repeat("B", 64)
	rows[3].Author = "AbC作者"
	rows[3].Message = "Hidden-only-xyz\n修复\n\n" + strings.Repeat("body", 4096)
	rows[4].Message = "invalid\xffsubject"
	rows[5].OID = "abcdef0"
	rows[6].OID = "abcdef00"
	rows[7].OID = "non-hex-target"
	rows[8].OID = " " + rows[9].OID
	rows[10].OID = rows[3].OID
	rows[10].Message = "Later duplicate"
	s.current().timeline = s.current().timeline.WithCommits(rows)
	key := s.repo.Identity()
	a.prefs.Stars[key] = []bookmark.Bookmark{{Kind: "commit", Target: rows[0].OID, Label: "saved"}}
	a.prefs.Recent[key] = []bookmark.Bookmark{{Kind: "commit", Target: rows[0].OID}, {Kind: "commit", Target: rows[1].OID}}
	a.prefs.NavigatorRecent = navigator.Records([]navVisit{
		{Common: key, Worktree: s.repo.Path, Kind: "commit", Target: rows[2].OID, Label: "visit"},
		{Common: key, Worktree: "/another", Kind: "commit", Target: rows[3].OID},
	})

	for _, short := range []int{0, 7, 64} {
		a.prefs.HashLength = short
		full := a.navigatorSources()
		n := navigator.New[*session, *page](s, "fix", "全部").Capture(a.navigationSource)
		h := n.Source().Commits()
		if !h.Present() || h.Len() != len(rows)-6 || n.Source().Len()+h.Len() != len(full) {
			t.Fatal("unexpected compact or full candidate count", short, n.Source().Len(), len(full))
		}
		// Match every row, including the ones outside the visible 50.
		want := map[string]navCandidate{}
		for _, v := range full {
			want[v.ID] = v
		}
		check := func(v navCandidate) {
			if old, ok := want[v.ID]; !ok || old != v {
				t.Fatalf("different or repeated %q: %+v / %+v", v.ID, old, v)
			}
			delete(want, v.ID)
		}
		for _, v := range n.Source().Rows() {
			check(v)
		}
		for i := range h.Len() {
			check(h.At(i))
		}
		if len(want) != 0 {
			t.Fatal("lost candidates", len(want))
		}
		for _, q := range []string{"", "fix", "hidden-only-xyz", "abc作者 修复", "🌏 title", "目录", ">fix", "no-such-item-!", "abcdef0", "0000000", rows[3].OID, "invalid\xff", "abcdef01"} {
			for _, category := range []string{"", "全部", "命令", "收藏", "最近", "提交", "页面"} {
				old := testNavigator(s, q, category, full, navigatorCommitSource{})
				current := testNavigator(s, q, category, n.Source().Rows(), h)
				old = old.Refresh(navigatorContext(old.Context()), english.Text([]string{"en"}))
				current = current.Refresh(navigatorContext(current.Context()), english.Text([]string{"en"}))
				if old.Total() != current.Total() || old.SelectedID() != current.SelectedID() || old.Row() != current.Row() || !reflect.DeepEqual(old.Matches(), current.Matches()) {
					t.Fatalf("short=%d category=%s query=%q old=%d current=%d", short, category, q, old.Total(), current.Total())
				}
			}
		}
	}
}

func TestNavigatorCompactCommitSnapshotAndRelease(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := stateScaleFixture("history", 120)
	s := a.current()
	p := s.current()
	p.installPageState(p.WithID("original"))
	target := p.timeline.ID(80)
	{
		nextCommits := p.timeline.Commits()
		nextCommits[80].Message = "Only target\n\nprivate body"
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	{
		nextCommits := p.timeline.Commits()
		nextCommits[80].Author = "Original author"
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	title := a.short(target) + " Only target"
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	n := &a.navigator
	if n.Source().Commits().Present() {
		t.Fatal("opening should defer ordinary commits")
	}
	auxiliaryRun(t, a, "navigation.input", navigatorInput{Category: "commits", ProjectionToken: a.navigatorToken()})
	h := n.Source().Commits()
	if !h.Present() || n.Total() != 120 || n.Count() != 50 {
		t.Fatal(n.Total(), n.Count())
	}
	auxiliaryRun(t, a, "navigation.input", navigatorInput{Query: cmdexec.Text("Only target"), ProjectionToken: a.navigatorToken()})
	state := a.navigatorUIState()
	if n.Source().Commits() != h || state.Count != 1 || state.Total != 1 || state.Category != "commits" || state.Candidates[0].Title != title || state.Candidates[0].ID != state.Selected {
		t.Fatal("command did not reuse the captured rows or selected another item", state)
	}
	command := state.Candidates[0].Activation
	var args feature.Destination
	if command.ID != "history.locate" || json.Unmarshal(command.Arguments, &args) != nil || args.Target != target || args.Page != p.ID() || args.Worktree != s.repo.Path || args.Repository != s.repo.Identity() {
		t.Fatal("wrong activation", command)
	}
	saved := n.Candidate(0)
	{
		nextCommits := p.timeline.Commits()
		nextCommits[80] = gitread.Commit{OID: "changed", Message: "new"}
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	a.prefs.HashLength = 64
	s.repo.Path = "/other"
	got := h.At(80)
	if got != saved || a.validateNav(got) == nil {
		t.Fatal("stale row followed a changed worktree or page", got)
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "navigator"})
	a.prepareNavigatorPresentation()
	if n.Source().Commits().Present() || n.Source().Rows() != nil || n.Matches() != nil || n.HasSourceHead() || n.SourceIncludesCommits() {
		t.Fatal("closed navigator held candidate state")
	}
}
