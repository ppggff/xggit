package historyui

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"xggit/internal/historyview"
)

var lastHoverCopy Action

func testMessageTooltip(c *ui.Context, anchor ui.Element, row historyview.Row) {
	p := ui.Local(c.Root(), "test-history-tooltip", func() pane { return pane{} })
	p.values = historyview.Values{HoverAllowed: true}
	p.frame = historyview.New(p.values, nil, historyview.Style{}, nil, nil)
	anchor.PassThrough()
	p.hover(c, anchor, row, nil)
	for _, action := range p.report.Actions {
		lastHoverCopy = action
	}
	p.report = Report{}
}
func TestCommitTooltipWideAndBounded(t *testing.T) {
	text := strings.Repeat("Long commit body with details and words. ", 200)
	co := historyview.Row{MessageTooltip: "Title\n\n" + text}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() { anchor := ui.Text(c, "subject"); testMessageTooltip(c, anchor, co) })
	}, 900, 700)
	r, _ := tt.Find("subject")
	tt.Move(r.X+3, r.Y+3)
	tt.Advance(time.Second)
	body, ok := tt.Find(strings.TrimSpace(text))
	card, _ := tt.Find("提交信息浮层")
	if !ok || card.W != 460 || card.H > 460 || body.W > card.W || body.H > card.H {
		t.Fatalf("tooltip bounds %v found %v", body, ok)
	}
	if !tt.HasText("复制提交信息") || !tt.HasText("复制提交号") {
		t.Fatal("missing interactive actions")
	}
}
func TestCommitHoverCardCanEnterScrollCopyAndDismiss(t *testing.T) {
	co := historyview.Row{OID: strings.Repeat("b", 40), AuthorTooltip: "Author", MessageTooltip: "Subject"}
	for i := 0; i < 120; i++ {
		co.MessageTooltip += fmt.Sprintf("\nline %03d: complete commit description", i)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() { anchor := ui.Text(c, "subject"); testMessageTooltip(c, anchor, co) })
	}, 900, 700)
	r, _ := tt.Find("subject")
	tt.Move(r.X+5, r.Y+5)
	tt.Advance(500 * time.Millisecond)
	if tt.HasText("提交信息浮层") {
		t.Fatal("opened without hover delay")
	}
	tt.Advance(150 * time.Millisecond)
	card, ok := tt.Find("提交信息浮层")
	if !ok {
		t.Fatal("no card")
	}
	body, ok := tt.Find("提交信息正文")
	if !ok {
		t.Fatal("no scroll body")
	}
	tt.Move(body.X+20, body.Y+20)
	tt.Advance(2 * time.Second)
	if !tt.HasText("提交信息浮层") {
		t.Fatal("closed on pointer entry or idle")
	}
	before := append([]byte(nil), tt.Image().Pix...)
	tt.Scroll(body.X+20, body.Y+20, 0, 350)
	if bytes.Equal(before, tt.Image().Pix) {
		t.Fatal("scrolling did not change rendered body")
	}
	if err := tt.Click("复制提交号"); err != nil {
		t.Fatal(err)
	}
	if lastHoverCopy.Kind != historyview.Copy || lastHoverCopy.Target != co.OID || lastHoverCopy.Name != "hash" {
		t.Fatal("hash not copied")
	}
	if err := tt.Click("复制提交信息"); err != nil {
		t.Fatal(err)
	}
	if lastHoverCopy.Kind != historyview.Copy || lastHoverCopy.Target != co.OID || lastHoverCopy.Name != "message" {
		t.Fatal("message truncated")
	}
	moved, _ := tt.Find("提交信息浮层")
	if moved != card {
		t.Fatal("card chased the pointer", card, moved)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if tt.HasText("提交信息浮层") {
		t.Fatal("Escape did not dismiss")
	}
	tt.Move(880, 680)
	tt.Move(r.X+5, r.Y+5)
	tt.Advance(time.Second)
	if !tt.HasText("提交信息浮层") {
		t.Fatal("did not reopen after leaving")
	}
	tt.Move(880, 680)
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("提交信息浮层") {
		t.Fatal("no transit grace")
	}
	tt.Advance(200 * time.Millisecond)
	if tt.HasText("提交信息浮层") {
		t.Fatal("did not close after leaving")
	}
}

func TestCommitHoverCardStaysInWindow(t *testing.T) {
	for _, size := range [][2]float32{{900, 700}, {360, 300}} {
		co := historyview.Row{OID: "a", MessageTooltip: "Subject\nBody"}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Padding(size[1]-40, size[0]-110, 0, 0).Children(func() { anchor := ui.Text(c, "wide subject"); testMessageTooltip(c, anchor, co) })
		}, int(size[0]), int(size[1]))
		anchor, _ := tt.Find("wide subject")
		tt.Move(anchor.X+10, anchor.Y+3)
		tt.Advance(time.Second)
		card, ok := tt.Find("提交信息浮层")
		if !ok || card.X < 0 || card.Y < 0 || card.X+card.W > size[0] || card.Y+card.H > size[1] {
			t.Fatal("outside viewport", size, card, ok)
		}
	}
}

func TestCommitHoverOpeningPositionAndRecycledIdentity(t *testing.T) {
	co := historyview.Row{OID: "first", MessageTooltip: "Short message"}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() { anchor := ui.Text(c, strings.Repeat("subject ", 10)); testMessageTooltip(c, anchor, co) })
	}, 1000, 700)
	r, _ := tt.Find(strings.Repeat("subject ", 10))
	tt.Move(r.X+5, r.Y+4)
	tt.Advance(time.Second)
	first, ok := tt.Find("提交信息浮层")
	if !ok || first.H >= 300 {
		t.Fatal("short card not compact", first)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Move(980, 680)
	tt.Move(r.X+85, r.Y+4)
	tt.Advance(time.Second)
	second, ok := tt.Find("提交信息浮层")
	if !ok || second != first || first.X != r.X || first.Y < r.Y+r.H {
		t.Fatal("card is not fixed below its title", r, first, second)
	}
	co = historyview.Row{OID: "second", MessageTooltip: "Other commit"}
	tt.Frame()
	if tt.HasText("提交信息浮层") {
		t.Fatal("recycled anchor retained previous card")
	}
}
func TestHistoryMessageAnchorPreservesTableSelection(t *testing.T) {
	selected := -1
	var selection ui.Selection[int]
	var list ui.ListState
	tt := ui.NewTester(func(c *ui.Context) {
		list.Selected = &selected
		list.Selection = &selection
		table := ui.Table(c, &list, []ui.TableColumn{{Title: "Message"}}, 3, func(row, col int) {
			co := historyview.Row{OID: fmt.Sprint(row), MessageTooltip: fmt.Sprintf("subject %d", row)}
			anchor := ui.Text(c, co.MessageTooltip)
			testMessageTooltip(c, anchor, co)
		}).Fill()
		table.PointerPosition()
	}, 600, 400)

	r, _ := tt.Find("subject 0")
	tt.Move(500, r.Y+r.H/2)
	tt.Advance(time.Second)
	if tt.HasText("提交信息浮层") {
		t.Fatal("blank space triggered message")
	}
	tt.Move(r.X+3, r.Y+r.H/2)
	tt.Advance(time.Second)
	if !tt.HasText("提交信息浮层") {
		t.Fatal("same-row entry did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Move(500, r.Y+r.H/2)
	tt.Move(r.X+3, r.Y+r.H/2)
	tt.Advance(time.Second)
	if !tt.HasText("提交信息浮层") {
		t.Fatal("same-row re-entry stayed dismissed")
	}
	tt.Move(500, r.Y+r.H/2)
	tt.Advance(time.Second)
	if e := clickCommitTitle(tt, "subject 0", 0, false); e != nil {
		t.Fatal(e)
	}
	if selected != 0 || selection.Len() != 1 {
		t.Fatal("text intercepted click", selected, selection.Len())
	}
	if e := clickCommitTitle(tt, "subject 2", ui.Cmd, false); e != nil {
		t.Fatal(e)
	}
	if selection.Len() != 2 {
		t.Fatal("command selection lost", selection.Len())
	}
	if e := clickCommitTitle(tt, "subject 0", 0, false); e != nil {
		t.Fatal(e)
	}
	if e := clickCommitTitle(tt, "subject 2", ui.Shift, false); e != nil {
		t.Fatal(e)
	}
	if selection.Len() != 3 {
		t.Fatal("shift selection lost", selection.Len())
	}
}

// The commit title is a passive hover anchor. Send input to the table row
// under its real bounds, which owns the selection and context menu.
func clickCommitTitle(tt *ui.Tester, label string, mods ui.Modifiers, menu bool) error {
	r, ok := tt.Find(label)
	if !ok || r.W <= 0 || r.H <= 0 {
		return fmt.Errorf("commit title %q is not visible", label)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	if menu {
		tt.RightClickAt(x, y)
	} else {
		tt.ClickAtWith(mods, x, y)
	}
	return nil
}

func TestCommitHoverMovesToAnotherRowQuickly(t *testing.T) {
	rows := []historyview.Row{{OID: "a", MessageTooltip: "first message"}, {OID: "b", MessageTooltip: "second message"}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Padding(20).Gap(100).Children(func() {
			for _, row := range rows {
				anchor := ui.Text(c.Key(row.OID), "row "+row.OID)
				testMessageTooltip(c, anchor, row)
			}
		})
	}, 900, 500)
	a, _ := tt.Find("row a")
	b, _ := tt.Find("row b")
	tt.Move(a.X+2, a.Y+2)
	tt.Advance(700 * time.Millisecond)
	tt.Move(b.X+2, b.Y+2)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.HasText("first message") || !tt.HasText("second message") {
		t.Fatal("card did not hand over to the next row", tt.Texts())
	}
}
