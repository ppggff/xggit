package app

import (
	"fmt"
	"testing"
)

func BenchmarkCommandParameterSuggestions(b *testing.B) {
	for _, n := range []int{12, 4200, 50000} {
		a := stateScaleFixture("history", 0)
		a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), map[string]string{})
		values := make([]string, 0, n)
		for i := range n {
			j := (i*173 + 5) % n
			values = append(values, fmt.Sprintf("src/%04d/Folder_%05d/文件_%08d.go", j%400, j, j))
		}
		a.prefs.RecentRepos = values
		for _, query := range []struct{ name, term string }{{"list", ""}, {"dense", "src"}, {"sparse", "件004219"}, {"miss", "src/rustlib"}, {"exact", values[n-1]}} {
			if n == 12 && query.name == "sparse" {
				continue
			}
			b.Run(fmt.Sprintf("n=%d/%s", n, query.name), func(b *testing.B) {
				a.commands.panel.State = a.commands.panel.WithField("path", query.term)
				b.ReportAllocs()
				for b.Loop() {
					out := a.commandSuggestions("repo.open", "path")
					if len(out) > 200 || (query.name == "dense" || query.name == "exact" || query.name == "list") && len(out) != min(n, 200) {
						b.Fatal("bad suggestions", len(out), query)
					}
				}
			})
		}
	}
}
