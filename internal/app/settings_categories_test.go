package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/settingsview"
)

func TestSettingsCategorySwitchPreservesSharedDraftAndInvalidInput(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	prefs := cmdkernel.Key(a.prefs)
	tt := ui.NewTester(a.settingsView, 900, 700)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("阅读与 Diff")
	a.editSetting("font", "待保存字体", "test")
	a.editSetting("fontSize", "1e", "test")
	before := cloneReadingPrefs(a.settingsDraft)
	numbers := a.settingsNumbers()
	tt.Frame()
	click("诊断")
	if a.settingsFormState().Category != "diagnostics" || !reflect.DeepEqual(before, a.settingsDraft) || !reflect.DeepEqual(numbers, a.settingsNumbers()) {
		t.Fatal("category switch changed hidden drafts")
	}
	a.editSetting("logDays", "30", "test")
	tt.Frame()
	var disabled bool
	_ = ui.NewTester(func(c *ui.Context) { disabled = a.settingsProjection(c).model.Values().SaveDisabled }, 900, 700)
	if !disabled {
		t.Fatal("hidden invalid number no longer blocks save")
	}
	click("通用与外观")
	click("阅读与 Diff")
	if a.settingsNumbers()["fontSize"].Text != "1e" || a.settingsDraft.Font != "待保存字体" || a.settingsDraft.Diagnostics.Days != 30 || cmdkernel.Key(a.prefs) != prefs {
		t.Fatal("cross-category edits lost or applied")
	}
	a.editSetting("fontSize", "17", "test")
	tt.Frame()
	click("仓库与加载")
	a.editSetting("autoHistoryLimit", "-", "test")
	tt.Frame()
	click("通用与外观")
	_ = ui.NewTester(func(c *ui.Context) {
		v := a.settingsProjection(c).model.Values()
		if !v.SaveDisabled || v.ValidationMessage == "" {
			t.Fatal("hidden validation not exposed")
		}
	}, 900, 700)
	if a.settingsDraft.autoLimitText != "-" {
		t.Fatal("invalid raw limit normalized")
	}
}

func TestSettingsCategoryCommandRestoreAndAtomicRejection(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	a.editSetting("font", "restart draft", "test")
	a.editSetting("fontSize", "-", "test")
	token := a.settingsFormState().Token
	r := a.submitSettingsEdit("test", settingsEditRequest{Category: "reading", ProjectionToken: token})
	if r.Status != "completed" || a.settingsFormState().Token == token {
		t.Fatal(r)
	}
	before := a.settingsFormState()
	for _, req := range []settingsEditRequest{{Category: "missing"}, {Category: "general", Fields: []cmdexec.FormField{{Name: "font", Value: "bad"}}}, {Category: "general", ProjectionToken: token}} {
		r = a.submitSettingsEdit("test", req)
		if r.Status != "rejected" || !reflect.DeepEqual(before, a.settingsFormState()) {
			t.Fatal("invalid switch published", r)
		}
	}
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if b.settingsFormState().Category != "reading" || b.settingsDraft.Font != "restart draft" || b.settingsNumbers()["fontSize"].Text != "-" || len(b.commands.order) != 0 {
		t.Fatal("restore changed category/draft or replayed")
	}
	old := saved.Panels
	old.SettingsCategory = ""
	c := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &old}}
	c.restorePanels()
	if c.settingsFormState().Category != "general" {
		t.Fatal("legacy snapshot default")
	}
}

func TestSettingsCategoryAllDeclaredFieldsHaveExactlyOneCategory(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	known := map[string]bool{}
	for _, c := range settingsview.Categories() {
		known[c.Value] = true
	}
	_ = ui.NewTester(func(c *ui.Context) {
		for _, f := range a.settingsProjection(c).model.Fields() {
			if !known[settingsview.FieldCategory(f.Name)] {
				t.Fatal(f.Name)
			}
		}
	}, 900, 700)
}
