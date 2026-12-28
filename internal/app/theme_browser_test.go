package app

import (
	"encoding/json"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"
)

func TestThemeBrowserSearchCommandsAndRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", themeExample{Target: "accent-dark"})
	original := themeShown(a).Role
	for _, query := range []string{"文件状态 新增", "status.added", "file status added", "STATUS ADDED"} {
		themeRun(t, a, "theme.filter", themeExample{Query: &query})
		roles := themeReport(a).VisibleRoles
		if len(roles) != 2 || roles[0] != "status.added" {
			t.Fatalf("%q: %+v", query, roles)
		}
		if themeShown(a).Role != original {
			t.Fatal("search retargeted color")
		}
	}
	themeRun(t, a, "theme.role.move", themeExample{Direction: "next"})
	if themeShown(a).Role != "status.added" {
		t.Fatal(themeShown(a).Role)
	}
	themeRun(t, a, "theme.role.move", themeExample{Direction: "next"})
	if themeShown(a).Role != "status.added.selected" {
		t.Fatal(themeShown(a).Role)
	}
	themeRun(t, a, "theme.role.move", themeExample{Direction: "previous"})
	themeRun(t, a, "theme.edit", themeExample{Role: "status.added", Color: "#123456"})
	themeRun(t, a, "theme.filter", themeExample{ModifiedOnly: cmdexec.Bool(true)})
	if len(themeReport(a).VisibleRoles) != 1 {
		t.Fatal("modified filter")
	}
	typeThemeColor(t, a, "#12")
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{"theme/query": {Anchor: 1, Caret: 3, Focused: true}}, "", nil, "")}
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
	if themeShown(b).Query != themeShown(a).Query || !themeShown(b).ModifiedOnly || themeShown(b).Hex != "#12" || themeShown(b).Role != "status.added" || len(b.prefs.CustomThemes) != 0 {
		t.Fatal("browser state not restored without save")
	}
	state := themeReport(b)
	if state.Valid || len(state.VisibleRoles) != 1 || len(state.ModifiedRoles) != 1 {
		t.Fatalf("state: %+v", state)
	}
	state.VisibleRoles[0] = "changed"
	if themeReport(b).VisibleRoles[0] != "status.added" {
		t.Fatal("state aliased")
	}
	themeRun(t, b, "theme.group", themeExample{Group: "icons"})
	if themeShown(b).Query != "" || !themeShown(b).ModifiedOnly {
		t.Fatal("group switch browser policy")
	}
	query := "does not exist"
	themeRun(t, b, "theme.filter", themeExample{Query: &query})
	role := themeShown(b).Role
	themeRun(t, b, "theme.role.move", themeExample{Direction: "next"})
	if themeShown(b).Role != role {
		t.Fatal("empty search retargeted role")
	}
	bad := b.ExecuteUICommand(b.pageCommandRequest("theme.role.select", `{"role":"bad"}`))
	if bad.Status != "rejected" || len(bad.Receipts) != 0 {
		t.Fatal(bad)
	}
}

func TestThemeBrowserLabelsAndModifiedBaseline(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	themeRun(t, a, "theme.edit", themeExample{Name: "Edited", Role: "ui.Background", Color: "#102030"})
	themeRun(t, a, "theme.save", cmdexec.Empty{})
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	if themeReport(a).Dirty || !themeRoleModified(a, "ui.Background") {
		t.Fatal("modified must compare with base, dirty with saved")
	}
	themeRun(t, a, "theme.reset", themeExample{Role: "ui.Background"})
	if themeRoleModified(a, "ui.Background") {
		t.Fatal("reset marker")
	}
}

func TestThemeBrowserKeyboardAndSmallLayout(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, size := range [][2]int{{900, 850}, {620, 480}, {460, 400}} {
			a, _, _ := operationFixture(t)
			a.prefs.Language = lang
			themeRun(t, a, "theme.editor", cmdexec.Empty{})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); ui.Box(c).Fill(); a.themeEditorView(c) }, size[0], size[1])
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
			if themeShown(a).Role != "status.added" {
				t.Fatal("keyboard move", themeShown(a).Role)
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
	themeRun(t, a, "theme.editor", cmdexec.Empty{})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); ui.Box(c).Fill(); a.themeEditorView(c) }, 900, 850)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("status.added")
	original := themeShown(a).Role
	tt.Compose("新增", 2)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if themeShown(a).Role != original || tt.Focused("颜色值") || !a.themes.State.Open() {
		t.Fatal("IME confirmation navigated or dismissed editor")
	}
}
