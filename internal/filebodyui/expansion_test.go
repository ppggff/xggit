package filebodyui

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"math"
	"slices"
	"strings"
	"testing"
	"xggit/internal/filebodyview"
)

func TestDiffFoldControlsPaintOnFirstFrameAfterProjection(t *testing.T) {
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 90, NewStart: 1, NewLines: 90}}}
	for line := 1; line <= 90; line++ {
		text := " " + strings.Repeat("context ", 16)
		if line == 30 || line == 70 {
			patch.Hunks[0].Lines = append(patch.Hunks[0].Lines, "-old", "+new")
		} else {
			patch.Hunks[0].Lines = append(patch.Hunks[0].Lines, text)
		}
	}
	headers := []editor.PatchHunk{{OldStart: 30, OldLines: 1, NewStart: 30, NewLines: 1}, {OldStart: 70, OldLines: 1, NewStart: 70, NewLines: 1}}
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		for _, wrap := range []bool{false, true} {
			const width, height = 850, 385
			makeReader := func() *stdreader.DiffState {
				d := &stdreader.DiffState{
					DynamicHunks: true, FixedIndicators: true, Viewport: ui.Rect{W: width, H: height}, ViewportScale: 2,
					DiffState: editor.DiffState{Layout: layout, Wrap: wrap, ContextLines: 3, ExpansionLines: 4, Font: ui.Font{Family: "monospace", Size: 12}},
				}
				if !d.SetFullPatch(patch) {
					t.Fatal("invalid fixture")
				}
				d.SetFullPatchHeaders(headers)
				return d
			}
			d := makeReader()
			var paints [][]ui.Rect
			tt := ui.NewTester(func(c *ui.Context) {
				var foldRects []ui.Rect
				d.RenderSeparator = func(_ *ui.Context, row ui.Element, sep *stdreader.DiffSeparator) {
					if sep.Hunk != nil && (sep.Hunk.Before != nil || sep.Hunk.After != nil) {
						row.Draw(func(_ *ui.Painter, bounds ui.Rect) { foldRects = append(foldRects, bounds) })
					}
				}
				stdreader.DiffView(c, d).Fill()
				c.Root().DrawOver(func(*ui.Painter, ui.Rect) { paints = append(paints, foldRects) })
			}, width, height)
			tt.SetScale(2)
			tt.SetLocale("en")
			tt.SetLocale("zh-Hans")
			// A different document starts with a new native DiffState.
			d = makeReader()
			paints = nil
			tt.Frame()
			check := func(phase string) {
				t.Helper()
				if len(paints) == 0 || len(paints[0]) == 0 {
					t.Fatalf("%s layout=%v wrap=%v: fold row positions by paint: %v", phase, layout, wrap, paints)
				}
				for _, paint := range paints[1:] {
					if !slices.Equal(paints[0], paint) {
						t.Fatalf("%s layout=%v wrap=%v: fold row positions by paint: %v", phase, layout, wrap, paints)
					}
				}
			}
			check("replaced document")
			paints = nil
			region := d.VisibleHunks()[0].After
			if region == nil || !d.ExpandRegionAt(region.Start, "down", "below") {
				t.Fatal("fixture has no lower gap to expand")
			}
			tt.Frame()
			check("expanded hunk")
		}
	}
}

func TestPublishedExpansionPreservesNativeAdjacentCodeGeometry(t *testing.T) {
	document := motionDocument()
	patch, _ := document.Patch()
	business := &stdreader.DiffState{DynamicHunks: true, DiffState: editor.DiffState{ContextLines: 3, ExpansionLines: 20}}
	business.SetFullPatch(patch)
	business.SetFullPatchHeaders(document.Headers())
	options := filebodyview.Options{FontFamily: "monospace", FontSize: 12, TabSize: 4, ContextLines: 3, ExpansionLines: 20, DynamicHunks: true}
	values := filebodyview.Values{Scene: "scene", DocumentID: "doc", Kind: "diff"}
	frame := filebodyview.New(values, options, filebodyview.Reading{Diff: business.SnapshotReading()}, document)
	runtime := New()
	tt := ui.NewTester(func(c *ui.Context) {
		if r := runtime.RenderText(c, frame); r.Error != "" {
			t.Fatal(r.Error)
		}
	}, 800, 300)
	// A separately rendered SDK reader is a geometry oracle, never a production
	// fallback. It executes the accepted expansion once with its native layout.
	baseline := &stdreader.DiffState{DynamicHunks: true, DiffState: editor.DiffState{ContextLines: 3, ExpansionLines: 20, Font: ui.Font{Family: "monospace", Size: 12}, TabSize: 4}}
	baseline.SetFullPatch(patch)
	baseline.SetFullPatchHeaders(document.Headers())
	bt := ui.NewTester(func(c *ui.Context) { stdreader.DiffView(c, baseline).Fill() }, 800, 300)
	region := business.CollapsedRegions()[0]
	if !baseline.ExpandRegionAt(region.Start, "up", "above") || !business.ExpandRegionAt(region.Start, "up", "above") {
		t.Fatal("fixture has no upper gap")
	}
	bt.Frame()
	values.Delivery = filebodyview.Delivery{Kind: "expand", FromVersion: values.ReadingVersion, Version: values.ReadingVersion + 1, Region: region.Start, Direction: "up", Edge: "above"}
	values.ReadingVersion++
	frame = filebodyview.New(values, options, filebodyview.Reading{Diff: business.SnapshotReading()}, document)
	tt.Frame()
	tt.Frame()
	got, _ := runtime.Reading(values.Scene)
	expected := baseline.SnapshotReading().Y
	if expected <= 0 || math.Abs(expected-got.Reading.Diff.Y) > 1 {
		t.Fatal("accepted expansion lost native anchor", got.Reading.Diff.Y, expected)
	}
}

func TestExpansionGeometryMismatchAndReplacedBeforeDrawRebuildPrivateReader(t *testing.T) {
	for _, reason := range []string{"mismatch", "restore-before-draw", "source-before-draw", "new-document"} {
		t.Run(reason, func(t *testing.T) {
			document := motionDocument()
			patch, _ := document.Patch()
			business := &stdreader.DiffState{DynamicHunks: true, DiffState: editor.DiffState{ContextLines: 3, ExpansionLines: 20}}
			business.SetFullPatch(patch)
			business.SetFullPatchHeaders(document.Headers())
			options := filebodyview.Options{FontFamily: "monospace", FontSize: 12, TabSize: 4, ContextLines: 3, ExpansionLines: 20, DynamicHunks: true}
			values := filebodyview.Values{Scene: "scene", DocumentID: "doc", Kind: "diff", TextAvailable: true}
			frame := filebodyview.New(values, options, filebodyview.Reading{Diff: business.SnapshotReading()}, document)
			runtime := New()
			tt := ui.NewTester(func(c *ui.Context) {
				if report := runtime.RenderText(c, frame); report.Error != "" {
					t.Fatal(report.Error)
				}
			}, 800, 300)
			n := runtime.readers[values.Scene]
			original := n.diff
			region := business.CollapsedRegions()[0]
			business.ExpandRegionAt(region.Start, "up", "above")
			reading := filebodyview.Reading{Diff: business.SnapshotReading()}
			values.Delivery = filebodyview.Delivery{Kind: "expand", FromVersion: 0, Version: 1, Region: region.Start, Direction: "up", Edge: "above"}
			values.ReadingVersion = 1
			if reason == "mismatch" {
				reading.Diff.Revealed = nil
			}
			frame = filebodyview.New(values, options, reading, document)
			if err := n.mount(frame); err != "" {
				t.Fatal(err)
			}
			if reason != "mismatch" {
				if n.stagedExpansionVersion != 1 {
					t.Fatal("test never staged a native anchor")
				}
				values.Delivery = filebodyview.Delivery{}
				if reason == "source-before-draw" {
					values.Kind = "source"
				} else if reason == "new-document" {
					values.DocumentID = "replacement"
				} else {
					values.ReadingVersion++
				}
				reading.Diff.Y = 0
				frame = filebodyview.New(values, options, reading, document)
				if err := n.mount(frame); err != "" {
					t.Fatal(err)
				}
			}
			if n.diff == original || n.stagedExpansionVersion != 0 {
				t.Fatal("unconsumed SDK anchor survived invalidation")
			}
			tt.Frame()
			tt.Frame()
			actual, _ := runtime.Reading(values.Scene)
			if values.Kind == "diff" && actual.Reading.Diff.Y != reading.Diff.Y {
				t.Fatal("invalidated anchor moved a later snapshot", actual.Reading.Diff.Y, reading.Diff.Y)
			}
		})
	}
}

func TestNativeDynamicSeparatorHasEqualInsets(t *testing.T) {
	for _, layout := range []int{0, 1} {
		document := motionDocument()
		values := filebodyview.Values{Scene: "scene", DocumentID: "doc", Kind: "diff", TextAvailable: true}
		frame := filebodyview.New(values, filebodyview.Options{FontFamily: "monospace", FontSize: 12, Layout: layout, DiffLabels: filebodyview.DiffLabels{Up: "expand above", AllBelow: "expand all below"}, ContextLines: 3, ExpansionLines: 20, DynamicHunks: true}, filebodyview.Reading{}, document)
		n := &native{}
		if failure := n.mount(frame); failure != "" {
			t.Fatal(failure)
		}
		var bar ui.Rect
		n.diff.RenderSeparator = func(c *ui.Context, box ui.Element, sep *stdreader.DiffSeparator) {
			n.separator(c, box, sep, values)
			if sep.Hunk != nil && sep.Hunk.Anchor == 49 {
				box.Draw(func(_ *ui.Painter, rect ui.Rect) { bar = rect })
			}
		}
		tt := ui.NewTester(func(c *ui.Context) { stdreader.DiffView(c, n.diff).Fill() }, 1000, 300)
		tt.Frame()
		// The scrollbar sits outside the separator. Measure the first and last
		// controls within the same hunk against its actual content bounds.
		first, okFirst := tt.AccessByRole(ui.RoleButton, "expand above")
		last, okLast := tt.AccessByRole(ui.RoleButton, "expand all below")
		left := first.Bounds.X - bar.X
		right := bar.X + bar.W - (last.Bounds.X + last.Bounds.W)
		if !okFirst || !okLast || bar.W <= 0 || first.Bounds.W != 20 || last.Bounds.W != 20 ||
			first.Bounds.Y != last.Bounds.Y || first.Bounds.Y < bar.Y || first.Bounds.Y+first.Bounds.H > bar.Y+bar.H ||
			left <= 0 || left != right {
			t.Fatal("separator controls have unequal insets", layout, bar, first.Bounds, last.Bounds)
		}
		if n.diff.Editable || n.diff.HunkActions || n.diff.NoLineNumbers || n.diff.Layout != editor.DiffLayout(frame.Options().Layout) || !n.code.ReadOnly {
			t.Fatal("native view permits edits or lost line gutters", layout)
		}
	}
}
