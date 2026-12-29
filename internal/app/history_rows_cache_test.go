package app

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/historyrow"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestHistoryRowsCacheReusesValuesAcrossNativeUnmount(t *testing.T) {
	a, s, p := selectionFixture(t, 4, 40)
	other := newPage(p.repo, "outside", "artifact")
	s.pages.Append(other)
	p.timeline = p.timeline.WithRow(0)
	var rendered historyFrame
	tester := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		if s.current() == p {
			a.historyView(c, s, p)
			rendered = a.projectHistory(c, s, p)
		}
		a.endWorkspaceFrame(c)
	}, 1100, 500)
	first, sampledAt := rendered, time.Now().Truncate(time.Minute)
	activate := func(target *page) {
		t.Helper()
		result := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: target.ID()}))))
		if result.Status != "completed" {
			t.Fatal(result)
		}
		tester.Frame()
	}
	sameRows := func(left, right historyFrame) bool {
		return reflect.ValueOf(left.rows).Pointer() == reflect.ValueOf(right.rows).Pointer()
	}
	activate(other)
	if _, ok := a.historyUI.Reading(first.scene); ok || a.historyRows.Len() != 1 {
		t.Fatal("unmount should release the native pane and retain the detached rows")
	}
	activate(p)
	if !rendered.model.Row(0).Focused || time.Now().Truncate(time.Minute).Equal(sampledAt) && !sameRows(first, rendered) {
		t.Fatal("returning to history lost its cached rows or graph focus")
	}
	first, sampledAt = rendered, time.Now().Truncate(time.Minute)
	p.timeline = p.timeline.WithRow(1)
	tester.Frame()
	if rendered.model.Row(0).Focused || !rendered.model.Row(1).Focused ||
		time.Now().Truncate(time.Minute).Equal(sampledAt) && !sameRows(first, rendered) {
		t.Fatal("cursor change must update the graph focus independently")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind, nextQuery.Text = "提交", "subject"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	tester.Frame()
	if sameRows(first, rendered) || len(rendered.model.Row(0).SubjectMatches) == 0 {
		t.Fatal("applied search must rebuild matching rows")
	}
	filtered, sampledAt := rendered, time.Now().Truncate(time.Minute)
	find := func(args historyMenuInput) {
		t.Helper()
		args.Page = p.ID()
		result := a.ExecuteUICommand(a.pageCommandRequest("history.find", string(cmdexec.EncodeArgs(args))))
		if result.Status != "completed" {
			t.Fatal(result)
		}
		tester.Frame()
		if time.Now().Truncate(time.Minute).Equal(sampledAt) && !sameRows(filtered, rendered) {
			t.Fatal("locate mode or text rebuilt the history row cache")
		}
	}
	find(historyMenuInput{Mode: "locate", Query: cmdexec.Text("ject")})
	row := rendered.model.Row(0)
	if got := row.SubjectMatches; len(got) != 1 || got[0].Start != strings.Index(row.Subject, "ject") {
		t.Fatal("locate did not replace the applied search highlight", got)
	}
	find(historyMenuInput{Query: cmdexec.Text("missing")})
	if got := rendered.model.Row(0).SubjectMatches; len(got) != 0 {
		t.Fatal("locate retained highlights for an old query", got)
	}
	find(historyMenuInput{Mode: "filter"})
	if got := rendered.model.Row(0).SubjectMatches; !reflect.DeepEqual(got, filtered.model.Row(0).SubjectMatches) {
		t.Fatal("filter mode did not restore the applied search highlight", got)
	}
	first = rendered
	s.refs = append(s.refs, gitread.Ref{Kind: "branch", Name: "refs/heads/topic", OID: p.timeline.ID(0)})
	tester.Frame()
	if sameRows(first, rendered) || len(rendered.model.Row(0).Badges) == len(first.model.Row(0).Badges) {
		t.Fatal("new references must update cached badges")
	}
	first = rendered
	p.primaryJob.Seq++
	tester.Frame()
	if sameRows(first, rendered) || first.model.Values().Projection == rendered.model.Values().Projection {
		t.Fatal("a refreshed history generation must replace the cached projection")
	}
}

func TestHistoryRowsCacheKeepsOldGenerationAfterReplacement(t *testing.T) {
	a, s, p := selectionFixture(t, 3, 40)
	{
		nextCommits := p.timeline.Commits()
		nextCommits[0].Parents = []string{nextCommits[1].OID}
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	p.timeline = p.timeline.WithRow(0)
	var frame historyFrame
	tester := ui.NewTester(func(c *ui.Context) {
		frame = a.projectHistory(c, s, p)
	}, 1100, 500)
	first := frame.rows
	old := first.Commit(0)
	id := old.OID
	old.Parents[0] = "external"
	if first.Commit(0).Parents[0] == "external" || p.timeline.Graph().Rows[0].Commit.Parents[0] == "external" {
		t.Fatal("caller can mutate published ancestry")
	}
	p.timeline = p.timeline.WithCommits([]gitread.Commit{{OID: "replacement", Message: "new"}})
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	p.timeline = p.timeline.WithRow(0)
	p.primaryJob.Seq++
	tester.Frame()
	if first.OID(0) != id || frame.rows.OID(0) != "replacement" {
		t.Fatal("native snapshot changed across graph replacement")
	}
	if i, ok := first.Index(id); !ok || i != 0 {
		t.Fatal("original index did not survive refresh")
	}
	if _, ok := frame.rows.Index(id); ok {
		t.Fatal("new graph retained old index")
	}
}

func TestHistoryLineageUsesCompleteCommitOrder(t *testing.T) {
	commits := []gitread.Commit{{OID: "tip", Parents: []string{"middle"}}, {OID: "middle", Parents: []string{"root"}}, {OID: "root"}}
	canonical := graph.IndexRows(graph.BuildPublished(commits, nil).Rows)
	complete := history.NewLineage(commits, canonical, graph.Layout{})
	if !complete.Uses(canonical) {
		t.Fatal("full index was duplicated")
	}
	for _, rows := range [][]gitread.Commit{
		{commits[0], commits[2]},
		{commits[2], commits[1], commits[0]},
		{{OID: "other"}, commits[1], commits[2]},
	} {
		visible := graph.IndexRows(graph.BuildPublished(rows, nil).Rows)
		got := history.NewLineage(commits, visible, graph.Layout{})
		if got.Uses(visible) || !got.MatchesOrder(commits) || !reflect.DeepEqual(got.Related("middle"), complete.Related("middle")) {
			t.Fatal("folded or unrelated index changed ancestry", visible)
		}
	}
}

func TestHistoryLineageMatchesBothWalksAcrossWindows(t *testing.T) {
	rng := rand.New(rand.NewSource(587))
	for sample := range 48 {
		cs := make([]gitread.Commit, 12+rng.Intn(82))
		for i := range cs {
			cs[i].OID = fmt.Sprint(i)
			for range rng.Intn(4) {
				// Include repeated parents and missing parents beyond the window.
				cs[i].Parents = append(cs[i].Parents, fmt.Sprint(i+1+rng.Intn(len(cs)-i)))
			}
		}
		if sample%2 != 0 {
			rng.Shuffle(len(cs), func(i, j int) { cs[i], cs[j] = cs[j], cs[i] })
		}
		layout := graph.BuildPublished(cs, nil)
		lineage := history.NewLineage(cs, graph.IndexRows(layout.Rows), layout)
		if sample%2 == 0 && (!lineage.Ordered() || lineage.HasParents() || lineage.HasChildren()) {
			t.Fatal("copied the adjacency lists of an ordered graph", sample)
		}
		reference := history.NewLineage(cs, nil, graph.Layout{})
		for i := range cs {
			id := cs[i].OID
			if got, want := lineage.Related(id), reference.Related(id); !slices.Equal(got, want) {
				t.Fatalf("sample %d cursor %d: %v != %v", sample, i, got, want)
			}
		}
		if lineage.Related("missing") != nil {
			t.Fatal("unknown cursor produced a highlight")
		}
	}
}

func TestHistoryLineageRejectsStaleOrIncompleteLinks(t *testing.T) {
	cs := []gitread.Commit{{OID: "merge", Parents: []string{"main", "side"}}, {OID: "main", Parents: []string{"base"}}, {OID: "side", Parents: []string{"base"}}, {OID: "base"}}
	assertFallback := func(layout graph.Layout, commits []gitread.Commit, want []uint8) {
		t.Helper()
		lineage := history.NewLineage(commits, graph.IndexRows(layout.Rows), layout)
		if got := lineage.Related("merge"); lineage.Ordered() || !slices.Equal(got, want) {
			t.Fatalf("accepted incompatible links or lost parents: %v, want %v", got, want)
		}
	}
	layout := graph.BuildPublished(cs, nil)
	replaced := slices.Clone(cs)
	replaced[0].Parents = []string{"main"}
	assertFallback(layout, replaced, []uint8{3, 1, 0, 1})
	assertFallback(graph.BuildPublished(cs, map[string]bool{"merge": true}), cs, []uint8{3, 1, 1, 1})
	shuffled := []gitread.Commit{cs[3], cs[1], cs[0], cs[2]}
	assertFallback(graph.BuildPublished(shuffled, nil), shuffled, []uint8{1, 1, 3, 1})
	repeated := append(slices.Clone(cs), cs[3])
	assertFallback(graph.BuildPublished(repeated, nil), repeated, []uint8{3, 1, 1, 0, 1})
}

func TestHistoryRowsCacheLimitsAndPrunesOwners(t *testing.T) {
	var a App
	appendEntry := func(owner history.RowOwner, rows int) {
		a.historyRows.Frame(history.RowSource{Owner: owner, Key: strconv.Itoa(rows)}, history.State{}, history.RowProjection{}, func() (historyview.Snapshot, *historyrow.Document) {
			return historyview.New(historyview.Values{}, make([]historyview.Row, rows), historyview.Style{}, nil, nil), &historyrow.Document{}
		})
	}
	for instance := uint64(1); instance <= history.CachePages; instance++ {
		appendEntry(history.RowOwner{Epoch: 1, Instance: instance}, 1)
	}
	appendEntry(history.RowOwner{Epoch: 1, Instance: 1}, 1)
	appendEntry(history.RowOwner{Epoch: 2, Instance: 5}, 1)
	entries := &a.historyRows
	if entries.Len() != history.CachePages || entries.Owner(0).Instance != 3 || entries.Owner(2).Instance != 1 {
		t.Fatal("capacity should evict the least recently used page")
	}
	owner := history.RowOwner{Epoch: 2, Instance: 5}
	p := &page{commandInstance: owner.Instance}
	s := &session{commandEpoch: owner.Epoch, pages: workspacenav.Of(p)}
	a.sessions = workspacenav.Of(s)
	a.pruneHistoryRows()
	if a.historyRows.Len() != 1 || a.historyRows.Owner(0) != owner {
		t.Fatal("closed repositories must release their cached projections")
	}
	s.pages = workspacenav.Tabs[*page]{}
	a.pruneHistoryRows()
	if a.historyRows.Len() != 0 {
		t.Fatal("closed pages must release their cached projections")
	}

	s.pages = workspacenav.Of(p)
	appendEntry(history.RowOwner{Epoch: 2, Instance: 6}, 3)
	appendEntry(owner, history.CacheRows-2)
	if a.historyRows.Len() != 1 || a.historyRows.Owner(0) != owner {
		t.Fatal("retained pages must fit the total row budget")
	}
	appendEntry(owner, history.CacheRows+1)
	a.historyMount.page = p
	a.pruneHistoryRows()
	if a.historyRows.Len() != 1 {
		t.Fatal("oversized current history should still reuse its own frames")
	}
	a.historyMount.page = nil
	a.pruneHistoryRows()
	if a.historyRows.Len() != 0 {
		t.Fatal("oversized history must be released when unmounted")
	}
}

func TestParkedHistoryRowsRequireSameLiveGraph(t *testing.T) {
	a, s, p := selectionFixture(t, 1, 40)
	p.timeline = p.timeline.WithCommits(make([]gitread.Commit, history.CacheRows+1))
	{
		nextCommits := p.timeline.Commits()
		for i := range nextCommits {
			nextCommits[i].OID = fmt.Sprintf("%040x", i+1)
		}
		p.timeline = p.timeline.WithCommits(nextCommits)
	}

	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	tester := ui.NewTester(func(c *ui.Context) { a.projectHistory(c, s, p) }, 920, 550)
	checkParked := func(want bool) {
		t.Helper()
		a.pruneHistoryRows()
		if got := a.historyRows.Len() == 1; got != want {
			t.Fatalf("parked %t, want %t", got, want)
		}
	}
	checkParked(true)
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	checkParked(false)
	tester.Frame()
	checkParked(true)
	s.refs = make([]gitread.Ref, history.ParkedRefs+1)
	checkParked(false)
	s.refs = nil
	tester.Frame()
	checkParked(true)
	// A background repository keeps its reading and command indexes but
	// must not retain the parked table of the formerly visible history.
	projection, rows := historyProjectionToken(p), p.timeline.ReadingRowsToken(p.commandInstance)
	other := &session{commandEpoch: s.commandEpoch + 1}
	a.sessions.Append(other)
	a.sessions.Select(other)
	checkParked(false)
	if historyProjectionToken(p) != projection || p.timeline.ReadingRowsToken(p.commandInstance) != rows {
		t.Fatal("releasing the table invalidated the background page")
	}
	a.sessions.Select(s)
	tester.Frame()
	checkParked(true)
	s.pages = workspacenav.Tabs[*page]{}
	checkParked(false)
}
