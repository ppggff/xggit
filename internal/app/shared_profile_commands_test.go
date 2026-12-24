package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func sharedProfileFixture(t *testing.T) (*App, chan func(), func(string) cmdexec.Result) {
	t.Helper()
	a, _, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	queue, wait := gitSettingQueue(t, a)
	t.Cleanup(a.catalog.job.Stop)
	return a, queue, wait
}
func receiveProfileCallback(t *testing.T, q chan func()) func() {
	t.Helper()
	select {
	case fn := <-q:
		return fn
	case <-time.After(10 * time.Second):
		t.Fatal("profile verification did not return")
	}
	return nil
}
func TestSharedProfileActualVerificationSaveAndRemoval(t *testing.T) {
	a, _, wait := sharedProfileFixture(t)
	before := a.catalog.store.Snapshot()
	r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"formal local","kind":"local-git","git":"git"}`))
	if r.Status != "accepted" || r.Target == nil || profileFact.In(*r.Target) == nil || profileFact.In(*r.Target).Exists || profileFact.In(*r.Target).AppliedKey != "" || r.Target.Owner != (cmdkernel.Owner{}) {
		t.Fatal("missing detached application candidate", r)
	}
	id := profileFact.In(*r.Target).ID
	if _, ok := a.catalog.store.Snapshot().Executions[id]; ok {
		t.Fatal("candidate saved before verification")
	}
	r = wait(r.RequestID)
	if r.Status != "completed" || len(presentationFacts(r, "execution.probed")) != 1 || len(presentationFacts(r, "execution.configured")) != 1 {
		t.Fatal("missing actual effects", r.Status, r.Error)
	}
	p := a.catalog.store.Snapshot().Executions[id]
	f := profileFact.In(presentationFacts(r, "execution.probed")[0].After)
	if p.Name != "formal local" || f.Version == "" || f.Completed != 1 || f.Total != 1 || f.AppliedKey != "" || f.Exists {
		t.Fatal("probe claimed persistence", f, p)
	}
	installed := profileFact.In(presentationFacts(r, "execution.configured")[0].After)
	if !installed.Exists || installed.AppliedKey != installed.Key || a.catalog.store.Snapshot().Revision <= before.Revision {
		t.Fatal("save fact missing", installed)
	}
	if sharedProfileOf(a.commands.executions[r.RequestID]).steps != nil || sharedProfileOf(a.commands.executions[r.RequestID]).store != nil {
		t.Fatal("terminal retained capabilities")
	}
	installed.Key = "mutated"
	again, _ := a.UICommandResult(r.RequestID)
	if profileFact.In(presentationFacts(again, "execution.configured")[0].After).Key == "mutated" {
		t.Fatal("profile target leaked writable alias")
	}
	raw := `{"target":"` + id + `"}`
	removed := a.ExecuteUICommand(a.pageCommandRequest("execution.remove", raw))
	if removed.Status != "completed" || len(presentationFacts(removed, "execution.removed")) != 1 {
		t.Fatal(removed)
	}
	if _, ok := a.catalog.store.Snapshot().Executions[id]; ok {
		t.Fatal("removed profile still persisted")
	}

}
func TestSharedProfileSaveFailureRetainsProbeAndDraft(t *testing.T) {
	a, q, wait := sharedProfileFixture(t)
	catalogRun(t, a, "catalog.open", map[string]any{})
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "name": "unsent", "git": "git"})
	before := cmdkernel.Key(a.catalog.store.Snapshot())
	draft := a.profileDraftValue("execution", "new")
	r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"candidate","kind":"local-git","git":"git"}`))
	fn := receiveProfileCallback(t, q)
	path := filepath.Join(filepath.Dir(prefPath()), "catalog.json")
	prior, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path); os.WriteFile(path, prior, 0600) })
	fn()
	r = wait(r.RequestID)
	if r.Status != "failed" || r.Error == nil || r.Error.Code != "catalog_save_failed" || len(presentationFacts(r, "execution.probed")) != 1 || len(presentationFacts(r, "execution.configured")) != 0 {
		t.Fatal("failed save lost real verification prefix", r.Status, r.Error)
	}
	if cmdkernel.Key(a.catalog.store.Snapshot()) != before || a.profileDraftValue("execution", "new") != draft || a.catalog.check == nil {
		t.Fatal("save failure replaced state")
	}
	record := retainedCommandRecord(t, a, r.ActionID)
	if record.Status != "partial" || !record.AfterApplied || record.Receipts == nil || len(record.Receipts.Items) != 1 || record.Receipts.Items[0].Effects[0].Kind != "execution.probed" {
		t.Fatal("save failure lost actual verification prefix", record.Status)
	}
}
func TestSharedProfilePanelCloseABAAndLateCallback(t *testing.T) {
	a, q, wait := sharedProfileFixture(t)
	catalogRun(t, a, "catalog.open", map[string]any{})
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"old","kind":"local-git"}`))
	fn := receiveProfileCallback(t, q)
	before := cmdkernel.Key(a.catalog.store.Snapshot())
	catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
	catalogRun(t, a, "catalog.open", map[string]any{})
	fn()
	r = wait(r.RequestID)
	if r.Status != "canceled" || len(r.Receipts) != 0 || cmdkernel.Key(a.catalog.store.Snapshot()) != before || a.catalog.check != nil {
		t.Fatal("old result entered reopened panel", r.Status)
	}
}
func TestSharedProfileApplicationTaskSurvivesPanelAndQueryIsUnrelated(t *testing.T) {
	for _, panel := range []bool{false, true} {
		t.Run(map[bool]string{false: "application", true: "panel-query"}[panel], func(t *testing.T) {
			a, q, wait := sharedProfileFixture(t)
			if panel {
				catalogRun(t, a, "catalog.open", map[string]any{})
				catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"independent","kind":"local-git"}`))
			fn := receiveProfileCallback(t, q)
			if panel {
				catalogRun(t, a, "catalog.filter", map[string]any{"query": "changed filter"})
			} else {
				catalogRun(t, a, "catalog.open", map[string]any{})
				catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
			}
			fn()
			r = wait(r.RequestID)
			if r.Status != "completed" || len(presentationFacts(r, "execution.configured")) != 1 {
				t.Fatal("unrelated panel/query canceled owned verification", r.Status, r.Error)
			}
		})
	}
}
func TestSharedProfileCatalogRevisionAndDraftChangeRejectOldResult(t *testing.T) {
	for _, draft := range []bool{false, true} {
		t.Run(map[bool]string{false: "catalog", true: "draft"}[draft], func(t *testing.T) {
			a, q, wait := sharedProfileFixture(t)
			catalogRun(t, a, "catalog.open", map[string]any{})
			catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
			r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"stale","kind":"local-git"}`))
			fn := receiveProfileCallback(t, q)
			if draft {
				a.catalog.panel.ProfileDrafts[profileKey("execution", "new")] = &profileDraft{Name: "newer raw"}
			} else {
				if err := a.catalog.store.Update(a.catalog.store.Snapshot().Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			before := cmdkernel.Key(a.catalog.store.Snapshot())
			fn()
			r = wait(r.RequestID)
			if r.Status != "canceled" || len(r.Receipts) != 0 || cmdkernel.Key(a.catalog.store.Snapshot()) != before {
				t.Fatal("superseded callback wrote business state", r.Status)
			}
		})
	}
}
func TestSharedProfileOfflineConnectionSaveAndNoopHaveNoFakeProbe(t *testing.T) {
	a, _, _ := sharedProfileFixture(t)
	if err := a.catalog.store.Update(a.catalog.store.Snapshot().Revision, nil, func(c *repocatalog.Catalog) error {
		return c.PutConnection(repocatalog.ConnectionProfile{ID: "offline", Host: "must-not-connect", Name: "before"})
	}); err != nil {
		t.Fatal(err)
	}
	a.uiPost = nil
	r := a.ExecuteUICommand(a.pageCommandRequest("connection.configure", `{"target":"offline","name":"renamed"}`))
	if r.Status != "completed" || len(r.Tasks) != 0 || len(presentationFacts(r, "connection.probed")) != 0 || len(presentationFacts(r, "connection.configured")) != 1 || a.catalog.store.Snapshot().Connections["offline"].Name != "renamed" {
		t.Fatal("metadata save required network or lacks real effect", r.Status, r.Error)
	}
	before := a.catalog.store.Snapshot().Revision
	r = a.ExecuteUICommand(a.pageCommandRequest("connection.configure", `{"target":"offline","name":"renamed"}`))
	if r.Status != "completed" || len(r.Receipts) != 0 || len(r.Tasks) != 0 || a.catalog.store.Snapshot().Revision != before {
		t.Fatal("no-op fabricated execution", r.Status, r.Error)
	}
}
func TestSharedProfilePreparedVerificationPrefixSurvivesLaterFailure(t *testing.T) {
	// Isolated kernel lifecycle evidence: two frozen local executable reads model
	// the serial required-step contract. Remote target construction has separate
	// domain tests and real SSH acceptance, never inferred from this fixture.
	a, _, wait := sharedProfileFixture(t)
	args := cmdexec.Args{Name: "not saved", Kind: "local-git", Present: map[string]bool{"name": true, "kind": true}}
	v, err := a.resolveSharedProfile("execution.configure", args)
	if err != nil {
		t.Fatal(err)
	}
	v.steps = append(v.steps, profileVerification{binding: gitread.NewBinding(gitread.Executor{Executable: "/missing/second-verification"})})
	v.fact.Total = 2
	result := cmdexec.Result{Version: UICommandSchema, RequestID: newCommandRequestID(), CommandID: "execution.configure", Status: "completed"}
	e, err := a.newSharedProfileExecution(result, v)
	if err != nil {
		t.Fatal(err)
	}
	a.rememberCommandExecution(e)
	a.beginCommandRecord(e, "settings", "serial verification", a.current(), UICommandRequest{Version: UICommandSchema, ID: result.CommandID, Source: "test"}, 0)
	prior := a.commands.active
	a.commands.active = e
	a.captureExecutionReceipts(e)
	if err = a.applySharedProfile(e); err != nil {
		t.Fatal(err)
	}
	a.commands.active = prior
	e.Kernel.FinishBody(nil)
	r := wait(result.RequestID)
	if r.Status != "failed" || len(presentationFacts(r, "execution.probed")) != 1 || len(presentationFacts(r, "execution.configured")) != 0 || len(r.Tasks) != 2 || r.Tasks[0].Status != "ok" || r.Tasks[1].Status != "error" {
		t.Fatal("serial failure lost actual prefix", r.Status, r.Error, r.Tasks)
	}
	record := retainedCommandRecord(t, a, r.ActionID)
	if record.Status != "partial" || !record.AfterApplied || record.Receipts == nil || len(record.Receipts.Items) != 1 || record.Receipts.Items[0].Effects[0].Kind != "execution.probed" {
		t.Fatal("actual verification prefix lost from failed record", record.Status)
	}
	f := profileFact.In(presentationFacts(r, "execution.probed")[0].After)
	if f.Completed != 1 || f.Total != 2 {
		t.Fatal("incorrect progress", f)
	}
	if _, ok := a.catalog.store.Snapshot().Executions[profileFact.In(*r.Target).ID]; ok {
		t.Fatal("partial verification saved unverified configuration")
	}
}
func TestSharedProfileMissingContractAndFactClone(t *testing.T) {
	a, _, _ := sharedProfileFixture(t)
	if err := a.applySharedProfile(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "connection.configure"}}); err == nil {
		t.Fatal("missing contract accepted")
	}
	f := profileSummary{Kind: "execution", ID: "target", Key: "candidate", AppliedKey: "old", Completed: 1, Total: 2}
	x := cmdkernel.Target{Facts: cmdkernel.Facts{profileFact.Of(&f)}}
	y := x.Clone()
	if !x.Equal(y) || profileFact.In(x) == profileFact.In(y) {
		t.Fatal("profile clone aliases")
	}
	profileFact.In(y).Completed++
	if x.Equal(y) {
		t.Fatal("progress missing from identity")
	}
}

func TestSharedProfileExternalSavePreservesHiddenExecutionDraft(t *testing.T) {
	for _, section := range []string{"", "repositories"} {
		t.Run("section="+section, func(t *testing.T) {
			a, _, wait := sharedProfileFixture(t)
			catalogRun(t, a, "catalog.open", map[string]any{})
			catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "name": "hidden unsent name", "git": "/hidden/unsent/git"})
			if section != "" {
				catalogRun(t, a, "catalog.section", map[string]any{"mode": section})
			}
			draft := a.profileDraftValue("execution", "new")
			selected := a.catalog.panel.ProfileSelected
			r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"separate explicit candidate","kind":"local-git"}`))
			r = wait(r.RequestID)
			if r.Status != "completed" || len(presentationFacts(r, "execution.configured")) != 1 {
				t.Fatal("explicit save failed", r.Status, r.Error)
			}
			if a.profileDraftValue("execution", "new") != draft || a.catalog.panel.ProfileDrafts["execution/new"] == nil || a.catalog.panel.ProfileSelected != selected || len(presentationFacts(r, "catalog.panel.changed")) != 0 {
				t.Fatal("external save discarded a hidden management draft")
			}
		})
	}
}
