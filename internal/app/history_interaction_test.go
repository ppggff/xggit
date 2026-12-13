package app

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"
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
	p.commits = commits
	s.pages = workspacenav.Of(p)
	a.sessions = workspacenav.Of(s)
	for i := range s.refs {
		s.refs[i].OID = commits[1].OID
	}
	for i := range p.commits {
		p.commits[i].Shallow = true
		p.graph.Rows = append(p.graph.Rows, graph.Row{Commit: &p.commits[i]})
	}
	p.row = 0
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 600)
	if e := clickCommitTitle(tt, "second", 0, true); e != nil {
		t.Fatal(e)
	}
	for _, b := range bs {
		if !slices.Contains(tt.Menu(), badgeLabel(b)) {
			t.Fatal("ref missing", b, tt.Menu())
		}
	}
	if e := tt.ChooseMenuItem("复制完整 message"); e != nil {
		t.Fatal(e)
	}
	if tt.Clipboard() != commits[1].Message || p.row != 1 {
		t.Fatal("menu used stale selection", p.row, tt.Clipboard())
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
