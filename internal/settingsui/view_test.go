package settingsui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/settingsview"
)

func TestReportKeysAreBoundToTheOriginalFrame(t *testing.T) {
	v := settingsview.Values{FormToken: "form", CLIReportVersion: settingsview.ReportVersion{Listener: 1, Revision: 23}}
	other := v
	other.CLIReportVersion = settingsview.ReportVersion{Listener: 12, Revision: 3}
	for _, action := range []Action{{Kind: UsageCopy}, {Kind: UsageReport, Value: "clear"}, {Kind: UsageReport, Value: "hide"}, {Kind: Edit}} {
		key := action.Gesture(v)
		if key == "" || action.controlKey(v, ":button") != key+":button" || (key != action.Gesture(other)) != action.UsesReport() {
			t.Fatal("control and action disagree", action.Kind, key)
		}
	}
	v.CLIReportVersion = settingsview.ReportVersion{Listener: ^uint64(0), Revision: ^uint64(0)}
	if key := (Action{Kind: UsageCopy}).Gesture(v); key != "form:report:18446744073709551615:18446744073709551615" {
		t.Fatal("truncated observation", key)
	}
}

func TestSearchFollowsProjectedCategoryAndWrapGroup(t *testing.T) {
	r := New()
	r.frame = settingsview.New(settingsview.Values{Scene: "open", FormToken: "before", SearchQuery: "折行"},
		[]settingsview.Field{
			{Name: "futureControl", Caption: "Code", Kind: settingsview.Toggle, Category: "reading", WrapGroup: true},
			{Name: "hidden", Caption: "Hidden", Kind: settingsview.Toggle, Category: "reading", WrapGroup: true, Hidden: true},
			{Name: "sourceWrap", Caption: "Other", Kind: settingsview.Toggle, Category: "general"},
		}, nil)
	// A new control needs no rendering-side list of names. A name alone
	// cannot opt an unrelated field into this group.
	if matchesSettingsSearch(r.frame.Fields()[2], []string{"折行"}, "") {
		t.Fatal("matched by field name alone")
	}
	key := ""
	tt := ui.NewTester(func(c *ui.Context) {
		current := key
		key = ""
		r.searchResults(c, "折行", current)
	}, 640, 430)
	key = "previous"
	tt.Frame()
	key = "activate"
	tt.Frame()
	if len(r.report.Actions) != 1 || r.report.Actions[0] != (Action{Kind: Reveal, Scene: "open", Token: "before", Value: "futureControl", Source: "shortcut"}) {
		t.Fatal("search lost the category, selected a hidden field or edited the form", r.report.Actions)
	}
}

func TestNativeMenuCannotRetargetReplacementForm(t *testing.T) {
	runtime := New()
	values := settingsview.Values{Open: true, Scene: "original", FormToken: "draft:1", AutoLimitValid: true, NumbersValid: true}
	field := settingsview.Field{Name: "theme", Kind: settingsview.Menu, Label: "Theme", Caption: "Choose theme", Options: []settingsview.Choice{{Value: "gitweb", Label: "Gitweb"}}}
	frame := settingsview.New(values, []settingsview.Field{field}, map[string]string{})
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { report := runtime.Render(c, frame); actions = append(actions, report.Actions...) }, 520, 500)
	if err := tt.Click("Choose theme"); err != nil {
		t.Fatal(err)
	}
	values.FormToken = "draft:2"
	frame = settingsview.New(values, []settingsview.Field{field}, nil)
	tt.Frame()
	if err := tt.ChooseMenuItem("Gitweb"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 0 {
		t.Fatal("native menu borrowed a replacement draft", actions)
	}
	if err := tt.Click("Choose theme"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Gitweb"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Scene != "original" || actions[0].Token != "draft:2" || actions[0].Value != "gitweb" {
		t.Fatal("fresh menu failed", actions)
	}
}
