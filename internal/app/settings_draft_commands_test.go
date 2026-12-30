package app

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"
	"xggit/internal/workspacecodec"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/feature"
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

func TestSettingsEditAtomicDraftsPersistenceAndFacts(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	pref := cmdkernel.Key(a.prefs)
	oldFont, oldSize := settingsForm(a).Font, settingsForm(a).FontSize
	token := a.settings.Report(a.settingsHost()).Token
	r := auxiliaryRun(t, a, "settings.edit", settingExample{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "font", Value: "Unsubmitted font"}, {Name: "fontSize", Value: "-"}, {Name: "autoHistoryLimit", Value: "unfinished limit"}, {Name: "wrap", Value: "true"}, {Name: "theme", Value: "accent-light"}, {Name: "logFileMiB", Value: "2"}, {Name: "logOutputKiB", Value: "256"}}})
	if settingsForm(a).Font != "Unsubmitted font" || settingsForm(a).FontSize != oldSize || a.settings.State.Numbers(a.tr)["fontSize"].Valid || a.settings.State.LimitText() != "unfinished limit" || !settingsForm(a).Wrap || settingsForm(a).Diagnostics.OutputKiB != 256 {
		t.Fatal("drafts not applied", settingsForm(a), a.settings.State.Numbers(a.tr))
	}
	if cmdkernel.Key(a.prefs) != pref {
		t.Fatal("editing persisted applied settings")
	}
	if _, err := os.Stat(prefPath()); !os.IsNotExist(err) {
		t.Fatal("editing wrote settings", err)
	}
	fs := presentationFacts(r, "settings.draft.applied")
	if len(fs) != 1 || feature.PanelFact.In(fs[0].After).Key == feature.PanelFact.In(fs[0].Before).Key {
		t.Fatal("missing actual fact", r)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "Unsubmitted font") {
		t.Fatal("full draft retained in fact")
	}
	bad := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", "{}"))
	if bad.Status != "rejected" || a.prefs.Font != oldFont {
		t.Fatal("incomplete draft applied", bad)
	}
	before := a.settings.Report(a.settingsHost())
	numbers := a.settings.State.Numbers(a.tr)
	draft := settingsForm(a)
	for _, args := range []settingExample{
		{Fields: []cmdexec.FormField{{Name: "font", Value: "half write"}, {Name: "bogus", Value: "bad"}}},
		{Fields: []cmdexec.FormField{{Name: "wrap", Value: "true"}, {Name: "wrap", Value: "false"}}},
		{Fields: []cmdexec.FormField{{Name: "language", Value: "invalid"}}},
		{Fields: []cmdexec.FormField{{Name: "logFileMiB", Value: "1"}, {Name: "logOutputKiB", Value: "256"}}},
		{Fields: []cmdexec.FormField{{Name: "showWhitespace", Value: "TRUE"}}},
		{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "font", Value: "old CAS"}}},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest("settings.edit", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || !reflect.DeepEqual(before, a.settings.Report(a.settingsHost())) || !reflect.DeepEqual(numbers, a.settings.State.Numbers(a.tr)) || !reflect.DeepEqual(draft, settingsForm(a)) {
			t.Fatal("rejection partially changed draft", r)
		}
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "fontSize", Value: "18.4"}, {Name: "autoHistoryLimit", Value: "unlimited"}, {Name: "font", Value: "New font"}, {Name: "tabWidth", Value: "8"}, {Name: "hashLength", Value: "12"}, {Name: "logFiles", Value: "4"}}})
	if settingsForm(a).FontSize != 18 || settingsForm(a).AutoHistoryLimit != -1 || settingsForm(a).TabSize != 8 {
		t.Fatal("valid draft or rounding differs")
	}
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	if a.settings.State.Open() || a.prefs.Font != "New font" || a.prefs.FontSize != 18 || a.prefs.TabSize != 8 || a.prefs.AutoHistoryLimit != -1 {
		t.Fatal("save not applied", a.prefs)
	}
	var saved prefs
	data, _ := os.ReadFile(prefPath())
	if json.Unmarshal(data, &saved) != nil || saved.Font != "New font" {
		t.Fatal("save not persisted")
	}
}

func TestSettingsDraftRecoveryAndSessionFenceWithoutReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "font", Value: "pending"}, {Name: "fontSize", Value: "1e"}, {Name: "autoHistoryLimit", Value: "-"}}})
	token := a.settings.Report(a.settingsHost()).Token
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if json.Unmarshal(data, &w) != nil {
		t.Fatal("snapshot")
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &w.Panels}}
	b.restorePanels()
	if !b.settings.State.Open() || settingsForm(b).Font != "pending" || b.settings.State.LimitText() != "-" || b.settings.State.Numbers(b.tr)["fontSize"].Text != "1e" || b.settings.State.Numbers(b.tr)["fontSize"].Valid || b.settings.Report(b.settingsHost()).Token == token || b.commands.Count() != 0 {
		t.Fatal("draft restore executed or lost text", settingsForm(b), b.settings.State.Numbers(b.tr))
	}
	r := b.ExecuteUICommand(b.pageCommandRequest("settings.edit", string(cmdexec.EncodeArgs(settingExample{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "font", Value: "stale"}}}))))
	if r.Status != "rejected" {
		t.Fatal(r)
	}
	auxiliaryRun(t, b, "panel.close", panelExample{Panel: "settings"})
	auxiliaryRun(t, b, "settings.open", cmdexec.Empty{})
	defaultSize, parseErr := strconv.ParseFloat(b.settings.State.Numbers(b.tr)["fontSize"].Text, 64)
	if settingsForm(b).Font != "monospace" || parseErr != nil || defaultSize != float64(b.prefs.FontSize) || !b.settings.State.Numbers(b.tr)["fontSize"].Valid {
		t.Fatal("cancel/reopen retained canceled draft")
	}
}

func TestSettingsDraftNativeWidgetsKeepInvalidNumberAndIME(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	submitSettings(a, settings.Edit{Category: "reading"})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("gitweb")); a.settingsView(c) }, 900, 1000)
	rect, ok := tt.Find("代码字体")
	if !ok {
		t.Fatal("font missing")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("zhong", 5)
	tt.Type("中文字体")
	if settingsForm(a).Font != "中文字体" || a.prefs.Font != "monospace" {
		t.Fatal("composition altered applied prefs", settingsForm(a).Font, a.error)
	}
	rect, ok = tt.Find("字号")
	if !ok {
		t.Fatal("size missing")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-")
	if a.settings.State.Numbers(a.tr)["fontSize"].Text != "-" || a.settings.State.Numbers(a.tr)["fontSize"].Valid {
		t.Fatal("incomplete number lost", a.settings.State.Numbers(a.tr), a.error)
	}
	tt.Type("2")
	if a.settings.State.Numbers(a.tr)["fontSize"].Text != "-2" {
		t.Fatal("number focus/selection lost", a.settings.State.Numbers(a.tr))
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("16")
	if settingsForm(a).FontSize != 16 {
		t.Fatal("valid number not applied to draft", a.settings.State.Numbers(a.tr), settingsForm(a).FontSize, a.error)
	}
	if err := tt.Click("新页 Diff 自动换行"); err != nil {
		t.Fatal(err)
	}
	if !settingsForm(a).Wrap || a.prefs.Wrap {
		t.Fatal("checkbox bypassed draft")
	}
	for _, r := range a.operationStore().Snapshot() {
		if r.Command == nil || r.Command.ID != "settings.edit" {
			t.Fatal("widget bypassed settings command", r)
		}
	}
}

func TestDiffMarkerSettingsDraftSaveAndLegacyRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	// An existing installation has no marker field.
	if err := os.WriteFile(prefPath(), []byte(`{"Theme":"accent-dark"}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.load()
	if got := a.UIState().Layout.DiffMarkerPosition; got != "fixed" {
		t.Fatal("legacy default", got)
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "diffMarkerPosition", Value: "native"}}})
	state := a.UIState()
	if state.Drafts.Settings.DiffMarkerPosition != "native" || state.Layout.DiffMarkerPosition != "fixed" {
		t.Fatal("draft affected installed markers")
	}
	bad := submitSettings(a, settings.Edit{Fields: []settings.Field{{Name: "diffMarkerPosition", Value: "bars"}}})
	if bad.Status != "rejected" || settingsForm(a).DiffMarkerPosition != "native" {
		t.Fatal("invalid placement changed draft")
	}
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	restore := func(p prefs, panels savedPanels) *App {
		b := &App{prefs: p, resume: &workspaceRuntime{panels: &panels}}
		b.restorePanels()
		if b.commands.Len() != 0 {
			t.Fatal("panel restore replayed commands")
		}
		return b
	}
	b := restore(a.prefs, saved.Panels)
	if settingsForm(b).DiffMarkerPosition != "native" || b.prefs.DiffMarkerPosition != "fixed" {
		t.Fatal("restored draft lost its placement")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	if settingsForm(a).DiffMarkerPosition != "fixed" {
		t.Fatal("canceled placement survived reopen")
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "diffMarkerPosition", Value: "native"}}})
	r := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	restarted := &App{}
	restarted.load()
	if restarted.UIState().Layout.DiffMarkerPosition != "native" {
		t.Fatal("saved native placement did not survive restart")
	}
	saved.Panels.SettingsDraft.DiffMarkerPosition = ""
	legacy := restore(restarted.prefs, saved.Panels)
	if settingsForm(legacy).DiffMarkerPosition != "native" {
		t.Fatal("old saved panel overwrote the installed preference")
	}
}

func TestEditorWrapSettingsApplyCancelDraftRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	edit := func(name, value string) {
		t.Helper()
		auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: name, Value: value}}})
	}
	names := []string{"diffWrap", "sourceWrap", "blameWrap", "searchContextWrap", "markdownCodeWrap", "commandOutputWrap"}
	values := func(p preferences.Values) []bool {
		return []bool{p.Wrap, preferences.SourceWraps(p.Wrap, p.SourceWrap), p.BlameWrap, p.SearchContextWrap, p.MarkdownCodeWrap, p.CommandOutputWrap}
	}
	for i, name := range names {
		edit(name, "true")
		applied := a.prefs.Values().With(settingsForm(a))
		want := make([]bool, len(names))
		want[i] = true
		if !reflect.DeepEqual(values(applied), want) {
			t.Fatal("coupled settings", name, values(applied))
		}
		if !reflect.DeepEqual(values(a.prefs.Values()), make([]bool, len(names))) {
			t.Fatal("draft published early", name)
		}
		edit(name, "false")
	}
	edit("wrap", "true")
	edit("sourceWrap", "false")
	for _, name := range names[2:] {
		edit(name, "true")
	}
	want := []bool{true, false, true, true, true, true}
	draft := workspacecodec.DecodeReadingPreferences(workspacecodec.EncodeReadingPreferences(a.settings.State.Form()))
	if !reflect.DeepEqual(values(a.prefs.Values().With(draft)), want) {
		t.Fatal("draft restore lost settings")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	if !reflect.DeepEqual(values(a.prefs.Values().With(settingsForm(a))), make([]bool, len(names))) {
		t.Fatal("cancel leaked draft")
	}
	for i, name := range names {
		edit(name, strconv.FormatBool(want[i]))
	}
	result := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Empty{}))
	if result.Status != "completed" {
		t.Fatal(result.Error)
	}
	b := &App{}
	b.load()
	got := b.UIState().Layout
	if !reflect.DeepEqual([]bool{got.DiffWrap, got.SourceWrap, got.BlameWrap, got.SearchContextWrap, got.MarkdownCodeWrap, got.CommandOutputWrap}, want) {
		t.Fatal("restart lost editor preferences", got)
	}
}
