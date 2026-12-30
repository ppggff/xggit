package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
	"xggit/internal/workspacecodec"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/preferences"
	"xggit/internal/updatecheck"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"

	"github.com/egoist/mygo/ui"
)

func TestAutomaticUpdateCheckScheduleAndSilentFailure(t *testing.T) {
	a, manager, queue, client := updateCommandFixture(t)
	updateSchedule(a).Load(manager.Metadata().StateDir)
	now := time.Now()
	updateSchedule(a).Start(now)
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "9.1.0"}}, nil
	}
	a.updates.CheckDue(a.updatesHost(), now)
	if a.updates.Task().Busy {
		t.Fatal("checked before startup wait")
	}
	a.prefs.AutoUpdateChecksDisabled = true
	due := now.Add(updatecheck.StartupWait)
	a.updates.CheckDue(a.updatesHost(), due)
	if a.updates.Task().Busy {
		t.Fatal("checked while automatic checks were disabled")
	}
	a.prefs.AutoUpdateChecksDisabled = false
	a.updates.CheckDue(a.updatesHost(), due)
	if !a.updates.Task().Busy || a.updates.Task().Command == nil || a.updates.State.Installing() {
		t.Fatal("due time did not start the regular check command")
	}
	first := a.updates.Task().Command.Execution.Result.RequestID
	awaitDiagnosticOwner(t, queue)()
	state := a.UIState()
	if !state.Updates.AutomaticChecks || state.Updates.LastCheckedAt == "" || state.Updates.Candidate != "9.1.0" ||
		state.Updates.LatestCheckAt != state.Updates.LastCheckedAt || state.Updates.LatestCheckOutcome != updatecheck.Available || state.Updates.LatestCheckVersion != "9.1.0" ||
		!state.Activity.UpdateAvailable || state.Updates.Installing || state.Notifications.Unread != 1 || state.Notifications.HasUnreadError ||
		mustUICommandResult(t, a, first).Status != "completed" {
		t.Fatal(state.Updates, state.Activity, state.Notifications)
	}
	last, err := time.Parse(time.RFC3339Nano, state.Updates.LastCheckedAt)
	if err != nil {
		t.Fatal(err)
	}
	next := last.Add(updatecheck.DefaultHours * time.Hour)
	a.updates.CheckDue(a.updatesHost(), next.Add(-time.Second))
	if a.updates.Task().Busy {
		t.Fatal("checked again within the period")
	}
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return nil, errors.New("offline fixture")
	}
	a.updates.CheckDue(a.updatesHost(), next)
	second := a.updates.Task().Command.Execution.Result.RequestID
	awaitDiagnosticOwner(t, queue)()
	state = a.UIState()
	if state.Updates.Candidate != "9.1.0" || state.Updates.Error != "" ||
		state.Updates.LastCheckedAt != last.Format(time.RFC3339Nano) || state.Updates.LatestCheckAt == "" || state.Updates.LatestCheckOutcome != updatecheck.Failed ||
		state.Notifications.Count != 1 || mustUICommandResult(t, a, second).Status != "failed" ||
		updateSchedule(a).Delay(next, 0) != updatecheck.RetryWait {
		t.Fatal(state.Updates, state.Notifications)
	}
	updateSchedule(a).Restore(updatecheck.Record{})
	updateSchedule(a).Load(manager.Metadata().StateDir)
	if got := a.updates.Summary(a.updatesHost()); got.LatestCheckAt == "" || got.LatestCheckOutcome != updatecheck.Failed || got.AvailableVersion != "9.1.0" {
		t.Fatal("failed check summary or previous availability was lost on reload", got)
	}
}

func TestUpdateReminderRestoresAsDisplayAndDeduplicatesAcrossRestart(t *testing.T) {
	a, manager, queue, client := updateCommandFixture(t)
	updateSchedule(a).Load(manager.Metadata().StateDir)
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
		if result := mustUICommandResult(t, a, command.RequestID); result.Status != "completed" || a.updates.Summary(a.updatesHost()).Candidate != want {
			t.Fatal(result, a.updates.Summary(a.updatesHost()))
		}
	}
	version = "9.1.0"
	check(version)
	check(version)
	if a.notificationUIState().Count != 1 {
		t.Fatal(a.notices.Save())
	}
	a.readNotice("")
	a.notices = a.notices.ClearRead()
	*updateSchedule(a) = updatecheck.Schedule{}
	*updateControl(a) = updatecontrol.Controller{}
	updateSchedule(a).Load(manager.Metadata().StateDir)
	state := a.UIState()
	if state.Updates.AvailableVersion != version || state.Updates.Candidate != "" || !state.Activity.UpdateAvailable ||
		updateDisabled(a, "updates.install") == "" || state.Notifications.Count != 0 || a.updates.Task().Busy {
		t.Fatal(state.Updates, state.Notifications)
	}
	check(version)
	if a.notificationUIState().Count != 0 {
		t.Fatal("reading and clearing history rearmed the reminder")
	}
	version = "9.2.0"
	check(version)
	if a.notices.Count() != 1 || a.notices.At(0).Message != version {
		t.Fatal(a.notices.Save())
	}
	version = ""
	check(version)
	if a.updates.AvailableVersion() != "" || a.updates.Offers() {
		t.Fatal("successful no-update response did not clear availability")
	}
}

func TestUpdateReminderRestoredActivityDoesNotReplayAnimation(t *testing.T) {
	a, _, _ := operationFixture(t)
	updateSchedule(a).Restore(updatecheck.Record{RunningVersion: buildinfo.Version, AvailableVersion: "9.1.0"})
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1000) }, 1000, 300)
	tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
	settleKeyboard(tt)
	phase := a.activityUI.Metrics().Phase
	tt.Advance(time.Second)
	if !a.updates.Offers() || phase != a.activityUI.Metrics().Phase {
		t.Fatal("restoring the available version replayed the animation")
	}
}

func TestAutomaticUpdateSettingDraftAndPersistence(t *testing.T) {
	a, _, _ := operationFixture(t)
	if err := os.WriteFile(prefPath(), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.load()
	if state := a.UIState().Updates; !state.AutomaticChecks || state.CheckIntervalHours != 24 {
		t.Fatal("an old preferences file did not retain the default", state)
	}
	for _, command := range []UICommandRequest{
		commandRequest("settings.open", `{}`),
		commandRequest("settings.edit", `{"fields":[{"name":"autoUpdateChecks","value":"false"},{"name":"autoUpdateCheckIntervalHours","value":"48"}]}`),
	} {
		if result := a.ExecuteUICommand(command); result.Status != "completed" {
			t.Fatal(result)
		}
	}
	draft := workspacecodec.DecodeReadingPreferences(workspacecodec.EncodeReadingPreferences(a.settings.State.Form()))
	if state := a.UIState().Updates; draft.AutoUpdateChecks == nil || *draft.AutoUpdateChecks || draft.AutoUpdateCheckIntervalHours != 48 ||
		!state.AutomaticChecks || state.CheckIntervalHours != 24 {
		t.Fatal("saving and restoring a draft changed the effective preference", state)
	}
	if result := a.ExecuteUICommand(commandRequest("settings.apply", `{}`)); result.Status != "completed" {
		t.Fatal(result)
	}
	var restored App
	restored.load()
	if live, saved := a.UIState().Updates, restored.UIState().Updates; live.AutomaticChecks || saved.AutomaticChecks ||
		live.CheckIntervalHours != 48 || saved.CheckIntervalHours != 48 ||
		restored.prefs.Values().With(preferences.Form{}).AutoUpdateCheckIntervalHours != 48 ||
		!restored.prefs.Values().With(preferences.Form{}).AutoUpdateChecksDisabled || restored.updates.Task().Busy {
		t.Fatal("applied preferences did not survive restart", live, saved)
	}
}

func TestAutomaticUpdateIntervalReschedulesOnlyAfterApply(t *testing.T) {
	a, _, queue, _ := updateCommandFixture(t)
	t.Cleanup(updateSchedule(a).Stop)
	schedule := updateSchedule(a)
	now := time.Now()
	schedule.Start(now.Add(-time.Minute))
	schedule.Restore(updatecheck.Record{LastSuccess: now.Add(-2 * time.Hour), RunningVersion: buildinfo.Version})
	a.updates.Reschedule(a.updatesHost())
	delay := func(at time.Time) time.Duration { return schedule.Delay(at, a.prefs.AutoUpdateCheckIntervalHours) }
	if hours, armed := schedule.Armed(); !armed || hours != 24 {
		t.Fatal("default interval did not start the timer", hours, armed)
	}
	before := *schedule
	for _, command := range []UICommandRequest{
		commandRequest("settings.open", `{}`),
		commandRequest("settings.edit", `{"fields":[{"name":"autoUpdateCheckIntervalHours","value":"48"}]}`),
	} {
		if result := a.ExecuteUICommand(command); result.Status != "completed" {
			t.Fatal(result)
		}
	}
	if !reflect.DeepEqual(*schedule, before) || delay(now) != 22*time.Hour {
		t.Fatal("interval draft affected the running schedule")
	}
	if result := a.ExecuteUICommand(commandRequest("settings.apply", `{}`)); result.Status != "completed" {
		t.Fatal(result)
	}
	if hours, armed := schedule.Armed(); !armed || hours != 48 || delay(now) != 46*time.Hour {
		t.Fatal("longer interval did not replace the timer")
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	if result := a.ExecuteUICommand(commandRequest("settings.edit", `{"fields":[{"name":"autoUpdateCheckIntervalHours","value":"0"}]}`)); result.Status != "rejected" {
		t.Fatal("unsupported interval accepted", result)
	}
	editSetting(a, "autoUpdateCheckIntervalHours", "1")
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	awaitDiagnosticOwner(t, queue)()
	if !a.updates.Task().Busy {
		t.Fatal("shorter interval did not trigger the overdue check")
	}
	awaitDiagnosticOwner(t, queue)()
	if got := a.updates.Summary(a.updatesHost()); got.LatestCheckAt == "" || got.LatestCheckOutcome != updatecheck.UpToDate || got.CheckIntervalHours != 1 ||
		delay(schedule.LastSuccess()) != time.Hour {
		t.Fatal("success did not resume the saved interval", got)
	}
}

func TestUpdateSettingsShowMostRecentCheck(t *testing.T) {
	a, manager, queue, client := updateCommandFixture(t)
	updateSchedule(a).Load(manager.Metadata().StateDir)
	a.prefs.AutoUpdateChecksDisabled = true
	installSettingsViewFixture(a)
	tt := ui.NewTester(a.settingsView, 900, 720)
	if !tt.HasText("尚未检查更新") {
		t.Fatal("missing initial check status")
	}
	if err := tt.Click("24 小时"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("6 小时"); err != nil {
		t.Fatal(err)
	}
	if settingsForm(a).AutoUpdateCheckIntervalHours != 6 || a.updates.Summary(a.updatesHost()).CheckIntervalHours != 24 {
		t.Fatal("interval dropdown did not edit only the draft")
	}
	var legacy updatecheck.Record
	if err := json.Unmarshal([]byte(`{"lastSuccess":"2026-12-01T09:30:00Z","availableVersion":"9.1.0"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	updateSchedule(a).Restore(legacy)
	tt.Frame()
	if !tt.HasText("发现新版本 9.1.0") {
		t.Fatal("legacy success was not shown")
	}
	check := func() {
		t.Helper()
		before := a.commands.Len()
		if err := tt.Click("立即检查"); err != nil {
			t.Fatal(err)
		}
		if a.commands.Len() != before+1 {
			t.Fatal("check button did not submit one command")
		}
		result := mustUICommandResult(t, a, a.commands.RequestID(before))
		if result.CommandID != "updates.check" || result.Status != "accepted" || !a.updates.Summary(a.updatesHost()).Checking {
			t.Fatal(result)
		}
		tt.Frame()
		if !tt.HasText("正在检查更新…") {
			t.Fatal("settings did not show that the check was running")
		}
		_ = tt.Click("正在检查更新…")
		if a.commands.Len() != before+1 {
			t.Fatal("the check button accepted a second click during the same check")
		}
		awaitDiagnosticOwner(t, queue)()
		tt.Frame()
		if !a.settings.State.Open() || a.updates.State.Open() || settingsForm(a).AutoUpdateCheckIntervalHours != 6 ||
			a.updates.Summary(a.updatesHost()).CheckIntervalHours != 24 || a.updates.Summary(a.updatesHost()).AutomaticChecks {
			t.Fatal("check changed the settings draft, preferences or panel")
		}
	}
	client.check = func(context.Context) (updateexec.Candidate, error) { return nil, errors.New("offline fixture") }
	check()
	if !tt.HasText("检查失败") || tt.HasText("offline fixture") || tt.HasText("发现新版本 9.1.0") {
		t.Fatal("settings did not show the most recent failure")
	}
	client.check = func(context.Context) (updateexec.Candidate, error) { return nil, nil }
	check()
	recent := a.updates.Summary(a.updatesHost())
	at, err := time.Parse(time.RFC3339Nano, recent.LatestCheckAt)
	if err != nil || recent.LatestCheckOutcome != updatecheck.UpToDate || !tt.HasText(at.Local().Format("2006-01-02 15:04")+" · 当前已是最新版本") {
		t.Fatal("settings did not show the recent successful result and time", recent)
	}
}

func TestActivityAvailableUpdateOpensPanelAndCanCheckAgain(t *testing.T) {
	a, _, q, client := updateCommandFixture(t)
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "9.1.0"}}, nil
	}
	if result := a.ExecuteUICommand(commandRequest("updates.check", `{}`)); result.Status != "accepted" {
		t.Fatal(result)
	}
	awaitDiagnosticOwner(t, q)()
	a.notices = a.notices.WithFeedback(notificationRecord{})
	tt := ui.NewTester(a.view, 1100, 720)
	if err := tt.Click("活动与最近浏览"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("版本与更新"); err != nil {
		t.Fatal(err)
	}
	if got := mustUICommandResult(t, a, a.commands.LatestID()); got.CommandID != "app.updates" ||
		got.Status != "completed" || !a.updates.State.Open() || a.updates.Task().Busy || a.updates.State.Installing() {
		t.Fatal("activity item did not simply open the update panel", got)
	}
	client.check = func(context.Context) (updateexec.Candidate, error) {
		return &updateCheckFixtureCandidate{info: updateexec.Summary{Version: "9.2.0"}}, nil
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if !a.updates.Task().Busy || a.updates.State.Installing() {
		t.Fatal("panel did not allow checking again with an existing offer")
	}
	awaitDiagnosticOwner(t, q)()
	if state := a.updates.Summary(a.updatesHost()); state.Candidate != "9.2.0" || state.LatestCheckVersion != "9.2.0" {
		t.Fatal("manual recheck did not replace the previous version", state)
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
			if settingsForm(a).AutoUpdateChecks == nil || *settingsForm(a).AutoUpdateChecks || !a.updates.Summary(a.updatesHost()).AutomaticChecks {
				t.Fatal("translated setting did not edit the shared draft")
			}
		})
		for _, where := range []string{"toast", "history"} {
			t.Run(language.locale+"/"+where, func(t *testing.T) {
				a, _, _, _ := updateCommandFixture(t)
				a.prefs.Language = language.locale
				tt := ui.NewTester(a.view, 1100, 720)
				tt.SetLocale(language.locale)
				record := recordNotice(a, updateNoticeKind, "9.1.0", tt.Now())
				if where == "toast" {
					a.notices = a.notices.WithFeedback(record)
				} else {
					restored := decodeState(encodeState(workspaceState{Notifications: []notificationRecord{record}}))
					a.notices = a.notices.Restore(restored.Notifications)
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
				if !a.updates.State.Open() || a.updates.Task().Busy || a.updates.State.Installing() || a.commands.Len() == 0 {
					t.Fatal("notice did not navigate through the panel command")
				}
				if got := mustUICommandResult(t, a, a.commands.LatestID()); got.CommandID != "app.updates" || got.Status != "completed" {
					t.Fatal(got)
				}
			})
		}
	}
}
