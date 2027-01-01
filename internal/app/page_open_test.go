package app

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature"

	"github.com/egoist/mygo/ui"
)

// Preserve a real, nonempty source selection across navigation and failed reads.
func selectedPageOpenReading(t *testing.T, a *App, p *page, wait func(cmdexec.Result) cmdexec.Result) *pageReading {
	t.Helper()
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "other.txt"})
	readRun(t, a, wait, "file.view", displayExample{Page: p.ID(), Mode: "source"})
	readRun(t, a, wait, "reader.control", readerInput{Page: p.ID(), Scope: "page", Target: "source", Mode: "find.all", Query: cmdexec.Text("new")})
	saved := captureReading(p)
	if saved.Code == nil || len(saved.Code.Selections) != 1 || saved.Code.Selections[0].Anchor == saved.Code.Selections[0].Head {
		t.Fatal("no source selection to preserve", saved.Code)
	}
	return saved
}

func TestPageOpenRepeatedTodoKeepsBothPages(t *testing.T) {
	a, origin, wait := collaborationFixture(t)
	s := a.current()
	origin.timeline = origin.timeline.WithDraft(origin.timeline.Draft().WithText("unsubmitted history filter"))
	originalReading := selectedPageOpenReading(t, a, origin, wait)
	firstOpen := readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	first := s.current()
	collabRun(t, a, first, "collaboration.view", collaboration.Request{Kind: "filter", Title: "first list"})
	{
		v := first.collaborationValue()
		v.ListScroll = 71
		first.installCollaborationView(v)
	}
	newOpen := readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	second := s.current()
	collabRun(t, a, second, "collaboration.view", collaboration.Request{Kind: "filter", Title: "second list"})
	{
		v := second.collaborationValue()
		v.ListScroll = 23
		second.installCollaborationView(v)
	}
	if first == second || first.ID() == second.ID() || !reflect.DeepEqual(lifecycleFacts(firstOpen), []string{"page.created"}) || !reflect.DeepEqual(lifecycleFacts(newOpen), []string{"page.created"}) {
		t.Fatal("explicit new did not create an independent page")
	}
	for _, step := range []struct{ origin, want *page }{{second, second}, {origin, first}, {first, first}, {second, second}} {
		r := readRun(t, a, wait, "todo.open", cmdexec.Address{Page: step.origin.ID()})
		if s.current() != step.want || s.pages.Len() != 3 || !reflect.DeepEqual(lifecycleFacts(r), []string{"page.activated"}) || feature.LifecycleFact.In(r.Receipts[0].Effects[0].After).PageID != step.want.ID() {
			t.Fatal("repeated open selected or created a different page", r)
		}
	}
	a.captureSessions()
	saved := checkpoints.session.Decoded(checkpoints.session.Encoded(a.prefs.OpenSessions[0]))
	if saved.Active != 2 || len(saved.Pages) != 3 || saved.Pages[1].PageID != first.ID() || saved.Pages[2].PageID != second.ID() ||
		saved.Pages[1].Collaboration.Query != "first list" || saved.Pages[1].Collaboration.ListScroll != 71 ||
		saved.Pages[2].Collaboration.Query != "second list" || saved.Pages[2].Collaboration.ListScroll != 23 ||
		origin.timeline.Draft().Text() != "unsubmitted history filter" || !reflect.DeepEqual(captureReading(origin), originalReading) {
		t.Fatal("opening or reusing pages lost their independent inputs or reading")
	}
}

func TestPageOpenFailureAndCancellationBeforeCreation(t *testing.T) {
	for _, mode := range []string{"failed", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			creationStash(t, a, p)
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unfinished filter"))
			reading := selectedPageOpenReading(t, a, p, wait)
			target := s.stashes[0].OID
			if mode == "failed" {
				target = strings.Repeat("0", len(target))
			}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("stash.open", tabExample{Target: target}))
			if r.Status != "accepted" || len(r.Receipts) != 0 {
				t.Fatal("unexpected initial publication", r)
			}
			var deliver func()
			select {
			case deliver = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("stash read never returned")
			}
			if mode == "canceled" {
				readRun(t, a, wait, "page.cancel", cmdexec.Address{Page: p.ID()})
			}
			deliver()
			done, _ := a.UICommandResult(r.RequestID)
			if done.Status != mode || len(done.Receipts) != 0 || s.pages.Len() != 1 || s.current() != p ||
				p.timeline.Draft().Text() != "unfinished filter" || !reflect.DeepEqual(captureReading(p), reading) {
				t.Fatal("failed or canceled preparatory read changed the source", done)
			}
			retry := a.ExecuteUICommand(a.pageExportRequest("stash.open", tabExample{Target: s.stashes[0].OID}))
			retry = waitReadLifecycle(t, a, q, retry)
			if retry.Status != "completed" || len(presentationFacts(retry, "page.created")) != 1 || s.pages.Len() != 2 || s.current().Kind() != "stash" {
				t.Fatal("retry did not publish exactly one page", retry)
			}
		})
	}
}

func TestPageOpenRepeatAfterTagFailureOrCancel(t *testing.T) {
	for _, mode := range []string{"failed", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			s := a.current()
			name, object := typedTagFixture(t, a, "annotated")
			origin.timeline = origin.timeline.WithDraft(origin.timeline.Draft().WithText("unsubmitted"))
			reading := selectedPageOpenReading(t, a, origin, wait)
			if mode == "failed" {
				path := filepath.Join(origin.repo.Common, "objects", object[:2], object[2:])
				if err := os.Rename(path, path+".hold"); err != nil {
					t.Fatal(err)
				}
			}
			q := fileSelectionQueue(a)
			open := func() cmdexec.Result {
				return a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Target: name}))
			}
			showActivity(a, true)
			r := open()
			dest := s.current()
			if r.Status != "accepted" || dest == origin || len(presentationFacts(r, "tag.page.created")) != 1 {
				t.Fatal("tag must publish its page before reading", r)
			}
			assertReuse := func() {
				t.Helper()
				again := open()
				if !a.activity.State.Open() || len(presentationFacts(again, "panel.closed")) != 0 {
					t.Fatal("a pending, canceled or failed tag cannot dismiss its source")
				}
				if again.Status != "completed" || s.current() != dest || s.pages.Len() != 2 || len(again.Tasks) != 0 ||
					len(presentationFacts(again, "tag.page.activated")) != 1 || again.Target.DestinationPageID != dest.ID() {
					t.Fatal("reopen duplicated the page or started another read", again)
				}
			}
			assertReuse()
			if mode == "canceled" {
				cancel := a.ExecuteUICommand(a.pageExportRequest("page.cancel", tabExample{Target: "tag"}))
				if cancel.Status != "completed" {
					t.Fatal(cancel)
				}
			}
			fileSelectionApply(t, q)
			done, _ := a.UICommandResult(r.RequestID)
			expectedReceipts := 1
			if mode == "failed" {
				expectedReceipts++
				if len(presentationFacts(done, "page.body.failed")) != 1 {
					t.Fatal("missing tag failure receipt", done)
				}
			}
			if done.Status != mode || len(done.Receipts) != expectedReceipts || dest.tagContent.Loaded() {
				t.Fatal("terminal tag read changed its published prefix", done)
			}
			assertReuse()
			if origin.timeline.Draft().Text() != "unsubmitted" || !reflect.DeepEqual(captureReading(origin), reading) {
				t.Fatal("source filter or reading changed")
			}
		})
	}
}

func TestPageOpenTagHandoffPrecedesSteering(t *testing.T) {
	a, origin, wait := collaborationFixture(t)
	name, _ := typedTagFixture(t, a, "annotated")
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	s, p := a.current(), a.current().current()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "todo:new"})
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("Todo 正文"); err != nil {
		t.Fatal(err)
	}
	tt.Type("confirmed")
	tt.Compose("候选", 2)
	steered := false
	s.undoRun.cancel = func() { steered = true }
	defer func() { s.undoRun.cancel = nil }()
	r := a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Target: name}))
	if r.Status != "rejected" || r.Error == nil || r.Error.Code != "input_in_progress" || steered || s.current() != p || s.pages.Len() != 2 || len(r.Receipts) != 0 || s.pages.At(0) != origin {
		t.Fatal("tag navigation interrupted composition or published a page", r)
	}
}

func TestPageOpenTodoFromApplicationMenu(t *testing.T) {
	a, origin, wait := collaborationFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1000) }, 1000, 100)
	for i := 0; i < 2; i++ {
		if err := tt.Click("应用菜单"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("仓库 Todo 与讨论"); err != nil {
			t.Fatal(err)
		}
		if s.pages.Len() != 2 || s.current().Kind() != "todo" {
			t.Fatal("native menu did not open one Todo page", a.error)
		}
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
		tt.Frame()
	}
}

func TestPageOpenCachedFileHandoffKeepsPickerAndJobs(t *testing.T) {
	a, origin, wait := collaborationFixture(t)
	s := a.current()
	readRun(t, a, wait, "file.history", tabExample{Revision: origin.repo.Head, Path: "other.txt"})
	cached := s.current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	collabRun(t, a, origin, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + origin.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	tt.Compose("候选", 2)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.select", tabExample{Path: "other.txt"})
	if input, ok := a.captureCollaborationInput(s, origin); !ok || !input.Composing {
		t.Fatal("missing live source composition")
	}
	before := versionWindow(a)
	steered := false
	s.workJob = cmdexec.Slot{Busy: true, Cancel: func() { steered = true }}
	r := a.ExecuteUICommand(a.pageExportRequest("navigation.files.activate", tabExample{Path: "other.txt"}))
	if r.Status != "rejected" || r.Error == nil || r.Error.Code != "input_in_progress" || len(r.Receipts) != 0 || steered || !s.workJob.Busy || s.current() != origin || s.pages.At(1) != cached || versionWindow(a) != before {
		t.Fatal("blocked cached open altered the picker, roster or existing task", r.Status, r.Error, steered)
	}
}

func TestPageOpenMenuCannotReviveAfterPageRoundTrip(t *testing.T) {
	a, origin, wait := collaborationFixture(t)
	s := a.current()
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := s.current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1000) }, 1000, 100)
	if err := tt.Click("应用菜单"); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: todo.ID()})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	tt.Frame()
	before := a.commands.Len()
	if err := tt.ChooseMenuItem("仓库 Todo 与讨论"); err != nil {
		t.Fatal(err)
	}
	if s.current() != origin || s.pages.Len() != 2 || a.commands.Len() != before {
		t.Fatal("previous menu reopened Todo after the original page lost focus")
	}
}

func TestActivityArrivalRetiresOnlyTheSuccessfulVisit(t *testing.T) {
	a, home, _ := readingFixture(t)
	s := a.current()
	name, _ := typedTagFixture(t, a, "blob")
	queue := fileSelectionQueue(a)
	wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, queue, r) }
	panel := func(visible bool) {
		t.Helper()
		if got := a.ExecuteUICommand(a.pageCommandRequest("activity.panel", fmt.Sprintf(`{"visible":%t}`, visible))); got.Status != "completed" || a.activity.State.Open() != visible {
			t.Fatal(got)
		}
	}
	open := func() cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Target: name}))
	}
	panel(true)
	first := open()
	target := s.current()
	if !a.activity.State.Open() || first.Status != "accepted" || panelNavigationReady(target) {
		t.Fatal("early dismissal", first.Status)
	}
	panel(false)
	panel(true)
	session := a.activity.State.Session()
	got := wait(first)
	if got.Status != "completed" || !panelNavigationReady(target) || !a.activity.State.Open() || a.activity.State.Session() != session || len(presentationFacts(got, "panel.closed")) != 0 {
		t.Fatal("a completed read closed a replacement", got)
	}
	// A subsequent deliberate visit can reuse this ready tab. Its single,
	// guarded dismissal must appear at the end of that same execution.
	verify := func(r cmdexec.Result, want *page) {
		t.Helper()
		closed := presentationFacts(r, "panel.closed")
		if r.Status != "completed" || len(closed) != 1 || a.activity.State.Open() || s.current() != want || !panelNavigationReady(want) {
			t.Fatal(r.Status, r.Error, len(closed), s.current() == want)
		}
		e := r.Receipts[len(r.Receipts)-1]
		if e.ExecutionID != r.RequestID || e.Effects[0].Kind != "panel.closed" || feature.PanelFact.In(closed[0].After).Panel != "activity" || !feature.PanelFact.In(closed[0].Before).Visible {
			t.Fatal("unattributed or premature dismissal", e)
		}
	}
	verify(wait(open()), target)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	panel(true)
	verify(wait(open()), target)
	// One linked worktree, three visits. Includes the first read and reuse
	// of each endpoint, with no synthetic ready flags.
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	s.workPages = map[string]*page{home.repo.Path: home}
	dir := filepath.Join(t.TempDir(), "other")
	creationGit(t, home.repo.Path, "worktree", "add", "--detach", dir, home.repo.Head)
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.worktrees, err = s.repo.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var other *page
	for i, path := range []string{dir, home.repo.Path, dir} {
		panel(true)
		r := readRun(t, a, wait, "worktree.activate", tabExample{Path: path})
		if i == 0 {
			other = s.current()
			if other == home {
				t.Fatal("missing second tree")
			}
		}
		want := other
		if i == 1 {
			want = home
		}
		verify(r, want)
		if want.repo.Path != path {
			t.Fatal("different worktree")
		}
	}
}

// A visit made while another execution is reading this page can have
// its own activity session. Keep the read with its producer, including
// any late completion after the observing visit has been canceled.
func TestActivityArrivalJoiningAnExistingRead(t *testing.T) {
	for _, mode := range []string{"visit", "reopen", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			a, _, _ := readingFixture(t)
			name, _ := typedTagFixture(t, a, "blob")
			queue := fileSelectionQueue(a)
			open := func() cmdexec.Result {
				return a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Target: name}))
			}
			panel := func(open bool) {
				t.Helper()
				if got := a.ExecuteUICommand(a.pageCommandRequest("activity.panel", fmt.Sprintf(`{"visible":%t}`, open))); got.Status != "completed" || a.activity.State.Open() != open {
					t.Fatal(got.Status, got.Error)
				}
			}
			first := open()
			dest := a.current().current()
			seq := dest.primaryJob.Seq
			if first.Status != "accepted" || !dest.primaryJob.Busy || a.activity.State.Open() {
				t.Fatal("fixture did not start an independent visit")
			}
			panel(true)
			visit := open()
			if !a.activity.State.Open() || dest.primaryJob.Seq != seq || dest.primaryJob.Command == nil || dest.primaryJob.Command.Execution.Result.RequestID != first.RequestID {
				t.Fatal("observer took over the pending read")
			}
			switch mode {
			case "reopen":
				panel(false)
				panel(true)
			case "canceled":
				a.commands.Execution(visit.RequestID).Kernel.Cancel("canceled", "leave the reader alone")
			}
			done := waitReadLifecycle(t, a, queue, first)
			end := waitReadLifecycle(t, a, queue, mustUICommandResult(t, a, visit.RequestID))
			if done.Status != "completed" || !panelNavigationReady(dest) || len(presentationFacts(done, "tag.loaded")) != 1 || len(presentationFacts(done, "panel.closed")) != 0 || len(presentationFacts(end, "tag.loaded")) != 0 {
				t.Fatal("content did not stay with its reader", done.Status, end.Status)
			}
			closeCount := len(presentationFacts(end, "panel.closed"))
			if mode == "visit" {
				if end.Status != "completed" || closeCount != 1 || a.activity.State.Open() {
					t.Fatal("revisit lost ready notification", end.Status, end.Error, closeCount)
				}
			} else if !a.activity.State.Open() || closeCount != 0 || mode == "canceled" && end.Status != "canceled" {
				t.Fatal("late delivery reached a new window or canceled reader", end.Status, closeCount)
			}
		})
	}
}
