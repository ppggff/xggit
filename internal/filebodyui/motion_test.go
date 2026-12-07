package filebodyui

import "xggit/internal/stdreader"

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
)

func motionDocument() filebodyview.Document {
	var source strings.Builder
	lines := []string{}
	for i := 1; i <= 200; i++ {
		line := fmt.Sprintf("line %03d ", i) + strings.Repeat("x", 80) + "\tאבג é 😀 " + strings.Repeat("long", 650)
		if i == 50 || i == 185 {
			lines = append(lines, "-old "+line, "+new "+line)
			line = "new " + line
		} else {
			lines = append(lines, " "+line)
		}
		source.WriteString(line + "\n")
	}
	patch := editor.FilePatch{OldName: "a.txt", NewName: "a.txt", Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 200, NewStart: 1, NewLines: 200, Lines: lines}}}
	return filebodyview.NewDocument(filebodyview.DocumentValues{Source: source.String(), SourcePath: "a.txt", HasPatch: true, FullPatch: true}, patch, []editor.PatchHunk{{OldStart: 50, OldLines: 1, NewStart: 50, NewLines: 1}, {OldStart: 185, OldLines: 1, NewStart: 185, NewLines: 1}})
}
func TestDiffPublishedNavigationConsumesViewportOnlyAndRestoreDoesNotReveal(t *testing.T) {
	for _, layout := range []int{0, 1} {
		for _, old := range []bool{false, true} {
			if layout == 1 && old {
				continue
			}
			for _, wrap := range []bool{false, true} {
				t.Run(fmt.Sprintf("layout%d/old%v/wrap%v", layout, old, wrap), func(t *testing.T) {
					document := motionDocument()
					patch, _ := document.Patch()
					business := &stdreader.DiffState{DiffState: editor.DiffState{Layout: editor.DiffLayout(layout), ContextLines: 3}}
					if !business.SetFullPatch(patch) {
						t.Fatal("invalid fixture")
					}
					business.SetFullPatchHeaders(document.Headers())
					values := filebodyview.Values{Scene: "page", DocumentID: "doc", Kind: "diff", TextAvailable: true}
					options := filebodyview.Options{FontFamily: "monospace", FontSize: 12, TabSize: 4, Layout: layout, ContextLines: 3, ExpansionLines: 20, DynamicHunks: true, Wrap: wrap}
					reading := filebodyview.Reading{Diff: business.SnapshotReading()}
					frame := filebodyview.New(values, options, reading, document)
					runtime := New()
					tt := ui.NewTester(func(c *ui.Context) {
						if r := runtime.RenderText(c, frame); r.Error != "" {
							t.Fatal(r.Error)
						}
					}, 800, 400)
					target := editor.DiffNew
					if old {
						target = editor.DiffOld
					}
					control := business.ReadingControl(target)
					line := "170:1900"
					control.ConfigureGoTo(&line)
					if !control.ApplyGoTo() {
						t.Fatal("goto fixture")
					}
					reading.Diff = business.SnapshotReading()
					// ReadingControl does not change active side; the formal target owns it.
					reading.Diff.OldActive = old
					values.ReadingVersion = 1
					values.Delivery = filebodyview.Delivery{Kind: "reveal", Version: values.ReadingVersion}
					frame = filebodyview.New(values, options, reading, document)
					tt.Frame()
					tt.Frame()
					tt.Frame()
					got, _ := runtime.Reading(values.Scene)
					side := 1
					if old {
						side = 0
					}
					if got.Reading.Diff.Y <= 0 {
						t.Fatal("published hidden-line target did not scroll", got.Reading.Diff.Y)
					}
					if wrap && got.Reading.Diff.Sides[side].X != 0 || !wrap && got.Reading.Diff.Sides[side].X <= 0 {
						t.Fatal("horizontal reveal ignored wrapping", got.Reading.Diff.Sides[side].X)
					}
					if !reflect.DeepEqual(got.Reading.Diff.Sides[side].Selections, reading.Diff.Sides[side].Selections) || got.Reading.Diff.Sides[side].GoToText != reading.Diff.Sides[side].GoToText || !reflect.DeepEqual(got.Reading.Diff.Revealed, reading.Diff.Revealed) {
						t.Fatal("viewport consumed a business action")
					}
					if runtime.readers[values.Scene].motionPending {
						t.Fatal("motion was not consumed")
					}
					reading = got.Reading
					reading.Diff.Y = 90
					reading.Diff.Sides[side].Y = 90
					values.ReadingVersion++
					values.Delivery = filebodyview.Delivery{}
					frame = filebodyview.New(values, options, reading, document)
					tt.Frame()
					tt.Frame()
					restored, _ := runtime.Reading(values.Scene)
					if math.Abs(restored.Reading.Diff.Y-90) > 1 {
						t.Fatal("snapshot installation replayed navigation", restored.Reading.Diff.Y)
					}
				})
			}
		}
	}
}
func TestFileCaretGeometryTabsUnicodeAndPieceBoundary(t *testing.T) {
	font := ui.Font{Family: "monospace", Size: 12}
	for _, text := range []string{"\tfoo é 😀 אבג", strings.Repeat("a", 255) + "\t\t😀", strings.Repeat("x", 2046) + "😀\tאבג é"} {
		got := lineCaretX(text, len(text), 4, font)
		if math.IsNaN(float64(got)) || got <= 0 {
			t.Fatal("invalid caret geometry", got)
		}
	}
	if a, b := lineCaretX("\tfoo", 4, 0, font), lineCaretX("    foo", 7, 4, font); math.Abs(float64(a-b)) > .1 {
		t.Fatal("default tab mismatch", a, b)
	}
	// Byte offsets inside a rune are safely clamped to the same native boundary.
	if a, b := lineCaretX("😀foo", 1, 4, font), lineCaretX("😀foo", 0, 4, font); a != b {
		t.Fatal("invalid UTF8 boundary", a, b)
	}
}
