package filebodyui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/filebodyview"
)

func TestViewportRowsOnlyMountedAndUnfolded(t *testing.T) {
	for _, kind := range []string{"source", "diff"} {
		t.Run(kind, func(t *testing.T) {
			d := motionDocument()
			values := filebodyview.Values{Scene: "review", DocumentID: "doc", Kind: kind, TextAvailable: true}
			opt := filebodyview.Options{FontFamily: "monospace", FontSize: 12, TabSize: 4, ContextLines: 3, ExpansionLines: 20, DynamicHunks: true}
			frame := filebodyview.New(values, opt, filebodyview.Reading{}, d)
			runtime := New()
			before := runtime.Source("review")
			tt := ui.NewTester(func(c *ui.Context) {
				if report := runtime.RenderText(c, frame); report.Error != "" {
					t.Fatal(report.Error)
				}
			}, 800, 400)
			tt.Frame()
			tt.Frame()
			handle := runtime.Source("review")
			sides := []string{"source"}
			if kind == "diff" {
				sides = []string{"old", "new"}
			}
			for _, side := range sides {
				rows := handle.ViewportRows(side, 200)
				if len(before.ViewportRows(side, 200)) != 0 || len(rows) == 0 || len(rows) >= 200 || len(handle.ViewportRows(side, 1)) != 1 {
					t.Fatal(side, rows)
				}
				for i, row := range rows {
					if i > 0 && row <= rows[i-1] || row < 0 || row >= 200 || kind == "diff" && row > 59 && row < 170 {
						t.Fatal("hidden or invalid row", side, rows)
					}
				}
			}
		})
	}
}
