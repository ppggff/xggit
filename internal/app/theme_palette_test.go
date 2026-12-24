package app

import (
	"github.com/egoist/mygo/ui"
	"math"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
	"xggit/internal/workspacenav"
)

func TestThemePaletteBuiltinRenderingPreserved(t *testing.T) {
	for _, choice := range themeChoices {
		a := &App{prefs: defaults()}
		a.prefs.Theme = choice.id
		a.refreshTheme()
		ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			if paletteIcon(c, "branch", a) != paletteIcon(c, "branch") || paletteWidget(c, "input.border", a) != paletteWidget(c, "input.border") || widgetDecorated(c, "input.border", a) != widgetDecorated(c, "input.border") {
				t.Fatal("built-in value projection changed when attaching its Core owner", choice.id)
			}
		}, 420, 280)
	}
}

func TestCustomThemeExtendedColorsAndSafetyScope(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "prism-dark"})
	edits := map[string]string{"status.modified": "#f12390", "status.modified.selected": "#f5ee12", "status.added": "#01fe77", "status.deleted": "#fe0144", "icon.branch": "#10c3f5", "icon.folder": "#fa4201", "search.match.background": "#7b14c2", "search.match.text": "#ffffff", "search.navigation.text": "#2fefaa", "widget.input.border": "#f652a2", "widget.action.border": "#13edaa"}
	for role, color := range edits {
		themeRun(t, a, "theme.edit", cmdexec.Args{Role: role, Color: color})
	}
	ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		if got := fileStatusForeground(c, "M", false, a); got != ui.Hex(edits["status.modified"]) {
			t.Fatal("normal status", got)
		}
		if got := fileStatusForeground(c, "M", true, a); got != ui.Hex(edits["status.modified.selected"]) {
			t.Fatal("selected status", got)
		}
		if paletteIcon(c, "branch", a) != ui.Hex(edits["icon.branch"]) {
			t.Fatal("icon override lost")
		}
		if paletteWidget(c, "input.border", a) != ui.Hex(edits["widget.input.border"]) || !widgetDecorated(c, "input.border", a) {
			t.Fatal("widget override lost")
		}
		search := a.projectSearch(c, a.current(), a.current().current())
		if search.model.Style().MatchText != ui.Hex("#ffffff") || search.model.Style().MatchBackground != ui.Hex("#7b14c2") {
			t.Fatal("search colors were not projected")
		}
		frame := navigationFrame{}
		a.navigationPresentation(c, &frame, navigationview.Values{})
		if frame.model.Values().Style.Highlight != ui.Hex("#2fefaa") {
			t.Fatal("navigation match color lost")
		}
		c.SetTheme(appTheme("macos-dark"))
		if paletteApp(c, []*App{a}) != nil || paletteIcon(c, "branch", a) == ui.Hex(edits["icon.branch"]) {
			t.Fatal("preview entered safety theme")
		}
	}, 400, 200)
	// Render the actual isolated file tree, including projected custom stat colors.
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = []gitread.File{{Path: "stat.go", Status: "M", Stats: &gitread.LineStats{Added: 9, Deleted: 4}}}
	p.buildTree()
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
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
func TestCustomThemeBaseEffectsSurviveSurfaceEdits(t *testing.T) {
	for _, base := range []string{"prism-dark", "prism-light", "accent-dark", "accent-light"} {
		t.Run(base, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			themeRun(t, a, "theme.editor", cmdexec.Args{Target: base})
			original := appTheme(base)
			themeRun(t, a, "theme.edit", cmdexec.Args{Role: "ui.Background", Color: "#102030"})
			themeRun(t, a, "theme.edit", cmdexec.Args{Role: "ui.Focus", Color: "#ef90ab"})
			ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				if paletteIcon(c, "branch", a) != themeIconColor(original, "branch") {
					t.Fatal("background edit disabled base icon effect")
				}
				if strings.HasPrefix(base, "accent-") && (!widgetDecorated(c, "input.border", a) || paletteWidget(c, "input.border", a) != widgetAccent(original, "input")) {
					t.Fatal("focus edit disabled base widget effect")
				}
			}, 200, 100)
		})
	}
}
func TestLegacyThemeNewRolesRestoreAndCommands(t *testing.T) {
	a, _, _ := operationFixture(t)
	colors, _ := themeDefaults("prism-dark")
	for k := range colors {
		for _, prefix := range []string{"status.", "icon.", "widget.", "search."} {
			if strings.HasPrefix(k, prefix) {
				delete(colors, k)
			}
		}
	}
	if len(colors) != 71 {
		t.Fatal("legacy fixture no longer matches 71-color schema", len(colors))
	}
	legacy := customTheme{Version: 1, ID: "custom:legacy", Name: "Legacy", Base: "prism-dark", Colors: colors}
	if err := validateCustomTheme(legacy); err != nil {
		t.Fatal(err)
	}
	a.prefs.CustomThemes = map[string]customTheme{legacy.ID: legacy}
	a.prefs.Theme = legacy.ID
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: legacy.ID})
	if a.themeEditorSnapshot().Dirty {
		t.Fatal("inherited new defaults marked legacy theme dirty")
	}
	if len(a.prefs.CustomThemes[legacy.ID].Colors) != 71 {
		t.Fatal("opening migrated saved theme in place")
	}
	themeRun(t, a, "theme.group", cmdexec.Args{Group: "status"})
	if a.UIState().Drafts.ThemeEditor.Group != "文件状态" || !strings.HasPrefix(a.themeEditor.Role, "status.") {
		t.Fatal("group command missing in state")
	}
	themeRun(t, a, "theme.edit", cmdexec.Args{Role: "status.modified", Color: "#ee60ab"})
	themeRun(t, a, "theme.save", cmdexec.Args{})
	b := &App{}
	b.load()
	b.refreshTheme()
	if b.prefs.CustomThemes[legacy.ID].Colors["status.modified"] != "#ee60ab" {
		t.Fatal("new role did not survive restart")
	}
}

func TestLegacyThemeEffectiveColorInheritanceAndDraftRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	colors, _ := themeDefaults("")
	for k := range colors {
		for _, prefix := range []string{"status.", "icon.", "widget.", "search."} {
			if strings.HasPrefix(k, prefix) {
				delete(colors, k)
			}
		}
	}
	colors["ui.Text"] = "#f2eeaa"
	colors["ui.TextMuted"] = "#40cabb"
	colors["ui.AccentText"] = "#ffdca0"
	legacy := customTheme{Version: 1, ID: "custom:effective", Name: "Effective", Base: "", Colors: colors}
	a.prefs.CustomThemes = map[string]customTheme{legacy.ID: legacy}
	a.prefs.Theme = legacy.ID
	a.refreshTheme()
	iconBefore := ui.Color{}
	ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); iconBefore = paletteIcon(c, "file", a) }, 200, 100)
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: legacy.ID})
	if a.themeEditorSnapshot().Dirty {
		t.Fatal("opening legacy custom foregrounds marked dirty")
	}
	for role, want := range map[string]string{"icon.file": "#40cabb", "icon.selected": "#ffdca0", "search.navigation.text": "#f2eeaa", "search.navigation.text.selected": "#ffdca0"} {
		if a.themeEditor.Draft.Colors[role] != want {
			t.Fatal("legacy foreground changed", role)
		}
	}
	ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		if paletteIcon(c, "file", a) != iconBefore {
			t.Fatal("preview changed old icon")
		}
	}, 200, 100)
	// An old session draft also gains roles without committing or losing raw Hex.
	panels := savedPanels{ThemeEditor: themeEditorState{Open: true, Draft: legacy, Role: "ui.Background", Hex: "#12", Group: "界面"}}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &panels}}
	b.restorePanels()
	if b.themeEditor.Hex != "#12" || b.themeEditor.Draft.Colors["icon.file"] != "#40cabb" || len(b.prefs.CustomThemes[legacy.ID].Colors) != 71 {
		t.Fatal("old session draft lost raw input or mutated saved colors")
	}
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: legacy.ID})
	themeRun(t, a, "theme.save", cmdexec.Args{})
	if a.prefs.CustomThemes[legacy.ID].Colors["icon.file"] != "#40cabb" {
		t.Fatal("saving changed inherited icon")
	}
}
