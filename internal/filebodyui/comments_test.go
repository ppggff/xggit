package filebodyui

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/collaborationview"
	"xggit/internal/filebodyview"
)

func TestFrozenDiffKeepsInlineGeometryUntilReplacement(t *testing.T) {
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 3, NewLines: 3,
		Lines: []string{" context", "-old", "+new", " end"},
	}}}
	document := filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil)
	r := New()
	values := filebodyview.Values{Scene: "page", DocumentID: "first", Token: "first", Kind: "diff"}
	options := filebodyview.Options{FontSize: 13, DiffSplitPercent: 65}
	frame := filebodyview.New(values, options, filebodyview.Reading{}, document).WithReviews([]filebodyview.Review{
		{Side: "new", Line: 2, Key: "first-comment", Model: collaborationview.Model{Scene: "inline", Error: "An inline discussion"}},
	})
	var report Report
	tt := ui.NewTester(func(c *ui.Context) { report = r.RenderText(c, frame) }, 680, 280)
	tt.SetLocale("en")
	tt.Frame()
	discussion, ok := tt.Find("An inline discussion")
	if !ok {
		t.Fatal("fixture has no discussion")
	}
	diff := r.readers["page"].diff
	body, ok := tt.Find("New text")
	if !ok {
		t.Fatal("fixture has no diff")
	}
	mount := report.Mount
	values.Disabled, values.Token = true, "frozen"
	frame = filebodyview.New(values, options, filebodyview.Reading{}, document).WithSurface(filebodyview.Surface{Loading: true})
	tt.Frame()
	got, visible := tt.Find("An inline discussion")
	gotBody, _ := tt.Find("New text")
	if !visible || got != discussion || gotBody != body || r.readers["page"].diff != diff || len(report.Comments) != 0 || len(report.Actions) != 0 {
		t.Fatal("frozen display changed reader geometry or published an action", got, gotBody, report)
	}
	values.Disabled, values.DocumentID, values.Token = false, "second", "second"
	frame = filebodyview.New(values, options, filebodyview.Reading{}, document)
	tt.Frame()
	gotBody, _ = tt.Find("New text")
	if tt.HasText("An inline discussion") || gotBody != body || report.Mount != mount || r.readers["page"].diff == diff {
		t.Fatal("replacement did not install its own document inside the same reader", gotBody, report)
	}
}

func TestDiffMarkStripeContinuesThroughLineNumbers(t *testing.T) {
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 3, NewLines: 3,
		Lines: []string{" context", "-old", "+new", " end"},
	}}}
	document := filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil)
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		for _, side := range []string{"old", "new"} {
			t.Run(fmt.Sprintf("%d/%s", layout, side), func(t *testing.T) {
				theme := ui.DarkTheme()
				theme.Focus = ui.Hex("#0088ff")
				options := filebodyview.Options{Layout: int(layout), FontSize: 13, Theme: *editor.DefaultTheme(theme)}
				values := filebodyview.Values{Scene: "mark", DocumentID: "mark:diff", Kind: "diff"}
				frame := filebodyview.New(values, options, filebodyview.Reading{}, document).WithMarks([]filebodyview.Mark{{Number: 1, Side: side, Start: 2, End: 2}})
				runtime := New()
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(theme)
					if report := runtime.RenderText(c, frame); report.Error != "" {
						t.Fatal(report.Error)
					}
				}, 640, 240)
				tt.SetLocale("en")
				tt.SetScale(2)
				tt.Frame()
				tt.Frame()
				label, opposite := "New text", "Old text"
				if layout == editor.DiffSplit && side == "old" {
					label, opposite = opposite, label
				}
				pane, ok := tt.Find(label)
				if !ok {
					t.Fatal("missing Diff pane", label)
				}
				other, otherFound := tt.Find(opposite)
				if layout == editor.DiffSplit && !otherFound {
					t.Fatal("missing opposite Diff pane", opposite)
				}
				img := tt.Image()
				gutterX, bodyX := int(2*(pane.X+3)), int(2*(pane.X+pane.W/2))
				isStripe := func(c color.RGBA) bool { return int(c.B)-int(c.R) > 50 }
				rows := 0
				for y := int(2 * pane.Y); y < int(2*(pane.Y+pane.H)); y++ {
					body := img.RGBAAt(bodyX, y)
					if !isStripe(body) {
						continue
					}
					rows++
					for x := gutterX; x < bodyX; x++ {
						if got := img.RGBAAt(x, y); got != body {
							t.Fatalf("mark is interrupted at (%d, %d): got %v, want %v", x, y, got, body)
						}
					}
					if layout == editor.DiffSplit && isStripe(img.RGBAAt(int(2*(other.X+3)), y)) {
						t.Fatal("mark crossed the split divider")
					}
				}
				if rows != 4 {
					t.Fatalf("expected a 2-DIP stripe on Retina, got %d pixels", rows)
				}
			})
		}
	}
}
