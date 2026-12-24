package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/titlebar"
)

func TestTitlebarSettingsPublishSavedValuesAndKeepDraftsDetached(t *testing.T) {
	a, owner, _ := operationFixture(t)
	canceled := 0
	owner.undo.cancel = func() { canceled++ }
	defer func() { owner.undo.cancel = nil }()
	installSettingsViewFixture(a)
	zero := 0
	enabled := true
	a.settingsDraft.ToolbarSlots = &zero
	a.settingsDraft.ActivityMotion = &enabled
	beforeDraft := cloneReadingPrefs(a.settingsDraft)
	token := a.UIState().Layout.TitlebarToken
	r := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", `{"count":"5","projectionToken":"`+token+`"}`))
	facts := presentationFacts(r, "titlebar.settings.saved")
	if r.Status != "completed" || len(facts) != 1 || titlebarFact.In(facts[0].Before).Slots != 3 || titlebarFact.In(facts[0].After).Slots != 5 || a.UIState().Layout.ToolbarSlots != 5 || !reflect.DeepEqual(beforeDraft, a.settingsDraft) {
		t.Fatal(r.Status, r.Error)
	}
	if canceled != 0 {
		t.Fatal("application preferences canceled unrelated repository Undo")
	}
	stored, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	var p prefs
	if err = json.Unmarshal(stored, &p); err != nil || p.ToolbarSlots != 5 {
		t.Fatal("settings receipt without actual save", err)
	}
	titlebarFact.In(*r.Target).Slots = 1
	titlebarFact.In(facts[0].After).Motion = false
	if cached := mustUICommandResult(t, a, r.RequestID); titlebarFact.In(*cached.Target).Slots != 5 || !titlebarFact.In(presentationFacts(cached, "titlebar.settings.saved")[0].After).Motion {
		t.Fatal("query mutated saved facts")
	}
	if rejected := a.ExecuteUICommand(a.pageCommandRequest("activity.configure", `{"enabled":false,"projectionToken":"`+token+`"}`)); rejected.Status != "rejected" || a.prefs.ActivityMotionDisabled {
		t.Fatal("old configuration token applied")
	}
	noop := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", `{"count":"5"}`))
	if noop.Status != "completed" || len(presentationFacts(noop, "titlebar.settings.saved")) != 0 {
		t.Fatal("no-op fabricated save")
	}
	after, _ := os.ReadFile(prefPath())
	if !bytes.Equal(stored, after) {
		t.Fatal("no-op wrote settings")
	}
	if err = a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "toolbar.configure"}}); err == nil {
		t.Fatal("missing settings contract accepted")
	}

}

func TestTitlebarPreparedSettingsCannotReplaceNewPreferences(t *testing.T) {
	a, _, _ := operationFixture(t)
	enabled := false
	v, err := a.resolveTitlebarSettings("activity.configure", cmdexec.Args{Enabled: &enabled})
	if err != nil {
		t.Fatal(err)
	}
	enabled = true
	if v.titlebar.after.Motion {
		t.Fatal("preparation borrowed caller boolean")
	}
	e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: "prepared-titlebar", CommandID: "activity.configure"}, v)
	if err != nil {
		t.Fatal(err)
	}
	a.prefs.FontSize++
	if err = a.applyAuxiliary(e); err == nil || a.prefs.ActivityMotionDisabled || len(e.Kernel.Result.Receipts) != 0 {
		t.Fatal("old prepared preferences replaced newer value")
	}
	e.Kernel.Cancel("fixture_done", "done")
	if v.titlebar != nil {
		t.Fatal("terminal retained whole writable preferences")
	}
}

func TestTitlebarUsagePublishesActualSameExecutionFactsWithoutHistory(t *testing.T) {
	for _, recording := range []bool{true, false} {
		t.Run(map[bool]string{true: "recorded", false: "unrecorded"}[recording], func(t *testing.T) {
			a, _, _ := operationFixture(t)
			if !recording {
				a.actions.SetEnabled(false)
				a.prefs.OperationsDisabled = true
			}
			first := a.ExecuteUICommand(a.pageCommandRequest("operations.open", `{}`))
			facts := presentationFacts(first, "titlebar.usage.saved")
			if first.Status != "completed" || len(facts) != 1 || toolbarUseFact.In(facts[0].After).CommandID != "operations.open" || toolbarUseFact.In(facts[0].After).Count != 1 || a.prefs.ToolbarUsage["operations.open"].Count != 1 || len(a.commands.order) != 1 {
				t.Fatal("missing original-root use fact", first.Status, first.Error)
			}
			for _, receipt := range first.Receipts {
				if receipt.ExecutionID != first.RequestID {
					t.Fatal("usage created unrelated user root")
				}
			}
			second := a.ExecuteUICommand(a.pageCommandRequest("operations.open", `{}`))
			if len(presentationFacts(second, "panel.opened")) != 0 || len(presentationFacts(second, "panel.refreshed")) != 0 {
				t.Fatal("fixture expected no-op opening")
			}
			if len(presentationFacts(second, "titlebar.usage.saved")) != 0 || a.prefs.ToolbarUsage["operations.open"].Count != 1 {
				t.Fatal("handler/no-op counted as actual use", second.Status, second.Error)
			}
			query := a.ExecuteUICommand(a.pageCommandRequest("ui.state", `{}`))
			if query.Status != "completed" || a.prefs.ToolbarUsage["operations.open"].Count != 1 {
				t.Fatal("query learned use")
			}
			stored, _ := os.ReadFile(prefPath())
			var p prefs
			if json.Unmarshal(stored, &p) != nil || !reflect.DeepEqual(p.ToolbarUsage, a.prefs.ToolbarUsage) {
				t.Fatal("usage receipt without actual saved map")
			}
		})
	}
}

func TestTitlebarUsageSaveFailureKeepsPrimaryFactAndDoesNotRetry(t *testing.T) {
	a, _, _ := operationFixture(t)
	storedPath := prefPath()
	if err := a.persistPrefs(a.prefs); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(storedPath)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	r := a.ExecuteUICommand(a.pageCommandRequest("operations.open", `{}`))
	if r.Status != "failed" || r.Error.Code != "settings_save_failed" || !a.operations.State.Open() || len(presentationFacts(r, "panel.opened")) != 1 || len(presentationFacts(r, "titlebar.usage.saved")) != 0 || len(a.prefs.ToolbarUsage) != 0 {
		t.Fatal("save failure lost primary fact or applied failed statistics", r.Status, r.Error)
	}
	after, _ := os.ReadFile(storedPath)
	if !bytes.Equal(before, after) {
		t.Fatal("failed statistics changed saved settings")
	}
	// A later effect/query cannot silently retry the failed companion save.
	e := a.commands.executions[r.RequestID]
	a.coordinateToolbarUse(e, cmdkernel.Effect{Kind: "panel.opened", After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "operations", Visible: true})}}})
	if len(a.prefs.ToolbarUsage) != 0 || len(a.commands.order) != 1 {
		t.Fatal("terminal callback retried companion")
	}
}

func TestTitlebarSettingsSaveFailureReportsAppliedValue(t *testing.T) {
	a, _, _ := operationFixture(t)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	r := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", `{"count":"5"}`))
	value, ok := r.Data.(titlebar.Configuration)
	if r.Status != "failed" || r.Error.Code != "settings_save_failed" || !ok || value.Slots != 3 || a.prefs.ToolbarSlots != 3 || len(presentationFacts(r, "titlebar.settings.saved")) != 0 {
		t.Fatal("failed save reported candidate as applied", r.Status, r.Error, r.Data)
	}
}

func TestTitlebarAsyncOpenSaveFailureSettlesReadWithoutRetryingUsage(t *testing.T) {
	a, store, q := diagnosticLifetimeFixture(t)
	_, finish := store.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	good := os.Getenv("XGGIT_STATE_DIR")
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.open", `{}`))
	if r.Status != "accepted" || r.Error == nil || r.Error.Code != "settings_save_failed" || len(presentationFacts(r, "log.console.refreshed")) != 1 || len(presentationFacts(r, "titlebar.usage.saved")) != 0 || len(a.prefs.ToolbarUsage) != 0 {
		t.Fatal("async companion failure lost actual open", r.Status, r.Error)
	}
	late := awaitDiagnosticOwner(t, q)
	// The save destination is fixed before the old read arrives. This root must
	// still settle its original failure without silently learning another use.
	t.Setenv("XGGIT_STATE_DIR", good)
	late()
	got := mustUICommandResult(t, a, r.RequestID)
	if got.Status != "failed" || got.Error.Code != "settings_save_failed" || len(presentationFacts(got, "log.snapshot.loaded")) != 1 || len(presentationFacts(got, "titlebar.usage.saved")) != 0 || len(a.prefs.ToolbarUsage) != 0 {
		t.Fatal("read swallowed save failure or retried statistics", got.Status, got.Error)
	}
	next := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.open", `{}`))
	awaitDiagnosticOwner(t, q)()
	next = mustUICommandResult(t, a, next.RequestID)
	if next.Status != "completed" || len(presentationFacts(next, "titlebar.usage.saved")) != 1 || a.prefs.ToolbarUsage["diagnostics.open"].Count != 1 {
		t.Fatal("explicit next intent did not save exactly one use", next.Status, next.Error)
	}
}
