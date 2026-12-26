package app

import (
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/feature/operations"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/searchread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func operationFixture(t *testing.T) (*App, *session, *page) {
	t.Helper()
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults(), actions: operation.New()}
	r := &gitread.Repo{Path: "/repo", Common: "/repo/.git", EmptyTree: strings.Repeat("0", 40)}
	p := newPage(r, "历史", "history")
	s := &session{commandEpoch: historyCommandIdentity.Add(1), repo: r, pages: workspacenav.Of(p), workPages: map[string]*page{r.Path: p}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	a.sessions = workspacenav.Of(s)
	return a, s, p
}
func TestRecordingDisabledDoesNotRecurseOrChangeActions(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.actions.SetEnabled(false)
	b := bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"}
	toggleFavoriteForTest(t, a, s, b)
	toggleFavoriteForTest(t, a, s, b)
	if len(a.prefs.Stars[s.repo.Common]) != 0 || len(a.actions.Snapshot()) != 0 {
		t.Fatal("disabled recording changed action behavior")
	}
}
func TestActivityHistoryModalExpandFilterAndClose(t *testing.T) {
	a, s, _ := operationFixture(t)
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"})
	installOperationsViewFixture(a)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.operationsView(c) }, 757, 480)
	label := operations.Kind("favorite-add", wordsIn("zh-Hans")) + " · " + operations.Status("succeeded", wordsIn("zh-Hans"))
	if err := tt.Click(label); err != nil || a.operations.State.Expanded() == "" {
		t.Fatal(err)
	}
	if _, ok := tt.Find("操作前"); !ok {
		t.Fatal("missing expanded state")
	}
	if err := tt.Click("关闭操作历史"); err != nil || a.operations.State.Open() {
		t.Fatal(err)
	}
}

func TestRepoSwitchFromCompactMenuIsRecordedAndFilterable(t *testing.T) {
	a, _, _ := operationFixture(t)
	other := &gitread.Repo{Path: "/other-repo", Common: "/other-repo/.git"}
	p := newPage(other, "历史", "history")
	a.sessions.Append(&session{repo: other, pages: workspacenav.Of(p)})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.titleBarView(c, 300) }, 300, 100)
	tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
	picker, ok := tt.AccessByRole(ui.RoleMenuButton, "repo")
	if !ok || picker.Bounds.W < 36 {
		t.Fatal("compact repository picker clips the current name", picker)
	}
	if err := tt.Click("repo"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("other-repo"); err != nil {
		t.Fatal(err)
	}
	records := a.actions.Snapshot()
	if a.sessions.Index() != 1 || len(records) != 1 || records[0].RepositoryPath != "/other-repo" || !records[0].AfterApplied {
		t.Fatal(a.sessions.Index(), records)
	}
	installOperationsViewFixture(a)
	setHistory(a, func(v *operations.SavedHistory) { v.ActionRepoOnly = true })
	if a.operations.Summary(a.operationsHost()).Visible != 1 {
		t.Fatal("repo switch missing under repo filter")
	}
}
func TestLegacyLazyPagesAcquireStableSavedPageIdentity(t *testing.T) {
	_, _, p := operationFixture(t)
	p.awaitRestore(&savedPage{Kind: "history", Title: "历史", Path: "/repo"})
	captured := pageSnapshot(p)
	if captured.PageID == "" || captured.PageID != p.id {
		t.Fatal(captured.PageID, p.id)
	}
	restored := newPage(p.repo, "历史", "history")
	applyPageInputs(restored, captured)
	if restored.id != p.id {
		t.Fatal("page identity not restored")
	}
}

func TestFavoriteRecordDescribesActualChange(t *testing.T) {
	a, s, _ := operationFixture(t)
	b := bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"}
	toggleFavoriteForTest(t, a, s, b)
	r := a.actions.Snapshot()[0]
	if r.Kind != "favorite-add" || operations.Before(r, wordsIn("zh-Hans")) != "未收藏" || operations.After(r, wordsIn("zh-Hans")) != "已收藏" {
		t.Fatal(r)
	}
	// The formal record target is the command ID. Neither that display text nor
	// a later/omitted UI snapshot can substitute for the committed favorite fact.
	r.Target, r.Before, r.After = "unrelated display text", r.After, nil
	if operations.Before(r, wordsIn("zh-Hans")) != "未收藏" || operations.After(r, wordsIn("zh-Hans")) != "已收藏" {
		t.Fatal("snapshot or display text replaced actual favorite facts")
	}
	r.Receipts = nil
	if operations.After(r, wordsIn("zh-Hans")) != operations.Describe(r.After, wordsIn("zh-Hans")) {
		t.Fatal("missing receipts invented favorite success")
	}
	toggleFavoriteForTest(t, a, s, b)
	r = a.actions.Snapshot()[1]
	if r.Kind != "favorite-remove" || operations.After(r, wordsIn("en")) != "Not favorited" {
		t.Fatal(r)
	}
}

func TestFormalFavoriteMoveDoesNotUseLegacyTargetText(t *testing.T) {
	a, s, _ := operationFixture(t)
	one := bookmark.Bookmark{Kind: "branch", Target: "refs/heads/one", Label: "one"}
	two := bookmark.Bookmark{Kind: "branch", Target: "refs/heads/two", Label: "two"}
	toggleFavoriteForTest(t, a, s, one)
	toggleFavoriteForTest(t, a, s, two)
	result := a.ExecuteUICommand(a.pageExportRequest("favorite.move", cmdexec.Args{Repository: a.repositoryCommandKey(s), Kind: one.Kind, Target: one.Target, Direction: "down"}))
	if result.Status != "completed" || len(a.prefs.Stars[s.repo.Identity()]) != 2 || a.prefs.Stars[s.repo.Identity()][1].Target != one.Target || len(result.Receipts) != 1 {
		t.Fatal("formal favorite order did not apply", result.Status, result.Error)
	}
	records := a.actions.Snapshot()
	r := records[len(records)-1]
	if r.Command == nil || r.Command.ID != "favorite.move" {
		t.Fatal("move lost formal provenance")
	}
	if operations.Before(r, wordsIn("zh-Hans")) != operations.Describe(r.Before, wordsIn("zh-Hans")) || operations.After(r, wordsIn("zh-Hans")) != operations.Describe(r.After, wordsIn("zh-Hans")) {
		t.Fatal("formal move was reinterpreted as a legacy favorite toggle")
	}
}

func TestScopedRefMenuCapturesStateBeforeMutation(t *testing.T) {
	a, _, wait := readingFixture(t)
	s := a.current()
	count := len(a.actions.Snapshot())
	{
		nextIncluded := s.current().timeline.Included()
		nextIncluded["refs/heads/main"] = true
		s.current().timeline = s.current().timeline.WithIncluded(nextIncluded)
	}
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(colors.Theme(""))
		plan := a.newNavigationMenuPlan(s)
		frame := navigationMenuFixture(plan, a.navigationScopeMenu(plan))
		ui.MenuButton(c.Key(plan.token), "范围", func(m *ui.Menu) { renderNavigationMenuFixture(a, m, frame) })
	}, 757, 100)
	if err := tt.Click("范围"); err != nil {
		t.Fatal(err)
	}
	if len(a.actions.Snapshot()) != count {
		t.Fatal("opening menu recorded action")
	}
	if err := tt.ChooseMenuItem("恢复全部引用"); err != nil {
		t.Fatal(err)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if result = wait(result); result.Status != "completed" {
		t.Fatal(result)
	}
	r := a.actions.Snapshot()[count:]
	if len(r) != 1 {
		t.Fatal(r)
	}
	var before, after operations.Snapshot[savedPage]
	_ = json.Unmarshal(r[0].Before, &before)
	_ = json.Unmarshal(r[0].After, &after)
	if len(before.Included) != 1 || len(after.Included) != 0 {
		t.Fatal(before.Included, after.Included)
	}
}

func TestLazyClosedPageKeepsItsSavedDescriptor(t *testing.T) {
	a, s, p := operationFixture(t)
	p.awaitRestore(&savedPage{PageID: p.id, Kind: "search", Title: "results", Path: s.repo.Path, Commit: "saved-commit", SourceRev: "saved-revision", SearchSubset: []searchread.Target{{Path: "file.go", Line: 3}}, Selected: []string{"saved-commit"}, DetailsHidden: true})
	var state operations.Snapshot[savedPage]
	_ = json.Unmarshal(a.operationState(s), &state)
	if state.Page.Commit != "saved-commit" || len(state.Page.SearchSubset) != 1 || !state.Page.DetailsHidden {
		t.Fatal(state.Page)
	}
}
