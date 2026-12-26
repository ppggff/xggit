package app

import "testing"

func BenchmarkCommandExecutionContext(b *testing.B) {
	for _, tc := range []struct {
		name, kind string
		n          int
	}{
		{"small", "history", 1},
		{"selection", "exact", 100000},
		{"search", "search", 100000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			a := stateScaleFixture(tc.kind, tc.n)
			a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
			a.commands.panel.State = a.commands.panel.WithForm("history.search", a.commands.panel.Values())
			key := a.commandPanelProjectionToken()
			b.ReportAllocs()
			for b.Loop() {
				if a.commandPanelProjectionToken() != key {
					b.Fatal("unstable execution context")
				}
			}
		})
	}
}
