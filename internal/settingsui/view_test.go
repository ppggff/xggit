package settingsui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/settingsview"
)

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
