package blamestate

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/blameview"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/stdwidgets"
)

func numbered(lines ...int) Content {
	c := Content{}
	for _, line := range lines {
		c.Lines = append(c.Lines, gitread.BlameLine{Line: line})
	}
	return c
}

func TestOnlyAFinishedReadChangesWhatIsShown(t *testing.T) {
	s := New()
	if s.Row() != -1 || s.Shown() {
		t.Fatal("a new page selects a line", s)
	}
	saved := Target{Path: "saved", Row: 4, Unverified: true}
	s.Park(saved)
	if next, restoring := s.Restoring(); !restoring || next != saved || s.Shown() || s.Row() != 4 || s.Phase() != readwait.Parked {
		t.Fatal("parked target lost", s)
	}
	s.Begin(saved, 1)
	s.Drop(1)
	if next, restoring := s.Restoring(); !restoring || next != saved || s.Phase() != readwait.Stopped || s.Reading(1) {
		t.Fatal("a page with nothing shown must keep its target without restarting", s)
	}
	s.Begin(saved, 2)
	s.Show(saved, numbered(7))
	if _, restoring := s.Restoring(); restoring || s.Phase() != readwait.Idle || !s.Shown() || len(s.Lines()) != 1 {
		t.Fatal("finished read not shown", s)
	}
	s.Begin(Target{Path: "next"}, 3)
	if _, restoring := s.Restoring(); restoring {
		t.Fatal("reading a page again is not a restore", s)
	}
	s.Begin(Target{Path: "later"}, 4)
	s.Drop(3)
	if !s.Reading(4) || s.Reading(3) || s.next.Path != "later" {
		t.Fatal("a superseded read ended the current one", s)
	}
	s.Drop(4)
	if s.Phase() != readwait.Idle || s.next != (Target{}) || s.target.Path != "saved" || !s.Shown() || len(s.Lines()) != 1 {
		t.Fatal("a failed read changed what is shown", s)
	}
	s.Park(Target{Path: "other"})
	if s.Shown() || s.Lines() != nil || s.target.Path != "other" {
		t.Fatal("parking kept content of another target", s)
	}
}

func TestSelectionIsFoundAgainByLine(t *testing.T) {
	for _, c := range []struct{ line, row, want int }{{20, 0, 1}, {99, 2, -1}, {0, 2, 2}, {0, 3, -1}, {0, -1, -1}} {
		s := New()
		s.Show(Target{Line: c.line, Row: c.row}, numbered(10, 20, 30))
		if s.Row() != c.want {
			t.Fatal(c, s.Row())
		}
		line, ok := s.Selected()
		if ok != (c.want >= 0) || line.Line != s.SelectedLine() || ok && line.Line != (c.want+1)*10 {
			t.Fatal("selected line does not match its row", c, line.Line)
		}
	}
	s := New()
	s.Show(Target{Row: -1}, numbered(10, 20))
	if row, ok := s.RowOf(20); row != 1 || !ok {
		t.Fatal(row, ok)
	}
	if row, ok := s.RowOf(1); row != -1 || ok {
		t.Fatal(row, ok)
	}
}

func TestGroupsOfLinesFromOneCommit(t *testing.T) {
	c := numbered(1, 2, 3, 4, 5)
	for i, oid := range []string{"a", "a", "b", "b", "c"} {
		c.Lines[i].OID = oid
	}
	for _, want := range []struct{ row, previous, next int }{{0, 0, 2}, {1, 1, 2}, {2, 0, 4}, {3, 0, 4}, {4, 2, 4}, {-1, 0, 0}, {9, 0, 0}} {
		s := New()
		s.Show(Target{Row: -1}, c)
		s.Select(want.row)
		if previous, next := s.GroupRow(-1), s.GroupRow(1); previous != want.previous || next != want.next {
			t.Fatal(want, previous, next)
		}
	}
	if s := New(); s.GroupRow(1) != -1 {
		t.Fatal("an empty page has a group")
	}
}

// The viewport follows the page unless a new target asks to be seen.
func TestViewportSurvivesARead(t *testing.T) {
	s := New()
	s.Scrolled(stdwidgets.ListPosition{Row: 9, Offset: 3})
	if s.Version() != 0 {
		t.Fatal("scrolling asks the component to move")
	}
	s.Show(Target{Row: 1}, numbered(1, 2))
	if s.Position() != (stdwidgets.ListPosition{Row: 9, Offset: 3}) || s.Version() != 1 {
		t.Fatal(s.Position(), s.Version())
	}
	s.Show(Target{Row: 5, Reveal: true}, numbered(1, 2))
	if s.Position().Row != 9 {
		t.Fatal("a line that is gone moved the viewport", s.Position())
	}
	s.Show(Target{Row: 1, Reveal: true}, numbered(1, 2))
	if s.Position() != (stdwidgets.ListPosition{Row: 1}) {
		t.Fatal("target is not revealed", s.Position())
	}
	for _, offset := range []float64{-1, math.NaN(), math.Inf(1)} {
		s.MoveTo(stdwidgets.ListPosition{Row: -4, Offset: offset})
		if s.Position() != (stdwidgets.ListPosition{}) {
			t.Fatal("invalid saved viewport", s.Position())
		}
	}
}

func TestRevealIsDeliveredOnce(t *testing.T) {
	s := New()
	s.Reveal(4)
	want := blameview.Delivery{Version: s.Version(), Row: 4}
	if s.Delivered(want.Version - 1); s.Delivery() != want {
		t.Fatal("another delivery was consumed", s.Delivery())
	}
	if s.Delivered(want.Version); s.Delivery() != (blameview.Delivery{}) || s.Version() != want.Version {
		t.Fatal("delivery was not consumed", s.Delivery())
	}
	s.Reveal(5)
	if s.MoveTo(stdwidgets.ListPosition{}); s.Delivery() != (blameview.Delivery{}) {
		t.Fatal("a new viewport keeps an old reveal", s.Delivery())
	}
}

func TestDocumentIsBuiltOncePerIdentity(t *testing.T) {
	oid, tokens := strings.Repeat("a", 40), []editor.Token{{}}
	line := gitread.BlameLine{Line: 1, OID: oid, Author: "A", Email: "a@x", Committer: "C", CommitterEmail: "c@x", Text: "code"}
	one := blameview.DocumentValues{ID: "one", Path: "a.go", Revision: "rev"}
	s := New()
	if d := s.Document(one); d.Values() != one || d.Len() != 0 {
		t.Fatal("a page with nothing shown lost its name", d.Values())
	}
	s.Show(Target{}, Content{Lines: []gitread.BlameLine{line, {Line: 2, OID: strings.Repeat("0", 40)}}, Tokens: [][]editor.Token{tokens}})
	d := s.Document(one)
	first, _ := d.Row(0)
	second, _ := d.Row(1)
	want := blameview.Row{Line: 1, OID: oid, Author: "A", Email: "a@x", Committer: "C", CommitterEmail: "c@x", Text: "code", Tokens: tokens, Navigable: true, AuthorMenu: oid + ":author", CommitterMenu: oid + ":committer"}
	if d.Values() != one || d.Len() != 2 || !reflect.DeepEqual(first, want) || second.Navigable || len(second.Tokens) != 0 {
		t.Fatal(d.Values(), first, second)
	}
	if n := testing.AllocsPerRun(10, func() { s.Document(one) }); n != 0 {
		t.Fatal("document is rebuilt", n)
	}
	s.Show(Target{}, numbered(1))
	if d = s.Document(one); d.Len() != 1 {
		t.Fatal("document of earlier content", d.Len())
	}
	s.Park(Target{})
	if d = s.Document(one); d.Len() != 0 {
		t.Fatal("document of forgotten content", d.Len())
	}
}

func TestNavigableCommits(t *testing.T) {
	for oid, want := range map[string]bool{strings.Repeat("a", 40): true, strings.Repeat("F", 64): true, strings.Repeat("0", 40): false, strings.Repeat("a", 39): false, strings.Repeat("g", 40): false, "": false} {
		if Navigable(oid) != want {
			t.Fatal(oid, !want)
		}
	}
}
