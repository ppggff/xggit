package readingcontrol

import "xggit/internal/stdreader"

import (
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestTextPlansPublishOnlyReturnedValuesAndQueryIsDetached(t *testing.T) {
	text := NewText("cat 猫\ncat\nend\n")
	before := stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 0, Head: 0}}}
	query := "cat"
	after, err := text.Plan(before, Request{Mode: "find", Query: &query})
	if err != nil || after.Find != "cat" || !after.FindOpen || !reflect.DeepEqual(before.Selections, []editor.Selection{{Anchor: 0, Head: 0}}) || before.FindOpen {
		t.Fatal("plan changed its owner input", before, after, err)
	}
	view := text.View(after)
	if view.Matches != 2 || view.LineCount != 4 || view.FindError != "" {
		t.Fatal("actual text query", view)
	}
	view.Reading.Selections[0].Head = 999
	if after.Selections[0].Head == 999 || text.View(after).Reading.Selections[0].Head == 999 || text.String() != "cat 猫\ncat\nend\n" {
		t.Fatal("query leaked reading or editable text")
	}
	invalid, err := text.Plan(after, Request{Mode: "goto.apply", Line: "-", HasLine: true})
	if err == nil || !invalid.GoToOpen || invalid.GoToText != "-" || after.GoToOpen {
		t.Fatal("invalid draft prefix or source changed", invalid, err)
	}
	valid, err := text.Plan(invalid, Request{Mode: "goto.apply", Line: "3", HasLine: true})
	if err != nil || valid.GoToOpen || text.View(valid).Cursor.Line != 2 {
		t.Fatal("actual goto transition", valid, err)
	}
}

func TestTextReadingCloneOwnsAllMutableContainers(t *testing.T) {
	value := stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 1, Head: 2}}, FindScope: []editor.Selection{{Anchor: 1, Head: 2}}, Folds: [][2]int{{1, 3}}, GoToOrigin: &stdreader.ReadingOrigin{Y: 2}}
	copy := CloneReading(value)
	copy.Selections[0].Head = 90
	copy.FindScope[0].Anchor = 90
	copy.Folds[0][0] = 90
	copy.GoToOrigin.Y = 90
	if value.Selections[0].Head != 2 || value.FindScope[0].Anchor != 1 || value.Folds[0][0] != 1 || value.GoToOrigin.Y != 2 {
		t.Fatal("shared snapshot containers", value)
	}
}

func BenchmarkTextFindViewOneMiB(b *testing.B) {
	text := NewText(strings.Repeat("ordinary log line and needle\n", 40000))
	reading := stdreader.ReadingState{FindOpen: true, Find: "needle", Selections: []editor.Selection{{Anchor: 0, Head: 0}}}
	text.View(reading)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if text.View(reading).Matches != 40000 {
			b.Fatal("wrong actual match count")
		}
	}
}

func TestTextDerivedSearchInvalidatesForOptionsAndSelectionAndDetachesScope(t *testing.T) {
	text := NewText("Cat cat\ncat\n")
	reading := stdreader.ReadingState{FindOpen: true, Find: "cat", Selections: []editor.Selection{{Anchor: 0, Head: 7}}}
	if got := text.View(reading); got.Matches != 3 {
		t.Fatal(got)
	}
	reading.CaseSensitive = true
	if got := text.View(reading); got.Matches != 2 {
		t.Fatal(got)
	}
	reading.InSelection = true
	scope := text.View(reading)
	if scope.Matches != 1 || len(scope.Reading.FindScope) != 1 {
		t.Fatal("implicit scope", scope)
	}
	scope.Reading.FindScope[0].Head = 90
	reading.Y = 120
	if got := text.View(reading); got.Matches != 1 || got.Reading.FindScope[0].Head != 7 || got.Reading.Y != 120 {
		t.Fatal("cached scope aliases output or freezes geometry", got)
	}
	reading.Selections = []editor.Selection{{Anchor: 8, Head: 11}}
	if got := text.View(reading); got.Matches != 1 || got.Current != 0 || got.Reading.FindScope[0].Anchor != 8 {
		t.Fatal("selection cache is stale", got)
	}
	reading.Regex = true
	reading.Find = "["
	if got := text.View(reading); got.FindError == "" {
		t.Fatal("invalid regex hidden", got)
	}
	reading.Regex = false
	if got := text.View(reading); got.FindError != "" || got.Matches != 0 {
		t.Fatal("error cache stale after option change", got)
	}
}
