package app

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/historyui"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
	"xggit/internal/shellui"
	"xggit/internal/themeedit"
)

func TestQuickThemeSystemRestoreAndPreviewIsolation(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	themeRun(t, a, "theme.select", cmdexec.Args{Target: "system"})
	for _, dark := range []bool{true, false} {
		a.systemDark = dark
		a.refreshTheme()
		if a.colors.Theme().Dark != dark || a.prefs.Theme != "system" {
			t.Fatal("system appearance did not resolve without rewriting preference")
		}
	}
	b := &App{}
	b.load()
	b.systemDark = true
	b.refreshTheme()
	if b.prefs.Theme != "system" || !b.colors.Theme().Dark {
		t.Fatal("system setting did not survive load")
	}
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "accent-dark"})
	themeRun(t, a, "theme.edit", cmdexec.Args{Name: "Unsubmitted", Role: "ui.Background", Color: "#123456"})
	draft := themeShown(a)
	color := a.colors.Theme().Background
	themeRun(t, a, "theme.select", cmdexec.Args{Target: "macos-light"})
	a.systemDark = false
	a.refreshTheme()
	if !reflect.DeepEqual(draft, themeShown(a)) || a.colors.Theme().Background != color {
		t.Fatal("quick theme or appearance destroyed preview/draft")
	}
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	if a.colors.Theme().Dark || a.prefs.Theme != "macos-light" {
		t.Fatal("ending preview did not show chosen theme")
	}
}

func TestQuickThemeNativeMenuUsesCommandAndPreservesSettingsDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.prefs.Theme = "macos-dark"
	a.prefs.CustomThemes = map[string]themeedit.Definition{
		"custom:forest": {Version: 1, ID: "custom:forest", Name: "测试森林", Base: "ocean"},
	}
	a.refreshTheme()
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.FontSize = 23 })
	editForm(a, func(f *preferences.Form) { f.Theme = "ocean" })
	before := settingsForm(a)
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1100) }, 1100, 100)
	settleKeyboard(tt)
	for _, choice := range []settingsview.Choice{
		{Value: "system", Label: "跟随系统"},
		{Value: "", Label: "深色"},
		{Value: "custom:forest", Label: "测试森林"},
	} {
		if err := tt.Click("应用菜单"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("主题", choice.Label); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		if a.prefs.Theme != choice.Value || !reflect.DeepEqual(before, settingsForm(a)) {
			t.Fatal("native quick theme did not apply or lost settings draft", choice, a.prefs.Theme, a.error)
		}
		result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
		if result.CommandID != "theme.select" || result.Status != "completed" {
			t.Fatal("menu bypassed command", result)
		}
	}
	restored := &App{}
	restored.load()
	if restored.prefs.Theme != "custom:forest" {
		t.Fatal("custom theme selection did not survive restart", restored.prefs.Theme)
	}
}

func TestQuickThemeMenuMatchesSettingsCatalog(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.prefs.Theme = "custom:z"
	a.prefs.CustomThemes = map[string]themeedit.Definition{
		"custom:z": {Version: 1, ID: "custom:z", Name: "主题", Base: "ocean"},
		"custom:a": {Version: 1, ID: "custom:a", Name: "A custom theme"},
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Theme = "plum" })

	var header shellHeaderFrame
	var settings settingsFrame
	tt := ui.NewTester(func(c *ui.Context) {
		header = a.projectShellHeader(c, 1100)
		settings = a.settingsFrame(c)
	}, 1100, 400)
	tt.SetLocale("en")
	tt.Frame()
	var want, got []settingsview.Choice
	for _, field := range settings.model.Fields() {
		if field.Name == "theme" {
			want = field.Options
		}
	}
	var selected shellui.Action
	for _, item := range header.model.Menu() {
		if item.Submenu != "Theme" {
			continue
		}
		request := header.requests[item.Control.Key]
		var args cmdexec.Args
		if err := json.Unmarshal(request.Arguments, &args); err != nil {
			t.Fatal(err)
		}
		if request.ID != "theme.select" || item.Control.Disabled || item.Checked != (args.Target == a.prefs.Theme) {
			t.Fatalf("incorrect menu choice or checkmark: %+v, %+v", item, request)
		}
		got = append(got, settingsview.Choice{Value: args.Target, Label: item.Control.Label})
		if args.Target == "custom:z" {
			selected = shellui.Action{Scene: header.scene, Token: header.token, Key: item.Control.Key, Source: "menu"}
		}
	}
	if !reflect.DeepEqual(got, want) || len(got) != 1+len(colors.Builtin)+2 {
		t.Fatalf("theme lists differ:\nmenu: %+v\nsettings: %+v", got, want)
	}
	if got[0].Label != "Follow system" || got[len(got)-2].Value != "custom:a" || got[len(got)-1].Label != "主题" {
		t.Fatalf("incorrect theme labels or custom ordering: %+v", got)
	}
	changed := a.prefs.CustomThemes["custom:z"]
	changed.Name = "0 renamed"
	a.prefs.CustomThemes[changed.ID] = changed
	report := shellui.Report{Scene: header.scene, Token: header.token, Actions: []shellui.Action{selected}}
	if err := a.consumeShellHeader(header, report); err == nil {
		t.Fatal("menu accepted a selection from before the custom theme list changed")
	}
}

func TestDiffQuickColumnsUseCommandAndDiffOnly(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 800, 400)
	settleKeyboard(tt)
	for _, step := range []struct {
		label  string
		layout int
	}{{"双栏 Diff", 1}, {"单栏 Diff", 0}} {
		if err := tt.Click(a.tr(step.label)); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
		if a.effectiveReadingOptions(p).Layout != step.layout || r.CommandID != "editor.configure" || r.Status != "completed" {
			t.Fatal("quick columns failed", r, a.effectiveReadingOptions(p).Layout)
		}
	}
	p.preview = 1
	tt.Frame()
	settleKeyboard(tt)
	if _, ok := tt.Find(a.tr("单栏 Diff")); ok {
		t.Fatal("Diff-only button shown in source view")
	}
}

func TestHistoryRegexpIconAndToggleRemainVisible(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text(""), Kind: "message"})
	r := historyui.New()
	tt := ui.NewTester(func(c *ui.Context) {
		f := a.projectHistory(c, a.current(), p)
		control := f.model.Values().RegexpControl
		if control.Icon == "" || f.model.Icon(control.Icon).Image == nil {
			t.Fatal("regexp control has no image")
		}
		bridge, commands := a.bindHistoryCommands(f)
		report := r.Render(c, f.model, commands)
		if err := a.consumeHistoryReport(f, bridge, report); err != nil {
			t.Fatal(err)
		}
	}, 1100, 700)
	if err := tt.Click(a.tr("正则表达式")); err != nil {
		t.Fatal(err)
	}
	if !p.timeline.Draft().Regexp() {
		t.Fatal("regexp button did not toggle draft")
	}
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if result.CommandID != "search.input" || result.Status != "completed" {
		t.Fatal("regexp bypassed command", result)
	}
}
