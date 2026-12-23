package app

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func showBlameLines(p *page, lines []gitread.BlameLine) {
	p.showBlame(blameState{Revision: p.sourceRev, Path: p.currentPath, Row: p.blameRow()}, blameContent{lines: lines})
}

// showWaitingBlame installs lines the way a finished read does.
func showWaitingBlame(p *page, lines []gitread.BlameLine) {
	next, _ := p.blame.waiting()
	p.showBlame(next, blameContent{lines: lines})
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
		r := a.ExecuteUICommand(a.pageCommandRequest("file.blame", string(commandArguments(uiCommandArgs{Path: "other.txt", Revision: p.sourceRev}))))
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
		"cancel":           func(t *testing.T, a *App, p *page) { p.historyJob.stop() },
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
				before, tokens := p.blameLines(), p.blame.content.tokens
				apply(t, a, p)
				late()
				for len(q) > 0 {
					fileSelectionApply(t, q)
				}
				if p.blame.shown != shown || !reflect.DeepEqual(p.blameLines(), before) || !reflect.DeepEqual(p.blame.content.tokens, tokens) {
					t.Fatal("late result installed", p.blame.shown, len(p.blameLines()))
				}
				if p.blame.phase == slotReading || p.historyJob.busy || p.historyJob.completed {
					t.Fatal("page still waits for a finished read", p.blame.phase, p.historyJob.result)
				}
			})
		}
	}
}

// finishBlameRead waits for the running read and everything posted along with
// it, and returns a function that delivers them.
func finishBlameRead(t *testing.T, q chan func(), p *page) func() {
	t.Helper()
	for !p.historyJob.busy {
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
			if s.current() != front || front.currentPath != path || front.body != body || front.blame.shown || len(front.blameLines()) != 0 {
				t.Fatal("result reached the page in front")
			}
			if !p.blame.shown || len(p.blameLines()) == 0 || p.blame.state.Path != p.currentPath || p.blame.phase != slotIdle {
				t.Fatal("result missing from its own page", p.blame.state, p.blame.phase, len(p.blameLines()))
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
	p.historyJob.stop()
	r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}"))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	first()
	if p.blame.shown || !p.blame.reading(p.historyJob.seq) {
		t.Fatal("older read ended the newer one", p.blame.phase)
	}
	if r = waitReadLifecycle(t, a, q, r); r.Status != "completed" || !p.blame.shown || p.queryText != "draft" || len(presentationFacts(r, "page.restored")) != 1 {
		t.Fatal(r)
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
				p.currentPath, p.blame.next.Path, want.CurrentPath = "missing.txt", "missing.txt", "missing.txt"
			}
			a.maintainPageRestores()
			if stop == "cancel" {
				p.historyJob.stop()
			}
			for p.historyJob.busy {
				fileSelectionApply(t, q)
			}
			seq := p.historyJob.seq
			a.maintainPageRestores()
			if p.historyJob.seq != seq || p.blame.phase != slotStopped || !readingPending(p) || primaryPageReady(p) {
				t.Fatal("stopped restore restarted or lost its state", p.blame.phase)
			}
			if got := pageSnapshot(p); !reflect.DeepEqual(got, want) {
				t.Fatalf("saved page changed\n got %+v\nwant %+v", got, want)
			}
			p.currentPath, p.blame.next.Path = path, path
			r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("page.refresh", "{}")))
			if r.Status != "completed" || !p.blame.shown || selectedBlameLine(p) != 1 || p.queryText != "draft" || readingPending(p) {
				t.Fatal("retry did not restore the page", r.Status, r.Error, selectedBlameLine(p))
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
	next, _ := p.blame.waiting()
	resources := taskResources{binding: gitread.NewBinding(gitread.Executor{})}
	p.historyJob.seq++
	p.blame.begin(next, p.historyJob.seq)
	plan := &blameRead{owner: a.current(), page: p, repo: p.repo, common: a.current().repo.Identity(), guard: a.historyOwnerGuard(a.current(), p), resources: resources, generation: p.historyJob.seq, next: next}
	a.taskBinding = resources.binding
	defer func() { a.taskBinding = nil }()
	other := gitread.Placeholder(p.repo.Location() + "-other")
	if a.publishBlameResult(plan, blameReadResult{repo: other, content: blameContent{lines: source.blameLines()}}) || p.blame.shown || p.repo == other || p.blame.phase != slotStopped || p.historyJob.err == "" {
		t.Fatal("installed content of another repository", p.blame.phase, p.historyJob.err)
	}
	p.blame.begin(next, p.historyJob.seq)
	if !a.publishBlameResult(plan, blameReadResult{repo: source.repo, content: blameContent{lines: source.blameLines()}}) || !p.blame.shown {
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
	for a.openJob.busy || a.current() != nil && a.current().moduleJob.busy {
		fileSelectionApply(t, q)
	}
	p := a.current().pages.At(0)
	if p.kind != "blame" || p.historyJob.err != "" || p.historyJob.busy || a.error != "" {
		t.Fatal("saved Blame page was read as history", p.kind, p.historyJob.err, a.error)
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
	preferenceRun(t, a, "sidebar.configure", uiCommandArgs{Page: p.id, Query: uiText("typed meanwhile")})
	want := pageSnapshot(p).Sidebar
	late()
	if got := pageSnapshot(p).Sidebar; !p.blame.shown || got == nil || got.Filter != "typed meanwhile" || !reflect.DeepEqual(got, want) {
		t.Fatal("restored content replaced a later change", p.blame.shown, got)
	}
}

func TestBlameAwaitedAgainKeepsAcceptedInputs(t *testing.T) {
	p := newPage(&gitread.Repo{}, "blame", "blame")
	saved := savedPage{Kind: "blame", CurrentPath: "file.go", Inputs: &pageInputs{Text: "saved draft"}}
	p.awaitRestore(&saved)
	if p.queryText != "saved draft" {
		t.Fatal("first restore lost the saved draft", p.queryText)
	}
	p.queryText = "edited since"
	p.awaitRestore(&saved)
	if !p.inputsRestored || p.queryText != "edited since" {
		t.Fatal("second restore replaced a later edit", p.inputsRestored, p.queryText)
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
	p.historyJob.stop()
	for len(q) > 0 {
		fileSelectionApply(t, q)
	}
	if !p.blame.shown || p.blame.phase != slotIdle || !primaryPageReady(p) {
		t.Fatal("canceled refresh forgot the empty file")
	}
}

func TestBlameSelectionIsFoundAgainByLine(t *testing.T) {
	lines := []gitread.BlameLine{{Line: 10}, {Line: 20}, {Line: 30}}
	for _, tc := range []struct{ line, row, want int }{{20, 0, 1}, {99, 2, -1}, {0, 2, 2}, {0, 3, -1}, {0, -1, -1}} {
		p := newPage(&gitread.Repo{}, "blame", "blame")
		p.blame.begin(blameState{Line: tc.line, Row: tc.row}, 1)
		showWaitingBlame(p, slices.Clone(lines))
		if p.blameRow() != tc.want {
			t.Fatal(tc, p.blameRow())
		}
	}
}
