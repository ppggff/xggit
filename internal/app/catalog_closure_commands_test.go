package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/catalog"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"
)

func catalogClosureFixture(t *testing.T) (*App, *session, *page, repocatalog.Reference) {
	t.Helper()
	a, s, p := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	ref, ok := a.catalog.Store().Snapshot().Resolve(s.repo.Identity())
	if !ok {
		t.Fatal("missing registered source")
	}
	return a, s, p, ref
}
func TestCatalogClosureFormalArchiveRestoreAndNoopFacts(t *testing.T) {
	a, _, p, ref := catalogClosureFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("source unsent reading"))
	cancel := 0
	p.fileJob.Busy = true
	p.fileJob.Cancel = func() { cancel++ }
	r := catalogRun(t, a, "catalog.remove", map[string]any{"repository": ref.EntryID})
	if r.Status != "completed" || r.Target == nil || feature.CatalogFact.In(*r.Target) == nil || feature.CatalogFact.In(*r.Target).EntryID != ref.EntryID || feature.LifecycleFact.In(*r.Target).SourceID != ref.SourceID || len(presentationFacts(r, "catalog.archived")) != 1 || len(presentationFacts(r, "repository.closed")) != 1 {
		t.Fatal("archive omitted actual target/prefix", r.Status, r.Error)
	}
	outcome := r.Data.(catalogClosureResult)
	if !outcome.CatalogSaved || !outcome.Archived || outcome.Closed != 1 || a.sessions.Len() != 0 || cancel != 1 || !a.catalog.Store().Snapshot().Entries[ref.EntryID].Archived {
		t.Fatal("archive did not apply actual effects", outcome)
	}
	saved, ok := a.catalogReading(ref)
	if !ok || saved.Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("archive lost unsubmitted reading")
	}
	a.navigator = a.navigator.WithDirty(false)
	r = catalogRun(t, a, "catalog.restore", map[string]any{"repository": ref.EntryID})
	if !a.navigator.Dirty() {
		t.Error("the navigator does not list it again")
	}
	if a.sessions.Len() != 0 || !r.Data.(catalogClosureResult).CatalogSaved || r.Data.(catalogClosureResult).Archived || len(presentationFacts(r, "catalog.restored")) != 1 || len(presentationFacts(r, "repository.closed")) != 0 {
		t.Fatal("restore reopened a source or invented closure")
	}
	r = catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	if len(r.Receipts) != 0 || r.Data.(catalogClosureResult).Closed != 0 || len(r.Tasks) != 0 {
		t.Fatal("already closed source fabricated business success")
	}
	e := a.commands.Execution(r.RequestID)
	if auxiliaryOf(e).catalogClosure != nil || feature.CatalogFact.In(auxiliaryOf(e).after) != nil {
		t.Fatal("terminal retained closure state")
	}
}
func TestCatalogClosureFailedCatalogSaveDoesNotCloseOrCancel(t *testing.T) {
	a, _, p, ref := catalogClosureFixture(t)
	cancel := 0
	p.fileJob.Busy = true
	p.fileJob.Cancel = func() { cancel++ }
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	path := filepath.Join(filepath.Dir(prefPath()), "catalog.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path); os.WriteFile(path, raw, 0600) })
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.remove", `{"repository":"`+ref.EntryID+`"}`))
	if r.Status != "failed" || r.Error.Code != "catalog_save_failed" || len(r.Receipts) != 0 || r.Data.(catalogClosureResult).CatalogSaved || a.sessions.Len() != 1 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || cancel != 0 {
		t.Fatal("failed archive saved/closed/canceled", r.Status, r.Error)
	}
}
func TestCatalogClosureSavedArchivePrefixSurvivesSettingsFailureAndRetry(t *testing.T) {
	a, _, p, ref := catalogClosureFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep partial archive reading"))
	cancel := 0
	p.fileJob.Busy = true
	p.fileJob.Cancel = func() { cancel++ }
	path := prefPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path); os.WriteFile(path, raw, 0600) })
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.remove", `{"repository":"`+ref.EntryID+`"}`))
	if r.Status != "failed" || r.Error.Code != "settings_save_failed" || len(presentationFacts(r, "catalog.archived")) != 1 || len(presentationFacts(r, "repository.closed")) != 0 || a.sessions.Len() != 1 || cancel != 0 || !a.catalog.Store().Snapshot().Entries[ref.EntryID].Archived {
		t.Fatal("partial archive prefix lost or source closed early", r.Status, r.Error)
	}

	if !strings.Contains(r.Error.Message, "关闭尚未完成") && !strings.Contains(r.Error.Message, "closing has not completed") {
		t.Fatal("failure message hid the saved catalog prefix", r.Error.Message)
	}
	outcome := r.Data.(catalogClosureResult)
	if !outcome.CatalogSaved || !outcome.Archived || outcome.Closed != 0 {
		t.Fatal("result hid real persistent prefix", outcome)
	}
	records := a.actions.Snapshot()
	last := records[len(records)-1]
	if last.Receipts == nil || len(last.Receipts.Items) != 1 || last.Receipts.Items[0].Effects[0].Kind != "catalog.archived" {
		t.Fatal("operation trace lost actual saved prefix")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	r = catalogRun(t, a, "catalog.remove", map[string]any{"repository": ref.EntryID})
	if len(presentationFacts(r, "catalog.archived")) != 0 || len(presentationFacts(r, "repository.closed")) != 1 || r.Data.(catalogClosureResult).CatalogSaved || a.sessions.Len() != 0 || cancel != 1 {
		t.Fatal("retry repeated saved effect or failed to close")
	}
	saved, ok := a.catalogReading(ref)
	if !ok || saved.Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("retry lost reading")
	}
}
func TestCatalogClosureCheckpointFailurePreventsArchiveDecision(t *testing.T) {
	a, _, p, ref := catalogClosureFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("latest unpersisted reading"))
	path := filepath.Join(workspacePath(), "session.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.remove", `{"repository":"`+ref.EntryID+`"}`))
	if r.Status != "failed" || r.Error.Code != "workspace_save_failed" || len(r.Receipts) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.sessions.Len() != 1 {
		t.Fatal("archive persisted before its reading checkpoint", r.Status, r.Error)
	}
}
func TestCatalogClosureProjectionStaleAndMissingPlanFailClosed(t *testing.T) {
	a, _, _, ref := catalogClosureFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.close", `{"repository":"`+ref.SourceID+`","projectionToken":"stale"}`))
	if r.Status != "rejected" || a.sessions.Len() != 1 {
		t.Fatal("stale closure accepted")
	}
	if err := a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "catalog.close"}}); err == nil {
		t.Fatal("missing closure contract accepted")
	}
	change, err := catalog.PrepareArchiving(a.catalogHost(), catalog.CloseCommand, ref.SourceID, "")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := a.prepareCatalogClosure(change)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions = workspacenav.Tabs[*session]{}
	if err = a.validateCatalogClosure(plan.catalogClosure); err == nil {
		t.Fatal("prepared closure targeted replacement collection")
	}
}

func TestCatalogClosureTargetsResolvedSourceAndArchiveOwnsWholeEntry(t *testing.T) {
	for _, archive := range []bool{false, true} {
		t.Run(map[bool]string{false: "source", true: "entry-archive"}[archive], func(t *testing.T) {
			a, first, p, ref := catalogClosureFixture(t)
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("first unsent"))
			otherRepo := &gitread.Repo{Path: "/other-source", Common: "/other-source/.git"}
			otherPage := newPage(otherRepo, "历史", "history")
			otherPage.timeline = otherPage.timeline.WithDraft(otherPage.timeline.Draft().WithText("other unsent"))
			other := &session{repo: otherRepo, pages: workspacenav.Of(otherPage), workPages: map[string]*page{otherRepo.Path: otherPage}}
			var second repocatalog.Reference
			if err := a.catalog.Store().Update(a.catalog.Store().Snapshot().Revision, nil, func(c *repocatalog.Catalog) error {
				var err error
				second, err = c.BindSource(ref.EntryID, repocatalog.Source{Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: otherRepo.Path}, ExecutionID: repocatalog.LocalDefaultExecution, TargetObserved: true, CanonicalIdentity: otherRepo.Identity()}, []string{otherRepo.Location(), otherRepo.Identity()})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			a.sessions.Append(other)
			a.sessions.SelectAt(1)
			id := "catalog.close"
			if archive {
				id = "catalog.remove"
			}
			r := catalogRun(t, a, id, map[string]any{"repository": ref.SourceID})
			if feature.LifecycleFact.In(*r.Target).SourceID != ref.SourceID || r.OriginContext.SourceID != second.SourceID {
				t.Fatal("origin replaced explicit source target")
			}
			saved, ok := a.catalogReading(ref)
			if !ok || saved.Pages[0].Inputs.Text != "first unsent" {
				t.Fatal("target reading lost")
			}
			if archive {
				if a.sessions.Len() != 0 || r.Data.(catalogClosureResult).Closed != 2 || len(presentationFacts(r, "repository.closed")) != 2 {
					t.Fatal("archive left another source open")
				}
				saved, ok := a.catalogReading(second)
				if !ok || saved.Pages[0].Inputs.Text != "other unsent" {
					t.Fatal("archive lost other source reading")
				}
			} else {
				if a.sessions.Len() != 1 || a.current() != other || a.current() == first || other.current().timeline.Draft().Text() != "other unsent" || r.Data.(catalogClosureResult).Closed != 1 {
					t.Fatal("source closure changed unrelated foreground")
				}
			}
		})
	}
}

func TestCatalogClosurePublishesActualSuccessorActivation(t *testing.T) {
	a, _, _, ref := catalogClosureFixture(t)
	otherRepo := &gitread.Repo{Path: "/kept-repo", Common: "/kept-repo/.git"}
	otherPage := newPage(otherRepo, "历史", "history")
	other := &session{repo: otherRepo, pages: workspacenav.Of(otherPage), workPages: map[string]*page{otherRepo.Path: otherPage}}
	a.syncCatalog(otherRepo)
	a.sessions.Append(other)
	a.sessions.SelectAt(0)
	r := catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	facts := presentationFacts(r, "repository.activated")
	if a.current() != other || len(facts) != 1 || feature.LifecycleFact.In(facts[0].After).Location != otherRepo.Location() || feature.LifecycleFact.In(facts[0].After).PageID != otherPage.ID() {
		t.Fatal("closure silently changed the foreground without an actual activation fact")
	}
	for _, kind := range []string{"repository.closed", "repository.activated"} {
		for _, effect := range presentationFacts(r, kind) {
			if before, after := feature.LifecycleFact.In(effect.Before), feature.LifecycleFact.In(effect.After); before.Operation != "catalog.close" || after.Operation != "catalog.close" {
				t.Error("names another command", kind, before.Operation, after.Operation)
			}
		}
	}
	if a.prefs.NavigatorRecent.Len() == 0 || a.prefs.NavigatorRecent.At(0).Target != otherRepo.Identity() && a.prefs.NavigatorRecent.At(0).Target != otherRepo.Location() {
		t.Fatal("successor activation bypassed actual navigation consumption", a.prefs.NavigatorRecent)
	}
}

func TestCatalogClosureRejectsSuccessfulReadCallbackQueuedBeforeClose(t *testing.T) {
	a, _, p, ref := catalogClosureFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("preserve closed reading"))
	otherRepo := &gitread.Repo{Path: "/replacement-repo", Common: "/replacement-repo/.git"}
	otherPage := newPage(otherRepo, "历史", "history")
	otherPage.timeline = otherPage.timeline.WithDraft(otherPage.timeline.Draft().WithText("replacement original"))
	other := &session{repo: otherRepo, pages: workspacenav.Of(otherPage), workPages: map[string]*page{otherRepo.Path: otherPage}}
	a.syncCatalog(otherRepo)
	a.sessions.Append(other)
	a.sessions.SelectAt(0)
	q := make(chan func(), 8)
	a.uiPost = func(fn func()) { q <- fn }
	applied := 0
	executor := gitread.Executor{Executable: "git"}
	a.taskWithExecutor(&p.fileJob, p.repo.Location(), "owned-page-read", &executor, func(ctx context.Context) (func(), error) {
		if _, err := gitread.ProbeExecutable(ctx, "git"); err != nil {
			return nil, err
		}
		return func() {
			applied++
			a.current().current().timeline = a.current().current().timeline.WithDraft(a.current().current().timeline.Draft().WithText("late replacement overwrite"))
		}, nil
	})
	callback := receiveProfileCallback(t, q) // The real read succeeded; UI publication is delayed.
	r := catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	callback()
	saved, ok := a.catalogReading(ref)
	if r.Data.(catalogClosureResult).Closed != 1 || applied != 0 || a.current() != other || otherPage.timeline.Draft().Text() != "replacement original" || !ok || saved.Pages[0].Inputs.Text != "preserve closed reading" {
		t.Fatal("successful late callback changed replacement or stored closed reading")
	}
}
