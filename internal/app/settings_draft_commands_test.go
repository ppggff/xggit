package app

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/feature"

	"github.com/egoist/mygo/ui"
)

func TestSettingsEditAtomicDraftsPersistenceAndFacts(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	pref := cmdkernel.Key(a.prefs)
	oldFont, oldSize := a.settingsDraft.Font, a.settingsDraft.FontSize
	token := a.settingsFormState().Token
	r := auxiliaryRun(t, a, "settings.edit", cmdexec.Args{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "font", Value: "Unsubmitted font"}, {Name: "fontSize", Value: "-"}, {Name: "autoHistoryLimit", Value: "unfinished limit"}, {Name: "wrap", Value: "true"}, {Name: "theme", Value: "accent-light"}, {Name: "logFileMiB", Value: "2"}, {Name: "logOutputKiB", Value: "256"}}})
	if a.settingsDraft.Font != "Unsubmitted font" || a.settingsDraft.FontSize != oldSize || a.settingsNumbers()["fontSize"].Valid || a.settingsDraft.autoLimitText != "unfinished limit" || !a.settingsDraft.Wrap || a.settingsDraft.Diagnostics.OutputKiB != 256 {
		t.Fatal("drafts not applied", a.settingsDraft, a.settingsNumbers())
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
	if auxiliaryOf(a.commands.executions[r.RequestID]).swap != nil {
		t.Fatal("terminal retained draft map")
	}
	bad := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", "{}"))
	if bad.Status != "rejected" || a.prefs.Font != oldFont {
		t.Fatal("incomplete draft applied", bad)
	}
	before := a.settingsFormState()
	numbers := a.settingsNumbers()
	draft := cloneReadingPrefs(a.settingsDraft)
	for _, args := range []cmdexec.Args{
		{Fields: []cmdexec.FormField{{Name: "font", Value: "half write"}, {Name: "bogus", Value: "bad"}}},
		{Fields: []cmdexec.FormField{{Name: "wrap", Value: "true"}, {Name: "wrap", Value: "false"}}},
		{Fields: []cmdexec.FormField{{Name: "language", Value: "invalid"}}},
		{Fields: []cmdexec.FormField{{Name: "logFileMiB", Value: "1"}, {Name: "logOutputKiB", Value: "256"}}},
		{Fields: []cmdexec.FormField{{Name: "showWhitespace", Value: "TRUE"}}},
		{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "font", Value: "old CAS"}}},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest("settings.edit", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || !reflect.DeepEqual(before, a.settingsFormState()) || !reflect.DeepEqual(numbers, a.settingsNumbers()) || !reflect.DeepEqual(draft, a.settingsDraft) {
			t.Fatal("rejection partially changed draft", r)
		}
	}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "fontSize", Value: "18.4"}, {Name: "autoHistoryLimit", Value: "unlimited"}, {Name: "font", Value: "New font"}, {Name: "tabWidth", Value: "8"}, {Name: "hashLength", Value: "12"}, {Name: "logFiles", Value: "4"}}})
	if a.settingsDraft.FontSize != 18 || a.settingsDraft.AutoHistoryLimit != -1 || a.settingsDraft.TabSize != 8 {
		t.Fatal("valid draft or rounding differs")
	}
	auxiliaryRun(t, a, "settings.apply", cmdexec.Args{})
	if a.settings || a.prefs.Font != "New font" || a.prefs.FontSize != 18 || a.prefs.TabSize != 8 || a.prefs.AutoHistoryLimit != -1 {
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
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "font", Value: "pending"}, {Name: "fontSize", Value: "1e"}, {Name: "autoHistoryLimit", Value: "-"}}})
	token := a.settingsFormState().Token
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
	if !b.settings || b.settingsDraft.Font != "pending" || b.settingsDraft.autoLimitText != "-" || b.settingsNumbers()["fontSize"].Text != "1e" || b.settingsNumbers()["fontSize"].Valid || b.settingsFormState().Token == token || len(b.commands.executions) != 0 {
		t.Fatal("draft restore executed or lost text", b.settingsDraft, b.settingsNumbers())
	}
	r := b.ExecuteUICommand(b.pageCommandRequest("settings.edit", string(cmdexec.EncodeArgs(cmdexec.Args{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "font", Value: "stale"}}}))))
	if r.Status != "rejected" {
		t.Fatal(r)
	}
	auxiliaryRun(t, b, "panel.close", cmdexec.Args{Panel: "settings"})
	auxiliaryRun(t, b, "settings.open", cmdexec.Args{})
	defaultSize, parseErr := strconv.ParseFloat(b.settingsNumbers()["fontSize"].Text, 64)
	if b.settingsDraft.Font != "monospace" || parseErr != nil || defaultSize != float64(b.prefs.FontSize) || !b.settingsNumbers()["fontSize"].Valid {
		t.Fatal("cancel/reopen retained canceled draft")
	}
}

func TestSettingsDraftNativeWidgetsKeepInvalidNumberAndIME(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	a.submitSettingsEdit("test", settingsEditRequest{Category: "reading"})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("gitweb")); a.settingsView(c) }, 900, 1000)
	rect, ok := tt.Find("代码字体")
	if !ok {
		t.Fatal("font missing")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("zhong", 5)
	tt.Type("中文字体")
	if a.settingsDraft.Font != "中文字体" || a.prefs.Font != "monospace" {
		t.Fatal("composition altered applied prefs", a.settingsDraft.Font, a.error)
	}
	rect, ok = tt.Find("字号")
	if !ok {
		t.Fatal("size missing")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-")
	if a.settingsNumbers()["fontSize"].Text != "-" || a.settingsNumbers()["fontSize"].Valid {
		t.Fatal("incomplete number lost", a.settingsNumbers(), a.error)
	}
	tt.Type("2")
	if a.settingsNumbers()["fontSize"].Text != "-2" {
		t.Fatal("number focus/selection lost", a.settingsNumbers())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("16")
	if a.settingsDraft.FontSize != 16 {
		t.Fatal("valid number not applied to draft", a.settingsNumbers(), a.settingsDraft.FontSize, a.error)
	}
	if err := tt.Click("新页 Diff 自动换行"); err != nil {
		t.Fatal(err)
	}
	if !a.settingsDraft.Wrap || a.prefs.Wrap {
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
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "diffMarkerPosition", Value: "native"}}})
	state := a.UIState()
	if state.Drafts.Settings.DiffMarkerPosition != "native" || state.Layout.DiffMarkerPosition != "fixed" {
		t.Fatal("draft affected installed markers")
	}
	bad := a.submitSettingsEdit("test", settingsEditRequest{Fields: []cmdexec.FormField{{Name: "diffMarkerPosition", Value: "bars"}}})
	if bad.Status != "rejected" || a.settingsDraft.DiffMarkerPosition != "native" {
		t.Fatal("invalid placement changed draft")
	}
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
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
		if len(b.commands.order) != 0 {
			t.Fatal("panel restore replayed commands")
		}
		return b
	}
	b := restore(a.prefs, saved.Panels)
	if b.settingsDraft.DiffMarkerPosition != "native" || b.prefs.DiffMarkerPosition != "fixed" {
		t.Fatal("restored draft lost its placement")
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	if a.settingsDraft.DiffMarkerPosition != "fixed" {
		t.Fatal("canceled placement survived reopen")
	}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "diffMarkerPosition", Value: "native"}}})
	r := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Args{}))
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
	if legacy.settingsDraft.DiffMarkerPosition != "native" {
		t.Fatal("old saved panel overwrote the installed preference")
	}
}

func TestEditorWrapSettingsApplyCancelDraftRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	edit := func(name, value string) {
		t.Helper()
		auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: name, Value: value}}})
	}
	names := []string{"diffWrap", "sourceWrap", "blameWrap", "searchContextWrap", "markdownCodeWrap", "commandOutputWrap"}
	values := func(p prefs) []bool {
		return []bool{p.Wrap, sourceWrapValue(p.Wrap, p.SourceWrap), p.BlameWrap, p.SearchContextWrap, p.MarkdownCodeWrap, p.CommandOutputWrap}
	}
	for i, name := range names {
		edit(name, "true")
		applied := readingSettings(a.prefs, a.settingsDraft)
		want := make([]bool, len(names))
		want[i] = true
		if !reflect.DeepEqual(values(applied), want) {
			t.Fatal("coupled settings", name, values(applied))
		}
		if !reflect.DeepEqual(values(a.prefs), make([]bool, len(names))) {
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
	draft := decodeAppReadingPrefs(encodeAppReadingPrefs(a.settingsDraft))
	if !reflect.DeepEqual(values(readingSettings(a.prefs, draft)), want) {
		t.Fatal("draft restore lost settings")
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	if !reflect.DeepEqual(values(readingSettings(a.prefs, a.settingsDraft)), make([]bool, len(names))) {
		t.Fatal("cancel leaked draft")
	}
	for i, name := range names {
		edit(name, strconv.FormatBool(want[i]))
	}
	result := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Args{}))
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
