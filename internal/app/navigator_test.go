package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/workspace"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func navFixture() *App {
	r := &gitread.Repo{Common: "/repo/.git", Path: "/repo", Head: strings.Repeat("a", 40)}
	p := newPage(r, "历史", "history")
	s := &session{commandEpoch: historyCommandIdentity.Add(1), repo: r, pages: workspacenav.Of(p), refs: []gitread.Ref{{Name: "refs/heads/team/harbor_next", Kind: "branch", OID: r.Head}, {Name: "refs/remotes/origin/harbor_next", Kind: "remote", OID: r.Head}, {Name: "refs/tags/harbor_next", Kind: "tag", OID: r.Head}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"other": true})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{"refs/heads/team/harbor_next": true})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	return &App{prefs: defaults(), sessions: workspacenav.Of(s)}
}
func TestNavigatorFuzzyQualityTokensUnicodeAndCap(t *testing.T) {
	source := []navCandidate{{ID: "exact", Title: "harbor_next", Kind: "branch"}, {ID: "fuzzy", Title: "h_a_r_b_o_r_next", Star: true, Recent: true, Kind: "branch"}, {ID: "aux", Title: "another", Detail: "harbor_next", Kind: "tag"}}
	rows, _ := rankNavigator(source, "harbor_next", "全部")
	if len(rows) != 3 || rows[0].Item.ID != "exact" || rows[1].Item.ID != "fuzzy" {
		t.Fatal(rows)
	}
	rows, _ = rankNavigator(source, "HbNxT", "全部")
	if len(rows) == 0 || len(rows[0].Highlight) != 5 {
		t.Fatal(rows)
	}
	rows, _ = rankNavigator([]navCandidate{{ID: "zh", Title: "修复提交列表颜色", Detail: "sample-project /src/ui", Kind: "branch"}}, "列表 sample-project 修复", "全部")
	if len(rows) != 1 {
		t.Fatal("multiword unicode matching", rows)
	}
	var many []navCandidate
	for i := 0; i < 1000; i++ {
		many = append(many, navCandidate{ID: fmt.Sprint(i), Title: fmt.Sprintf("topic_%04d", i), Kind: "branch"})
	}
	many = append(many, navCandidate{ID: "last", Title: "topic", Kind: "branch"})
	rows, total := rankNavigator(many, "topic", "全部")
	if total != 1001 || len(rows) != 50 || rows[0].Item.ID != "last" {
		t.Fatal("truncated before ranking", len(rows), total)
	}
}
func TestNavigatorSourcesMergeBookmarksAndIncludeHiddenRefs(t *testing.T) {
	a := navFixture()
	s := a.current()
	b := bookmark.Bookmark{Kind: "branch", Target: s.refs[0].Name, Label: "old label"}
	a.prefs.Stars[s.repo.Common] = []bookmark.Bookmark{b}
	a.prefs.Recent[s.repo.Common] = []bookmark.Bookmark{b}
	s.current().sidebar = s.current().sidebar.WithFilter("never matches")
	s.current().sidebar = s.current().sidebar.WithMode("隐藏的")
	rows, _ := rankNavigator(a.navigatorSources(), "hbnxt", "全部")
	branches := 0
	for _, v := range rows {
		if v.Item.Kind == "branch" {
			branches++
			if !v.Item.Star || !v.Item.Recent || !strings.Contains(v.Item.Detail, "已隐藏") {
				t.Fatal(v)
			}
		}
	}
	if branches != 1 {
		t.Fatal("missing/duplicated reference", branches)
	}
	rows, _ = rankNavigator(a.navigatorSources(), "hbnxt", "标签")
	if len(rows) != 1 || rows[0].Item.Kind != "tag" {
		t.Fatal(rows)
	}
}
func TestNavigatorExactPageActivationAndStaleTargets(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	other := &gitread.Repo{Common: "/another/.git", Path: "/another"}
	p := newPage(other, "blame · same.go", "blame")
	s2 := &session{repo: other, pages: workspacenav.Of(newPage(other, "历史", "history"), p)}
	a.sessions.Append(s2)
	var target navCandidate
	for _, v := range a.navigatorSources() {
		if v.Page == p {
			target = v
		}
	}
	a.executeNavigator(target)
	if a.current() != s2 || s2.current() != p || s2.pages.Len() != 2 || len(s.current().timeline.Included()) != 1 {
		t.Fatal("page activation changed state")
	}
	s2.pages = workspacenav.Restore(s2.pages.Snapshot()[:1], 0)
	if a.validateNav(target) == nil {
		t.Fatal("closed page accepted")
	}
	a.sessions.SelectAt(0)
	for _, v := range a.navigatorSources() {
		if v.Kind == "branch" {
			s.refs = nil
			if a.validateNav(v) == nil {
				t.Fatal("deleted ref accepted")
			}
			break
		}
	}
	s.refs = []gitread.Ref{{Name: "refs/heads/topic", Kind: "branch"}}
	for _, v := range a.navigatorSources() {
		if v.Kind == "branch" {
			s.repo.Path = "/another/worktree"
			if a.validateNav(v) == nil {
				t.Fatal("worktree identity lost")
			}
			break
		}
	}
}
func TestNavigatorKeyboardCancelHoverAndIME(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	a.navigator = a.navigator.WithSource(navigator.Snapshot([]navCandidate{{ID: "a", Kind: "command", Title: "Alpha settings 测试", Command: "settings", Default: true}, {ID: "b", Kind: "command", Title: "Beta settings 测试", Command: "settings", Default: true}}, navigatorCommitSource{}), false)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.paletteView(c) }, 900, 650)
	tt.Key(0, ui.KeyDown)
	if a.navigator.Row() != 1 {
		t.Fatalf("Down did not select second candidate: %d, error=%s, records=%+v", a.navigator.Row(), a.error, a.operationStore().Snapshot())
	}
	tt.Frame()
	if a.navigator.Row() != 1 {
		t.Fatal("stationary pointer stole selection")
	}
	tt.Compose("测试", 2)
	// Composition is private native UI state; its Enter must not execute.
	tt.Key(0, ui.KeyEnter)
	if !a.navigator.Open() || a.settings.State.Open() {
		t.Fatal("IME Enter executed navigation")
	}
	tt.Compose("", 0)
	tt.Key(0, ui.KeyEnter)
	if a.navigator.Open() || !a.settings.State.Open() {
		t.Fatalf("Enter did not execute selected candidate: open=%v settings=%v query=%q rows=%d row=%d composing=%v", a.navigator.Open(), a.settings.State.Open(), a.navigator.Query(), a.navigator.Count(), a.navigator.Row(), tt.HasText("测试"))
	}
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if a.navigator.Open() {
		t.Fatal("Escape did not dismiss")
	}
}
func TestNavigatorHashDedupAndNoAutomaticRevisionFallback(t *testing.T) {
	a := navFixture()
	s := a.current()
	oid := s.repo.Head
	s.pages.At(0).timeline = s.pages.At(0).timeline.WithCommits([]gitread.Commit{{OID: oid, Message: "hello"}})
	source := a.navigatorSources()
	if added := navDynamicCandidates(source, oid, s); len(added) != 0 {
		t.Fatal("duplicate exact commit")
	}
	n := testNavigator(s, oid, "全部", source, navigatorCommitSource{})
	n = n.Refresh(navigatorContext(n.Context()), english.Text(nil))
	found := false
	seen := map[string]bool{}
	for _, row := range n.Matches() {
		v := row.Item
		if v.Kind == "commit" && v.Target == oid {
			found = true
		}
		if seen[v.ID] {
			t.Fatal("duplicate key", v.ID)
		}
		seen[v.ID] = true
	}
	if !found {
		t.Fatal("removed loaded commit")
	}
	out := navDynamicCandidates(source, "unmatched words", s)
	for _, v := range out {
		if v.Target == "unmatched words" && v.Kind != "command" {
			t.Fatal("arbitrary text became revision")
		}
	}
	if len(out) != 2 || out[0].Command != "search-history" || out[1].Command != "search-code" {
		t.Fatal("missing explicit search fallback")
	}
}
func BenchmarkNavigator(b *testing.B) {
	for _, count := range []int{1000, 10000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			source := make([]navCandidate, count)
			for i := range source {
				source[i] = navCandidate{ID: fmt.Sprint(i), Title: fmt.Sprintf("team/harbor_next_catalog_%d", i), Detail: "sample-project /worktrees/sample-project_backup", Kind: "branch"}
			}
			b.ResetTimer()
			for range b.N {
				rankNavigator(source, "hbnxt catalog", "全部")
			}
		})
	}
}

func TestNavigatorRecentSuccessIdentityAndRoundTrip(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	var v navCandidate
	for _, c := range a.navigatorSources() {
		if c.Kind == "branch" {
			v = c
		}
	}
	a.navPending = navigator.WaitingFor(v)
	a.navigatorArrived(s, "branch", "wrong")
	if a.prefs.NavigatorRecent.Len() != 0 {
		t.Fatal("wrong completion learned")
	}
	a.navigatorArrived(s, "branch", v.Target)
	if a.prefs.NavigatorRecent.Len() != 1 {
		t.Fatal("success not learned")
	}
	v.Title = "new label"
	a.rememberNavigator(v)
	if a.prefs.NavigatorRecent.Len() != 1 {
		t.Fatal("label changed target identity")
	}
	reloaded := &App{}
	reloaded.load()
	if reloaded.prefs.NavigatorRecent.Len() != 1 || reloaded.prefs.NavigatorRecent.At(0).Target != v.Target {
		t.Fatal("recent target lost on restart")
	}
	one := newPage(s.repo, "one", "revision")
	{
		nextQuery := one.timeline.Query()
		nextQuery.Tips = []string{"a"}
		one.timeline = one.timeline.WithQuery(nextQuery)
	}
	two := newPage(s.repo, "two", "revision")
	{
		nextQuery := two.timeline.Query()
		nextQuery.Tips = []string{"b"}
		two.timeline = two.timeline.WithQuery(nextQuery)
	}
	if pageIdentityFor(one).Key == pageIdentityFor(two).Key {
		t.Fatal("revision page roots conflated")
	}
}
func TestNavigatorStableSelectionAndDiscovery(t *testing.T) {
	a := sidebarFixture(t)
	a.navigator = a.navigator.WithOpen(true)
	n := &a.navigator
	*n = testNavigator(nil, "", "本地分支", []navCandidate{{ID: "a", Title: "a", Kind: "branch"}, {ID: "b", Title: "b", Kind: "branch"}}, navigatorCommitSource{}).WithOpen(true)
	*n = n.Refresh(navigatorContext(n.Context()), english.Text(nil))
	auxiliaryRun(t, a, "navigation.select", navigatorInput{Direction: "next"})
	*n = n.WithSource(navigator.Snapshot(append(n.Source().Rows(), navCandidate{ID: "0", Title: "0", Kind: "branch"}), navigatorCommitSource{}), false)
	*n = n.Refresh(navigatorContext(n.Context()), english.Text(nil))
	if n.SelectedID() != "b" {
		t.Fatal("selection moved to another identity")
	}
	var source []navCandidate
	for i := 0; i < 80; i++ {
		source = append(source, navCandidate{ID: fmt.Sprint(i), Title: "recent", Recent: true, Rank: 500 - i})
	}
	source = append(source, navCandidate{ID: "repo", Title: "repo", Kind: "repo", Default: true}, navCandidate{ID: "settings", Title: "阅读设置", Kind: "command", Default: true})
	rows, _ := rankNavigator(source, "", "全部")
	if len(rows) != 7 {
		t.Fatal("MRU crowded out discovery", len(rows))
	}
}
func TestNavigatorMouseDoesNotNavigateBeforeClick(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	a.navigator = a.navigator.WithSource(navigator.Snapshot([]navCandidate{{ID: "a", Kind: "command", Title: "Alpha", Command: "settings", Default: true}, {ID: "b", Kind: "command", Title: "Beta", Command: "settings", Default: true}}, navigatorCommitSource{}), false)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("gitweb")); a.paletteView(c) }, 900, 650)
	rect, ok := tt.Find("Beta · 命令")
	if !ok {
		t.Fatal("missing candidate")
	}
	tt.Move(rect.X+10, rect.Y+10)
	if a.settings.State.Open() || !a.navigator.Open() || a.navigator.Row() != 1 {
		t.Fatal("hover did not select without executing", a.navigator.Row(), a.error, a.operationStore().Snapshot())
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if a.navigator.Row() != 0 {
		t.Fatal("stationary pointer stole keyboard selection")
	}
	if err := tt.Click("Beta · 命令"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.State.Open() || a.navigator.Open() {
		t.Fatal("single click did not execute")
	}
}

func TestNavigatorTypingKeepsBestCandidateSelected(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	a.navigator = a.navigator.WithSource(navigator.Snapshot([]navCandidate{{ID: "a", Kind: "command", Title: "Alpha", Command: "settings", Default: true}, {ID: "b", Kind: "command", Title: "Beta", Command: "settings", Default: true}}, navigatorCommitSource{}), true)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.paletteView(c) }, 900, 650)
	tt.Type("Beta")
	if a.navigator.Row() != 0 || a.navigator.Count() != 1 || a.navigator.SelectedID() != "b" {
		t.Fatalf("filter lost selection: row %d, id %s", a.navigator.Row(), a.navigator.SelectedID())
	}
	tt.Key(0, ui.KeyEnter)
	if a.navigator.Open() || !a.settings.State.Open() {
		t.Fatal("typing then Enter failed")
	}
}
func TestNavigatorRecentWorktreeDoesNotBecomeDuplicateRepo(t *testing.T) {
	a := navFixture()
	s := a.current()
	s.worktrees = []gitread.Worktree{{Path: "/repo-other"}}
	a.prefs.RecentRepos = []string{"/repo-other"}
	count := 0
	for _, v := range a.navigatorSources() {
		if v.Kind == "repo" {
			count++
		}
	}
	if count != 1 {
		t.Fatal("one common repository became multiple repo candidates", count)
	}
}

func TestNavigatorHistoryCommandCancelsPendingNavigation(t *testing.T) {
	a := navFixture()
	s := a.current()
	s.pages.Append(newPage(s.repo, "blame", "blame"))
	s.pages.SelectAt(1)
	cancelled := 0
	s.workJob.Cancel = func() { cancelled++ }
	s.locateJob.Cancel = func() { cancelled++ }
	a.openJob.Cancel = func() { cancelled++ }
	before := s.workJob.Seq
	a.executeNavigator(navCandidate{Kind: "command", Command: "history", Owner: s, Common: s.repo.Common, Worktree: s.repo.Path})
	if s.pages.Index() != 0 || cancelled != 3 || s.workJob.Seq == before {
		t.Fatal("late navigation still owns the page", s.pages.Index(), cancelled)
	}
}
func TestNavigatorCodeSearchUsesBoundPageVersion(t *testing.T) {
	a := navFixture()
	s := a.current()
	r := &gitread.Repo{Path: "/other/worktree", Head: "other-head"}
	p := newPage(r, "old blame", "blame")
	p.installPageState(p.WithRevision("old-snapshot"))
	if codeSearchRevision(s, p) != "old-snapshot" {
		t.Fatal("Blame searched workspace HEAD")
	}
	p.installPageState(p.WithKind("file"))
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = "selected-commit"
		p.installPageState(p.WithComparison(updatedComparison))
	}
	if codeSearchRevision(s, p) != "selected-commit" {
		t.Fatal("file history ignored selected version")
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = ""
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.installPageState(p.WithRevision(""))
	if codeSearchRevision(s, p) != "other-head" {
		t.Fatal("wrong worktree fallback")
	}
	p.installPageState(p.WithKind("working"))
	if codeSearchRevision(s, p) != "WORKTREE" {
		t.Fatal("working tree search lost")
	}
}

func TestNavigatorNarrowPanelRemainsInsideWindow(t *testing.T) {
	for _, theme := range []string{"", "gitweb"} {
		a := &App{prefs: defaults()}
		auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
		a.navigator = a.navigator.WithSource(navigator.Snapshot([]navCandidate{{ID: "long", Kind: "branch", Title: strings.Repeat("很长的分支名称/", 10), Detail: strings.Repeat("worktree/path/", 20), Default: true}}, navigatorCommitSource{}), false)
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme(theme)); a.paletteView(c) }, 340, 500)
		tt.Frame()
		for _, label := range []string{"快速跳转输入", "跳转类型", "跳转候选"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 340.5 || r.Y+r.H > 500.5 {
				t.Fatal("narrow panel overflow", label, r)
			}
		}
		input, _ := tt.Find("快速跳转输入")
		slash, _ := tt.Find("跳转类型")
		if input.H != 24 || slash.H != 22 || slash.X < input.X+input.W || slash.Y < input.Y || slash.Y+slash.H > input.Y+input.H {
			t.Fatal("navigator search does not use the same compact field and slash sizes as history search", input, slash)
		}
	}
}

func TestNavigatorRepositoryAliasesMerge(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	alias := filepath.Join(root, "alias")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	// macOS's temporary directory itself can have /var and /private/var aliases.
	canonical, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	a := navFixture()
	a.current().repo.Path = canonical
	a.prefs.RecentRepos = []string{alias}
	repos := 0
	for _, v := range a.navigatorSources() {
		if v.Kind == "repo" {
			repos++
		}
	}
	if repos != 1 {
		t.Fatal("symlink path duplicated an open repository", repos)
	}
}

func TestWorkspaceNavigatorEnterMatchesExplicitPageActivation(t *testing.T) {
	a, first, _, tt := keyboardFixture(t)
	other := &gitread.Repo{Common: "/second/.git", Path: "/second"}
	target := newPage(other, "Todo keyboard target", "todo")
	s := &session{repo: other, pages: workspacenav.Of(newPage(other, "历史", "history"), target)}
	a.sessions.Append(s)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	settleKeyboard(tt)
	if !a.navigator.Open() {
		t.Fatal("Cmd+K did not open the navigator")
	}
	tt.Type(target.Title())
	settleKeyboard(tt)
	if a.navigator.Row() < 0 || a.navigator.Row() >= a.navigator.Count() || a.navigator.Candidate(a.navigator.Row()).Page != target {
		t.Fatal("keyboard search did not select the other repository's page", a.navigator.Query())
	}
	tt.Key(0, ui.KeyEnter)
	if a.navigator.Open() || a.current() != s || s.current() != target {
		t.Fatal("Enter did not activate the candidate page")
	}
	var keyboard *cmdkernel.Effect
	for _, id := range a.commands.RequestIDs() {
		r, _ := a.UICommandResult(id)
		if r.CommandID == "page.activate" && r.Status == "completed" {
			facts := presentationFacts(r, "page.activated")
			if len(facts) != 1 {
				t.Fatal("missing page receipt", r)
			}
			if keyboard != nil {
				t.Fatal("duplicate keyboard activation")
			}
			keyboard = &facts[0]
		}
	}
	auxiliaryRun(t, a, "page.activate", cmdexec.Address{Page: s.pages.At(0).ID()})
	auxiliaryRun(t, a, "repo.activate", cmdexec.Address{Repository: a.repositoryCommandKey(first)})
	direct := auxiliaryRun(t, a, "page.activate", cmdexec.Address{Page: target.ID()})
	facts := presentationFacts(direct, "page.activated")
	if keyboard == nil || len(facts) != 1 || *workspace.WorkspaceFact.In(keyboard.Before) != *workspace.WorkspaceFact.In(facts[0].Before) || *workspace.WorkspaceFact.In(keyboard.After) != *workspace.WorkspaceFact.In(facts[0].After) {
		t.Fatal("keyboard and public command disagree", keyboard, direct)
	}
}

// Test fixtures use opaque app identities and the production ranking rules.
func testNavigator(owner *session, query, category string, rows []navCandidate, commits navigatorCommitSource) navigatorState {
	return navigator.New[*session, *page](owner, query, category).WithSource(navigator.Snapshot(rows, commits), commits.Present())
}
func rankNavigator(rows []navCandidate, query, category string) ([]navMatch, int) {
	return navigator.Rank(rows, query, category)
}
func navDynamicCandidates(rows []navCandidate, query string, s *session, locale ...string) []navCandidate {
	return navigator.Suggestions(rows, query, navigatorContext(s), english.Text(locale))
}
