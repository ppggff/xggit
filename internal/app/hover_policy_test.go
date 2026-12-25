package app

import (
	"testing"
	"time"
	"xggit/internal/preferences"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestHoverPolicyGatesBuiltInAndInteractiveHints(t *testing.T) {
	for _, policy := range []string{"always", "shift", "alt"} {
		t.Run(policy, func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				viewui.ConfigureHover(c, policy)
				ui.Column(c).Padding(40).Gap(30).Children(func() {
					ui.Button(c, "Action").Tooltip("Action hint")
					markdown.View(c, "[Example](https://example.com \"Link hint\")", nil)
				})
			}, 900, 700)

			for _, tc := range []struct{ anchor, hint string }{{"Action", "Action hint"}, {"Example", "Link hint"}} {
				tt.HoldModifiers(0)
				tt.Move(850, 650)
				tt.Advance(time.Second)
				r, ok := tt.Find(tc.anchor)
				if !ok {
					t.Fatal(tc.anchor)
				}
				tt.Move(r.X+3, r.Y+3)
				tt.Advance(time.Second)
				if got := tt.HasText(tc.hint); !got {
					t.Fatalf("%s without modifier shown=%v", tc.anchor, got)
				}
			}
		})
	}
}
func TestHoverPreferencePersistsAndCancelPreserves(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{}
	a.load()
	if a.prefs.HoverModifier != "shift" {
		t.Fatal("default", a.prefs.HoverModifier)
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.HoverModifier = "alt" })
	installSettingsViewFixture(a) // Cancelling and reopening does not apply the previous draft.
	if settingsForm(a).HoverModifier != "shift" {
		t.Fatal("draft leaked")
	}
	editForm(a, func(f *preferences.Form) { f.HoverModifier = "alt" })
	editForm(a, func(f *preferences.Form) { f.Theme = "ocean" })
	a.applySettings()
	a.save()
	b := &App{}
	b.load()
	if b.prefs.HoverModifier != "alt" || b.prefs.Theme != "ocean" {
		t.Fatal(b.prefs)
	}
}
