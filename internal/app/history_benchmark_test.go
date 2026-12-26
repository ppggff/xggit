package app

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"xggit/internal/feature/history"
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
	p.timeline = p.timeline.WithCommits(cs)
	p.timeline = p.timeline.WithGraph(graph.Build(cs, nil))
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
	{
		nextGraph := p.timeline.Graph()
		nextCommits := p.timeline.Commits()
		nextGraph.Rows = make([]graph.Row, 78000)
		nextCommits = make([]gitread.Commit, len(nextGraph.Rows))
		for i := range nextGraph.Rows {
			commit := gitread.Commit{OID: fmt.Sprintf("%040x", i+1), Message: "Improve support for issue tracking\n\nResolves workspace annotations drift after refresh.", Author: "Example Author"}.WithIdentity(gitread.CommitIdentity{Committer: "Example Committer"})
			nextCommits[i] = commit
			nextGraph.Rows[i].Commit = &nextCommits[i]
		}
		p.timeline = p.timeline.WithGraph(nextGraph).WithCommits(nextCommits)
	}

	{
		nextFind := p.timeline.Find()
		nextFind.Enabled, nextFind.Query = true, first
		p.timeline = p.timeline.WithFind(nextFind)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.projectHistory(c, s, p) }, 1100, 760)
	tt.Frame()
	b.ReportAllocs()
	for b.Loop() {
		if p.timeline.Find().Query == first {
			{
				nextFind := p.timeline.Find()
				nextFind.Query = second
				p.timeline = p.timeline.WithFind(nextFind)
			}
		} else {
			{
				nextFind := p.timeline.Find()
				nextFind.Query = first
				p.timeline = p.timeline.WithFind(nextFind)
			}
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
	{
		nextGraph := p.timeline.Graph()
		nextFind := p.timeline.Find()
		nextGraph.Rows, nextFind.Enabled = rows, true
		p.timeline = p.timeline.WithGraph(nextGraph).WithFind(nextFind)
	}
	list := p.historyListProjection()
	for _, tc := range []struct {
		query string
		want  int
	}{{"issue", len(rows)}, {"ISSUE", len(rows)}, {"storage", 78}, {"missing", 0}} {
		b.Run(tc.query, func(b *testing.B) {
			{
				nextFind := p.timeline.Find()
				nextFind.Query = tc.query
				p.timeline = p.timeline.WithFind(nextFind)
			}
			disabled := p.timeline.Find()
			disabled.Enabled = false
			b.ReportAllocs()
			for b.Loop() {
				p.findInHistoryList(list, disabled)
				if got := p.findInHistoryList(list, p.timeline.Find()).Count(); got != tc.want {
					b.Fatal(got)
				}
			}
		})
	}
	b.Run("complete", func(b *testing.B) {
		{
			nextFind := p.timeline.Find()
			nextFind.Query = "storage"
			p.timeline = p.timeline.WithFind(nextFind)
		}
		p.scan = historyScan{tracking: history.Track(gitread.EncodeTerms(searchterm.Of(p.timeline.Find())), nil, nil, time.Time{}).Delivered(&historyLocateResult{})}
		b.ReportAllocs()
		for b.Loop() {
			p.findInHistoryList(list, p.timeline.Find())
		}
	})
	b.Run("enriched", func(b *testing.B) {
		p.resetScan()
		p.historyFindCache = historyFindCache{}
		var blocks []map[string]gitread.Commit
		for i := range rows {
			co := rows[i].Commit
			if i < 32*512 {
				if i%512 == 0 {
					blocks = append(blocks, make(map[string]gitread.Commit, 512))
				}
				blocks[i/512][co.OID] = *co
			}
			*co = gitread.Commit{OID: co.OID, SummaryOnly: true, Message: co.Subject(), Author: co.Author}
		}
		p.enrich.state = history.Enrich(p.historyIndex, p.enrich.state.Progress(), history.MessageBlocks(blocks))
		// The only matches are in cached bodies, one per thousand rows.
		{
			nextFind := p.timeline.Find()
			nextFind.Query = "storage"
			p.timeline = p.timeline.WithFind(nextFind)
		}
		b.ReportAllocs()
		for b.Loop() {
			if p.timeline.Find().Query == "storage" {
				{
					nextFind := p.timeline.Find()
					nextFind.Query = "STORAGE"
					p.timeline = p.timeline.WithFind(nextFind)
				}
			} else {
				{
					nextFind := p.timeline.Find()
					nextFind.Query = "storage"
					p.timeline = p.timeline.WithFind(nextFind)
				}
			}
			if got := p.findInHistoryList(list, p.timeline.Find()).Count(); got != 17 {
				b.Fatal(got)
			}
		}
	})
}
