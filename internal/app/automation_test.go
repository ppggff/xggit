package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/workspace"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/preferences"
)

func TestAutomationProjectionsPureAndAllowlisted(t *testing.T) {
	a, _, p := operationFixture(t)
	setPathInput(a, "PRIVATE-DRAFT")
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("PRIVATE-DRAFT"))
	a.prefs.GitExecutable = "PRIVATE-PROGRAM"
	r := auxiliaryRun(t, a, "layout.panel", panelExample{Panel: "sidebar", Visible: cmdexec.Bool(false)})
	a.commands.Execution(r.RequestID).Result.Data = "PRIVATE-BODY"
	before := a.UIState()
	records := len(a.actions.Snapshot())
	n := a.commands.Len()
	for _, q := range []automation.Request{{Method: "state"}, {Method: "commands"}, {Method: "result", Run: a.commandRun(), RequestID: r.RequestID}} {
		got := a.readAutomation(q)
		if got.Error != nil {
			t.Fatal(got)
		}
		if strings.Contains(string(got.Data), "PRIVATE-") {
			t.Fatal("projection leaked private data", q.Method)
		}
	}
	unknown := a.readAutomation(automation.Request{Method: "result", Run: a.commandRun(), RequestID: "unknown"})
	if unknown.Error == nil || unknown.Error.Code != "unknown_request" {
		t.Fatal(unknown)
	}
	stale := a.readAutomation(automation.Request{Method: "wait", Run: "old", RequestID: r.RequestID})
	if stale.Error == nil || stale.Error.Code != "stale_run" {
		t.Fatal(stale)
	}
	query := a.ExecuteUICommand(a.pageCommandRequest("automation.status", "{}"))
	if query.Status != "completed" || query.Data.(cli.Status).ReadOnly {
		t.Fatal(query)
	}
	if !reflect.DeepEqual(before, a.UIState()) || a.commands.Len() != n || len(a.actions.Snapshot()) != records {
		t.Fatal("observation changed state")
	}
}
func TestAutomationSettingsDraftRestoreDoesNotApply(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "automationEnabled", Value: "true"}}})
	if a.prefs.AutomationEnabled || a.automation.server != nil || settingsForm(a).AutomationEnabled == nil || !*settingsForm(a).AutomationEnabled {
		t.Fatal("draft enabled access")
	}
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var v workspaceState
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	b, _, _ := operationFixture(t)
	b.resume = &workspaceRuntime{panels: &v.Panels, input: workspace.NewInputs(v.Inputs, "", nil, "")}
	b.restorePanels()
	if b.prefs.AutomationEnabled || settingsForm(b).AutomationEnabled == nil || !*settingsForm(b).AutomationEnabled || b.automation.server != nil || b.commands.Len() != 0 {
		t.Fatal("restore executed draft")
	}
	snapshot := a.UIState()
	*snapshot.Drafts.Settings.AutomationEnabled = false
	if !*settingsForm(a).AutomationEnabled {
		t.Fatal("UI snapshot aliases permission draft")
	}
	d := settingsForm(a)
	*d.AutomationEnabled = false
	if !*settingsForm(a).AutomationEnabled {
		t.Fatal("draft alias")
	}
	base := preferences.Values{AutomationEnabled: true}
	if !base.With(preferences.Form{}).AutomationEnabled {
		t.Fatal("absent old draft disabled preference")
	}
}
func TestAutomationConfigureSaveLifecycleAndExpiredUIRead(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.loadCollaboration()
	t.Cleanup(a.collaboration.store.Close)
	dir := filepath.Dir(prefPath())
	// Failed persistence must not start a server or change the preference.
	os.MkdirAll(filepath.Join(dir, "settings.json.tmp"), 0700)
	failed := a.ExecuteUICommand(a.pageCommandRequest("automation.configure", `{"enabled":true}`))
	if failed.Status != "failed" || a.prefs.AutomationEnabled || a.automation.server != nil {
		t.Fatal("failed save applied", failed.Status)
	}
	os.Remove(filepath.Join(dir, "settings.json.tmp"))
	queue := make(chan func(), 32)
	a.uiPost = func(fn func()) { queue <- fn }
	auxiliaryRun(t, a, "automation.configure", settingExample{Enabled: cmdexec.Bool(true)})
	if !a.automationState().Running {
		t.Fatal(a.automationState())
	}
	defer func() { a.closing = true; a.reconcileAutomation() }()
	old, err := automation.ReadDiscoveryFile(automation.DiscoveryPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	// A queued query sees only the current preference and never publishes after cancellation.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan automation.Response, 1)
	go func() { done <- a.queryAutomation(ctx, automation.Request{Method: "state"}) }()
	fn := <-queue
	cancel()
	got := <-done
	fn()
	if got.Error == nil {
		t.Fatal("canceled callback published")
	}
	result := make(chan automation.Response, 1)
	go func() { result <- a.queryAutomation(context.Background(), automation.Request{Method: "state"}) }()
	fn = <-queue
	auxiliaryRun(t, a, "automation.configure", settingExample{Enabled: cmdexec.Bool(false)})
	fn()
	if v := <-result; v.Error == nil || v.Error.Code != "access_disabled" {
		t.Fatal("pending query survived disable", v)
	}
	if _, err = os.Stat(automation.DiscoveryPath(dir)); !os.IsNotExist(err) {
		t.Fatal("disabled discovery remains")
	}
	auxiliaryRun(t, a, "automation.configure", settingExample{Enabled: cmdexec.Bool(true)})
	next, _ := automation.ReadDiscoveryFile(automation.DiscoveryPath(dir))
	if old.Token == next.Token || old.Instance != next.Instance || old.Run != next.Run {
		t.Fatal("reconfiguring should rotate only the transport credential")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	var saved prefs
	json.Unmarshal(raw, &saved)
	if !saved.AutomationEnabled {
		t.Fatal("setting not persisted")
	}
	status, _ := json.Marshal(a.automationState())
	if strings.Contains(string(status), next.Token) || strings.Contains(string(status), next.URL) {
		t.Fatal("query exposed credential")
	}
	// A timed out request never needs UI progress to complete.
	timed, cancelTimed := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelTimed()
	go func() { done <- a.queryAutomation(timed, automation.Request{Method: "state"}) }()
	fn = <-queue
	if v := <-done; v.Error == nil {
		t.Fatal(v)
	}
	fn()
}
