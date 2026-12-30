package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/settings"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"
	"xggit/internal/viewstate"

	"github.com/egoist/mygo/ui"
)

func TestSettingsNumberDefaultOwnershipAndPaintDoesNotPublish(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	before := a.settings.State.Numbers(a.tr)
	roots := a.commands.Len()
	prefs := cmdkernel.Key(a.prefs)
	token := a.settings.Report(a.settingsHost()).Token
	if len(before) != 5 {
		t.Fatal("opener omitted default drafts", before)
	}
	tt := ui.NewTester(func(c *ui.Context) { renderSettingsNumberFixture(t, c, a, "fontSize") }, 520, 350)
	tt.Frame()
	if !reflect.DeepEqual(before, a.settings.State.Numbers(a.tr)) || a.commands.Len() != roots || cmdkernel.Key(a.prefs) != prefs || a.settings.Report(a.settingsHost()).Token != token {
		t.Fatal("paint initialized business state or published a command")
	}
}

func TestSettingsGraphLaneSpacingDraftAndRestart(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	if a.UIState().Layout.GraphLaneSpacing != 24 || a.settings.State.Numbers(a.tr)["graphLaneSpacing"].Text != "24" {
		t.Fatal("initial spacing differs from the previous built-in spacing")
	}
	tt := ui.NewTester(func(c *ui.Context) { renderSettingsNumberFixture(t, c, a, "graphLaneSpacing") }, 520, 350)
	r, ok := tt.Find("size")
	if !ok {
		t.Fatal("branch spacing number input absent")
	}
	tt.ClickAt(r.X+12, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("40")
	state := a.UIState()
	if state.Layout.GraphLaneSpacing != 24 || state.Drafts.Settings.GraphLaneSpacing != 40 {
		t.Fatal("editing spacing modified applied settings or lost the draft")
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "graphLaneSpacing", Value: "49"}}})
	invalid := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if a.settings.State.Numbers(a.tr)["graphLaneSpacing"].Valid || invalid.Status != "rejected" || a.UIState().Layout.GraphLaneSpacing != 24 {
		t.Fatal("out-of-range spacing was accepted", invalid)
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "graphLaneSpacing", Value: "40"}}})
	result := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if result.Status != "completed" || a.UIState().Layout.GraphLaneSpacing != 40 {
		t.Fatal("new spacing was not applied", result)
	}
	restarted := &App{}
	restarted.load()
	if restarted.UIState().Layout.GraphLaneSpacing != 40 {
		t.Fatal("new spacing did not survive restart")
	}
	legacy := savedPanels{Settings: true}
	restarted.resume = &workspaceRuntime{panels: &legacy}
	restarted.restorePanels()
	if settingsForm(restarted).GraphLaneSpacing != 40 || restarted.settings.State.Numbers(restarted.tr)["graphLaneSpacing"].Text != "40" || restarted.commands.Len() != 0 {
		t.Fatal("legacy draft did not inherit saved spacing without replay")
	}
}

func TestSettingsNumberPendingNativeEditCannotCrossReopen(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	reopen := false
	tt := ui.NewTester(func(c *ui.Context) {
		if reopen {
			auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
			auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
			reopen = false
		}
		renderSettingsNumberFixture(t, c, a, "fontSize")
	}, 520, 350)
	r, ok := tt.Find("size")
	if !ok {
		t.Fatal("number input absent")
	}
	tt.ClickAt(r.X+12, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	before := a.settings.State.Numbers(a.tr)["fontSize"]
	roots := a.commands.Len()
	reopen = true
	tt.Type("-")
	if a.settings.State.Numbers(a.tr)["fontSize"] != before || a.commands.Len() != roots+2 {
		t.Fatal("old native input wrote replacement settings scene", a.settings.State.Numbers(a.tr))
	}
	r, _ = tt.Find("size")
	tt.ClickAt(r.X+12, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-")
	tt.Type("2")
	if a.settings.State.Numbers(a.tr)["fontSize"].Text != "-2" || a.settings.State.Numbers(a.tr)["fontSize"].Valid {
		t.Fatal("continuous invalid draft or caret lost", a.settings.State.Numbers(a.tr))
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("16")
	if settingsForm(a).FontSize != 16 || a.prefs.FontSize == 16 {
		t.Fatal("numeric input did not use draft publication")
	}
}

func TestSettingsNumberSnapshotInstallationKeepsInvalidTextAndDetachedReading(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	const key = "font-size"
	saved := map[string]*viewstate.NumberInput{key: {NumberDraft: viewstate.NumberDraft{Draft: "1e", Valid: true, Initialized: true}, InputReading: viewstate.InputReading{Anchor: 1, Caret: 2, Focused: true}}}
	panels := savedPanels{SavedSettings: settings.SavedSettings{Settings: true, SettingsDraft: settingsForm(a), Numbers: saved}}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &panels}}
	b.restorePanels()
	number := func() viewstate.NumberInput { return *b.settings.State.Save().Numbers[key] }
	got := number()
	if got.Draft != "1e" || got.Valid || got.Anchor != 1 || got.Caret != 2 || !got.Focused || !got.RestoreNext || b.commands.Len() != 0 {
		t.Fatal("numeric restore shared state, lost draft or replayed", got)
	}
	if saved[key].Caret != 2 || !saved[key].Valid {
		t.Fatal("snapshot shared native reading pointer")
	}
	// The feedback port cannot publish a draft or request a new restoration.
	read := func(session uint64, reading viewstate.InputReading) {
		b.settings.Read(b.settingsHost(), session, []settingsui.NumberReading{{Key: key, Reading: reading}})
	}
	prior := got.NumberDraft
	read(b.settings.State.Session(), viewstate.InputReading{Anchor: -3, Caret: 999, RestoreNext: true})
	got = number()
	if got.NumberDraft != prior || got.Anchor != 0 || got.Caret != len(got.Draft) || got.RestoreNext || b.commands.Len() != 0 {
		t.Fatal("reading feedback escaped its component fields")
	}
	before := got
	read(b.settings.State.Session()+1, viewstate.InputReading{Caret: 1})
	if number() != before {
		t.Fatal("old reading feedback crossed scene")
	}

}

// Exercise the actual settings renderer/host port with one projected row; this
// keeps numeric native-edit tests independent of the form's scroll position.
func renderSettingsNumberFixture(t *testing.T, c *ui.Context, a *App, name string) {
	t.Helper()
	if a.settingsUI == nil {
		a.settingsUI = settingsui.New()
	}
	frame := a.settingsFrame(c)
	fields := []settingsview.Field{}
	for _, field := range frame.model.Fields() {
		if field.Name == name {
			field.Caption = "size"
			fields = append(fields, field)
		}
	}
	values := frame.model.Values()
	if len(fields) != 1 {
		t.Fatal("missing number field", name)
	}
	values.Category = fields[0].Category
	frame.model = settingsview.New(values, fields, map[string]string{"设置": "设置", "保存": "保存", "取消": "取消"})
	report := a.settingsUI.Render(c, frame.model)
	a.settingsReadingScene = frame.model.Values().Scene
	if err := a.consumeSettingsReport(frame, report); err != nil {
		t.Fatal(err)
	}
}
