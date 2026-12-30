package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"
	"xggit/internal/settingsui"

	"github.com/egoist/mygo/ui"
)

func TestReportCaptureDoesNotShareOrReplaceOtherOwners(t *testing.T) {
	candidate := &navCandidate{Kind: "command", Command: "clipboard.copy"}
	source := UICommandRequest{Version: UICommandSchema, ID: "clipboard.copy", capture: &commandCapture{candidate: candidate}}
	first := bindReport(automation.ReportVersion{Listener: 1, Revision: 2})
	second := bindReport(automation.ReportVersion{Listener: 1, Revision: 3})
	report := source.withReport(first)
	newer := report.withReport(second)
	if source.capturedReport().bound || report.capturedReport() != first || newer.capturedReport() != second ||
		report.capture.candidate != candidate || newer.capture.candidate != candidate {
		t.Fatal("binding another report mutated the original request or lost the navigation guard")
	}
	raw, err := json.Marshal(report)
	var decoded UICommandRequest
	if err != nil || json.Unmarshal(raw, &decoded) != nil || decoded.ID != source.ID || decoded.capture != nil {
		t.Fatal("exported a local-only capture", err)
	}
	newer.sequence = &sequenceInvocation{run: &commandSequenceRun{report: first}}
	if newer.capturedReport() != first {
		t.Fatal("the outer invocation must own the observation")
	}
}

func TestReportGesturesKeepTheOriginalRecordsAcrossEntryPoints(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	a.uiPost = func(f func()) { f() }
	t.Cleanup(func() { a.automation.server.Close() })
	open := func() {
		auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
		submitSettings(a, settings.Edit{Category: "connection"})
	}
	open()
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "automationEnabled", Value: "true"}, {Name: "cliFeedback", Value: "true"}}})
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	id, _ := a.cliInstance()
	send := func(msg string) {
		t.Helper()
		if _, err := automation.SendFeedback(t.Context(), automationDirectory(), id, automation.Feedback{Kind: "missing", Problem: msg}); err != nil {
			t.Fatal(err)
		}
	}
	send("first observation")
	open()
	auxiliaryRun(t, a, "automation.report", actionExample{Kind: "show"})
	tt := ui.NewTester(a.view, 1260, 920)
	click := func(label string, mid func()) {
		t.Helper()
		settleKeyboard(tt)
		b, ok := tt.Find(label)
		if !ok {
			t.Fatal("missing control", label)
		}
		x, y := b.X+b.W/2, b.Y+b.H/2
		tt.Press(x, y)
		if mid != nil {
			mid()
		}
		tt.Release(x, y)
		settleKeyboard(tt)
	}
	stale := func(label, msg string, frame bool) {
		t.Helper()
		n, before := a.commands.Len(), tt.Clipboard()
		count := a.automation.server.ReportState().Notes
		click(label, func() {
			send(msg)
			if frame {
				tt.Frame()
			}
		})
		if a.commands.Len() != n || tt.Clipboard() != before || a.automation.server.ReportState().Notes != count+1 {
			t.Fatal("old click consumed new records", label, msg)
		}
	}
	var first settingsFrame
	_ = ui.NewTester(func(c *ui.Context) { first = a.settingsFrame(c) }, 620, 720)
	v := first.model.Values()
	stale("清空记录", "during clear", false)
	stale("复制使用报告", "during copy", true)
	action := settingsui.Action{Kind: settingsui.UsageReport, Value: "clear", Scene: v.Scene, Source: "button"}
	action.Token = action.Gesture(v)
	if err := a.consumeSettingsReport(first, settingsui.Report{Actions: []settingsui.Action{action}}); err == nil || !a.cliReportVisible() || a.automation.server.ReportState().Notes != 3 {
		t.Fatal("stale delivery used the new report", err)
	}
	click("复制使用报告", nil)
	if !strings.Contains(tt.Clipboard(), "during copy") {
		t.Fatal("fresh settings copy failed")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})

	// Use the same saved catalog for direct, nested and input-bound copies.
	a.commandBook.Book = a.commandBook.Load([]json.RawMessage{
		[]byte(`{"id":"user.copy","kind":"preset","name":"copy","version":1,"revision":1,"steps":[{"id":"one","command":"clipboard.copy","version":1,"arguments":{"kind":"cli-usage"}}]}`),
		[]byte(`{"id":"user.nested","kind":"composite","name":"nested","version":1,"revision":1,"steps":[{"id":"one","command":"user.copy","version":1,"arguments":{}}]}`),
		[]byte(`{"id":"user.bound","kind":"composite","name":"bound","version":1,"revision":1,"parameters":[{"name":"subject","type":"string","required":true,"enum":["cli-usage","hash"]}],"steps":[{"id":"one","command":"clipboard.copy","version":1,"arguments":{},"bindings":[{"argument":"kind","source":"input","input":"subject"}]}]}`),
		[]byte(`{"id":"user.wait","kind":"composite","name":"wait","version":1,"revision":1,"steps":[{"id":"read","command":"history.search","version":1,"arguments":{"query":"First","kind":"message"}},{"id":"copy","command":"user.copy","version":1,"arguments":{}}]}`),
	}, "reports", commandSchemas())
	for i, target := range []string{"clipboard.copy", "user.copy", "user.nested", "user.bound"} {
		form := formExample{Target: target}
		switch target {
		case "clipboard.copy":
			form.Fields = []cmdexec.FormField{{Name: "kind", Value: "cli-usage"}}
		case "user.bound":
			form.Fields = []cmdexec.FormField{{Name: "subject", Value: "cli-usage"}}
		}
		openTestPanel(t, a, "commands.open", form)
		msg := fmt.Sprintf("after press %d", i)
		stale("执行命令", msg, i%2 == 0)
		click("执行命令", nil)
		if !strings.Contains(tt.Clipboard(), msg) || a.commandPanel.result.Status != "completed" {
			t.Fatal("fresh copy failed", target, a.commandPanel.result.Error)
		}
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "user.bound", Fields: []cmdexec.FormField{{Name: "subject", Value: "hash"}}})
	click("执行命令", func() { send("not a hash input") })
	if tt.Clipboard() != a.current().current().CommitID() {
		t.Fatal("unrelated subject blocked a hash copy")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "commands"})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("user.wait", `{}`))
	if r.Status != "accepted" {
		t.Fatal("sequence did not pause", r.Error)
	}
	before := tt.Clipboard()
	send("during Git")
	r = drainSequence(t, a, q, r)
	if r.Status != "partial" || r.Error == nil || tt.Clipboard() != before || sequenceOf(a.commands.Execution(r.RequestID)).report.bound {
		t.Fatal("a late step rebound or retained the report", r.Status, r.Error)
	}
}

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
	original := bindReport(s.ReportState().Version)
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
		s.ReportState().Version != original.version || !strings.Contains(a.settingsCLI(a.tr).Report, "first question") {
		t.Fatal("failed clear changed the live report", v.ReportVisible, v.FeedbackActive, v.FeedbackCount)
	}
	send("second question")
	if len(s.UsageReport().Feedback) != 2 {
		t.Fatal("restored endpoint lost its collection period")
	}
	late := a.pageCommandRequest("automation.report", `{"kind":"clear"}`)
	late = late.withReport(original)
	refused := a.ExecuteUICommand(late)
	if refused.Error == nil || len(refused.Receipts) != 0 || !a.cliReportVisible() || s.ReportState().Notes != 2 {
		t.Fatal("a late request rotated the periods before checking its report", refused.Status, refused.Error)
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
