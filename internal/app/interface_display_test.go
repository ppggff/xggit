package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/workspacecodec"

	"xggit/internal/cmdexec"
	"xggit/internal/preferences"
	"xggit/internal/typeface"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

func TestInterfaceZoomRestoresPreferencesAndKeepsNativeControlClickable(t *testing.T) {
	a, s, page := operationFixture(t)
	a.prefs.Font, a.prefs.FontSize = "Menlo", 16
	a.prefs.Typefaces = map[string]workspacesnapshot.AppTypeface{"files": {Family: "Georgia", Size: 19}}
	var zoom float32
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		zoom = c.Zoom()
	}, 1200, 800)
	if zoom != 1 {
		t.Fatal("default zoom", zoom)
	}
	for _, expected := range []int{110, 125} {
		result := a.ExecuteUICommand(commandRequest("interface.zoom", `{"direction":"in"}`))
		if result.Status != "completed" || len(presentationFacts(result, "settings.interface.zoom.saved")) != 1 {
			t.Fatal(result)
		}
		tt.Frame()
		state := a.UIState()
		if zoom != float32(expected)/100 || state.Layout.InterfaceZoom != expected || state.Layout.FontSize != 16 || state.Layout.Font != "Menlo" || state.Layout.Typefaces["files"].Size != 19 {
			t.Fatal(zoom, state.Layout)
		}
		if a.current() != s || s.current() != page {
			t.Fatal("zoom retargeted the workspace")
		}
	}
	if err := tt.Click("活动与最近浏览"); err != nil || !a.activity.State.Open() {
		t.Fatal("scaled native activity button did not receive the click", err)
	}
	var restored App
	restored.load()
	if got := restored.UIState().Layout; got.InterfaceZoom != 125 || got.FontSize != 16 || got.Typefaces["files"].Family != "Georgia" {
		t.Fatal(got)
	}
	before := a.prefs
	if err := os.Remove(prefPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Clean(prefPath()), 0700); err != nil {
		t.Fatal(err)
	}
	result := a.ExecuteUICommand(commandRequest("interface.zoom", `{"direction":"reset"}`))
	if result.Status == "completed" || a.prefs.InterfaceZoom != before.InterfaceZoom {
		t.Fatal("failed save published another magnification", result)
	}
}

func TestRegionTypefacesUseSettingsDraftAndKeepIndependentFallbacks(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.prefs.Font, a.prefs.FontSize = "Menlo", 14
	a.prefs.InterfaceZoom = 125
	installSettingsViewFixture(a)
	auxiliaryRun(t, a, "settings.edit", settingExample{Category: "typefaces"})
	tt := ui.NewTester(a.settingsView, 1040, 820)
	if err := tt.Click("左侧栏字号 · 默认字号"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("18 点"); err != nil {
		t.Fatal(err)
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{
		{Name: "typeface.sidebar.family", Value: "Georgia"},
		{Name: "typeface.diff.size", Value: "20"},
	}})
	if settingsForm(a).Typefaces["sidebar"].Size != 18 || len(a.prefs.Typefaces) != 0 {
		t.Fatal("draft applied early", settingsForm(a).Typefaces)
	}
	encoded, err := json.Marshal(workspacecodec.EncodeReadingPreferences(a.settings.State.Form()))
	if err != nil {
		t.Fatal(err)
	}
	var draft workspacesnapshot.AppReadingPrefs
	if err := json.Unmarshal(encoded, &draft); err != nil {
		t.Fatal(err)
	}
	restoredDraft := workspacecodec.DecodeReadingPreferences(draft)
	editForm(a, func(f *preferences.Form) { *f = restoredDraft })
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	var restored App
	restored.load()
	for _, expected := range []struct {
		region, family string
		size           float32
	}{{"sidebar", "Georgia", 18}, {"diff", "Menlo", 20}, {"source", "Menlo", 14}, {"blame", "Menlo", 14}} {
		family, size := typeface.Of(restored.prefs.Typefaces, expected.region, restored.prefs.Font, restored.prefs.FontSize)
		if family != expected.family || size != expected.size {
			t.Fatal(expected.region, family, size)
		}
	}
	if restored.UIState().Layout.InterfaceZoom != 125 {
		t.Fatal("applying typography changed interface zoom")
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{
		{Name: "typeface.sidebar.family", Value: ""},
		{Name: "typeface.sidebar.size", Value: "0"},
		{Name: "typeface.diff.size", Value: "0"},
	}})
	encoded, err = json.Marshal(workspacecodec.EncodeReadingPreferences(a.settings.State.Form()))
	if err != nil {
		t.Fatal(err)
	}
	draft = workspacesnapshot.AppReadingPrefs{}
	if err := json.Unmarshal(encoded, &draft); err != nil {
		t.Fatal(err)
	}
	if draft.Typefaces == nil || len(draft.Typefaces) != 0 {
		t.Fatal("workspace round trip did not preserve clearing all overrides")
	}
}
