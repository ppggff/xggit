package app

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

func multiRepositoryObservationFixture() *App {
	a := &App{prefs: defaults()}
	for k := range 5 {
		path := fmt.Sprintf("/state-%d", k)
		r := &gitread.Repo{Path: path, Common: path + "/.git", Branch: "main", Head: fmt.Sprintf("%040x", k+1)}
		s := &session{repo: r}
		p := newPage(r, "history", "history")
		p.installPageState(p.WithID(fmt.Sprintf("history-%d", k)))
		p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{r.Head}, Order: "date"})
		p.timeline = p.timeline.WithCommits(make([]gitread.Commit, 724))
		p.timeline = p.timeline.WithCanFold(map[string]bool{})
		{
			nextCommits := p.timeline.Commits()
			nextCanFold := p.timeline.CanFold()
			for i := range nextCommits {
				nextCommits[i] = gitread.Commit{OID: fmt.Sprintf("%040x", i+k+1), Message: "window"}
			}
			for i := range p.timeline.Len() - 2 {
				c := &nextCommits[i]
				c.Parents = []string{nextCommits[i+1].OID}
				if i%4 == 0 {
					c.Parents = append(c.Parents, nextCommits[i+2].OID)
					nextCanFold[c.OID] = i%8 == 0
				}
			}
			p.timeline = p.timeline.WithCommits(nextCommits).WithCanFold(nextCanFold)
		}

		p.timeline = p.timeline.WithGraph(graph.BuildIndexed(p.timeline.Commits(), nil))
		p.installPageState(p.WithCommit(p.timeline.Commits()[0]))
		p.timeline = p.timeline.WithRow(0)
		p.timeline = p.timeline.Adding(p.CommitID())
		for i := range 200 {
			name := fmt.Sprintf("refs/remotes/upstream-%d/topic-%d", i%12, i)
			s.refs = append(s.refs, gitread.Ref{Kind: "remote", Name: name, OID: p.timeline.ID(i)})
		}
		s.pages = workspacenav.Of(p)
		for j, kind := range []string{"search", "artifact", "artifact"} {
			page := newPage(r, kind, pagekind.Kind(kind))
			page.installPageState(page.WithID(fmt.Sprintf("side-%d-%d", k, j)))
			s.pages.Append(page)
		}
		a.sessions.Append(s)
	}
	return a
}

func BenchmarkUIObservationWorkspace(b *testing.B) {
	for _, mode := range []uiObservationMode{observeTokenOnly, observeForPanel, observePublicState} {
		b.Run([]string{"token", "panel", "public"}[mode], func(b *testing.B) {
			a := multiRepositoryObservationFixture()
			want := a.observeState(mode)
			if len(want.State.Repositories) != 5 || len(want.Collections) != 20 {
				b.Fatal("wrong workspace size")
			}
			b.ReportAllocs()
			for b.Loop() {
				got := a.observeState(mode)
				if got.State.Token != want.State.Token {
					b.Fatal("unstable state")
				}
			}
		})
	}
}
