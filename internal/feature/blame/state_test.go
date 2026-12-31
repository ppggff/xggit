package blame

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/blameview"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui/editor"
)

func numbered(lines ...int) Content {
	var out []gitread.BlameLine
	for _, line := range lines {
		out = append(out, gitread.BlameLine{Line: line})
	}
	return ContentOf("", out)
}

func TestOnlyAFinishedReadChangesWhatIsShown(t *testing.T) {
	s := New()
	if s.Row() != -1 || s.Shown() {
		t.Fatal("a new page selects a line", s)
	}
	saved := Target{Path: "saved", Row: 4, Unverified: true}
	s = s.Awaiting(saved)
	if next, restoring := s.Restoring(); !restoring || next != saved || s.Shown() || s.Row() != 4 || s.Phase() != readwait.Parked {
		t.Fatal("parked target lost", s)
	}
	s = s.WithRead(saved, 1).WithoutRead(1)
	if next, restoring := s.Restoring(); !restoring || next != saved || s.Phase() != readwait.Stopped || s.Reading(1) {
		t.Fatal("a page with nothing shown must keep its target without restarting", s)
	}
	s = s.WithRead(saved, 2).WithContent(saved, numbered(7))
	if _, restoring := s.Restoring(); restoring || s.Phase() != readwait.Idle || !s.Shown() || len(s.Lines()) != 1 {
		t.Fatal("finished read not shown", s)
	}
	s = s.WithRead(Target{Path: "next"}, 3)
	if _, restoring := s.Restoring(); restoring {
		t.Fatal("reading a page again is not a restore", s)
	}
	s = s.WithRead(Target{Path: "later"}, 4).WithoutRead(3)
	if !s.Reading(4) || s.Reading(3) || s.next.Path != "later" {
		t.Fatal("a superseded read ended the current one", s)
	}
	s = s.WithoutRead(4)
	if s.Phase() != readwait.Idle || s.next != (Target{}) || !s.Shown() || len(s.Lines()) != 1 {
		t.Fatal("a failed read changed what is shown", s)
	}
	s = s.Awaiting(Target{Path: "other"})
	if s.Shown() || s.Lines() != nil {
		t.Fatal("parking kept content of another target", s)
	}
}

// Every copy keeps what it was, also while a later one goes on.
func TestAChangeLeavesTheEarlierStateAlone(t *testing.T) {
	first := New().WithContent(Target{Path: "a", Row: 1}, numbered(1, 2, 3))
	for name, change := range map[string]func(State) State{
		"awaiting":  func(s State) State { return s.Awaiting(Target{Path: "b"}) },
		"read":      func(s State) State { return s.WithRead(Target{Path: "b"}, 1) },
		"content":   func(s State) State { return s.WithContent(Target{Path: "b", Row: 0}, numbered(9)) },
		"row":       func(s State) State { return s.WithRow(2) },
		"position":  func(s State) State { return s.WithPosition(stdwidgets.ListPosition{Row: 2}) },
		"moved":     func(s State) State { return s.MovedTo(stdwidgets.ListPosition{Row: 2}) },
		"revealed":  func(s State) State { return s.RevealedTo(2) },
		"selection": func(s State) State { return s.WithSelection(RestoreSelection(SavedSelection{BlameRow: 2})) },
	} {
		before := first
		if next := change(first); reflect.DeepEqual(next, first) {
			t.Error("nothing changed:", name)
		}
		if !reflect.DeepEqual(first, before) {
			t.Error("the earlier state changed:", name)
		}
	}
	read := first.WithRead(Target{}, 1)
	if read.WithoutRead(1); !read.Reading(1) {
		t.Error("ending the read of a copy ended the read")
	}
	revealed := first.RevealedTo(1)
	if revealed.WithDelivered(revealed.Version()); revealed.Delivery().Version == 0 {
		t.Error("delivering a copy delivered the state")
	}
}

func TestSelectionIsFoundAgainByLine(t *testing.T) {
	for _, c := range []struct{ line, row, want int }{{20, 0, 1}, {99, 2, -1}, {0, 0, 0}, {0, 2, 2}, {0, 3, -1}, {0, -1, -1}} {
		s := New().WithContent(Target{Line: c.line, Row: c.row}, numbered(10, 20, 30))
		if s.Row() != c.want {
			t.Fatal(c, s.Row())
		}
		line, ok := s.Selected()
		if ok != (c.want >= 0) || line.Line != s.SelectedLine() || ok && line.Line != (c.want+1)*10 {
			t.Fatal("selected line does not match its row", c, line.Line)
		}
	}
	s := New().WithContent(Target{Row: -1}, numbered(10, 20))
	if row, ok := s.RowOf(20); row != 1 || !ok {
		t.Fatal(row, ok)
	}
	if row, ok := s.RowOf(1); row != -1 || ok {
		t.Fatal(row, ok)
	}
}

func TestGroupsOfLinesFromOneCommit(t *testing.T) {
	var lines []gitread.BlameLine
	for i, oid := range []string{"a", "a", "b", "b", "c"} {
		lines = append(lines, gitread.BlameLine{Line: i + 1, OID: oid})
	}
	shown := New().WithContent(Target{Row: -1}, ContentOf("", lines))
	for _, want := range []struct{ row, previous, next int }{{0, 0, 2}, {1, 1, 2}, {2, 0, 4}, {3, 0, 4}, {4, 2, 4}, {-1, 0, 0}, {5, 0, 0}, {9, 0, 0}} {
		s := shown.WithRow(want.row)
		if previous, next := s.GroupRow(-1), s.GroupRow(1); previous != want.previous || next != want.next {
			t.Fatal(want, previous, next)
		}
	}
	if s := New().WithContent(Target{Row: 1}, ContentOf("", []gitread.BlameLine{{Line: 1, OID: "a"}, {Line: 2, OID: "b"}})); s.GroupRow(-1) != 0 {
		t.Fatal("a group of one line at the start", s.GroupRow(-1))
	}
	if s := New(); s.GroupRow(1) != -1 {
		t.Fatal("an empty page has a group")
	}
}

// The viewport follows the page unless a new target asks to be seen.
func TestViewportSurvivesARead(t *testing.T) {
	s := New().WithPosition(stdwidgets.ListPosition{Row: 9, Offset: 3})
	if s.Version() != 0 {
		t.Fatal("scrolling asks the component to move")
	}
	s = s.WithContent(Target{Row: 1}, numbered(1, 2))
	if s.Position() != (stdwidgets.ListPosition{Row: 9, Offset: 3}) || s.Version() != 1 {
		t.Fatal(s.Position(), s.Version())
	}
	s = s.WithContent(Target{Row: 5, Reveal: true}, numbered(1, 2))
	if s.Position().Row != 9 {
		t.Fatal("a line that is gone moved the viewport", s.Position())
	}
	s = s.WithContent(Target{Row: 1, Reveal: true}, numbered(1, 2))
	if s.Position() != (stdwidgets.ListPosition{Row: 1}) {
		t.Fatal("target is not revealed", s.Position())
	}
	if s = s.WithContent(Target{Row: 0, Reveal: true}, numbered(1, 2)); s.Position() != (stdwidgets.ListPosition{}) {
		t.Fatal("the first line is not revealed", s.Position())
	}
	for _, offset := range []float64{-1, math.NaN(), math.Inf(1)} {
		s = s.MovedTo(stdwidgets.ListPosition{Row: -4, Offset: offset})
		if s.Position() != (stdwidgets.ListPosition{}) {
			t.Fatal("invalid saved viewport", s.Position())
		}
	}
}

func TestRevealIsDeliveredOnce(t *testing.T) {
	s := New().RevealedTo(4)
	want := blameview.Delivery{Version: 1, Row: 4}
	if s.Version() != 1 || s.Delivery() != want {
		t.Fatal(s.Version(), s.Delivery())
	}
	if s = s.WithDelivered(want.Version - 1); s.Delivery() != want {
		t.Fatal("another delivery was consumed", s.Delivery())
	}
	if s = s.WithDelivered(want.Version); s.Delivery() != (blameview.Delivery{}) || s.Version() != want.Version {
		t.Fatal("delivery was not consumed", s.Delivery())
	}
	if s = s.RevealedTo(5).MovedTo(stdwidgets.ListPosition{}); s.Delivery() != (blameview.Delivery{}) {
		t.Fatal("a new viewport keeps an old reveal", s.Delivery())
	}
}

func TestDocumentNamesThePageAndSharesTheRows(t *testing.T) {
	oid := strings.Repeat("a", 40)
	line := gitread.BlameLine{Line: 1, OID: oid, Author: "A", Email: "a@x", Committer: "C", CommitterEmail: "c@x", Text: "package main"}
	one := blameview.DocumentValues{ID: "one", Path: "a.go", Revision: "rev"}
	s := New()
	if d := s.Document(one); d.Values() != one || d.Len() != 0 {
		t.Fatal("a page with nothing shown lost its name", d.Values())
	}
	lines := []gitread.BlameLine{line, {Line: 2, OID: strings.Repeat("0", 40)}}
	s = s.WithContent(Target{}, ContentOf("a.go", lines))
	d := s.Document(one)
	first, _ := d.Row(0)
	second, _ := d.Row(1)
	want := blameview.Row{Line: 1, OID: oid, Author: "A", Email: "a@x", Committer: "C", CommitterEmail: "c@x", Text: "package main", Tokens: tokens("a.go", lines)[0], Navigable: true, PersonRow: 0}
	if len(want.Tokens) == 0 || d.Values() != one || d.Len() != 2 || !reflect.DeepEqual(first, want) || second.Navigable || len(second.Tokens) != 0 {
		t.Fatal(d.Values(), first, second)
	}
	if n := testing.AllocsPerRun(10, func() { s.Document(one) }); n != 0 {
		t.Fatal("document is rebuilt", n)
	}
	s = s.WithContent(Target{}, numbered(1))
	if d = s.Document(one); d.Len() != 1 {
		t.Fatal("document of earlier content", d.Len())
	}
	if d = s.Awaiting(Target{}).Document(one); d.Len() != 0 {
		t.Fatal("document of forgotten content", d.Len())
	}
}

func TestNavigableCommits(t *testing.T) {
	for oid, want := range map[string]bool{strings.Repeat("a", 40): true, strings.Repeat("F", 64): true, strings.Repeat("0", 39) + "A": true, strings.Repeat("0", 39) + "9": true, strings.Repeat("0", 40): false, strings.Repeat("a", 39): false, strings.Repeat("g", 40): false, "": false} {
		if Navigable(oid) != want {
			t.Fatal(oid, !want)
		}
	}
}

func TestColorsGoOnOverSeveralLines(t *testing.T) {
	lines := []gitread.BlameLine{{Text: "/* comment"}, {Text: "func 中文 still comment"}, {Text: "*/"}, {Text: "func Value() string { return \"中文\" }"}}
	colors := tokens("demo.go", lines)
	if len(colors) != len(lines) || len(colors[1]) == 0 || colors[1][0].Kind != editor.TokenComment {
		t.Fatal("multiline comment lost")
	}
	keyword := false
	for _, tok := range colors[3] {
		keyword = keyword || tok.Kind == editor.TokenKeyword
	}
	if !keyword {
		t.Fatal("code following comment not highlighted")
	}
	if tokens("unknown.extension", lines) != nil {
		t.Fatal("unsupported syntax should remain plain")
	}
	if tokens("demo.go", []gitread.BlameLine{{Text: strings.Repeat("x", 64<<10)}}) == nil || tokens("demo.go", []gitread.BlameLine{{Text: strings.Repeat("x", 64<<10+1)}}) != nil {
		t.Fatal("a long line is colored, or one that is just short enough is not")
	}
	many := make([]gitread.BlameLine, 33)
	for i := range many {
		many[i].Text = strings.Repeat("x", 64<<10)
	}
	if tokens("demo.go", many[:32]) == nil || tokens("demo.go", many) != nil {
		t.Fatal("a large file is colored, or one that is just small enough is not")
	}
}

// A page that has shown nothing yet is saved as it was, whether or not its read
// has ended.
func TestSelectionOfAWaitingPageIsTheSavedOne(t *testing.T) {
	saved := SavedSelection{BlameLine: 20, BlameRow: 7}
	next := RestoreSelection(saved).Of(Target{Path: "a", Unverified: true})
	if next != (Target{Path: "a", Line: 20, Row: 7, Unverified: true}) {
		t.Fatal(next)
	}
	s := New().WithRow(3).Awaiting(next)
	for name, waiting := range map[string]State{"waiting": s, "reading": s.WithRead(next, 1), "failed": s.WithRead(next, 1).WithoutRead(1)} {
		if got := waiting.Selection().Save(); got != saved {
			t.Error(name, got)
		}
	}
	s = s.WithRead(next, 1).WithContent(next, numbered(10, 20))
	if got := s.Selection().Save(); got != (SavedSelection{BlameLine: 20, BlameRow: 1}) {
		t.Error("the shown selection is not saved", got)
	}
	if got := s.WithRead(Target{Row: 0}, 2).Selection().Save(); got.BlameLine != 20 {
		t.Error("a refresh is taken for a restore", got)
	}
	if got := s.WithSelection(RestoreSelection(SavedSelection{BlameLine: 20, BlameRow: 0})); got.Row() != 0 {
		t.Error("a selection without a read is not its row", got.Row())
	}
	position := stdwidgets.ListPosition{Row: 3, Offset: 4}
	if got := Restore(Saved{Blame: position}); got.Save().Blame != position || got.Row() != -1 {
		t.Error("the scroll position is lost", got.Save())
	}
}

func TestBlameRowsStayWithTheInstalledFile(t *testing.T) {
	input := []gitread.BlameLine{{Line: 1, Text: "one", OID: "a"}}
	content := ContentOf("", input)
	page := New().WithContent(Target{}, content)
	if !page.HasContent() || New().HasContent() || page.Identity() == New().Identity() || page.Count() != 1 || page.WithRow(0).Identity() != page.Identity() {
		t.Fatal("unstable blame identity")
	}
	if lines := slices.Collect(page.All()); !reflect.DeepEqual(lines, input) {
		t.Fatal(lines)
	}
	input[0].Text = "other"
	content.Lines()[0].Line = 2
	page.Lines()[0].OID = "b"
	if got := page.Lines()[0]; got.Line != 1 || got.Text != "one" || got.OID != "a" {
		t.Fatal(got)
	}
}

func TestBlameExportsRequireACommittedSelection(t *testing.T) {
	v := lineExports()
	if c, p := v.Content(cmdkernel.Target{}); c != "" || p != "" {
		t.Fatal(c, p)
	}
	row := feature.SelectionSummary{Kind: "blame", Path: "name", SelectedCount: 1, Commit: strings.Repeat("0", 40)}
	target := cmdkernel.Target{Facts: cmdkernel.Facts{feature.SelectionFact.Of(&row)}}
	if c, p := v.Content(target); c != "" || p != "name" {
		t.Fatal("uncommitted", c, p)
	}
	row.Commit = strings.Repeat("1", 40)
	target = cmdkernel.Target{Facts: cmdkernel.Facts{feature.SelectionFact.Of(&row)}}
	if c, p := v.Content(target); c != row.Commit || p != "name" {
		t.Fatal(c, p)
	}
}
