package app

import (
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSearchNativeRevealPreservesDraftAndReading(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", uiCommandArgs{})
	a.submitSettingsEdit("test", settingsEditRequest{Fields: []commandFormField{{"font", "pending font"}, {"fontSize", "unfinished"}}})
	before := a.settingsFormState()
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
	if state := a.settingsFormState(); state.SearchQuery != "保留天数" || state.Category != before.Category || state.Key != before.Key {
		t.Fatalf("search changed the active category or draft: %+v", state)
	}
	_, afterSearch, _, _ := a.operationStore().Metadata()
	if afterSearch != count || !tt.HasText("保留天数") || !tt.HasText("诊断") {
		t.Fatal("search missing expected labeled result or entered operation history")
	}
	click("保留天数 · 诊断")
	if state := a.settingsFormState(); state.Category != "diagnostics" || state.RevealedField != "logDays" || state.SearchQuery != "" || state.Key != before.Key {
		t.Fatalf("reveal changed the draft or missed the target: %+v", state)
	}
	if reading := a.settingsReadingValue(); reading.Y <= 0 {
		t.Fatalf("target below the fold did not scroll into view: %+v", reading)
	}
	if a.settingsDraft.Font != "pending font" || a.settingsNumbers()["fontSize"].Text != "unfinished" {
		t.Fatal("pending text or invalid numeric draft was lost")
	}
	reading := a.settingsReadingValue().Y
	click("搜索设置项")
	tt.Type("未匹配的设置")
	tt.Frame()
	if !tt.HasText("没有匹配的设置项") {
		t.Fatal("empty result hint is missing")
	}
	click("清除设置搜索")
	if after := a.settingsReadingValue().Y; after != reading {
		t.Fatalf("clearing search changed reading position: %v → %v", reading, after)
	}
}

func TestSettingsSearchCommandBindsResultsToCurrentQueryAndDialog(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", uiCommandArgs{})
	q := "diff"
	if r := a.submitSettingsEdit("test", settingsEditRequest{Query: &q}); r.Error != nil {
		t.Fatal(r.Error)
	}
	old := a.settingsFormState()
	q = "git"
	if r := a.submitSettingsEdit("test", settingsEditRequest{Query: &q, ProjectionToken: old.Token}); r.Error != nil {
		t.Fatal(r.Error)
	}
	before := a.settingsFormState()
	for _, bad := range []settingsEditRequest{
		{Reveal: "columns", ProjectionToken: old.Token},
		{Reveal: "missing", ProjectionToken: before.Token},
		{Reveal: "columns", Query: &q},
		{Query: uiText(strings.Repeat("x", 1025))},
	} {
		if r := a.submitSettingsEdit("test", bad); r.Error == nil || !reflect.DeepEqual(before, a.settingsFormState()) {
			t.Fatal("invalid result changed navigation")
		}
	}
	auxiliaryRun(t, a, "panel.close", uiCommandArgs{Panel: "settings"})
	auxiliaryRun(t, a, "settings.open", uiCommandArgs{})
	if state := a.settingsFormState(); state.SearchQuery != "" || state.RevealedField != "" {
		t.Fatal("search survived its dialog lifetime")
	}
}
