package app

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/blamestate"
	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/workspacenav"
)

func showBlameLines(p *page, lines []gitread.BlameLine) {
	p.showBlame(blamestate.Target{Revision: p.sourceRev, Path: p.currentPath, Row: p.blame.Row()}, blamestate.Content{Lines: lines})
}

func shownBlame(p *page) blameview.Document {
	return p.blame.Document(blameview.DocumentValues{ID: "shown"})
}

// showWaitingBlame installs lines the way a finished read does.
func showWaitingBlame(p *page, lines []gitread.BlameLine) {
	next, _ := p.blame.Restoring()
	p.showBlame(next, blamestate.Content{Lines: lines})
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
		r := a.ExecuteUICommand(a.pageCommandRequest("file.blame", string(cmdexec.EncodeArgs(cmdexec.Args{Path: "other.txt", Revision: p.sourceRev}))))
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
	saved.PageID = dest.id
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
		"path":     func(t *testing.T, a *App, p *page) { p.currentPath = "moved.txt" },
		"revision": func(t *testing.T, a *App, p *page) { p.sourceRev = "moved" },
		"repository": func(t *testing.T, a *App, p *page) {
			p.repo = gitread.Placeholder(p.repo.Location() + "-moved")
		},
		"cancel":           func(t *testing.T, a *App, p *page) { p.historyJob.Stop() },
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
				late := finishBlameRead(t, q, p)
				before := shownBlame(p)
				apply(t, a, p)
				late()
				for len(q) > 0 {
					fileSelectionApply(t, q)
				}
				if p.blame.Shown() != shown || !reflect.DeepEqual(shownBlame(p), before) {
					t.Fatal("late result installed", p.blame.Shown(), len(p.blame.Lines()))
				}
				if p.blame.Phase() == readwait.Reading || p.historyJob.Busy || p.historyJob.Completed {
					t.Fatal("page still waits for a finished read", p.blame.Phase(), p.historyJob.Result)
				}
			})
		}
	}
}

// finishBlameRead waits for the running read and everything posted along with
// it, and returns a function that delivers them.
func finishBlameRead(t *testing.T, q chan func(), p *page) func() {
	t.Helper()
	for !p.historyJob.Busy {
		fileSelectionApply(t, q)
	}
	var late []func()
	for wait := 10 * time.Second; ; wait = 250 * time.Millisecond {
		select {
		case fn := <-q:
			late = append(late, fn)
			continue
		case <-time.After(wait):
		}
		if len(late) == 0 {
			t.Fatal("read did not finish")
		}
		return func() {
			for _, fn := range late {
				fn()
			}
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
			late := finishBlameRead(t, q, p)
			s := a.current()
			front := s.pages.At(0)
			s.pages.Select(front)
			path, body := front.currentPath, front.body
			late()
			if s.current() != front || front.currentPath != path || front.body != body || front.blame.Shown() || len(front.blame.Lines()) != 0 {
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
	first := finishBlameRead(t, q, p)
	p.historyJob.Stop()
	r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	first()
	if p.blame.Shown() || !p.blame.Reading(p.historyJob.Seq) {
		t.Fatal("older read ended the newer one", p.blame.Phase())
	}
	if r = waitReadLifecycle(t, a, q, r); r.Status != "completed" || !p.blame.Shown() || p.draft.Text() != "draft" || len(presentationFacts(r, "page.restored")) != 1 {
		t.Fatal(r)
	}
}

func renameWaitingBlame(p *page, path string) {
	next, _ := p.blame.Restoring()
	stopped := p.blame.Phase() == readwait.Stopped
	p.currentPath, next.Path = path, path
	p.blame.Park(next)
	if stopped {
		p.blame.Begin(next, p.historyJob.Seq)
		p.blame.Drop(p.historyJob.Seq)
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
			path, want := p.currentPath, pageSnapshot(p)
			if want.BlameLine != 1 || want.Path != source.repo.Location() || want.Inputs.Text != "draft" {
				t.Fatal("waiting page is not saved as it was", want.BlameLine, want.Path, want.Inputs.Text)
			}
			if stop == "failure" {
				renameWaitingBlame(p, "missing.txt")
				want.CurrentPath, want.Inputs.Path = "missing.txt", "missing.txt"
			}
			a.maintainPageRestores()
			if stop == "cancel" {
				p.historyJob.Stop()
			}
			for p.historyJob.Busy {
				fileSelectionApply(t, q)
			}
			seq := p.historyJob.Seq
			a.maintainPageRestores()
			if p.historyJob.Seq != seq || p.blame.Phase() != readwait.Stopped || !readingPending(p) || primaryPageReady(p) {
				t.Fatal("stopped restore restarted or lost its state", p.blame.Phase())
			}
			if got := pageSnapshot(p); !reflect.DeepEqual(got, want) {
				t.Fatalf("saved page changed\n got %+v\nwant %+v", got, want)
			}
			renameWaitingBlame(p, path)
			r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")))
			if r.Status != "completed" || !p.blame.Shown() || p.blame.SelectedLine() != 1 || p.draft.Text() != "draft" || readingPending(p) {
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
	before := len(a.prefs.NavigatorRecent)
	p, _ := blameReadStarts["open"](t, a, source)
	late := finishBlameRead(t, q, p)
	if len(a.prefs.NavigatorRecent) != before {
		t.Fatal("page remembered before it was read")
	}
	late()
	if len(a.prefs.NavigatorRecent) != before+1 {
		t.Fatal("read page not remembered", len(a.prefs.NavigatorRecent), before)
	}
}

func TestBlameRestoreRejectsAnotherRepository(t *testing.T) {
	a, source, _ := blameFixture(t)
	p := waitingBlameCopy(a, source)
	next, _ := p.blame.Restoring()
	resources := taskResources{binding: gitread.NewBinding(gitread.Executor{})}
	p.historyJob.Seq++
	p.blame.Begin(next, p.historyJob.Seq)
	plan := &blameRead{owner: a.current(), page: p, repo: p.repo, common: a.current().repo.Identity(), guard: a.historyOwnerGuard(a.current(), p), resources: resources, generation: p.historyJob.Seq, next: next}
	a.taskBinding = resources.binding
	defer func() { a.taskBinding = nil }()
	other := gitread.Placeholder(p.repo.Location() + "-other")
	if a.publishBlameResult(plan, blameReadResult{repo: other, content: blamestate.Content{Lines: source.blame.Lines()}}) || p.blame.Shown() || p.repo == other || p.blame.Phase() != readwait.Stopped || p.historyJob.Err == "" {
		t.Fatal("installed content of another repository", p.blame.Phase(), p.historyJob.Err)
	}
	p.blame.Begin(next, p.historyJob.Seq)
	if !a.publishBlameResult(plan, blameReadResult{repo: source.repo, content: blamestate.Content{Lines: source.blame.Lines()}}) || !p.blame.Shown() {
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
	a.restore = []savedSession{saved}
	a.pendingRestores = map[string]savedSession{saved.Path: saved}
	s.stop()
	a.sessions = workspacenav.Tabs[*session]{}
	q := fileSelectionQueue(a)
	a.readRepositorySnapshot(saved.Path)
	for a.openJob.Busy || a.current() != nil && a.current().moduleJob.Busy {
		fileSelectionApply(t, q)
	}
	p := a.current().pages.At(0)
	if p.kind != "blame" || p.historyJob.Err != "" || p.historyJob.Busy || a.error != "" {
		t.Fatal("saved Blame page was read as history", p.kind, p.historyJob.Err, a.error)
	}
	a.current().stop()
}

// Values the user changes while the saved content is read belong to the page.
func TestBlameRestoreKeepsPageChangesMadeWhileReading(t *testing.T) {
	a, source, _ := blameFixture(t)
	q := fileSelectionQueue(a)
	p := waitingBlameCopy(a, source)
	a.maintainPageRestores()
	late := finishBlameRead(t, q, p)
	preferenceRun(t, a, "sidebar.configure", cmdexec.Args{Page: p.id, Query: cmdexec.Text("typed meanwhile")})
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
	if p.draft.Text() != "saved draft" {
		t.Fatal("first restore lost the saved draft", p.draft.Text())
	}
	p.draft = p.draft.WithText("edited since")
	p.awaitRestore(&saved)
	if !p.inputsRestored || p.draft.Text() != "edited since" {
		t.Fatal("second restore replaced a later edit", p.inputsRestored, p.draft.Text())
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
	p.historyJob.Stop()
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
				title := "Blame · " + f.model.Text("basename") + " @ " + p.sourceRev[:8]
				if v := f.model.Document().Values(); v.Path != p.currentPath || v.Revision != p.sourceRev || !strings.Contains(strings.Join(tt.Texts(), "\n"), title) {
					t.Fatal("header lost the file while "+state, v.Path, v.Revision)
				}
				p.historyJob.Stop()
			}
		})
	}
}
