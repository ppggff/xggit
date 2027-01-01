package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/theme"
	"xggit/internal/preferences"
	"xggit/internal/themeedit"
	"xggit/internal/themeui"
	"xggit/internal/themeview"
	"xggit/internal/workspacesnapshot"
)

func drawnTheme(a *App) themeFrame {
	var frame themeFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.themeFrame(c) }, 900, 600)
	return frame
}

func themeOrder(f themeFrame, kind themeview.ActionKind, name, value string) themeui.Action {
	v := f.model.Values()
	return themeui.Action{Kind: kind, Scene: v.Scene, Token: v.Token, Name: name, Value: value, Source: "button"}
}

func TestThemeReportRunsItsControlsInOrder(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	f := drawnTheme(a)
	reading := f.model.Values().Reading
	name, hex := themeOrder(f, themeview.Edit, "name", "Both"), themeOrder(f, themeview.Edit, "hex", "#123456")
	name.Source = "menu"
	if err := a.consumeThemeReport(f, themeui.Report{Reading: reading, Actions: []themeui.Action{name, hex}}); err != nil || themeShown(a).Draft.Name != "Both" || themeShown(a).Hex != "#123456" {
		t.Fatal("typing in one drawing stopped halfway", err, themeShown(a).Hex)
	}
	if first := a.actions.Snapshot(); len(first) < 2 || first[len(first)-2].Command.Source != "menu" || first[len(first)-1].Command.Source != "button" {
		t.Error("the source of a control got lost")
	}

	f = drawnTheme(a)
	if err := a.consumeThemeReport(f, themeui.Report{Reading: f.model.Values().Reading, Actions: []themeui.Action{themeOrder(f, themeview.Group, "", "graph"), themeOrder(f, themeview.Edit, "name", "Late")}}); err != nil || themeShown(a).Group == "" || themeShown(a).Draft.Name != "Both" {
		t.Error("a control ran after another had changed the window", err, themeShown(a).Draft.Name)
	}
}

func TestThemeReportOfAnotherDrawingIsLeftOut(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	f := drawnTheme(a)
	reading := f.model.Values().Reading
	reading.X, reading.Y = 3, 40
	if err := a.consumeThemeReport(f, themeui.Report{Reading: reading, Inputs: []themeui.Input{{Key: "theme/other"}}}); err == nil {
		t.Error("an unknown field was registered")
	}
	if err := a.consumeThemeReport(f, themeui.Report{Reading: reading}); err != nil {
		t.Fatal(err)
	}
	if saved := a.themes.Saved(a.themeHost()); saved.X != 3 || saved.Y != 40 {
		t.Error("the scroll position was not kept", saved.X, saved.Y)
	}
	themeRun(t, a, "theme.edit", themeExample{Name: "Other"})
	reading.Y = 80
	if err := a.consumeThemeReport(f, themeui.Report{Reading: reading}); err == nil || a.themes.Saved(a.themeHost()).Y == 80 {
		t.Error("the report of an earlier drawing was accepted")
	}
}

func TestThemeRefusalGoesAwayWithTheNextControl(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	f := drawnTheme(a)
	report := func(action themeui.Action) error {
		return a.consumeThemeReport(f, themeui.Report{Reading: f.model.Values().Reading, Actions: []themeui.Action{action}})
	}
	if err := report(themeOrder(f, themeview.Delete, "", "custom:none")); err == nil || themeReport(a).Error == "" {
		t.Fatal("a refused control showed no reason", err)
	}
	shown := themeOrder(f, themeview.Preview, "", "")
	shown.Enabled = themeShown(a).Preview
	if err := report(shown); err != nil || themeReport(a).Error != "" {
		t.Error("the reason stayed after a control that was accepted", err, themeReport(a).Error)
	}
}

func TestThemeWindowCancelsOnlyTheDialogThatItShowed(t *testing.T) {
	a, queue, path, _ := themeFileFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	if r := a.ExecuteUICommand(a.pageExportRequest("theme.import", themeExample{Path: path})); r.Status != "accepted" {
		t.Fatal(r)
	}
	f := drawnTheme(a)
	identity := f.model.Values().Job.Identity
	if identity == "" {
		t.Fatal("the running dialog is not shown")
	}
	if err := a.cancelThemeFile(f, identity+"x"); err == nil || !strings.Contains(err.Error(), "已变化") || !a.chooseJob.Busy {
		t.Error("another dialog was canceled", err)
	}
	if err := a.cancelThemeFile(f, identity); err != nil || a.chooseJob.Busy {
		t.Fatal(err)
	}
	replacement := a.ExecuteUICommand(a.pageExportRequest("theme.import", themeExample{Path: path}))
	if replacement.Status != "accepted" {
		t.Fatal(replacement)
	}
	if err := a.cancelThemeFile(f, identity); err == nil || !strings.Contains(err.Error(), "已变化") || !a.chooseJob.Busy {
		t.Error("the dialog of an earlier drawing was canceled", err)
	}
	if r := waitExport(t, a, queue, replacement); r.Status != "completed" || len(presentationFacts(r, "theme.imported")) != 1 || a.chooseJob.Busy {
		t.Fatal("replacement lost its import", r.Status, r.Error)
	}
}

func TestThemeWindowStaysBehindTheCommandForm(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	_ = ui.NewTester(a.themeEditorView, 900, 600)
	if a.themeUI != nil {
		t.Error("the editor was drawn over the form")
	}
	a.commandPanel.State = a.commandPanel.WithVisibility(false, a.commandPanel.Session())
	_ = ui.NewTester(a.themeEditorView, 900, 600)
	if scene, _, ok := a.themeUI.Reading(); !ok || scene != a.themeReadingScene {
		t.Error("the window does not know its scene")
	}
	a.themeReadingScene = "another"
	a.themes.Scrolled(theme.Reading{Y: 9, Version: drawnTheme(a).model.Values().Reading.Version})
	if saved := a.themes.Saved(a.themeHost()); saved.Y != 9 {
		t.Error("the position of another window was used", saved)
	}
}

func TestThemeSettingsReadAndShowTheForm(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	s := themeSettings{a}
	if s.Form() != (theme.Form{Open: true, Session: a.settings.State.Session(), Theme: settingsForm(a).Theme}) {
		t.Error(s.Form())
	}
	if s.FormKey("ocean") == s.FormKey("gitweb") || s.FormKey(settingsForm(a).Theme) != a.settings.State.Key(a.tr) {
		t.Error("the key of the form ignores its theme")
	}
	a.exports.Slot().Busy = true
	if !(themeFiles{a}).Exporting() {
		t.Error("an open dialog is not reported")
	}
	a.uiPost = nil
	if (themeFiles{a}).Windowed() {
		t.Error("a dialog needs a window")
	}
}

func TestThemeEditorKeepsWhatSurroundsIt(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.GraphLaneSpacing = 24 })
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	if a.settings.State.Open() || !a.otherWorkspacePanelOpen() {
		t.Fatal("the editor does not cover the settings")
	}
	auxiliaryRun(t, a, "history.graph.spacing", spacingInput{Value: "32"})
	if settingsForm(a).GraphLaneSpacing != 32 {
		t.Error("the settings behind the editor missed a change")
	}
	themeRun(t, a, "theme.duplicate", themeExample{Target: "ocean"})
	themeRun(t, a, "theme.save", cmdexec.Empty{})
	own := a.prefs.Theme
	themeRun(t, a, "theme.apply", themeExample{Target: "ocean"})
	themeRun(t, a, "theme.editor", themeExample{Target: own})
	if target := a.commandFormDefaults("theme.export")["target"]; target != own {
		t.Error("the form does not name the theme that is edited", target, own)
	}
	saved := workspaceState{Panels: savedPanels{savedTheme: savedTheme{ThemeEditor: themeShown(a), ThemeEditorX: 2, ThemeEditorY: 5}}}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if v := b.themes.Saved(b.themeHost()); v.X != 2 || v.Y != 5 {
		t.Error("the scroll position was not restored", v.X, v.Y)
	}
}

func TestUnusableThemeFallsBackWhenTheApplicationStarts(t *testing.T) {
	a, _, _ := operationFixture(t)
	stored := a.prefs
	stored.Theme = "custom:broken"
	stored.CustomThemes = map[string]themeedit.Definition{"custom:broken": {Version: 1, ID: "custom:broken", Name: "Broken", Base: "missing"}}
	if err := a.persistPrefs(stored); err != nil {
		t.Fatal(err)
	}
	b := &App{}
	b.load()
	if b.prefs.Theme != "" || !strings.Contains(b.error, "主题") {
		t.Error("a theme that cannot be used was kept", b.prefs.Theme, b.error)
	}
}

func TestFirstFontOfARegionCanBeEdited(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Typefaces = nil })
	r := a.ExecuteUICommand(a.pageCommandRequest("settings.edit", `{"fields":[{"name":"typeface.files.size","value":"15"}]}`))
	if r.Status != "completed" || settingsForm(a).Typefaces["files"] != (workspacesnapshot.AppTypeface{Size: 15}) {
		t.Error(r.Error, settingsForm(a).Typefaces)
	}
}
