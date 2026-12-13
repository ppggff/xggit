package app

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

func BenchmarkFoldParameterSuggestions(b *testing.B) {
	const n = 50_000
	a := stateScaleFixture("history", 0)
	p := a.current().current()
	p.id = "fold"
	a.commands.panel.values = map[string]string{"page": p.id}
	p.commits = make([]gitread.Commit, n)
	for i := range p.commits {
		p.commits[i].OID = fmt.Sprintf("%016x%024x", uint64(i)*0x9e3779b97f4a7c15, i+1)
	}
	p.graph = graph.BuildIndexed(p.commits, nil)
	for _, step := range []int{0, 100, 10, 2, 1} {
		p.canFold = make(map[string]bool)
		if step != 0 {
			for i := 0; i < n; i += step {
				p.canFold[p.commits[i].OID] = true
			}
		}
		for _, q := range []string{"", "abc"} {
			a.commands.panel.values["target"] = q
			b.Run(fmt.Sprintf("candidates=%d/input=%s", len(p.canFold), q), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					got := a.commandSuggestions("history.fold", "target")
					if q == "" && len(got) != min(200, len(p.canFold)) {
						b.Fatal("wrong candidate count", len(got))
					}
				}
			})
		}
	}
}
