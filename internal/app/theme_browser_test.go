package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
)

func TestThemeBrowserSearchCommandsAndRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "accent-dark"})
	original := a.themeEditor.Role
	for _, query := range []string{"文件状态 新增", "status.added", "file status added", "STATUS ADDED"} {
		themeRun(t, a, "theme.filter", cmdexec.Args{Query: &query})
		roles := a.visibleThemeRoles()
		if len(roles) != 2 || roles[0].ID != "status.added" {
			t.Fatalf("%q: %+v", query, roles)
		}
		if a.themeEditor.Role != original {
			t.Fatal("search retargeted color")
		}
	}
	themeRun(t, a, "theme.role.move", cmdexec.Args{Direction: "next"})
	if a.themeEditor.Role != "status.added" {
		t.Fatal(a.themeEditor.Role)
	}
	themeRun(t, a, "theme.role.move", cmdexec.Args{Direction: "next"})
	if a.themeEditor.Role != "status.added.selected" {
		t.Fatal(a.themeEditor.Role)
	}
	themeRun(t, a, "theme.role.move", cmdexec.Args{Direction: "previous"})
	themeRun(t, a, "theme.edit", cmdexec.Args{Role: "status.added", Color: "#123456"})
	themeRun(t, a, "theme.filter", cmdexec.Args{ModifiedOnly: cmdexec.Bool(true)})
	if len(a.visibleThemeRoles()) != 1 {
		t.Fatal("modified filter")
	}
	a.themeEditor.Hex = "#12"
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{"theme/query": {Anchor: 1, Caret: 3, Focused: true}}}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	if b.themeEditor.Query != a.themeEditor.Query || !b.themeEditor.ModifiedOnly || b.themeEditor.Hex != "#12" || b.themeEditor.Role != "status.added" || len(b.prefs.CustomThemes) != 0 {
		t.Fatal("browser state not restored without save")
	}
	state := b.themeEditorSnapshot()
	if state.Valid || len(state.VisibleRoles) != 1 || len(state.ModifiedRoles) != 1 {
		t.Fatalf("state: %+v", state)
	}
	state.VisibleRoles[0] = "changed"
	if b.visibleThemeRoles()[0].ID != "status.added" {
		t.Fatal("state aliased")
	}
	themeRun(t, b, "theme.group", cmdexec.Args{Group: "icons"})
	if b.themeEditor.Query != "" || !b.themeEditor.ModifiedOnly {
		t.Fatal("group switch browser policy")
	}
	query := "does not exist"
	themeRun(t, b, "theme.filter", cmdexec.Args{Query: &query})
	role := b.themeEditor.Role
	themeRun(t, b, "theme.role.move", cmdexec.Args{Direction: "next"})
	if b.themeEditor.Role != role {
		t.Fatal("empty search retargeted role")
	}
	bad := b.ExecuteUICommand(b.pageCommandRequest("theme.role.select", `{"role":"bad"}`))
	if bad.Status != "rejected" || len(bad.Receipts) != 0 {
		t.Fatal(bad)
	}
}

func TestThemeBrowserLabelsAndModifiedBaseline(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	_, roles := themeDefaults(a.themeEditor.Draft.Base)
	for _, r := range roles {
		for _, part := range strings.Split(r.ID, ".") {
			if _, ok := themeRoleWords[part]; !ok && !strings.Contains("12345", part) {
				t.Errorf("untranslated role %s", r.ID)
			}
		}
	}
	themeRun(t, a, "theme.edit", cmdexec.Args{Name: "Edited", Role: "ui.Background", Color: "#102030"})
	themeRun(t, a, "theme.save", cmdexec.Args{})
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	if a.themeEditorSnapshot().Dirty || !a.themeRoleModified("ui.Background") {
		t.Fatal("modified must compare with base, dirty with saved")
	}
	themeRun(t, a, "theme.reset", cmdexec.Args{Role: "ui.Background"})
	if a.themeRoleModified("ui.Background") {
		t.Fatal("reset marker")
	}
}

func TestThemeBrowserKeyboardAndSmallLayout(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, size := range [][2]int{{900, 850}, {620, 480}, {460, 400}} {
			a, _, _ := operationFixture(t)
			a.prefs.Language = lang
			themeRun(t, a, "theme.editor", cmdexec.Args{})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); ui.Box(c).Fill(); a.themeEditorView(c) }, size[0], size[1])
			tt.SetLocale(lang)
			tt.Frame()
			for _, label := range []string{"搜索颜色", "颜色值", "取消", "保存并应用"} {
				label = localize(lang, label)
				rect, ok := tt.Find(label)
				if !ok || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > float32(size[0])+1 || rect.Y+rect.H > float32(size[1])+1 {
					t.Errorf("%v %s: %+v %v", size, label, rect, ok)
				}
			}
			tt.Key(ui.Cmd, ui.KeyF)
			if !tt.Focused(localize(lang, "搜索颜色")) {
				t.Fatal("Cmd+F did not focus search")
			}
			tt.Type("status.added")
			tt.Key(0, ui.KeyDown)
			if a.themeEditor.Role != "status.added" {
				t.Fatal("keyboard move", a.themeEditor.Role)
			}
			tt.Key(0, ui.KeyEnter)
			if !tt.Focused(localize(lang, "颜色值")) {
				t.Fatal("Enter did not focus color input")
			}
		}
	}

}
func TestThemeBrowserCompositionDoesNotNavigate(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); ui.Box(c).Fill(); a.themeEditorView(c) }, 900, 850)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("status.added")
	original := a.themeEditor.Role
	tt.Compose("新增", 2)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.themeEditor.Role != original || tt.Focused("颜色值") || !a.themeEditor.Open {
		t.Fatal("IME confirmation navigated or dismissed editor")
	}
}
