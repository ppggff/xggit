package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/workspacenav"
)

func TestActivityNativePendingCancelCannotCrossTaskReplacement(t *testing.T) {
	a, s, p := operationFixture(t)
	p.fileJob = cmdexec.Slot{Busy: true, Seq: 4}
	showActivity(a, true)
	_ = s
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			p.fileJob = cmdexec.Slot{Busy: true, Seq: 5}
			replace = false
		}
		a.activityPanel(c, a.activityJobs())
	}, 420, 360)
	bounds, ok := tt.Find("取消 · 读取文件")
	if !ok {
		t.Fatal("cancel not rendered")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if !p.fileJob.Busy || p.fileJob.Seq != 5 || len(a.commands.order) != 0 {
		t.Fatal("pending native click canceled replacement task", p.fileJob.Busy, p.fileJob.Seq, len(a.commands.order))
	}
}

func TestActivityNativePendingCancelCannotCrossSameSavedIDPageRebuild(t *testing.T) {
	a, s, old := operationFixture(t)
	old.fileJob = cmdexec.Slot{Busy: true, Seq: 4}
	showActivity(a, true)
	replacement := newPage(s.repo, "replacement", "history")
	replacement.id = old.id
	replacement.fileJob = cmdexec.Slot{Busy: true, Seq: 4}
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			s.pages = workspacenav.Of(replacement)
			s.workPages = map[string]*page{s.repo.Path: replacement}
			s.pages.SelectAt(0)
			replace = false
		}
		a.activityPanel(c, a.activityJobs())
	}, 420, 360)
	bounds, ok := tt.Find("取消 · 读取文件")
	if !ok {
		t.Fatal("cancel missing")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if !replacement.fileJob.Busy || replacement.fileJob.Seq != 4 || len(a.commands.order) != 0 {
		t.Fatal("old native click crossed reconstructed page")
	}
}
func TestActivityRecentUIUsesOneRootAndItsActualAuxiliaryClose(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.blame", cmdexec.Args{Revision: p.commit.OID, Path: "README.md"})
	readRun(t, a, wait, "page.activate", cmdexec.Args{Page: p.id})
	showActivity(a, true)
	var recent activityRecent
	for _, row := range a.activityRecents() {
		if row.PageKind == "blame" && row.Disabled == "" {
			recent = row
			break
		}
	}
	if recent.ID == "" {
		t.Fatal("missing blame recent")
	}
	before := len(a.commands.order)
	tt := ui.NewTester(func(c *ui.Context) { a.activityPanel(c, a.activityJobs()) }, 420, 360)
	if err := tt.Click(recent.Title); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != before+1 {
		t.Fatal("recent UI created unrelated roots", len(a.commands.order)-before)
	}
	id := a.commands.order[len(a.commands.order)-1]
	pending, _ := a.UICommandResult(id)
	result := wait(pending)
	if result.Status != "completed" || a.current().current().kind != "blame" || a.current().current().currentPath != "README.md" || a.activity.State.Open() {
		t.Fatal("recent UI lost target or success dismissal", result.Status, result.Error, a.activity.State.Open())
	}
	found := false
	for _, receipt := range result.Receipts {
		for _, effect := range receipt.Effects {
			if feature.PanelFact.In(effect.After) != nil && feature.PanelFact.In(effect.After).Panel == "activity" && !feature.PanelFact.In(effect.After).Visible {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("activity close was not coordinated by actual navigation root")
	}
}
