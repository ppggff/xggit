package app

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

// Opt-in real Git timings. Command completion includes dependent reads; the
// scroll measurement drives a native table component in an offscreen SDK frame.
func TestMeasureHistoryInteractions(t *testing.T) {
	repo := os.Getenv("XGGIT_BENCH_REPO")
	if repo == "" || os.Getenv("XGGIT_MEASURE_BRANCH_OPERATIONS") != "1" {
		t.Skip("opt-in real repository")
	}
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "repo.open", sourceExample{Path: repo})
	s := a.current()
	p := s.current()
	t.Cleanup(s.stop)
	measure := func(label, id string, args cmdexec.Payload) {
		t.Helper()
		start := time.Now()
		r := a.ExecuteUICommand(a.pageExportRequest(id, args))
		sent := time.Since(start)
		r = wait(r)
		if r.Status != "completed" {
			t.Fatalf("%s: %s %v", label, r.Status, r.Error)
		}
		t.Logf("%s submit %.3f complete %.3f", label, float64(sent)/1e6, float64(time.Since(start))/1e6)
	}
	var normal, merge gitread.Commit
	seen, largest := 0, 0
	for _, co := range p.timeline.Commits() {
		if normal.OID == "" && len(co.Parents) == 1 {
			normal = co
		}
		if len(co.Parents) < 2 {
			continue
		}
		out, err := exec.Command("git", "-C", repo, "diff", "--no-ext-diff", "--name-only", "-z", co.Parents[0], co.OID, "--").Output()
		if err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(out, []byte{0}); n > largest {
			merge, largest = co, n
		}
		seen++
		if seen >= 12 {
			break
		}
	}
	if normal.OID == "" || largest < 2 {
		t.Skip("requires an ordinary commit and a merge with multiple changes")
	}
	t.Logf("merge sample %d changed paths among first %d merges", largest, seen)
	for i := 0; i < 10; i++ {
		for _, item := range []struct{ label, id string }{{"ordinary", normal.OID}, {"merge", merge.OID}} {
			measure(item.label, "history.select", historyChoiceInput{Page: p.ID(), Mode: "replace", Commits: []string{item.id}, Cursor: item.id})
		}
	}
	if p.files.Len() < 2 {
		t.Fatal("missing merge files")
	}
	for i := 0; i < 10; i++ {
		f := p.files.Files()[1-i%2]
		measure("file-diff", "file.select", fileSelectionInput{Page: p.ID(), Path: f.Path})
		if p.CurrentPath() != f.Path {
			t.Fatal("file selection did not settle")
		}
	}
	readRun(t, a, wait, "todo.open", actionExample{Mode: "new"})
	todo := s.current()
	if todo == p {
		t.Fatal("peer tab missing")
	}
	for i := 0; i < 10; i++ {
		measure("tab-history", "page.activate", cmdexec.Address{Page: p.ID()})
		measure("tab-todo", "page.activate", cmdexec.Address{Page: todo.ID()})
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	p.revealHistoryRow(55, ui.Start)
	tester := ui.NewTester(a.view, 1100, 720)
	settleKeyboard(tester)
	list, ok := tester.Find("历史列表")
	if !ok {
		t.Fatal("missing native table")
	}
	before := p.historyViewportPosition()
	for i := 0; i < 10; i++ {
		start := time.Now()
		tester.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 120)
		tester.Frame()
		t.Logf("scroll frame %.3f", float64(time.Since(start))/1e6)
	}
	if before == p.historyViewportPosition() {
		t.Fatal("precise scroll did not move history")
	}
	for i := 0; i < 10; i++ {
		query := []string{"fix", "merge"}[i%2]
		measure("search-message", "history.search", historyMenuInput{Page: p.ID(), Query: cmdexec.Text(query), Kind: "message"})
		if p.timeline.Query().Text != query || p.timeline.Len() == 0 {
			t.Fatal("search did not install matching rows")
		}
	}
}

// Compare only the complete Git scan. The filter, debounce, and UI are
// outside the timer. Both paths must emit the same ordered subsequence.
func TestMeasureFilteredHistoryLocate(t *testing.T) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if path == "" || os.Getenv("XGGIT_MEASURE_BRANCH_OPERATIONS") != "1" {
		t.Skip("opt-in real repository")
	}
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "repo.open", sourceExample{Path: path})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	readRun(t, a, wait, "history.search", historyMenuInput{Page: p.ID(), Kind: "message", Query: cmdexec.Text("storage")})
	scope := p.timeline.Query()
	all := gitread.Query{Tips: scope.Tips, Order: scope.Order}
	index, err := p.historyIndex.Resolve(t.Context(), p.repo, scope)
	if err != nil {
		t.Fatal(err)
	}
	ids := index.IDs()
	if len(ids) == 0 || scope.Text != "storage" {
		t.Skip("requires commits mentioning storage")
	}
	terms := []gitread.HistoryTerm{{Kind: "提交", Text: "planner"}}
	measure := func(q gitread.Query) ([]string, time.Duration) {
		t.Helper()
		start := time.Now()
		hits, err := p.repo.MatchTerms(t.Context(), q, ids, terms)
		elapsed := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		return hits, elapsed
	}
	for round := range 5 {
		first, second := all, scope
		if round%2 == 1 {
			first, second = second, first
		}
		want, traversal := measure(first)
		got, filtered := measure(second)
		if !slices.Equal(want, got) {
			t.Fatalf("different ordered results, lengths %d and %d", len(want), len(got))
		}
		if round%2 == 1 {
			traversal, filtered = filtered, traversal
		}
		t.Logf("scope %d hits %d traversal %.3f ms filtered %.3f ms", len(ids), len(got), float64(traversal)/1e6, float64(filtered)/1e6)
	}
}

// TestMeasureHistoryLocateTyping measures one complete query-edit command and
// offscreen table frame for each keystroke, after the real history is loaded.
func TestMeasureHistoryLocateTyping(t *testing.T) {
	repo := os.Getenv("XGGIT_BENCH_REPO")
	if repo == "" || os.Getenv("XGGIT_MEASURE_BRANCH_OPERATIONS") != "1" {
		t.Skip("opt-in real repository")
	}
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	// A repository above the automatic limit would otherwise measure only
	// the first 200 rows, even when the benchmark requests a large history.
	a.prefs.HistoryBatch = 0
	readRun(t, a, wait, "repo.open", sourceExample{Path: repo})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	tt := ui.NewTester(a.view, 1100, 720)
	settleKeyboard(tt)
	for _, word := range []string{"storage", "planner"} {
		readRun(t, a, wait, "history.find", historyMenuInput{Page: p.ID(), Mode: "locate", Query: cmdexec.Text("")})
		tt.Frame()
		var first, total time.Duration
		for i := range len(word) {
			query := word[:i+1]
			start := time.Now()
			readRun(t, a, wait, "history.find", historyMenuInput{Page: p.ID(), Mode: "locate", Query: cmdexec.Text(query)})
			tt.Frame()
			elapsed := time.Since(start)
			total += elapsed
			if i == 0 {
				first = elapsed
			}
			got := p.historyFindResults()
			if got.Query() != query {
				t.Fatalf("query %q was not displayed", query)
			}
		}
		// Check every final hit against an exhaustive literal match, outside the
		// timings. Repositories without either term should have an empty list.
		result := p.historyFindResults()
		pattern := regexp.MustCompile("(?i)" + regexp.QuoteMeta(word))
		matches := 0
		for i := range p.timeline.Visible() {
			c := p.timeline.VisibleCommit(i)
			if pattern.MatchString(c.Message) || pattern.MatchString(c.Author) || pattern.MatchString(c.Identity().Committer) || pattern.MatchString(c.OID) {
				if matches >= result.Count() || result.Hit(matches) != (listFindHit{ID: c.OID, Row: i}) {
					t.Fatalf("wrong hit for %q at row %d", word, i)
				}
				matches++
			}
		}
		if matches != result.Count() {
			t.Fatalf("extra hits for %q", word)
		}
		t.Logf("type %s rows %d hits %d first %.3f remaining %.3f total %.3f ms", word, p.timeline.Visible(), p.historyFindResults().Count(), float64(first)/1e6, float64(total-first)/1e6, float64(total)/1e6)
	}
}
