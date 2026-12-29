package app

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature"

	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/blame"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func showBlameLines(p *page, lines []gitread.BlameLine) {
	p.showBlame(blame.Target{Revision: p.SourceRevision(), Path: p.CurrentPath(), Row: p.blame.Row()}, blame.ContentOf("", lines))
}

func shownBlame(p *page) blameview.Document {
	return p.blame.Document(blameview.DocumentValues{ID: "shown"})
}

// showWaitingBlame installs lines the way a finished read does.
func showWaitingBlame(p *page, lines []gitread.BlameLine) {
	next, _ := p.blame.Restoring()
	p.showBlame(next, blame.ContentOf("", lines))
}

// blameReadStarts are the ways a Blame page comes to wait for a result. Each
// returns the page and whether it already showed something.
var blameReadStarts = map[string]func(*testing.T, *App, *page) (*page, bool){
	"refresh": func(t *testing.T, a *App, p *page) (*page, bool) {
		if r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")); r.Status != "accepted" {
			t.Fatal(r)
		}
		return p, true
	},
	"open": func(t *testing.T, a *App, p *page) (*page, bool) {
		r := a.ExecuteUICommand(a.pageCommandRequest("file.blame", string(cmdexec.EncodeArgs(tabExample{Path: "other.txt", Revision: p.SourceRevision()}))))
		if r.Status != "accepted" {
			t.Fatal(r)
		}
		opened := a.current().current()
		if opened == p {
			t.Fatal("open reused the page of another file")
		}
		return opened, false
	},
	"restore": func(t *testing.T, a *App, p *page) (*page, bool) {
		dest := waitingBlameCopy(a, p)
		a.maintainPageRestores()
		return dest, false
	},
	"restore by command": func(t *testing.T, a *App, p *page) (*page, bool) {
		dest := waitingBlameCopy(a, p)
		if r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")); r.Status != "accepted" {
			t.Fatal(r)
		}
		return dest, false
	},
}

func waitingBlameCopy(a *App, p *page) *page {
	saved := capturePage(p)
	saved.BlameLine, saved.Inputs.Text = 1, "draft"
	dest := newPage(p.repo, saved.Title, "blame")
	saved.PageID = dest.ID()
	dest.awaitRestore(&saved)
	s := a.current()
	s.pages.Append(dest)
	s.pages.Select(dest)
	return dest
}

// A finished read whose page has moved on must not install anything, however
// the read was started.
func TestBlameLateResultNeverReplacesAChangedTarget(t *testing.T) {
	changes := map[string]func(*testing.T, *App, *page){
		"path":     func(t *testing.T, a *App, p *page) { p.installPageState(p.WithPath("moved.txt")) },
		"revision": func(t *testing.T, a *App, p *page) { p.installPageState(p.WithRevision("moved")) },
		"repository": func(t *testing.T, a *App, p *page) {
			p.repo = gitread.Placeholder(p.repo.Location() + "-moved")
		},
		"cancel":           func(t *testing.T, a *App, p *page) { p.primaryJob.Stop() },
		"close page":       func(t *testing.T, a *App, p *page) { closePageForTest(t, a, a.current()) },
		"close repository": func(t *testing.T, a *App, p *page) { closeRepositoryForTest(t, a) },
	}
	for start, begin := range blameReadStarts {
		for change, apply := range changes {
			t.Run(start+"/"+change, func(t *testing.T) {
				a, source, _ := blameFixture(t)
				ensureUndoStorage(t, a)
				q := fileSelectionQueue(a)
				p, shown := begin(t, a, source)
				late := finishBlameRead(t, a, q, p)
				before := shownBlame(p)
				apply(t, a, p)
				late()
				for len(q) > 0 {
					fileSelectionApply(t, q)
				}
				if p.blame.Shown() != shown || !reflect.DeepEqual(shownBlame(p), before) {
					t.Fatal("late result installed", p.blame.Shown(), len(p.blame.Lines()))
				}
				if p.blame.Phase() == readwait.Reading || p.primaryJob.Busy || p.primaryJob.Completed {
					t.Fatal("page still waits for a finished read", p.blame.Phase(), p.primaryJob.Result)
				}
			})
		}
	}
}

// Keep the result posted by each active read without applying it. A refresh
// also starts loadModules, which may finish on either side of the blame read.
func finishBlameRead(t *testing.T, a *App, q chan func(), p *page) func() {
	t.Helper()
	for !p.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	count := 1
	if a.current().moduleReadSlot().Busy {
		count++
	}
	late := make([]func(), count)
	deadline := time.After(10 * time.Second)
	for i := range late {
		select {
		case late[i] = <-q:
		case <-deadline:
			t.Fatalf("only %d of %d reads finished", i, count)
		}
	}
	return func() {
		for _, fn := range late {
			fn()
		}
	}
}

// Leaving the page does not cancel its read, and the result stays on that page.
func TestBlameResultStaysOnItsPageAfterSwitching(t *testing.T) {
	for start, begin := range blameReadStarts {
		t.Run(start, func(t *testing.T) {
			a, source, _ := blameFixture(t)
			q := fileSelectionQueue(a)
			p, _ := begin(t, a, source)
			late := finishBlameRead(t, a, q, p)
			s := a.current()
			front := s.pages.At(0)
			s.pages.Select(front)
			path, body := front.CurrentPath(), front.fileBody.Model()
			late()
			if s.current() != front || front.CurrentPath() != path || front.fileBody.Model() != body || front.blame.Shown() || len(front.blame.Lines()) != 0 {
				t.Fatal("result reached the page in front")
			}
			if !p.blame.Shown() || len(p.blame.Lines()) == 0 || p.blame.Phase() != readwait.Idle {
				t.Fatal("result missing from its own page", p.blame.Phase(), len(p.blame.Lines()))
			}
		})
	}
}

// A retry supersedes a canceled read even when the first one finishes last.
func TestBlameNewerReadWinsOverLateOne(t *testing.T) {
	a, source, _ := blameFixture(t)
	q := fileSelectionQueue(a)
	p := waitingBlameCopy(a, source)
	a.maintainPageRestores()
	first := finishBlameRead(t, a, q, p)
	p.primaryJob.Stop()
	r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	first()
	if p.blame.Shown() || !p.blame.Reading(p.primaryJob.Seq) {
		t.Fatal("older read ended the newer one", p.blame.Phase())
	}
	if r = waitReadLifecycle(t, a, q, r); r.Status != "completed" || !p.blame.Shown() || p.timeline.Draft().Text() != "draft" || len(presentationFacts(r, "page.restored")) != 1 {
		t.Fatal(r)
	}
}

func renameWaitingBlame(p *page, path string) {
	next, _ := p.blame.Restoring()
	stopped := p.blame.Phase() == readwait.Stopped
	p.State, next.Path = p.WithPath(path), path
	p.blame = p.blame.Awaiting(next)
	if stopped {
		p.blame = p.blame.WithRead(next, p.primaryJob.Seq)
		p.blame = p.blame.WithoutRead(p.primaryJob.Seq)
	}
}

// A saved page whose read failed or was canceled is saved as it was, does not
// read again by itself, and can be retried into the saved position.
func TestBlameStoppedRestoreKeepsSavedPageAndRetries(t *testing.T) {
	for _, stop := range []string{"cancel", "failure"} {
		t.Run(stop, func(t *testing.T) {
			a, source, _ := blameFixture(t)
			ensureUndoStorage(t, a)
			q := fileSelectionQueue(a)
			p := waitingBlameCopy(a, source)
			path, want := p.CurrentPath(), pageSnapshot(p)
			if want.BlameLine != 1 || want.Path != source.repo.Location() || want.Inputs.Text != "draft" {
				t.Fatal("waiting page is not saved as it was", want.BlameLine, want.Path, want.Inputs.Text)
			}
			if stop == "failure" {
				renameWaitingBlame(p, "missing.txt")
				want.CurrentPath, want.Inputs.Path = "missing.txt", "missing.txt"
			}
			a.maintainPageRestores()
			if stop == "cancel" {
				p.primaryJob.Stop()
			}
			for p.primaryJob.Busy {
				fileSelectionApply(t, q)
			}
			seq := p.primaryJob.Seq
			a.maintainPageRestores()
			if p.primaryJob.Seq != seq || p.blame.Phase() != readwait.Stopped || !readingPending(p) || primaryPageReady(p) {
				t.Fatal("stopped restore restarted or lost its state", p.blame.Phase())
			}
			if got := pageSnapshot(p); !reflect.DeepEqual(got, want) {
				t.Fatalf("saved page changed\n got %+v\nwant %+v", got, want)
			}
			renameWaitingBlame(p, path)
			r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")))
			if r.Status != "completed" || !p.blame.Shown() || p.blame.SelectedLine() != 1 || p.timeline.Draft().Text() != "draft" || readingPending(p) {
				t.Fatal("retry did not restore the page", r.Status, r.Error, p.blame.SelectedLine())
			}
		})
	}
}

func TestBlameWithoutSavedReadingIsSavedWithoutOne(t *testing.T) {
	p := newPage(&gitread.Repo{}, "blame", "blame")
	p.awaitRestore(&savedPage{Kind: "blame", Path: "/elsewhere", CurrentPath: "file.go", BlameLine: 7})
	if v := pageSnapshot(p); v.Path != "/elsewhere" || v.CurrentPath != "file.go" || v.BlameLine != 7 || v.Reading != nil {
		t.Fatal("waiting page is not saved as it was", v.Path, v.CurrentPath, v.BlameLine, v.Reading)
	}
}

func TestBlameOpenIsRememberedOnceRead(t *testing.T) {
	a, source, _ := blameFixture(t)
	q := fileSelectionQueue(a)
	before := a.prefs.NavigatorRecent.Len()
	p, _ := blameReadStarts["open"](t, a, source)
	late := finishBlameRead(t, a, q, p)
	if a.prefs.NavigatorRecent.Len() != before {
		t.Fatal("page remembered before it was read")
	}
	late()
	if a.prefs.NavigatorRecent.Len() != before+1 {
		t.Fatal("read page not remembered", a.prefs.NavigatorRecent.Len(), before)
	}
}

func TestBlameRestoreRejectsAnotherRepository(t *testing.T) {
	a, source, _ := blameFixture(t)
	p := waitingBlameCopy(a, source)
	next, _ := p.blame.Restoring()
	resources := taskResources{binding: gitread.NewBinding(gitread.Executor{})}
	p.primaryJob.Seq++
	p.blame = p.blame.WithRead(next, p.primaryJob.Seq)
	plan := &blameRead{pageRead: a.newPageRead(a.current(), p, &p.primaryJob, nil), common: a.current().repo.Identity(), next: next}
	plan.resources, plan.generation = resources, p.primaryJob.Seq
	a.taskBinding = resources.binding
	defer func() { a.taskBinding = nil }()
	other := gitread.Placeholder(p.repo.Location() + "-other")
	if a.publishBlameResult(plan, blameReadResult{repo: other, content: blame.ContentOf("", source.blame.Lines())}) || p.blame.Shown() || p.repo == other || p.blame.Phase() != readwait.Stopped || p.primaryJob.Err == "" {
		t.Fatal("installed content of another repository", p.blame.Phase(), p.primaryJob.Err)
	}
	p.blame = p.blame.WithRead(next, p.primaryJob.Seq)
	opened := *source.repo
	if !a.publishBlameResult(plan, blameReadResult{repo: &opened, content: blame.ContentOf("", source.blame.Lines())}) || !p.blame.Shown() || p.repo != &opened {
		t.Fatal("matching repository rejected")
	}
}

func TestBlameAsFirstSavedPageIsNotReadAsHistory(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	saved, err := cloneCatalogReading(captureSessionReading(s))
	if err != nil {
		t.Fatal(err)
	}
	saved.Pages, saved.Active = saved.Pages[1:], 0
	a.startup = a.startup.WithSessions([]savedSession{saved})
	a.startup = a.startup.WithPending(saved.Path)
	s.stop()
	a.sessions = workspacenav.Tabs[*session]{}
	q := fileSelectionQueue(a)
	a.readRepositorySnapshot(saved.Path)
	for a.openJob.Busy || a.current() != nil && a.current().moduleJob.Busy {
		fileSelectionApply(t, q)
	}
	p := a.current().pages.At(0)
	if p.Kind() != "blame" || p.primaryJob.Err != "" || p.primaryJob.Busy || a.error != "" {
		t.Fatal("saved Blame page was read as history", p.Kind(), p.primaryJob.Err, a.error)
	}
	a.current().stop()
}

// Values the user changes while the saved content is read belong to the page.
func TestBlameRestoreKeepsPageChangesMadeWhileReading(t *testing.T) {
	a, source, _ := blameFixture(t)
	q := fileSelectionQueue(a)
	p := waitingBlameCopy(a, source)
	a.maintainPageRestores()
	late := finishBlameRead(t, a, q, p)
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Page: p.ID(), Query: cmdexec.Text("typed meanwhile")})
	want := pageSnapshot(p).Sidebar
	late()
	if got := pageSnapshot(p).Sidebar; !p.blame.Shown() || got == nil || got.Filter != "typed meanwhile" || !reflect.DeepEqual(got, want) {
		t.Fatal("restored content replaced a later change", p.blame.Shown(), got)
	}
}

func TestBlameAwaitedAgainKeepsAcceptedInputs(t *testing.T) {
	p := newPage(&gitread.Repo{}, "blame", "blame")
	saved := savedPage{Kind: "blame", CurrentPath: "file.go", Inputs: &pageInputs{Text: "saved draft"}}
	p.awaitRestore(&saved)
	if p.timeline.Draft().Text() != "saved draft" {
		t.Fatal("first restore lost the saved draft", p.timeline.Draft().Text())
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("edited since"))
	p.awaitRestore(&saved)
	if !p.inputsRestored || p.timeline.Draft().Text() != "edited since" {
		t.Fatal("second restore replaced a later edit", p.inputsRestored, p.timeline.Draft().Text())
	}
}

func TestBlameEmptyFileCountsAsShown(t *testing.T) {
	a, p, _ := blameFixture(t)
	showBlameLines(p, nil)
	if !primaryPageReady(p) || !panelNavigationReady(p) {
		t.Fatal("empty file reported as unread")
	}
	q := fileSelectionQueue(a)
	a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	p.primaryJob.Stop()
	for len(q) > 0 {
		fileSelectionApply(t, q)
	}
	if !p.blame.Shown() || p.blame.Phase() != readwait.Idle || !primaryPageReady(p) {
		t.Fatal("canceled refresh forgot the empty file")
	}
}

// The header names the file before its first read ends, and after it is canceled.
func TestBlameHeaderNamesTheFileBeforeItIsShown(t *testing.T) {
	for name, start := range blameReadStarts {
		t.Run(name, func(t *testing.T) {
			a, source, _ := blameFixture(t)
			fileSelectionQueue(a)
			p, _ := start(t, a, source)
			var f blameFrame
			tt := ui.NewTester(func(c *ui.Context) {
				f = a.projectBlame(c, a.current(), p)
				a.blameView(c, a.current(), p)
			}, 800, 400)
			for _, state := range []string{"reading", "canceled"} {
				tt.Frame()
				title := "Blame · " + f.model.Text("basename") + " @ " + p.SourceRevision()[:8]
				if v := f.model.Document().Values(); v.Path != p.CurrentPath() || v.Revision != p.SourceRevision() || !strings.Contains(strings.Join(tt.Texts(), "\n"), title) {
					t.Fatal("header lost the file while "+state, v.Path, v.Revision)
				}
				p.primaryJob.Stop()
			}
		})
	}
}

func TestBlameIsNotReadWithoutACommandToAnswerFor(t *testing.T) {
	a, p, _ := blameFixture(t)
	seq := p.primaryJob.Seq
	if a.loadBlame(p); a.error == "" || p.primaryJob.Seq != seq || p.blame.Phase() == readwait.Reading {
		t.Error("read without an execution", a.error)
	}
	a.error = ""
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "one", CommandID: "ui.state"})
	if err != nil {
		t.Fatal(err)
	}
	e := cmdexec.New(cmdexec.Result{RequestID: "one", CommandID: "ui.state"}, k, nil)
	a.commands.active = e
	defer func() { a.commands.active = nil }()
	if a.loadBlame(p); a.error == "" || p.primaryJob.Seq != seq || e.Result.Error == nil || e.Result.Error.Code != "missing_blame_contract" {
		t.Error("read for another command", a.error, e.Result.Error)
	}
}

func TestBlameReadReportsWhatItInstalled(t *testing.T) {
	a, source, _ := blameFixture(t)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	done := waitReadLifecycle(t, a, q, r)
	if n := len(done.Tasks); n == 0 || done.Tasks[n-1].Kind != "load-blame" {
		t.Error("the task of a refresh", done.Tasks)
	}
	bodies := 0
	for _, receipt := range done.Receipts {
		for _, effect := range receipt.Effects {
			if body := feature.BodyFact.In(effect.After); body != nil && body.Kind == "blame" {
				bodies++
				if body.Count != len(source.blame.Lines()) || body.Count == 0 || body.Path != source.CurrentPath() {
					t.Error(*body)
				}
			}
		}
	}
	if bodies != 1 {
		t.Error("bodies reported", bodies)
	}
	dest := waitingBlameCopy(a, source)
	if r = a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")); len(r.Tasks) == 0 || r.Tasks[0].Kind != "restore-page" {
		t.Error("the task of a restored page", r.Tasks)
	}
	waitReadLifecycle(t, a, q, r)
	if !dest.blame.Shown() {
		t.Error("not restored")
	}
}

func TestOnlyCommandsOfAFeatureThatReadThePageStayOnIt(t *testing.T) {
	for id, want := range map[string][2]bool{
		"blame.select":   {true, true},
		"blame.move":     {true, true},
		"blame.columns":  {true, true},
		"blame.open":     {false, false},
		"history.select": {false, false},
		"file.blame":     {false, false},
		"favorite.set":   {true, false},
		"unknown":        {false, false},
	} {
		e := &cmdexec.Execution{Result: cmdexec.Result{CommandID: id}}
		if id == "blame.open" {
			e.Attach(&historyLocationIntent{})
		}
		scope := commandScope(e)
		if got := [2]bool{scope.Repository, scope.Page}; got != want {
			t.Error(id, got)
		}
	}
}
