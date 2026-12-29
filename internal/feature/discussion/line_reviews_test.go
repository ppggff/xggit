package discussion

import (
	"slices"
	"strings"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/workingcommentread"
)

func TestReviewLinesKeepStoredAnchorWhenWorkingLocationMoves(t *testing.T) {
	c := lineContent()
	old, err := c.Line("old", 5, 6)
	if err != nil {
		t.Fatal(err)
	}
	next, err := c.Line("new", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	foreign := next
	foreign.Path = "elsewhere"
	stored := Published{state: collaboration.State{Threads: map[string]collaboration.Thread{
		"old": {ID: "old", Space: "work", Anchor: old}, "new": {ID: "new", Space: "work", Anchor: next}, "foreign": {ID: "foreign", Space: "work", Anchor: foreign},
	}}}
	draft := next
	draft.Line = 40
	draft.EndLine = 42
	in := LineReviews{Space: "work", Path: c.Path, Editing: collaboration.AnchorEditor(draft), Fresh: c.Line,
		Working: WorkingRows{byID: map[string]workingcommentread.Location{"old": {Line: 12, End: 13}}},
		Displayed: func(_ collaboration.Anchor, v workingcommentread.Location) (workingcommentread.Location, bool) {
			return v, v.Line != 0
		},
		Retain: func(a collaboration.Anchor) bool { return a.Line == 40 },
	}
	out := stored.ReviewLines(in)
	if len(out) != 3 || !slices.IsSortedFunc(out, func(a, b ReviewLine) int { return strings.Compare(a.Key, b.Key) }) {
		t.Fatal("omitted or unordered review", out)
	}
	labels := map[string]string{}
	for _, line := range out {
		row := line.View(collaborationview.Model{}, func(s string) string { return s })
		if row.Key != collaboration.AnchorEditor(line.Anchor) || row.Line != line.last {
			t.Fatal("label changed edit identity")
		}
		labels[row.Key] = row.Model.Label
	}
	if labels[collaboration.AnchorEditor(old)] != "旧 L12–L13" || labels[collaboration.AnchorEditor(next)] != "新 L8" || labels[in.Editing] != "新 L40–L42" {
		t.Fatal(labels)
	}
	in.Retain = func(collaboration.Anchor) bool { return false }
	if len(stored.ReviewLines(in)) != 2 {
		t.Fatal("expired draft reappeared")
	}
}
