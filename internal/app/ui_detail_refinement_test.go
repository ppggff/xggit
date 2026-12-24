package app

import (
	"github.com/egoist/mygo/ui"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/historyui"
)

func TestHistorySlashTypeChooserPreservesDraftAndUsesCommand(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "search.input", cmdexec.Args{Query: cmdexec.Text("未提交草稿"), Kind: "commit"})
	before := p.query
	r := historyui.New()
	tt := ui.NewTester(func(c *ui.Context) {
		f := a.projectHistory(c, a.current(), p)
		bridge, commands := a.bindHistoryCommands(f)
		report := r.Render(c, f.model, commands)
		if err := a.consumeHistoryReport(f, bridge, report); err != nil {
			t.Fatal(err)
		}
	}, 1100, 600)
	if err := tt.Click("选择搜索类型"); err != nil {
		t.Fatal(err)
	}
	tt.Type("作者")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if p.draft.Kind() != "作者" || p.draft.Text() != "未提交草稿" || !reflect.DeepEqual(p.query, before) {
		t.Fatal("type changed applied search or draft", p.draft.Kind(), p.draft.Text(), p.query)
	}
	last := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if last.CommandID != "search.input" || last.Status != "completed" {
		t.Fatal(last)
	}
	if err := tt.Click("恢复综合搜索"); err != nil {
		t.Fatal(err)
	}
	if p.draft.Kind() != "提交" || p.draft.Text() != "未提交草稿" {
		t.Fatal("clear type lost draft")
	}
	fresh := restorePresentationPage(t, p)
	if fresh.draft.Kind() != p.draft.Kind() || fresh.draft.Text() != p.draft.Text() {
		t.Fatal("draft/type not restored")
	}
	// A slash at the start opens a transient chooser, without entering the draft.
	readRun(t, a, wait, "search.input", cmdexec.Args{Query: cmdexec.Text("")})
	tt.Frame()
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	if _, ok := tt.Find("筛选搜索类型"); !ok {
		t.Fatal("slash did not open chooser")
	}
	if p.draft.Text() != "" {
		t.Fatal("slash leaked into draft")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("src")
	tt.Type("/")
	if p.draft.Text() != "src/" {
		t.Fatal("ordinary slash consumed", p.draft.Text())
	}
}
