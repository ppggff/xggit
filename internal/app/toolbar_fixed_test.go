package app

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"

	"github.com/egoist/mygo/ui"
)

func TestToolbarFixedLegacyMigrationAndDurableOrder(t *testing.T) {
	for _, slots := range []int{0, 1, 3, 5} {
		t.Run(string(rune('0'+slots)), func(t *testing.T) {
			t.Setenv("XGGIT_STATE_DIR", t.TempDir())
			uses := map[string]titlebar.Use{"settings.open": {Count: 8, Last: 1}, "diagnostics.open": {Count: 7, Last: 2}, "app.updates": {Count: 1, Last: 3}}
			raw, _ := json.Marshal(map[string]any{"ToolbarSlots": slots, "ToolbarUsage": uses})
			if err := os.WriteFile(prefPath(), raw, 0600); err != nil {
				t.Fatal(err)
			}
			a := &App{}
			a.load()
			legacy := titlebar.Rank(settings.OpenerIDs(), uses, slots)
			got := settings.Fixed(a.prefs.Values)
			if len(got) != len(legacy) {
				t.Fatal(got, legacy)
			}
			for i, v := range got {
				if v.ID != legacy[i].ID || v.Recent {
					t.Fatal(got, legacy)
				}
			}
			unchanged, _ := os.ReadFile(prefPath())
			if !bytes.Equal(raw, unchanged) || len(a.commands.order) != 0 {
				t.Fatal("load wrote preferences or replayed")
			}
			order := append([]string(nil), a.prefs.ToolbarOrder...)
			a.prefs.ToolbarUsage = map[string]titlebar.Use{"operations.open": {Count: 999, Last: 20}}
			a.save()
			b := &App{}
			b.load()
			if !reflect.DeepEqual(order, b.prefs.ToolbarOrder) || !reflect.DeepEqual(got, settings.Fixed(b.prefs.Values)) || b.prefs.ToolbarSlots != slots {
				t.Fatal("migration not durable")
			}
			b.prefs.ToolbarSlots = 5
			bigger := settings.Fixed(b.prefs.Values)
			for i, v := range bigger {
				if v.ID != order[i] {
					t.Fatal("slots changed order")
				}
			}
		})
	}
}

func TestToolbarRecentMenuUsesCommandAndPreservesPageAndDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	a.refreshTheme()
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "unsubmitted toolbar draft" })
	editSetting(a, "fontSize", "1e")
	beforeDraft := settingsForm(a)
	beforeNumbers := a.settings.State.Numbers(a.tr)
	before, _ := a.workspaceSnapshot()
	var state workspaceState
	json.Unmarshal(before, &state)
	fixed := a.UIState().Layout.ToolbarFixedActions
	// Seed prior genuine uses; the menu must execute the same command as the button.
	a.prefs.ToolbarUsage = map[string]titlebar.Use{"operations.open": {Count: 1, Last: 1}, "settings.open": {Count: 2, Last: 2}}
	if a.UIState().Layout.ToolbarRecentActions[0].ID != "settings.open" {
		t.Fatal("initial recent order")
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, 1100) }, 1100, 100)
	settleKeyboard(tt)
	if err := tt.Click("应用菜单"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("操作历史"); err != nil {
		t.Fatal(err)
	}
	r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "operations.open" || r.Status != "completed" || len(presentationFacts(r, "titlebar.usage.saved")) != 1 {
		t.Fatal(r)
	}
	if !reflect.DeepEqual(fixed, a.UIState().Layout.ToolbarFixedActions) || !reflect.DeepEqual(beforeDraft, settingsForm(a)) || !reflect.DeepEqual(beforeNumbers, a.settings.State.Numbers(a.tr)) {
		t.Fatal("shortcut/menu lost fixed order or draft")
	}
	after, _ := a.workspaceSnapshot()
	var stateAfter workspaceState
	json.Unmarshal(after, &stateAfter)
	if !reflect.DeepEqual(state.Sessions, stateAfter.Sessions) {
		t.Fatal("menu changed page reading or range")
	}
	recent := a.UIState().Layout.ToolbarRecentActions
	if len(recent) != 2 || recent[0].ID != "operations.open" || !recent[0].Recent {
		t.Fatal(recent)
	}
	recent[0].ID = "mutated"
	fixed[0].ID = "mutated"
	if a.UIState().Layout.ToolbarRecentActions[0].ID == "mutated" || a.UIState().Layout.ToolbarFixedActions[0].ID == "mutated" {
		t.Fatal("query aliases state")
	}
	// Zero means no fixed shortcuts, but menu navigation remains available.
	if r := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", `{"count":"0"}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if len(a.UIState().Layout.ToolbarFixedActions) != 0 || len(a.UIState().Layout.ToolbarRecentActions) != 2 {
		t.Fatal("zero slots removed menu")
	}
}
