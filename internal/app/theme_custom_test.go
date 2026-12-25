package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/preferences"
	"xggit/internal/themeedit"

	"github.com/egoist/mygo/ui"
)

func themeRun(t *testing.T, a *App, id string, args cmdexec.Args) cmdexec.Result {
	t.Helper()
	if d, ok := findCommand(id); ok && commandNeedsPage(d, args) && args.Page == "" {
		args.Page = a.current().current().id
	}
	r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" {
		t.Fatalf("%s: %+v", id, r)
	}
	return r
}
func TestCustomThemePreviewCancelSaveAndRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	original := a.prefs.Theme
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "accent-dark"})
	before := a.UIState().Token
	themeRun(t, a, "theme.edit", cmdexec.Args{Name: "Test colors", Role: "ui.Background", Color: "#102030"})
	themeRun(t, a, "theme.edit", cmdexec.Args{Role: "editor.Added", Color: "#10ef90"})
	if a.colors.Theme().Background != ui.Hex("#102030") || a.prefs.Theme != original || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("preview persisted or failed")
	}
	state := a.UIState()
	if state.Token == before || !state.ThemePreview || !state.Drafts.ThemeEditor.Dirty {
		t.Fatal("missing semantic state")
	}
	state.Drafts.ThemeEditor.Draft.Colors["ui.Background"] = "#ffffff"
	if themeShown(a).Draft.Colors["ui.Background"] != "#102030" {
		t.Fatal("state aliased draft")
	}
	themeRun(t, a, "theme.preview", cmdexec.Args{Visible: cmdexec.Bool(false)})
	if a.colors.Theme().Background != colors.Theme(original).Background {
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
	if !restored.themes.State.Open() || themeShown(restored).Preview || themeShown(restored).Draft.Name != "Test colors" || len(restored.prefs.CustomThemes) != 0 {
		t.Fatal("draft not restored or replayed save")
	}
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	if a.prefs.Theme != original || a.themes.State.Open() {
		t.Fatal("cancel changed theme")
	}
	themeRun(t, a, "theme.duplicate", cmdexec.Args{Target: "gitweb"})
	themeRun(t, a, "theme.edit", cmdexec.Args{Name: "Saved light", Role: "ui.Background", Color: "#fef9e7"})
	themeRun(t, a, "theme.save", cmdexec.Args{})
	id := a.prefs.Theme
	if !strings.HasPrefix(id, "custom:") || a.themes.State.Open() || a.colors.Theme().Dark || a.colors.Theme().Background != ui.Hex("#fef9e7") {
		t.Fatal("save/apply failed")
	}
	b := &App{}
	b.load()
	b.refreshTheme()
	if b.prefs.Theme != id || b.colors.Theme().Background != a.colors.Theme().Background {
		t.Fatal("saved theme not restored")
	}
	themeRun(t, b, "theme.editor", cmdexec.Args{Target: id})
	if b.UIState().Drafts.ThemeEditor.Dirty {
		t.Fatal("unchanged saved theme marked dirty")
	}
	themeRun(t, b, "theme.edit", cmdexec.Args{Role: "ui.Text", Color: "#ff0000"})
	themeRun(t, b, "theme.cancel", cmdexec.Args{})
	if b.colors.Theme().Text == ui.Hex("#ff0000") {
		t.Fatal("cancel kept unsaved edit")
	}
	themeRun(t, b, "theme.delete", cmdexec.Args{Target: id})
	if b.prefs.Theme != "gitweb" || len(b.prefs.CustomThemes) != 0 {
		t.Fatal("delete did not fallback to base")
	}
}
func TestCustomThemeInvalidAndFailedSavePreservePreferences(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	original := a.prefs.Theme
	for _, color := range []string{"red", "#fff", "#gg0000", "#123456789"} {
		r := a.ExecuteUICommand(a.pageCommandRequest("theme.edit", string(cmdexec.EncodeArgs(cmdexec.Args{Role: "ui.Text", Color: color}))))
		if r.Status != "rejected" || len(r.Receipts) != 0 {
			t.Fatal(r)
		}
	}
	if a.prefs.Theme != original {
		t.Fatal("invalid edit changed preferences")
	}
	typeThemeColor(t, a, "#12")
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.save", "{}")); r.Status != "rejected" || len(r.Receipts) != 0 {
		t.Fatal("saved partial hex", r)
	}
	typeThemeColor(t, a, themeShown(a).Draft.Colors[themeShown(a).Role])
	// Make the state directory a regular file to force atomic persistence failure.
	file := filepath.Join(t.TempDir(), "state-file")
	os.WriteFile(file, []byte("owned"), 0600)
	t.Setenv("XGGIT_STATE_DIR", file)
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.save", "{}")); r.Status != "failed" || !a.themes.State.Open() || len(a.prefs.CustomThemes) != 0 || a.prefs.Theme != original {
		t.Fatal("failed save lost draft or mutated effective theme", r)
	}
}
func TestCustomThemeImportExportDoesNotApplyOrReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "prism-light"})
	path := filepath.Join(t.TempDir(), "theme.json")
	if result := wait(a.ExecuteUICommand(a.pageExportRequest("theme.export", cmdexec.Args{Path: path})).RequestID); result.Status != "completed" {
		t.Fatal(result)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := themeedit.Decode(data, themePalettes())
	if err != nil || imported.ID != "" {
		t.Fatal(err)
	}
	original := a.prefs.Theme
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	request := a.ExecuteUICommand(a.pageCommandRequest("theme.import", string(cmdexec.EncodeArgs(cmdexec.Args{Path: path}))))
	if result := wait(request.RequestID); result.Status != "completed" {
		t.Fatal(result)
	}
	if !a.themes.State.Open() || themeShown(a).Draft.Base != "prism-light" || a.prefs.Theme != original || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("import silently persisted theme")
	}
	second := a.ExecuteUICommand(a.pageCommandRequest("theme.import", string(cmdexec.EncodeArgs(cmdexec.Args{Path: path}))))
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	if done := wait(second.RequestID); done.Status != "canceled" || a.themes.State.Open() {
		t.Fatal("late import reopened editor", done)
	}
	for _, bad := range []string{`{"version":2}`, `{"version":1,"name":"X","base":"bad"}`, string(data) + `{}`, strings.Replace(string(data), `"version": 1`, `"unexpected": true,"version": 1`, 1)} {
		if _, err = themeedit.Decode([]byte(bad), themePalettes()); err == nil {
			t.Fatal("invalid import accepted")
		}
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.export", string(cmdexec.EncodeArgs(cmdexec.Args{Path: path})))); r.Status != "rejected" || len(r.Receipts) != 0 {
		t.Fatal("export outside editor should fail", r)
	}
}
func TestCustomThemeEditorSafetyAndSemanticColors(t *testing.T) {
	for _, base := range []string{"gitweb", "accent-dark"} {
		t.Run(base, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.refreshTheme()
			themeRun(t, a, "theme.editor", cmdexec.Args{Target: base})
			for role, color := range map[string]string{"ui.Text": "#000000", "ui.Background": "#000000", "editor.Added": "#10ef90", "syntax.Keyword": "#e160d0", "graph.1": "#60c0ff", "ref.branch.text": "#f0b020"} {
				themeRun(t, a, "theme.edit", cmdexec.Args{Role: role, Color: color})
			}
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); ui.Box(c).Fill(); a.themeEditorView(c) }, 900, 850)
			if _, ok := tt.Find("保存并应用"); !ok {
				t.Fatal("safety controls missing")
			}
			if themeWarning(themeShown(a).Draft) == "" {
				t.Fatal("missing contrast warning")
			}
			var codeColor ui.Color
			ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); codeColor = a.colors.Code(c.Theme()).Added }, 200, 100)
			if codeColor != ui.Hex("#10ef90") {
				t.Fatal("diff override missing")
			}
		})
	}
}

func TestCustomThemeSparseDraftCopyAndResetIsolation(t *testing.T) {
	a, _, _ := operationFixture(t)
	saved := themeedit.Definition{Version: 1, ID: "custom:sparse", Name: "Sparse", Base: "gitweb"}
	a.prefs.CustomThemes = map[string]themeedit.Definition{saved.ID: saved}
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: saved.ID})
	if a.prefs.CustomThemes[saved.ID].Colors != nil || len(themeShown(a).Draft.Colors) == 0 {
		t.Fatal("opening mutated sparse saved map")
	}
	themeRun(t, a, "theme.edit", cmdexec.Args{Role: "ui.Background", Color: "#fef9e7"})
	themeRun(t, a, "theme.duplicate", cmdexec.Args{})
	if themeShown(a).Draft.ID != "" || themeShown(a).Draft.Colors["ui.Background"] != "#fef9e7" {
		t.Fatal("duplicate lost unsaved colors")
	}
	typeThemeColor(t, a, "#12")
	themeRun(t, a, "theme.reset", cmdexec.Args{Role: "ui.Background"})
	if themeShown(a).Error != "" || themeShown(a).Hex == "#12" {
		t.Fatal("reset kept invalid state")
	}
}

func TestCustomThemeReturnsToUnsavedSettings(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.FontSize = 22 })
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	if a.settings.State.Open() || !themeShown(a).ReturnSettings {
		t.Fatal("settings not suspended")
	}
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	if !a.settings.State.Open() || settingsForm(a).FontSize != 22 || a.prefs.FontSize == 22 {
		t.Fatal("cancel lost or applied settings draft")
	}
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	themeRun(t, a, "theme.save", cmdexec.Args{})
	if !a.settings.State.Open() || settingsForm(a).Theme != a.prefs.Theme || settingsForm(a).FontSize != 22 || a.prefs.FontSize == 22 {
		t.Fatal("theme save applied unrelated settings")
	}
}

func TestCustomThemeButtonsReturnToSettingsOnce(t *testing.T) {
	for _, button := range []string{"取消", "保存并应用"} {
		t.Run(button, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.refreshTheme()
			installSettingsViewFixture(a)
			editForm(a, func(f *preferences.Form) { f.Font = "unsaved font" })
			themeRun(t, a, "theme.editor", cmdexec.Args{})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); ui.Box(c).Fill(); a.themeEditorView(c) }, 900, 850)
			tt.Frame()
			if err := tt.Click(button); err != nil {
				t.Fatal(err)
			}
			if !a.settings.State.Open() || a.themes.State.Open() || settingsForm(a).Font != "unsaved font" || a.prefs.Font == "unsaved font" {
				t.Fatalf("settings=%v editorOpen=%v font=%q savedFont=%q error=%q", a.settings.State.Open(), a.themes.State.Open(), settingsForm(a).Font, a.prefs.Font, a.error)
			}
		})
	}
}
