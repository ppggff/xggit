package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/settings"
	"xggit/internal/logconsole"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
)

func TestTitlebarSettingsPublishSavedValuesAndKeepDraftsDetached(t *testing.T) {
	a, owner, _ := operationFixture(t)
	canceled := 0
	owner.undoRun.cancel = func() { canceled++ }
	defer func() { owner.undoRun.cancel = nil }()
	installSettingsViewFixture(a)
	zero := 0
	enabled := true
	editForm(a, func(f *preferences.Form) { f.ToolbarSlots = &zero })
	editForm(a, func(f *preferences.Form) { f.ActivityMotion = &enabled })
	beforeDraft := settingsForm(a)
	token := a.UIState().Layout.TitlebarToken
	r := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", `{"count":"5","projectionToken":"`+token+`"}`))
	facts := presentationFacts(r, "titlebar.settings.saved")
	if r.Status != "completed" || len(facts) != 1 || settings.TitlebarFact.In(facts[0].Before).Slots != 3 || settings.TitlebarFact.In(facts[0].After).Slots != 5 || a.UIState().Layout.ToolbarSlots != 5 || !reflect.DeepEqual(beforeDraft, settingsForm(a)) {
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
	settings.TitlebarFact.In(*r.Target).Slots = 1
	settings.TitlebarFact.In(facts[0].After).Motion = false
	if cached := mustUICommandResult(t, a, r.RequestID); settings.TitlebarFact.In(*cached.Target).Slots != 5 || !settings.TitlebarFact.In(presentationFacts(cached, "titlebar.settings.saved")[0].After).Motion {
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
			if first.Status != "completed" || len(facts) != 1 || settings.ToolbarUseFact.In(facts[0].After).CommandID != "operations.open" || settings.ToolbarUseFact.In(facts[0].After).Count != 1 || a.prefs.ToolbarUsage["operations.open"].Count != 1 || a.commands.Len() != 1 {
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
	e := a.commands.Execution(r.RequestID)
	a.coordinateToolbarUse(e, cmdkernel.Effect{Kind: "panel.opened", After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "operations", Visible: true})}}}, false)
	if len(a.prefs.ToolbarUsage) != 0 || a.commands.Len() != 1 {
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

func TestTitlebarUsageIsCountedOncePerCommand(t *testing.T) {
	a, _, q := diagnosticLifetimeFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.open", `{}`))
	e := a.commands.Execution(r.RequestID)
	shown := cmdkernel.Effect{Kind: "log.console.refreshed", After: cmdkernel.Target{Facts: cmdkernel.Facts{logs.ConsoleFact.Of(&logconsole.State{Open: true})}}}
	a.coordinateToolbarUse(e, shown, true)
	if r.Status != "accepted" || a.prefs.ToolbarUsage["diagnostics.open"].Count != 1 {
		t.Fatal(r.Status, a.prefs.ToolbarUsage)
	}
	awaitDiagnosticOwner(t, q)()
	a.coordinateToolbarUse(e, shown, true)
	if a.prefs.ToolbarUsage["diagnostics.open"].Count != 1 {
		t.Fatal("a command that has ended was counted")
	}
}

func TestTitlebarUsageNeedsTheWindowThatTheCommandOpens(t *testing.T) {
	panel := func(name string, visible bool) cmdkernel.Facts {
		return cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: name, Visible: visible})}
	}
	console := func(open bool) cmdkernel.Facts {
		return cmdkernel.Facts{logs.ConsoleFact.Of(&logconsole.State{Open: open})}
	}
	for _, c := range []struct {
		command, kind string
		after         cmdkernel.Facts
		used          bool
	}{
		{"operations.open", "panel.opened", panel("operations", true), true},
		{"operations.open", "panel.refreshed", panel("operations", true), true},
		{"operations.open", "panel.closed", panel("operations", true), false},
		{"operations.open", "panel.opened", panel("operations", false), false},
		{"operations.open", "panel.opened", panel("settings", true), false},
		{"operations.open", "panel.opened", nil, false},
		{"panel.close", "panel.opened", panel("operations", true), false},
		{"diagnostics.open", "log.console.opened", console(true), true},
		{"diagnostics.open", "log.console.opened", console(false), false},
		{"diagnostics.open", "log.console.opened", nil, false},
		{"diagnostics.open", "panel.opened", console(true), false},
	} {
		effect := cmdkernel.Effect{Kind: c.kind, After: cmdkernel.Target{Facts: c.after}}
		console := logs.ConsoleFact.In(effect.After)
		if got := settings.UseEffect(c.command, effect, console != nil && console.Open); got != c.used {
			t.Error(c.command, c.kind, got)
		}
	}
}
