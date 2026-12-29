package app

import (
	"os"
	"testing"
	"time"
	"xggit/internal/cmdexec"
)

// Measures final command receipts, including asynchronous Git reads, in isolated
// application state. The explicitly selected repository is only opened for reading.
func TestMeasureBranchOperations(t *testing.T) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" || os.Getenv("XGGIT_MEASURE_BRANCH_OPERATIONS") != "1" {
		t.Skip("opt-in real repository")
	}
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	measure := func(name string, fn func()) {
		start := time.Now()
		fn()
		t.Logf("%s %.3f ms", name, float64(time.Since(start))/float64(time.Millisecond))
	}
	measure("open", func() { readRun(t, a, wait, "repo.open", sourceExample{Path: path}) })
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	branch := "refs/heads/" + s.repo.Branch
	t.Logf("initial %d commits, %d refs", p.timeline.Len(), len(s.refs))
	run := func(name, id string, args operationExample) {
		t.Helper()
		begin := time.Now()
		args.Page = p.ID()
		r := a.ExecuteUICommand(a.pageExportRequest(id, args))
		submit := time.Since(begin)
		r = wait(r)
		if r.Status != "completed" {
			t.Fatalf("%s: %s %v", name, r.Status, r.Error)
		}
		t.Logf("%s submit %.3f ms complete %.3f ms", name, float64(submit)/1e6, float64(time.Since(begin))/1e6)
	}
	for i := 0; i < 4; i++ {
		run("only", "history.scope", operationExample{Mode: "only", Target: branch})
		run("all", "history.scope", operationExample{Mode: "all"})
	}
	for i := 1; i <= 5 && i < p.timeline.Len(); i++ {
		id := p.timeline.ID(i)
		run("select", "history.select", operationExample{Mode: "replace", Commits: []string{id}, Cursor: id})
		run("detail", "layout.detail", operationExample{Expanded: cmdexec.Bool(i%2 == 1)})
	}
	for i := 0; i < 5; i++ {
		measure("state", func() { a.UIState() })
		measure("conditions", func() { p.timeline.PageFilters(p.Kind(), english.Text(nil)) })
	}
}
