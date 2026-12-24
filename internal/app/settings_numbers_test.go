package app

import (
	"github.com/egoist/mygo/ui"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"
	"xggit/internal/viewstate"
)

func TestSettingsNumberDefaultOwnershipAndPaintDoesNotPublish(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	before := a.settingsNumbers()
	roots := len(a.commands.order)
	prefs := cmdkernel.Key(a.prefs)
	token := a.settingsFormState().Token
	if len(before) != 5 {
		t.Fatal("opener omitted default drafts", before)
	}
	tt := ui.NewTester(func(c *ui.Context) { renderSettingsNumberFixture(t, c, a, "fontSize") }, 520, 350)
	tt.Frame()
	if !reflect.DeepEqual(before, a.settingsNumbers()) || len(a.commands.order) != roots || cmdkernel.Key(a.prefs) != prefs || a.settingsFormState().Token != token {
		t.Fatal("paint initialized business state or published a command")
	}
}

func TestSettingsGraphLaneSpacingDraftAndRestart(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	if a.UIState().Layout.GraphLaneSpacing != 24 || a.settingsNumbers()["graphLaneSpacing"].Text != "24" {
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
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "graphLaneSpacing", Value: "49"}}})
	invalid := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Args{}))
	if a.settingsNumbers()["graphLaneSpacing"].Valid || invalid.Status != "rejected" || a.UIState().Layout.GraphLaneSpacing != 24 {
		t.Fatal("out-of-range spacing was accepted", invalid)
	}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "graphLaneSpacing", Value: "40"}}})
	result := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Args{}))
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
	if restarted.settingsDraft.GraphLaneSpacing != 40 || restarted.settingsNumbers()["graphLaneSpacing"].Text != "40" || len(restarted.commands.order) != 0 {
		t.Fatal("legacy draft did not inherit saved spacing without replay")
	}
}

func TestSettingsNumberPendingNativeEditCannotCrossReopen(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	reopen := false
	tt := ui.NewTester(func(c *ui.Context) {
		if reopen {
			auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "settings"})
			auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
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
	before := a.settingsNumbers()["fontSize"]
	roots := len(a.commands.order)
	reopen = true
	tt.Type("-")
	if a.settingsNumbers()["fontSize"] != before || len(a.commands.order) != roots+2 {
		t.Fatal("old native input wrote replacement settings scene", a.settingsNumbers())
	}
	r, _ = tt.Find("size")
	tt.ClickAt(r.X+12, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-")
	tt.Type("2")
	if a.settingsNumbers()["fontSize"].Text != "-2" || a.settingsNumbers()["fontSize"].Valid {
		t.Fatal("continuous invalid draft or caret lost", a.settingsNumbers())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("16")
	if a.settingsDraft.FontSize != 16 || a.prefs.FontSize == 16 {
		t.Fatal("numeric input did not use draft publication")
	}
}

func TestSettingsNumberSnapshotInstallationKeepsInvalidTextAndDetachedReading(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	key, _, _, _, _ := a.settingsNumberSpec("fontSize", a.settingsDraft)
	saved := map[string]*viewstate.NumberInput{key: {NumberDraft: viewstate.NumberDraft{Draft: "1e", Valid: true, Initialized: true}, InputReading: viewstate.InputReading{Anchor: 1, Caret: 2, Focused: true}}}
	panels := savedPanels{Settings: true, SettingsDraft: a.settingsDraft, Numbers: saved}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &panels}}
	b.restorePanels()
	got := b.numberDrafts[key]
	if got == saved[key] || got.Draft != "1e" || got.Valid || got.Anchor != 1 || got.Caret != 2 || !got.Focused || !got.RestoreNext || len(b.commands.order) != 0 {
		t.Fatal("numeric restore shared state, lost draft or replayed", got)
	}
	got.Caret = 0
	if saved[key].Caret != 2 || !saved[key].Valid {
		t.Fatal("snapshot shared native reading pointer")
	}
	// The feedback port cannot publish a draft or request a new restoration.
	prior := got.NumberDraft
	b.installSettingsNumberReading(key, b.settingsSession, viewstate.InputReading{Anchor: -3, Caret: 999, RestoreNext: true})
	if got.NumberDraft != prior || got.Anchor != 0 || got.Caret != len(got.Draft) || got.RestoreNext || len(b.commands.order) != 0 {
		t.Fatal("reading feedback escaped its component fields")
	}
	before := *got
	b.installSettingsNumberReading(key, b.settingsSession+1, viewstate.InputReading{Caret: 1})
	if *got != before {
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
	frame := a.settingsProjection(c)
	fields := []settingsview.Field{}
	for _, field := range frame.model.Fields() {
		if field.Name == name {
			field.Caption = "size"
			fields = append(fields, field)
		}
	}
	values := frame.model.Values()
	values.Category = settingsview.FieldCategory(name)
	frame.model = settingsview.New(values, fields, map[string]string{"设置": "设置", "保存": "保存", "取消": "取消"})
	report := a.settingsUI.Render(c, frame.model)
	a.settingsReadingScene = frame.model.Values().Scene
	if err := a.consumeSettingsReport(frame, report); err != nil {
		t.Fatal(err)
	}
}
