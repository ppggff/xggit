package commandui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"strings"
	"testing"
	"xggit/internal/commandview"
)

func TestOutputReplacementAndCloseReleasePrivateBodies(t *testing.T) {
	runtime := New()
	v := commandview.Values{Panel: commandview.Panel{Scene: "scene", Token: "panel", Open: true}, Output: commandview.Body{Loaded: true, ReadOnly: true, FontFamily: "monospace", FontSize: 11, TabSize: 4}}
	tt := ui.NewTester(func(c *ui.Context) { runtime.Panel(c, commandview.New(v, nil, nil)) }, 800, 700)
	for i := 0; i < 30; i++ {
		key := fmt.Sprint(i)
		v.Output.Identity, v.Output.Lifetime, v.Output.Text = key, key, key
		v.LiveBodies = []string{key}
		tt.Frame()
		if len(runtime.panel.readers) != 1 || runtime.panel.readers[key] == nil {
			t.Fatal("replaced result retained native body", i, len(runtime.panel.readers))
		}
	}
	runtime.Release("foreign")
	if len(runtime.panel.readers) != 1 {
		t.Fatal("foreign close released active component")
	}
	runtime.Release("scene")
	if len(runtime.panel.readers) != 0 {
		t.Fatal("closed scene retained native text")
	}
}
func TestDraftLifetimeRetainsOnlyLiveNativeUndo(t *testing.T) {
	runtime, v, _, tt := sourceComponentFixture(t)
	first := runtime.library.readers["editor-1"]
	v.LiveBodies = []string{"editor-1", "editor-2"}
	v.Source.Lifetime, v.Source.Identity = "editor-2", "body-2"
	tt.Frame()
	if len(runtime.library.readers) != 2 {
		t.Fatal("switch erased active draft Undo")
	}
	v.Source.Lifetime, v.Source.Identity = "editor-1", "body-1"
	tt.Frame()
	if runtime.library.readers["editor-1"] != first {
		t.Fatal("return rebuilt live native editor")
	}
	v.LiveBodies = []string{"editor-1"}
	tt.Frame()
	if len(runtime.library.readers) != 1 {
		t.Fatal("discarded draft retained editor")
	}
	v.Library.Scene = "replacement-store"
	tt.Frame()
	if len(runtime.library.readers) != 1 || runtime.library.readers["editor-1"] == first {
		t.Fatal("new store adopted original native Undo")
	}
}

func TestCommandOutputWrapUpdatesMountedReadOnlyEditor(t *testing.T) {
	r := New()
	body := commandview.Body{Identity: "result", Lifetime: "result", Loaded: true, ReadOnly: true, Text: "a long JSON result", FontFamily: "monospace", FontSize: 12}
	v := commandview.Values{LiveBodies: []string{"result"}, Panel: commandview.Panel{Scene: "test", Token: "panel", Open: true}, Output: body}
	tt := ui.NewTester(func(c *ui.Context) { r.Panel(c, commandview.New(v, nil, nil)) }, 640, 480)
	reader := r.panel.readers["result"].editor
	for _, wrap := range []bool{false, true, false} {
		v.Output.WrapOutput = wrap
		tt.Frame()
		if r.panel.readers["result"].editor != reader || reader.SoftWrap != wrap || !reader.ReadOnly || reader.Buffer.String() != body.Text {
			t.Fatal("result editor changed content or lost its wrap mode", wrap)
		}
	}
	source, editable, _, editTester := sourceComponentFixture(t)
	for _, wrap := range []bool{false, true} {
		editable.Source.WrapOutput = wrap
		editTester.Frame()
		if !source.library.readers["editor-1"].editor.SoftWrap {
			t.Fatal("output preference affected editable definition")
		}
	}
}

func TestOutputResizeKeepsSameFindSelection(t *testing.T) {
	r := New()
	prefix := strings.Repeat("line\n", 14)
	body := commandview.Body{Identity: "result", Lifetime: "result", Loaded: true, ReadOnly: true, Text: prefix + "needle", FontFamily: "monospace", FontSize: 12}
	body.FindKey = "result-find"
	body.Reading.FindOpen = true
	body.Reading.Find = "needle"
	body.Reading.Selections = []editor.Selection{{Anchor: len(prefix), Head: len(prefix) + 6}}
	v := commandview.Values{LiveBodies: []string{"result"}, Panel: commandview.Panel{Scene: "test", Token: "panel", Open: true}, Output: body}
	tt := ui.NewTester(func(c *ui.Context) { r.Panel(c, commandview.New(v, nil, nil)) }, 830, 610)
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
	tt.SetSize(620, 405)
	for i := 0; i < 12; i++ {
		tt.Frame()
	}
	ed := r.panel.readers["result"].editor
	rect, ok := ed.Rect(ed.Cursor())
	if !ok || rect.Y < 0 || float64(rect.Y+rect.H) > ed.ViewportHeight()+1 || ed.Selection() != body.Reading.Selections[0] {
		t.Fatal("current match moved or disappeared", rect, ed.ViewportHeight(), ed.Selection())
	}
}
