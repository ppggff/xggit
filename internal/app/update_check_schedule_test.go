package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/buildinfo"
	"xggit/internal/updateexec"
)

func TestAutomaticUpdateCheckScheduleAndSilentFailure(t *testing.T) {
	a, manager, queue, client := updateCommandFixture(t)
	a.loadUpdateChecks(manager.Metadata().StateDir)
	now := time.Now()
	a.updates.checks.started = true
	a.updates.checks.startAfter = now.Add(updateStartupWait)
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "9.1.0"}}, nil
	}
	a.runAutomaticUpdateCheck(now)
	if a.updates.job.busy {
		t.Fatal("checked before startup wait")
	}
	a.prefs.AutoUpdateChecksDisabled = true
	due := now.Add(updateStartupWait)
	a.runAutomaticUpdateCheck(due)
	if a.updates.job.busy {
		t.Fatal("checked while automatic checks were disabled")
	}
	a.prefs.AutoUpdateChecksDisabled = false
	a.runAutomaticUpdateCheck(due)
	if !a.updates.job.busy || a.updates.job.command == nil || a.updates.installing {
		t.Fatal("due time did not start the regular check command")
	}
	first := a.updates.job.command.execution.result.RequestID
	awaitDiagnosticOwner(t, queue)()
	state := a.UIState()
	if !state.Updates.AutomaticChecks || state.Updates.LastCheckedAt == "" || state.Updates.Candidate != "9.1.0" ||
		!state.Activity.UpdateAvailable || state.Updates.Installing || state.Notifications.Unread != 1 || state.Notifications.HasUnreadError ||
		mustUICommandResult(t, a, first).Status != "completed" {
		t.Fatal(state.Updates, state.Activity, state.Notifications)
	}
	last, err := time.Parse(time.RFC3339Nano, state.Updates.LastCheckedAt)
	if err != nil {
		t.Fatal(err)
	}
	next := last.Add(updateCheckPeriod)
	a.runAutomaticUpdateCheck(next.Add(-time.Second))
	if a.updates.job.busy {
		t.Fatal("checked again within the period")
	}
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return nil, errors.New("offline fixture")
	}
	a.runAutomaticUpdateCheck(next)
	second := a.updates.job.command.execution.result.RequestID
	awaitDiagnosticOwner(t, queue)()
	state = a.UIState()
	if state.Updates.Candidate != "9.1.0" || state.Updates.Error != "" ||
		state.Notifications.Count != 1 || mustUICommandResult(t, a, second).Status != "failed" ||
		a.automaticUpdateDelay(next) != updateRetryWait {
		t.Fatal(state.Updates, state.Notifications)
	}
}

func TestUpdateReminderRestoresAsDisplayAndDeduplicatesAcrossRestart(t *testing.T) {
	a, manager, queue, client := updateCommandFixture(t)
	a.loadUpdateChecks(manager.Metadata().StateDir)
	a.prefs.AutoUpdateChecksDisabled = true
	var version string
	client.check = func(context.Context) (updateexec.Candidate, error) {
		if version == "" {
			return nil, nil
		}
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: version}}, nil
	}
	check := func(want string) {
		t.Helper()
		command := a.ExecuteUICommand(commandRequest("updates.check", `{}`))
		if command.Status != "accepted" {
			t.Fatal(command)
		}
		awaitDiagnosticOwner(t, queue)()
		if result := mustUICommandResult(t, a, command.RequestID); result.Status != "completed" || a.updateUIState().Candidate != want {
			t.Fatal(result, a.updateUIState())
		}
	}
	version = "9.1.0"
	check(version)
	check(version)
	if a.notificationUIState().Count != 1 {
		t.Fatal(a.notices.history)
	}
	a.notices.read("")
	a.notices.clearRead()
	a.updates.checks = automaticUpdateChecks{}
	a.updates.candidate = nil
	a.updates.checked = false
	a.loadUpdateChecks(manager.Metadata().StateDir)
	state := a.UIState()
	if state.Updates.AvailableVersion != version || state.Updates.Candidate != "" || !state.Activity.UpdateAvailable ||
		a.updateCommandDisabled("updates.install") == "" || state.Notifications.Count != 0 || a.updates.job.busy {
		t.Fatal(state.Updates, state.Notifications)
	}
	check(version)
	if a.notificationUIState().Count != 0 {
		t.Fatal("reading and clearing history rearmed the reminder")
	}
	version = "9.2.0"
	check(version)
	if len(a.notices.history) != 1 || a.notices.history[0].Message != version {
		t.Fatal(a.notices.history)
	}
	version = ""
	check(version)
	if a.updateAvailableVersion() != "" || a.activityHasUpdate() {
		t.Fatal("successful no-update response did not clear availability")
	}
}

func TestUpdateReminderRestoredActivityDoesNotReplayAnimation(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.updates.checks.saved = savedUpdateCheck{RunningVersion: buildinfo.Version, AvailableVersion: "9.1.0"}
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1000) }, 1000, 300)
	tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
	settleKeyboard(tt)
	phase := a.activity.view.Metrics().Phase
	tt.Advance(time.Second)
	if !a.activityHasUpdate() || phase != a.activity.view.Metrics().Phase {
		t.Fatal("restoring the available version replayed the animation")
	}
}

func TestAutomaticUpdateSettingDraftAndPersistence(t *testing.T) {
	a, _, _ := operationFixture(t)
	if err := os.WriteFile(prefPath(), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.load()
	if !a.UIState().Updates.AutomaticChecks {
		t.Fatal("an old preferences file disabled automatic checks")
	}
	for _, command := range []UICommandRequest{
		commandRequest("settings.open", `{}`),
		commandRequest("settings.edit", `{"fields":[{"name":"autoUpdateChecks","value":"false"}]}`),
	} {
		if result := a.ExecuteUICommand(command); result.Status != "completed" {
			t.Fatal(result)
		}
	}
	draft := decodeAppReadingPrefs(encodeAppReadingPrefs(a.settingsDraft))
	if draft.AutoUpdateChecks == nil || *draft.AutoUpdateChecks || !a.UIState().Updates.AutomaticChecks {
		t.Fatal("saving and restoring a draft changed the effective preference", draft.AutoUpdateChecks)
	}
	if result := a.ExecuteUICommand(commandRequest("settings.apply", `{}`)); result.Status != "completed" {
		t.Fatal(result)
	}
	var restored App
	restored.load()
	if a.UIState().Updates.AutomaticChecks || restored.UIState().Updates.AutomaticChecks ||
		!readingSettings(restored.prefs, readingPrefs{}).AutoUpdateChecksDisabled || restored.updates.job.busy {
		t.Fatal("explicit opt-out did not survive restart")
	}
}

func TestUpdateNoticeOpensPanelFromToastAndRestoredHistory(t *testing.T) {
	for _, language := range []struct{ locale, bell, message, view, setting string }{
		{"zh-Hans", "通知：有未读消息", "xggit 9.1.0 可用", "查看更新", "自动检查更新"},
		{"en", "Notifications: unread messages", "xggit 9.1.0 is available", "View update", "Automatically check for updates"},
	} {
		t.Run(language.locale+"/setting", func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.prefs.Language = language.locale
			installSettingsViewFixture(a)
			tt := ui.NewTester(a.view, 1100, 720)
			tt.SetLocale(language.locale)
			if err := tt.Click(language.setting); err != nil {
				t.Fatal(err)
			}
			if a.settingsDraft.AutoUpdateChecks == nil || *a.settingsDraft.AutoUpdateChecks || !a.updateUIState().AutomaticChecks {
				t.Fatal("translated setting did not edit the shared draft")
			}
		})
		for _, where := range []string{"toast", "history"} {
			t.Run(language.locale+"/"+where, func(t *testing.T) {
				a, _, _, _ := updateCommandFixture(t)
				a.prefs.Language = language.locale
				tt := ui.NewTester(a.view, 1100, 720)
				tt.SetLocale(language.locale)
				record := a.notices.record(updateNoticeKind, "9.1.0", tt.Now())
				if where == "toast" {
					a.notices.feedback = record
				} else {
					restored := decodeAppNotificationRecord(encodeAppNotificationRecord(record))
					a.notices.installHistory([]notificationRecord{restored})
				}
				tt.Frame()
				if where == "history" {
					if err := tt.Click(language.bell); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
				}
				if !tt.HasText(language.message) {
					t.Fatal("translated message did not render", language.message)
				}
				if err := tt.Click(language.view); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if !a.updates.open || a.updates.job.busy || a.updates.installing || len(a.commands.order) == 0 {
					t.Fatal("notice did not navigate through the panel command")
				}
				if got := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]); got.CommandID != "app.updates" || got.Status != "completed" {
					t.Fatal(got)
				}
			})
		}
	}
}
