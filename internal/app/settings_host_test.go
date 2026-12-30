package app

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/workspace"
	"xggit/internal/preferences"
	"xggit/internal/settingsui"
	"xggit/internal/themeedit"

	"github.com/egoist/mygo/ui"
)

func TestSettingsProjectionCoversDeclaredFieldsWithoutAliasingDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	var names []string
	before := a.settings.Report(a.settingsHost())
	roots := a.commands.Len()
	_ = ui.NewTester(func(c *ui.Context) {
		frame := a.settingsFrame(c)
		fields := frame.model.Fields()
		names = nil
		for _, field := range fields {
			names = append(names, field.Name)
		}
		fields[0].Value = "mutated"
		fields[0].Options[0].Value = "mutated"
	}, 520, 700)
	want := settings.Fields()
	slices.Sort(want)
	slices.Sort(names)
	if !reflect.DeepEqual(want, names) || !reflect.DeepEqual(a.settings.Report(a.settingsHost()), before) || a.commands.Len() != roots {
		t.Fatal("projection omits fields, aliases draft or executes", names)
	}
}
func TestOpeningSettingsReportsTheFormThatIsShown(t *testing.T) {
	a, _, _ := operationFixture(t)
	r := auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	shown, _ := a.panelAux("settings")
	if after := feature.PanelFact.In(r.Receipts[0].Effects[0].After); after == nil || !after.Visible || *after != *shown {
		t.Fatal("the receipt tells of another form", after, shown)
	}
}

func TestSettingsRejectedControlCannotCarryAFollowingSave(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	var frame settingsFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.settingsFrame(c) }, 900, 700)
	v := frame.model.Values()
	edit := settingsui.Action{Kind: settingsui.Edit, Name: "cliUsageRecording", Value: "true", Scene: v.Scene, Token: v.FormToken, Source: "button"}
	save := settingsui.Action{Kind: settingsui.Apply, Scene: v.Scene, Token: v.FormToken, Source: "button"}
	badSource, badValue := edit, edit
	badSource.Source, badValue.Value = "untrusted", "yes"
	installed := cmdkernel.Key(a.prefs)
	reject := func(name string, report settingsui.Report) {
		t.Helper()
		before := a.settings.Report(a.settingsHost())
		report.Actions = append(report.Actions, save)
		if err := a.consumeSettingsReport(frame, report); err == nil {
			t.Fatal("accepted", name)
		}
		if !a.settings.State.Open() || !reflect.DeepEqual(before, a.settings.Report(a.settingsHost())) || cmdkernel.Key(a.prefs) != installed {
			t.Fatal("rejected control changed draft or applied settings", name)
		}
	}
	reject("unknown input", settingsui.Report{Inputs: []settingsui.Input{{Key: "settings/missing"}}, Actions: []settingsui.Action{edit}})
	reject("unknown source", settingsui.Report{Actions: []settingsui.Action{badSource}})
	reject("invalid switch", settingsui.Report{Actions: []settingsui.Action{badValue}})
	if r := editSetting(a, "font", "updated separately"); r.Status != "completed" {
		t.Fatal(r)
	}
	reject("old draft", settingsui.Report{Actions: []settingsui.Action{edit}})

	tt.Frame()
	edit.Token = frame.model.Values().FormToken
	if err := a.consumeSettingsReport(frame, settingsui.Report{Actions: []settingsui.Action{edit}}); err != nil {
		t.Fatal(err)
	}
	if f := settingsForm(a); f.CLIUsageRecording == nil || !*f.CLIUsageRecording || f.Font != "updated separately" || cmdkernel.Key(a.prefs) != installed {
		t.Fatal("fresh edit lost the draft or installed settings")
	}
}

func TestSettingsPanelJumpClosesAlongTheOpeningExecution(t *testing.T) {
	for _, surface := range []string{"版本与更新", "诊断控制台"} {
		t.Run(surface, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			queue := fileSelectionQueue(a)
			t.Cleanup(func() { a.cancelUICommands(); logTask(a).Stop(); logFollow(a).Stop() })
			auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
			editSetting(a, "font", "unsubmitted font")
			if surface == "诊断控制台" {
				submitSettings(a, settings.Edit{Category: "diagnostics"})
			}
			draft := settingsForm(a).Font
			before := a.commands.Len()
			tt := ui.NewTester(a.settingsView, 520, 700)
			tt.Frame()
			if err := tt.Click(surface); err != nil {
				t.Fatal(err)
			}
			for logTask(a).Busy {
				fileSelectionApply(t, queue)
			}
			if a.commands.Len() != before+1 || a.settings.State.Open() || settingsForm(a).Font != draft {
				t.Fatal("jump lost draft or created extra close root", a.commands.Len()-before, a.settings.State.Open(), a.error)
			}
			result, _ := a.UICommandResult(a.commands.LatestID())
			found := false
			for _, receipt := range result.Receipts {
				for _, effect := range receipt.Effects {
					if feature.PanelFact.In(effect.After) != nil && feature.PanelFact.In(effect.After).Panel == "settings" && !feature.PanelFact.In(effect.After).Visible {
						found = true
					}
				}
			}
			if !found {
				t.Fatal("settings closure not in original execution")
			}
		})
	}
}
func TestSettingsNativePendingSaveCannotApplyReplacementDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			editSetting(a, "font", "replacement font")
			replace = false
		}
		a.settingsView(c)
	}, 520, 700)
	bounds, ok := tt.Find("保存")
	if !ok {
		t.Fatal("save absent")
	}
	before := a.commands.Len()
	prefs := cmdkernel.Key(a.prefs)
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if !a.settings.State.Open() || settingsForm(a).Font != "replacement font" || cmdkernel.Key(a.prefs) != prefs || a.commands.Len() != before+1 {
		t.Fatal("old pending click applied a new draft")
	}
}

func TestSettingsSameReportProbesTheAcceptedEditPrefix(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	wrapper := appGitWrapper(t)
	var frame settingsFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.settingsFrame(c) }, 520, 700)
	values := frame.model.Values()
	report := settingsui.Report{Actions: []settingsui.Action{
		{Kind: settingsui.Edit, Scene: values.Scene, Token: values.FormToken, Name: "gitExecutable", Value: wrapper, Source: "button"},
		{Kind: settingsui.ProbeGit, Scene: values.Scene, Token: values.FormToken, Source: "button"},
	}}
	if err := a.consumeSettingsReport(frame, report); err != nil {
		t.Fatal(err)
	}
	id := a.commands.LatestID()
	result := wait(id)
	if result.Status != "completed" || gitProgram(a).Candidate != wrapper || gitProgram(a).Probe == nil || gitProgram(a).Probe.Executable != wrapper || settingsForm(a).GitExecutable != wrapper || a.prefs.GitExecutable != "" {
		t.Fatal("probe lost accepted draft or applied settings", result.Status, result.Error, gitProgram(a).Candidate)
	}
}
func TestSettingsNumericReadingIsInstalledAfterTheBusinessDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	tt := ui.NewTester(func(c *ui.Context) { renderSettingsNumberFixture(t, c, a, "fontSize") }, 520, 350)
	bounds, ok := tt.Find("size")
	if !ok {
		t.Fatal("number absent")
	}
	tt.ClickAt(bounds.X+12, bounds.Y+bounds.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("18")
	number := a.settings.State.Save().Numbers["font-size"]
	if number.Draft != "18" || number.Caret != 2 || number.Anchor != 2 || settingsForm(a).FontSize != 18 || a.prefs.FontSize == 18 {
		t.Fatal("native reading preceded business publication", number)
	}
}

func TestSettingsKeepTheCursorWhenTheSameReportLeavesTheField(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	editSetting(a, "fontSize", "18")
	var frame settingsFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.settingsFrame(c) }, 520, 700)
	values := frame.model.Values()
	reading := settingsui.NumberReading{Key: "font-size"}
	reading.Reading.Caret, reading.Reading.Anchor = 1, 2
	report := settingsui.Report{Numbers: []settingsui.NumberReading{reading}, Actions: []settingsui.Action{
		{Kind: settingsui.Category, Scene: values.Scene, Token: values.FormToken, Value: "diagnostics", Source: "button"},
	}}
	if err := a.consumeSettingsReport(frame, report); err != nil {
		t.Fatal(err)
	}
	if n := a.settings.State.Save().Numbers["font-size"]; a.settings.State.Category() != "diagnostics" || n.Caret != 1 || n.Anchor != 2 {
		t.Fatal("the cursor was lost", a.settings.State.Category(), n)
	}
}

func TestSettingsNativeSaveAndFailurePreserveDraftAndRestart(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "saved", true: "write-failed"}[fail], func(t *testing.T) {
			a, _, _ := operationFixture(t)
			auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
			editSetting(a, "font", "native saved font")
			before := cmdkernel.Key(a.prefs)
			if fail {
				if err := os.Remove(prefPath()); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err := os.Mkdir(prefPath(), 0700); err != nil {
					t.Fatal(err)
				}
			}
			roots := a.commands.Len()
			tt := ui.NewTester(a.settingsView, 520, 700)
			tt.Frame()
			if err := tt.Click("保存"); err != nil {
				t.Fatal(err)
			}
			if a.commands.Len() != roots+1 {
				t.Fatal("save created extra roots")
			}
			result, _ := a.UICommandResult(a.commands.LatestID())
			if fail {
				if result.Status != "failed" || !a.settings.State.Open() || cmdkernel.Key(a.prefs) != before || settingsForm(a).Font != "native saved font" {
					t.Fatal("save failure lost state", result.Status, result.Error)
				}
			} else {
				if result.Status != "completed" || a.settings.State.Open() || a.prefs.Font != "native saved font" {
					t.Fatal("save not applied", result.Status, result.Error)
				}
				b := &App{}
				b.load()
				if b.prefs.Font != "native saved font" || b.commands.Len() != 0 || gitTask(b).Busy {
					t.Fatal("restart lost value or replayed operation")
				}
			}
		})
	}
}
func TestSettingsNativeScrollSnapshotAndRestoreRejectOldComponent(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	editSetting(a, "font", "pending scroll draft")
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	submitSettings(a, settings.Edit{Category: "diagnostics"})
	a.settings.Scrolled(0, 100000)
	tt := ui.NewTester(a.settingsView, 720, 400)
	tt.Frame()
	_, reading, mounted := a.settingsUI.Reading()
	if !mounted || reading.Y <= 0 || reading.Y >= 100000 {
		t.Fatal("native scroll was not clamped", reading)
	}
	tt.Frame()
	if y := a.settings.State.Save().SettingsY; y != reading.Y {
		t.Fatal("the state did not follow the drawing", y, reading.Y)
	}
	// Until the next drawing the component knows better.
	a.settings.Scrolled(0, 5)
	if y := a.settings.Saved(a.settingsHost()).SettingsY; y != reading.Y {
		t.Fatal("the position is not read from the component", y)
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Panels.SettingsY != reading.Y {
		t.Fatal("snapshot missed post-layout reading", saved.Panels.SettingsY, reading.Y)
	}
	saved.Panels.SettingsY = 31
	panels := saved.Panels
	a.resume.panels = &panels
	a.restorePanels()
	if a.settings.Saved(a.settingsHost()).SettingsY != 31 {
		t.Fatal("old native state replaced restored coordinates")
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	_ = ui.NewTester(b.settingsView, 520, 700)
	if settingsForm(b).Font != "pending scroll draft" || b.prefs.Font == settingsForm(b).Font || b.commands.Len() != 0 || gitTask(b).Busy {
		t.Fatal("restore replayed or applied draft")
	}
}

func TestCLINarrowSettingsHasOneConnectionSurface(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	submitSettings(a, settings.Edit{Category: "connection"})
	for _, width := range []int{530, 1024} {
		tt := ui.NewTester(a.managementView, width, 590)
		settleKeyboard(tt)
		if tt.HasText("连接配置") || tt.HasText("AI 授权") || tt.HasText("允许读取已加载正文") {
			t.Fatal("retired controls still visible")
		}
		for _, label := range []string{"本机 CLI 连接", "复制状态命令", "复制给 AI"} {
			rect, ok := tt.Find(label)
			if !ok || rect.W < 1 || rect.X < 0 || rect.X+rect.W > float32(width) || rect.Y+rect.H > 590 {
				t.Fatal(width, label, rect, tt.Texts())
			}
		}
	}
}

func TestSettingsFrameShowsTheTriedProgramAndTheRunningServer(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	wrapper := appGitWrapper(t)
	result := a.ExecuteUICommand(a.pageCommandRequest("git.configure", string(cmdexec.EncodeArgs(settingExample{Executable: cmdexec.Text(wrapper)}))))
	var running, idle settingsFrame
	draw := func(into *settingsFrame) {
		ui.NewTester(func(c *ui.Context) { *into = a.settingsFrame(c) }, 720, 400).Frame()
	}
	draw(&running)
	if git := running.model.Values().Git; running.cancel == nil || !git.Busy || git.CancelKey == "" {
		t.Fatal("the running trial cannot be canceled", running.cancel, git)
	}
	identity := running.model.Values().Git.CancelKey
	if err := a.cancelSettingsTask(running, identity+"x"); err == nil || !gitTask(a).Busy {
		t.Fatal("a trial that was not drawn was canceled", err)
	}
	if err := a.cancelSettingsTask(running, identity); err != nil {
		t.Fatal(err)
	}
	if got := wait(result.RequestID); got.Status != "canceled" {
		t.Fatal(got)
	}
	if err := a.cancelSettingsTask(running, identity); err == nil {
		t.Fatal("a trial that has ended was canceled")
	}
	result = a.ExecuteUICommand(a.pageCommandRequest("git.configure", string(cmdexec.EncodeArgs(settingExample{Executable: cmdexec.Text(wrapper)}))))
	if err := a.cancelSettingsTask(running, identity); err == nil || !gitTask(a).Busy {
		t.Fatal("the button of the last trial canceled the next one", err)
	}
	if got := wait(result.RequestID); got.Status != "completed" {
		t.Fatal(got)
	}
	draw(&idle)
	if err := a.cancelSettingsTask(idle, ""); err == nil {
		t.Fatal("there was nothing to cancel")
	}
	if git := idle.model.Values().Git; idle.cancel != nil || git.Busy || git.CancelKey != "" || git.CurrentPath != wrapper {
		t.Fatal("the finished trial is not shown", idle.cancel, git)
	}
	text := func(s string) string { return s }
	off := a.settingsCLI(text).Status
	a.automation.server = &automation.Server{}
	on := a.settingsCLI(text).Status
	a.automation.err = "socket in use"
	failed := a.settingsCLI(text).Status
	a.automation.server, a.automation.err = nil, ""
	if off != a.tr("已停用") || on != a.tr("已启动") || failed != "socket in use" {
		t.Fatal(off, on, failed)
	}
}

func TestSettingsUnderTheThemeEditorAreRestoredWhole(t *testing.T) {
	for _, returns := range []bool{true, false} {
		b := &App{prefs: defaults()}
		b.prefs.DiffMarkerPosition = preferences.MarkersNative
		b.resume = &workspaceRuntime{panels: &savedPanels{savedTheme: savedTheme{ThemeEditor: themeedit.State{Open: true, ReturnSettings: returns}}, SavedSettings: settings.SavedSettings{SettingsDraft: preferences.Form{Font: "typed"}}}}
		b.restorePanels()
		if got := settingsForm(b); got.Font != "typed" || (got.DiffMarkerPosition == preferences.MarkersNative) != returns {
			t.Error(returns, got.Font, got.DiffMarkerPosition)
		}
	}
}

func TestSettingsWindowOffersItsTextsToTheKeyboard(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	submitSettings(a, settings.Edit{Category: "repository"})
	var want string
	_ = ui.NewTester(func(c *ui.Context) {
		a.settingsView(c)
		for _, f := range a.settingsFrame(c).model.Fields() {
			if f.Name == "gitExecutable" {
				want = f.InputKey
			}
		}
	}, 800, 700)
	if a.keyboardUI == nil || want == "" || !slices.Contains(a.keyboardUI.InputKeys(), want) {
		t.Fatal("the program cannot take the focus", want)
	}
}
