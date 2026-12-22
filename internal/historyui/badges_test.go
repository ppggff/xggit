package historyui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"xggit/internal/historyview"
)

func testBadges() []historyview.Badge {
	return []historyview.Badge{{Key: "refs/heads/topic/long-local-name", Label: "⇄ topic/long-local-name", Tooltip: "本地分支 · refs/heads/topic/long-local-name\n上游分支 · refs/remotes/origin/different-remote-name"}, {Key: "refs/remotes/other/topic/long-local-name", Label: "other/topic/long-local-name", Tooltip: "远程分支 · refs/remotes/other/topic/long-local-name"}, {Key: "refs/heads/plain", Label: "plain", Tooltip: "本地分支 · refs/heads/plain"}, {Key: "refs/tags/release/long-tag-name", Label: "tag: release/long-tag-name", Tooltip: "标签 · refs/tags/release/long-tag-name"}}
}
func testRefBadges(c *ui.Context, badges []historyview.Badge, width float32) {
	p := pane{values: historyview.Values{HoverAllowed: true}}
	p.frame = historyview.New(p.values, nil, historyview.Style{}, nil, nil)
	p.badges(c, historyview.Row{OID: "a", Badges: badges}, "", width)
}
func testReferenceTooltip(c *ui.Context, anchor ui.Element, badges []historyview.Badge) {
	p := ui.Local(c.Root(), "test-reference-tooltip", func() pane { return pane{} })
	p.values = historyview.Values{HoverAllowed: true}
	p.frame = historyview.New(p.values, nil, historyview.Style{}, nil, nil)
	p.hover(c, anchor, historyview.Row{}, badges)
}
func TestReferenceBadgesFitWholeNamesAndWideHover(t *testing.T) {
	bs := testBadges()
	var tt *ui.Tester
	var expectedWidth float32
	tt = ui.NewTester(func(c *ui.Context) {
		expectedWidth, _ = c.MeasureText(0, ui.Span{Text: bs[0].Label, Size: 10})
		ui.Row(c).Padding(20).Gap(5).Children(func() { testRefBadges(c, bs, 720) })
	}, 1000, 700)
	name := bs[0].Label
	r, ok := tt.Find(name)
	if !ok {
		t.Fatal("long local name hidden despite room", tt.Texts())
	}
	if r.W+0.5 < expectedWidth {
		t.Fatal("name width truncated", r)
	}
	tt.Move(r.X+5, r.Y+4)
	tt.Advance(time.Second)
	card, ok := tt.Find("引用详情浮层")
	if !ok || card.W < 520 {
		t.Fatal("narrow or missing hover", card)
	}
	if !tt.HasText("refs/heads/topic/long-local-name") || !tt.HasText("refs/remotes/origin/different-remote-name") {
		t.Fatal(tt.Texts())
	}
	// Narrow rows show a summary rather than an abbreviated branch name.
	narrow := ui.NewTester(func(c *ui.Context) { ui.Row(c).Gap(5).Children(func() { testRefBadges(c, bs, 140) }) }, 600, 500)
	if narrow.HasText(name) {
		t.Fatal("oversized badge leaked into row")
	}
	var more string
	for _, text := range narrow.Texts() {
		if strings.HasPrefix(text, "+") {
			more = text
		}
	}
	if more == "" {
		t.Fatal("no overflow entry", narrow.Texts())
	}
	rr, _ := narrow.Find(more)
	narrow.Move(rr.X+2, rr.Y+2)
	narrow.Advance(time.Second)
	for _, b := range bs {
		if !narrow.HasText(b.Key) {
			t.Fatal("overflow tooltip lost ref", b)
		}
	}
}
func TestReferenceHoverManyRefsCanScroll(t *testing.T) {
	var bs []historyview.Badge
	for i := 0; i < 80; i++ {
		bs = append(bs, historyview.Badge{Label: fmt.Sprint(i), Key: fmt.Sprintf("refs/heads/topic/%03d", i), Tooltip: fmt.Sprintf("本地分支 · refs/heads/topic/%03d", i)})
	}
	tt := ui.NewTester(func(c *ui.Context) { anchor := ui.Text(c, "+80"); testReferenceTooltip(c, anchor, bs) }, 900, 700)
	r, _ := tt.Find("+80")
	tt.Move(r.X+2, r.Y+2)
	tt.Advance(time.Second)
	body, ok := tt.Find("引用列表")
	if !ok {
		t.Fatal("missing scroll area")
	}
	before, _ := tt.Find("本地分支 · refs/heads/topic/000")
	tt.Move(body.X+20, body.Y+20)
	tt.Scroll(body.X+20, body.Y+20, 0, 400)
	after, _ := tt.Find("本地分支 · refs/heads/topic/000")
	if before.H <= 0 || after.H > 0 {
		t.Fatal("first ref remained visible after scrolling", before, after)
	}
	tt.Scroll(body.X+20, body.Y+20, 0, 5000)
	last, _ := tt.Find("本地分支 · refs/heads/topic/079")
	if last.H <= 0 {
		t.Fatal("last ref is unreachable", last)
	}
	if !tt.HasText("引用详情浮层") {
		t.Fatal("closed during scroll")
	}
}
