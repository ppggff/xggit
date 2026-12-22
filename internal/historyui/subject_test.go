package historyui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
	"xggit/internal/viewui"
)

func subjectFixture() (historyview.Values, []historyview.Row, historyview.Style) {
	v := historyview.Values{Scene: "test", TargetKey: "table", HoverAllowed: true, LocateMode: true, FindTarget: "b", Cursor: "b", Selected: []string{"b"}, HashWidth: 80,
		Query: historyview.Field{Key: "query", Lifetime: "test", Label: "query"}, Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}}
	row := func(id, subject, author string) historyview.Row {
		return historyview.Row{OID: id, Key: id, Hash: id, Subject: subject, MessageTooltip: subject + "\n\nThe relation cache entry stays valid.", Author: author, Committer: author, Date: "2026-11-12", CardDate: "2026-11-12 09:24"}
	}
	rows := []historyview.Row{row("a", "Plain title", "Etsuro Fujita"), row("b", "Match in body", "Michael Paquier"), row("c", "Match in committer", "David Rowley"), row("d", "Last title", "Tom Lane")}
	rows[1].BodyMatch, rows[1].FindPreview, rows[1].FindPreviewMatches = true, "…relation cache entry stays valid", []historyview.TextRange{{Start: 12, End: 17}}
	rows[2].Committer, rows[2].CommitterMatches = "Cache Bot", []historyview.TextRange{{Start: 0, End: 5}}
	style := historyview.Style{FontSize: 12, Highlight: ui.RGB(255, 224, 138), HighlightBackground: ui.RGB(107, 82, 0), Avatars: viewui.Avatars{Show: true}}
	return v, rows, style
}

func TestMatchesOutsideTheTitleKeepRowsAndTitlesInPlace(t *testing.T) {
	for _, size := range []struct {
		width   int
		excerpt bool
	}{{1044, true}, {620, true}, {420, false}} {
		v, rows, style := subjectFixture()
		r := New()
		snap := historyview.New(v, rows, style, nil, nil)
		tt := ui.NewTester(func(c *ui.Context) { r.Render(c, snap, historycommand.Bind(nil, nil, nil)) }, size.width, 420)
		tt.Frame()
		tt.Frame()
		if dir := os.Getenv("XGGIT_UI_ACCEPTANCE_DIR"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "subject-"+string(rune('0'+size.width/200))+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
		var titles []ui.Rect
		for _, row := range rows {
			title, ok := tt.Find(row.Subject)
			if !ok {
				t.Fatal("missing title", size, row.Subject)
			}
			titles = append(titles, title)
		}
		step := titles[1].Y - titles[0].Y
		for i := 1; i < len(titles); i++ {
			if titles[i].X != titles[0].X || titles[i].Y-titles[i-1].Y != step {
				t.Fatal("match moved a title or changed a row height", size, titles)
			}
		}
		_, excerpt := tt.Find(rows[1].FindPreview)
		if excerpt != size.excerpt {
			t.Fatal("wrong amount of match detail", size, excerpt)
		}
		body, _ := tt.Find("查看正文命中")
		committer, _ := tt.Find("提交者")
		if size.excerpt && body.X != committer.X {
			t.Fatal("match details do not start together", body, committer)
		}
		if err := tt.Click("查看正文命中"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Move(5, 400)
		tt.Advance(2 * time.Second)
		if !tt.HasText("正文命中内容") {
			t.Fatal("match popover followed the pointer away")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if tt.HasText("正文命中内容") {
			t.Fatal("Escape did not close the match popover")
		}
	}
}
