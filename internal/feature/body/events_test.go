package body

import (
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"

	"github.com/egoist/mygo/ui/editor"
)

func TestNativeDocumentEventsKeepTheOriginalOwnerAndPresenceFlags(t *testing.T) {
	input := ReaderInput{Page: "original", Repository: "r", Target: "new", Source: "doc", ProjectionToken: "frame"}
	for _, c := range []struct {
		mode, kind, side, first, last string
		diff, fail                    bool
		want                          EventKind
	}{
		{"control", "source", "", "", "", false, false, UseControl},
		{"comment.new", "diff", "new", "4", "9", true, false, CommentRange},
		{"comment.new", "diff", "new", "x", "9", true, true, 0},
		{"comment.new", "diff", "new", "4", "x", true, true, 0},
		{"copy.hunk", "source", "header", "", "", false, true, 0},
		{"copy.hunk", "diff", "raw", "", "", true, true, 0},
		{"copy.hunk", "diff", "section", "", "", true, false, CopySection},
		{"diff.expand", "diff", "", "", "", false, true, 0},
		{"diff.expand", "diff", "", "", "", true, false, ExpandSection},
		{"find", "source", "source", "", "", false, false, ReadText},
	} {
		e := ReaderEvent{Mode: c.mode, Source: "menu", Target: c.side, Line: c.first, Direction: c.last, Key: "original"}
		got, err := e.Interpret("doc", c.kind, c.diff)
		if (err != nil) != c.fail || !c.fail && got.Kind != c.want {
			t.Fatal(c, got, err)
		}
		switch got.Kind {
		case CommentRange:
			if got.First != 4 || got.Last != 9 {
				t.Fatal(got)
			}
		case CopySection:
			if got.CopyKind != "hunk-section" || got.Target != cmdkernel.Key([]string{"doc", "original"}) {
				t.Fatal(got)
			}
		}
	}
	if _, err := (ReaderEvent{Source: "foreign"}).Interpret("doc", "diff", true); err == nil {
		t.Fatal("foreign event")
	}
	for _, option := range []string{"", "caseSensitive", "wholeWord", "regexp", "inSelection"} {
		v, err := (ReaderEvent{HasLine: true, HasQuery: true, Option: option, Enabled: true}).Edit(input)
		if err != nil || !v.SendEmptyLine() || v.Query == nil || *v.Query != "" || v.Page != input.Page || v.ProjectionToken != input.ProjectionToken || v.Target != input.Target {
			t.Fatal(option, v, err)
		}
		for name, b := range map[string]*bool{"caseSensitive": v.CaseSensitive, "wholeWord": v.WholeWord, "regexp": v.Regexp, "inSelection": v.InSelection} {
			if (b != nil) != (name == option) || b != nil && !*b {
				t.Fatal(option, name, b)
			}
		}
	}
	if _, err := (ReaderEvent{Option: "other"}).Edit(input); err == nil || input.SendEmptyLine() {
		t.Fatal("unsupported option")
	}
	v := filebodyview.Values{OldFindKey: "old", NewGoToKey: "new"}
	if RecognizedField(&v, "") || RecognizedField(&v, "other") || !RecognizedField(&v, "new") || !RecognizedField(&v, "old") {
		t.Fatal("field not bound to the rendered side")
	}
	if v := input.FoldEdit(nil); v.Mode != "folds.set" || v.Folds != "[]" || v.Source != "doc" {
		t.Fatal("fold reset")
	}
	if FoldsChanged(false, "source", filebodyview.Snapshot{}, [][2]int{{1, 5}}) || !FoldsChanged(true, "source", filebodyview.Snapshot{}, [][2]int{{1, 5}}) {
		t.Fatal("provisional fold")
	}
}

func TestCommentReadingUsesSideSpecificPatchNumbers(t *testing.T) {
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 4, OldLines: 1, NewStart: 9, NewLines: 1, Lines: []string{"-a", "+b"}}}}
	model, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	s := New().WithModel(model)
	if _, ok := New().CommentReading("old", 4, filereading.DiffOptions{}); ok {
		t.Fatal("no document")
	}
	for _, c := range []struct {
		side string
		n    int
		want bool
	}{{"old", 4, true}, {"new", 9, true}, {"old", 9, false}, {"new", 4, false}} {
		if _, ok := s.CommentReading(c.side, c.n, filereading.DiffOptions{}); ok != c.want {
			t.Fatal(c)
		}
	}
}

func TestFeedbackRejectsStaleEditsAndSplitChanges(t *testing.T) {
	v := filebodyview.Values{Kind: "source", TextAvailable: true}
	model := filebodyview.Snapshot{}
	quiet := Feedback{}
	if !quiet.Passive(&v, model, nil) || quiet.Passive(&v, model, [][2]int{{2, 6}}) {
		t.Fatal("lost provisional folds")
	}
	for _, report := range []Feedback{{Actions: 1}, {Comments: 1}, {SplitPercent: 1}} {
		if report.Passive(&v, model, nil) {
			t.Fatal("dropped active report", report)
		}
	}
	if quiet.Acknowledges(0, 0) {
		t.Fatal("absent delivery")
	}
	report := Feedback{Delivery: 4, SplitPercent: 53.25}
	if report.Acknowledges(4, 3) || report.Acknowledges(3, 4) || !report.Acknowledges(4, 4) {
		t.Fatal("stale delivery")
	}
	if value, err := quiet.SplitValue(nil, 1); err != nil || value != "" {
		t.Fatal(value, err)
	}
	if _, err := report.SplitValue(&v, 0); err == nil {
		t.Fatal("source split")
	}
	v.Kind = "diff"
	if _, err := report.SplitValue(&v, 1); err == nil {
		t.Fatal("unified split")
	}
	if value, err := report.SplitValue(&v, 0); err != nil || value != "53.25" {
		t.Fatal(value, err)
	}
	v.Disabled = true
	if _, err := report.SplitValue(&v, 0); err == nil {
		t.Fatal("disabled split")
	}
	if _, err := OverlayRegion("unknown", false, false); err == nil {
		t.Fatal("unknown overlay")
	}
	if key, err := OverlayRegion("source", true, false); err != nil || key != "code" {
		t.Fatal(key, err)
	}
	if key, err := OverlayRegion("new", false, true); err != nil || key != "diff" {
		t.Fatal(key, err)
	}
}
