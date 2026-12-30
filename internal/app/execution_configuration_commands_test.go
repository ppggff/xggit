package app

import (
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/repocatalog"
)

func TestExecutionConfigurationActualFactsAndDetachedProjection(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	value := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(value)}))
	if r.Status != "accepted" || r.Target == nil || connections.ProgramFact.In(*r.Target) == nil || r.Target.Owner != (cmdkernel.Owner{}) {
		t.Fatal("missing application target", r.Status)
	}
	r = wait(r.RequestID)
	if r.Status != "completed" || len(presentationFacts(r, "git.probed")) != 1 || len(presentationFacts(r, "git.configured")) != 1 || a.prefs.GitExecutable != value {
		t.Fatal("configuration lacks actual probe and saved prefix", r.Status)
	}
	f := connections.ProgramFact.In(presentationFacts(r, "git.configured")[0].After)
	if f.Configured != value || f.Path != value || f.Version == "" || f.AppliedKey == "" {
		t.Fatal("wrong configuration fact", f)
	}
	projection := a.connections.Program(a.prefs.GitExecutable)
	projection.Probe.Version = "external mutation"
	if gitProgram(a).Probe.Version == projection.Probe.Version {
		t.Fatal("probe pointer leaked into UI")
	}
	f.Configured = "external mutation"
	again, _ := a.UICommandResult(r.RequestID)
	if connections.ProgramFact.In(presentationFacts(again, "git.configured")[0].After).Configured != value {
		t.Fatal("receipt target aliases caller")
	}
}
func TestExecutionConfigurationSaveFailureRetainsRealProbePrefix(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, wait := gitSettingQueue(t, a)
	value := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(value)}))
	fn := <-queue
	if err := os.Mkdir(prefPath(), 0700); err != nil {
		t.Fatal(err)
	}
	fn()
	r = wait(r.RequestID)
	if r.Status != "failed" || r.Error.Code != "settings_save_failed" || a.prefs.GitExecutable != "" || gitProgram(a).Verified || gitProgram(a).Probe == nil || gitProgram(a).Probe.Executable != value || len(presentationFacts(r, "git.probed")) != 1 || len(presentationFacts(r, "git.configured")) != 0 {
		t.Fatal("failed save confused verification with application", r.Status, r.Error)
	}
	record := retainedCommandRecord(t, a, r.ActionID)
	if record.Status != "partial" || !record.AfterApplied || record.Receipts == nil || len(record.Receipts.Items) != 1 || record.Receipts.Items[0].Effects[0].Kind != "git.probed" {
		t.Fatal("save failure lost actual Git probe prefix", record.Status)
	}
}
func TestExecutionConfigurationSettingsSessionABACancelsOldApply(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, wait := gitSettingQueue(t, a)
	installSettingsViewFixture(a)
	value := appGitWrapper(t)
	editForm(a, func(f *preferences.Form) { f.GitExecutable = value })
	r := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	fn := <-queue
	original := settingsForm(a).Font
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	fn()
	r = wait(r.RequestID)
	if r.Status != "canceled" || gitProgram(a).Probe != nil || gitProgram(a).Verified || len(r.Receipts) != 0 || settingsForm(a).Font != original {
		t.Fatal("ABA result installed after a newer settings intent", r.Status)
	}
}
func TestExecutionConfigurationUnchangedGitAppliesSettingsWithoutTask(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "formal saved font" })
	a.uiPost = nil
	r := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if r.Status != "completed" || a.settings.State.Open() || a.prefs.Font != "formal saved font" || gitTask(a).Busy || len(r.Tasks) != 0 || len(presentationFacts(r, "settings.applied")) != 1 || len(presentationFacts(r, "settings.closed")) != 1 || len(presentationFacts(r, "git.probed")) != 0 {
		t.Fatal("synchronous settings bypassed formal publication", r.Status, r.Error)
	}
	b := &App{}
	b.load()
	if b.prefs.Font != "formal saved font" {
		t.Fatal("saved settings were not installed on load")
	}
}
func TestExecutionConfigurationMergesUnrelatedNavigationDuringProbe(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, wait := gitSettingQueue(t, a)
	value := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(value)}))
	fn := <-queue
	a.prefs.RecentRepos = []string{filepath.Join(t.TempDir(), "new recent")}
	fn()
	r = wait(r.RequestID)
	if r.Status != "completed" || len(a.prefs.RecentRepos) != 1 || a.prefs.GitExecutable != value {
		t.Fatal("configuration replaced navigation made during verification", r.Status)
	}
}
func TestExecutionConfigurationFactCloneAndEquality(t *testing.T) {
	f := connections.ProgramSummary{Configured: "old", Candidate: "candidate", Version: "git version fixture", SettingsSession: 9}
	x := cmdkernel.Target{Facts: cmdkernel.Facts{connections.ProgramFact.Of(&f)}}
	y := x.Clone()
	if !x.Equal(y) || connections.ProgramFact.In(y) == connections.ProgramFact.In(x) {
		t.Fatal("configuration clone not independent")
	}
	connections.ProgramFact.In(y).SettingsSession++
	if x.Equal(y) {
		t.Fatal("configuration session missing from equality")
	}
}
func TestExecutionConfigurationStartupIsNotRestoredUserCommand(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	a.connections.VerifyStartup(a.connectionsHost())
	if gitTask(a).Operation != "verify-startup-git" {
		t.Fatal("the logs cannot name the check", gitTask(a).Operation)
	}
	(<-queue)()
	if !gitProgram(a).Verified || a.commands.Count() != 0 || len(a.actions.Snapshot()) != 0 {
		t.Fatal("startup verification replayed a user command")
	}
	copied := a.connections.Program(a.prefs.GitExecutable)
	copied.Probe = &gitread.Executor{Version: "replacement"}
	if gitProgram(a).Probe.Version == copied.Probe.Version {
		t.Fatal("startup query leaked state")
	}
}

// Fixture-only installation for rendering tests; production settings use the formal publisher.
func (a *App) applySettings() {
	a.prefs = a.prefs.WithValues(a.prefs.Values().With(settingsForm(a)))
	a.syncReadingSettings()
}

func TestExecutionConfigurationCatalogFailureKeepsSavedPrefixAndPartialRecord(t *testing.T) {
	for _, id := range []string{"git.configure", "settings.apply"} {
		t.Run(id, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.save()
			catalogLoadForTest(t, a)
			queue, wait := gitSettingQueue(t, a)
			value := appGitWrapper(t)
			args := settingExample{Executable: cmdexec.Text(value)}
			if id == "settings.apply" {
				installSettingsViewFixture(a)
				editForm(a, func(f *preferences.Form) { f.GitExecutable = value })
				args = settingExample{}
			}
			r := a.ExecuteUICommand(a.pageExportRequest(id, args))
			fn := <-queue
			a.catalog.Store().Close()
			fn()
			r = wait(r.RequestID)
			kind := "git.configured"
			if id == "settings.apply" {
				kind = "settings.applied"
			}
			if r.Status != "failed" || r.Error.Code != "catalog_save_failed" || a.prefs.GitExecutable != value || len(presentationFacts(r, "git.probed")) != 1 || len(presentationFacts(r, kind)) != 1 || len(presentationFacts(r, "catalog.execution.synced")) != 0 || len(r.Tasks) != 1 || r.Tasks[0].Status != "error" {
				t.Fatal("catalog failure erased prefix or contradicted task result", r.Status, r.Error, r.Tasks)
			}
			records := a.actions.Snapshot()
			last := records[len(records)-1]
			if last.Status != "partial" || !last.AfterApplied || last.Receipts.Summary().Count != len(r.Receipts) {
				t.Fatal("catalog failure lost its actual partial record", last.Status, last.AfterApplied)
			}
			b := &App{}
			b.load()
			if b.prefs.GitExecutable != value {
				t.Fatal("real saved settings prefix missing")
			}
		})
	}
}
func TestExecutionConfigurationPublishesOnlyActualDefaultCatalogChange(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	_, wait := gitSettingQueue(t, a)
	value := appGitWrapper(t)
	before := a.catalog.Store().Snapshot()
	r := a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(value)}))
	r = wait(r.RequestID)
	facts := presentationFacts(r, "catalog.execution.synced")
	after := a.catalog.Store().Snapshot()
	if r.Status != "completed" || len(facts) != 1 || feature.CatalogFact.In(facts[0].Before).Revision != before.Revision || feature.CatalogFact.In(facts[0].After).Revision != after.Revision || feature.CatalogFact.In(facts[0].After).ApplicationGit != value || after.Revision != before.Revision+1 {
		t.Fatal("actual default profile write missing", r.Status, r.Error)
	}
	if len(after.Entries) != len(before.Entries) || len(after.Connections) != len(before.Connections) {
		t.Fatal("default Git changed unrelated catalog data")
	}
}
func TestExecutionConfigurationSyncSettingsPreservesActualProbeCandidate(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	value := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.probe", settingExample{Executable: cmdexec.Text(value)}))
	r = wait(r.RequestID)
	if r.Status != "completed" || gitProgram(a).Candidate != value || a.prefs.GitExecutable != "" {
		t.Fatal("probe fixture failed")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "new font" })
	r = a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	facts := presentationFacts(r, "settings.applied")
	if r.Status != "completed" || len(facts) != 1 || *connections.ProgramFact.In(facts[0].After) != connections.Describe(a.connectionsHost()) || gitProgram(a).Candidate != value {
		t.Fatal("synchronous fact differs from actual probe candidate", r.Status)
	}
}
func TestExecutionConfigurationSyncSaveFailureKeepsDraftAndNoEffects(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "must remain draft" })
	if err := os.Mkdir(prefPath(), 0700); err != nil {
		t.Fatal(err)
	}
	r := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if r.Status != "failed" || r.Error.Code != "settings_save_failed" || !a.settings.State.Open() || a.prefs.Font == settingsForm(a).Font || len(r.Receipts) != 0 || len(r.Tasks) != 0 {
		t.Fatal("synchronous save failure applied or closed draft", r.Status, r.Error)
	}
}

func TestExecutionConfigurationIndependentProbeUsesCurrentPanelObservation(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, wait := gitSettingQueue(t, a)
	installSettingsViewFixture(a)
	value := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.probe", settingExample{Executable: cmdexec.Text(value)}))
	fn := <-queue
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
	fn()
	r = wait(r.RequestID)
	facts := presentationFacts(r, "git.probed")
	if r.Status != "completed" || len(facts) != 1 || *connections.ProgramFact.In(facts[0].After) != connections.Describe(a.connectionsHost()) {
		t.Fatal("unbound panel state was frozen into actual probe fact", r.Status)
	}
}

func TestExecutionConfigurationSameValueRetryRepairsPartialCatalogFailure(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	queue, wait := gitSettingQueue(t, a)
	value := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(value)}))
	fn := <-queue
	a.catalog.Store().Close()
	fn()
	r = wait(r.RequestID)
	if r.Status != "failed" || r.Error.Code != "catalog_save_failed" || a.catalog.Broken() == "" {
		t.Fatal("missing initial partial failure")
	}
	reopened, err := repocatalog.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	useCatalog(a, reopened)
	t.Cleanup(reopened.Close)
	r = a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(value)}))
	r = wait(r.RequestID)
	if r.Status != "completed" || a.catalog.Broken() != "" || a.catalog.Recovered() != "" || a.error != "" || len(presentationFacts(r, "catalog.execution.synced")) != 1 || a.catalog.Store().Snapshot().Executions[repocatalog.LocalDefaultExecution].Git != value {
		t.Fatal("same-value retry did not repair catalog and release management", r.Status, r.Error)
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "unrelated font" })
	r = a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if r.Status != "completed" || len(presentationFacts(r, "catalog.execution.synced")) != 0 {
		t.Fatal("consistent default rewritten by unrelated settings")
	}
}

func TestExecutionConfigurationDifferentValueRecoveryRetainsUnrelatedError(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	queue, wait := gitSettingQueue(t, a)
	first := appGitWrapper(t)
	r := a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(first)}))
	fn := <-queue
	a.catalog.Store().Close()
	fn()
	r = wait(r.RequestID)
	if r.Status != "failed" || a.catalog.Broken() == "" {
		t.Fatal("missing initial failure")
	}
	reopened, err := repocatalog.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	useCatalog(a, reopened)
	t.Cleanup(reopened.Close)
	a.error = "another operation failed"
	second := appGitWrapper(t)
	r = a.ExecuteUICommand(a.pageExportRequest("git.configure", settingExample{Executable: cmdexec.Text(second)}))
	r = wait(r.RequestID)
	if r.Status != "completed" || a.catalog.Broken() != "" || a.catalog.Recovered() != "" || a.error != "another operation failed" || a.prefs.GitExecutable != second || a.catalog.Store().Snapshot().Executions[repocatalog.LocalDefaultExecution].Git != second || len(presentationFacts(r, "catalog.execution.synced")) != 1 {
		t.Fatal("recovery left stale catalog or erased unrelated error", r.Status, r.Error)
	}
}
