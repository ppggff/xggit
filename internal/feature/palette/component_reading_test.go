package palette

import (
	"math"
	"testing"

	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func TestReadingReportsStayWithTheMountedDocument(t *testing.T) {
	p := State{open: true, readingVersion: 2}
	if name, version, err := BodyBinding("command-output", p, Book{}); err != nil || version != 2 || name != "" {
		t.Fatal(name, version, err)
	}
	if _, _, err := BodyBinding("definition", p, Book{}); err == nil {
		t.Fatal("unmounted draft")
	}
	source := "first\r\nsecond"
	d := &Draft{ID: "draft", Source: &source, readerEpoch: 8}
	b := Book{editing: d.ID, drafts: map[string]*Draft{d.ID: d}}
	if id, version, err := BodyBinding("definition", p, b); err != nil || id != d.ID || version != 8 {
		t.Fatal(id, version, err)
	}
	idx := DefinitionIndex(d, nil)
	source = "first\nsecond"
	if DefinitionIndex(d, idx) != idx {
		t.Fatal("line endings reset editor")
	}
	source = "changed"
	if DefinitionIndex(d, idx) == idx {
		t.Fatal("old text reused")
	}
	if _, err := PlacedReading(stdreader.ReadingState{}, stdreader.ReadingState{Y: -1}, source); err == nil {
		t.Fatal("negative scroll")
	}
	if v, err := PlacedReading(stdreader.ReadingState{}, stdreader.ReadingState{Y: 7}, source); err != nil || v.Y != 7 {
		t.Fatal(v, err)
	}
	scene := func() string { return "x" }
	valid := commandview.Reading{Version: 2, Y: 21}
	if moved := p.CaptureScroll("x", scene, valid); moved.Scroll() != valid || p.Scroll() == valid {
		t.Fatal("panel lost isolation")
	}
	l := Library{open: true, listVersion: 2, detailsVersion: 1}
	next := l.CaptureScroll("x", scene, valid, valid)
	if next.list != valid || next.details == valid || l.CaptureScroll("other", scene, valid, valid) != l {
		t.Fatal(next)
	}
	valid.Version = 1
	if l.CaptureScroll("x", scene, valid, valid).details != valid {
		t.Fatal("detail was not captured")
	}
	for _, bad := range []float32{-1, float32(math.Inf(1)), float32(math.NaN())} {
		if ValidScroll(commandview.Reading{X: bad}, 0) || ValidScroll(commandview.Reading{Y: bad}, 0) {
			t.Fatal(bad)
		}
	}
}

func TestNativePlacementAndEditKeepTheirOwnTextRules(t *testing.T) {
	text := readingcontrol.NewText("text")
	original := commandview.Body{Identity: "id", Lifetime: "life", ReadingVersion: 7, Text: "text"}
	input := commandui.BodyReading{Identity: "id", Lifetime: "life", ReadingVersion: 7, InputVersion: 11, Text: "text"}
	for i := 0; i < 5; i++ {
		observed := input
		switch i {
		case 1:
			observed.Identity = "old"
		case 2:
			observed.Lifetime = "previous"
		case 3:
			observed.ReadingVersion++
		case 4:
			observed.Text = "new"
		}
		if MatchesBody(observed, "life", "id", 7, text) != (i == 0) || MatchesEdit(&original, observed) != (i == 0 || i == 4) {
			t.Fatalf("unexpected observation %d", i)
		}
	}
	input.Text = "candidate"
	for _, accepted := range []bool{false, true} {
		out := EditOutcome(input, &Draft{readerEpoch: 8, nativeRejectSerial: 2}, commandview.SourceOutcome{Identity: "new", Scene: "editor", Text: "committed", Accepted: accepted})
		if out.Accepted != accepted || out.Scene != "editor" || out.Identity != "new" || out.Text != "committed" || out.Lifetime != "life" || out.BeforeIdentity != "id" || out.Candidate != "candidate" || out.InputVersion != 11 || out.ReadingVersion != 8 || out.ResetSerial != 2 {
			t.Fatal(out)
		}
	}
}
