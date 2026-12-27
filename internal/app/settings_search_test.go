package app

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSearchNativeRevealPreservesDraftAndReading(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	submitSettings(a, settings.Edit{Fields: []settings.Field{{Name: "font", Value: "pending font"}, {Name: "fontSize", Value: "unfinished"}}})
	before := a.settings.Report(a.settingsHost())
	tt := ui.NewTester(a.managementView, 680, 410)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err, tt.Texts())
		}
		tt.Frame()
	}
	click("搜索设置项")
	_, count, _, _ := a.operationStore().Metadata()
	tt.Type("保留天数")
	tt.Frame()
	if state := a.settings.Report(a.settingsHost()); state.SearchQuery != "保留天数" || state.Category != before.Category || state.Key != before.Key {
		t.Fatalf("search changed the active category or draft: %+v", state)
	}
	_, afterSearch, _, _ := a.operationStore().Metadata()
	if afterSearch != count || !tt.HasText("保留天数") || !tt.HasText("诊断") {
		t.Fatal("search missing expected labeled result or entered operation history")
	}
	click("保留天数 · 诊断")
	if state := a.settings.Report(a.settingsHost()); state.Category != "diagnostics" || state.RevealedField != "logDays" || state.SearchQuery != "" || state.Key != before.Key {
		t.Fatalf("reveal changed the draft or missed the target: %+v", state)
	}
	if reading := a.settings.Saved(a.settingsHost()); reading.SettingsY <= 0 {
		t.Fatalf("target below the fold did not scroll into view: %+v", reading)
	}
	if settingsForm(a).Font != "pending font" || a.settings.State.Numbers(a.tr)["fontSize"].Text != "unfinished" {
		t.Fatal("pending text or invalid numeric draft was lost")
	}
	reading := a.settings.Saved(a.settingsHost()).SettingsY
	click("搜索设置项")
	tt.Type("未匹配的设置")
	tt.Frame()
	if !tt.HasText("没有匹配的设置项") {
		t.Fatal("empty result hint is missing")
	}
	click("清除设置搜索")
	if after := a.settings.Saved(a.settingsHost()).SettingsY; after != reading {
		t.Fatalf("clearing search changed reading position: %v → %v", reading, after)
	}
}

func TestSettingsListHoverUsesOneDescriptionAndSearchesIt(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "settings.edit", settingExample{Category: "list-hover"})
	tt := ui.NewTester(a.managementView, 680, 480)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	const description = "鼠标经过时高亮当前行"
	if count := strings.Count(strings.Join(tt.Texts(), "\n"), description); count != 1 {
		t.Fatalf("list-hover description appears %d times", count)
	}
	click("提交历史")
	disabled := []string{"history"}
	if !reflect.DeepEqual(settingsForm(a).ListHoverDisabled, disabled) || a.prefs.NoListHover("history") {
		t.Fatal("checkbox did not update only its draft")
	}
	click("搜索设置项")
	tt.Type("鼠标经过 文件列表")
	tt.Frame()
	click("文件列表 · 列表悬停")
	if state := a.settings.Report(a.settingsHost()); state.Category != "list-hover" || state.RevealedField != "filesRowHover" {
		t.Fatal("search did not reveal the list-hover field", state)
	}
	if !reflect.DeepEqual(settingsForm(a).ListHoverDisabled, disabled) {
		t.Fatal("search changed the hover draft")
	}
}

func TestSettingsSearchCommandBindsResultsToCurrentQueryAndDialog(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	q := "diff"
	if r := submitSettings(a, settings.Edit{Query: &q}); r.Error != nil {
		t.Fatal(r.Error)
	}
	old := a.settings.Report(a.settingsHost())
	q = "git"
	if r := submitSettings(a, settings.Edit{Query: &q, Token: old.Token}); r.Error != nil {
		t.Fatal(r.Error)
	}
	before := a.settings.Report(a.settingsHost())
	for _, bad := range []settings.Edit{
		{Reveal: "columns", Token: old.Token},
		{Reveal: "missing", Token: before.Token},
		{Reveal: "columns", Query: &q},
		{Query: cmdexec.Text(strings.Repeat("x", 1025))},
	} {
		if r := submitSettings(a, bad); r.Error == nil || !reflect.DeepEqual(before, a.settings.Report(a.settingsHost())) {
			t.Fatal("invalid result changed navigation")
		}
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	if state := a.settings.Report(a.settingsHost()); state.SearchQuery != "" || state.RevealedField != "" {
		t.Fatal("search survived its dialog lifetime")
	}
}
