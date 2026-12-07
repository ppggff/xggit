package detailui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/detailview"
)

func TestWorkingToolbarNarrowActionsAndScopes(t *testing.T) {
	for _, width := range []int{190, 340, 900} {
		runtime := New()
		selected := 2
		var actions []Action
		tt := ui.NewTester(func(c *ui.Context) {
			names := []string{"已暂存", "未暂存", "未跟踪", "冲突", "整体"}
			choices := []detailview.Choice{}
			for i, name := range names {
				choices = append(choices, detailview.Choice{Group: "working", Control: detailview.Control{Key: name, Label: name, Selected: i == selected}})
			}
			icon := ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="5"/></svg>`))
			frame := detailview.New(detailview.Values{Scene: "page", Token: "frame", Working: true, Comments: detailview.Control{Key: "comments", Label: "评论"}}, choices, nil, nil, []detailview.Icon{{Name: "more", SVG: icon}, {Name: "discussion", SVG: icon}}, []detailview.Label{{Key: "commit", Text: "提交"}})
			var report Report
			ui.Row(c).FillWidth().Children(func() { runtime.workingToolbar(c, frame, float32(width), &report) })
			actions = append(actions, report.Actions...)
		}, width, 200)
		for range 3 {
			tt.Frame()
		}
		menu, ok := tt.Find("提交")
		if !ok || menu.X < 0 || menu.X+menu.W > float32(width)+1 {
			t.Fatalf("width %d menu clipped %v", width, menu)
		}
		tab, ok := tt.Find("未跟踪")
		if !ok || tab.X < 0 || tab.X+tab.W > menu.X {
			t.Fatalf("width %d selection hidden %v menu %v", width, tab, menu)
		}
		if width >= 240 {
			tt.Click("评论")
			if len(actions) != 1 || actions[0].Key != "comments" {
				t.Fatal(actions)
			}
		}
		selected = 4
		tt.Frame()
		tt.Frame()
		tab, ok = tt.Find("整体")
		if !ok || tab.X < 0 || tab.X+tab.W > menu.X {
			t.Fatalf("width %d changed selection hidden %v", width, tab)
		}
	}
}

func TestWorkingDetailIdleResizeAndCommandRoutes(t *testing.T) {
	runtime := New()
	selected := 2
	token := "original"
	var reports []Action
	makeFrame := func() detailview.Snapshot {
		choices := []detailview.Choice{}
		for i, name := range []string{"已暂存", "未暂存", "未跟踪", "冲突", "整体"} {
			choices = append(choices, detailview.Choice{Group: "working", Control: detailview.Control{Key: name, Label: name, Selected: i == selected}})
		}
		icon := ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="5"/></svg>`))
		return detailview.New(detailview.Values{Scene: "page", Token: token, DocumentID: "doc", Working: true, FilesHidden: true, Comments: detailview.Control{Key: "comments", Label: "评论"}}, choices, []detailview.MenuItem{{Menu: "commit", Control: detailview.Control{Key: "copy", Label: "复制"}}, {Menu: "working-overflow", Control: detailview.Control{Key: "comments", Label: "评论"}}, {Menu: "working-overflow", Control: detailview.Control{Key: "copy", Label: "复制"}}}, nil, []detailview.Icon{{Name: "more", SVG: icon}, {Name: "discussion", SVG: icon}}, []detailview.Label{{Key: "commit", Text: "提交"}})
	}
	tt := ui.NewTester(func(c *ui.Context) {
		_, report := runtime.RenderDetail(c, makeFrame())
		reports = append(reports, report.Actions...)
	}, 900, 400)
	for _, w := range []int{340, 190, 900, 190} {
		tt.SetSize(w, 400)
		menu, ok := tt.Find("提交")
		if !ok || menu.X+menu.W > float32(w)+1 {
			t.Fatalf("idle resize width%d menu %v", w, menu)
		}
	}
	tt.Click("未跟踪")
	tt.Key(0, ui.KeyRight)
	if len(reports) == 0 || reports[len(reports)-1].Key != "冲突" {
		t.Fatal("keyboard scope route", reports)
	}
	reports = nil
	tt.Click("提交")
	if err := tt.ChooseMenuItem("评论"); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].Key != "comments" || reports[0].Token != "original" || reports[0].Source != "menu" {
		t.Fatal("menu lost opening command frame", reports)
	}
}
