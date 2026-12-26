package app

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"
)

func TestRepositorySnapshotReadDoesNotBorrowCommandAndDetachesSavedState(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved, err := cloneCatalogReading(captureSessionReading(s))
	if err != nil {
		t.Fatal(err)
	}
	want := saved.Pages[0].Inputs.Text
	a.startup = a.startup.WithSessions([]savedSession{saved})
	a.startup = a.startup.WithPending(saved.Path)
	s.stop()
	a.sessions = workspacenav.Tabs[*session]{}
	queue := fileSelectionQueue(a)
	e := testUICommandExecution(t, "unrelated")
	anchor := cmdexec.Slot{Busy: true}
	if !a.trackUICommandTask(e, nil, &anchor, "unrelated", "", 0, 0) {
		t.Fatal("fixture")
	}
	defer anchor.Stop()
	foreign := gitread.NewBinding(gitread.Executor{Executable: "/unrelated/command/git"})
	executor := foreign.Executor()
	a.commands.active, a.commands.activeTask = e, anchor.Command
	a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, foreign, "foreign-source"
	defer func() {
		a.commands.active, a.commands.activeTask = nil, nil
		a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	}()
	count := len(a.commands.order)
	a.readRepositorySnapshot(saved.Path)
	if a.openJob.Command != nil || a.openJob.Binding == foreign || a.openJob.Executor.Executable == executor.Executable || a.commands.active != e || a.taskBinding != foreign {
		t.Fatal("startup first read borrowed command authority")
	}
	updated := a.startup.Sessions()
	updated[0].Pages[0].Inputs.Text = "external mutation"
	a.startup = a.startup.WithSessions(updated)
	e.Kernel.Cancel("test_cancel", "unrelated root canceled")
	for a.openJob.Busy || a.current() != nil && a.current().moduleJob.Busy {
		fileSelectionApply(t, queue)
	}
	if a.current() == nil || a.current().current().id != p.id || a.current().current().timeline.Draft().Text() != want || len(a.commands.order) != count || a.commands.active != e || a.taskBinding != foreign || len(executionResult(e).Tasks) != 1 {
		t.Fatal("snapshot read lost saved values or borrowed root")
	}
	a.current().stop()
}

func TestRepositorySnapshotReadCancellationAndSupersessionKeepCurrentOwner(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(map[bool]string{false: "replaced", true: "canceled"}[cancel], func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			queue := fileSelectionQueue(a)
			a.readRepositorySnapshot(p.repo.Location())
			var callback func()
			select {
			case callback = <-queue:
			case <-time.After(10 * time.Second):
				t.Fatal("read timeout")
			}
			a.openJob.Stop()
			if !cancel {
				a.openJob.Result, a.openJob.Busy = "running", true
			}
			callback()
			if a.current() != s || s.current() != p || a.openJob.Busy == cancel || !cancel && a.openJob.Result != "running" {
				t.Fatal("late repository result replaced current owner/job")
			}
			a.openJob.Stop()
		})
	}
}

func TestRepositorySnapshotReadFailureRetainsSavedReadingWithoutStealingFocus(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved := captureSessionReading(s)
	saved.Path = "/missing/snapshot/repository"
	v := &repositorySnapshotRead{location: saved.Path, saved: &saved, generation: 1}
	a.openJob.Seq = 1
	count := len(a.commands.order)
	if a.publishRepositorySnapshotRead(v, historyread.Repository{}, errors.New("read failed")) || a.current() != s || a.sessions.Len() != 2 || !a.sessions.At(1).unavailable.Present() || a.sessions.At(1).unavailable.Snapshot().Pages[0].PageID != p.id || len(a.commands.order) != count {
		t.Fatal("failed snapshot lost reading or stole later focus")
	}
	a.openJob.Seq++
	if a.publishRepositorySnapshotRead(v, historyread.Repository{}, context.Canceled) || a.sessions.Len() != 2 {
		t.Fatal("late failure installed placeholder")
	}
}

func TestRepositorySnapshotReadRejectsForeignPayloadAndReusesLiveReading(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	a.openJob.Seq = 1
	binding := gitread.NewBinding(a.gitExecutor())
	a.taskBinding = binding
	defer func() { a.taskBinding = nil }()
	v := &repositorySnapshotRead{location: p.repo.Location(), generation: 1, resources: taskResources{binding: binding}}
	for _, payload := range []historyread.Repository{{}, {Repo: p.repo, Location: "foreign"}} {
		if a.publishRepositorySnapshotRead(v, payload, nil) || a.current() != s || a.sessions.Len() != 1 || a.openJob.Completed {
			t.Fatal("foreign snapshot payload installed")
		}
	}
	queue := fileSelectionQueue(a)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("live unsubmitted input"))
	a.readRepositorySnapshot(p.repo.Location())
	for a.openJob.Busy || s.moduleJob.Busy {
		fileSelectionApply(t, queue)
	}
	if a.current() != s || a.sessions.Len() != 1 || s.current() != p || p.timeline.Draft().Text() != "live unsubmitted input" {
		t.Fatal("initial-path alias replaced existing live reading")
	}
}

func TestReadPublicationAndRepositoryOpenRequireOriginalContract(t *testing.T) {
	a, p, _ := readingFixture(t)
	before := p.timeline.Draft().Text()
	count := len(a.commands.order)
	e := testUICommandExecution(t, "wrong-family")
	for _, original := range []*cmdexec.Execution{nil, e} {
		a.commands.active = original
		applied := false
		if a.publishReadModel(original, "history.inputs.applied", cmdkernel.Target{}, cmdkernel.Target{}, func() { applied = true; p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("bad")) }) || applied || p.timeline.Draft().Text() != before {
			t.Fatal("missing read contract applied business state")
		}
		a.openConfigured(original, p.repo.Location(), nil)
		if a.openJob.Busy || len(a.commands.order) != count {
			t.Fatal("missing open contract started a task/root")
		}
	}
	a.commands.active = nil
	if before != p.timeline.Draft().Text() {
		t.Fatal("state changed")
	}
}

func TestRepositorySnapshotReadInitialPathRestoresClosedCatalogReading(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted initial-path input"))
	other := newPage(p.repo, "Blame", "blame")
	other.currentPath, other.sourceRev = p.currentPath, p.commit.OID
	other.blame = other.blame.WithRow(19)
	s.pages.Append(other)
	s.pages.SelectAt(1)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	want, ok := a.catalogReading(ref)
	if !ok || len(want.Pages) != 2 {
		t.Fatal("closed fixture missing")
	}
	a.startup = a.startup.WithSessions(nil)
	a.startup = a.startup.WithPending()
	count := len(a.commands.order)
	queue := fileSelectionQueue(a)
	a.openQueue = []string{p.repo.Location()}
	a.nextOpen()
	for a.openJob.Busy || a.current() != nil && a.current().moduleJob.Busy {
		fileSelectionApply(t, queue)
	}
	if a.current() == nil {
		t.Fatal("startup did not install catalog reading", a.openJob.Err)
	}
	got := captureSessionReading(a.current())
	if len(got.Pages) != 2 || got.Pages[0].PageID != p.id || got.Pages[0].Inputs.Text != want.Pages[0].Inputs.Text || got.Pages[1].PageID != other.id || got.Active != 1 || !reflect.DeepEqual(got.Undo, want.Undo) || len(a.commands.order) != count {
		t.Fatal("initial path discarded closed pages/draft/Undo")
	}
}

func TestRepositorySnapshotReadSamePathDoesNotTurnCurrentSpecialPageIntoHistory(t *testing.T) {
	for _, kind := range []string{"tag", "blame", "search"} {
		t.Run(kind, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			q := newPage(p.repo, kind, pagekind.Kind(kind))
			q.timeline = q.timeline.WithDraft(q.timeline.Draft().WithText("special page raw input"))
			q.currentPath, q.sourceRev = p.currentPath, p.commit.OID
			s.pages.Append(q)
			s.pages.SelectAt(1)
			queue := fileSelectionQueue(a)
			a.readRepositorySnapshot(p.repo.Location())
			for a.openJob.Busy || s.moduleJob.Busy {
				fileSelectionApply(t, queue)
			}
			if s.current() != q || string(q.kind) != kind || q.timeline.Draft().Text() != "special page raw input" || q.timeline.Loaded() || q.primaryJob.Seq != 0 || q.primaryJob.Busy {
				t.Fatal("startup duplicate started history in special page")
			}
		})
	}
}

func TestRepositorySnapshotReadRejectsReplacementCatalogStore(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	queue := fileSelectionQueue(a)
	a.readRepositorySnapshot(p.repo.Location())
	var late func()
	select {
	case late = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("read timeout")
	}
	old := a.catalog.Store()
	old.Close()
	store, err := repocatalog.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	useCatalog(a, store)
	late()
	if a.sessions.Len() != 0 || a.openJob.Result != "canceled" || a.openJob.Completed {
		t.Fatal("old result installed into replacement store")
	}
	if _, ok := a.catalogReading(ref); !ok {
		t.Fatal("late result consumed retained snapshot")
	}
}

func TestRepositorySnapshotReadConfigurationFailureKeepsOriginalSavedState(t *testing.T) {
	a, p, _ := readingFixture(t)
	saved := captureSessionReading(a.current())
	a.current().stop()
	a.sessions = workspacenav.Tabs[*session]{}
	a.startup = a.startup.WithSessions([]savedSession{saved})
	a.startup = a.startup.WithPending(saved.Path)
	a.prefs.GitExecutable = "/missing/startup-snapshot-git"
	queue := fileSelectionQueue(a)
	count := len(a.commands.order)
	a.readRepositorySnapshot(saved.Path)
	for a.openJob.Busy {
		fileSelectionApply(t, queue)
	}
	if a.current() == nil || !a.current().unavailable.Present() || a.current().unavailable.Snapshot().Pages[0].PageID != p.id || a.current().unavailable.Snapshot().Pages[0].Inputs.Text != saved.Pages[0].Inputs.Text || len(a.commands.order) != count {
		t.Fatal("failed configured read discarded original snapshot")
	}
}
