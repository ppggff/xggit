package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/catalog"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func catalogActivationFixture(t *testing.T) (*App, *page, repocatalog.Reference, func(cmdexec.Result) cmdexec.Result) {
	t.Helper()
	a, p, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	ref, ok := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
	if !ok {
		t.Fatal("fixture source missing")
	}
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
	})
	return a, p, ref, wait
}

func TestCatalogActivationCachedNoopAndOriginalPanelClose(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	r := catalogRun(t, a, "catalog.activate", map[string]any{"repository": ref.SourceID})
	if len(r.Receipts) != 0 || len(r.Tasks) != 0 || a.current() != s || s.current() != p {
		t.Fatal("cache noop invented effects or IO", r.Status, r.Error)
	}
	openCatalogWindow(t, a)
	before := a.commands.Count()
	r = catalogRun(t, a, "catalog.activate", map[string]any{"repository": ref.SourceID, "projectionToken": a.catalogToken()})
	if shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 1 || len(presentationFacts(r, "repository.activated")) != 0 || a.commands.Count() != before+1 {
		t.Fatal("cached activation did not coordinate original panel only", r.Status, r.Error)
	}
	if e := a.commands.Execution(r.RequestID); lifecycleOf(e).catalogActivation != nil || lifecycleOf(e).binding != nil {
		t.Fatal("terminal retained owner or binding")
	}
}

func TestCatalogActivationColdReopenWaitsForPrimaryAndKeepsRawReading(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted reopen input"))
	oldReading := p.timeline.Draft().Text()
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	q := fileSelectionQueue(a)
	before := a.commands.Count()
	r := catalogRun(t, a, "catalog.activate", map[string]any{"repository": ref.SourceID})
	if r.Status != "accepted" || a.sessions.Len() != 0 || !shownCatalog(a).Open || feature.LifecycleFact.In(*r.Target).SourceID != ref.SourceID {
		t.Fatal("cold activation published before discovery", r.Status, r.Error)
	}
	fileSelectionApply(t, q)
	if a.sessions.Len() != 1 || !shownCatalog(a).Open || primaryPageReady(a.current().current()) {
		t.Fatal("placeholder was counted as completed reading")
	}
	r = waitReadLifecycle(t, a, q, r)
	current := a.current().current()
	if r.Status != "completed" || !primaryPageReady(current) || current.timeline.Draft().Text() != oldReading || shownCatalog(a).Open || len(presentationFacts(r, "repository.installed")) != 1 || len(presentationFacts(r, "panel.closed")) != 1 || a.commands.Count() != before+1 {
		t.Fatal("cold reading/attached close lost ownership", r.Status, r.Error)
	}
	for _, receipt := range r.Receipts {
		if receipt.ExecutionID != r.RequestID {
			t.Fatal("unrelated user root")
		}
	}
}

func TestCatalogActivationMetadataFailureKeepsPanelAndReading(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	c := a.catalog.Store().Snapshot()
	err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		profile := repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/missing/formal-catalog-git"}
		id := c.InternExecution(profile)
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`)))
	if r.Status != "failed" || a.sessions.Len() != 0 || !shownCatalog(a).Open || len(r.Receipts) != 0 {
		t.Fatal("failed metadata installed or dismissed", r.Status, r.Error)
	}
	if saved, ok := a.catalogReading(ref); !ok || saved.Pages[0].Path != p.repo.Location() {
		t.Fatal("failed open discarded saved reading")
	}
}

func TestCatalogActivationLateDiscoveryCannotReplaceChangedSource(t *testing.T) {
	for _, mode := range []string{"close-command", "source-choice", "store-replaced"} {
		t.Run(mode, func(t *testing.T) {
			a, _, ref, _ := catalogActivationFixture(t)
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			openCatalogWindow(t, a)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			var late func()
			select {
			case late = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("missing discovery")
			}
			switch mode {
			case "close-command":
				cancel := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"open-repository"}`))
				if cancel.Status != "completed" {
					t.Fatal(cancel.Status, cancel.Error)
				}
			case "source-choice":
				c := a.catalog.Store().Snapshot()
				if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
					id := c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/changed/program"})
					_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			case "store-replaced":
				old := a.catalog.Store()
				old.Close()
				store, err := repocatalog.Open(filepath.Dir(prefPath()))
				if err != nil {
					t.Fatal(err)
				}
				useCatalog(a, store)
			}
			late()
			done, _ := a.UICommandResult(r.RequestID)
			if done.Status != "canceled" || a.sessions.Len() != 0 || !shownCatalog(a).Open || len(done.Receipts) != 0 {
				t.Fatal("late discovery published replacement target", done.Status, done.Error)
			}
		})
	}
}

func TestCatalogActivationPrimaryFailureRetainsActualInstallAndPanel(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	reading, _ := a.catalogReading(ref)
	reading.Pages[0].Kind = "blame"
	reading.Pages[0].SourceRev = p.repo.Head
	reading.Pages[0].CurrentPath = "file-that-does-not-exist"
	inactive := a.sourceReadings.Capture()
	inactive[catalog.SessionKey(ref)] = reading
	a.sourceReadings.Install(inactive)
	openCatalogWindow(t, a)
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`)))
	if r.Status != "failed" || a.sessions.Len() != 1 || !shownCatalog(a).Open || primaryPageReady(a.current().current()) || len(presentationFacts(r, "repository.installed")) != 1 || len(presentationFacts(r, "panel.closed")) != 0 {
		t.Fatal("primary failure hidden by placeholder install", r.Status, r.Error)
	}
}

func TestCatalogActivationDiscoveryUsesFrozenBindingWithoutLegacySync(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
	binding := a.openJob.Binding.Info()
	a.prefs.GitExecutable = "/unapplied/application-change"
	before := a.catalog.Store().Snapshot()
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || a.current().repo.Identity() != p.repo.Identity() || a.catalog.Store().Snapshot().Executions[repocatalog.LocalDefaultExecution] != before.Executions[repocatalog.LocalDefaultExecution] {
		t.Fatal("legacy defaults changed an admitted read", r.Status, r.Error)
	}
	for _, task := range r.Tasks {
		if task.Binding == nil || *task.Binding != binding {
			t.Fatal("followup binding redirected")
		}
	}
}

func TestCatalogActivationReadDoesNotDismissReopenedOrEditedPanel(t *testing.T) {
	for _, mode := range []string{"reopened", "edited"} {
		t.Run(mode, func(t *testing.T) {
			a, _, ref, _ := catalogActivationFixture(t)
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			openCatalogWindow(t, a)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			if mode == "reopened" {
				catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
				catalogRun(t, a, "catalog.open", map[string]any{"visible": true})
			} else {
				catalogRun(t, a, "catalog.filter", map[string]any{"query": "later filter"})
			}
			r = waitReadLifecycle(t, a, q, r)
			if r.Status != "completed" || !shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 0 || !primaryPageReady(a.current().current()) {
				t.Fatal("old activation dismissed a later panel", r.Status, r.Error)
			}
		})
	}
}

func TestCatalogActivationDiscoveryCannotStealLaterForeground(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	old := a.current()
	// A second local repository is a distinct live foreground, not a clone with
	// the same Common identity that the install path should legitimately merge.
	otherRepo := gitread.Placeholder(t.TempDir())
	otherPage := newPage(otherRepo, "later foreground", "history")
	other := &session{repo: otherRepo, pages: workspacenav.Of(otherPage)}
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	a.sessions = workspacenav.Of(other)
	a.sessions.SelectAt(0)
	openCatalogWindow(t, a)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
	// A user opens a new page after admission. That later intent owns focus.
	later := newPage(otherRepo, "later page", "history")
	other.pages.Append(later)
	other.pages.SelectAt(1)
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || a.current() != other || other.current() != later || !shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 0 || a.sessions.Len() != 2 {
		t.Fatal("late discovery stole later reading", r.Status, r.Error)
	}
	if a.sessions.At(1) == old || a.sessions.At(1).current().timeline.Draft().Text() != p.timeline.Draft().Text() {
		t.Fatal("new source lost retained reading")
	}
}

func TestCatalogActivationSuccessfulQueuedPrimaryCannotOverwriteClosedPage(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
	fileSelectionApply(t, q)
	s := a.current()
	var queued []func()
	// Both module metadata and the primary restore have successful real Git
	// callbacks pending. The source close must retire either delivery order.
	for len(queued) < 2 {
		select {
		case fn := <-q:
			queued = append(queued, fn)
		case <-time.After(10 * time.Second):
			t.Fatal("missing successful reads")
		}
	}
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	for _, fn := range queued {
		fn()
	}
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "canceled" || a.sessions.Len() != 0 || s.current().primaryReady || len(presentationFacts(done, "panel.closed")) != 0 {
		t.Fatal("queued primary revived a closed source", done.Status, done.Error)
	}
}

// Validate the discovery contract with actual Git, rather than call-count mocks.
func TestCatalogActivationDomainDiscoveryIdentityAndCancellation(t *testing.T) {
	_, p, _, _ := catalogActivationFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := historyread.Discover(ctx, p.repo.Path, p.repo.Identity()); err == nil {
		t.Fatal("canceled discovery succeeded")
	}
	if _, err := historyread.Discover(context.Background(), p.repo.Path, "/different/identity"); err == nil {
		t.Fatal("identity mismatch succeeded")
	}
	got, err := historyread.Discover(context.Background(), p.repo.Path, p.repo.Identity())
	if err != nil || got.Repo.Identity() != p.repo.Identity() || len(got.Refs) == 0 || len(got.Worktrees) != 1 {
		t.Fatal("actual metadata missing", err)
	}
	if _, err := os.Stat(filepath.Join(p.repo.Path, ".git", "HEAD")); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogActivationObservedRegistrationSaveFailureHasActualReadPrefix(t *testing.T) {
	for _, saveFailure := range []bool{true, false} {
		t.Run(fmt.Sprint(saveFailure), func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			// Install a current-format, never-observed locator. This is snapshot
			// fixture construction, not a user command or a production fallback.
			before := a.catalog.Store().Snapshot()
			if err := a.catalog.Store().Update(before.Revision, nil, func(c *repocatalog.Catalog) error {
				*c = repocatalog.New()
				return c.ImportLegacy(repocatalog.LegacySnapshot{GitExecutable: "git", Repositories: []repocatalog.LegacyRepository{{Location: p.repo.Location(), Path: p.repo.Path}}})
			}); err != nil {
				t.Fatal(err)
			}
			ref, ok := a.catalog.Store().Snapshot().Resolve(p.repo.Location())
			if !ok {
				t.Fatal("provisional fixture missing")
			}
			openCatalogWindow(t, a)
			before = a.catalog.Store().Snapshot()
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			if saveFailure {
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
			}
			r = waitReadLifecycle(t, a, q, r)
			if len(presentationFacts(r, "repository.discovered")) != 1 {
				t.Fatal("actual discovery omitted", r.Status, r.Error)
			}
			if saveFailure {
				if r.Status != "failed" || r.Error.Code != "catalog_save_failed" || !shownCatalog(a).Open || a.sessions.Len() != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != cmdkernel.Key(before) || len(presentationFacts(r, "catalog.source.observed")) != 0 {
					t.Fatal("failed observation save fabricated install or discarded read prefix", r.Status, r.Error)
				}
			} else {
				current := a.catalog.Store().Snapshot()
				observed, ok := current.Resolve(p.repo.Identity())
				if r.Status != "completed" || !ok || observed != ref || !current.Entries[ref.EntryID].Sources[ref.SourceID].TargetObserved || shownCatalog(a).Open || len(presentationFacts(r, "catalog.source.observed")) != 1 || current.Executions[repocatalog.LocalDefaultExecution] != before.Executions[repocatalog.LocalDefaultExecution] {
					t.Fatal("observed registration lost stable identity or changed defaults", r.Status, r.Error)
				}
			}
		})
	}
}

func TestCatalogActivationMissingPlanFailsClosed(t *testing.T) {
	a, _, _, _ := catalogActivationFixture(t)
	e := cmdexec.New(cmdexec.Result{}, nil, &readLifecycleIntent{id: "catalog.activate"})
	if err := a.applyReadLifecycle(e); err == nil {
		t.Fatal("missing activation plan fell through")
	}
}

func TestCatalogActivationLaterPublicNavigationABACancelsFocus(t *testing.T) {
	for _, mode := range []string{"page", "repository"} {
		t.Run(mode, func(t *testing.T) {
			a, _, ref, _ := catalogActivationFixture(t)
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			r1, r2 := gitread.Placeholder(t.TempDir()), gitread.Placeholder(t.TempDir())
			p1, p2 := newPage(r1, "original", "history"), newPage(r1, "other page", "history")
			s1 := &session{repo: r1, pages: workspacenav.Of(p1, p2)}
			s2 := &session{repo: r2, pages: workspacenav.Of(newPage(r2, "other repository", "history"))}
			a.sessions = workspacenav.Of(s1, s2)
			openCatalogWindow(t, a)
			if mode == "repository" {
				a.actions.Clear()
				a.actions.SetEnabled(false)
				a.prefs.OperationsDisabled = true
			}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			if mode == "page" {
				catalogRun(t, a, "page.activate", map[string]any{"page": p2.ID()})
				catalogRun(t, a, "page.activate", map[string]any{"page": p1.ID()})
			} else {
				catalogRun(t, a, "repo.activate", map[string]any{"repository": r2.Identity()})
				catalogRun(t, a, "repo.activate", map[string]any{"repository": r1.Identity()})
			}
			r = waitReadLifecycle(t, a, q, r)
			if r.Status != "completed" || a.current() != s1 || s1.current() != p1 || !shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 0 || a.sessions.Len() != 3 {
				t.Fatal("later public navigation ABA lost focus ownership", r.Status, r.Error)
			}
			if mode == "repository" && len(a.actions.Snapshot()) != 0 {
				t.Fatal("focus ownership depended on operation recording")
			}
		})
	}
}

func TestCatalogActivationSearchIdentityIsNotAppliedSearchSuccess(t *testing.T) {
	for _, mode := range []string{"success", "failure", "unapplied"} {
		t.Run(mode, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			saved, _ := a.catalogReading(ref)
			page := &saved.Pages[0]
			page.Kind, page.SourceRev = "search", p.repo.Head
			page.SearchApplied, page.AppliedSearch = true, "hello"
			page.Query.Kind, page.Query.Text = "版本代码", "hello"
			page.SearchKind, page.SearchText = "版本代码", "unsent different search"
			page.Inputs.Text, page.Inputs.Kind = "unsent different search", "版本代码"
			if mode == "failure" {
				page.AppliedSearch, page.AppliedSearchRegexp = "[", true
			}
			if mode == "unapplied" {
				page.SearchApplied, page.AppliedSearch = false, ""
			}
			inactive := a.sourceReadings.Capture()
			inactive[catalog.SessionKey(ref)] = saved
			a.sourceReadings.Install(inactive)
			openCatalogWindow(t, a)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			for {
				fileSelectionApply(t, q)
				current, _ := a.UICommandResult(r.RequestID)
				if len(presentationFacts(current, "page.restored")) > 0 {
					r = current
					break
				}
			}
			if mode != "unapplied" && (!shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 0 || a.current().current().search.Shown()) {
				t.Fatal("identity callback counted as applied search", r.Status, r.Error)
			}
			r = waitReadLifecycle(t, a, q, r)
			current := a.current().current()
			if current.timeline.Draft().Text() != "unsent different search" {
				t.Fatal("restore submitted or discarded raw search draft")
			}
			if mode == "failure" {
				if r.Status != "failed" || !shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 0 {
					t.Fatal("failed actual search closed original panel", r.Status, r.Error)
				}
			} else if r.Status != "completed" || shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 1 || (mode == "success" && !current.search.Shown()) || (mode == "unapplied" && current.search.Shown()) {
				t.Fatal("search primary or unapplied snapshot contract failed", r.Status, r.Error)
			}
		})
	}
}

func TestCatalogActivationUnavailablePlaceholderOwnershipAndRetry(t *testing.T) {
	for _, mode := range []string{"retry", "closed"} {
		t.Run(mode, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unavailable raw reading"))
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			saved, _ := a.catalogReading(ref)
			a.addUnavailable(saved, fmt.Errorf("snapshot read unavailable"), true)
			placeholder := a.current()
			openCatalogWindow(t, a)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			if mode == "closed" {
				catalogRun(t, a, "repo.close", map[string]any{"repository": ref.SourceID})
			}
			r = waitReadLifecycle(t, a, q, r)
			if mode == "closed" {
				if r.Status != "canceled" || a.sessions.Len() != 0 || !shownCatalog(a).Open || len(r.Receipts) != 0 {
					t.Fatal("closed placeholder was revived", r.Status, r.Error)
				}
			} else if r.Status != "completed" || a.sessions.Len() != 1 || a.current() == placeholder || a.current().unavailable.Present() || !primaryPageReady(a.current().current()) || a.current().current().timeline.Draft().Text() != "unavailable raw reading" || shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 1 {
				t.Fatal("placeholder retry failed to own restored reading", r.Status, r.Error)
			}
		})
	}
}

func TestCatalogActivationAsyncFailureFeedbackIsReadOnlyAndNotRestored(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/missing/catalog-feedback-git"})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	q := fileSelectionQueue(a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": ref.SourceID})
	tt := ui.NewTester(a.catalogView, 1100, 800)
	if err := tt.Click(a.tr("打开")); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if r.Status != "accepted" || waitingRequest(a) != r.RequestID || a.catalogProblem() != "" {
		t.Fatal("component feedback did not reference admitted result")
	}
	r = waitReadLifecycle(t, a, q, r)
	before := a.commands.Count()
	for range 3 {
		if a.catalogUIState().InteractionError != r.Error.Message {
			t.Fatal("async failure is invisible in original panel")
		}
	}
	if a.commands.Count() != before {
		t.Fatal("feedback query executed a command")
	}
	snapshot := a.catalog.Saved(a.catalogHost()).Catalog
	restoreCatalog(a, snapshot)
	if a.catalogProblem() != "" || waitingRequest(a) != "" || a.openJob.Busy {
		t.Fatal("snapshot replayed transient feedback")
	}
}

func TestCatalogActivationTagPrimaryRequiresActualOwnedRead(t *testing.T) {
	for _, mode := range []string{"success", "failure"} {
		t.Run(mode, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			if out, err := exec.Command("git", "-C", p.repo.Path, "tag", "catalog-owned-tag", p.repo.Head).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			s := a.current()
			shown := newPage(p.repo, "owned tag", "tag")
			shown.installPageState(shown.WithRevision(p.repo.Head))
			shown.nameTag("refs/tags/catalog-owned-tag")
			if mode == "failure" {
				shown.installPageState(shown.WithRevision(strings.Repeat("d", 40)))
			}
			s.pages.Append(shown)
			s.pages.SelectAt(1)
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			openCatalogWindow(t, a)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`))
			for {
				fileSelectionApply(t, q)
				current, _ := a.UICommandResult(r.RequestID)
				if len(presentationFacts(current, "page.restored")) > 0 {
					r = current
					break
				}
			}
			if !shownCatalog(a).Open || a.current().current().tagContent.Loaded() || len(presentationFacts(r, "panel.closed")) != 0 {
				t.Fatal("tag identity restoration counted as tag body success")
			}
			r = waitReadLifecycle(t, a, q, r)
			if mode == "failure" {
				if r.Status != "failed" || !shownCatalog(a).Open || a.current().current().tagContent.Loaded() || len(presentationFacts(r, "panel.closed")) != 0 {
					t.Fatal("failed tag read dismissed original panel", r.Status, r.Error)
				}
			} else {
				ready := false
				for _, fact := range presentationFacts(r, "page.body.ready") {
					if feature.BodyFact.In(fact.After).Kind == "tag" && tag.ObjectFact.In(fact.After) != nil && tag.ObjectFact.In(fact.After).OID == p.repo.Head {
						ready = true
					}
				}
				if r.Status != "completed" || !ready || shownCatalog(a).Open || !a.current().current().tagContent.Loaded() || a.current().current().tagContent.Info().Target != p.repo.Head || len(presentationFacts(r, "panel.closed")) != 1 || len(presentationFacts(r, "tag.loaded")) != 0 {
					t.Fatal("owned tag body was not published through original activation", r.Status, r.Error)
				}
			}
		})
	}
}

func TestCatalogActivationTreeContentFailureCannotDismissOriginalPanel(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	program := filepath.Join(t.TempDir(), "tree-content-failure-git")
	script := "#!/bin/sh\nfor arg in \"$@\";do if [ \"$arg\" = -- ];then printf 'owned tree content failure\\n' >&2;exit 7;fi;done\nexec /usr/bin/git \"$@\"\n"
	if err := os.WriteFile(program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		id := c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: program})
		_, err := c.Manage(ref.SourceID, nil, nil, nil, id, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// A gitlink makes Submodule perform a separate required object read after
	// the directory itself succeeds. Ordinary missing blob notices are valid
	// non-strict reader bodies and are deliberately not this failure fixture.
	for _, args := range [][]string{{"update-index", "--add", "--cacheinfo", "160000," + p.repo.Head + ",broken-module"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-m", "owned gitlink"}} {
		if out, err := exec.Command("/usr/bin/git", append([]string{"-C", p.repo.Path}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	rr, err := gitread.Open(context.Background(), p.repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	s := a.current()
	s.repo, p.repo = rr, rr
	comparison := newPage(p.repo, "saved tree comparison", "compare")
	comparison.installPageState(comparison.WithComparison(gitread.Comparison{Old: p.repo.Head, New: p.repo.Head}))
	comparison.installPageState(comparison.WithPath("broken-module").WithMode(1))
	s.pages.Append(comparison)
	s.pages.SelectAt(1)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", `{"repository":"`+ref.SourceID+`"}`)))
	if r.Status != "failed" || !shownCatalog(a).Open || len(presentationFacts(r, "panel.closed")) != 0 || a.current().current().fileJob.Err == "" {
		t.Fatal("failed tree content was published as primary success", r.Status, r.Error, "panel", shownCatalog(a).Open, "close facts", len(presentationFacts(r, "panel.closed")), "file error", a.current().current().fileJob.Err)
	}
	for _, fact := range presentationFacts(r, "page.body.ready") {
		if feature.BodyFact.In(fact.After).Kind == "detail" {
			t.Fatal("failed tree content carried a ready body fact")
		}
	}
}
