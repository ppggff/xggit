package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/workspace"
	"xggit/internal/settingsview"

	"github.com/egoist/mygo/ui"
)

func TestSettingsCategorySwitchPreservesSharedDraftAndInvalidInput(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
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
	editSetting(a, "font", "待保存字体")
	editSetting(a, "fontSize", "1e")
	before := settingsForm(a)
	numbers := a.settings.State.Numbers(a.tr)
	tt.Frame()
	click("诊断")
	if a.settings.Report(a.settingsHost()).Category != "diagnostics" || !reflect.DeepEqual(before, settingsForm(a)) || !reflect.DeepEqual(numbers, a.settings.State.Numbers(a.tr)) {
		t.Fatal("category switch changed hidden drafts")
	}
	editSetting(a, "logDays", "30")
	tt.Frame()
	var disabled bool
	_ = ui.NewTester(func(c *ui.Context) { disabled = a.settingsFrame(c).model.Values().SaveDisabled }, 900, 700)
	if !disabled {
		t.Fatal("hidden invalid number no longer blocks save")
	}
	click("通用与外观")
	click("阅读与 Diff")
	if a.settings.State.Numbers(a.tr)["fontSize"].Text != "1e" || settingsForm(a).Font != "待保存字体" || settingsForm(a).Diagnostics.Days != 30 || cmdkernel.Key(a.prefs) != prefs {
		t.Fatal("cross-category edits lost or applied")
	}
	editSetting(a, "fontSize", "17")
	tt.Frame()
	click("仓库与加载")
	editSetting(a, "autoHistoryLimit", "-")
	tt.Frame()
	click("通用与外观")
	_ = ui.NewTester(func(c *ui.Context) {
		v := a.settingsFrame(c).model.Values()
		if !v.SaveDisabled || v.ValidationMessage == "" {
			t.Fatal("hidden validation not exposed")
		}
	}, 900, 700)
	if a.settings.State.LimitText() != "-" {
		t.Fatal("invalid raw limit normalized")
	}
}

func TestSettingsCategoryCommandRestoreAndAtomicRejection(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	editSetting(a, "font", "restart draft")
	editSetting(a, "fontSize", "-")
	token := a.settings.Report(a.settingsHost()).Token
	r := submitSettings(a, settings.Edit{Category: "reading", Token: token})
	if r.Status != "completed" || a.settings.Report(a.settingsHost()).Token == token {
		t.Fatal(r)
	}
	before := a.settings.Report(a.settingsHost())
	for _, req := range []settings.Edit{{Category: "missing"}, {Category: "general", Fields: []settings.Field{{Name: "font", Value: "bad"}}}, {Category: "general", Token: token}} {
		r = submitSettings(a, req)
		if r.Status != "rejected" || !reflect.DeepEqual(before, a.settings.Report(a.settingsHost())) {
			t.Fatal("invalid switch published", r)
		}
	}
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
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
	if b.settings.Report(b.settingsHost()).Category != "reading" || settingsForm(b).Font != "restart draft" || b.settings.State.Numbers(b.tr)["fontSize"].Text != "-" || b.commands.Len() != 0 {
		t.Fatal("restore changed category/draft or replayed")
	}
	old := saved.Panels
	old.SettingsCategory = ""
	c := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &old}}
	c.restorePanels()
	if c.settings.Report(c.settingsHost()).Category != "general" {
		t.Fatal("legacy snapshot default")
	}
}

func TestSettingsCategoryAllDeclaredFieldsHaveExactlyOneCategory(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	known := map[string]bool{}
	for _, c := range settingsview.Categories() {
		known[c.Value] = true
	}
	_ = ui.NewTester(func(c *ui.Context) {
		for _, f := range a.settingsFrame(c).model.Fields() {
			if !known[settingsview.FieldCategory(f.Name)] {
				t.Fatal(f.Name)
			}
		}
	}, 900, 700)
}
