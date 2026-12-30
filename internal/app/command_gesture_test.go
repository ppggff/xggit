package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/automation"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/feature/palette"
)

// Change only the active notice. Advancing this record instead of sleeping
// also exercises the history token, which must not expire with the toast.
func expiringCopy(t *testing.T, a *App) func() {
	t.Helper()
	r := notificationRecord{Kind: "copied", ID: "test-copy", At: time.Now()}
	a.notices = a.notices.WithFeedback(r)
	return func() {
		t.Helper()
		before := a.notificationUIState()
		r.At = r.At.Add(-2 * noticeDuration)
		a.notices = a.notices.WithFeedback(r)
		after := a.notificationUIState()
		if before.ActiveID != r.ID || after.ActiveID != "" || before.HistoryToken != after.HistoryToken {
			t.Fatal("expected just the copy notice to expire", before, after)
		}
	}
}

func TestCommandGesturesSeparateStatusFromTargets(t *testing.T) {
	a, _, _, _ := keyboardFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "ui.state"})
	menu := ui.NewTester(a.commandPanelView, 1100, 760)
	choose := func(label, option string, change func()) {
		t.Helper()
		menu.Frame()
		if err := menu.Click(label); err != nil {
			t.Fatal(label, err)
		}
		n, rev := a.commands.Len(), a.uiStateToken()
		change()
		if a.uiStateToken() == rev {
			t.Fatal("status change must still reach public observers")
		}
		if err := menu.ChooseMenuItem(option); err != nil {
			t.Fatal(label, option, err)
		}
		menu.Frame()
		if a.commands.Len() != n+1 {
			t.Fatal("expected one form action", label, a.commands.Len()-n)
		}
	}
	def, _ := a.formDefinition("panel.close")
	choose("选择命令", def.Title+" · panel.close", expiringCopy(t, a))
	if a.commandPanel.ID() != "panel.close" {
		t.Fatal("notice expiry swallowed command selection")
	}
	model := projectedCommandFrame(a, false).model.Values().Panel
	field := model.Fields[0]
	for _, v := range field.Choices {
		if v.ID == "settings" {
			choose(field.Label, v.Label, a.fileCache.Clear)
			break
		}
	}
	if a.commandPanel.Value("panel") != "settings" {
		t.Fatal("cache clear swallowed field choice")
	}
	// A new native gesture can finish normally. A previously issued
	// request must still fail its own explicit revision precondition.
	auxiliaryRun(t, a, "commands.form", formExample{Mode: "select", Target: "commands.library.open"})
	expire := expiringCopy(t, a)
	menu.Frame()
	button, ok := menu.Find("执行命令")
	if !ok {
		t.Fatal("no execute control")
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	menu.Press(x, y)
	issued := projectedCommandFrame(a, false).execute
	expire()
	n := a.commands.Len()
	if stale := a.ExecuteUICommand(issued); stale.Error == nil || stale.Error.Code != "stale_state" || a.commands.Len() != n {
		t.Fatal("captured explicit precondition was refreshed", stale.Status, stale.Error)
	}
	menu.Release(x, y)
	settleKeyboard(menu)
	if !a.commandLibrary.Open() || a.commands.Len() != n+1 {
		t.Fatal("notice expiry lost or duplicated execution", a.commands.Len()-n)
	}
}

func TestCommandReportRequiresOriginalFieldAndScene(t *testing.T) {
	a, _, _, _ := keyboardFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "commands.library.open"})
	frame := projectedCommandFrame(a, false)
	p := frame.model.Values().Panel
	report := emptyCommandReport(frame)
	report.Actions = []commandui.Action{{Kind: commandview.EditField, Scene: p.Scene, Token: p.Token, Name: "query", Target: p.CommandID, Value: "late", Source: "button"}}
	a.fileCache.Clear()
	if err := a.consumeCommandReport(frame, report); err != nil || a.commandPanel.Value("query") != "late" {
		t.Fatal("cache invalidation rejected an unrelated edit", err)
	}
	n := a.commands.Len()
	if err := a.consumeCommandReport(frame, report); err == nil || n != a.commands.Len() {
		t.Fatal("replayed submitted draft was accepted")
	}
	frame = projectedCommandFrame(a, false)
	p = frame.model.Values().Panel
	report = emptyCommandReport(frame)
	report.Actions = []commandui.Action{{Kind: commandview.ClosePanel, Scene: p.Scene, Token: p.Gesture(commandview.ClosePanel), Source: "button"}}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "commands"})
	openTestPanel(t, a, "commands.open", formExample{Target: p.CommandID})
	if err := a.consumeCommandReport(frame, report); err == nil || !a.commandPanel.Open() {
		t.Fatal("stale close dismissed the replacement panel")
	}
}

func TestCommandReportChangeOnlyInvalidatesItsConsumers(t *testing.T) {
	a, _, _, _ := keyboardFixture(t)
	dir := t.TempDir()
	server, err := automation.StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", a.commandRun(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	a.automation.server = server
	if err := server.SetUsageRecording(true); err != nil {
		t.Fatal(err)
	}
	d, err := automation.ReadDiscoveryFile(automation.DiscoveryPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "automation.report"})
	for i, tc := range []struct {
		id, kind   string
		usesReport bool
	}{
		{"automation.report", "show", false}, {"automation.report", "clear", true},
		{"clipboard.copy", "hash", false}, {"clipboard.copy", "cli-usage", true},
	} {
		a.commandPanel.State = a.commandPanel.WithForm(tc.id, map[string]string{"kind": tc.kind})
		before := a.commandPanelObservation()
		automation.ReportUsage(t.Context(), d, automation.UsageEvent{Command: "status", Result: "ok"})
		after := a.commandPanelObservation()
		if a.automationState().UsageCount != i+1 || before.revision == after.revision {
			t.Fatal("usage receipt missing from public state", tc)
		}
		if before.panel.ChoiceToken != after.panel.ChoiceToken || before.panel.Token != after.panel.Token ||
			(before.panel.ExecuteToken != after.panel.ExecuteToken) != tc.usesReport {
			t.Fatal("wrong report dependency", tc)
		}
	}
	for i := a.automationState().UsageCount; i < automation.UsageLimit; i++ {
		automation.ReportUsage(t.Context(), d, automation.UsageEvent{Command: "status", Result: "ok"})
	}
	prior := projectedCommandFrame(a, false).execute
	before := a.commandPanelObservation()
	automation.ReportUsage(t.Context(), d, automation.UsageEvent{Command: "status", Result: "ok", DurationMS: 21})
	after := a.commandPanelObservation()
	if a.automationState().UsageCount != automation.UsageLimit || before.panel.ExecuteToken == after.panel.ExecuteToken ||
		before.panel.Token != after.panel.Token || before.revision == after.revision {
		t.Fatal("same-sized replacement must invalidate report consumers and explicit requests only")
	}
	if stale := a.ExecuteUICommand(prior); stale.Error == nil || stale.Error.Code != "stale_state" {
		t.Fatal("explicit state token remained valid", stale.Error)
	}
}

func TestCommandSubjectsFollowTheirOwnVersions(t *testing.T) {
	a := &App{}
	a.notices, _ = a.notices.WithRecord(notificationRecord{ID: "stored", Kind: "error", Message: "msg"})
	state := UIStateSnapshot{}
	state.Notifications.ActiveID, state.Notifications.HistoryToken = "active", "history"
	state.Operations.Token, state.ExportNotice = "records", "path"
	state.CommandSequences.Runs = []UISequenceRun{{RequestID: "run", Status: "accepted"}}
	check := func(id, key, value, want string) {
		t.Helper()
		p := (palette.State{}).WithForm(id, map[string]string{key: value})
		if got := a.operationTargets(p, &state, "output", commandObservation{}).version; got != want {
			t.Error(id, key, value, "got", got, "want", want)
		}
	}
	check("panel.close", "panel", "notification", "active")
	check("panel.close", "panel", "settings", "")
	check("panel.close", "panel", "export-notice", "path")
	check("notification.history", "mode", "read", "history")
	check("reader.control", "scope", "page", "")
	check("reader.control", "scope", "command-output", "output")
	check("commands.output", "expanded", "true", "output")
	check("commands.sequence.cancel", "target", "run", "accepted")
	check("commands.sequence.cancel", "target", "expired", "")
	check("clipboard.copy", "kind", "operation", "records")
	check("clipboard.copy", "kind", "command-result", "output")
	check("clipboard.copy", "kind", "notification", "active")
	check("operations.clear", "scope", "all", "records")
	jobs := (palette.State{}).WithForm("task.cancel", map[string]string{"job": "read"})
	beforeJobs := a.operationTargets(jobs, &state, "", commandObservation{}).version
	state.Jobs = []UIJobState{{Name: "read", Owner: "background", Generation: 2, Loading: true}}
	if beforeJobs == a.operationTargets(jobs, &state, "", commandObservation{}).version {
		t.Fatal("job cancellation lost the background job list")
	}
	copyReport := (palette.State{}).WithForm("clipboard.copy", map[string]string{"kind": "cli-usage"})
	if got := a.operationTargets(copyReport, &state, "", commandObservation{}); !got.report.bound || got.version != "" {
		t.Fatal("absent report must not inherit a later listener")
	}
	p := (palette.State{}).WithForm("clipboard.copy", map[string]string{"kind": "notification", "target": "stored"})
	if got := a.operationTargets(p, &state, "", commandObservation{}).version; got != "history" {
		t.Fatal("stored notification bound to current toast", got)
	}
	p = p.WithForm("panel.close", map[string]string{"panel": "export-notice", "projectionToken": "active"})
	first := a.operationTargets(p, &state, "", commandObservation{}).version
	state.Notifications.ActiveID = "replacement"
	if first == a.operationTargets(p, &state, "", commandObservation{}).version {
		t.Fatal("export dismissal lost the original notice")
	}
}
