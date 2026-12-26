package app

import (
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

// The clipped hit box alone cannot detect this regression: an over-wide menu
// has a plausible visible rectangle but its right border is outside the clip.
func TestCommandEnumRightBorderRemainsVisible(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, width := range []int{620, 1000} {
			for _, item := range []struct{ id, label string }{{"diff.context", "上下文行数"}, {"diagnostics.export", "内容"}} {
				a, _, _ := operationFixture(t)
				a.prefs.Theme = "accent-light"
				a.prefs.Language = locale
				a.refreshTheme()
				a.selectPanelCommand(item.id)
				a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
				tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.commandPanelView(c) }, width, 650)
				tt.SetLocale(locale)
				r, ok := tt.Find(localize(locale, item.label))
				if !ok || r.W < 50 {
					t.Fatal("missing menu", item.id, r)
				}
				image := tt.Image()
				y := int(r.Y + r.H/2)
				left := color.RGBAModel.Convert(image.At(int(r.X), y)).(color.RGBA)
				right := color.RGBAModel.Convert(image.At(int(r.X+r.W-1), y)).(color.RGBA)
				if left != right {
					t.Fatalf("%s %s width=%d: clipped right border: left=%v right=%v rect=%+v", item.id, locale, width, left, right, r)
				}
			}
		}
	}
}

func TestCommandFormLayoutSnapshots(t *testing.T) {
	out := os.Getenv("XGGIT_COMMAND_FORM_EVIDENCE")
	if out == "" {
		t.Skip("opt-in isolated rendering artifacts")
	}
	if err := os.MkdirAll(out, 0700); err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{620, 1000} {
		a, _, _ := operationFixture(t)
		a.prefs.Theme = "accent-light"
		a.refreshTheme()
		auxiliaryRun(t, a, "navigation.files.open", cmdexec.Args{})
		auxiliaryRun(t, a, "navigation.files.configure", cmdexec.Args{Revision: strings.Repeat("a", 64), Kind: "blame"})
		a.selectPanelCommand("navigation.files.configure")
		a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.commandPanelView(c) }, width, 650)
		f, err := os.Create(filepath.Join(out, fmt.Sprintf("form-%d.png", width)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}
