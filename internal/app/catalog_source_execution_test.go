package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/repocatalog"
)

func TestCatalogSourcePublicProgramReloadKeepsLivePagesInverseAndOneRoot(t *testing.T) {
	a, p, ref, wait := catalogActivationFixture(t)
	s := a.current()
	readRun(t, a, wait, "favorite.set", referenceMenuInput{Kind: "commit", Target: p.CommitID(), Name: "actual inverse", Enabled: cmdexec.Bool(true)})
	other := newPage(p.repo, "retained secondary", "history")
	other.timeline, p.timeline = other.timeline.WithDraft(other.timeline.Draft().WithText("secondary raw")), p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted source input"))
	s.pages.Append(other)
	p.files = p.files.WithOptions(p.files.Options().WithFilter("keep reading filter"))
	past, future := s.undo.Entries(false), s.undo.Entries(true)
	before, visits, roots := pageSnapshot(p), cmdkernel.Key(s.navigation), a.commands.Count()
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	data := r.Data.(catalogSourceResult)
	if r.Status != "completed" || !data.Validated || !data.CatalogSaved || !data.PreviousSnapshotSaved || !data.SnapshotSaved || !data.Installed || !data.ReadingReady || !data.ReusedSession || data.Retired != 0 || a.current() != s || s.current() != p || s.pages.At(1) != other || p.timeline.Draft().Text() != before.Inputs.Text || p.files.Options().Filter() != "keep reading filter" || p.CommitID() != before.Commit || other.timeline.Draft().Text() != "secondary raw" || a.commands.Count() != roots+1 || len(presentationFacts(r, "repository.reloaded")) != 1 || len(presentationFacts(r, "repository.reconfigured")) != 0 {
		t.Fatal("formal source program reload lost actual state/progress", r.Status, r.Error, data)
	}
	if !reflect.DeepEqual(s.undo.Entries(false), past) || !reflect.DeepEqual(s.undo.Entries(true), future) || cmdkernel.Key(s.navigation) != visits {
		t.Fatal("program-only source reload replaced inverse payload or created a navigation")
	}
	for _, task := range r.Tasks {
		if task.Binding == nil || task.SourceID != ref.SourceID || task.Binding.ConfigurationID != r.Tasks[0].Binding.ConfigurationID {
			t.Fatal("source continuation changed the admitted binding or target", task.Kind)
		}
	}
	e := a.commands.Execution(r.RequestID)
	if lifecycleOf(e).catalogSource != nil || lifecycleOf(e).catalogReload != nil || lifecycleOf(e).binding != nil {
		t.Fatal("terminal source kept writable authority or task owners")
	}
	// The fixture waiter owns its original queue; use the explicit queue again.
	q = fileSelectionQueue(a)
	u := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
	if u.Status != "completed" || s.undo.Len(true) == 0 || s.current() != p {
		t.Fatal("actual inverse stopped working after source reload", u.Status, u.Error)
	}
}

func TestCatalogSourcePublicReloadKeepsConcreteSearchContextContract(t *testing.T) {
	for _, id := range []string{"catalog.edit", "repo.source.configure"} {
		t.Run(id, func(t *testing.T) {
			a, _, ref, wait := catalogActivationFixture(t)
			readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("hello")})
			p := a.current().current()
			if len(p.search.Matches()) == 0 || !p.search.Ready() {
				t.Fatal("fixture has no actual search/context")
			}
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted source reload draft"))
			q := fileSelectionQueue(a)
			roots := a.commands.Len()
			r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest(id, sourceExample{Repository: ref.SourceID, Git: "/usr/bin/git"})))
			if r.Status != "completed" || a.current().current() != p || !p.search.Ready() || p.timeline.Draft().Text() != "unsubmitted source reload draft" || a.commands.Len() != roots+1 || len(presentationFacts(r, "search.context.target.applied")) != 1 {
				t.Fatal("source reload lost original concrete context contract", r.Status, r.Error)
			}
			for _, task := range r.Tasks {
				if task.ExecutionID != r.RequestID || task.SourceID != ref.SourceID || task.Binding == nil {
					t.Fatal("source context escaped original execution/binding", task.Kind)
				}
			}
		})
	}
}

func TestCatalogSourceFormKeepsAppliedSourceAndIgnoresOtherDraftDefaults(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	p.installPageState(p.WithPath("unrelated-file.txt"))
	editSSH(a, func(f *connections.Form) {
		f.Host, f.Port, f.Git = "unsubmitted SSH host", "invalid-port", "invalid draft git"
	})
	raw := a.catalog.Fresh(ref.SourceID)
	raw.Name = "unsubmitted catalog name"
	setCatalog(a, func(v *catalog.SavedWindow) { v.Drafts = map[string]*catalog.Draft{ref.SourceID: &raw} })
	values := a.commandFormDefaults("repo.source.configure")
	if values["repository"] != ref.SourceID || values["name"] == raw.Name {
		t.Fatal("source form borrowed raw target/name")
	}
	for _, field := range []string{"kind", "path", "host", "port", "git", "python", "adapter", "connection", "execution"} {
		if values[field] != "" {
			t.Fatal("source form inherited unrelated/default-changing value", field)
		}
	}
	values["git"] = "/usr/bin/git"
	a.commandPanel.State = a.commandPanel.WithForm("repo.source.configure", values)
	d, _ := findCommand("repo.source.configure")
	args, err := parseCommandArguments(d, a.panelCommandArguments(d.UICommandSpec))
	if err != nil || !args.Present["group"] {
		t.Fatal(err)
	}
	v, err := a.sourceRequest(d.ID, args.DomainRaw)
	if err != nil || v.change.Reference() != ref || v.change.Executor().Executable != "/usr/bin/git" || v.change.Location() != p.repo.Location() {
		t.Fatal("source form did not use formal semantic preparation", err)
	}
}

func TestCatalogSourcePublicWorktreeSwitchPreservesCanonicalPageCacheAndUndo(t *testing.T) {
	a, p, ref, wait := catalogActivationFixture(t)
	s := a.current()
	readRun(t, a, wait, "favorite.set", referenceMenuInput{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("old worktree unsent input"))
	other := newPage(p.repo, "secondary reading", "history")
	s.pages.Append(other)
	past := s.undo.Entries(false)
	openCatalogWindow(t, a)
	setCatalog(a, func(v *catalog.SavedWindow) { v.Selected, v.Drafts = "", nil })
	linked := filepath.Join(t.TempDir(), "formal-source-linked")
	if out, err := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", linked, "HEAD").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	linked, _ = filepath.EvalSymlinks(linked)
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: linked})))
	data := r.Data.(catalogSourceResult)
	if r.Status != "completed" || !data.ReusedSession || !data.ReadingReady || data.Retired != 0 || a.current() != s || s.current() == p || s.repo.Path != linked || s.workPages[p.repo.Path] != p || p.timeline.Draft().Text() != "old worktree unsent input" || s.pages.Len() != 2 || s.pages.At(1) != other || !reflect.DeepEqual(s.undo.Entries(false), past) || len(presentationFacts(r, "repository.worktree.applied")) != 1 {
		t.Fatal("formal source worktree transition discarded canonical reading", r.Status, r.Error, data)
	}
	if facts := presentationFacts(r, "catalog.panel.changed"); len(facts) != 1 || shownCatalog(a).Selected != ref.SourceID {
		t.Error("the receipt does not tell that the window shows the source", len(facts), shownCatalog(a).Selected)
	}
	r = waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: p.repo.Path})))
	if r.Status != "completed" || s.current() != p || p.timeline.Draft().Text() != "old worktree unsent input" || !reflect.DeepEqual(s.undo.Entries(false), past) {
		t.Fatal("return did not reuse original cached main page", r.Status, r.Error)
	}
}

func TestCatalogSourcePublicPersistenceFailuresKeepExactCompletedPrefix(t *testing.T) {
	for _, stage := range []string{"checkpoint", "settings", "catalog", "installation"} {
		t.Run(stage, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			s, before := a.current(), cmdkernel.Key(a.catalog.Store().Snapshot())
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("retain unsaved source text"))
			q := fileSelectionQueue(a)
			path := filepath.Join(workspacePath(), "session.json")
			switch stage {
			case "settings":
				path = prefPath()
			case "catalog":
				path = filepath.Join(filepath.Dir(prefPath()), "catalog.json")
			}
			block := func() {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if stage != "installation" {
				block()
			}
			r := a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: secondSourceRepo(t)}))
			if stage == "installation" {
				e := a.commands.Execution(r.RequestID)
				observe := e.Kernel.AfterCommit
				e.Kernel.AfterCommit = func() {
					observe()
					if len(presentationFacts(executionResult(e), "catalog.source.bound")) > 0 {
						block()
						e.Kernel.AfterCommit = observe
					}
				}
			}
			r = waitReadLifecycle(t, a, q, r)
			data := r.Data.(catalogSourceResult)
			code := "workspace_save_failed"
			if stage == "settings" {
				code = "settings_save_failed"
			}
			if stage == "catalog" {
				code = "catalog_save_failed"
			}
			if r.Status != "failed" || r.Error.Code != code || !data.Validated || data.Installed || data.SnapshotSaved || data.ReadingReady || a.current() != s || s.current() != p || p.timeline.Draft().Text() != "retain unsaved source text" || len(presentationFacts(r, "repository.validated")) != 1 || len(presentationFacts(r, "repository.reconfigured")) != 0 {
				t.Fatal("source save failure hid real prefix or retired original", r.Status, r.Error, data)
			}
			saved := stage == "installation"
			if data.CatalogSaved != saved || (cmdkernel.Key(a.catalog.Store().Snapshot()) != before) != saved || (len(presentationFacts(r, "catalog.source.bound")) == 1) != saved || data.PreviousSnapshotSaved != (stage != "checkpoint") {
				t.Fatal("durable prefix does not match the actual saved state", data)
			}
		})
	}
}

func TestCatalogSourcePublicLateValidationCannotReplaceOrCancelNewTargets(t *testing.T) {
	for _, change := range []string{"cancel", "close", "selection", "page-replacement", "catalog", "navigation-aba"} {
		t.Run(change, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			before := cmdkernel.Key(a.catalog.Store().Snapshot())
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: secondSourceRepo(t)}))
			var late func()
			select {
			case late = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("missing source validation")
			}
			s := a.current()
			switch change {
			case "cancel":
				a.catalog.Slot().Stop()
			case "close":
				if x := a.ExecuteUICommand(a.pageCommandRequest("repo.close", `{}`)); x.Status != "completed" {
					t.Fatal(x.Status, x.Error)
				}
			case "selection":
				p.timeline = p.timeline.Adding("another")
				p.timeline = p.timeline.Removing("another")
			case "page-replacement":
				replacement := newPage(p.repo, "same ID replacement", "history")
				replacement.installPageState(replacement.WithID(p.ID()))
				s.pages.Replace(0, replacement)
			case "catalog":
				c := a.catalog.Store().Snapshot()
				if err := a.catalog.Store().Update(c.Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
					t.Fatal(err)
				}
				before = cmdkernel.Key(a.catalog.Store().Snapshot())
			case "navigation-aba":
				other := newPage(p.repo, "later navigation", "history")
				s.pages.Append(other)
				if x := a.ExecuteUICommand(a.pageExportRequest("page.activate", cmdexec.Address{Page: other.ID()})); x.Status != "completed" {
					t.Fatal(x.Status, x.Error)
				}
				if x := a.ExecuteUICommand(a.pageExportRequest("page.activate", cmdexec.Address{Page: p.ID()})); x.Status != "completed" {
					t.Fatal(x.Status, x.Error)
				}
			}
			late()
			r, _ = a.UICommandResult(r.RequestID)
			r = waitReadLifecycle(t, a, q, r)
			if r.Status == "completed" || len(r.Receipts) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || (change != "close" && a.current() != s) {
				t.Fatal("late validation published into a replaced source scope", r.Status, r.Error)
			}
		})
	}
}

func TestCatalogSourcePublicClosedChoiceDoesNotOpenAndMissingContractFails(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: secondSourceRepo(t)})))
	data := r.Data.(catalogSourceResult)
	if r.Status != "completed" || !data.CatalogSaved || data.Installed || data.PreviousSnapshotSaved || a.sessions.Len() != 0 || len(presentationFacts(r, "repository.reconfigured")) != 0 {
		t.Fatal("closed source choice opened a session", r.Status, r.Error, data)
	}
	if err := a.applyReadLifecycle(cmdexec.New(cmdexec.Result{}, nil, &readLifecycleIntent{id: "repo.source.configure"})); err == nil {
		t.Fatal("missing source contract accepted")
	}

}

func TestCatalogSourcePublicSavedChoiceFailureRestoresDescriptorsWithoutReplayAndRetries(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("saved original source raw input"))
	original, target := a.current(), secondSourceRepo(t)
	target, _ = filepath.EvalSymlinks(target)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: target}))
	e := a.commands.Execution(r.RequestID)
	observe := e.Kernel.AfterCommit
	path := filepath.Join(workspacePath(), "session.json")
	var previous []byte
	e.Kernel.AfterCommit = func() {
		observe()
		if len(presentationFacts(executionResult(e), "catalog.source.bound")) > 0 {
			var err error
			previous, err = os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err = os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
			e.Kernel.AfterCommit = observe
		}
	}
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "failed" || !r.Data.(catalogSourceResult).CatalogSaved || a.current() != original {
		t.Fatal("missing durable-only source prefix", r.Status, r.Error)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, previous, 0600); err != nil {
		t.Fatal(err)
	}
	// The crash scene is exactly the last good old workspace plus the already
	// applied catalog choice. Loading installs descriptors, never the source job.
	a.catalog.Store().Close()
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.catalogPrepareRestore()
	b.restorePanels()
	if b.commands.Count() != 0 || b.catalog.Slot().Busy || b.openJob.Busy || len(b.prefs.OpenSessions) != 1 || b.prefs.OpenSessions[0].Path != target {
		t.Fatal("restart replayed source work or ignored applied default", b.commands.Count(), b.catalog.Slot().Busy, b.openJob.Busy, len(b.prefs.OpenSessions), b.prefs.ActiveRepo, target)
	}
	old, ok := b.catalogReading(ref)
	if !ok || old.Pages[0].Inputs.Text != "saved original source raw input" {
		t.Fatal("restart lost previous source reading")
	}
	b.catalog.Store().Close()
	b.resume.store.Close()
	// Reopen the stores for the original in-memory scene, retaining its exact
	// live owners. An explicit retry installs the applied choice without a fake
	// second catalog-save fact.
	catalogLoadForTest(t, a)
	r = waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Path: target})))
	data := r.Data.(catalogSourceResult)
	if r.Status != "completed" || data.CatalogSaved || !data.Installed || !data.ReadingReady || len(presentationFacts(r, "catalog.source.bound")) != 0 || a.current() == original || a.current().repo.Path != target {
		t.Fatal("explicit retry repeated save or failed actual installation", r.Status, r.Error, data)
	}
}

func TestCatalogSourcePublicInstalledReadingFailureAndCancellationKeepInstalledPrefix(t *testing.T) {
	for _, mode := range []string{"fail", "cancel", "late-selection"} {
		t.Run(mode, func(t *testing.T) {
			a, p, ref, _ := catalogActivationFixture(t)
			s := a.current()
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep raw source reload text"))
			dir := t.TempDir()
			program, control := filepath.Join(dir, "git"), filepath.Join(dir, "mode")
			if err := os.WriteFile(program, []byte("#!/bin/sh\ncase \"$(cat \"$(dirname \"$0\")/mode\")\" in\nfail) printf 'owned source body failure\\n' >&2;exit 7;;\nesac\nexec /usr/bin/git \"$@\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(control, []byte("normal"), 0600); err != nil {
				t.Fatal(err)
			}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Git: program}))
			validation := receiveProfileCallback(t, q)
			if mode == "fail" {
				if err := os.WriteFile(control, []byte("fail"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			validation()
			if a.current() != s || !s.current().primaryJob.Busy {
				t.Fatal("source did not install required reading")
			}
			switch mode {
			case "cancel":
				x := a.ExecuteUICommand(a.pageExportRequest("task.cancel", a.cancelArguments(commandJobRef{job: &p.primaryJob, owner: s, page: p, name: "history"})))
				if x.Status != "completed" {
					t.Fatal(x.Status, x.Error)
				}
			case "late-selection":
				p.timeline = p.timeline.Adding("another")
				p.timeline = p.timeline.Removing("another")
			}
			r, _ = a.UICommandResult(r.RequestID)
			r = waitReadLifecycle(t, a, q, r)
			data := r.Data.(catalogSourceResult)
			if r.Status == "completed" || !data.CatalogSaved || !data.Installed || !data.SnapshotSaved || data.ReadingReady || a.current() != s || s.current() != p || p.timeline.Draft().Text() != "keep raw source reload text" || len(presentationFacts(r, "repository.reloaded")) != 1 {
				t.Fatal("reading failure discarded or overstated installed prefix", r.Status, r.Error, data)
			}
		})
	}
}
