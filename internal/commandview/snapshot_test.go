package commandview

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui/editor"
	"testing"
)

func TestSnapshotCopiesNestedCommandContainersAndNativeReading(t *testing.T) {
	reading := stdreader.ReadingState{Selections: []editor.Selection{{Head: 2}}, FindScope: []editor.Selection{{Head: 3}}, Folds: [][2]int{{0, 2}}}
	v := Values{LiveBodies: []string{"original"}, Panel: Panel{Commands: []Choice{{ID: "ui.state"}}, Fields: []Field{{Choices: []Choice{{ID: "one"}}, Suggestions: []Choice{{ID: "two"}}}}}, Library: Library{Rows: []Row{{ID: "row"}}, Kinds: []Choice{{ID: "kind"}}, Sources: []Choice{{ID: "source"}}, Information: []Line{{Text: "line"}}}, Source: Body{Reading: reading, Notes: []Note{{Message: "original"}}}, Output: Body{Reading: reading}}
	labels := map[string]string{"label": "original"}
	s := New(v, nil, labels)
	v.LiveBodies[0] = "mutated"
	v.Source.Reading.Selections[0].Head = 999
	labels["label"] = "mutated"
	got := s.Values()
	got.Panel.Commands[0].ID = "mutated"
	got.Panel.Fields[0].Choices[0].ID = "mutated"
	got.Panel.Fields[0].Suggestions[0].ID = "mutated"
	got.Library.Rows[0].ID = "mutated"
	got.Library.Kinds[0].ID = "mutated"
	got.Library.Sources[0].ID = "mutated"
	got.Library.Information[0].Text = "mutated"
	got.Source.Notes[0].Message = "mutated"
	got.Output.Reading.Folds[0][0] = 999
	got.Source.Reading.FindScope[0].Head = 999
	after := s.Values()
	if after.LiveBodies[0] != "original" || after.Source.Reading.Selections[0].Head != 2 || after.Panel.Commands[0].ID != "ui.state" || after.Panel.Fields[0].Choices[0].ID != "one" || after.Panel.Fields[0].Suggestions[0].ID != "two" || after.Library.Rows[0].ID != "row" || after.Library.Kinds[0].ID != "kind" || after.Library.Sources[0].ID != "source" || after.Library.Information[0].Text != "line" || after.Source.Notes[0].Message != "original" || after.Output.Reading.Folds[0][0] != 0 || after.Source.Reading.FindScope[0].Head != 3 || s.Text("label") != "original" {
		t.Fatal("projection leaked a shared container", after)
	}
}
