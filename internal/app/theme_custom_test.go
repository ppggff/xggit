package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/themeedit"
)

func themeRun(t *testing.T, a *App, id string, args uiCommandArgs) UICommandResult {
	t.Helper()
	if d, ok := findCommand(id); ok && commandNeedsPage(d, args) && args.Page == "" {
		args.Page = a.current().current().id
	}
	r := a.ExecuteUICommand(a.pageCommandRequest(id, string(commandArguments(args))))
	if r.Status != "completed" {
		t.Fatalf("%s: %+v", id, r)
	}
	return r
}
func TestCustomThemePreviewCancelSaveAndRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	original := a.prefs.Theme
	themeRun(t, a, "theme.editor", uiCommandArgs{Target: "accent-dark"})
	before := a.UIState().Token
	themeRun(t, a, "theme.edit", uiCommandArgs{Name: "Test colors", Role: "ui.Background", Color: "#102030"})
	themeRun(t, a, "theme.edit", uiCommandArgs{Role: "editor.Added", Color: "#10ef90"})
	if a.theme.Background != ui.Hex("#102030") || a.prefs.Theme != original || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("preview persisted or failed")
	}
	state := a.UIState()
	if state.Token == before || !state.ThemePreview || !state.Drafts.ThemeEditor.Dirty {
		t.Fatal("missing semantic state")
	}
	state.Drafts.ThemeEditor.Draft.Colors["ui.Background"] = "#ffffff"
	if a.themeEditor.Draft.Colors["ui.Background"] != "#102030" {
		t.Fatal("state aliased draft")
	}
	themeRun(t, a, "theme.preview", uiCommandArgs{Visible: uiBool(false)})
	if a.theme.Background != appTheme(original).Background {
		t.Fatal("preview off did not restore")
	}
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if err = json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	restored := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &w.Panels}}
	restored.restorePanels()
	if !restored.themeEditor.Open || restored.themeEditor.Preview || restored.themeEditor.Draft.Name != "Test colors" || len(restored.prefs.CustomThemes) != 0 {
		t.Fatal("draft not restored or replayed save")
	}
	themeRun(t, a, "theme.cancel", uiCommandArgs{})
	if a.prefs.Theme != original || a.themeEditor.Open {
		t.Fatal("cancel changed theme")
	}
	themeRun(t, a, "theme.duplicate", uiCommandArgs{Target: "gitweb"})
	themeRun(t, a, "theme.edit", uiCommandArgs{Name: "Saved light", Role: "ui.Background", Color: "#fef9e7"})
	themeRun(t, a, "theme.save", uiCommandArgs{})
	id := a.prefs.Theme
	if !strings.HasPrefix(id, "custom:") || a.themeEditor.Open || a.theme.Dark || a.theme.Background != ui.Hex("#fef9e7") {
		t.Fatal("save/apply failed")
	}
	b := &App{}
	b.load()
	b.refreshTheme()
	if b.prefs.Theme != id || b.theme.Background != a.theme.Background {
		t.Fatal("saved theme not restored")
	}
	themeRun(t, b, "theme.editor", uiCommandArgs{Target: id})
	if b.UIState().Drafts.ThemeEditor.Dirty {
		t.Fatal("unchanged saved theme marked dirty")
	}
	themeRun(t, b, "theme.edit", uiCommandArgs{Role: "ui.Text", Color: "#ff0000"})
	themeRun(t, b, "theme.cancel", uiCommandArgs{})
	if b.theme.Text == ui.Hex("#ff0000") {
		t.Fatal("cancel kept unsaved edit")
	}
	themeRun(t, b, "theme.delete", uiCommandArgs{Target: id})
	if b.prefs.Theme != "gitweb" || len(b.prefs.CustomThemes) != 0 {
		t.Fatal("delete did not fallback to base")
	}
}
func TestCustomThemeInvalidAndFailedSavePreservePreferences(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", uiCommandArgs{})
	original := a.prefs.Theme
	for _, color := range []string{"red", "#fff", "#gg0000", "#123456789"} {
		r := a.ExecuteUICommand(a.pageCommandRequest("theme.edit", string(commandArguments(uiCommandArgs{Role: "ui.Text", Color: color}))))
		if r.Status != "rejected" || len(r.Receipts) != 0 {
			t.Fatal(r)
		}
	}
	if a.prefs.Theme != original {
		t.Fatal("invalid edit changed preferences")
	}
	a.themeEditor.Hex = "#12"
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.save", "{}")); r.Status != "rejected" || len(r.Receipts) != 0 {
		t.Fatal("saved partial hex", r)
	}
	a.themeEditor.Hex = a.themeEditor.Draft.Colors[a.themeEditor.Role]
	// Make the state directory a regular file to force atomic persistence failure.
	file := filepath.Join(t.TempDir(), "state-file")
	os.WriteFile(file, []byte("owned"), 0600)
	t.Setenv("XGGIT_STATE_DIR", file)
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.save", "{}")); r.Status != "failed" || !a.themeEditor.Open || len(a.prefs.CustomThemes) != 0 || a.prefs.Theme != original {
		t.Fatal("failed save lost draft or mutated effective theme", r)
	}
}
func TestCustomThemeImportExportDoesNotApplyOrReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	themeRun(t, a, "theme.editor", uiCommandArgs{Target: "prism-light"})
	path := filepath.Join(t.TempDir(), "theme.json")
	if result := wait(a.ExecuteUICommand(a.pageExportRequest("theme.export", uiCommandArgs{Path: path})).RequestID); result.Status != "completed" {
		t.Fatal(result)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := themeedit.Decode(data, a.themeEditEnvironment().Palettes)
	if err != nil || imported.ID != "" {
		t.Fatal(err)
	}
	original := a.prefs.Theme
	themeRun(t, a, "theme.cancel", uiCommandArgs{})
	request := a.ExecuteUICommand(a.pageCommandRequest("theme.import", string(commandArguments(uiCommandArgs{Path: path}))))
	if result := wait(request.RequestID); result.Status != "completed" {
		t.Fatal(result)
	}
	if !a.themeEditor.Open || a.themeEditor.Draft.Base != "prism-light" || a.prefs.Theme != original || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("import silently persisted theme")
	}
	second := a.ExecuteUICommand(a.pageCommandRequest("theme.import", string(commandArguments(uiCommandArgs{Path: path}))))
	themeRun(t, a, "theme.cancel", uiCommandArgs{})
	if done := wait(second.RequestID); done.Status != "canceled" || a.themeEditor.Open {
		t.Fatal("late import reopened editor", done)
	}
	for _, bad := range []string{`{"version":2}`, `{"version":1,"name":"X","base":"bad"}`, string(data) + `{}`, strings.Replace(string(data), `"version": 1`, `"unexpected": true,"version": 1`, 1)} {
		if _, err = themeedit.Decode([]byte(bad), a.themeEditEnvironment().Palettes); err == nil {
			t.Fatal("invalid import accepted")
		}
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.export", string(commandArguments(uiCommandArgs{Path: path})))); r.Status != "rejected" || len(r.Receipts) != 0 {
		t.Fatal("export outside editor should fail", r)
	}
}
func TestCustomThemeEditorSafetyAndSemanticColors(t *testing.T) {
	for _, base := range []string{"gitweb", "accent-dark"} {
		t.Run(base, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.refreshTheme()
			themeRun(t, a, "theme.editor", uiCommandArgs{Target: base})
			for role, color := range map[string]string{"ui.Text": "#000000", "ui.Background": "#000000", "editor.Added": "#10ef90", "syntax.Keyword": "#e160d0", "graph.1": "#60c0ff", "ref.branch.text": "#f0b020"} {
				themeRun(t, a, "theme.edit", uiCommandArgs{Role: role, Color: color})
			}
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); ui.Box(c).Fill(); a.themeEditorView(c) }, 900, 850)
			if _, ok := tt.Find("保存并应用"); !ok {
				t.Fatal("safety controls missing")
			}
			if themeWarnings(a.themeEditor.Draft) == "" {
				t.Fatal("missing contrast warning")
			}
			var codeColor ui.Color
			ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); codeColor = a.customCodeTheme(c).Added }, 200, 100)
			if codeColor != ui.Hex("#10ef90") {
				t.Fatal("diff override missing")
			}
		})
	}
}

func TestCustomThemeSparseDraftCopyAndResetIsolation(t *testing.T) {
	a, _, _ := operationFixture(t)
	saved := customTheme{Version: 1, ID: "custom:sparse", Name: "Sparse", Base: "gitweb"}
	a.prefs.CustomThemes = map[string]customTheme{saved.ID: saved}
	themeRun(t, a, "theme.editor", uiCommandArgs{Target: saved.ID})
	if a.prefs.CustomThemes[saved.ID].Colors != nil || len(a.themeEditor.Draft.Colors) == 0 {
		t.Fatal("opening mutated sparse saved map")
	}
	themeRun(t, a, "theme.edit", uiCommandArgs{Role: "ui.Background", Color: "#fef9e7"})
	themeRun(t, a, "theme.duplicate", uiCommandArgs{})
	if a.themeEditor.Draft.ID != "" || a.themeEditor.Draft.Colors["ui.Background"] != "#fef9e7" {
		t.Fatal("duplicate lost unsaved colors")
	}
	a.themeEditor.Hex = "#12"
	a.themeEditor.Error = "invalid"
	themeRun(t, a, "theme.reset", uiCommandArgs{Role: "ui.Background"})
	if a.themeEditor.Error != "" || a.themeEditor.Hex == "#12" {
		t.Fatal("reset kept invalid state")
	}
}

func TestCustomThemeReturnsToUnsavedSettings(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	a.settingsDraft.FontSize = 22
	themeRun(t, a, "theme.editor", uiCommandArgs{})
	if a.settings || !a.themeEditor.ReturnSettings {
		t.Fatal("settings not suspended")
	}
	themeRun(t, a, "theme.cancel", uiCommandArgs{})
	if !a.settings || a.settingsDraft.FontSize != 22 || a.prefs.FontSize == 22 {
		t.Fatal("cancel lost or applied settings draft")
	}
	themeRun(t, a, "theme.editor", uiCommandArgs{})
	themeRun(t, a, "theme.save", uiCommandArgs{})
	if !a.settings || a.settingsDraft.Theme != a.prefs.Theme || a.settingsDraft.FontSize != 22 || a.prefs.FontSize == 22 {
		t.Fatal("theme save applied unrelated settings")
	}
}

func TestCustomThemeButtonsReturnToSettingsOnce(t *testing.T) {
	for _, button := range []string{"取消", "保存并应用"} {
		t.Run(button, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.refreshTheme()
			installSettingsViewFixture(a)
			a.settingsDraft.Font = "unsaved font"
			themeRun(t, a, "theme.editor", uiCommandArgs{})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); ui.Box(c).Fill(); a.themeEditorView(c) }, 900, 850)
			tt.Frame()
			if err := tt.Click(button); err != nil {
				t.Fatal(err)
			}
			if !a.settings || a.themeEditor.Open || a.settingsDraft.Font != "unsaved font" || a.prefs.Font == "unsaved font" {
				t.Fatalf("settings=%v editorOpen=%v font=%q savedFont=%q error=%q", a.settings, a.themeEditor.Open, a.settingsDraft.Font, a.prefs.Font, a.error)
			}
		})
	}
}
