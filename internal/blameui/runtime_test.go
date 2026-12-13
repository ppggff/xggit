package blameui

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/blameview"
)

func fixtureFrame() blameview.Snapshot {
	rows := []blameview.Row{}
	for i := 1; i <= 160; i++ {
		rows = append(rows, blameview.Row{Line: i, OID: strings.Repeat("a", 40), Author: "Author", Text: fmt.Sprintf("line %d\t text", i), Navigable: true})
	}
	document := blameview.NewDocument(blameview.DocumentValues{ID: "original", Path: "a.go", Revision: strings.Repeat("b", 40)}, rows)
	return blameview.New(blameview.Values{Scene: "scene", Token: "frame:1", Selected: 0, Ready: true}, blameview.Options{Font: "monospace", FontSize: 12, TabSize: 4, HashLength: 8}, document, blameview.Reading{Version: 1}, []blameview.Label{{Key: "list", Text: "Blame list"}, {Key: "basename", Text: "a.go"}, {Key: "previous", Text: "Previous group"}, {Key: "next", Text: "Next group"}, {Key: "open", Text: "Open selected"}}, nil)
}
func TestNativeTableOwnsSelectionAndScrollAndReportsOriginalIntent(t *testing.T) {
	frame := fixtureFrame()
	first, second := New(), New()
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := first.Render(c, frame)
		if report.Error != "" {
			t.Fatal(report.Error)
		}
		actions = append(actions, report.Actions...)
		first.Focus(c, "scene")
	}, 800, 300)
	ui.NewTester(func(c *ui.Context) {
		if report := second.Render(c, frame); report.Error != "" {
			t.Fatal(report.Error)
		}
	}, 800, 300)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	found := false
	for _, action := range actions {
		if action.Kind == "select" && action.Line == 2 && action.Token == "frame:1" && action.DocumentID == "original" {
			found = true
		}
	}
	if !found || frame.Values().Selected != 0 || second.panes["scene"].candidate != 0 {
		t.Fatal("native selection was shared or bypassed finite intent", actions)
	}
	list, ok := tt.Find("Blame list")
	if !ok {
		t.Fatal("missing actual native table")
	}
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 120)
	tt.Frame()
	got, _ := first.Source("scene").Read()
	other, _ := second.Source("scene").Read()
	if got.Position.Row <= 0 || other.Position.Row != 0 {
		t.Fatal("private native scroll did not remain local", got.Position, other.Position)
	}
	first.ReleaseScenes(nil)
	if _, ok := first.Source("scene").Read(); ok {
		t.Fatal("released scene retained native authority")
	}
}
func TestNativeBlameLateIntentCannotAcquireReplacementDocument(t *testing.T) {
	runtime := New()
	frame := fixtureFrame()
	ui.NewTester(func(c *ui.Context) { runtime.Render(c, frame) }, 800, 300)
	old := candidate(frame, "open", "button", 3)
	n := runtime.panes["scene"]
	replacement := blameview.NewDocument(blameview.DocumentValues{ID: "replacement"}, []blameview.Row{{Line: 1, OID: strings.Repeat("c", 40)}})
	next := blameview.New(frame.Values(), frame.Options(), replacement, frame.Reading(), nil, nil)
	if err := n.mount(next); err != "" {
		t.Fatal(err)
	}
	n.send(old)
	if len(n.actions) != 0 {
		t.Fatal("late intent acquired replacement model")
	}
}

func TestNativeBlameDeliveryRequiresPaintAndNewSnapshotCancelsUnpaintedReveal(t *testing.T) {
	frame := fixtureFrame()
	values := frame.Values()
	values.Delivery = blameview.Delivery{Version: 2, Row: 140}
	reading := frame.Reading()
	reading.Version = 2
	frame = blameview.New(values, frame.Options(), frame.Document(), reading, nil, nil)
	runtime := New()
	n := &native{}
	if err := n.mount(frame); err != "" {
		t.Fatal(err)
	}
	if n.deliveryConsumed != 0 || n.deliveryPending != 2 {
		t.Fatal("mount acknowledged an unpainted reveal")
	}
	// A newer direct snapshot must clear the SDK's private pending ScrollTo.
	values.Delivery = blameview.Delivery{}
	reading.Version = 3
	reading.Position = stdwidgets.ListPosition{Row: 25, Offset: 2}
	restored := blameview.New(values, frame.Options(), frame.Document(), reading, nil, nil)
	if err := n.mount(restored); err != "" {
		t.Fatal(err)
	}
	runtime.panes[values.Scene] = n
	tt := ui.NewTester(func(c *ui.Context) { runtime.Render(c, restored) }, 800, 300)
	tt.Frame()
	report, _ := runtime.Source(values.Scene).Read()
	if report.Position != reading.Position || report.DeliveryConsumed != 0 {
		t.Fatal("old reveal displaced newer snapshot", report)
	}
	tt = ui.NewTester(func(c *ui.Context) { runtime.Render(c, frame) }, 800, 300)
	tt.Frame()
	report, _ = runtime.Source(values.Scene).Read()
	if report.DeliveryConsumed != 2 || report.Position.Row < 100 {
		t.Fatal("actual draw did not consume requested row reveal", report)
	}
}
func TestNativeBlameLinkKeepsFullOriginalOIDAndSourceText(t *testing.T) {
	frame := fixtureFrame()
	row, _ := frame.Document().Row(0)
	row.Text = "func Value() string"
	row.OID = strings.Repeat("abcde", 8)
	document := blameview.NewDocument(blameview.DocumentValues{ID: "link"}, []blameview.Row{row})
	frame = blameview.New(frame.Values(), frame.Options(), document, frame.Reading(), nil, nil)
	runtime := New()
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { report := runtime.Render(c, frame); actions = append(actions, report.Actions...) }, 800, 250)
	if err := tt.Click(row.OID[:8]); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	opens := 0
	for _, action := range actions {
		if action.Kind == "open" {
			opens++
			if action.OID != row.OID || action.Line != row.Line || action.DocumentID != "link" {
				t.Fatal("link lost original full target", action)
			}
		}
	}
	if opens != 2 || !tt.HasText(row.Text) {
		t.Fatal("native link click/Enter or source lost", actions)
	}
}

func TestBlameWrapChangesRowHeightWithoutChangingLine(t *testing.T) {
	frame := fixtureFrame()
	opts := frame.Options()
	line := strings.Repeat("長い行abc ", 16)
	rows := []blameview.Row{{Line: 1, Text: line}, {Line: 2, Text: "next logical line"}}
	document := blameview.NewDocument(frame.Document().Values(), rows)
	r := New()
	tt := ui.NewTester(func(c *ui.Context) {
		r.Render(c, blameview.New(frame.Values(), opts, document, frame.Reading(), nil, nil))
	}, 380, 400)
	y := func() float32 {
		t.Helper()
		tt.Frame()
		tt.Frame()
		rect, ok := tt.Find("next logical line")
		if !ok {
			t.Fatal("missing second logical line")
		}
		return rect.Y
	}
	original := y()
	opts.Wrap = true
	if wrapped := y(); wrapped <= original+opts.FontSize {
		t.Fatalf("Blame row did not grow: %v => %v", original, wrapped)
	}
	opts.Wrap = false
	if restored := y(); restored != original {
		t.Fatal("Blame row did not shrink", restored, original)
	}
}

func TestBlameWrapRetainsVisibleSelectionAcrossResize(t *testing.T) {
	frame := fixtureFrame()
	v, opts, reading := frame.Values(), frame.Options(), frame.Reading()
	opts.Wrap = true
	v.Selected = 45
	v.Delivery = blameview.Delivery{Version: reading.Version, Row: 45}
	var rows []blameview.Row
	for i := 1; i <= 75; i++ {
		rows = append(rows, blameview.Row{Line: i, Text: fmt.Sprintf("option %d = %s", i, strings.Repeat("word ", 12))})
	}
	doc := blameview.NewDocument(frame.Document().Values(), rows)
	r := New()
	tt := ui.NewTester(func(c *ui.Context) { r.Render(c, blameview.New(v, opts, doc, reading, nil, nil)) }, 980, 670)
	visible := func() bool {
		for i := 0; i < 12; i++ {
			tt.Frame()
		}
		lo, hi := r.panes[v.Scene].list.Visible()
		return lo <= 45 && hi >= 45
	}
	if !visible() {
		t.Fatal("initial selection offscreen")
	}
	tt.SetSize(440, 335)
	if !visible() {
		t.Fatal("resize lost current line")
	}
	tt.Scroll(350, 220, 0, -5000)
	if visible() {
		t.Fatal("manual scrolling could not leave current line")
	}
	tt.SetSize(410, 320)
	if visible() {
		t.Fatal("resize jumped to intentionally hidden selection")
	}
}
