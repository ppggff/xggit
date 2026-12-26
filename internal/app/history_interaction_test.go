package app

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

// Exercise the same passive subject anchor and native table selection used by
// history, including modifiers. No replacement click handler should be needed.
func TestHistoryRowMenuUsesClickedCommitAndAllRefs(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults(), uiPost: func(func()) {}}
	s := badgeFixture()
	bs := commitRowBadges(s, "a")
	commits := []gitread.Commit{{OID: strings.Repeat("a", 40), Message: "first\n\nbody"}, {OID: strings.Repeat("b", 40), Message: "second\n\nfull body"}}
	p := newPage(s.repo, "history", "history")
	p.timeline = p.timeline.WithCommits(commits)
	s.pages = workspacenav.Of(p)
	a.sessions = workspacenav.Of(s)
	for i := range s.refs {
		s.refs[i].OID = commits[1].OID
	}
	{
		nextCommits := p.timeline.Commits()
		nextGraph := p.timeline.Graph()
		for i := range nextCommits {
			nextCommits[i].Shallow = true
			nextGraph.Rows = append(nextGraph.Rows, graph.Row{Commit: &nextCommits[i]})
		}
		p.timeline = p.timeline.WithCommits(nextCommits).WithGraph(nextGraph)
	}

	p.timeline = p.timeline.WithRow(0)
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 600)
	if e := clickCommitTitle(tt, "second", 0, true); e != nil {
		t.Fatal(e)
	}
	for _, b := range bs {
		if !slices.Contains(tt.Menu(), b.Text()) {
			t.Fatal("ref missing", b, tt.Menu())
		}
	}
	if e := tt.ChooseMenuItem("复制完整 message"); e != nil {
		t.Fatal(e)
	}
	if tt.Clipboard() != commits[1].Message || p.timeline.Row() != 1 {
		t.Fatal("menu used stale selection", p.timeline.Row(), tt.Clipboard())
	}
	if e := clickCommitTitle(tt, "first", 0, true); e != nil {
		t.Fatal(e)
	}
	if e := tt.ChooseMenuItem("复制完整 hash"); e != nil {
		t.Fatal(e)
	}
	if tt.Clipboard() != commits[0].OID {
		t.Fatal("wrong hash")
	}
}
