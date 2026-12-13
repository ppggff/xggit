package searchui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"xggit/internal/searchcommand"
	"xggit/internal/searchview"
)

func fixtureFrame() searchview.Snapshot {
	rows := []searchview.Row{}
	for i := 0; i < 180; i++ {
		rows = append(rows, searchview.Row{Path: fmt.Sprintf("file-%03d.go", i), Line: i + 1, Text: fmt.Sprintf("target %d", i), Ranges: []searchview.TextRange{{Start: 0, End: 6}}})
	}
	document := searchview.NewDocument(searchview.DocumentValues{ID: "document", Revision: "abcd", Subset: true}, rows)
	return searchview.New(searchview.Values{Scene: "scene", Token: "frame", SelectionToken: "selected:1", SelectedRow: 0, Ready: true, Files: 180}, searchview.Style{ContextFont: "monospace", ContextFontSize: 13, HashLength: 9}, document, searchview.Reading{Version: 1, Split: 60}, []int{0}, nil, nil, nil, []searchview.Label{{Key: "results", Text: "Results"}, {Key: "counts", Text: "%d files, %d hits"}}, nil)
}
func TestNativeSearchCandidateEmitsCompactIntentWithoutAppliedStateWrite(t *testing.T) {
	frame := fixtureFrame()
	first, second := New(), New()
	var selected []searchview.Selection
	commands := searchcommand.Bind(func(intent searchview.Selection) searchcommand.SelectionResult {
		selected = append(selected, intent)
		return searchcommand.SelectionResult{Accepted: true}
	}, nil, nil)
	tt := ui.NewTester(func(c *ui.Context) { first.Render(c, frame, commands); first.Focus(c, "scene", "results") }, 900, 400)
	ui.NewTester(func(c *ui.Context) { second.Render(c, frame, commands) }, 900, 400)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if len(selected) != 1 || selected[0].Cursor != 2 || selected[0].Projection != "document" || selected[0].Base != "selected:1" || frame.Selected()[0] != 0 || second.panes["scene"].cursor != 0 {
		t.Fatal("native candidate leaked or failed original finite intent", selected)
	}
	p := first.panes["scene"]
	p.selected.Clear()
	p.selected.Add(1)
	p.selected.Add(3)
	p.cursor = 2
	intent := p.selection("", "button")
	if intent.Cursor != 3 || intent.Mode != "ranges" || len(intent.Ranges) != 3 {
		t.Fatal("selection lost compact difference", intent)
	}
	result, ok := tt.Find("Results")
	if !ok {
		t.Fatal("no actual native table")
	}
	tt.Scroll(result.X+result.W-20, result.Y+result.H/2, 0, 200)
	tt.Frame()
	one, _ := first.Source("scene").Read()
	other, _ := second.Source("scene").Read()
	if one.Position.Row <= 0 || other.Position.Row != 0 {
		t.Fatal("scroll leaked between native instances", one.Position, other.Position)
	}
	first.ReleaseScenes(nil)
	if _, ok := first.Source("scene").Read(); ok {
		t.Fatal("released scene retained native posture")
	}
}

func TestContextWrapReflowsHighlightedLine(t *testing.T) {
	frame := fixtureFrame()
	v, style := frame.Values(), frame.Style()
	v.ContextReady, v.ContextTitle = true, "Context"
	rows := []searchview.Row{{Line: 7, Text: strings.Repeat("long_code_文本", 10), Ranges: []searchview.TextRange{{Start: 0, End: 4}}}, {Line: 8, Text: "next context row"}}
	p := native{}
	tt := ui.NewTester(func(c *ui.Context) {
		p.frame = searchview.New(v, style, frame.Document(), frame.Reading(), nil, rows, nil, nil, nil, nil)
		p.context(c)
	}, 340, 400)
	y := func() float32 {
		t.Helper()
		tt.Frame()
		rect, ok := tt.Find("next context row")
		if !ok {
			t.Fatal("next context row missing")
		}
		return rect.Y
	}
	before := y()
	style.WrapContext = true
	if after := y(); after <= before+style.ContextFontSize {
		t.Fatalf("context line did not wrap: %v => %v", before, after)
	}
	style.WrapContext = false
	if after := y(); after != before {
		t.Fatal("context line did not shrink", after, before)
	}
}

func TestContextHitRevealedOnceAndManualReadingPreserved(t *testing.T) {
	frame := fixtureFrame()
	v, style := frame.Values(), frame.Style()
	v.ContextReady, v.ContextTitle, v.ContextID, v.ContextLine = true, "a.go:10", "hit-10", 10
	style.WrapContext = true
	rows := []searchview.Row{{Line: 9, Text: strings.Repeat("before ", 200)}, {Line: 10, Text: "target row", Ranges: []searchview.TextRange{{Start: 0, End: 6}}}}
	r := New()
	tt := ui.NewTester(func(c *ui.Context) {
		r.Render(c, searchview.New(v, style, frame.Document(), frame.Reading(), nil, rows, nil, nil, nil, nil), searchcommand.Client{})
	}, 540, 400)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	p := r.panes[v.Scene]
	if p.contextScroll.Y <= 0 {
		t.Fatal("lost hit below wrapped prefix")
	}
	tt.Scroll(260, 340, 0, -4000)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if p.contextScroll.Y != 0 {
		t.Fatal("manual scroll reset", p.contextScroll.Y)
	}
	style.WrapContext = false
	v.ContextID = "hit-11"
	rows[1].Text = strings.Repeat("before ", 30) + "target row"
	start := len(rows[1].Text) - 10
	rows[1].Ranges = []searchview.TextRange{{Start: start, End: start + 6}}
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	if p.contextScroll.X <= 0 {
		t.Fatal("lost unwrapped hit", p.contextScroll)
	}
}
