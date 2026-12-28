package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"xggit/internal/feature/search"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/historyread"
	"xggit/internal/workspacenav"

	"xggit/internal/gitread"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

func stateScaleFixture(kind string, n int) *App {
	a := &App{prefs: defaults()}
	r := &gitread.Repo{Path: "/scale", Common: "/scale/.git"}
	p := newPage(r, "scale", "history")
	s := &session{repo: r, pages: workspacenav.Of(p)}
	a.sessions = workspacenav.Of(s)
	switch kind {
	case "history", "exact":
		p.timeline = p.timeline.WithCommits(make([]gitread.Commit, n))
		{
			nextCommits := p.timeline.Commits()
			nextQuery := p.timeline.Query()
			var additions []string
			for i := range nextCommits {
				oid := fmt.Sprintf("%040x", i+1)
				nextCommits[i] = gitread.Commit{OID: oid, Message: strings.Repeat("large commit message ", 30)}
				if kind == "exact" {
					nextQuery.Exact = append(nextQuery.Exact, oid)
					additions = append(additions, oid)
				}
			}
			p.timeline = p.timeline.WithCommits(nextCommits).WithQuery(nextQuery).AddingAll(additions)
		}

	case "search":
		p.installPageState(p.WithKind("search"))
		hits := make([]gitread.Match, n)
		for i := range hits {
			hits[i] = gitread.Match{Path: fmt.Sprintf("src/file%d.go", i), Line: i + 1, Text: strings.Repeat("match body ", 20)}
		}
		showMatches(p, search.Query{Text: "match"}, hits...)
		selectRows(p, n/2)
	case "diff":
		lines := make([]string, 0, n*42)
		for range n {
			for range 40 {
				lines = append(lines, " context line")
			}
			lines = append(lines, "-old line", "+new line")
		}
		setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
		setBodyFullPatchFixture(p, editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: n * 41, NewLines: n * 41, Lines: lines}}})
		p.fileBody = p.fileBody.WithHeaders(filecontent.NewDiffHeaders(editor.FilePatch{}))
		a.configurePageDiff(p)
	}
	return a
}

func benchmarkState(b *testing.B, a *App) {
	snapshot := a.UIState()
	data, _ := json.Marshal(snapshot)
	b.Logf("state_bytes=%d", len(data))
	b.Run("snapshot", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			a.UIState()
		}
	})
	b.Run("fence", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			a.uiStateToken()
		}
	})
	b.Run("command", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}"))
		}
	})
	result := a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}"))
	b.Run("panel", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			a.commandPanel.State, _ = a.commandPanel.WithResult([]byte(""))
			a.setCommandPanelResult(result)
		}
	})
}

// The command fence includes background tabs even when their state is unchanged.
// Hold history size constant to isolate the cost of observing additional pages.
func BenchmarkUIStateTokenPages(b *testing.B) {
	for _, count := range []int{1, 8, 32, 64} {
		b.Run(fmt.Sprintf("pages=%d", count), func(b *testing.B) {
			a := stateScaleFixture("history", 1)
			s := a.current()
			commits := s.current().timeline.Commits()
			for i := 1; i < count; i++ {
				p := newPage(s.repo, fmt.Sprintf("Tab %d", i), "history")
				p.timeline = p.timeline.WithCommits(commits)
				s.pages.Append(p)
			}
			want := a.uiStateToken()
			b.ReportAllocs()
			for b.Loop() {
				if got := a.uiStateToken(); got != want {
					b.Fatal("observation changed a stable token")
				}
			}
		})
	}
}

func BenchmarkUIStateScale(b *testing.B) {
	for _, item := range []struct {
		kind string
		n    int
	}{{"history", 100000}, {"search", 100000}, {"exact", 100000}, {"diff", 2000}} {
		b.Run(fmt.Sprint(item.kind, "/", item.n), func(b *testing.B) { benchmarkState(b, stateScaleFixture(item.kind, item.n)) })
	}
}

// Reads only, opt-in; history load is excluded from the UI snapshot measurement.
func BenchmarkUIStateRealRepository(b *testing.B) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" {
		b.Skip("set XGGIT_BENCH_REPO")
	}
	r, err := gitread.Open(context.Background(), path)
	if err != nil {
		b.Fatal(err)
	}
	refs, err := r.Refs(context.Background())
	if err != nil {
		b.Fatal(err)
	}
	s := &session{repo: r, refs: refs}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	p := newPage(r, "history", "history")
	s.pages = workspacenav.Of(p)
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: s.tips(s.current())})
	commits, _, _, err := historyread.Indexed(context.Background(), r, p.timeline.Query(), true, nil)
	p.timeline = p.timeline.WithCommits(commits)
	if err != nil {
		b.Fatal(err)
	}
	a := &App{prefs: defaults(), sessions: workspacenav.Of(s)}
	b.Logf("commits=%d refs=%d", p.timeline.Len(), len(refs))
	benchmarkState(b, a)
}

// Repeated complete state queries while each independent text reader has
// the same active search. Setup and the first (cold) scan are excluded.
func BenchmarkOpenPageFindState(b *testing.B) {
	for _, count := range []int{1, 8} {
		for _, open := range []bool{false, true} {
			b.Run(fmt.Sprintf("pages=%d/open=%t", count, open), func(b *testing.B) {
				a := stateScaleFixture("history", 1)
				s := a.current()
				text := strings.Repeat("prefix example content for needle lookup\n", 10000)
				var pages []*page
				for range count {
					p := newPage(s.repo, "history", "history")
					p.installPageState(p.WithPath("file.txt").WithSource(p.SourceRevision(), "file.txt").WithPreview(1))
					var pose filebodyview.Reading
					pose.Code.FindOpen, pose.Code.Find = open, "needle"
					doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: text, SourcePath: p.SourcePath()}, editor.FilePatch{}, nil)
					installBodyFixtureDocument(p, doc, true, pose)
					pages = append(pages, p)
				}
				s.pages = workspacenav.Of(pages...)
				for _, p := range a.UIState().Repositories[0].Pages {
					if p.Content == nil || len(p.Content.Sides) != 1 || open && p.Content.Sides[0].Find.Matches != 10000 {
						b.Fatal("fixture search results not installed")
					}
				}
				b.ReportAllocs()
				for b.Loop() {
					a.UIState()
				}
			})
		}
	}
}
