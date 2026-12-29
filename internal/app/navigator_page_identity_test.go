package app

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/searchread"
)

func TestPageTargetsUseSemanticFields(t *testing.T) {
	r := &gitread.Repo{Common: "/repo/.git", Path: "/repo"}
	oid := strings.Repeat("a", 64)
	other := strings.Repeat("b", 64)
	p := newPage(r, "tag", "tag")
	p.nameTag("refs/tags/a")
	p.installPageState(p.WithRevision(oid))
	first := pageIdentityFor(p).Key
	p.installPageState(p.WithTitle("renamed label"))
	p.timeline = p.timeline.WithRow(99)
	p.installPageState(p.WithPreview(2))
	if pageIdentityFor(p).Key != first {
		t.Fatal("reading changed tag")
	}
	p.nameTag("refs/tags/b")
	if pageIdentityFor(p).Key == first {
		t.Fatal("tag aliases collided")
	}
	p.nameTag("refs/tags/a")
	p.installPageState(p.WithRevision(other))
	if pageIdentityFor(p).Key == first {
		t.Fatal("moved tag object collided")
	}
	p = newPage(r, "stash", "stash")
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = oid
		p.installPageState(p.WithCommit(updatedCommit))
	}
	first = pageIdentityFor(p).Key
	p.info = p.info.WithPart(2)
	p.installPageState(p.WithComparison(gitread.Comparison{Old: other, New: oid}))
	if pageIdentityFor(p).Key != first {
		t.Fatal("stash part became another target")
	}
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = other
		p.installPageState(p.WithCommit(updatedCommit))
	}
	if pageIdentityFor(p).Key == first {
		t.Fatal("stash objects collided")
	}
	p = newPage(r, "artifact", "artifact")
	p.fileBody = p.fileBody.WithArtifact("diff", p.fileBody.ArtifactName())
	p.installPageState(p.WithComparison(gitread.Comparison{Old: other, New: oid}))
	first = pageIdentityFor(p).Key
	p.fileBody = p.fileBody.WithArtifact("patch", p.fileBody.ArtifactName())
	if pageIdentityFor(p).Key == first {
		t.Fatal("diff/patch collided")
	}
	p.fileBody = p.fileBody.WithArtifact("mail-patch", p.fileBody.ArtifactName())
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = oid
		p.installPageState(p.WithCommit(updatedCommit))
	}
	first = pageIdentityFor(p).Key
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = other
		p.installPageState(p.WithCommit(updatedCommit))
	}
	if pageIdentityFor(p).Key == first {
		t.Fatal("mail patch commits collided")
	}
	p = newPage(r, "compare", "compare")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: other, New: oid}))
	first = pageIdentityFor(p).Key
	p.installPageState(p.WithPath("different/reading.go"))
	p.installPageState(p.WithMode(1))
	p.installPageState(p.WithSide(1))
	if pageIdentityFor(p).Key != first {
		t.Fatal("whole comparison selection became identity")
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = oid
		p.installPageState(p.WithComparison(updatedComparison))
	}
	if pageIdentityFor(p).Key == first {
		t.Fatal("comparison endpoints collided")
	}
	p.installPageState(p.WithComparison(gitread.Comparison{New: oid}))
	p.installPageState(p.WithPath("one.go"))
	first = pageIdentityFor(p).Key
	p.installPageState(p.WithPath("two.go"))
	if pageIdentityFor(p).Key == first {
		t.Fatal("single file targets collided")
	}
	p = newPage(r, "revision", "revision")
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{other, oid}, Exact: []string{oid}, Kind: "作者", Text: "Alice", Filters: []gitread.HistoryFilter{{Path: "a"}, {Path: "b"}}})
	first = pageIdentityFor(p).Key
	{
		nextQuery := p.timeline.Query()
		nextQuery.Skip = 100
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Limit = 2000
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted").WithFilter(gitread.HistoryFilter{Since: "draft"}))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = []string{oid, other}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Filters = []gitread.HistoryFilter{{Path: "b"}, {Path: "a"}, {Path: "a"}}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if pageIdentityFor(p).Key != first {
		t.Fatal("pagination/draft/set order became identity")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Regexp = true
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if pageIdentityFor(p).Key == first {
		t.Fatal("applied regexp not included")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Regexp = false
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Order = "date"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if pageIdentityFor(p).Key != first {
		t.Fatal("default date ordering changed identity")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Order = "topo"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if pageIdentityFor(p).Key == first {
		t.Fatal("topology ordering lost")
	}
	p = newPage(r, "working", "working")
	p.installPageState(p.WithScope("staged"))
	first = pageIdentityFor(p).Key
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = other
		p.installPageState(p.WithCommit(updatedCommit))
	}
	p.installPageState(p.WithPath("other.go"))
	if pageIdentityFor(p).Key != first {
		t.Fatal("working reading became identity")
	}
	p.installPageState(p.WithScope("unstaged"))
	if pageIdentityFor(p).Key == first {
		t.Fatal("working scopes collided")
	}
}
func TestSearchTargetAppliedFailedDraftAndPendingRestore(t *testing.T) {
	r := &gitread.Repo{Common: "/repo/.git", Path: "/repo"}
	p := newPage(r, "search", "search")
	p.installPageState(p.WithRevision(strings.Repeat("a", 64)))
	if pageIdentityFor(p).Key != "" {
		t.Fatal("unsubmitted search invented target")
	}
	p.queries = history.RestoreQueries(&QueryFailure{Kind: "code", Query: gitread.Query{Text: "[", Regexp: true}, Revision: p.SourceRevision(), Error: "first failure"}, nil)
	first := pageIdentityFor(p).Key
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("later draft").WithRegexp(false))
	failure := p.queries.Failed()
	failure.Error = "different failure"
	p.queries = history.RestoreQueries(failure, nil)
	if first == "" || pageIdentityFor(p).Key != first {
		t.Fatal("first failed request followed draft")
	}
	showMatches(p, search.Query{Text: "applied"})
	first = pageIdentityFor(p).Key
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("changed draft").WithRegexp(true))
	failure.Query.Text = "new failed"
	p.queries = history.RestoreQueries(failure, nil)
	if pageIdentityFor(p).Key != first {
		t.Fatal("draft/failure replaced applied target")
	}
	p.search = p.search.Within([]searchread.Target{{Path: "z.go", Line: 2}, {Path: "a.go", Line: 3}, {Path: "a.go", Line: 3}})
	subset := pageIdentityFor(p).Key
	p.search = p.search.Within([]searchread.Target{{Path: "a.go", Line: 3}, {Path: "z.go", Line: 2}})
	if pageIdentityFor(p).Key != subset || subset == first {
		t.Fatal("subset identity/order wrong")
	}
	saved := capturePage(p)
	q := newPage(r, "search", "search")
	applyPageInputs(q, saved)
	q.awaitRestore(&saved)
	if pageIdentityFor(q).Key != subset {
		t.Fatal("lazy restore lost applied target")
	}
	q.primary = q.primary.Clear()
	q.primary = q.primary.Begin(primaryTarget{saved: &saved, unverified: true}, q.primaryJob.Seq)
	if pageIdentityFor(q).Key != subset {
		t.Fatal("identity restore changed target")
	}
	q.primary = q.primary.Clear()
	q.search = q.search.Awaiting(savedSearchTarget(&saved))
	if pageIdentityFor(q).Key != subset {
		t.Fatal("search restore changed target")
	}
	legacy := saved
	legacy.Inputs = nil
	legacy.SearchApplied = false
	legacy.AppliedSearch = ""
	legacy.SearchText = "applied"
	legacy.SearchRegexp = false
	q.search = q.search.Awaiting(savedSearchTarget(&legacy))
	if pageIdentityFor(q).Key != subset {
		t.Fatal("legacy applied query changed target")
	}
}
func TestRecentTypedTargetsPersistDeduplicateAndExposeDetachedState(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	oid := strings.Repeat("a", 40)
	for _, name := range []string{"a", "b"} {
		p := newPage(s.repo, "Tag "+name, "tag")
		p.installPageState(p.WithRevision(oid))
		p.nameTag("refs/tags/" + name)
		s.pages.Append(p)
		rememberRecentPage(t, a, p)
	}
	if a.prefs.NavigatorRecent.Len() != 2 {
		t.Fatal("distinct tags merged")
	}
	p := s.current()
	old := a.prefs.NavigatorRecent.At(0)
	p.installPageState(p.WithTitle("different label"))
	rememberRecentPage(t, a, p)
	if a.prefs.NavigatorRecent.Len() != 2 || old.Target != a.prefs.NavigatorRecent.At(0).Target {
		t.Fatal("label changed identity")
	}
	data, _ := json.Marshal(a.prefs.NavigatorRecent)
	var decoded []navVisit
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	a.prefs.NavigatorRecent = navigator.Records(decoded)
	one := a.UIState()
	two := a.UIState()
	if one.Token != two.Token {
		t.Fatal("query mutated target")
	}
	state := one.Repositories[0].RecentPages[0]
	if state.TargetVersion != 1 || state.PageTarget == nil || state.PageID != p.ID() || state.Disabled != "" {
		t.Fatal(state)
	}
	state.PageTarget.Name = "mutated"
	if a.prefs.NavigatorRecent.At(0).PageTarget.Name == "mutated" {
		t.Fatal("state aliases persisted target")
	}
	before, _ := os.ReadFile(prefPath())
	a.navigatorSources()
	a.UIState()
	after, _ := os.ReadFile(prefPath())
	if !reflect.DeepEqual(before, after) {
		t.Fatal("queries rewrote preferences")
	}
	reloaded := &App{}
	reloaded.load()
	if reloaded.prefs.NavigatorRecent.At(0).Target != old.Target || reloaded.prefs.NavigatorRecent.At(0).TargetVersion != 1 {
		t.Fatal("target did not persist")
	}
}
func TestRecentLegacyUnknownAndMalformedTargetsNeverGuess(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	p := newPage(s.repo, "Tag", "tag")
	p.nameTag("refs/tags/a")
	p.installPageState(p.WithRevision(strings.Repeat("a", 40)))
	s.pages.Append(p)
	rememberRecentPage(t, a, p)
	valid := a.prefs.NavigatorRecent.At(0)
	legacy := valid
	legacy.TargetVersion = 0
	legacy.PageTarget = nil
	legacy.Target = ""
	unknown := valid
	unknown.TargetVersion = 2
	corrupt := valid
	corrupt.PageTarget = navigator.CloneTarget(valid.PageTarget)
	corrupt.PageTarget.Name = "other"
	foreign := valid
	foreign.SourceID = "other-source"
	for _, v := range []navVisit{legacy, unknown, corrupt, foreign} {
		a.prefs.NavigatorRecent = navigator.Records([]navVisit{v})
		for _, c := range a.navigatorSources() {
			if c.Recent && c.Kind == "page" && (c.Page != nil || c.Disabled == "") {
				t.Fatal("ambiguous record became a page", v, c)
			}
		}
		state := a.recentPageStates(s)[0]
		if state.PageID != "" || state.Disabled == "" {
			t.Fatal("query guessed a target", state)
		}
		if got := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)})))); got.Status != "rejected" || len(got.Tasks) != 0 {
			t.Fatal("invalid target executed", got)
		}
	}
	// The legacy fixed-file ID is deliberately unchanged.
	old := navVisit{Kind: "page", Common: s.repo.Identity(), Worktree: s.repo.Path, PageKind: "file", Target: strings.Repeat("a", 40), Path: "a.go"}
	if navigator.RecordID(old) != navigator.ID("recent-page", old.Common, "", old.Worktree, "file", old.Target, "a.go") {
		t.Fatal("legacy file id changed")
	}
}
func TestRecentTypedActivationAndStalePageGuardsRealGit(t *testing.T) {
	a, _, wait := readingFixture(t, "sha256")
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
	p := a.current().current()
	before := viewerFingerprint(t, p.repo.Path)
	visit := rememberRecentPage(t, a, p)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("draft C"))
	result := readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(visit)})
	if len(result.Tasks) != 0 || a.current().current() != p || p.timeline.Draft().Text() != "draft C" {
		t.Fatal("reuse rebuilt or submitted draft", result)
	}
	var captured navCandidate
	for _, c := range a.navigatorSources() {
		if c.Page == p && c.Recent {
			captured = c
		}
	}
	submitRecoveryCodeUI(t, a, p, "package", false)
	if err := a.validateNav(captured); err == nil {
		t.Fatal("stale target followed changed applied query")
	}
	visit = rememberRecentPage(t, a, p)
	closePageForTest(t, a, a.current())
	readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(visit)})
	if reopened := a.current().current(); reopened == p || pageIdentityFor(reopened).Key != visit.Target || reopened.timeline.Draft().Text() != "package" {
		t.Fatal("closed search did not rebuild its applied target")
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("identity navigation modified repository")
	}
}
func TestLargeTargetMetadataIsBoundedAndLivePageIdsAreStable(t *testing.T) {
	for _, label := range []string{strings.Repeat("图", 1000), strings.Repeat("\xffa", 250), "valid"} {
		if got := navigator.BoundedLabel(label); !utf8.ValidString(got) || len(got) > 515 {
			t.Fatal("invalid or oversized recent label", len(got))
		}
	}
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	p := newPage(s.repo, strings.Repeat("图", 1000), "search")
	p.installPageState(p.WithRevision(strings.Repeat("a", 64)))
	showMatches(p, search.Query{Text: "applied"})
	p.installPageState(p.WithTitle(strings.Repeat("图", 1000)))
	var subset []searchread.Target
	for i := 1; i <= 3000; i++ {
		subset = append(subset, searchread.Target{Path: strings.Repeat("long", 20) + "/file.go", Line: i})
	}
	p.search = p.search.Within(subset)
	s.pages.Append(p)
	v := rememberRecentPage(t, a, p)
	if v.TargetVersion != 1 || v.PageTarget != nil || !utf8.ValidString(v.Label) || len(v.Label) > 515 {
		t.Fatal("target metadata was not bounded", len(v.Label))
	}
	if state := a.recentPageStates(s)[0]; !state.IdentityOnly || state.PageID != p.ID() {
		t.Fatal("identity-only target could not match", state)
	}
	q := newPage(p.repo, p.Title(), p.Kind())
	saved := capturePage(p)
	applyPageInputs(q, saved)
	if candidateID(navCandidate{Kind: "page", Owner: s, Page: p}) != candidateID(navCandidate{Kind: "page", Owner: s, Page: q}) {
		t.Fatal("live candidate used a runtime pointer")
	}
}
