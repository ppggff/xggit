package app

import (
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/shellui"

	"github.com/egoist/mygo/ui"
)

func newShellProgressTester(t *testing.T, a *App) *ui.Tester {
	t.Helper()
	return ui.NewTester(func(c *ui.Context) {
		f := a.projectShellStatus(c)
		report := shellui.RenderStatus(c, f.model)
		if len(report.Actions) > 0 {
			if err := a.consumeShellStatus(f, report); err != nil {
				t.Error(err)
			}
		}
	}, 600, 400)
}

func clickShellProgressCancel(t *testing.T, a *App, name string) {
	t.Helper()
	tt := newShellProgressTester(t, a)
	tt.Advance(shellProgressDelay)
	tt.Frame()
	if v := a.shellProgressUIState(tt.Now()); v == nil || v.Name != name {
		t.Fatal("wrong task offered for cancellation", v)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
}

func TestShellProgressCommitReadingDelayAndCancellation(t *testing.T) {
	for _, slow := range []bool{false, true} {
		name := "ready before deadline"
		if slow {
			name = "cancel after deadline"
		}
		t.Run(name, func(t *testing.T) {
			a, p, queue := historyReadFixture(t)
			a.prefs.ActivityMotionDisabled = true
			tt := ui.NewTester(a.shellView, 900, 520)
			settleKeyboard(tt)
			bellBefore, _ := tt.Find("通知记录")
			target := p.timeline.ID(1)
			selection := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{target}})
			if selection.Status != "accepted" || !p.detailJob.Busy {
				t.Fatal(selection)
			}
			p.detailJob.Started = tt.Now()
			tt.Frame()
			tt.Advance(shellProgressDelay - time.Millisecond)
			if tt.HasText("读取提交详情") || tt.HasText("读取当前目标…") || tt.HasText("取消读取") {
				t.Fatal("reading feedback flashed before the delay")
			}
			if _, ok := tt.Find("刷新"); !ok {
				t.Fatal("page header displaced its refresh control")
			}
			if !slow {
				if result := finishHistorySelection(t, a, queue, selection); result.Status != "completed" || p.CommitID() != target || p.CurrentPath() == "" {
					t.Fatal("commit details were not delivered", result)
				}
				tt.Advance(2 * time.Millisecond)
				if tt.HasText("读取提交详情") {
					t.Fatal("a completed read still appeared after the deadline")
				}
				return
			}
			tt.Advance(2 * time.Millisecond)
			cancel, found := tt.Find("取消")
			bell, bellFound := tt.Find("通知记录")
			if !tt.HasText("读取提交详情") || !found || !bellFound || bell != bellBefore || cancel.X+cancel.W >= bell.X {
				t.Fatal("scheduled progress did not appear left of the stable bell", cancel, bell, bellBefore)
			}
			progress := a.shellProgressUIState(tt.Now())
			if progress == nil || progress.Name != "detail" || progress.Generation != p.detailJob.Seq || progress.Cancel == nil || progress.Cancel.ID != "task.cancel" {
				t.Fatal("progress did not expose the active task", progress)
			}
			if err := tt.Click("取消"); err != nil {
				t.Fatal(err)
			}
			if result := finishHistorySelection(t, a, queue, selection); result.Status != "canceled" || p.detailJob.Busy {
				t.Fatal("cancel did not settle the reading command", result)
			}
			receiveProfileCallback(t, queue)()
			tt.Frame()
			if tt.HasText("读取提交详情") || p.CurrentPath() != "" {
				t.Fatal("late completion reinstalled canceled details")
			}
		})
	}
}

func TestShellProgressIgnoresReplacingTaskAndPage(t *testing.T) {
	a, s, p := operationFixture(t)
	other := newPage(s.repo, "Other", "history")
	other.installPageState(other.WithID("other"))
	p.detailJob = cmdexec.Slot{Busy: true, Seq: 3}
	var f shellStatusFrame
	ui.NewTester(func(c *ui.Context) { f = a.projectShellStatus(c) }, 400, 200).Frame()
	if f.model.Cancel.Key == "" {
		t.Fatal("missing original cancel request")
	}
	report := shellui.Report{Scene: f.scene, Token: f.token, Actions: []shellui.Action{{Scene: f.scene, Token: f.token, Key: f.model.Cancel.Key, Source: "button"}}}
	count := a.commands.Len()
	p.detailJob.Seq++
	if err := a.consumeShellStatus(f, report); err != nil || !p.detailJob.Busy || a.commands.Len() != count {
		t.Fatal("stale progress issued a command against a replacement", err)
	}
	p.detailJob.Seq--
	s.pages.Append(other)
	s.pages.Select(other)
	other.referenceJob = cmdexec.Slot{Busy: true, Seq: 1}
	s.moduleJob = cmdexec.Slot{Busy: true, Seq: 1}
	if err := a.consumeShellStatus(f, report); err != nil || !p.detailJob.Busy || a.commands.Len() != count || a.UIState().Activity.Progress != nil {
		t.Fatal("stale action remained or a passive read became foreground after switching tabs", err)
	}
}
