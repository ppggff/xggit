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
	p.installPageState(p.WithID("fold"))
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), map[string]string{"page": p.ID()})
	p.timeline = p.timeline.WithCommits(make([]gitread.Commit, n))
	{
		nextCommits := p.timeline.Commits()
		for i := range nextCommits {
			nextCommits[i].OID = fmt.Sprintf("%016x%024x", uint64(i)*0x9e3779b97f4a7c15, i+1)
		}
		p.timeline = p.timeline.WithCommits(nextCommits)
	}

	p.timeline = p.timeline.WithGraph(graph.BuildIndexed(p.timeline.Commits(), nil))
	for _, step := range []int{0, 100, 10, 2, 1} {
		p.timeline = p.timeline.WithCanFold(make(map[string]bool))
		{
			nextCanFold := p.timeline.CanFold()
			if step != 0 {
				for i := 0; i < n; i += step {
					nextCanFold[p.timeline.ID(i)] = true
				}
			}
			p.timeline = p.timeline.WithCanFold(nextCanFold)
		}

		for _, q := range []string{"", "abc"} {
			a.commandPanel.State = a.commandPanel.WithField("target", q)
			b.Run(fmt.Sprintf("candidates=%d/input=%s", len(p.timeline.CanFold()), q), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					got := a.commandSuggestions("history.fold", "target").IDs
					if q == "" && len(got) != min(200, len(p.timeline.CanFold())) {
						b.Fatal("wrong candidate count", len(got))
					}
				}
			})
		}
	}
}
