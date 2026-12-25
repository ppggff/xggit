package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"

	"github.com/egoist/mygo/ui"
)

func TestCatalogPanelFormalTargetsActualSortAndDetachedProjection(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	c := a.catalog.Store().Snapshot()
	r := a.ExecuteUICommand(a.pageExportRequest("catalog.open", cmdexec.Args{}))
	if r.Status != "completed" || len(presentationFacts(r, "panel.opened")) != 1 || shownCatalog(a).Selected != "new" || shownCatalog(a).Drafts["new"] == nil || a.catalog.Slot().Busy {
		t.Fatal("open did not publish prepared defaults", r.Status, r.Error)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.select", cmdexec.Args{Repository: entry}))
	if r.Status != "completed" || shownCatalog(a).Selected != source || feature.PanelFact.In(*r.Target).Selected != source || a.catalog.Store().Snapshot().Revision != c.Revision {
		t.Fatal("selection used wrong target or persisted", r.Status)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.profile.select", cmdexec.Args{Kind: "connection", Target: "test-connection"}))
	if r.Status != "completed" || shownCatalog(a).ProfileSelected != "connection/test-connection" || feature.PanelFact.In(*r.Target).ProfileSelected != shownCatalog(a).ProfileSelected {
		t.Fatal("profile target missing", r.Status)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.section", cmdexec.Args{Mode: "executions"}))
	if r.Status != "completed" || shownCatalog(a).Section != "executions" || shownCatalog(a).ProfileDrafts["execution/new"] == nil {
		t.Fatal("section omitted prepared visible draft", r.Status)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("catalog.filter", cmdexec.Args{Query: cmdexec.Text("unsent query"), Mode: "favorites", Sort: "name"}))
	facts := presentationFacts(r, "catalog.sorted")
	if r.Status != "completed" || shownCatalog(a).Query != "unsent query" || shownCatalog(a).Mode != "favorites" || a.catalog.Store().Snapshot().Sort != "name" || len(facts) != 1 || feature.CatalogFact.In(facts[0].After).Sort != "name" || feature.CatalogFact.In(*r.Target) == nil || feature.CatalogFact.In(*r.Target).Sort != "name" {
		t.Fatal("sort request confused with actual save", r.Status, r.Error)
	}
	projection := a.catalogUIState()
	projection.Panel.Drafts[source].Name = "external mutation"
	if shownCatalog(a).Drafts[source].Name == "external mutation" {
		t.Fatal("draft projection leaked writable state")
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Panels.Catalog.Window != a.catalog.State.Shown() {
		t.Fatal("state embedding changed saved panel fields")
	}
}
func TestCatalogPanelSortSaveFailureLeavesWholePanelAndStoreUnchanged(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	before := a.catalogToken()
	state := a.catalog.State.Shown()
	catalog := a.catalog.Store().Snapshot()
	a.catalog.Store().Close()
	r := a.ExecuteUICommand(a.pageExportRequest("catalog.filter", cmdexec.Args{Query: cmdexec.Text("must not partially apply"), Mode: "archived", Sort: "name"}))
	if r.Status != "failed" || len(r.Receipts) != 0 || a.catalogToken() != before || a.catalog.State.Shown() != state || !reflect.DeepEqual(a.catalog.Store().Snapshot(), catalog) {
		t.Fatal("failed sort partially changed filter or catalog", r.Status, r.Error)
	}
}
func TestCatalogPanelCloseTaskOwnershipAndReopenABA(t *testing.T) {
	for _, owned := range []bool{true, false} {
		t.Run(map[bool]string{true: "panel", false: "application"}[owned], func(t *testing.T) {
			a, _, _ := draftCatalogFixture(t)
			openCatalogWindow(t, a)
			setCatalog(a, func(v *catalog.SavedWindow) { v.Query = "retained filter" })
			token := a.catalogToken()
			canceled := 0
			a.catalog.Verifying(owned)
			*a.catalog.Slot() = cmdexec.Slot{Busy: true, Seq: 7, Cancel: func() { canceled++ }}
			r := a.ExecuteUICommand(a.pageExportRequest("catalog.open", cmdexec.Args{Visible: cmdexec.Bool(false)}))
			if r.Status != "completed" || shownCatalog(a).Open || shownCatalog(a).Query != "retained filter" || (canceled == 1) != owned || a.catalog.Slot().Busy == owned || len(presentationFacts(r, "panel.closed")) != 1 {
				t.Fatal("close canceled unrelated work or discarded draft", r.Status)
			}
			if owned && len(presentationFacts(r, "task.cancel.requested")) != 1 {
				t.Fatal("owned task cancellation missing actual fact")
			}
			a.catalog.Slot().Stop()
			r = a.ExecuteUICommand(a.pageExportRequest("catalog.open", cmdexec.Args{}))
			if r.Status != "completed" {
				t.Fatal(r.Error)
			}
			r = a.ExecuteUICommand(a.pageExportRequest("catalog.filter", cmdexec.Args{Query: cmdexec.Text("stale"), ProjectionToken: token}))
			if r.Status != "rejected" || shownCatalog(a).Query != "retained filter" {
				t.Fatal("close/reopen reused old panel token", r.Status)
			}
		})
	}
}
func TestCatalogPanelGenericCloseUsesSameOwnershipAndFacts(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	canceled := 0
	a.catalog.Verifying(true)
	*a.catalog.Slot() = cmdexec.Slot{Busy: true, Seq: 3, Cancel: func() { canceled++ }}
	r := a.ExecuteUICommand(a.pageExportRequest("panel.close", cmdexec.Args{Panel: "catalog"}))
	if r.Status != "completed" || shownCatalog(a).Open || canceled != 1 || len(presentationFacts(r, "panel.closed")) != 1 || len(presentationFacts(r, "task.cancel.requested")) != 1 {
		t.Fatal("generic close bypassed catalog semantics", r.Status, r.Error)
	}
}
func TestCatalogPanelQueriesAndPaintingDoNotInitializeBusinessState(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.restorePanels()
	a.refreshTheme()
	restoreCatalog(a, catalog.SavedWindow{Window: catalog.Window{Open: true, Query: "no matches", Mode: "archived"}})
	before := a.catalogToken()
	roots := len(a.commands.order)
	if len(a.catalog.Home()) == 0 {
		t.Fatal("home inherited manager filter")
	}
	a.UIState()
	a.draftFormStates()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.catalogView(c) }, 1100, 800)
	tt.Frame()
	if a.catalogToken() != before || len(a.commands.order) != roots || len(shownCatalog(a).Drafts) != 0 || len(shownCatalog(a).ProfileDrafts) != 0 || shownCatalog(a).Selected != "" {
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
	original := catalog.SavedWindow{Window: catalog.Window{Open: true, Selected: entry, Query: "raw search"}, Drafts: map[string]*catalog.Draft{entry: {Name: "raw draft", Port: "2e"}}, ProfileDrafts: map[string]*connectionform.Draft{"connection/new": {Host: "raw host", Port: "unfinished"}}}
	roots := len(a.commands.order)
	catalog := a.catalog.Store().Snapshot()
	token := a.catalogToken()
	restoreCatalog(a, original)
	if shownCatalog(a).Selected != source || shownCatalog(a).Drafts[source].Name != "raw draft" || a.resume.inputs[newKey] != pos || a.resume.restoreInputs[newKey] != pos || a.resume.focus != newKey || a.resume.restoreFocus != newKey || a.keyboard.Waiting().Key != "" || len(a.commands.order) != roots || a.catalogToken() == token || !reflect.DeepEqual(a.catalog.Store().Snapshot(), catalog) {
		t.Fatal("snapshot lost draft/input or submitted an action")
	}
	original.Drafts[entry].Name = "external mutation"
	original.ProfileDrafts["connection/new"].Host = "external mutation"
	if shownCatalog(a).Drafts[source].Name == "external mutation" || shownCatalog(a).ProfileDrafts["connection/new"].Host == "external mutation" {
		t.Fatal("snapshot shared writable drafts")
	}
}
func TestCatalogPanelMissingPlanFailsClosed(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: newCommandRequestID(), CommandID: "catalog.open"}, &auxiliaryIntent{})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.applyAuxiliary(e); err == nil || len(e.Kernel.Result.Receipts) != 0 || shownCatalog(a).Open {
		t.Fatal("missing panel plan silently succeeded")
	}

}

func TestCatalogPanelSaveFailureIsVisibleWithoutFakingJobOrSavingNotice(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.restorePanels()
	openCatalogWindow(t, a)
	a.refreshTheme()
	a.catalog.Store().Close()
	state := a.catalog.State.Shown()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.catalogView(c) }, 1100, 800)
	if err := tt.Click(a.tr("仓库排序")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(a.tr("名称")); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.Status != "failed" || a.catalogProblem() == "" || a.catalog.Slot().Err != "" || a.catalog.Slot().Busy || a.catalog.State.Shown() != state || a.catalogUIState().InteractionError != r.Error.Message {
		t.Fatal("failure feedback missing or changed business task", r.Status)
	}
	tt.Frame()
	if _, ok := tt.Find(a.tr("仓库管理操作失败：") + r.Error.Message); !ok {
		t.Fatal("failure hidden behind modal")
	}
	saved := a.catalog.Saved(a.catalogHost()).Catalog
	restoreCatalog(a, saved)
	if a.catalogProblem() != "" || a.catalogUIState().InteractionError != "" {
		t.Fatal("restoration revived temporary interaction failure")
	}
}

func TestCatalogPanelRestorePreservesSelectedAliasBeforeOtherRawDrafts(t *testing.T) {
	for _, selectedDraft := range []bool{true, false} {
		t.Run(map[bool]string{true: "selected-raw", false: "selected-default"}[selectedDraft], func(t *testing.T) {
			a, entry, source := draftCatalogFixture(t)
			location := a.current().repo.Location()
			drafts := map[string]*catalog.Draft{location: {Name: "other alias raw draft"}}
			if selectedDraft {
				drafts[entry] = &catalog.Draft{Name: "selected alias raw draft"}
			}
			saved := catalog.SavedWindow{Window: catalog.Window{Open: true, Selected: entry}, Drafts: drafts}
			restoreCatalog(a, saved)
			_, shown := a.catalog.Draft(shownCatalog(a).Selected)
			if selectedDraft && shown.Name != "selected alias raw draft" || !selectedDraft && shown.Name == "other alias raw draft" || shownCatalog(a).Drafts[location].Name != "other alias raw draft" {
				t.Fatal("restore chose an unselected alias or lost hidden raw text", shown.Name)
			}
			r := a.ExecuteUICommand(a.pageExportRequest("catalog.select", cmdexec.Args{Repository: location}))
			expected := "other alias raw draft"
			if selectedDraft {
				expected = "selected alias raw draft"
			}
			if r.Status != "completed" || shownCatalog(a).Selected != source || shownCatalog(a).Drafts[source].Name != expected {
				t.Fatal("alias selection violated unique Source draft ownership", r.Status, r.Error)
			}
			if selectedDraft && shownCatalog(a).Drafts[location].Name != "other alias raw draft" {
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
	saved := catalog.SavedWindow{Window: catalog.Window{Open: true, Selected: location}, Drafts: map[string]*catalog.Draft{location: {Name: "parent raw"}}}
	restoreCatalog(a, saved)
	if a.resume.inputs["catalog/"+source+"/name"] != pos || a.resume.inputs[child] != other || a.resume.restoreInputs[child] != other || a.resume.focus != child || a.resume.restoreFocus != child {
		t.Fatal("parent alias captured another repository component identity")
	}
}
