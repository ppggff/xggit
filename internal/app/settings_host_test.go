package app

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/settingsui"

	"github.com/egoist/mygo/ui"
)

func TestSettingsProjectionCoversDeclaredFieldsWithoutAliasingDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	var names []string
	before := a.settingsFormState()
	roots := len(a.commands.order)
	_ = ui.NewTester(func(c *ui.Context) {
		frame := a.settingsProjection(c)
		fields := frame.model.Fields()
		names = nil
		for _, field := range fields {
			names = append(names, field.Name)
		}
		fields[0].Value = "mutated"
		fields[0].Options[0].Value = "mutated"
	}, 520, 700)
	want := slices.Clone(settingsDraftFields)
	slices.Sort(want)
	slices.Sort(names)
	if !reflect.DeepEqual(want, names) || !reflect.DeepEqual(a.settingsFormState(), before) || len(a.commands.order) != roots {
		t.Fatal("projection omits fields, aliases draft or executes", names)
	}
}
func TestSettingsPanelJumpClosesAlongTheOpeningExecution(t *testing.T) {
	for _, surface := range []string{"版本与更新", "诊断控制台"} {
		t.Run(surface, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			queue := fileSelectionQueue(a)
			t.Cleanup(func() { a.cancelUICommands(); logTask(a).Stop(); logFollow(a).Stop() })
			auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
			a.editSetting("font", "unsubmitted font", "test")
			if surface == "诊断控制台" {
				a.submitSettingsEdit("test", settingsEditRequest{Category: "diagnostics"})
			}
			draft := a.settingsDraft.Font
			before := len(a.commands.order)
			tt := ui.NewTester(a.settingsView, 520, 700)
			tt.Frame()
			if err := tt.Click(surface); err != nil {
				t.Fatal(err)
			}
			for logTask(a).Busy {
				fileSelectionApply(t, queue)
			}
			if len(a.commands.order) != before+1 || a.settings || a.settingsDraft.Font != draft {
				t.Fatal("jump lost draft or created extra close root", len(a.commands.order)-before, a.settings, a.error)
			}
			result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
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
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			a.editSetting("font", "replacement font", "test")
			replace = false
		}
		a.settingsView(c)
	}, 520, 700)
	bounds, ok := tt.Find("保存")
	if !ok {
		t.Fatal("save absent")
	}
	before := len(a.commands.order)
	prefs := cmdkernel.Key(a.prefs)
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if !a.settings || a.settingsDraft.Font != "replacement font" || cmdkernel.Key(a.prefs) != prefs || len(a.commands.order) != before+1 {
		t.Fatal("old pending click applied a new draft")
	}
}

func TestSettingsSameReportProbesTheAcceptedEditPrefix(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	wrapper := appGitWrapper(t)
	var frame settingsFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.settingsProjection(c) }, 520, 700)
	values := frame.model.Values()
	report := settingsui.Report{Actions: []settingsui.Action{
		{Kind: settingsui.Edit, Scene: values.Scene, Token: values.FormToken, Name: "gitExecutable", Value: wrapper, Source: "button"},
		{Kind: settingsui.ProbeGit, Scene: values.Scene, Token: values.FormToken, Source: "button"},
	}}
	if err := a.consumeSettingsReport(frame, report); err != nil {
		t.Fatal(err)
	}
	id := a.commands.order[len(a.commands.order)-1]
	result := wait(id)
	if result.Status != "completed" || gitProgram(a).Candidate != wrapper || gitProgram(a).Probe == nil || gitProgram(a).Probe.Executable != wrapper || a.settingsDraft.GitExecutable != wrapper || a.prefs.GitExecutable != "" {
		t.Fatal("probe lost accepted draft or applied settings", result.Status, result.Error, gitProgram(a).Candidate)
	}
}
func TestSettingsNumericReadingIsInstalledAfterTheBusinessDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	tt := ui.NewTester(func(c *ui.Context) { renderSettingsNumberFixture(t, c, a, "fontSize") }, 520, 350)
	bounds, ok := tt.Find("size")
	if !ok {
		t.Fatal("number absent")
	}
	tt.ClickAt(bounds.X+12, bounds.Y+bounds.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("18")
	key, _, _, _, _ := a.settingsNumberSpec("fontSize", a.settingsDraft)
	number := a.numberDrafts[key]
	if number.Draft != "18" || number.Caret != 2 || number.Anchor != 2 || a.settingsDraft.FontSize != 18 || a.prefs.FontSize == 18 {
		t.Fatal("native reading preceded business publication", number)
	}
}

func TestSettingsNativeSaveAndFailurePreserveDraftAndRestart(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "saved", true: "write-failed"}[fail], func(t *testing.T) {
			a, _, _ := operationFixture(t)
			auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
			a.editSetting("font", "native saved font", "test")
			before := cmdkernel.Key(a.prefs)
			if fail {
				if err := os.Remove(prefPath()); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err := os.Mkdir(prefPath(), 0700); err != nil {
					t.Fatal(err)
				}
			}
			roots := len(a.commands.order)
			tt := ui.NewTester(a.settingsView, 520, 700)
			tt.Frame()
			if err := tt.Click("保存"); err != nil {
				t.Fatal(err)
			}
			if len(a.commands.order) != roots+1 {
				t.Fatal("save created extra roots")
			}
			result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
			if fail {
				if result.Status != "failed" || !a.settings || cmdkernel.Key(a.prefs) != before || a.settingsDraft.Font != "native saved font" {
					t.Fatal("save failure lost state", result.Status, result.Error)
				}
			} else {
				if result.Status != "completed" || a.settings || a.prefs.Font != "native saved font" {
					t.Fatal("save not applied", result.Status, result.Error)
				}
				b := &App{}
				b.load()
				if b.prefs.Font != "native saved font" || len(b.commands.order) != 0 || gitTask(b).Busy {
					t.Fatal("restart lost value or replayed operation")
				}
			}
		})
	}
}
func TestSettingsNativeScrollSnapshotAndRestoreRejectOldComponent(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	a.editSetting("font", "pending scroll draft", "test")
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	a.submitSettingsEdit("test", settingsEditRequest{Category: "diagnostics"})
	a.settingsScroll.Y = 100000
	tt := ui.NewTester(a.settingsView, 720, 400)
	tt.Frame()
	_, reading, mounted := a.settingsUI.Reading()
	if !mounted || reading.Y <= 0 || reading.Y >= 100000 {
		t.Fatal("native scroll was not clamped", reading)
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
	b := &App{prefs: a.prefs, settingsUI: a.settingsUI, settingsReadingScene: a.settingsReadingScene, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if b.settingsReadingValue().Y != 31 {
		t.Fatal("old native state replaced restored coordinates")
	}
	_ = ui.NewTester(b.settingsView, 520, 700)
	if b.settingsDraft.Font != "pending scroll draft" || b.prefs.Font == b.settingsDraft.Font || len(b.commands.order) != 0 || gitTask(b).Busy {
		t.Fatal("restore replayed or applied draft")
	}
}

func TestCLINarrowSettingsHasOneConnectionSurface(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	a.submitSettingsEdit("test", settingsEditRequest{Category: "connection"})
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
