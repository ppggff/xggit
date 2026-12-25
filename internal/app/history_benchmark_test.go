package app

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

// Opt-in read-only diagnostic; never opens a repository in ordinary test runs.
func BenchmarkFullHistory(b *testing.B) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" {
		b.Skip("set XGGIT_BENCH_REPO to opt in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	r, err := gitread.Open(ctx, path)
	if err != nil {
		b.Fatal(err)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ws, err := r.Worktrees(ctx)
	if err != nil {
		b.Fatal(err)
	}
	s := &session{repo: r, refs: refs, worktrees: ws}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		cs, _, _, err := historyread.Indexed(ctx, r, gitread.Query{Tips: s.tips(s.current()), Limit: 200}, true, nil)
		if err != nil {
			b.Fatal(err)
		}
		read := time.Since(start)
		b.Logf("read: %d commits in %s", len(cs), read)
		start = time.Now()
		layout := graph.Build(cs, nil)
		layoutTime := time.Since(start)
		b.Logf("layout: %s, %d lanes", layoutTime, layout.Lanes)
		start = time.Now()
		merges := 0
		foldIndex := graph.NewFoldIndex(cs)
		for _, co := range cs {
			if ctx.Err() != nil {
				b.Fatal(ctx.Err())
			}
			if len(co.Parents) == 2 {
				foldIndex.Foldable(co.OID)
				merges++
			}
		}
		foldTime := time.Since(start)
		b.Logf("fold eligibility: %d merges in %s", merges, foldTime)
		b.ReportMetric(read.Seconds(), "read_s/op")
		b.ReportMetric(layoutTime.Seconds(), "layout_s/op")
		b.ReportMetric(foldTime.Seconds(), "fold_s/op")
	}
}

func BenchmarkNextHistoryPage(b *testing.B) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" {
		b.Skip("set XGGIT_BENCH_REPO to opt in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, err := gitread.Open(ctx, path)
	if err != nil {
		b.Fatal(err)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ws, err := r.Worktrees(ctx)
	if err != nil {
		b.Fatal(err)
	}
	s := &session{repo: r, refs: refs, worktrees: ws}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	start := time.Now()
	index, err := r.HistoryIndex(ctx, gitread.Query{Tips: s.tips(s.current())})
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("one-time ID index: %s (%d IDs)", time.Since(start), index.Len())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cs, _, err := index.Read(ctx, 200, 200)
		if err != nil || len(cs) != 200 {
			b.Fatal(len(cs), err)
		}
	}
}

// UI model/layout/raster timing, distinct from native event-to-presentation latency.
func BenchmarkHistoryFrame(b *testing.B) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" {
		b.Skip("set XGGIT_BENCH_REPO to opt in")
	}
	ctx := context.Background()
	r, err := gitread.Open(ctx, path)
	if err != nil {
		b.Fatal(err)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ws, err := r.Worktrees(ctx)
	if err != nil {
		b.Fatal(err)
	}
	s := &session{repo: r, refs: refs, worktrees: ws}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	cs, _, _, err := historyread.Indexed(ctx, r, gitread.Query{Tips: s.tips(s.current()), Limit: 200}, true, nil)
	if err != nil {
		b.Fatal(err)
	}
	p := newPage(r, "历史", "history")
	p.commits = cs
	p.graph = graph.Build(cs, nil)
	s.pages = workspacenav.Of(p)
	a := &App{prefs: defaults()}
	tt := ui.NewTester(func(c *ui.Context) { a.workspace(c, s) }, 1100, 800)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkHistoryFindProjection(b *testing.B) {
	b.Run("matches", func(b *testing.B) { benchmarkHistoryFindProjection(b, "issu", "issue") })
	b.Run("no-matches", func(b *testing.B) { benchmarkHistoryFindProjection(b, "missing-a", "missing-b") })
}

func benchmarkHistoryFindProjection(b *testing.B, first, second string) {
	repo := &gitread.Repo{Path: b.TempDir()}
	p := newPage(repo, "History", "history")
	s := &session{repo: repo, pages: workspacenav.Of(p)}
	a := &App{prefs: defaults(), sessions: workspacenav.Of(s)}
	p.graph.Rows = make([]graph.Row, 78000)
	p.commits = make([]gitread.Commit, len(p.graph.Rows))
	for i := range p.graph.Rows {
		commit := gitread.Commit{OID: fmt.Sprintf("%040x", i+1), Message: "Improve support for issue tracking\n\nResolves workspace annotations drift after refresh.", Author: "Example Author"}.WithIdentity(gitread.CommitIdentity{Committer: "Example Committer"})
		p.commits[i] = commit
		p.graph.Rows[i].Commit = &p.commits[i]
	}
	p.historyFind.Enabled, p.historyFind.Query = true, first
	tt := ui.NewTester(func(c *ui.Context) { a.projectHistory(c, s, p) }, 1100, 760)
	tt.Frame()
	b.ReportAllocs()
	for b.Loop() {
		if p.historyFind.Query == first {
			p.historyFind.Query = second
		} else {
			p.historyFind.Query = first
		}
		tt.Frame()
	}
}

// Measure the local scan separately from the frame, including the first query
// when there is no earlier hit list to narrow or reuse.
func BenchmarkHistoryFindLocal(b *testing.B) {
	p := newPage(&gitread.Repo{Path: b.TempDir()}, "History", "history")
	rows := make([]graph.Row, 78000)
	for i := range rows {
		message := "Improve support for issue tracking\n\nResolves workspace annotations drift after refresh."
		if i%1000 == 0 {
			message += " Storage"
		}
		co := gitread.Commit{OID: fmt.Sprintf("%040x", i+1), Message: message, Author: "Example Author"}.WithIdentity(gitread.CommitIdentity{Committer: "Example Committer"})
		rows[i].Commit = &co
	}
	p.graph.Rows, p.historyFind.Enabled = rows, true
	list := p.historyListProjection()
	for _, tc := range []struct {
		query string
		want  int
	}{{"issue", len(rows)}, {"ISSUE", len(rows)}, {"storage", 78}, {"missing", 0}} {
		b.Run(tc.query, func(b *testing.B) {
			p.historyFind.Query = tc.query
			disabled := p.historyFind
			disabled.Enabled = false
			b.ReportAllocs()
			for b.Loop() {
				p.findInHistoryList(list, disabled)
				if got := len(p.findInHistoryList(list, p.historyFind).hits); got != tc.want {
					b.Fatal(got)
				}
			}
		})
	}
	b.Run("complete", func(b *testing.B) {
		p.historyFind.Query = "storage"
		p.scan = historyScan{key: gitread.EncodeTerms(searchterm.Of(p.historyFind)), result: &historyLocateResult{}}
		b.ReportAllocs()
		for b.Loop() {
			p.findInHistoryList(list, p.historyFind)
		}
	})
	b.Run("enriched", func(b *testing.B) {
		p.resetScan()
		p.historyFindCache = historyFindCache{}
		for i := range rows {
			co := rows[i].Commit
			if i < 32*512 {
				if i%512 == 0 {
					p.enrich.blocks = append(p.enrich.blocks, make(map[string]gitread.Commit, 512))
				}
				p.enrich.blocks[i/512][co.OID] = *co
			}
			*co = gitread.Commit{OID: co.OID, SummaryOnly: true, Message: co.Subject(), Author: co.Author}
		}
		// The only matches are in cached bodies, one per thousand rows.
		p.historyFind.Query = "storage"
		b.ReportAllocs()
		for b.Loop() {
			if p.historyFind.Query == "storage" {
				p.historyFind.Query = "STORAGE"
			} else {
				p.historyFind.Query = "storage"
			}
			if got := len(p.findInHistoryList(list, p.historyFind).hits); got != 17 {
				b.Fatal(got)
			}
		}
	})
}
