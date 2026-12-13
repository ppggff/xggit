package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/commandview"
)

func BenchmarkCommandListProjection(b *testing.B) {
	b.Setenv("XGGIT_STATE_DIR", b.TempDir())
	for _, tc := range []struct {
		name    string
		library bool
		query   string
	}{
		{"panel", false, ""}, {"library", true, ""}, {"filtered", true, "history search"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			a := commandObservationFixture()
			a.commands.library.open = true
			a.commands.library.selected = "settings.edit"
			a.commands.library.query = tc.query
			a.commands.panel.open = true
			a.commands.panel.id = "history.search"
			a.commandRun()
			a.refreshTheme()
			once := false
			_ = ui.NewTester(func(c *ui.Context) {
				if once {
					return
				}
				once = true
				b.ReportAllocs()
				for b.Loop() {
					var f commandFrame
					var v commandview.Values
					if tc.library {
						a.projectCommandLibrary(c, &f, &v)
						if v.Library.Title == "" || tc.query == "" && len(v.Library.Rows) < commandObservationCount() {
							b.Fatal("missing rows or details")
						}
					} else {
						a.projectCommandPanel(c, &f, &v)
						if len(v.Panel.Commands) < commandObservationCount() {
							b.Fatal("missing commands")
						}
					}
				}
			}, 1000, 720)
			if !once {
				b.Fatal("expected a tester frame")
			}
		})
	}
	b.Run("navigator", func(b *testing.B) {
		a, s := sidebarScaleFixture(2)
		a.commands.definitions = commandObservationFixture().commands.definitions
		b.ReportAllocs()
		for b.Loop() {
			if got, _ := a.collectNavigatorSources(navigatorSavedOnly); len(got) < len(s.refs) {
				b.Fatal("missing references")
			}
		}
	})
}
