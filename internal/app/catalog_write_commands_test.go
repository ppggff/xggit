package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestCatalogWritePreparationMetadataIsOfflineAndPreservesOmittedFields(t *testing.T) {
	a, s, _, ref := catalogClosureFixture(t)
	name, group, favorite := "Applied name", "Applied group", true
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		_, err := c.Manage(ref.SourceID, &name, &group, &favorite, "", nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a.prefs.GitExecutable = "/missing/offline-metadata-program"
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	commands := len(a.commands.executions)
	v, err := a.resolveCatalogWrite("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Group: "", Present: map[string]bool{"repository": true, "group": true}})
	if err != nil {
		t.Fatal(err)
	}
	plan := v.catalogWrite
	if v.binding != nil || plan.saving.Verifies() || len(plan.reloads) != 0 || v.state.SourceID != ref.SourceID || v.location != s.repo.Location() {
		t.Fatal("offline metadata lost an omitted field or prepared execution authority")
	}
	if cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.catalog.Slot().Busy || a.openJob.Busy || len(a.commands.executions) != commands {
		t.Fatal("preparation published or executed")
	}
	if _, err := plan.saving.Save(a.catalogHost()); err != nil {
		t.Fatal(err)
	}
	if entry := a.catalog.Snapshot().Entries[ref.EntryID]; entry.Name != name || entry.Group != "" || !entry.Favorite {
		t.Fatal("offline metadata lost an omitted field", entry)
	}
}

func TestCatalogWritePublicGitReloadRetainsSessionPagesRawAndInversePayloads(t *testing.T) {
	a, p, ref, wait := catalogActivationFixture(t)
	s := a.current()
	readRun(t, a, wait, "favorite.set", cmdexec.Args{Kind: "commit", Target: p.commit.OID, Name: "real inverse", Enabled: cmdexec.Bool(true)})
	if s.undo.Len(false) == 0 || s.undo.At(false, s.undo.Len(false)-1).origin == nil {
		t.Fatal("fixture has no actual inverse payload")
	}
	other := newPage(p.repo, "other retained page", "history")
	other.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("foreign raw text"))
	s.pages.Append(other)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted current raw text"))
	p.files = p.files.WithOptions(p.files.Options().WithFilter("keep reading filter"))
	past, future := s.undo.Entries(false), s.undo.Entries(true)
	before := pageSnapshot(p)
	count := len(a.commands.executions)
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	data := r.Data.(catalogWriteResult)
	if r.Status != "completed" || !data.Validated || !data.CatalogChanged || data.ReloadTotal != 1 || data.Reloaded != 1 || len(a.commands.executions) != count+1 || len(presentationFacts(r, "repository.reloaded")) != 1 || a.current() != s || s.current() != p || s.pages.Len() != 2 || s.pages.At(1) != other || other.timeline.Draft().Text() != "foreign raw text" || p.timeline.Draft().Text() != before.Inputs.Text || p.files.Options().Filter() != "keep reading filter" || p.commit.OID != before.Commit {
		t.Fatal("formal reload lost the actual source/reading/progress", r.Status, r.Error, data)
	}
	if !reflect.DeepEqual(s.undo.Entries(false), past) || !reflect.DeepEqual(s.undo.Entries(true), future) {
		t.Fatal("reload replaced actual inverse payloads")
	}
	for _, task := range r.Tasks {
		if task.Binding == nil || task.Binding.ConfigurationID == "" || task.SourceID != ref.SourceID {
			t.Fatal("unowned reload task", task.Kind)
		}
	}
	readRun(t, a, wait, "history.undo", cmdexec.Args{})
	if s.undo.Len(true) == 0 || s.current() != p {
		t.Fatal("real inverse stopped working after configuration reload")
	}
}

func TestCatalogWritePublicAppliedSearchReloadKeepsSelectionContextAndDraft(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(p.repo)
	ref, ok := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
	if !ok {
		t.Fatal("missing observed source")
	}
	readRun(t, a, wait, "search.select", cmdexec.Args{Mode: "all", Cursor: "2", ProjectionToken: resultProjectionToken(p)})
	selected, row := p.search.Marked().Sorted(), p.search.Row()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted search must stay raw"))
	s := a.current()
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	data := r.Data.(catalogWriteResult)
	if r.Status != "completed" || data.Reloaded != 1 || a.current() != s || s.current() != p || p.search.Query().Text != "e" || p.timeline.Draft().Text() != "unsubmitted search must stay raw" || p.search.Row() != row || !reflect.DeepEqual(p.search.Marked().Sorted(), selected) || !p.search.Ready() || p.searchJob.Err != "" {
		t.Fatal("applied search/context/selection did not restore", r.Status, r.Error, data)
	}
	found := false
	for _, task := range r.Tasks {
		found = found || task.Kind == "load-search-result"
	}
	if !found {
		t.Fatal("fixture did not exercise owned selected-result context")
	}
}

func TestCatalogWritePublicSavedPrefixSurvivesReloadFailure(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	program := filepath.Join(t.TempDir(), "validate-only-git")
	// Validation uses repository metadata. Ref enumeration is first required
	// only by the post-save discovery, so the durable prefix is real.
	script := "#!/bin/sh\nfor arg in \"$@\";do if [ \"$arg\" = for-each-ref ];then printf 'owned post-save metadata failure\\n' >&2;exit 7;fi;done\nexec /usr/bin/git \"$@\"\n"
	if err := os.WriteFile(program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: program})))
	data := r.Data.(catalogWriteResult)
	c := a.catalog.Store().Snapshot()
	_, _, source, _ := c.Lookup(ref.SourceID)
	if r.Status != "failed" || !data.Validated || !data.CatalogChanged || data.Reloaded != 0 || c.Executions[source.ExecutionID].Git != program || len(presentationFacts(r, "repository.validated")) != 1 || len(presentationFacts(r, "catalog.entry.configured")) != 1 || len(presentationFacts(r, "repository.reloaded")) != 0 || a.current() != s || s.current() != p {
		t.Fatal("post-save failure lost or invented a completed prefix", r.Status, r.Error, data)
	}
}

func TestCatalogWritePublicLateReloadCannotTouchChangedPageOrSource(t *testing.T) {
	for _, scenario := range []string{"switch-page", "close-page", "replace-source", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			s := a.current()
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: "/usr/bin/git"}))
			fileSelectionApply(t, q) // validation + actual durable save
			var late func()
			select {
			case late = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("missing owned metadata read")
			}
			before := pageSnapshot(p)
			switch scenario {
			case "switch-page":
				other := newPage(p.repo, "newly chosen page", "history")
				s.pages.Append(other)
				s.pages.SelectAt(1)
			case "close-page":
				s.pages = workspacenav.Of(newPage(p.repo, "replacement page", "history"))
			case "replace-source":
				s.commandEpoch++
			case "cancel":
				result := a.ExecuteUICommand(a.pageExportRequest("task.cancel", a.cancelArguments(commandJobRef{job: &s.workJob, owner: s, name: "switch-worktree"})))
				if result.Status != "completed" {
					t.Fatal(result.Status, result.Error)
				}
			}
			late()
			done, _ := a.UICommandResult(r.RequestID)
			if done.Status != "canceled" || !done.Data.(catalogWriteResult).CatalogChanged || len(presentationFacts(done, "repository.reloaded")) != 0 || !reflect.DeepEqual(before, pageSnapshot(p)) {
				t.Fatal("late reload changed a superseded target or lost saved prefix", done.Status, done.Error)
			}
		})
	}
}

func TestCatalogWritePublicAddOpenCoordinatesOriginalRootAndPanel(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep saved raw on write-open"))
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	q := fileSelectionQueue(a)
	count := len(a.commands.executions)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.add", cmdexec.Args{Kind: "local-git", Path: p.repo.Path, Name: "Saved and opened", Open: cmdexec.Bool(true)})))
	data := r.Data.(catalogWriteResult)
	if r.Status != "completed" || !data.Validated || !data.CatalogChanged || !data.Opened || !data.ReadingReady || shownCatalog(a).Open || len(presentationFacts(r, "repository.installed")) != 1 || len(presentationFacts(r, "panel.closed")) != 1 || len(a.commands.executions) != count+1 || a.current().current().timeline.Draft().Text() != "keep saved raw on write-open" {
		t.Fatal("save/open/close did not coordinate actual original root", r.Status, r.Error, data)
	}
	for _, receipt := range r.Receipts {
		if receipt.ExecutionID != r.RequestID {
			t.Fatal("unrelated root")
		}
	}
}

func TestCatalogWritePublicSaveFailureKeepsValidatedFactAndRawDraft(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	openCatalogWindow(t, a)
	d := a.catalog.Fresh(ref.SourceID)
	d.Git, d.Name = "/usr/bin/git", "raw must survive failed save"
	setCatalog(a, func(v *catalog.SavedWindow) { v.Selected, v.Drafts[ref.SourceID] = ref.SourceID, &d })
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	target := filepath.Join(filepath.Dir(prefPath()), "catalog.json")
	if err := os.Rename(target, target+".owned-test-backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: d.Git, Name: d.Name})))
	data := r.Data.(catalogWriteResult)
	if r.Status != "failed" || r.Error.Code != "catalog_save_failed" || !data.Validated || data.CatalogChanged || len(presentationFacts(r, "repository.validated")) != 1 || len(presentationFacts(r, "catalog.entry.configured")) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.current().current() != p || shownCatalog(a).Drafts[ref.SourceID].Name != d.Name {
		t.Fatal("save failure erased actual validation or applied unpersisted state", r.Status, r.Error, data)
	}
}

func TestCatalogWriteOfAnotherRepositoryAtThePathIsNotValidated(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	other := secondSourceRepo(t)
	if err := os.Rename(p.repo.Path, p.repo.Path+".moved"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", other, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", p.repo.Path, "HEAD").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	if r.Status != "failed" || !strings.Contains(a.catalog.Slot().Err, "仓库身份已变化") || r.Data.(catalogWriteResult).Validated || len(presentationFacts(r, "repository.validated")) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before {
		t.Fatal("another repository was taken for the saved one", r.Status, r.Error, r.Receipts)
	}
}

func TestCatalogWritePublicAddOpenFailureRetainsSavedPrefixAndPanel(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	program := filepath.Join(t.TempDir(), "validation-succeeds-open-fails")
	script := "#!/bin/sh\nfor arg in \"$@\";do if [ \"$arg\" = for-each-ref ];then printf 'owned open failure after save\\n' >&2;exit 7;fi;done\nexec /usr/bin/git \"$@\"\n"
	if err := os.WriteFile(program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.add", cmdexec.Args{Kind: "local-git", Path: p.repo.Path, Git: program, Name: "actually saved before open", Open: cmdexec.Bool(true)})))
	data := r.Data.(catalogWriteResult)
	if r.Status != "failed" || !data.Validated || !data.CatalogChanged || data.Opened || data.ReadingReady || !shownCatalog(a).Open || a.sessions.Len() != 0 || len(presentationFacts(r, "catalog.entry.registered")) != 1 || len(presentationFacts(r, "repository.installed")) != 0 || a.catalog.Store().Snapshot().Entries[ref.EntryID].Name != "actually saved before open" {
		t.Fatal("failed attached open lost durable prefix or dismissed panel", r.Status, r.Error, data)
	}
}

func TestCatalogWritePublicWriteOpenAdmissionKeepsLaterNavigationFocus(t *testing.T) {
	for _, scenario := range []string{"different-page", "away-back"} {
		t.Run(scenario, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			location := p.repo.Path
			catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
			// The unrelated foreground has no requested IO; the write/open target
			// remains the real owned Git repository from the fixture.
			foregroundRepo := &gitread.Repo{Path: "/owned-test-foreground", Common: "/owned-test-foreground/.git"}
			foreground := &session{repo: foregroundRepo, pages: workspacenav.Of(newPage(foregroundRepo, "foreground", "history"))}
			a.sessions = workspacenav.Of(foreground)
			alternate := newPage(foreground.repo, "alternate foreground page", "history")
			foreground.pages.Append(alternate)
			openCatalogWindow(t, a)
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("catalog.add", cmdexec.Args{Kind: "local-git", Path: location, Name: "late saved open", Open: cmdexec.Bool(true)}))
			// Navigate before validation has even completed. Steering must be
			// captured at the write admission, not when opening starts afterward.
			to := a.ExecuteUICommand(a.pageExportRequest("page.activate", cmdexec.Args{Page: alternate.id}))
			if to.Status != "completed" {
				t.Fatal(to.Status, to.Error)
			}
			chosen := alternate
			if scenario == "away-back" {
				to = a.ExecuteUICommand(a.pageExportRequest("page.activate", cmdexec.Args{Page: foreground.pages.At(0).id}))
				if to.Status != "completed" {
					t.Fatal(to.Status, to.Error)
				}
				chosen = foreground.pages.At(0)
			}
			r = waitReadLifecycle(t, a, q, r)
			if r.Status != "completed" || !r.Data.(catalogWriteResult).Opened || a.current() != foreground || foreground.current() != chosen || !shownCatalog(a).Open || len(presentationFacts(r, "repository.activated")) != 0 || len(presentationFacts(r, "panel.closed")) != 0 {
				t.Fatal("late write-open stole later navigation", r.Status, r.Error)
			}
		})
	}
}

func TestCatalogWritePublicMultipleSourceSessionsKeepIndependentPages(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	location := filepath.Join(t.TempDir(), "owned-secondary-worktree")
	if out, err := exec.Command("/usr/bin/git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", location, "HEAD").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	prepared, err := historyread.Discover(context.Background(), location, p.repo.Identity())
	if err != nil {
		t.Fatal(err)
	}
	secondary := newRepositorySession(prepared)
	secondPage := secondary.current()
	secondPage.timeline = secondPage.timeline.WithDraft(secondPage.timeline.Draft().WithText("background unsent raw"))
	a.sessions.Append(secondary)
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	data := r.Data.(catalogWriteResult)
	if r.Status != "completed" || data.ReloadTotal != 2 || data.Reloaded != 2 || a.current() != s || s.current() != p || a.sessions.At(1) != secondary || secondary.current() != secondPage || secondPage.repo.Path != prepared.Repo.Path || secondPage.timeline.Draft().Text() != "background unsent raw" || len(presentationFacts(r, "repository.reloaded")) != 2 {
		t.Fatal("source reload replaced or skipped independent session targets", r.Status, r.Error, data)
	}
}

func TestCatalogWriteFormMetadataDirectionAndGitUseSameFormalIntent(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	name, group, favorite := "Applied form name", "Applied form group", true
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error {
		_, err := c.Manage(ref.SourceID, &name, &group, &favorite, "", nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	openTestPanel(t, a, "commands.open", cmdexec.Args{Target: "catalog.edit"})
	spec, _ := findCommand("catalog.edit")
	values := a.commands.panel.Values()
	if values["direction"] != "" || values["python"] != "" || values["git"] != "" || values["name"] != name || values["group"] != group || values["favorite"] != "true" {
		t.Fatal("form inherited unrelated defaults", values)
	}
	values["group"] = ""
	a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), values)
	raw := a.panelCommandArguments(spec.UICommandSpec)
	args, err := parseCommandArguments(spec, raw)
	if err != nil || args.Direction != "" || !args.Present["group"] || args.Group != "" || args.Present["git"] || args.Present["python"] || args.Favorite == nil || !*args.Favorite {
		t.Fatal("form did not submit displayed metadata", err, string(raw))
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.edit", string(raw)))
	entry := a.catalog.Store().Snapshot().Entries[ref.EntryID]
	if r.Status != "completed" || len(r.Tasks) != 0 || entry.Group != "" || entry.Name != name || !entry.Favorite || a.current().current() != p {
		t.Fatal("form metadata did not use offline formal save", r.Status, r.Error)
	}
	values["direction"] = "down"
	a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), values)
	raw = a.panelCommandArguments(spec.UICommandSpec)
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"name", "group", "favorite", "git", "python"} {
		if _, ok := fields[field]; ok {
			t.Fatal("sort form submitted dormant property", field)
		}
	}
	if _, err := parseCommandArguments(spec, raw); err != nil {
		t.Fatal("sort form invalid", err)
	}
	values["direction"], values["git"] = "", "/missing/form-owned-git"
	a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), values)
	q := fileSelectionQueue(a)
	r = waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("catalog.edit", string(a.panelCommandArguments(spec.UICommandSpec)))))
	if r.Status != "failed" || len(presentationFacts(r, "repository.validated")) != 0 || len(r.Tasks) != 1 || a.current().current() != p {
		t.Fatal("form program edit bypassed formal validation", r.Status, r.Error)
	}
}

func TestCatalogWritePublicReloadIgnoresHistoricalUnownedSlotFailures(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	p.treeJob.Err = "historical tree failure"
	p.searchJob.Err = "historical unused search context failure"
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	if r.Status != "completed" || r.Data.(catalogWriteResult).Reloaded != 1 || len(presentationFacts(r, "repository.reloaded")) != 1 {
		t.Fatal("actual completed reload was confused with historical slot failure", r.Status, r.Error, r.Data)
	}
}

func TestCatalogWriteNativeSubmitOwnsNormalizedLocalDraft(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	openCatalogWindow(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": "new"})
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "path": p.repo.Path})
	if shownCatalog(a).Drafts["new"].Adapter != "ssh-native" {
		t.Fatal("fixture missed inactive local draft adapter")
	}
	q := fileSelectionQueue(a)
	tt := ui.NewTester(a.catalogView, 1100, 800)
	if err := tt.Click(a.tr("添加并打开")); err != nil {
		t.Fatal(err)
	}
	id := waitingRequest(a)
	r, ok := a.UICommandResult(id)
	if !ok {
		t.Fatal("control did not admit actual formal command")
	}
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || shownCatalog(a).Drafts["new"] != nil || shownCatalog(a).Selected != ref.SourceID || shownCatalog(a).Open || len(presentationFacts(r, "catalog.panel.changed")) != 1 || len(presentationFacts(r, "panel.closed")) != 1 || a.current().repo.Identity() != p.repo.Identity() {
		t.Fatal("native submit did not own normalized local draft/attached close", r.Status, r.Error)
	}
}

// Core publication evidence only; public validation/open/reload behavior is
// verified separately through ExecuteUICommand.
func publishCatalogWriteCore(t *testing.T, a *App, v *readLifecycleIntent) (*cmdexec.Execution, error) {
	t.Helper()
	e, err := a.newReadLifecycleExecution(cmdexec.Result{Version: UICommandSchema, RequestID: newCommandRequestID(), CommandID: v.id}, v)
	if err != nil {
		t.Fatal(err)
	}
	prior := a.commands.active
	a.commands.active = e
	defer func() { a.commands.active = prior }()
	err = a.publishCatalogWrite(e)
	e.Kernel.FinishBody(err)
	return e, err
}

func TestCatalogWriteCoreMetadataPersistsRealFieldsAndPreservesForeignRawDraft(t *testing.T) {
	a, s, _, ref := catalogClosureFixture(t)
	openCatalogWindow(t, a)
	d := a.catalog.Fresh(ref.SourceID)
	d.Name = "keep unsubmitted name"
	setCatalog(a, func(v *catalog.SavedWindow) { v.Selected, v.Drafts[ref.SourceID] = ref.SourceID, &d })
	before := a.catalog.Store().Snapshot()
	v, err := a.resolveCatalogWrite("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Group: "New saved group", Present: map[string]bool{"repository": true, "group": true}})
	if err != nil {
		t.Fatal(err)
	}
	plan := v.catalogWrite
	e, err := publishCatalogWriteCore(t, a, v)
	if err != nil {
		t.Fatal(err)
	}
	after := a.catalog.Store().Snapshot()
	snapshot := e.Kernel.Snapshot()
	if snapshot.Status != "completed" || after.Revision != before.Revision+1 || after.Entries[ref.EntryID].Group != "New saved group" || after.Entries[ref.EntryID].Name != before.Entries[ref.EntryID].Name || s != a.current() || shownCatalog(a).Drafts[ref.SourceID].Name != "keep unsubmitted name" || len(snapshot.Receipts) != 1 || snapshot.Receipts[0].Effects[0].Kind != "catalog.entry.configured" || feature.CatalogFact.In(snapshot.Receipts[0].Effects[0].After).EntryGroup != "New saved group" {
		t.Fatal("metadata core invented success or discarded omitted/raw fields")
	}
	if v.catalogWrite != nil || plan.saving != nil || plan.validationBinding != nil {
		t.Fatal("terminal core retained writable source authority")
	}
}

func TestCatalogWriteCoreCatalogSaveFailureKeepsAllBusinessState(t *testing.T) {
	a, s, p, ref := catalogClosureFixture(t)
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	name := repoName(s)
	v, err := a.resolveCatalogWrite("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Name: "Must not publish", Present: map[string]bool{"repository": true, "name": true}})
	if err != nil {
		t.Fatal(err)
	}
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
	e, err := publishCatalogWriteCore(t, a, v)
	if err == nil || e.Kernel.Result.Status != "failed" || e.Kernel.Result.Error.Code != "catalog_save_failed" || len(e.Kernel.Result.Receipts) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.current() != s || s.current() != p || repoName(s) != name {
		t.Fatal("failed metadata save changed the owner or fabricated a fact")
	}
}

func TestCatalogWriteObservedAliasPlanPreservesManagedChoicesAndOmittedMetadata(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	before := a.catalog.Store().Snapshot()
	name, group, favorite := "Managed name", "Managed group", true
	chosen := ""
	if err := a.catalog.Store().Update(before.Revision, nil, func(c *repocatalog.Catalog) error {
		chosen = c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/usr/bin/git"})
		_, err := c.Manage(ref.SourceID, &name, &group, &favorite, chosen, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "unobserved-alias")
	if err := os.Symlink(p.repo.Path, alias); err != nil {
		t.Fatal(err)
	}
	before = a.catalog.Store().Snapshot()
	v, err := a.resolveCatalogWrite("catalog.add", cmdexec.Args{Kind: "local-git", Path: alias, Present: map[string]bool{"kind": true, "path": true}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := gitread.Open(gitread.WithBinding(context.Background(), v.catalogWrite.validationBinding), alias)
	if err != nil {
		t.Fatal(err)
	}
	saving := v.catalogWrite.saving
	if err := saving.Observed(catalogFound(r)); err != nil || cmdkernel.Key(a.catalog.Snapshot()) != cmdkernel.Key(before) {
		t.Fatal("the plan wrote the catalog", err)
	}
	saved, err := saving.Save(a.catalogHost())
	if err != nil {
		t.Fatal(err)
	}
	saved.Install(a.catalogHost())
	next, actual := a.catalog.Snapshot(), saving.Reference()
	entry := next.Entries[actual.EntryID]
	if actual != ref || entry.Name != name || entry.Group != group || !entry.Favorite || entry.Sources[ref.SourceID].ExecutionID != chosen || next.Executions[repocatalog.LocalDefaultExecution] != before.Executions[repocatalog.LocalDefaultExecution] {
		t.Fatal("observed alias plan overwrote valid managed/default state")
	}
}

func TestCatalogWriteCoreRejectsUnverifiedOrWrongTarget(t *testing.T) {
	t.Run("unverified", func(t *testing.T) {
		a, p, _, _ := catalogActivationFixture(t)
		before := cmdkernel.Key(a.catalog.Store().Snapshot())
		v, err := a.resolveCatalogWrite("catalog.add", cmdexec.Args{Kind: "local-git", Path: p.repo.Path, Present: map[string]bool{"kind": true, "path": true}})
		if err != nil {
			t.Fatal(err)
		}
		e, err := publishCatalogWriteCore(t, a, v)
		if err == nil || len(e.Kernel.Result.Receipts) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before {
			t.Fatal("existing UI/source observation substituted for this execution's validation")
		}
	})
}

func TestCatalogWritePreparationCannotAdoptUnsubmittedMetadataDraft(t *testing.T) {
	a, _, _, ref := catalogClosureFixture(t)
	openCatalogWindow(t, a)
	d := a.catalog.Fresh(ref.SourceID)
	d.Name = "unsubmitted different name"
	setCatalog(a, func(v *catalog.SavedWindow) { v.Selected, v.Drafts[ref.SourceID] = ref.SourceID, &d })
	v, err := a.resolveCatalogWrite("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Group: "", Present: map[string]bool{"repository": true, "group": true}})
	if err != nil {
		t.Fatal(err)
	}
	if !v.catalogWrite.saving.FromWindow() || shownCatalog(a).Drafts[ref.SourceID].Name != "unsubmitted different name" {
		t.Fatal("external metadata save adopted hidden/unsubmitted draft")
	}
}

func TestCatalogWritePreparationFreezesParametersAndRetainsRunningUndo(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	s := a.current()
	undoCanceled := 0
	s.undoRun.busy = true
	s.undoRun.cancel = func() { undoCanceled++ }
	args := cmdexec.Args{Repository: ref.SourceID, Git: "git", Present: map[string]bool{"repository": true, "git": true}}
	if _, err := a.resolveCatalogWrite("catalog.edit", args); err == nil || undoCanceled != 0 || !s.undoRun.busy || s.current() != p {
		t.Fatal("preparation interrupted Undo or lost target")
	}
	s.undoRun.busy = false
	favorite := true
	args.Favorite = &favorite
	args.Present["favorite"] = true
	v, err := a.resolveCatalogWrite("catalog.edit", args)
	if err != nil {
		t.Fatal(err)
	}
	delete(args.Present, "git")
	favorite = false
	if v.catalogWrite.saving.Executor().Executable != "" || v.catalogWrite.validationBinding == nil || v.binding != nil || len(v.catalogWrite.reloads) != 1 || v.catalogWrite.reloads[0].owner != s || v.catalogWrite.reloads[0].page != p || a.catalog.Slot().Busy || s.workJob.Busy || p.primaryJob.Busy {
		t.Fatal("preparation borrowed parameters or executed a reload")
	}
	open := true
	adding, err := a.resolveCatalogWrite("catalog.add", cmdexec.Args{Kind: "local-git", Path: p.repo.Path, Open: &open, Present: map[string]bool{"kind": true, "path": true, "open": true}})
	if err != nil {
		t.Fatal(err)
	}
	open = false
	if !adding.catalogWrite.opens {
		t.Fatal("add preparation borrowed open intent")
	}
}
