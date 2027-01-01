package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/repocatalog"
)

func sharedProfileFixture(t *testing.T) (*App, chan func(), func(string) cmdexec.Result) {
	t.Helper()
	a, _, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	queue, wait := gitSettingQueue(t, a)
	t.Cleanup(a.catalog.Slot().Stop)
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
	before := a.catalog.Store().Snapshot()
	r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"formal local","kind":"local-git","git":"git"}`))
	if r.Status != "accepted" || r.Target == nil || connections.ProfileFact.In(*r.Target) == nil || connections.ProfileFact.In(*r.Target).Exists || connections.ProfileFact.In(*r.Target).AppliedKey != "" || r.Target.Owner != (cmdkernel.Owner{}) {
		t.Fatal("missing detached application candidate", r)
	}
	id := connections.ProfileFact.In(*r.Target).ID
	if _, ok := a.catalog.Store().Snapshot().Executions[id]; ok {
		t.Fatal("candidate saved before verification")
	}
	r = wait(r.RequestID)
	if r.Status != "completed" || len(presentationFacts(r, "execution.probed")) != 1 || len(presentationFacts(r, "execution.configured")) != 1 {
		t.Fatal("missing actual effects", r.Status, r.Error)
	}
	p := a.catalog.Store().Snapshot().Executions[id]
	f := connections.ProfileFact.In(presentationFacts(r, "execution.probed")[0].After)
	if p.Name != "formal local" || f.Version == "" || f.Completed != 1 || f.Total != 1 || f.AppliedKey != "" || f.Exists {
		t.Fatal("probe claimed persistence", f, p)
	}
	installed := connections.ProfileFact.In(presentationFacts(r, "execution.configured")[0].After)
	if !installed.Exists || installed.AppliedKey != installed.Key || a.catalog.Store().Snapshot().Revision <= before.Revision {
		t.Fatal("save fact missing", installed)
	}
	installed.Key = "mutated"
	again, _ := a.UICommandResult(r.RequestID)
	if connections.ProfileFact.In(presentationFacts(again, "execution.configured")[0].After).Key == "mutated" {
		t.Fatal("profile target leaked writable alias")
	}
	raw := `{"target":"` + id + `"}`
	removed := a.ExecuteUICommand(a.pageCommandRequest("execution.remove", raw))
	if removed.Status != "completed" || len(presentationFacts(removed, "execution.removed")) != 1 {
		t.Fatal(removed)
	}
	if _, ok := a.catalog.Store().Snapshot().Executions[id]; ok {
		t.Fatal("removed profile still persisted")
	}

}
func TestSharedProfileSaveFailureRetainsProbeAndDraft(t *testing.T) {
	a, q, wait := sharedProfileFixture(t)
	catalogRun(t, a, "catalog.open", map[string]any{})
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "name": "unsent", "git": "git"})
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	draft := a.catalog.Profile("execution", "new")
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
	if cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.catalog.Profile("execution", "new") != draft || a.connections.State.Check() == nil {
		t.Fatal("save failure replaced state")
	}
	if len(r.Tasks) != 1 || r.Tasks[0].Status != "error" || a.catalog.Slot().Completed || a.catalog.Slot().Err != r.Error.Message {
		t.Fatal("the task that verified and could not save counts as done", r.Tasks, a.catalog.Slot().Err)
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
	before := cmdkernel.Key(a.catalog.Store().Snapshot())
	catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
	catalogRun(t, a, "catalog.open", map[string]any{})
	fn()
	r = wait(r.RequestID)
	if r.Status != "canceled" || len(r.Receipts) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || a.connections.State.Check() != nil {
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
				setCatalog(a, func(v *catalog.SavedWindow) {
					v.ProfileDrafts[connectionform.Key("execution", "new")] = &connectionform.Draft{Name: "newer raw"}
				})
			} else {
				if err := a.catalog.Store().Update(a.catalog.Store().Snapshot().Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			before := cmdkernel.Key(a.catalog.Store().Snapshot())
			fn()
			r = wait(r.RequestID)
			if r.Status != "canceled" || len(r.Receipts) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != before {
				t.Fatal("superseded callback wrote business state", r.Status)
			}
		})
	}
}
func TestSharedProfileOfflineConnectionSaveAndNoopHaveNoFakeProbe(t *testing.T) {
	a, _, _ := sharedProfileFixture(t)
	if err := a.catalog.Store().Update(a.catalog.Store().Snapshot().Revision, nil, func(c *repocatalog.Catalog) error {
		return c.PutConnection(repocatalog.ConnectionProfile{ID: "offline", Host: "must-not-connect", Name: "before"})
	}); err != nil {
		t.Fatal(err)
	}
	a.uiPost = nil
	r := a.ExecuteUICommand(a.pageCommandRequest("connection.configure", `{"target":"offline","name":"renamed"}`))
	if r.Status != "completed" || len(r.Tasks) != 0 || len(presentationFacts(r, "connection.probed")) != 0 || len(presentationFacts(r, "connection.configured")) != 1 || a.catalog.Store().Snapshot().Connections["offline"].Name != "renamed" {
		t.Fatal("metadata save required network or lacks real effect", r.Status, r.Error)
	}
	before := a.catalog.Store().Snapshot().Revision
	r = a.ExecuteUICommand(a.pageCommandRequest("connection.configure", `{"target":"offline","name":"renamed"}`))
	if r.Status != "completed" || len(r.Receipts) != 0 || len(r.Tasks) != 0 || a.catalog.Store().Snapshot().Revision != before {
		t.Fatal("no-op fabricated execution", r.Status, r.Error)
	}
}
func TestSharedProfileFactClone(t *testing.T) {
	f := connections.ProfileSummary{Kind: "execution", ID: "target", Key: "candidate", AppliedKey: "old", Completed: 1, Total: 2}
	x := cmdkernel.Target{Facts: cmdkernel.Facts{connections.ProfileFact.Of(&f)}}
	y := x.Clone()
	if !x.Equal(y) || connections.ProfileFact.In(x) == connections.ProfileFact.In(y) {
		t.Fatal("profile clone aliases")
	}
	connections.ProfileFact.In(y).Completed++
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
			draft := a.catalog.Profile("execution", "new")
			selected := shownCatalog(a).ProfileSelected
			r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"separate explicit candidate","kind":"local-git"}`))
			r = wait(r.RequestID)
			if r.Status != "completed" || len(presentationFacts(r, "execution.configured")) != 1 {
				t.Fatal("explicit save failed", r.Status, r.Error)
			}
			if a.catalog.Profile("execution", "new") != draft || shownCatalog(a).ProfileDrafts["execution/new"] == nil || shownCatalog(a).ProfileSelected != selected || len(presentationFacts(r, "catalog.panel.changed")) != 0 {
				t.Fatal("external save discarded a hidden management draft")
			}
		})
	}
}

// Saving an offline name does not contact an endpoint, but it can also
// retire the draft the user just submitted from the management window.
func TestSharedProfileConnectionDraftAndSelectionSettleWithWrite(t *testing.T) {
	a, _, _ := sharedProfileFixture(t)
	if err := a.catalog.Store().Update(a.catalog.Store().Revision(), nil, func(c *repocatalog.Catalog) error {
		return c.PutConnection(repocatalog.ConnectionProfile{ID: "offline", Host: "must-not-connect", Name: "before"})
	}); err != nil {
		t.Fatal(err)
	}
	catalogRun(t, a, "catalog.open", map[string]any{})
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "connections"})
	who := map[string]any{"kind": "connection", "target": "offline"}
	catalogRun(t, a, "catalog.profile.select", who)
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "connection", "target": "offline", "name": "renamed"})
	for _, tc := range []struct{ id, args, effect string }{
		{"connection.configure", `{"target":"offline","name":"renamed"}`, "connection.configured"},
		{"connection.remove", `{"target":"offline"}`, "connection.removed"},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest(tc.id, tc.args))
		if r.Status != "completed" || len(r.Tasks) != 0 || len(presentationFacts(r, tc.effect)) != 1 || len(presentationFacts(r, "catalog.panel.changed")) != 1 {
			t.Errorf("write lost a settlement %s %s %v tasks=%d receipts=%d", tc.id, r.Status, r.Error, len(r.Tasks), len(r.Receipts))
		}
	}
	if _, ok := a.catalog.Store().Snapshot().Connections["offline"]; ok || shownCatalog(a).ProfileSelected == "connection/offline" {
		t.Fatal("selection kept a removed target")
	}
}
