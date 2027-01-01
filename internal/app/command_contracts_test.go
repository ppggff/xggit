package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/versions"
)

func TestRegisteredContractsRejectMissingLifecycleAndUnknownFamilyIDs(t *testing.T) {
	for _, change := range []func(*commandDefinition){
		func(d *commandDefinition) { d.contract = commandContract{} },
		func(d *commandDefinition) {
			d.contract.publications = d.contract.publications.Snapshot().Bind("other.id", nil).Freeze()
		},
		func(d *commandDefinition) { d.contract.availability = "missing" },
		func(d *commandDefinition) { d.contract.state = "missing" },
		func(d *commandDefinition) { d.contract.result = "missing" },
		func(d *commandDefinition) { d.contract.result = feature.ResultObservation },
		func(d *commandDefinition) { d.handler = feature.HandlerFor("ui.state"); d.ID = "ui.state" },
	} {
		d := registryTestDefinition()
		change(&d)
		if _, err := registerCommands([]commandDefinition{d}); err == nil {
			t.Fatal("missing or wrong lifecycle contract was registered", d.ID)
		}
	}
	for _, id := range []string{"content.missing", "commands.definition.missing", "history.missing", "unknown.query"} {
		source := "history.select"
		if strings.HasPrefix(id, "content.") {
			source = "content.find"
		} else if strings.HasPrefix(id, "commands.definition.") {
			source = "commands.definition.new"
		} else if id == "unknown.query" {
			source = "ui.state"
		}
		d, _ := findCommand(source)
		d.ID = id
		if _, err := registerCommands([]commandDefinition{d}); err == nil || !strings.Contains(err.Error(), "does not implement ID") {
			t.Fatal("metadata-only ID entered a family dispatcher", id, err)
		}
	}
}
func TestRegistrationRejectsAGroupMemberWithoutAnInverse(t *testing.T) {
	defer func() {
		if got := recover(); got != "inconsistent composition declaration: invalid.group" {
			t.Fatalf("unexpected registration result %v", got)
		}
	}()
	featureCommand{Definition: feature.Definition{ID: "invalid.group", Sequence: feature.Grouped}}.command()
}

func TestRegisteredContractQueryIsDetachedAndFieldPathsAreReal(t *testing.T) {
	a, _, _ := operationFixture(t)
	original := a.UICommands()
	for i := range original {
		c := &original[i].Definition.Contract
		if c.Availability == "" || c.State.ID == "" || c.Result.ID == "" {
			t.Fatal("incomplete published contract", original[i].ID)
		}
		for _, path := range c.State.Fields {
			if !feature.StateFieldExists(reflect.TypeFor[UIStateSnapshot](), strings.Split(path, ".")) {
				t.Fatal(path)
			}
		}
		if len(c.Ancillary) > 0 {
			c.Ancillary[0].Owners[0] = "mutated"
			c.Ancillary[0].Fields[0] = "mutated"
		}
		c.State.Owners[0] = "mutated"
		c.State.Fields[0] = "mutated"
		if len(c.Result.Effects) > 0 {
			c.Result.Effects[0] = "mutated"
		}
		if len(c.Result.TaskPolicies) > 0 {
			c.Result.TaskPolicies[0] = "mutated"
		}
	}
	for _, spec := range a.UICommands() {
		c := spec.Definition.Contract
		if len(c.Ancillary) > 0 && (c.Ancillary[0].Owners[0] == "mutated" || c.Ancillary[0].Fields[0] == "mutated") {
			t.Fatal("projection lends ancillary contract", spec.ID)
		}
		if c.State.Owners[0] == "mutated" || c.State.Fields[0] == "mutated" || len(c.Result.Effects) > 0 && c.Result.Effects[0] == "mutated" || len(c.Result.TaskPolicies) > 0 && c.Result.TaskPolicies[0] == "mutated" {
			t.Fatal("projection lends registry containers", spec.ID)
		}
	}
}
func TestRegisteredActualEffectAndTaskContractPrecedeStateReplacement(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("First|Second"), Kind: "message", Regexp: cmdexec.Bool(true)})
	before, roots := p.CommitID(), a.commands.Len()
	// Deliberately misbind a real registered action in this test only. The
	// production registry is restored before cleanup and no parallel test uses it.
	i := builtinCommandRegistry.byID["search.navigate"]
	saved := builtinCommandRegistry.definitions[i]
	defer func() { builtinCommandRegistry.definitions[i] = saved }()
	builtinCommandRegistry.definitions[i].contract.result = feature.ResultReader
	result := wait(a.ExecuteUICommand(a.pageCommandRequest("search.navigate", `{"direction":"next"}`)))
	if result.Status != "failed" || p.CommitID() != before || len(result.Receipts) != 0 || a.commands.Len() != roots+1 {
		t.Fatal("undeclared effect mutated actual selection", result.Status, result.Error)
	}
	// A policy mismatch is rejected before stopping or replacing an existing job.
	d, _ := findCommand("history.search")
	contract := d.contract.info().Result
	contract.TaskPolicies = []string{}
	e := testUICommandExecution(t, "history.search")
	e = cmdexec.New(e.Result, e.Kernel, &readLifecycleIntent{})
	e.Kernel.EffectContract = &contract
	canceled := false
	j := cmdexec.Slot{Busy: true, Seq: 47, Cancel: func() { canceled = true }}
	a.runTask(e, nil, &j, "", "load-history", taskResources{}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) { t.Fatal("undeclared work started"); return nil, nil })
	if canceled || !j.Busy || j.Seq != 47 || e.Kernel.Result.Error == nil || e.Kernel.Pending != 0 {
		t.Fatal("missing task contract replaced existing job")
	}
}

func TestAllToolbarOpenersKeepRegisteredFactsAndDiskStateTogether(t *testing.T) {
	for _, id := range settings.OpenerIDs() {
		t.Run(id, func(t *testing.T) {
			a, _, q := diagnosticLifetimeFixture(t)
			catalogLoadForTest(t, a)
			closed := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("diagnostics.close", `{}`)))
			if closed.Status != "completed" {
				t.Fatal("fixture close", closed.Status, closed.Error)
			}
			roots := a.commands.Len()
			r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
			if r.Status != "completed" || len(presentationFacts(r, "titlebar.usage.saved")) != 1 || a.prefs.ToolbarUsage[id].Count != 1 || a.commands.Len() != roots+1 {
				t.Fatal("opener lost original actual use", id, r.Status, r.Error)
			}
			data, err := os.ReadFile(prefPath())
			var disk prefs
			if err != nil || json.Unmarshal(data, &disk) != nil || !reflect.DeepEqual(disk.ToolbarUsage, a.prefs.ToolbarUsage) {
				t.Fatal("opener split disk and memory", id, err)
			}
			for _, receipt := range r.Receipts {
				if receipt.ExecutionID != r.RequestID {
					t.Fatal("opener companion changed root")
				}
			}
		})
	}
}
func TestMissingCompanionEffectFailsBeforeExternalPreferenceWrite(t *testing.T) {
	a, _, _ := operationFixture(t)
	catalogLoadForTest(t, a)
	a.save()
	before, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	index := builtinCommandRegistry.byID["catalog.open"]
	slot := &builtinCommandRegistry.definitions[index].contract.publications
	original := *slot
	defer func() { *slot = original }()
	grants := slices.DeleteFunc(original.Snapshot().Related(), func(v cmdkernel.Related) bool { return v.Source == "toolbar" })
	*slot = original.Snapshot().Bind("catalog.open", grants).Freeze()
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.open", `{}`))
	after, err := os.ReadFile(prefPath())
	if r.Status != "failed" || r.Error == nil || r.Error.Code != "missing_effect_contract" || len(presentationFacts(r, "panel.opened")) != 1 || len(presentationFacts(r, "titlebar.usage.saved")) != 0 || len(a.prefs.ToolbarUsage) != 0 || err != nil || !bytes.Equal(before, after) {
		t.Fatal("undeclared companion wrote disk or lost actual primary prefix", r.Status, r.Error, err)
	}
}
func TestVersionFileDeclarationsNameTheirActualSavedState(t *testing.T) {
	count := 0
	for _, d := range commandDefinitions() {
		if strings.HasPrefix(d.ID, "navigation.files.") {
			count++
			info := commandDefinitionInfo(d).Contract
			if info.State.ID != string(versions.StateID) || !slices.Contains(info.State.Fields, "versionFiles") {
				t.Fatal("version-file contract describes unrelated navigator", d.ID, info.State)
			}
		}
	}
	if count != 8 {
		t.Fatal("version-file declaration audit needs update", count)
	}
}

// Protect the distinctions that a coarse family name cannot capture.
// The associated save/restore tests exercise the actual adapters.
func TestCommandStateOwnersMatchLifecycle(t *testing.T) {
	for _, tc := range []struct{ id, owner, field string }{
		{"activity.panel", "workspace,current-run", "activity.open"},
		{"activity.configure", "application-settings", "activity.animationEnabled"},
		{"commands.sequence.cancel", "current-run,workspace", "commandSequences.runs"},
		{"automation.report", "current-run", "automation.reportVisible"},
		{"editor.configure", "application-settings,page", "repositories.pages.effectiveOptions"},
		{"sidebar.configure", "page", "repositories.pages.sidebar"},
		{"commands.form", "workspace,current-run", "commandForm"},
	} {
		d, ok := findCommand(tc.id)
		if !ok {
			t.Fatal(tc.id)
		}
		v := d.contract.info().State
		if !slices.Equal(v.Owners, strings.Split(tc.owner, ",")) || !slices.Contains(v.Fields, tc.field) {
			t.Fatal(tc.id, v)
		}
	}
}

func TestEveryCommandUsesExactResultsAndIsolatedTaskPolicies(t *testing.T) {
	commands := commandDefinitions()
	all := map[string]bool{}
	for _, d := range commands {
		for _, kind := range d.contract.info().Result.Effects {
			all[kind] = true
		}
	}
	for _, d := range commands {
		c := d.contract.info().Result
		query := commandBinding(d.handler).Query
		if query && (len(c.Effects)+len(c.Related())+len(c.TaskPolicies) != 0) {
			t.Fatal(d.ID, "query owns work")
		}
		for _, fake := range []string{"page.audit.notRegistered", "history.audit.notRegistered", "audit.unknown", "repository.*", "log.file.*"} {
			if c.Allows(d.ID, "", fake, true) {
				t.Fatal(d.ID, fake)
			}
		}
		for kind := range all {
			declared := slices.Contains(c.Effects, kind)
			if c.Allows(d.ID, "", kind, true) != declared || c.Allows("not.this.command", "", kind, true) {
				t.Fatal(d.ID, kind)
			}
		}
		for _, r := range c.Related() {
			if c.Allows(d.ID, "other", r.Effect, true) || !c.Allows(d.ID, r.Source, r.Effect, true) || c.Allows(d.ID, r.Source, r.Effect, false) == r.AfterCommit {
				t.Fatal(d.ID, "unscoped consequence", r)
			}
		}
	}
	check := func(id string, read, transaction, window bool, blocked ...string) {
		t.Helper()
		d, ok := findCommand(id)
		if !ok {
			t.Fatal(id)
		}
		c := d.contract.info().Result
		if c.AllowsTask(cmdkernel.DiscardCanceledRead) != read || c.AllowsTask(cmdkernel.SettleCanceledTransaction) != transaction || d.async != window {
			t.Fatal(id, c.TaskPolicies, d.async)
		}
		for _, kind := range blocked {
			if c.Allows(id, "", kind, true) {
				t.Fatal(id, kind)
			}
		}
	}
	for _, id := range []string{"history.select", "clipboard.copy", "message.open", "comparison.inspect", "sidebar.navigate", "tree.expand"} {
		check(id, true, false, false, "repository.closed", "page.closed", "log.file.removed")
	}
	check("file.history", true, false, true, "page.closed", "repository.closed", "panel.closed", "history.selection.applied")
	check("todo.open", false, false, true, "page.body.ready", "page.closed")
	check("updates.check", true, false, true, "update.transaction.started")
	check("updates.install", false, true, true, "update.checked")
	check("app.restart", false, true, true, "update.transaction.started")
	check("activity.panel", false, false, false, "titlebar.settings.saved", "panel.closed")
	check("activity.configure", false, false, false, "panel.changed")
	check("diagnostics.copy", false, false, false, "log.file.removed")
}

// A missing grant must stop irreversible work, including later publications
// in a single atomic save. These deliberately incomplete contracts live for
// the duration of one synchronous request only.
func withoutCommandEffect(t *testing.T, a *App, id, args, kind string) cmdexec.Result {
	t.Helper()
	slot := &builtinCommandRegistry.definitions[builtinCommandRegistry.byID[id]].contract.publications
	saved := *slot
	defer func() { *slot = saved }()
	c := saved.Snapshot()
	if !slices.Contains(c.Effects, kind) {
		t.Fatal("bad omission fixture", id, kind)
	}
	c.Effects = slices.DeleteFunc(c.Effects, func(k string) bool { return k == kind })
	*slot = c.Freeze()
	return a.ExecuteUICommand(a.pageCommandRequest(id, args))
}

func TestExternalStagesRequireAllPlannedEffectsBeforeWriting(t *testing.T) {
	check := func(t *testing.T, a *App, path, id, args, kind string) {
		t.Helper()
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		r := withoutCommandEffect(t, a, id, args, kind)
		after, err := os.ReadFile(path)
		if err != nil || r.Status != "failed" || r.Error == nil || len(r.Receipts) != 0 || !bytes.Equal(before, after) {
			t.Errorf("%s missing %s changed disk=%t, status=%s receipts=%d error=%v read=%v", id, kind, !bytes.Equal(before, after), r.Status, len(r.Receipts), r.Error, err)
		}
	}
	t.Run("titlebar", func(t *testing.T) {
		a, _, _ := operationFixture(t)
		a.save()
		before := a.UIState().Activity.AnimationEnabled
		args, _ := json.Marshal(map[string]bool{"enabled": !before})
		check(t, a, prefPath(), "activity.configure", string(args), "titlebar.settings.saved")
		if a.UIState().Activity.AnimationEnabled != before {
			t.Fatal("motion installed")
		}
	})
	t.Run("focus", func(t *testing.T) {
		a, _, _, _ := keyboardFixture(t)
		a.prefs.SidebarHidden = true
		a.save()
		check(t, a, prefPath(), "ui.focus", `{"target":"sidebar"}`, "focus.requested")
		if !a.prefs.SidebarHidden || a.keyboard.Waiting().Target != "" {
			t.Fatal("unacknowledged keyboard transfer")
		}
	})
	t.Run("theme", func(t *testing.T) {
		a, _, _ := operationFixture(t)
		installSettingsViewFixture(a)
		themeRun(t, a, "theme.editor", cmdexec.Empty{})
		themeRun(t, a, "theme.duplicate", themeExample{Target: "ocean"})
		a.save()
		before := cmdkernel.Key(a.prefs)
		check(t, a, prefPath(), "theme.save", `{}`, "theme.state.applied")
		if !a.themes.State.Open() || before != cmdkernel.Key(a.prefs) {
			t.Fatal("unacknowledged theme installed")
		}
	})
	t.Run("editor", func(t *testing.T) {
		a, _, _ := operationFixture(t)
		a.save()
		before := a.prefs.Wrap
		args, _ := json.Marshal(map[string]any{"scope": "defaults", "wrap": !before})
		check(t, a, prefPath(), "editor.configure", string(args), "reading.presentation.applied")
		if a.prefs.Wrap != before {
			t.Fatal("editor defaults installed")
		}
	})
	t.Run("catalog", func(t *testing.T) {
		a, _, source := draftCatalogFixture(t)
		ensureUndoStorage(t, a)
		openCatalogWindow(t, a)
		path := filepath.Join(filepath.Dir(prefPath()), "catalog.json")
		identity := a.catalogToken()
		before := a.current()
		args, _ := json.Marshal(map[string]string{"repository": source, "name": "other name"})
		check(t, a, path, "catalog.edit", string(args), "catalog.entry.configured")
		args, _ = json.Marshal(map[string]string{"repository": source})
		check(t, a, path, "catalog.remove", string(args), "catalog.archived")
		check(t, a, path, "catalog.open", `{"visible":false}`, "panel.closed")
		if identity != a.catalogToken() || a.current() != before || !shownCatalog(a).Open {
			t.Fatal("changed catalog, session or window")
		}
	})
	t.Run("discussion", func(t *testing.T) {
		a, p, _ := collaborationFixture(t)
		revision := a.collaboration.store.Snapshot().Revision
		args, _ := json.Marshal(map[string]string{"repository": a.repositoryCommandKey(a.current()), "page": p.ID(), "title": "never written", "requestId": "missing-effect"})
		r := withoutCommandEffect(t, a, "todo.create", string(args), "collaboration.applied")
		if r.Status != "failed" || len(r.Receipts) != 0 || a.collaboration.store.Snapshot().Revision != revision {
			t.Fatal("unexpected submission", r.Status, r.Error)
		}
	})
	for _, kind := range []string{"catalog.sorted", "catalog.panel.changed"} {
		t.Run(kind, func(t *testing.T) {
			a, _, _ := draftCatalogFixture(t)
			openCatalogWindow(t, a)
			before := a.catalogToken()
			check(t, a, filepath.Join(filepath.Dir(prefPath()), "catalog.json"), "catalog.filter", `{"query":"filter value","sort":"name"}`, kind)
			if a.catalogToken() != before {
				t.Fatal("catalog installed")
			}
		})
	}
	for _, kind := range []string{"app.restart.quit.requested", "app.restart.process.created"} {
		t.Run(kind, func(t *testing.T) {
			a, runtime, service, _, _ := restartCommandFixture(t)
			check(t, a, filepath.Join(workspacePath(), "session.json"), "app.restart", `{}`, kind)
			if runtime.callback != nil || runtime.requests != 0 || service.calls != 0 || a.restarts.Pending() {
				t.Fatal("restart reached runtime")
			}
		})
	}
}
