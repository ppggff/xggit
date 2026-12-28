package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/workspace"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"

	"github.com/egoist/mygo/ui"
)

func TestCLIUsageDraftSaveCopyAndDisable(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	a.uiPost = func(f func()) { f() }
	t.Cleanup(func() { a.automation.server.Close() })
	if a.automationState().UsageRecording || defaults().CLIUsageRecording {
		t.Fatal("usage default")
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	submitSettings(a, settings.Edit{Category: "connection"})
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "automationEnabled", Value: "true"}, {Name: "cliUsageRecording", Value: "true"}}})
	if a.automationState().UsageRecording || a.automation.server != nil {
		t.Fatal("draft started recording")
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
	if settingsForm(b).CLIUsageRecording == nil || !*settingsForm(b).CLIUsageRecording || b.prefs.CLIUsageRecording || b.automation.server != nil || b.commands.Len() != 0 {
		t.Fatal("restoring the draft lost or applied it")
	}
	a.resume = nil
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	data, err := os.ReadFile(prefPath())
	var pref prefs
	if err != nil || json.Unmarshal(data, &pref) != nil || !pref.CLIUsageRecording || !a.automationState().UsageActive {
		t.Fatal("missing saved preference", err, a.automationState())
	}
	d, err := automation.ReadDiscoveryFile(automation.DiscoveryPath(automationDirectory()))
	if err != nil {
		t.Fatal(err)
	}
	automation.ReportUsage(t.Context(), d, automation.UsageEvent{Command: "file read", Result: "path_unavailable", DurationMS: 17})
	if a.automationState().UsageCount != 1 {
		t.Fatal("missing event")
	}
	for _, tc := range []struct{ locale, copy string }{{"zh-Hans", "复制使用报告"}, {"en", "Copy usage report"}} {
		a.prefs.Language = tc.locale
		a.refreshTheme()
		auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
		submitSettings(a, settings.Edit{Category: "connection"})
		tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.managementView(c) }, 530, 590)
		tt.SetLocale(tc.locale)
		settleKeyboard(tt)
		if err := tt.Click(tc.copy); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		var report automation.UsageReport
		if json.Unmarshal([]byte(tt.Clipboard()), &report) != nil || report.Failures != 1 || len(report.Entries) != 1 || report.Entries[0].Command != "file read" || strings.Contains(tt.Clipboard(), d.Instance) {
			t.Fatal("wrong report", tt.Texts())
		}
		auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	editSetting(a, "cliUsageRecording", "false")
	if !a.automationState().UsageActive {
		t.Fatal("draft stopped recording")
	}
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	if state := a.automationState(); state.UsageRecording || state.UsageActive || state.UsageCount != 0 || !state.Running {
		t.Fatal(state)
	}
	if _, err := a.resolveClipboard(clipboard.Request{Kind: "cli-usage"}); err == nil {
		t.Fatal("report still available")
	}
}
