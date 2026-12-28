package app

import (
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/history"

	"github.com/egoist/mygo/ui"

	"xggit/internal/activityui"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/activity"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

func onlyJob(t *testing.T, a *App) activity.Job {
	t.Helper()
	jobs := a.activityJobs()
	if len(jobs) != 1 {
		t.Fatal(jobs)
	}
	return jobs[0]
}

func TestActivityJobsNameRepositoryPageAndFile(t *testing.T) {
	a, s, p := operationFixture(t)
	s.locateJob = cmdexec.Slot{Busy: true, Seq: 1}
	if j := onlyJob(t, a); j.Owner != "/repo/.git" || j.Context != "repo" || j.Cancel == nil {
		t.Error("repository", j)
	}
	s.locateJob = cmdexec.Slot{}
	p.installPageState(p.WithPath("deep/a.go"))
	p.detailJob = cmdexec.Slot{Busy: true, Seq: 2}
	if j := onlyJob(t, a); j.Owner != p.ID() || j.Context != "repo · 历史" {
		t.Error("page", j)
	}
	p.detailJob, p.fileJob = cmdexec.Slot{}, cmdexec.Slot{Busy: true, Seq: 3}
	if j := onlyJob(t, a); j.Context != "repo · 历史 · deep/a.go" {
		t.Error("file", j)
	}
	p.installPageState(p.WithTitle("源码 · deep/a.go"))
	if j := onlyJob(t, a); j.Context != "repo · 源码 · deep/a.go" {
		t.Error("file of the title", j)
	}
	p.installPageState(p.WithTitle("历史").WithPath(""))
	if j := onlyJob(t, a); j.Context != "repo · 历史" {
		t.Error("no file", j)
	}
	p.installPageState(p.WithKind(pagekind.Working).WithScope("staged"))
	if j := onlyJob(t, a); j.Context != "repo · "+a.tr(discussion.ScopeLabel("staged")) {
		t.Error("working tree", j)
	}
}

// The file that was asked for is named before it is shown.
func TestActivityJobNamesTheRequestedFile(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	if j := onlyJob(t, a); p.CurrentPath() != "README.md" || j.Name != "file" || !strings.HasSuffix(j.Context, " · other.txt") {
		t.Error(j, p.CurrentPath())
	}
	wait(r)
}

func TestActivityListsDetailsOfTheShownHistory(t *testing.T) {
	a, s, p := operationFixture(t)
	p.enrich = historyEnrichment{state: history.Enrich(p.historyIndex, history.Background{Started: time.Now(), Done: 1, Total: 9, Generation: 4, Failure: "offline"}, history.Messages{})}
	j := onlyJob(t, a)
	if j.Name != "history-enrich" || j.Icon != "refresh" || j.Owner != p.ID() || j.Generation != 4 || j.Context != "repo · 历史 offline" || j.Title != "提交信息加载失败 1 / 9" || j.Action != "重试" || j.Cancel == nil || j.Cancel.ID != "history.background" {
		t.Error(j)
	}
	for name, change := range map[string]func(){
		"complete": func() {
			v := p.enrich.state.Progress()
			v.Complete = true
			p.enrich.state = history.Enrich(p.historyIndex, v, p.enrich.state.Blocks())
		},
		"other index": func() {
			p.enrich.state = history.Enrich(&gitread.HistoryIndex{}, p.enrich.state.Progress(), p.enrich.state.Blocks())
		},
		"unavailable": func() { s.unavailable = savedPlaceholder(savedSession{}) },
		"closed":      func() { s.repo = nil },
	} {
		enrich, repo := p.enrich, s.repo
		change()
		if jobs := a.activityJobs(); len(jobs) != 0 {
			t.Error(name, jobs)
		}
		p.enrich, s.repo, s.unavailable = enrich, repo, unavailableSession{}
	}
	p.primaryJob = cmdexec.Slot{Busy: true}
	if j := onlyJob(t, a); j.Name != "history" {
		t.Error("reads the history", j)
	}
}

func TestActivityWithoutARepository(t *testing.T) {
	a, s, _ := operationFixture(t)
	one := a.activityHost().Front()
	s.commandEpoch++
	if two := a.activityHost().Front(); one == "" || one == two {
		t.Error("the same repository", one, two)
	}
	a.sessions = workspacenav.Of[*session]()
	if a.activityHost().Front() != "" {
		t.Error("a repository in front")
	}
}

func TestNamedTaskAndItsIdentity(t *testing.T) {
	a, s, _ := operationFixture(t)
	s.locateJob = cmdexec.Slot{Busy: true, Seq: 1}
	program, _ := a.connections.Slots()
	if id, cancel := a.namedTask("git-configuration"); id != "" || cancel != nil {
		t.Error("an idle task runs", id)
	}
	old := a.jobIdentity(commandJobRef{job: program, name: "git-configuration"})
	if a.taskRuns(old) || a.taskRuns("other") {
		t.Error("an idle task runs")
	}
	program.Busy, program.Seq = true, 2
	id, cancel := a.namedTask("git-configuration")
	if id == "" || id == old || cancel == nil || cancel.ID != "task.cancel" || !a.taskRuns(id) || a.taskRuns(old) {
		t.Error(id, cancel)
	}
}

func TestActivityButtonMeasuresAndReportsFailures(t *testing.T) {
	a, _, _ := operationFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.activityButton(c, 300, true) }, 420, 360)
	if v := a.UIState().Activity; v.Width == 0 || !v.NameVisible {
		t.Error("not measured", v)
	}
	a.closing = true
	if err := tt.Click("活动与最近浏览"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if a.error == "" || a.activity.State.Open() {
		t.Error("the refusal is not shown")
	}
}

// A place that went away after it was drawn is refused as the navigator does.
func TestActivityRecentKeepsItsCandidate(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.blame", tabExample{Revision: p.CommitID(), Path: "README.md"})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	showActivity(a, true)
	var frame activityFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.activityFrame(c, a.activityJobs()) }, 420, 360)
	for id, v := range frame.recents {
		if v.Kind != "page" || v.Disabled != "" {
			continue
		}
		v.Disabled = "drawn as gone"
		frame.recents[id] = v
		err := a.consumeActivity(frame, []activityui.Action{{Kind: activityui.OpenRecent, Key: id}})
		if err == nil || !strings.Contains(err.Error(), "drawn as gone") {
			t.Error("the candidate was not used", err)
		}
		return
	}
	t.Fatal("no recent page")
}
