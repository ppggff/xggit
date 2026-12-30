package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"

	"github.com/egoist/mygo/ui"
)

func TestReportClearFailureKeepsPreviewAndCollection(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	a.uiPost = func(f func()) { f() }
	t.Cleanup(func() { a.automation.server.Close() })
	open := func() {
		auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
		submitSettings(a, settings.Edit{Category: "connection"})
	}
	open()
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{
		{Name: "automationEnabled", Value: "true"}, {Name: "cliFeedback", Value: "true"},
	}})
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	open()
	id, _ := a.cliInstance()
	send := func(message string) {
		t.Helper()
		if _, err := automation.SendFeedback(t.Context(), automationDirectory(), id, automation.Feedback{Kind: "missing", Problem: message}); err != nil {
			t.Fatal(err)
		}
	}
	send("first question")
	auxiliaryRun(t, a, "automation.report", actionExample{Kind: "show"})
	s := a.automation.server
	rev := s.ReportRevision()
	file := automation.DiscoveryPath(automationDirectory())
	if err := os.Rename(file, file+".held"); err != nil {
		t.Fatal(err)
	}
	clear := func() cmdexec.Result {
		return a.ExecuteUICommand(a.pageCommandRequest("automation.report", `{"kind":"clear"}`))
	}
	failed := clear()
	if err := os.Rename(file+".held", file); err != nil {
		t.Fatal(err)
	}
	if failed.Status != "failed" || failed.Error == nil || len(failed.Receipts) != 0 {
		t.Fatal("failed clear reported an effect", failed.Status)
	}
	if v := a.automationState(); !v.ReportVisible || !v.FeedbackActive || !v.FeedbackEnabled || v.FeedbackCount != 1 ||
		s.ReportRevision() != rev || !strings.Contains(a.cliReportPreview(), "first question") {
		t.Fatal("failed clear changed the live report", v.ReportVisible, v.FeedbackActive, v.FeedbackCount)
	}
	send("second question")
	if len(s.UsageReport().Feedback) != 2 {
		t.Fatal("restored endpoint lost its collection period")
	}
	done := clear()
	if v := a.automationState(); done.Status != "completed" || len(done.Receipts) != 1 || v.ReportVisible || !v.FeedbackActive || v.FeedbackCount != 0 {
		t.Fatal("failed to retry clear", done.Status, len(done.Receipts))
	}
}

func TestCLIFeedbackSettingsAndLocalReport(t *testing.T) {
	for _, tc := range []struct{ lang, button, hide, copy, clear, note string }{
		{"zh-Hans", "查看报告", "收起报告", "复制使用报告", "清空记录", "提交本机反馈"},
		{"en", "View report", "Hide report", "Copy usage report", "Clear records", "send local feedback"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			a, _, _ := collaborationFixture(t)
			a.uiPost = func(f func()) { f() }
			t.Cleanup(func() { a.automation.server.Close() })
			a.prefs.Language = tc.lang
			a.refreshTheme()
			open := func() {
				auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
				submitSettings(a, settings.Edit{Category: "connection"})
			}
			open()
			tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.managementView(c) }, 530, 590)
			tt.SetLocale(tc.lang)
			settleKeyboard(tt)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err, tt.Texts())
				}
				tt.Frame()
			}
			copyRun(t, a, actionExample{Kind: "cli-ai"})
			if strings.Contains(tt.Clipboard(), tc.note) || a.automationState().FeedbackEnabled {
				t.Fatal("feedback on by default")
			}
			auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "automationEnabled", Value: "true"}, {Name: "cliFeedback", Value: "true"}}})
			if a.prefs.CLIFeedback || a.automation.server != nil {
				t.Fatal("draft applied")
			}
			a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
			data, err := a.workspaceSnapshot()
			var saved workspaceState
			if err != nil || json.Unmarshal(data, &saved) != nil {
				t.Fatal("snapshot")
			}
			b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
			b.restorePanels()
			if settingsForm(b).CLIFeedback == nil || !*settingsForm(b).CLIFeedback || b.prefs.CLIFeedback || b.automation.server != nil || b.commands.Len() != 0 {
				t.Fatal("draft replayed or lost")
			}
			a.resume = nil
			auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
			if st := a.automationState(); !st.FeedbackActive || !st.FeedbackEnabled || st.UsageActive {
				t.Fatal(st)
			}
			copyRun(t, a, actionExample{Kind: "cli-ai"})
			if !strings.Contains(tt.Clipboard(), tc.note) {
				t.Fatal("no handoff note")
			}
			id, _ := a.cliInstance()
			const text = "A required comparison is unavailable"
			if _, err := automation.SendFeedback(t.Context(), automationDirectory(), id, automation.Feedback{Kind: "missing", Problem: text}); err != nil {
				t.Fatal(err)
			}
			open()
			settleKeyboard(tt)
			click(tc.button)
			if !a.automationState().ReportVisible || !strings.Contains(strings.Join(tt.Texts(), " "), text) {
				t.Fatal("preview unavailable", tt.Texts(), a.error)
			}
			click(tc.copy)
			var report automation.UsageReport
			if json.Unmarshal([]byte(tt.Clipboard()), &report) != nil || len(report.Feedback) != 1 || !report.TextIsUntrusted {
				t.Fatal("copy")
			}
			click(tc.hide)
			if a.automationState().ReportVisible {
				t.Fatal("still visible")
			}
			if r := a.ExecuteUICommand(a.pageCommandRequest("automation.report", `{"kind":"clear"}`)); r.Error == nil {
				t.Fatal("cleared without preview")
			}
			click(tc.button)
			click(tc.clear)
			if st := a.automationState(); st.ReportVisible || st.FeedbackCount != 0 || !st.FeedbackActive {
				t.Fatal("clear failed", st, a.error)
			}
			if !strings.Contains(tt.Clipboard(), text) {
				t.Fatal("changed clipboard")
			}
			editSetting(a, "cliFeedback", "false")
			auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
			if a.automationState().FeedbackActive {
				t.Fatal("still enabled")
			}
		})
	}
}
