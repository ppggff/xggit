package app

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/operations"

	"github.com/egoist/mygo/ui"
)

func TestUIDetailsTodoEmptySelectionClearsFilterWithoutReselect(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	wait(collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.commit.OID, Body: "visible thread"}))
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	s := a.current()
	target := s.current()
	var id string
	for _, th := range a.collaboration.store.Snapshot().Threads {
		id = "thread:" + th.ID
		break
	}
	collabRun(t, a, target, "collaboration.view", collaboration.Request{Kind: "select", Target: id})
	collabRun(t, a, target, "collaboration.view", collaboration.Request{Kind: "filter", Status: "done"})
	tt := ui.NewTester(func(c *ui.Context) { a.workspace(c, s) }, 620, 480)
	settleKeyboard(tt)
	if !tt.HasText("筛选外") || !tt.HasText("没有符合当前筛选的 Todo") {
		t.Fatal(tt.Texts())
	}
	n := len(a.commands.order)
	if err := tt.Click("清除条件"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	m := a.collaborationModel(s, target, false, nil)
	if n >= len(a.commands.order) || mustUICommandResult(t, a, a.commands.order[n]).CommandID != "collaboration.view" || m.Filter != "" || m.Selected != id || len(m.Entries) != 1 || tt.HasText("筛选外") {
		t.Fatal("filter or selection changed unexpectedly", m.Filter, m.Selected, len(m.Entries))
	}
}

func TestUIDetailsFilePickerReturnHintFollowsInput(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	tt := ui.NewTester(a.versionsView, 760, 460)
	settleKeyboard(tt)
	if !tt.HasText("↵ 加载文件 · Esc 关闭") {
		t.Fatal(tt.Texts())
	}
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	settleKeyboard(tt)
	if !tt.HasText("↑↓ 选择 · ↵ 打开文件历史 · Esc 关闭") {
		t.Fatal(tt.Texts())
	}
}

func TestUIDetailsLibraryRevealOnlyOnExplicitTarget(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.uiPost = func(f func()) { f() }
	auxiliaryRun(t, a, "commands.library.open", cmdexec.Args{Target: "history.scope"})
	tt := ui.NewTester(a.commandLibraryView, 554, 462)
	settleKeyboard(tt)
	p := &a.commands.library
	if p.List().Y <= 0 || p.RevealSerial() == 0 {
		t.Fatal("target outside viewport", p.List().Y, p.RevealSerial())
	}
	before := p.Save()
	before.ListY = 18
	n := len(a.commands.order)
	*p = p.Restore(before)
	settleKeyboard(tt)
	if p.List().Y != 18 || p.RevealSerial() != 0 || len(a.commands.order) != n {
		t.Fatal("restore moved list or replayed", p.List().Y, p.RevealSerial())
	}
}

func TestUIDetailsComparisonDirectionTracksSwap(t *testing.T) {
	a, p, q := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, q, r) }
	wait(selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(1), p.timeline.ID(0)}}))
	readRun(t, a, wait, "comparison.pin", cmdexec.Args{})
	page := a.current().current()
	old, newID := page.Comparison.Old, page.Comparison.New
	tt := ui.NewTester(func(c *ui.Context) { a.workspace(c, a.current()) }, 555, 490)
	for i := 0; i < 2; i++ {
		settleKeyboard(tt)
		if !tt.HasText("旧") || !tt.HasText("新") || !tt.HasText("旧侧 "+a.short(old)) || !tt.HasText("新侧 "+a.short(newID)) {
			t.Fatal(tt.Texts())
		}
		if i == 0 {
			readRun(t, a, wait, "comparison.swap", cmdexec.Args{})
			old, newID = newID, old
		}
	}
}

func TestUIDetailsOperationInspectionStaysBelowTarget(t *testing.T) {
	_, record, tt := operationsRecordFixture(t)
	label := operations.Kind(record.Kind, wordsIn("")) + " · " + operations.Status(record.Status, wordsIn(""))
	settleKeyboard(tt)
	before, ok := tt.Find(label)
	if !ok {
		t.Fatal(label)
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	after, ok := tt.Find(label)
	if !ok || after.Y != before.Y || !tt.HasText("operations.select") || !tt.HasText("main") {
		t.Fatal(before, after, tt.Texts())
	}
}
