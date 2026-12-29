package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
)

func manyVisitTips(count int) []string {
	tips := make([]string, count)
	for i := range tips {
		tips[i] = fmt.Sprintf("%040x", i+1)
	}
	return tips
}

func TestNavigationFrozenTipsKeepExactQueryAndDetachLiveState(t *testing.T) {
	_, s, p := selectionFixture(t, 8, 40)
	n := &s.navigation
	*n = navigation{}
	tips := manyVisitTips(largeVisitTips)
	different := slices.Clone(tips)
	different[len(different)/2], different[len(different)/2+1] = different[len(different)/2+1], different[len(different)/2]
	push := func(k int, applied []string) {
		p.timeline = p.timeline.WithRow(k)
		p.installPageState(p.WithCommit(p.timeline.Commits()[k]))
		{
			nextQuery := p.timeline.Query()
			nextQuery.Tips = slices.Clone(applied)
			p.timeline = p.timeline.WithQuery(nextQuery)
		}
		p.queries = history.RestoreQueries(&QueryFailure{Query: gitread.Query{Tips: slices.Clone(different)}, Status: "failed"}, &QueryFailure{Query: p.timeline.Query().Clone(), Status: "applied"})
		*n = pushVisit(*n, currentVisit(p))
	}
	push(0, tips)
	push(1, []string{tips[0]})
	push(2, tips)
	push(3, different)
	if n.Len() != 4 {
		t.Fatal("lost visits", n.Len())
	}
	first, repeated, changed := n.At(0), n.At(2), n.At(3)
	shared := &first.Saved.Query.Tips[0]
	for _, ids := range [][]string{first.Query.Tips, first.Saved.RequestedQuery.Query.Tips, repeated.Query.Tips, repeated.Saved.Query.Tips, repeated.Saved.RequestedQuery.Query.Tips} {
		if &ids[0] != shared || !slices.Equal(ids, tips) || len(ids) != cap(ids) {
			t.Fatal("missing exact shared snapshot")
		}
	}
	if &changed.Query.Tips[0] == shared || !slices.Equal(changed.Query.Tips, different) || !slices.Equal(first.Saved.FailedQuery.Query.Tips, different) {
		t.Fatal("different tip order lost")
	}
	before, err := json.Marshal(captureTrail(s))
	if err != nil {
		t.Fatal(err)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips[1] = "live"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	requested, failure := p.queries.Requested(), p.queries.Failed()
	requested.Query.Tips[1] = "request"
	failure.Query.Tips[1] = "failed"
	p.queries = history.RestoreQueries(failure, requested)
	window := restoreHistoryWindow(p, first, navigator.ReturnPlan{BuildWindow: true})
	p.installTimeline(p.timeline.WithVisitWindow(window))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips[1] = "restored"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	applyPageInputs(p, *repeated.Saved)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips[2] = "input"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	requested = p.queries.Requested()
	requested.Query.Tips[2] = "input request"
	p.queries = history.RestoreQueries(p.queries.Failed(), requested)
	after, err := json.Marshal(captureTrail(s))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("live query changed the saved trail", err)
	}
}

func TestNavigationFrozenTipsWorkspaceAndCatalogRoundTrip(t *testing.T) {
	const total = largeVisitTips + 7
	makePage := func(id, path string) savedPage {
		return savedPage{PageID: id, Path: path, Query: gitread.Query{Tips: manyVisitTips(total)}, RequestedQuery: &QueryFailure{Query: gitread.Query{Tips: manyVisitTips(total)}, Status: "interrupted"}, FailedQuery: &QueryFailure{Query: gitread.Query{Tips: manyVisitTips(total)}, Status: "failed"}}
	}
	pages := []savedPage{makePage("one", "A"), makePage("two", "A"), makePage("one", "A"), makePage("one", "B"), makePage("one", "B"), {PageID: "one", Path: "B", Query: gitread.Query{Tips: []string{}}, RequestedQuery: &QueryFailure{}}}
	pages[4].Query.Tips[50] = pages[4].Query.Tips[51]
	state := workspaceState{Version: 2, Sessions: []savedSession{{Trail: savedTrail{Index: 2, Visits: pages}}}}
	before, err := state.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded workspaceState
	if err := decoded.UnmarshalJSON(before); err != nil {
		t.Fatal(err)
	}
	clone, err := cloneCatalogReading(state.Sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	check := func(s savedSession) {
		t.Helper()
		trail := s.Trail
		v := trail.Visits
		if len(v) != 6 || trail.Index != 2 || &v[0].Query.Tips[0] != &v[2].Query.Tips[0] ||
			&v[0].Query.Tips[0] != &v[2].FailedQuery.Query.Tips[0] || &v[0].Query.Tips[0] == &v[1].Query.Tips[0] ||
			&v[2].Query.Tips[0] == &v[3].Query.Tips[0] || &v[3].Query.Tips[0] == &v[4].Query.Tips[0] ||
			v[4].Query.Tips[50] == v[4].RequestedQuery.Query.Tips[50] || v[5].Query.Tips == nil || v[5].RequestedQuery.Query.Tips != nil {
			t.Fatal("page, worktree, duplicate or empty tips conflated")
		}
		roundtrip, err := (workspaceState{Version: 2, Sessions: []savedSession{s}}).MarshalJSON()
		if err != nil || !bytes.Equal(before, roundtrip) {
			t.Fatal("wire record changed", err)
		}
	}
	pages[0].Query.Tips[0] = "changed"
	check(decoded.Sessions[0])
	check(clone)
	wire := encodeState(decoded)
	wire.Sessions[0].Trail.Visits[0].Query.Tips[0] = "edited"
	if wire.Sessions[0].Trail.Visits[2].Query.Tips[0] == "edited" {
		t.Fatal("mutable DTO fields share storage")
	}
	check(decoded.Sessions[0])
}

func TestNavigationFrozenTipsHistoryCommandsAfterRestore(t *testing.T) {
	a, _, _, _ := catalogActivationFixture(t)
	queue := fileSelectionQueue(a)
	wait := waitReadQueue(a, queue, t)
	dir := t.TempDir()
	git := func(stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-qb", "summaries")
	importSummaryHistory(t, dir, 2100)
	var commands strings.Builder
	for i, id := range strings.Fields(git("", "rev-list", "--max-count=151", "HEAD")) {
		fmt.Fprintf(&commands, "create refs/tags/history-%03d %s\n", i, id)
	}
	git(commands.String(), "update-ref", "--stdin")
	a.prefs.AutoHistoryLimit = 100000
	a.prefs.HistoryBatch = 200
	run := func(id string, args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, id, args) }
	run("repo.open", sourceExample{Path: dir})
	s := a.current()
	p := s.current()
	runScope(t, a, wait, "only", "refs/heads/summaries", nil)
	runScope(t, a, wait, "all", "", nil)
	if len(p.timeline.Query().Tips) < largeVisitTips || p.timeline.Len() != 2100 {
		t.Fatal("expected the large applied scope", len(p.timeline.Query().Tips), p.timeline.Len())
	}
	tips := slices.Clone(p.timeline.Query().Tips)
	first, last := p.timeline.ID(99), p.timeline.ID(1900)
	for _, oid := range []string{first, last} {
		run("history.select", historyChoiceInput{Mode: "replace", Commits: []string{oid}, Cursor: oid})
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted"))
	saved := (workspaceState{Version: 2, Sessions: []savedSession{captureSessionReading(s)}})
	raw, err := saved.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var restored workspaceState
	if err := restored.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	restoreTrail(s, restored.Sessions[0].Trail)
	n := s.navigation.Len()
	index := s.navigation.Index()
	if index <= 0 || s.navigation.At(index).Commit.OID != last || s.navigation.At(index-1).Commit.OID != first {
		t.Fatal("unexpected trail", n, index)
	}
	for _, step := range []struct {
		command, target string
		position        int
	}{{"navigation.back", first, index - 1}, {"navigation.forward", last, index}} {
		run(step.command, cmdexec.Empty{})
		if s.current() != p || p.CommitID() != step.target || p.SummaryOnly() || p.timeline.Draft().Text() != "unsubmitted" || !slices.Equal(p.timeline.Query().Tips, tips) || s.navigation.Index() != step.position || s.navigation.Len() != n {
			t.Fatalf("lost reading for %s, visits=%d current=%d tips=%d draft=%t detail=%t", step.command, s.navigation.Len(), s.navigation.Index(), len(p.timeline.Query().Tips), p.timeline.Draft().Text() == "unsubmitted", p.CommitID() == step.target)
		}
	}

	// Reopening first publishes the dormant page, then replaces the same
	// stop when its saved history has been read. Neither step should split
	// equal frozen tips into one large array per trip through repo.open.
	for range 2 {
		run("repo.close", cmdexec.Address{Repository: s.repo.Identity()})
		run("repo.open", sourceExample{Path: dir})
		s = a.current()
		p = s.current()
		a.maintainPageRestores()
		for p.restoring() || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.statsJob.Busy || s.moduleJob.Busy {
			fileSelectionApply(t, queue)
		}
		if !primaryPageReady(p) || p.CommitID() != last || p.SummaryOnly() || p.timeline.Draft().Text() != "unsubmitted" || !slices.Equal(tips, p.timeline.Query().Tips) || s.navigation.Index() != index || s.navigation.Len() != n {
			t.Fatal("reopen lost the current destination or trail")
		}
		stops := make([]visit, 0, s.navigation.Len())
		for _, v := range s.navigation.All() {
			stops = append(stops, v)
		}
		shared := &stops[index-1].Saved.Query.Tips[0]
		end := stops[index]
		if &end.Query.Tips[0] != shared || &end.Saved.Query.Tips[0] != shared || end.Saved.RequestedQuery == nil || &end.Saved.RequestedQuery.Query.Tips[0] != shared {
			t.Fatal("restoring the last stop duplicated unchanged tips")
		}
	}
}

func TestNavigationColdStopLeavesRestoreSourceUntouched(t *testing.T) {
	_, s, p := selectionFixture(t, 3, 40)
	tips := manyVisitTips(largeVisitTips)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = slices.Clone(tips)
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.installPageState(p.WithCommit(p.timeline.Commits()[0]))
	n := &s.navigation
	*n = navigation{}
	*n = pushVisit(*n, currentVisit(p))
	prior := n.At(0).Saved.Query.Tips
	saved := capturePage(p)
	saved.Commit = p.timeline.ID(1)
	saved.RequestedQuery = &QueryFailure{Query: saved.Query.Clone(), Status: "applied"}
	saved.FailedQuery = &QueryFailure{Query: saved.Query.Clone(), Status: "failed"}
	original, requested, failed := &saved.Query.Tips[0], &saved.RequestedQuery.Query.Tips[0], &saved.FailedQuery.Query.Tips[0]
	p.awaitRestore(&saved)
	cold := navigationSnapshot(p)
	*n = pushVisit(*n, cold)
	if &saved.Query.Tips[0] != original || &cold.Saved.Query.Tips[0] != original || &saved.RequestedQuery.Query.Tips[0] != requested || &saved.FailedQuery.Query.Tips[0] != failed {
		t.Fatal("rebound the source of a pending restore")
	}
	saved.Query.Tips[0] = "changed"
	saved.RequestedQuery.Query.Tips[0] = "request changed"
	saved.FailedQuery.Query.Tips[0] = "failure changed"
	stop := n.At(n.Index())
	for _, ids := range [][]string{stop.Query.Tips, stop.Saved.Query.Tips, stop.Saved.RequestedQuery.Query.Tips, stop.Saved.FailedQuery.Query.Tips} {
		if &ids[0] != &prior[0] || !slices.Equal(ids, tips) {
			t.Fatal("cold visit shares changed input")
		}
	}
	p.primary = p.primary.Begin(primaryTarget{saved: &saved, unverified: true}, p.primaryJob.Seq)
	another := freezeVisit(*n, navigationSnapshot(p))
	if another.Saved.Query.Tips[0] != "changed" || another.Saved.RequestedQuery.Query.Tips[0] != "request changed" || another.Saved.FailedQuery.Query.Tips[0] != "failure changed" {
		t.Fatal("distinct restored queries were coalesced")
	}
}
