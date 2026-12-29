package app

import (
	"slices"
	"testing"
	"xggit/internal/pagekind"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

const firstOnlyRef = "refs/heads/first-only"

func narrowHistoryFixture(t *testing.T) queryFixture {
	t.Helper()
	f := newQueryFixture(t)
	creationGit(t, f.page.repo.Path, "branch", "first-only", "HEAD^")
	refreshHistoryLoadFixture(t, f.app, f.page)
	readRun(t, f.app, f.wait, "history.filters.clear", cmdexec.Empty{})
	runScope(t, f.app, f.wait, "only", firstOnlyRef, nil)
	return f
}

// The requested and applied modes can both be "selected" but name
// different refs. A canceled edit must not silently widen the traversal.
func TestAppliedHistoryRangeNarrowBranch(t *testing.T) {
	for _, tc := range []struct{ mode, outcome string }{
		{"all", "canceled"}, {"all", "failed"}, {"only", "canceled"}, {"only", "failed"},
	} {
		t.Run(tc.mode+"/"+tc.outcome, func(t *testing.T) {
			f := narrowHistoryFixture(t)
			a, p := f.app, f.page
			first := p.CommitID()
			target := ""
			if tc.mode == "only" {
				target = "refs/heads/" + p.repo.Branch
			}
			git := a.prefs.GitExecutable
			if tc.outcome == "failed" {
				a.prefs.GitExecutable = "/nonexistent/xggit-scope-test"
			}
			change := a.ExecuteUICommand(a.pageExportRequest("history.scope", historyMenuInput{Mode: tc.mode, Target: target}))
			if tc.outcome == "canceled" {
				readRun(t, a, f.wait, "task.cancel", a.cancelArguments(p.jobRefs(a.current())[pageHistorySlot]))
			}
			result := f.wait(change)
			a.prefs.GitExecutable = git
			if result.Status != tc.outcome {
				t.Fatal("unexpected scope outcome", result.Status, result.Error)
			}
			scope := pageReferenceScopeState(p)
			if scope.Applied == nil || scope.Input.Key == scope.Applied.Key || !slices.Equal(scope.Applied.Included, []string{firstOnlyRef}) {
				t.Fatal("missing independent branch selection", scope)
			}
			check := func() {
				t.Helper()
				state := pageReferenceScopeState(p)
				if state.Input.Key != scope.Input.Key || state.Applied == nil || state.Applied.Key != scope.Applied.Key ||
					!slices.Equal(p.historyIndex.IDs(), []string{first}) || !p.historyIndex.Matches(p.repo, p.timeline.Query()) {
					t.Fatal("lost the narrow branch or submitted a draft", state, p.historyIndex.IDs())
				}
				for _, uri := range []string{"xggit://git/commits", "xggit://ui/history/latest"} {
					items := f.object(t, automation.ObjectRequest{Action: "read", URI: uri})["items"].([]any)
					if len(items) != 1 || items[0].(map[string]any)["oid"] != first {
						t.Fatal("unapplied range was inherited", uri, items)
					}
				}
			}
			check()
			f.open(t, "xggit://ui/history/latest", f.state(t)["viewToken"].(string), "history.latest")
			check()
			saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(p)))
			cold := newPage(p.repo, saved.Title, saved.Kind)
			applyPageInputs(cold, saved)
			if q := restoreHistoryQuery(a.current(), cold, saved, 1); !slices.Equal(q.Tips, []string{first}) || cold.timeline.Scope().Key != scope.Input.Key {
				t.Fatal("checkpoint collapsed the applied and requested ranges", q.Tips)
			}
			if tc.mode == "only" {
				readRun(t, a, f.wait, "page.query.retry", cmdexec.Empty{})
				if p.historyIndex.Len() != 2 || !p.timeline.AppliedFilter().Included[target] {
					t.Fatal("explicit retry did not use the interrupted request")
				}
			} else {
				readRun(t, a, f.wait, "history.order", historyMenuInput{Sort: "topo"})
				readRun(t, a, f.wait, "page.refresh", cmdexec.Empty{})
				check()
			}
		})
	}
}

func TestAppliedHistoryRangeFreshTipsAndPaging(t *testing.T) {
	f := narrowHistoryFixture(t)
	a, p := f.app, f.page
	first, second := p.CommitID(), p.repo.Head
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
	creationGit(t, p.repo.Path, "branch", "-f", "first-only", "HEAD")
	before := p.historyIndex
	list := f.object(t, automation.ObjectRequest{Action: "read", URI: "xggit://git/commits"})
	if rows := list["items"].([]any); len(rows) != 2 || rows[0].(map[string]any)["oid"] != second ||
		p.historyIndex != before || p.CommitID() != first {
		t.Fatal("independent read used stale tips or changed the live page")
	}
	hasBadge := func(oid string) bool {
		return slices.ContainsFunc(commitRowBadges(a.current(), oid), func(b refname.Badge) bool { return b.Target == firstOnlyRef })
	}
	if !hasBadge(first) || hasBadge(second) {
		t.Fatal("the read-only query moved the branch badge")
	}
	f.open(t, "xggit://ui/history/latest", f.state(t)["viewToken"].(string), "history.latest")
	index := p.historyIndex
	if index == before || p.CommitID() != second || !p.timeline.More() || p.timeline.Len() != 1 || !slices.Equal(p.timeline.Query().Tips, []string{second}) {
		t.Fatal("latest failed to install a fresh first page", p.timeline.Query().Tips)
	}
	if hasBadge(first) || !hasBadge(second) || !slices.Equal(p.timeline.AppliedRange(p.Kind() == pagekind.File).Resolve(p.repo, a.current().refs, a.current().worktrees).Tips, p.timeline.Query().Tips) {
		t.Fatal("the selected branch badge and the installed traversal disagree")
	}
	readRun(t, a, f.wait, "history.load", historyMenuInput{Mode: "next"})
	if p.historyIndex != index || p.timeline.Len() != 2 || p.timeline.ID(1) != first || p.timeline.More() {
		t.Fatal("continuation lost the newly installed index")
	}
	// Editing the presentation or text must preserve the new starting point.
	readRun(t, a, f.wait, "history.order", historyMenuInput{Sort: "topo"})
	if !slices.Equal(p.historyIndex.IDs(), []string{second, first}) || !slices.Equal(p.timeline.Query().Tips, []string{second}) {
		t.Error("sorting moved the applied range back to the stale sidebar tip")
	}
	readRun(t, a, f.wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("Second")})
	if !slices.Equal(p.historyIndex.IDs(), []string{second}) || !p.historyIndex.Matches(p.repo, p.timeline.Query()) {
		t.Fatal("filtering lost the newly installed branch tip")
	}
	index = p.historyIndex
	readRun(t, a, f.wait, "history.locate", historyMenuInput{Target: second})
	if a.current().current() != p || p.historyIndex != index {
		t.Fatal("the current row was treated as outside the applied range")
	}
	// A later repository observation takes precedence over this location.
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Third")
	creationGit(t, p.repo.Path, "branch", "-f", "first-only", "HEAD")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	if !slices.Equal(p.historyIndex.IDs(), []string{p.repo.Head, second, first}) || !slices.Equal(p.timeline.Query().Tips, []string{p.repo.Head}) {
		t.Fatal("a newer repository observation did not replace the located tips")
	}
}

func TestAppliedHistoryRangeContinuationGuards(t *testing.T) {
	f := narrowHistoryFixture(t)
	s, p := f.app.current(), f.page
	plan, err := f.app.prepareHistoryRead(s, p, nil, true, false)
	if err != nil || !plan.sourceCurrent() {
		t.Fatal("continuation did not capture the installed range", err)
	}
	index, tips := p.historyIndex, p.timeline.Query().Tips
	p.historyIndex = nil
	if plan.sourceCurrent() {
		t.Fatal("accepted a replaced index")
	}
	{
		nextQuery := p.timeline.Query()
		p.historyIndex, nextQuery.Tips = index, []string{p.repo.Head}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if plan.sourceCurrent() {
		t.Fatal("accepted different installed tips")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = tips
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	for i := range s.refs {
		if s.refs[i].Name == firstOnlyRef {
			s.refs[i].OID = p.repo.Head
		}
	}
	if plan.sourceCurrent() {
		t.Fatal("accepted new metadata for the selected branch")
	}
}

func TestAppliedHistoryRangeMetadataPublication(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	head := p.repo.Head
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "New tip")
	out := f.object(t, automation.ObjectRequest{Action: "read", URI: "xggit://ui/history/latest"})
	next := out["items"].([]any)[0].(map[string]any)["oid"].(string)
	if next == head || p.repo.Head != head || a.current().repo.Head != head || p.CommitID() != head {
		t.Fatal("a read-only query must see the new tip without publishing it")
	}
	result := readRun(t, a, f.wait, "history.latest", cmdexec.Empty{})
	facts := presentationFacts(result, "history.location.applied")
	if len(facts) != 1 || feature.LifecycleFact.In(facts[0].Before) == nil || feature.LifecycleFact.In(facts[0].After) == nil ||
		feature.LifecycleFact.In(facts[0].Before).Head != head || feature.LifecycleFact.In(facts[0].After).Head != next ||
		feature.LifecycleFact.In(facts[0].After).Operation != "history.latest" || p.repo.Head != next ||
		a.current().repo.Head != next || p.CommitID() != next || !p.historyIndex.Matches(p.repo, p.timeline.Query()) {
		t.Fatal("the location receipt, repository and index must agree on HEAD")
	}
	// Re-reading identical metadata does not replace the repository descriptor.
	repo := p.repo
	again := readRun(t, a, f.wait, "history.latest", cmdexec.Empty{})
	facts = presentationFacts(again, "history.location.applied")
	if len(facts) != 1 || feature.LifecycleFact.In(facts[0].After) != nil || p.repo != repo {
		t.Fatal("unchanged metadata was published again")
	}
}

func TestAppliedHistoryRangeEmptyLocationPreservesMetadata(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	creationGit(t, p.repo.Path, "branch", "first-only", "HEAD")
	refreshHistoryLoadFixture(t, a, p)
	runScope(t, a, f.wait, "only", firstOnlyRef, nil)
	readRun(t, a, f.wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("Second")})
	version, index, previous := p.historyRefsVersion(a.current()), p.historyIndex, p.displayedReading()
	creationGit(t, p.repo.Path, "branch", "-f", "first-only", "HEAD^")
	result := f.wait(a.ExecuteUICommand(a.pageCommandRequest("history.latest", "{}")))
	if result.Status != "failed" || len(presentationFacts(result, "history.location.applied")) != 0 ||
		p.historyRefsVersion(a.current()) != version || p.historyIndex != index || p.displayedReading() != previous {
		t.Fatal("an empty result partially replaced the installed range", result.Status, result.Error)
	}
}

func TestAppliedHistoryRangeFilterDoesNotSubmitBranchDraft(t *testing.T) {
	f := narrowHistoryFixture(t)
	a, p := f.app, f.page
	change := a.ExecuteUICommand(a.pageExportRequest("history.scope", historyMenuInput{Mode: "all"}))
	readRun(t, a, f.wait, "task.cancel", a.cancelArguments(p.jobRefs(a.current())[pageHistorySlot]))
	if got := f.wait(change); got.Status != "canceled" {
		t.Fatal(got.Status, got.Error)
	}
	before := a.commands.Len()
	f.call(t, "cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{
		Scope: "filter", Action: "set", Expr: cmdexec.Text("/message Second"),
	}}, 5000, "")
	f.command(t, before, "history.search")
	if p.historyIndex.Len() != 0 || p.timeline.ReferenceMode() != "all" || !p.timeline.AppliedFilter().Included[firstOnlyRef] {
		t.Fatal("editing a filter widened the active branch selection")
	}
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	if p.historyIndex.Len() != 1 || !p.timeline.AppliedFilter().Included[firstOnlyRef] || p.CommitSubject() != "First" {
		t.Fatal("clearing the filter lost the applied branch")
	}
}

func TestAppliedHistoryRangeOrderFailure(t *testing.T) {
	f := narrowHistoryFixture(t)
	a, p := f.app, f.page
	old, index := p.timeline.Query().Order, p.historyIndex
	git := a.prefs.GitExecutable
	a.prefs.GitExecutable = "/nonexistent/xggit-order-test"
	r := a.ExecuteUICommand(a.pageExportRequest("history.order", historyMenuInput{Sort: "topo"}))
	if r.Status != "accepted" || p.timeline.Query().Order != old || p.queries.Requested() == nil || p.queries.Requested().Query.Order != "topo" {
		t.Error("pending order must be separate from the installed traversal")
	}
	got := f.wait(r)
	a.prefs.GitExecutable = git
	if got.Status != "failed" || len(presentationFacts(got, "reading.configuration.applied")) != 0 ||
		p.timeline.Query().Order != old || p.historyIndex != index || !index.Matches(p.repo, p.timeline.Query()) {
		t.Fatal("failed sort detached the current query from the installed index")
	}
	readRun(t, a, f.wait, "page.query.retry", cmdexec.Empty{})
	if p.timeline.Query().Order != "topo" || !p.historyIndex.Matches(p.repo, p.timeline.Query()) {
		t.Fatal("retry did not install the requested order")
	}
}

func TestAppliedHistoryRangeLateLocation(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	creationGit(t, p.repo.Path, "branch", "first-only", "HEAD^")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, f.wait, "todo.open", cmdexec.Empty{})
	origin := a.current().current()
	r := a.ExecuteUICommand(a.pageCommandRequest("history.latest", "{}"))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	deliver := receiveProfileCallback(t, f.queue)
	readRun(t, a, f.wait, "history.scope", historyMenuInput{Page: p.ID(), Mode: "only", Target: firstOnlyRef})
	index := p.historyIndex
	deliver()
	done := f.wait(mustUICommandResult(t, a, r.RequestID))
	if done.Status != "canceled" || len(presentationFacts(done, "history.location.applied")) != 0 ||
		a.current().current() != origin || p.historyIndex != index || index.Len() != 1 || !p.timeline.AppliedFilter().Included[firstOnlyRef] {
		t.Fatal("late first-page result overwrote a newer branch choice", done.Status, done.Error)
	}
}

func TestAppliedHistoryRangeLateMetadata(t *testing.T) {
	f := narrowHistoryFixture(t)
	a, p := f.app, f.page
	index := p.historyIndex
	req := a.ExecuteUICommand(a.pageCommandRequest("history.latest", "{}"))
	if req.Status != "accepted" {
		t.Fatal(req.Status, req.Error)
	}
	deliver := receiveProfileCallback(t, f.queue)
	creationGit(t, p.repo.Path, "branch", "-f", "first-only", "HEAD")
	refreshHistoryLoadFixture(t, a, p)
	deliver()
	done := f.wait(mustUICommandResult(t, a, req.RequestID))
	if done.Status != "failed" || len(presentationFacts(done, "history.location.applied")) != 0 ||
		p.historyIndex != index || p.CommitSubject() != "First" {
		t.Fatal("location crossed a newer reference observation", done.Status, done.Error)
	}
}

func TestAppliedHistoryRangeDetachedAndFixed(t *testing.T) {
	repo := &gitread.Repo{Head: "head"}
	s := &session{refs: []gitread.Ref{{Name: "kept", OID: "new"}, {Name: "hidden", OID: "other"}}}
	p := newPage(repo, "history", "history")
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{"old"}, Filters: []gitread.HistoryFilter{{Path: "source"}}})
	p.timeline = p.timeline.WithAppliedFilter(&filterState{ReferenceMode: "selected", Included: map[string]bool{"kept": true, "hidden": true}, Hidden: map[string]bool{"hidden": true}})
	frozen := p.timeline.AppliedRange(p.Kind() == pagekind.File)
	{
		nextAppliedFilter := p.timeline.AppliedFilter()
		delete(nextAppliedFilter.Included, "kept")
		p.timeline = p.timeline.WithAppliedFilter(nextAppliedFilter)
	}
	{
		nextAppliedFilter := p.timeline.AppliedFilter()
		delete(nextAppliedFilter.Hidden, "hidden")
		p.timeline = p.timeline.WithAppliedFilter(nextAppliedFilter)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Filters[0].Path = "draft"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if q := frozen.Resolve(repo, s.refs, s.worktrees); !slices.Equal(q.Tips, []string{"new"}) || q.Filters[0].Path != "source" {
		t.Fatal("background traversal borrowed mutable page fields", q)
	}
	p.installPageState(p.WithKind("file"))
	if q := p.timeline.AppliedRange(p.Kind() == pagekind.File).Resolve(repo, s.refs, s.worktrees); !slices.Equal(q.Tips, []string{"old"}) {
		t.Fatal("file traversal lost its fixed tip", q.Tips)
	}
	p.State, p.timeline = p.WithKind("history"), p.timeline.WithReferenceMode("selected").WithAppliedFilter(nil)
	{
		nextIncluded := p.timeline.Included()
		nextIncluded["kept"] = true
		p.timeline = p.timeline.WithIncluded(nextIncluded)
	}
	if q := p.timeline.AppliedRange(p.Kind() == pagekind.File).Resolve(repo, s.refs, s.worktrees); !slices.Equal(q.Tips, []string{"new"}) {
		t.Fatal("legacy range failed to use its saved names", q.Tips)
	}
}
