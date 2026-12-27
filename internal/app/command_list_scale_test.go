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
			a.commandLibrary = a.commandLibrary.WithVisibility(true, a.commandLibrary.Session())
			a.commandLibrary = a.commandLibrary.WithSelected("settings.edit")
			a.commandLibrary = a.commandLibrary.WithQuery(tc.query)
			a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
			a.commandPanel.State = a.commandPanel.WithForm("history.search", a.commandPanel.Values())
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
		a.commandBook = commandObservationFixture().commandBook
		b.ReportAllocs()
		for b.Loop() {
			if got := a.collectNavigatorSources(navigatorSavedOnly); got.Len() < len(s.refs) {
				b.Fatal("missing references")
			}
		}
	})
}
