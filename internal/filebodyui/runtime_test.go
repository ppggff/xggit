package filebodyui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
	"xggit/internal/stdreader"
)

func TestNativeReadersOwnBuffersAndUseOriginalGitChanges(t *testing.T) {
	patch := editor.FilePatch{OldName: "a.go", NewName: "a.go", Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 2, Lines: []string{" unchanged", "-old", "+new"}}}}
	document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "unchanged\nnew\n", SourcePath: "a.go", HasPatch: true, FullPatch: true}, patch, []editor.PatchHunk{{OldStart: 2, OldLines: 1, NewStart: 2, NewLines: 1, Section: "Git original section"}})
	values := filebodyview.Values{Scene: "original", DocumentID: "document:1", Kind: "diff", TextAvailable: true}
	frame := filebodyview.New(values, filebodyview.Options{Layout: 0, ContextLines: 3, ExpansionLines: 20, SourceWrap: true}, filebodyview.Reading{}, document)
	first, second := New(), New()
	ui.NewTester(func(c *ui.Context) {
		if r := first.RenderText(c, frame); r.Error != "" {
			t.Fatal(r.Error)
		}
	}, 600, 400)
	ui.NewTester(func(c *ui.Context) {
		if r := second.RenderText(c, frame); r.Error != "" {
			t.Fatal(r.Error)
		}
	}, 600, 400)
	a, b := first.readers[values.Scene], second.readers[values.Scene]
	if !b.code.SoftWrap || b.diff.Wrap {
		t.Fatal("mount lost distinct source and Diff wrap modes")
	}
	if !b.code.ReadOnly || b.diff.Editable || b.diff.HunkActions || b.diff.NoLineNumbers || b.diff.Layout != editor.DiffLayout(frame.Options().Layout) {
		t.Fatal("native reader enabled editing or lost old/new gutters")
	}
	if a.diff == b.diff || a.diff.Old == b.diff.Old || a.diff.New == b.diff.New || a.code == b.code || a.code.Buffer == b.code.Buffer {
		t.Fatal("native owners share writable buffers")
	}
	a.code.Buffer.Set("private component edit")
	if b.code.Buffer.String() != "unchanged\nnew\n" || document.Values().Source != "unchanged\nnew\n" {
		t.Fatal("native buffer wrote source document")
	}
	ranges := b.diff.HunkHeaders()
	if len(ranges) != 1 || ranges[0] != "@@ -2,1 +2,1 @@ Git original section" {
		t.Fatal("original Git metadata was recomputed", ranges)
	}
}

func TestImagePostureChangesOnlyWithAcceptedSnapshotRevision(t *testing.T) {
	values := filebodyview.Values{Scene: "image", DocumentID: "pixels:1", Kind: "image", ReadingVersion: 1}
	frame := filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, filebodyview.Document{}).WithSurface(filebodyview.Surface{ImageX: 10, ImageY: 20})
	n := &native{}
	if err := n.mount(frame); err != "" {
		t.Fatal(err)
	}
	n.imageScroll.X, n.imageScroll.Y = 30, 40
	if err := n.mount(frame); err != "" || n.imageScroll.X != 30 || n.imageScroll.Y != 40 {
		t.Fatal("repeated projection replaced native scroll posture")
	}
	values.ReadingVersion++
	frame = filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, filebodyview.Document{}).WithSurface(filebodyview.Surface{ImageX: 5, ImageY: 8})
	if err := n.mount(frame); err != "" || n.imageScroll.X != 5 || n.imageScroll.Y != 8 {
		t.Fatal("accepted snapshot failed to restore image posture")
	}
}
func TestNativeMissingPatchFailsWithoutFallbackAndReadingIsDetached(t *testing.T) {
	runtime := New()
	values := filebodyview.Values{Scene: "scene", DocumentID: "doc", Kind: "diff"}
	frame := filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, filebodyview.Document{})
	ui.NewTester(func(c *ui.Context) {
		if report := runtime.RenderText(c, frame); report.Error == "" {
			t.Fatal("missing patch silently compared ambient buffers")
		}
	}, 500, 300)
	values.DocumentID = "doc:source"
	values.Kind = "source"
	values.TextAvailable = true
	document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "one\ntwo\n", SourcePath: "a.go"}, editor.FilePatch{}, nil)
	reading := filebodyview.Reading{Code: stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 0, Head: 3}}}}
	frame = filebodyview.New(values, filebodyview.Options{}, reading, document)
	ui.NewTester(func(c *ui.Context) { runtime.RenderText(c, frame) }, 500, 300)
	report, ok := runtime.Reading("scene")
	if !ok || len(report.Reading.Code.Selections) != 1 {
		t.Fatal("missing private native reading")
	}
	report.Reading.Code.Selections[0].Head = 99
	next, _ := runtime.Reading("scene")
	if next.Reading.Code.Selections[0].Head != 3 {
		t.Fatal("reading report leaked native selection")
	}
}
func TestReaderShortcutsReportOriginalIntentWithoutApplyingFind(t *testing.T) {
	for _, kind := range []string{"source", "diff"} {
		t.Run(kind, func(t *testing.T) {
			document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "old\nnew\n", SourcePath: "a.go", HasPatch: true, FullPatch: true}, editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 2, Lines: []string{" old", "-old", "+new"}}}}, []editor.PatchHunk{{OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 2, Section: "Git source"}})
			values := filebodyview.Values{Scene: "scene", Token: "original", DocumentID: "doc:1", Kind: kind, TextAvailable: true}
			frame := filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, document)
			runtime := New()
			var actions []ReaderAction
			tt := ui.NewTester(func(c *ui.Context) {
				report := runtime.RenderText(c, frame)
				actions = append(actions, report.Actions...)
			}, 600, 400)
			if !runtime.Focus(values.Scene) {
				t.Fatal("private reader not focusable")
			}
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Frame()
			if len(actions) != 1 || actions[0].Mode != "find.open" || actions[0].Token != "original" || actions[0].DocumentID != "doc:1" {
				t.Fatal("shortcut lost finite original intent", actions)
			}
			reading, _ := runtime.Reading(values.Scene)
			if reading.Reading.Code.FindOpen || reading.Reading.Diff.Sides[0].FindOpen || reading.Reading.Diff.Sides[1].FindOpen {
				t.Fatal("native shortcut applied business find state")
			}
			values.Token = "replacement"
			values.ReadingVersion++
			frame = filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, document)
			tt.Frame()
			native := runtime.readers[values.Scene]
			count := len(native.actions)
			old := values
			old.Token = "original"
			native.shortcut(old, "source", ui.InputEvent{Kind: ui.InputKeyDown, Mods: ui.Cmd, Key: ui.KeyF})
			if len(native.actions) != count {
				t.Fatal("stale shortcut acquired replacement token")
			}
		})
	}
}
func TestFindControlsReportDraftWithoutWritingAppliedReader(t *testing.T) {
	document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "old\nnew\n", SourcePath: "a.go"}, editor.FilePatch{}, nil)
	values := filebodyview.Values{Scene: "scene", Token: "original", DocumentID: "doc", Kind: "source", TextAvailable: true}
	options := filebodyview.Options{ReaderLabels: filebodyview.ReaderLabels{FindText: "Find query", CloseFind: "Close find", CaseSensitive: "Case", WholeWord: "Whole", Regexp: "Regex", InSelection: "Selection", Previous: "Previous", Next: "Next"}}
	reading := filebodyview.Reading{Code: stdreader.ReadingState{FindOpen: true, Find: "old"}}
	frame := filebodyview.New(values, options, reading, document)
	runtime := New()
	var actions []ReaderAction
	tt := ui.NewTester(func(c *ui.Context) {
		report := runtime.RenderText(c, frame)
		actions = append(actions, report.Actions...)
	}, 600, 450)
	if err := tt.Click("Find query"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("new")
	found := false
	for _, action := range actions {
		if action.Mode == "find.edit" && action.HasQuery && action.Query == "new" && action.Token == "original" {
			found = true
		}
	}
	if !found || runtime.readers["scene"].code.SnapshotReading().Find != "old" {
		t.Fatal("input wrote native applied find state instead of finite draft", actions)
	}
	// Text input returns to the projected value until Core accepts its draft.
	values.ReadingVersion++
	values.Token = "accepted"
	reading.Code.Find = "new"
	frame = filebodyview.New(values, options, reading, document)
	tt.Frame()
	if runtime.readers["scene"].code.SnapshotReading().Find != "new" {
		t.Fatal("accepted projection did not install find state")
	}
	actions = nil
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	found = false
	for _, action := range actions {
		if action.Mode == "find.move" && action.HasQuery && action.Query == "new" && !action.HasLine && action.Token == "accepted" {
			found = true
		}
	}
	if !found {
		t.Fatal("submit lost current native draft", actions)
	}

}

func TestTabReturnReusesParsedDocumentButNotMount(t *testing.T) {
	r := New()
	doc := motionDocument()
	values := filebodyview.Values{Scene: "a:first", DocumentID: "a:v1", Kind: "diff", TextAvailable: true}
	opts := filebodyview.Options{ContextLines: 3, ExpansionLines: 20}
	makeFrame := func() filebodyview.Snapshot { return filebodyview.New(values, opts, filebodyview.Reading{}, doc) }
	render := func() *native {
		r.ReleaseScenes([]string{values.Scene})
		frame := makeFrame()
		n := r.mountedReader(frame)
		if failure := n.mount(frame); failure != "" {
			t.Fatal(failure)
		}
		return n
	}
	first := render()
	values.Scene, values.DocumentID = "b:first", "b:v1"
	other := render()
	values.Scene, values.DocumentID = "a:second", "a:v1"
	current := render()
	if current == first || current.mountID == first.mountID || current.diff == first.diff || current.code == first.code || current.prepared != first.prepared || current.prepared == other.prepared {
		t.Fatal("document and mount lifetimes conflated")
	}
	first.diff.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 3, End: 3}, true)
	if _, ok := current.diff.SelectedLines(); ok {
		t.Fatal("stale selection mutated a new mount")
	}
	if _, ok := r.Reading("a:first"); ok {
		t.Fatal("retired scene retained authority")
	}
	values.DocumentID = "a:v2"
	if render().prepared == first.prepared {
		t.Fatal("new document reused stale parsed content")
	}
	r.ReleaseScenes(nil)
	if r.recent[0] != nil || r.recent[1] != nil {
		t.Fatal("released workspace retains cached readers")
	}
}

// Measure only the mount phase. Every iteration creates a new scene and
// restores a reader, just as a tab return does after its widget was released.
func BenchmarkAlternatingDocumentMount(b *testing.B) {
	const lines = 10000
	body := make([]string, 0, lines+1)
	for i := 0; i < lines; i++ {
		if i == lines/2 {
			body = append(body, "-old", "+new")
		} else {
			body = append(body, " context")
		}
	}
	h := editor.PatchHunk{OldStart: 1, NewStart: 1, OldLines: lines, NewLines: lines, Lines: body}
	doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: strings.Repeat("context\n", lines), SourcePath: "file.txt", HasPatch: true, FullPatch: true}, editor.FilePatch{Hunks: []editor.PatchHunk{h}}, []editor.PatchHunk{h})
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprintf("reuse=%t", reuse), func(b *testing.B) {
			r := New()
			mount := func(i int) {
				scene := fmt.Sprintf("mount-%d", i)
				if reuse {
					r.ReleaseScenes([]string{scene})
				} else {
					r.ReleaseScenes(nil)
				}
				v := filebodyview.Values{Scene: scene, DocumentID: fmt.Sprintf("page-%d", i%2), Kind: "diff", TextAvailable: true}
				frame := filebodyview.New(v, filebodyview.Options{}, filebodyview.Reading{}, doc)
				if err := r.mountedReader(frame).mount(frame); err != "" {
					b.Fatal(err)
				}
			}
			mount(0)
			mount(1)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				mount(i + 2)
			}
		})
	}
}

func TestDiffMarkerPositionChangesOnSameMount(t *testing.T) {
	for _, full := range []bool{false, true} {
		for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
			t.Run(fmt.Sprintf("full=%t/layout=%d", full, layout), func(t *testing.T) {
				h := editor.PatchHunk{OldStart: 1, NewStart: 1, OldLines: 1, NewLines: 1, Lines: []string{"-old", "+new"}}
				doc := filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true, FullPatch: full}, editor.FilePatch{Hunks: []editor.PatchHunk{h}}, []editor.PatchHunk{h})
				v := filebodyview.Values{Scene: "file", DocumentID: "version", Kind: "diff"}
				options := filebodyview.Options{Layout: int(layout), ContextLines: 3}
				selected := editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0}
				reading := filebodyview.Reading{Diff: stdreader.DiffReadingState{HasSelection: true, Selected: selected}}
				r := New()
				tt := ui.NewTester(func(c *ui.Context) {
					frame := filebodyview.New(v, options, reading, doc)
					if report := r.RenderText(c, frame); report.Error != "" {
						t.Fatal(report.Error)
					}
				}, 640, 300)
				reader := r.readers[v.Scene].diff
				for _, native := range []bool{false, true, false} {
					options.NativeDiffMarkers = native
					tt.Frame()
					if r.readers[v.Scene].diff != reader || (reader.IndicatorWidth() == 0) != native {
						t.Fatal("mode remounted reader or left wrong gutter width", native)
					}
					if pose := reader.SnapshotReading(); !pose.HasSelection || pose.Selected != selected {
						t.Fatal("changing marker position lost line selection", pose.Selected)
					}
					if native && reader.Indicators != editor.DiffClassic {
						t.Fatal("upstream mode must draw its own +/- signs", reader.Indicators)
					}
				}
			})
		}
	}
}
