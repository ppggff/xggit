package filebodyui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/filebodyview"
	"xggit/internal/stdreader"
)

// A saved Y uses the row metrics of the last window. A new editor has not yet
// seen the device scale, the font, or the wrapping width of the next window.
func TestSourcePositionSurvivesRemounts(t *testing.T) {
	for _, tc := range []struct {
		name        string
		size, scale float32
		offset      float64
		wrap        bool
	}{
		{"retina", 13, 2, 1, false},
		{"smaller-font", 12, 1, 4, false},
		{"taller-row", 16, 1, 22, false},
		{"wrapped-row", 13, 2, 63, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := "short line\n"
			middle := line
			if tc.wrap {
				middle = strings.Repeat("word ", 170) + "\n"
			}
			text := strings.Repeat(line, 120) + middle + strings.Repeat(line, 200)
			doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: text, SourcePath: "a.txt"}, editor.FilePatch{}, nil)
			opts := filebodyview.Options{FontFamily: "monospace", FontSize: tc.size, SourceWrap: tc.wrap, TabSize: 4}
			values := filebodyview.Values{Scene: "a", DocumentID: "fixed", Kind: "source", TextAvailable: true, ReadingVersion: 1}
			var reading filebodyview.Reading
			var runtime *Runtime
			var frame filebodyview.Snapshot
			tt := ui.NewTester(func(c *ui.Context) {
				if runtime != nil {
					if report := runtime.RenderText(c, frame); report.Error != "" {
						t.Fatal(report.Error)
					}
				}
			}, 720, 400)
			tt.SetScale(tc.scale)
			for i := range 6 {
				runtime = New()
				frame = filebodyview.New(values, opts, reading, doc)
				tt.Frame()
				code := runtime.readers[values.Scene].code
				if i == 0 {
					code.SetScrollY(code.LineTop(120) + tc.offset)
				}
				tt.Frame()
				tt.Frame()
				report, ok := runtime.Reading(values.Scene)
				if !ok {
					t.Fatal("reader was not mounted")
				}
				reading = report.Reading
				rows := runtime.Source(values.Scene).ViewportRows("source", 64)
				if len(rows) == 0 || rows[0] != 120 || reading.Code.AnchorLine != 120 || reading.Code.AnchorOffset != tc.offset {
					t.Fatalf("mount %d: visible %v, anchor %d offset %g, scroll %g", i, rows, reading.Code.AnchorLine, reading.Code.AnchorOffset, reading.Code.Y)
				}
			}
			code := runtime.readers[values.Scene].code
			code.ScrollTo(43)
			tt.Frame()
			if first, _ := code.VisibleLines(); first != 43 {
				t.Fatalf("later scroll reset to %d", first)
			}
		})
	}
}

func TestSourcePositionHonorsExplicitRevealAndLegacyScroll(t *testing.T) {
	text := strings.Repeat("123456789\n", 300)
	doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: text, SourcePath: "a.txt"}, editor.FilePatch{}, nil)
	opts := filebodyview.Options{FontFamily: "monospace", FontSize: 13, TabSize: 4}
	v := filebodyview.Values{Scene: "a", DocumentID: "fixed", Kind: "source", TextAvailable: true, ReadingVersion: 1}
	reading := filebodyview.Reading{Code: stdreader.ReadingState{Y: 600}}
	runtime := New()
	frame := filebodyview.New(v, opts, reading, doc)
	tt := ui.NewTester(func(c *ui.Context) { runtime.RenderText(c, frame) }, 720, 400)
	code := runtime.readers[v.Scene].code
	if code.ScrollY() != 600 {
		t.Fatal("a legacy record has no line anchor", code.ScrollY())
	}
	v.DocumentID = "updated"
	v.ReadingVersion++
	v.Delivery = filebodyview.Delivery{Kind: "reveal", Version: v.ReadingVersion}
	reading.Code = stdreader.ReadingState{Y: 600, AnchorLine: 30, Selections: []editor.Selection{{Anchor: 1800, Head: 1800}}}
	frame = filebodyview.New(v, opts, reading, doc)
	for range 3 {
		tt.Frame()
	}
	if first, last := runtime.readers[v.Scene].code.VisibleLines(); first > 180 || last < 180 {
		t.Fatalf("anchor replaced reveal: %d..%d", first, last)
	}
}

func TestSourceAnchorAcrossShorterLineHeights(t *testing.T) {
	text := strings.Repeat("short\n", 400)
	doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: text, SourcePath: "a.txt"}, editor.FilePatch{}, nil)
	opts := filebodyview.Options{FontFamily: "monospace", FontSize: 12, TabSize: 4}
	v := filebodyview.Values{Scene: "a", DocumentID: "fixed", Kind: "source", TextAvailable: true, ReadingVersion: 1}
	for _, offset := range []float64{0, 4, 17, 18, 19, 22} {
		r := filebodyview.Reading{Code: stdreader.ReadingState{Y: 120*24 + offset, AnchorLine: 120, AnchorOffset: offset}}
		frame := filebodyview.New(v, opts, r, doc)
		rt := New()
		tt := ui.NewTester(func(c *ui.Context) { rt.RenderText(c, frame) }, 720, 400)
		code := rt.readers[v.Scene].code
		for range 3 {
			tt.Frame()
		}
		height := code.LineTop(121) - code.LineTop(120)
		want := offset
		if want >= height {
			want = 0
		}
		got := code.SnapshotReading()
		if got.AnchorLine != 120 || got.AnchorOffset != want {
			t.Errorf("old offset %v, measured height %v: got line %d, offset %v, want line 120, offset %v", offset, height, got.AnchorLine, got.AnchorOffset, want)
		}
	}
}
