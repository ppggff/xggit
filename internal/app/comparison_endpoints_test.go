package app

import (
	"bytes"
	"image"
	"maps"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/compare"

	"github.com/egoist/mygo/ui"
)

func TestPendingComparisonKeepsDisplayedDetailControls(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	one := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if done := finishHistorySelection(t, a, queue, one); done.Status != "completed" {
		t.Fatal(done.Error)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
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
	comparison := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(0), p.timeline.ID(1)}})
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
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	first, second := p.timeline.ID(1), p.timeline.ID(0)
	if done := wait(selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{first, second}})); done.Status != "completed" {
		t.Fatal(done)
	}
	readRun(t, a, wait, "comparison.pin", cmdexec.Args{})
	p = a.current().current()
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "README.md"})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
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
	if read.Status != "accepted" || !p.fileJob.Busy {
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
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	if got := wait(selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{old.OID, next.OID}})); got.Status != "completed" {
		t.Fatal(got)
	}
	tt := ui.NewTester(a.view, 1100, 720)
	settleKeyboard(tt)
	if err := tt.Click("仅显示比较项"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !p.compare.Only() || !tt.HasText("显示全部历史") || !tt.HasText("历史列表") {
		t.Fatal("history presentation did not switch to the endpoints", a.error)
	}
	pair := p.Comparison
	if err := tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if done := wait(r); done.CommandID != "comparison.inspect" || done.Status != "completed" || p.commit.OID != old.OID || a.current().current() != p {
		t.Fatal("historical compare row did not open the commit in place", done, a.error)
	}
	settleKeyboard(tt)
	if options := comparisonOptions(p); options.InspectedCommit != old.OID || !options.OnlyItems || options.Endpoints[1].OID != next.OID || !tt.HasText("返回比较") || !tt.HasText("Second") {
		t.Fatal("inspection replaced the comparison list", options, a.error)
	}
	if saved := capturePage(p); saved.Comparison != pair || len(saved.Selected) != 2 {
		t.Fatal("workspace capture did not preserve the original comparison", saved.Comparison, saved.Selected)
	}
	if err := tt.Click("返回比较"); err != nil {
		t.Fatal(err)
	}
	r, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if done := wait(r); done.CommandID != "comparison.inspect" || done.Status != "completed" || p.Comparison != pair || p.compare.Visiting() {
		t.Fatal("return did not restore the original pair", done, a.error)
	}
	settleKeyboard(tt)
	if restored := restorePresentationPage(t, p); !restored.compare.Only() {
		t.Fatal("history comparison-only view did not restore")
	}
	if err := tt.Click("显示全部历史"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if p.compare.Only() || p.timeline.Selected().Len() != 2 {
		t.Fatal("full history did not resume with both selections")
	}
	readRun(t, a, wait, "comparison.pin", cmdexec.Args{})
	q := a.current().current()
	if q == p || q.kind != "compare" {
		t.Fatal("fixed comparison did not open")
	}
	readRun(t, a, wait, "layout.panel", cmdexec.Args{Panel: "commit-info", Visible: cmdexec.Bool(true)})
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
	r, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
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
	for a.comparisonHistoryRead.job.Busy {
		fileSelectionApply(t, queue)
	}
	settleKeyboard(tt)
	state := comparisonOptions(q).History
	if state.Status != "ready" || state.OldCount != 1 || state.NewCount != 0 || !tt.HasText("旧侧独有 1 · 新侧独有 0") || len(maps.Collect(q.compare.Timeline().Sides())) != 2 {
		t.Fatal("comparison timeline lost range or boundary", state, a.error)
	}
	if err := tt.Click("显示共同提交"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !q.compare.Shows(compare.Shared) || !tt.HasText("历史列表") {
		t.Fatal("shared commits replaced the history table")
	}
	if err := tt.Click("只看当前文件"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	for a.comparisonHistoryRead.job.Busy {
		fileSelectionApply(t, queue)
	}
	settleKeyboard(tt)
	if state := comparisonOptions(q).History; state.Status != "ready" || !state.FilterFile || state.Path != q.currentPath || state.OldCount != 1 {
		t.Fatal("comparison timeline did not filter by selected file", state)
	}
	base, path := q.Comparison, q.currentPath
	tabCount := a.current().pages.Len()
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	r, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if done := wait(r); done.CommandID != "comparison.inspect" || done.Status != "completed" || a.current().current() != q || q.commit.OID != next.OID || q.comparison().Explicit() {
		t.Fatal("comparison history row did not open the commit in place", done, a.error)
	}
	settleKeyboard(tt)
	if options := comparisonOptions(q); options.InspectedCommit != next.OID || options.Endpoints[0].OID != base.Old || options.History.Path != path || !tt.HasText("返回比较") {
		t.Fatal("inspection replaced the pinned file comparison", options, a.error)
	}
	if err := tt.Click("返回比较"); err != nil {
		t.Fatal(err)
	}
	r, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if done := wait(r); done.CommandID != "comparison.inspect" || done.Status != "completed" || q.Comparison != base || q.currentPath != path || a.current().pages.Len() != tabCount || q.compare.Visiting() {
		t.Fatal("return lost the pinned comparison, file or tab", done, a.error)
	}
}

func TestComparisonInspectionSupersedesPendingReads(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.ID(1), p.timeline.ID(0)
	wait(selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{old, next}}))
	readRun(t, a, wait, "comparison.pin", cmdexec.Args{})
	p = a.current().current()
	initial, path := p.Comparison, p.currentPath
	inspect := func(oid string) cmdexec.Result {
		return a.ExecuteUICommand(a.pageCommandRequest("comparison.inspect", string(cmdexec.EncodeArgs(cmdexec.Args{Target: oid}))))
	}
	if rejected := inspect("not-a-comparison-row"); rejected.Error == nil || p.compare.Visiting() {
		t.Fatal("comparison inspection accepted a foreign row", rejected)
	}
	first := inspect(old)
	if first.Status != "accepted" || !p.detail.next.selected || !renderedDetailPage(p).comparison().Explicit() {
		t.Fatal("first read did not retain the comparison while loading", first)
	}
	second := inspect(next)
	if second.Status != "accepted" || p.commit.OID != next {
		t.Fatal("a new row did not supersede the previous selection", second)
	}
	back := inspect("")
	if done := wait(back); done.Status != "completed" || p.compare.Visiting() || p.Comparison != initial || p.currentPath != path || !p.comparison().Explicit() {
		t.Fatal("pending inspection replaced the restored comparison", done, p.Comparison, p.currentPath)
	}
	for _, request := range []cmdexec.Result{first, second} {
		if done := wait(request); done.Status != "canceled" && done.Status != "superseded" {
			t.Fatal("a canceled inspection could still publish", done)
		}
	}
}
