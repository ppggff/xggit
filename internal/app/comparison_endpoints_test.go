package app

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPendingComparisonKeepsDisplayedDetailControls(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	one := selectHistory(t, a, p, uiCommandArgs{Mode: "replace", Commits: []string{p.commits[1].OID}})
	if done := finishHistorySelection(t, a, queue, one); done.Status != "completed" {
		t.Fatal(done.Error)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.detailView(c, a.current(), p)
	}, 1000, 480)
	settleKeyboard(tt)
	controls := []string{"变更", "文件树", "完整信息", "文件过滤", "文件操作"}
	type pixels struct {
		bounds ui.Rect
		data   []byte
	}
	snapshots := map[string]pixels{}
	read := func(label string) pixels {
		t.Helper()
		bounds, ok := tt.Find(label)
		if !ok {
			t.Fatal("missing detail control", label)
		}
		img := tt.Image()
		crop := image.Rect(int(bounds.X), int(bounds.Y), int(bounds.X+bounds.W), int(bounds.Y+bounds.H)).Intersect(img.Bounds())
		var data []byte
		for y := crop.Min.Y; y < crop.Max.Y; y++ {
			start := img.PixOffset(crop.Min.X, y)
			data = append(data, img.Pix[start:start+4*crop.Dx()]...)
		}
		return pixels{bounds, data}
	}
	for _, control := range controls {
		snapshots[control] = read(control)
	}
	comparison := selectHistory(t, a, p, uiCommandArgs{Mode: "replace", Commits: []string{p.commits[0].OID, p.commits[1].OID}})
	if comparison.Status != "accepted" || !detailTargetPending(p) {
		t.Fatal("comparison read must be pending for the control check", comparison.Status, comparison.Error)
	}
	settleKeyboard(tt)
	for _, control := range controls {
		old, current := snapshots[control], read(control)
		if old.bounds != current.bounds || !bytes.Equal(old.data, current.data) {
			t.Errorf("pending comparison changed %q from %+v to %+v", control, old.bounds, current.bounds)
		}
	}
	if done := finishHistorySelection(t, a, queue, comparison); done.Status != "completed" {
		t.Fatal(done.Error)
	}
}

func TestComparisonSwapKeepsAppearanceWhileSwitchingFiles(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r UICommandResult) UICommandResult { return finishHistorySelection(t, a, queue, r) }
	first, second := p.commits[1].OID, p.commits[0].OID
	if done := wait(selectHistory(t, a, p, uiCommandArgs{Mode: "replace", Commits: []string{first, second}})); done.Status != "completed" {
		t.Fatal(done)
	}
	readRun(t, a, wait, "comparison.pin", uiCommandArgs{})
	p = a.current().current()
	readRun(t, a, wait, "file.select", uiCommandArgs{Path: "README.md"})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.detailView(c, a.current(), p)
	}, 1000, 480)
	const label = "交换比较方向"
	readButton := func() (ui.AccessInfo, []byte) {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatal("missing comparison swap button")
		}
		img := tt.Image()
		b := info.Bounds
		r := image.Rect(int(b.X), int(b.Y), int(b.X+b.W), int(b.Y+b.H)).Intersect(img.Bounds())
		pixels := make([]byte, 0, 4*r.Dx()*r.Dy())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			start := img.PixOffset(r.Min.X, y)
			pixels = append(pixels, img.Pix[start:start+4*r.Dx()]...)
		}
		return info, pixels
	}
	before, _ := readButton()
	x, y := before.Bounds.X+before.Bounds.W/2, before.Bounds.Y+before.Bounds.H/2
	tt.Press(x, y)
	_, pixels := readButton()
	read := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if read.Status != "accepted" || !p.fileJob.busy {
		t.Fatal("fixture did not pause file reading", read)
	}
	tt.Frame()
	during, pendingPixels := readButton()
	if !during.Disabled || during.Bounds != before.Bounds || !bytes.Equal(pixels, pendingPixels) {
		t.Fatal("pause changed the swap button's layout or appearance", before, during)
	}
	if done := wait(read); done.Status != "completed" || p.currentPath != "other.txt" {
		t.Fatal(done)
	}
	tt.Frame()
	roots := len(a.commands.order)
	tt.Release(x, y)
	if len(a.commands.order) != roots {
		t.Fatal("press spanning a paused file read acquired a swap command")
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if done := wait(result); done.CommandID != "comparison.swap" || done.Status != "completed" {
		t.Fatal(done)
	}
}

func TestFixedComparisonDetailsSwapAndHistoryDisplay(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r UICommandResult) UICommandResult { return finishHistorySelection(t, a, queue, r) }
	old, next := p.commits[1], p.commits[0]
	if got := wait(selectHistory(t, a, p, uiCommandArgs{Mode: "replace", Commits: []string{old.OID, next.OID}})); got.Status != "completed" {
		t.Fatal(got)
	}
	tt := ui.NewTester(a.view, 1100, 720)
	settleKeyboard(tt)
	if err := tt.Click("仅显示比较项"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !p.comparisonOnly || !tt.HasText("显示全部历史") || !tt.HasText("历史列表") {
		t.Fatal("history presentation did not switch to the endpoints", a.error)
	}
	if restored := restorePresentationPage(t, p); !restored.comparisonOnly {
		t.Fatal("history comparison-only view did not restore")
	}
	if err := tt.Click("显示全部历史"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if p.comparisonOnly || p.selected.Len() != 2 {
		t.Fatal("full history did not resume with both selections")
	}
	readRun(t, a, wait, "comparison.pin", uiCommandArgs{})
	q := a.current().current()
	if q == p || q.kind != "compare" {
		t.Fatal("fixed comparison did not open")
	}
	readRun(t, a, wait, "layout.panel", uiCommandArgs{Panel: "commit-info", Visible: uiBool(true)})
	var frame detailFrame
	var history historyFrame
	ui.NewTester(func(c *ui.Context) {
		frame = a.projectDetail(c, a.current(), q, true)
		history = a.projectHistory(c, a.current(), q)
	}, 1100, 720)
	v := frame.model.Values()
	if history.model.Count() != 2 || history.model.OID(0) != next.OID || history.model.OID(1) != old.OID || v.ComparedInfo[0].Title != "旧侧 · First" || v.ComparedInfo[1].Title != "新侧 · Second" {
		t.Fatal("fixed history table and detail do not identify both commits", history.model.Count(), v.ComparedInfo)
	}
	settleKeyboard(tt)
	if err := tt.Click("交换比较方向"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "comparison.swap" || wait(r).Status != "completed" {
		t.Fatal(r)
	}
	settleKeyboard(tt)
	options := comparisonOptions(q)
	sources := a.diffUIState(q).Sources
	if options.Endpoints[0].OID != next.OID || options.Endpoints[1].OID != old.OID || sources[0].Revision != next.OID || sources[1].Revision != old.OID {
		t.Fatal("swap did not update the table and file diff together", options, sources)
	}
	if restored := restorePresentationPage(t, q); comparisonOptions(restored).Endpoints[0].Subject != "Second" || comparisonOptions(restored).Endpoints[1].Subject != "First" {
		t.Fatal("fixed comparison metadata did not restore", comparisonOptions(restored))
	}
	if err := tt.Click("提交差距"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	for a.comparisonHistoryRead.job.busy {
		fileSelectionApply(t, queue)
	}
	settleKeyboard(tt)
	state := comparisonOptions(q).History
	if state.Status != "ready" || state.OldCount != 1 || state.NewCount != 0 || !tt.HasText("旧侧独有 1 · 新侧独有 0") || len(q.comparisonHistory.common.Rows) != 2 {
		t.Fatal("comparison timeline lost range or boundary", state, a.error)
	}
	if err := tt.Click("显示共同提交"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !q.comparisonCommon || !tt.HasText("历史列表") {
		t.Fatal("shared commits replaced the history table")
	}
	if err := tt.Click("只看当前文件"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	for a.comparisonHistoryRead.job.busy {
		fileSelectionApply(t, queue)
	}
	settleKeyboard(tt)
	if state := comparisonOptions(q).History; state.Status != "ready" || !state.FilterFile || state.Path != q.currentPath || state.OldCount != 1 {
		t.Fatal("comparison timeline did not filter by selected file", state)
	}
	if err := tt.Click("提交 · " + a.short(next.OID)); err != nil {
		t.Fatal(err)
	}
	r, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if done := wait(r); done.CommandID != "history.locate" || done.Status != "completed" || a.current().current() == q || a.current().current().commit.OID != next.OID {
		t.Fatal("comparison history row did not navigate to the commit", done.CommandID, done.Status, done.Error, a.error)
	}
}
