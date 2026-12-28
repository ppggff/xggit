package app

import (
	"math"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/feature/theme"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
	"xggit/internal/themeedit"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestCustomThemeExtendedColorsAndSafetyScope(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", themeExample{Target: "prism-dark"})
	edits := map[string]string{"status.modified": "#f12390", "status.modified.selected": "#f5ee12", "status.added": "#01fe77", "status.deleted": "#fe0144", "icon.branch": "#10c3f5", "icon.folder": "#fa4201", "search.match.background": "#7b14c2", "search.match.text": "#ffffff", "search.navigation.text": "#2fefaa", "widget.input.border": "#f652a2", "widget.action.border": "#13edaa"}
	for role, color := range edits {
		themeRun(t, a, "theme.edit", themeExample{Role: role, Color: color})
	}
	ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
		if got := a.paint(c).Status("M", false); got != ui.Hex(edits["status.modified"]) {
			t.Fatal("normal status", got)
		}
		if got := a.paint(c).Status("M", true); got != ui.Hex(edits["status.modified.selected"]) {
			t.Fatal("selected status", got)
		}
		if a.paint(c).Icon("branch") != ui.Hex(edits["icon.branch"]) {
			t.Fatal("icon override lost")
		}
		if a.paint(c).Widget("input.border") != ui.Hex(edits["widget.input.border"]) || !a.paint(c).Decorated("input.border") {
			t.Fatal("widget override lost")
		}
		search := a.projectSearch(c, a.current(), a.current().current())
		if search.model.Style().MatchText != ui.Hex("#ffffff") || search.model.Style().MatchBackground != ui.Hex("#7b14c2") {
			t.Fatal("search colors were not projected")
		}
		if a.navigationModel(c, navigationview.Values{}).Values().Style.Highlight != ui.Hex("#2fefaa") {
			t.Fatal("navigation match color lost")
		}
		c.SetTheme(colors.Theme("macos-dark"))
		if a.paint(c).Icon("branch") == ui.Hex(edits["icon.branch"]) {
			t.Fatal("preview entered safety theme")
		}
	}, 400, 200)
	// Render the actual isolated file tree, including projected custom stat colors.
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = p.files.WithFiles([]gitread.File{{Path: "stat.go", Status: "M", Stats: &gitread.LineStats{Added: 9, Deleted: 4}}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
		a.filesView(c, p)
	}, 400, 220)
	for _, hex := range []string{edits["status.added"], edits["status.deleted"]} {
		count := 0
		color := ui.Hex(hex)
		img := tt.Image()
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				p := img.RGBAAt(x, y)
				if math.Abs(float64(p.R)-float64(color.R))+math.Abs(float64(p.G)-float64(color.G))+math.Abs(float64(p.B)-float64(color.B)) < 100 {
					count++
				}
			}
		}
		if count == 0 {
			t.Fatal("stats widget did not paint custom color", hex)
		}
	}
}
func TestLegacyThemeNewRolesRestoreAndCommands(t *testing.T) {
	a, _, _ := operationFixture(t)
	roles, _ := colors.Defaults("prism-dark")
	for k := range roles {
		for _, prefix := range []string{"status.", "icon.", "widget.", "search."} {
			if strings.HasPrefix(k, prefix) {
				delete(roles, k)
			}
		}
	}
	if len(roles) != 71 {
		t.Fatal("legacy fixture no longer matches 71-color schema", len(roles))
	}
	legacy := themeedit.Definition{Version: 1, ID: "custom:legacy", Name: "Legacy", Base: "prism-dark", Colors: roles}
	if _, ok := theme.Own(map[string]themeedit.Definition{legacy.ID: legacy}, legacy.ID); !ok {
		t.Fatal("legacy theme cannot be used")
	}
	a.prefs.CustomThemes = map[string]themeedit.Definition{legacy.ID: legacy}
	a.prefs.Theme = legacy.ID
	themeRun(t, a, "theme.editor", themeExample{Target: legacy.ID})
	if themeReport(a).Dirty {
		t.Fatal("inherited new defaults marked legacy theme dirty")
	}
	if len(a.prefs.CustomThemes[legacy.ID].Colors) != 71 {
		t.Fatal("opening migrated saved theme in place")
	}
	themeRun(t, a, "theme.group", themeExample{Group: "status"})
	if a.UIState().Drafts.ThemeEditor.Group != "文件状态" || !strings.HasPrefix(themeShown(a).Role, "status.") {
		t.Fatal("group command missing in state")
	}
	themeRun(t, a, "theme.edit", themeExample{Role: "status.modified", Color: "#ee60ab"})
	themeRun(t, a, "theme.save", cmdexec.Empty{})
	b := &App{}
	b.load()
	b.refreshTheme()
	if b.prefs.CustomThemes[legacy.ID].Colors["status.modified"] != "#ee60ab" {
		t.Fatal("new role did not survive restart")
	}
}

func TestLegacyThemeEffectiveColorInheritanceAndDraftRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	roles, _ := colors.Defaults("")
	for k := range roles {
		for _, prefix := range []string{"status.", "icon.", "widget.", "search."} {
			if strings.HasPrefix(k, prefix) {
				delete(roles, k)
			}
		}
	}
	roles["ui.Text"] = "#f2eeaa"
	roles["ui.TextMuted"] = "#40cabb"
	roles["ui.AccentText"] = "#ffdca0"
	legacy := themeedit.Definition{Version: 1, ID: "custom:effective", Name: "Effective", Base: "", Colors: roles}
	a.prefs.CustomThemes = map[string]themeedit.Definition{legacy.ID: legacy}
	a.prefs.Theme = legacy.ID
	a.refreshTheme()
	iconBefore := ui.Color{}
	ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); iconBefore = a.paint(c).Icon("file") }, 200, 100)
	themeRun(t, a, "theme.editor", themeExample{Target: legacy.ID})
	if themeReport(a).Dirty {
		t.Fatal("opening legacy custom foregrounds marked dirty")
	}
	for role, want := range map[string]string{"icon.file": "#40cabb", "icon.selected": "#ffdca0", "search.navigation.text": "#f2eeaa", "search.navigation.text.selected": "#ffdca0"} {
		if themeShown(a).Draft.Colors[role] != want {
			t.Fatal("legacy foreground changed", role)
		}
	}
	ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
		if a.paint(c).Icon("file") != iconBefore {
			t.Fatal("preview changed old icon")
		}
	}, 200, 100)
	// An old session draft also gains roles without committing or losing raw Hex.
	panels := savedPanels{savedTheme: savedTheme{ThemeEditor: themeedit.State{Open: true, Draft: legacy, Role: "ui.Background", Hex: "#12", Group: "界面"}}}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &panels}}
	b.restorePanels()
	if themeShown(b).Hex != "#12" || themeShown(b).Draft.Colors["icon.file"] != "#40cabb" || len(b.prefs.CustomThemes[legacy.ID].Colors) != 71 {
		t.Fatal("old session draft lost raw input or mutated saved colors")
	}
	themeRun(t, a, "theme.cancel", cmdexec.Empty{})
	themeRun(t, a, "theme.editor", themeExample{Target: legacy.ID})
	themeRun(t, a, "theme.save", cmdexec.Empty{})
	if a.prefs.CustomThemes[legacy.ID].Colors["icon.file"] != "#40cabb" {
		t.Fatal("saving changed inherited icon")
	}
}
