package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/catalogstate"
	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature"

	"github.com/egoist/mygo/ui"
)

// Rendering/draft fixture installation uses the production prepare/publisher,
// without simulating a user launch or altering toolbar recency preferences.
func installCatalogPanelFixture(t *testing.T, a *App) {
	t.Helper()
	v, err := a.resolveCatalogPanel("catalog.open", cmdexec.Args{})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.newAuxiliaryExecution(cmdexec.Result{Version: UICommandSchema, RequestID: newCommandRequestID(), CommandID: "catalog.open"}, v)
	if err != nil {
		t.Fatal(err)
	}
	prior := a.commands.active
	a.commands.active = e
	defer func() { a.commands.active = prior }()
	if err = a.applyAuxiliary(e); err != nil {
		t.Fatal(err)
	}
	e.Kernel.FinishBody(nil)
}

func TestCatalogPanelFormalTargetsActualSortAndDetachedProjection(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	c := a.catalog.store.Snapshot()
	r := a.ExecuteUICommand(a.pageExportRequest("catalog.open", cmdexec.Args{}))
	if r.Status != "completed" || len(presentationFacts(r, "panel.opened")) != 1 || a.catalog.panel.Selected != "new" || a.catalog.panel.Drafts["new"] == nil || a.catalog.job.Busy {
		t.Fatal("open did not publish prepared defaults", r.Status, r.Error)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.select", cmdexec.Args{Repository: entry}))
	if r.Status != "completed" || a.catalog.panel.Selected != source || feature.PanelFact.In(*r.Target).Selected != source || a.catalog.store.Snapshot().Revision != c.Revision {
		t.Fatal("selection used wrong target or persisted", r.Status)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.profile.select", cmdexec.Args{Kind: "connection", Target: "test-connection"}))
	if r.Status != "completed" || a.catalog.panel.ProfileSelected != "connection/test-connection" || feature.PanelFact.In(*r.Target).ProfileSelected != a.catalog.panel.ProfileSelected {
		t.Fatal("profile target missing", r.Status)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.section", cmdexec.Args{Mode: "executions"}))
	if r.Status != "completed" || a.catalog.panel.Section != "executions" || a.catalog.panel.ProfileDrafts["execution/new"] == nil {
		t.Fatal("section omitted prepared visible draft", r.Status)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.filter", cmdexec.Args{Query: cmdexec.Text("unsent query"), Mode: "favorites", Sort: "name"}))
	facts := presentationFacts(r, "catalog.sorted")
	if r.Status != "completed" || a.catalog.panel.Query != "unsent query" || a.catalog.panel.Mode != "favorites" || a.catalog.store.Snapshot().Sort != "name" || len(facts) != 1 || feature.CatalogFact.In(facts[0].After).Sort != "name" || feature.CatalogFact.In(*r.Target) == nil || feature.CatalogFact.In(*r.Target).Sort != "name" {
		t.Fatal("sort request confused with actual save", r.Status, r.Error)
	}
	projection := a.catalogUIState()
	projection.Panel.Drafts[source].Name = "external mutation"
	if a.catalog.panel.Drafts[source].Name == "external mutation" {
		t.Fatal("draft projection leaked writable state")
	}
	if auxiliaryOf(a.commands.executions[r.RequestID]).catalogPanel != nil {
		t.Fatal("terminal retained catalog snapshot/drafts")
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Panels.Catalog.State != a.catalog.panel.State {
		t.Fatal("state embedding changed saved panel fields")
	}
}
func TestCatalogPanelSortSaveFailureLeavesWholePanelAndStoreUnchanged(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	before := a.catalogPanelKey()
	state := a.catalog.panel.State
	catalog := a.catalog.store.Snapshot()
	a.catalog.store.Close()
	r := a.ExecuteUICommand(a.pageExportRequest("catalog.filter", cmdexec.Args{Query: cmdexec.Text("must not partially apply"), Mode: "archived", Sort: "name"}))
	if r.Status != "failed" || len(r.Receipts) != 0 || a.catalogPanelKey() != before || a.catalog.panel.State != state || !reflect.DeepEqual(a.catalog.store.Snapshot(), catalog) {
		t.Fatal("failed sort partially changed filter or catalog", r.Status, r.Error)
	}
}
func TestCatalogPanelCloseTaskOwnershipAndReopenABA(t *testing.T) {
	for _, owned := range []bool{true, false} {
		t.Run(map[bool]string{true: "panel", false: "application"}[owned], func(t *testing.T) {
			a, _, _ := draftCatalogFixture(t)
			installCatalogPanelFixture(t, a)
			a.catalog.panel.Query = "retained filter"
			token := a.catalogPanelToken()
			canceled := 0
			a.catalog.fromPanel = owned
			a.catalog.job = cmdexec.Slot{Busy: true, Seq: 7, Cancel: func() { canceled++ }}
			r := a.ExecuteUICommand(a.pageExportRequest("catalog.open", cmdexec.Args{Visible: cmdexec.Bool(false)}))
			if r.Status != "completed" || a.catalog.panel.Open || a.catalog.panel.Query != "retained filter" || (canceled == 1) != owned || a.catalog.job.Busy == owned || len(presentationFacts(r, "panel.closed")) != 1 {
				t.Fatal("close canceled unrelated work or discarded draft", r.Status)
			}
			if owned && len(presentationFacts(r, "task.cancel.requested")) != 1 {
				t.Fatal("owned task cancellation missing actual fact")
			}
			a.catalog.job.Stop()
			r = a.ExecuteUICommand(a.pageExportRequest("catalog.open", cmdexec.Args{}))
			if r.Status != "completed" {
				t.Fatal(r.Error)
			}
			r = a.ExecuteUICommand(a.pageExportRequest("catalog.filter", cmdexec.Args{Query: cmdexec.Text("stale"), ProjectionToken: token}))
			if r.Status != "rejected" || a.catalog.panel.Query != "retained filter" {
				t.Fatal("close/reopen reused old panel token", r.Status)
			}
		})
	}
}
func TestCatalogPanelGenericCloseUsesSameOwnershipAndFacts(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	canceled := 0
	a.catalog.fromPanel = true
	a.catalog.job = cmdexec.Slot{Busy: true, Seq: 3, Cancel: func() { canceled++ }}
	r := a.ExecuteUICommand(a.pageExportRequest("panel.close", cmdexec.Args{Panel: "catalog"}))
	if r.Status != "completed" || a.catalog.panel.Open || canceled != 1 || len(presentationFacts(r, "panel.closed")) != 1 || len(presentationFacts(r, "task.cancel.requested")) != 1 {
		t.Fatal("generic close bypassed catalog semantics", r.Status, r.Error)
	}
}
func TestCatalogPanelQueriesAndPaintingDoNotInitializeBusinessState(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.restorePanels()
	a.refreshTheme()
	a.catalog.panel.State = catalogstate.State{Open: true, Query: "no matches", Mode: "archived"}
	a.catalog.panel.Drafts = nil
	a.catalog.panel.ProfileDrafts = nil
	before := a.catalogPanelKey()
	roots := len(a.commands.order)
	if len(a.catalogHomeEntries()) == 0 {
		t.Fatal("home inherited manager filter")
	}
	a.UIState()
	a.draftFormStates()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.catalogView(c) }, 1100, 800)
	tt.Frame()
	if a.catalogPanelKey() != before || len(a.commands.order) != roots || a.catalog.panel.Drafts != nil || a.catalog.panel.ProfileDrafts != nil || a.catalog.panel.Selected != "" {
		t.Fatal("query/render initialized or selected business state")
	}
}
func TestCatalogPanelSnapshotInstallsDetachedAliasesAndInputPositionWithoutReplay(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	oldKey, newKey := "catalog/"+entry+"/name", "catalog/"+source+"/name"
	pos := inputPosition{Anchor: 2, Caret: 4, Focused: true}
	a.resume.inputs = map[string]inputPosition{oldKey: pos}
	a.resume.restoreInputs = map[string]inputPosition{oldKey: pos}
	a.resume.focus = oldKey
	a.resume.restoreFocus = oldKey
	original := catalogPanelState{State: catalogstate.State{Open: true, Selected: entry, Query: "raw search"}, Drafts: map[string]*catalogDraft{entry: {Name: "raw draft", Port: "2e"}}, ProfileDrafts: map[string]*connectionform.Draft{"connection/new": {Host: "raw host", Port: "unfinished"}}}
	roots := len(a.commands.order)
	catalog := a.catalog.store.Snapshot()
	token := a.catalogPanelToken()
	a.installCatalogPanelSnapshot(original)
	if a.catalog.panel.Selected != source || a.catalog.panel.Drafts[source].Name != "raw draft" || a.resume.inputs[newKey] != pos || a.resume.restoreInputs[newKey] != pos || a.resume.focus != newKey || a.resume.restoreFocus != newKey || a.keyboard.Waiting().Key != "" || len(a.commands.order) != roots || a.catalogPanelToken() == token || !reflect.DeepEqual(a.catalog.store.Snapshot(), catalog) {
		t.Fatal("snapshot lost draft/input or submitted an action")
	}
	original.Drafts[entry].Name = "external mutation"
	original.ProfileDrafts["connection/new"].Host = "external mutation"
	if a.catalog.panel.Drafts[source].Name == "external mutation" || a.catalog.panel.ProfileDrafts["connection/new"].Host == "external mutation" {
		t.Fatal("snapshot shared writable drafts")
	}
}
func TestCatalogPanelMissingPlanFailsClosed(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: newCommandRequestID(), CommandID: "catalog.open"}, &auxiliaryIntent{})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.applyAuxiliary(e); err == nil || len(e.Kernel.Result.Receipts) != 0 || a.catalog.panel.Open {
		t.Fatal("missing panel plan silently succeeded")
	}

}

func TestCatalogPanelSaveFailureIsVisibleWithoutFakingJobOrSavingNotice(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.restorePanels()
	installCatalogPanelFixture(t, a)
	a.refreshTheme()
	a.catalog.store.Close()
	state := a.catalog.panel.State
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.catalogView(c) }, 1100, 800)
	if err := tt.Click(a.tr("仓库排序")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(a.tr("名称")); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.Status != "failed" || a.catalog.panel.interactionError == "" || a.catalog.job.Err != "" || a.catalog.job.Busy || a.catalog.panel.State != state || a.catalogUIState().InteractionError != r.Error.Message {
		t.Fatal("failure feedback missing or changed business task", r.Status)
	}
	tt.Frame()
	if _, ok := tt.Find(a.tr("仓库管理操作失败：") + r.Error.Message); !ok {
		t.Fatal("failure hidden behind modal")
	}
	saved := a.catalogPanelSnapshot()
	if saved.interactionError != "" {
		t.Fatal("temporary failure entered snapshot")
	}
	a.installCatalogPanelSnapshot(saved)
	if a.catalog.panel.interactionError != "" || a.catalogUIState().InteractionError != "" {
		t.Fatal("restoration revived temporary interaction failure")
	}
}

func TestCatalogPanelRestorePreservesSelectedAliasBeforeOtherRawDrafts(t *testing.T) {
	for _, selectedDraft := range []bool{true, false} {
		t.Run(map[bool]string{true: "selected-raw", false: "selected-default"}[selectedDraft], func(t *testing.T) {
			a, entry, source := draftCatalogFixture(t)
			location := a.current().repo.Location()
			drafts := map[string]*catalogDraft{location: {Name: "other alias raw draft"}}
			if selectedDraft {
				drafts[entry] = &catalogDraft{Name: "selected alias raw draft"}
			}
			saved := catalogPanelState{State: catalogstate.State{Open: true, Selected: entry}, Drafts: drafts}
			a.installCatalogPanelSnapshot(saved)
			_, shown := a.catalogDraftValue(a.catalog.panel.Selected)
			if selectedDraft && shown.Name != "selected alias raw draft" || !selectedDraft && shown.Name == "other alias raw draft" || a.catalog.panel.Drafts[location].Name != "other alias raw draft" {
				t.Fatal("restore chose an unselected alias or lost hidden raw text", shown.Name)
			}
			r := a.ExecuteUICommand(a.pageExportRequest("catalog.select", cmdexec.Args{Repository: location}))
			expected := "other alias raw draft"
			if selectedDraft {
				expected = "selected alias raw draft"
			}
			if r.Status != "completed" || a.catalog.panel.Selected != source || a.catalog.panel.Drafts[source].Name != expected {
				t.Fatal("alias selection violated unique Source draft ownership", r.Status, r.Error)
			}
			if selectedDraft && a.catalog.panel.Drafts[location].Name != "other alias raw draft" {
				t.Fatal("canonical priority discarded conflicting raw input")
			}

		})
	}
}

func TestCatalogPanelAliasRestoreDoesNotRetargetNestedRepositoryInput(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	location := a.current().repo.Location()
	parent, child := "catalog/"+location+"/name", "catalog/"+location+"/nested/name"
	pos := inputPosition{Anchor: 1, Caret: 3}
	other := inputPosition{Anchor: 2, Caret: 5, Focused: true}
	a.resume.inputs = map[string]inputPosition{parent: pos, child: other}
	a.resume.restoreInputs = map[string]inputPosition{parent: pos, child: other}
	a.resume.focus = child
	a.resume.restoreFocus = child
	saved := catalogPanelState{State: catalogstate.State{Open: true, Selected: location}, Drafts: map[string]*catalogDraft{location: {Name: "parent raw"}}}
	a.installCatalogPanelSnapshot(saved)
	if a.resume.inputs["catalog/"+source+"/name"] != pos || a.resume.inputs[child] != other || a.resume.restoreInputs[child] != other || a.resume.focus != child || a.resume.restoreFocus != child {
		t.Fatal("parent alias captured another repository component identity")
	}
}
