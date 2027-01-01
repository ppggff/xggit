package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/search"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func preferenceRun(t *testing.T, a *App, id string, args preferenceExample) cmdexec.Result {
	t.Helper()
	if id == "sidebar.configure" && args.Page == "" {
		args.Page = a.current().current().ID()
	}
	if id == "favorite.set" || id == "favorite.move" {
		ensureUndoStorage(t, a)
	}
	r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" {
		t.Fatalf("%s: %s %+v", id, r.Status, r.Error)
	}
	return r
}
func TestRepositoryPreferenceFavoritePreservesUndoAndRestores(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	before := viewerFingerprint(t, p.repo.Path)
	args := preferenceExample{Kind: "commit", Target: p.CommitID(), Name: "Original commit name", Enabled: cmdexec.Bool(true)}
	r := preferenceRun(t, a, "favorite.set", args)
	firstRequest := r.RequestID
	facts := presentationFacts(r, "favorite.applied")
	if len(facts) != 1 || favorites.FavoriteFact.In(facts[0].Before).Present || !favorites.FavoriteFact.In(facts[0].After).Present || s.undo.Len(false) != 1 || a.UIState().Repositories[0].Favorites.Count != 1 {
		t.Fatal("favorite model/fact/undo", r)
	}
	n := s.undo.Len(false)
	oldToken := a.UIState().Token
	args.Name = "Do not overwrite label on reselect"
	r = preferenceRun(t, a, "favorite.set", args)
	if len(r.Receipts) != 0 || s.undo.Len(false) != n || a.UIState().Token != oldToken || a.prefs.Stars[s.repo.Identity()][0].Label != "Original commit name" {
		t.Fatal("idempotent set changed state")
	}
	args.Enabled = cmdexec.Bool(false)
	preferenceRun(t, a, "favorite.set", args)
	preferenceRun(t, a, "history.undo", preferenceExample{})
	if len(a.prefs.Stars[s.repo.Identity()]) != 1 || a.prefs.Stars[s.repo.Identity()][0].Label != "Original commit name" {
		t.Fatal("undo lost bookmark identity")
	}
	preferenceRun(t, a, "history.redo", preferenceExample{})
	if len(a.prefs.Stars[s.repo.Identity()]) != 0 {
		t.Fatal("redo did not remove bookmark")
	}
	for _, path := range []string{"a.txt", "b.txt"} {
		preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "file", Target: p.CommitID(), Path: path, Enabled: cmdexec.Bool(true)})
	}
	b := &App{}
	b.load()
	if len(b.prefs.Stars[s.repo.Identity()]) != 2 || b.prefs.Stars[s.repo.Identity()][0].Path == b.prefs.Stars[s.repo.Identity()][1].Path {
		t.Fatal("file bookmarks collided or not saved")
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("favorite wrote repository")
	}
	favorites.FavoriteFact.In(facts[0].After).Target = "mutated"
	stored, _ := a.UICommandResult(firstRequest)
	if favorites.FavoriteFact.In(presentationFacts(stored, "favorite.applied")[0].After).Target != args.Target {
		t.Fatal("favorite fact aliases")
	}
}

func TestRepositoryPreferenceMoveVisibleSubsetAndFailureAtomicity(t *testing.T) {
	a, _, _ := readingFixture(t)
	s := a.current()
	key := s.repo.Identity()
	xs := []bookmark.Bookmark{{Kind: "commit", Target: "1", Label: "keep A"}, {Kind: "commit", Target: "hidden", Label: "hidden"}, {Kind: "commit", Target: "2", Label: "keep B"}, {Kind: "commit", Target: "3", Label: "keep C"}}
	a.prefs.Stars[key] = xs
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Query: cmdexec.Text("keep")})
	r := preferenceRun(t, a, "favorite.move", preferenceExample{Kind: "commit", Target: "3", Direction: "first"})
	got := a.prefs.Stars[key]
	if got[0].Target != "3" || got[1].Target != "hidden" || got[2].Target != "1" || got[3].Target != "2" || s.current().sidebar.Group("收藏").Order != "自定义顺序" || len(presentationFacts(r, "favorite.applied")) != 1 {
		t.Fatal("visible move", got, r)
	}
	r = preferenceRun(t, a, "favorite.move", preferenceExample{Kind: "commit", Target: "3", Direction: "up"})
	if len(r.Receipts) != 0 {
		t.Fatal("boundary move emitted fact")
	}
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("favorite.move", `{"kind":"commit","target":"hidden","direction":"first"}`))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("hidden favorite moved", r)
	}
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	os.WriteFile(blocked, []byte("keep"), 0600)
	t.Setenv("XGGIT_STATE_DIR", blocked)
	undoCount := s.undo.Len(false)
	r = a.ExecuteUICommand(a.pageCommandRequest("favorite.set", `{"kind":"commit","target":"new","enabled":true}`))
	if r.Status != "failed" || len(r.Receipts) != 0 || s.undo.Len(false) != undoCount || len(a.prefs.Stars[key]) != 4 {
		t.Fatal("failed write changed model/undo", r)
	}
}

func TestRepositoryPreferenceSearchRecordsManageWithoutReplay(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	key := p.repo.Identity()
	for _, text := range []string{"one", "two", "three"} {
		a.rememberSearch(p.repo, search.Record{Mode: "history", Worktree: p.repo.Path, Query: gitread.Query{Text: text, Kind: "提交信息", Tips: []string{p.CommitID()}}})
	}
	id := a.prefs.Searches[key][1].ID
	beforeQuery, beforeGeneration, draft := p.timeline.Query().Clone(), p.primaryJob.Seq, p.timeline.Draft().Text()
	r := preferenceRun(t, a, "search.record.manage", preferenceExample{Mode: "star", Target: id})
	facts := presentationFacts(r, "search.record.applied")
	if len(facts) != 1 || search.RecordFact.In(facts[0].Before).Starred || !search.RecordFact.In(facts[0].After).Starred {
		t.Fatal("record facts", r)
	}
	search.RecordFact.In(facts[0].After).ID = "changed"
	again, _ := a.UICommandResult(r.RequestID)
	if search.RecordFact.In(presentationFacts(again, "search.record.applied")[0].After).ID != id {
		t.Fatal("record fact aliases")
	}
	preferenceRun(t, a, "search.record.manage", preferenceExample{Mode: "clear-recent"})
	if len(a.prefs.Searches[key]) != 1 || a.prefs.Searches[key][0].ID != id || !a.prefs.Searches[key][0].Starred {
		t.Fatal("clear removed favorite")
	}
	preferenceRun(t, a, "layout.panel", preferenceExample{Panel: "search-records", Visible: cmdexec.Bool(true)})
	preferenceRun(t, a, "search.input", preferenceExample{Target: "search-records", Query: cmdexec.Text("unsubmitted record filter")})
	fresh := restorePresentationPage(t, p)
	if !fresh.searchPanel.Open() || fresh.searchPanel.Filter() != "unsubmitted record filter" {
		t.Fatal("record panel not restored")
	}
	preferenceRun(t, a, "search.record.manage", preferenceExample{Mode: "unstar", Target: id})
	preferenceRun(t, a, "search.record.manage", preferenceExample{Mode: "delete", Target: id})
	if len(a.prefs.Searches[key]) != 0 || !reflect.DeepEqual(p.timeline.Query(), beforeQuery) || p.primaryJob.Seq != beforeGeneration || p.timeline.Draft().Text() != draft {
		t.Fatal("record management replayed search")
	}
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("search.record.manage", string(cmdexec.EncodeArgs(actionExample{Mode: "delete", Target: id}))))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("missing record mutated")
	}
	_ = s
}

func TestRepositoryPreferenceSidebarOwnerSessionAndFormRestore(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	before := p.timeline.Query().Clone()
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Sort: "folders-recent", Mode: "hidden", Query: cmdexec.Text("draft sidebar")})
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "branches", Sort: "name", FoldersFirst: cmdexec.Bool(true), StarredFirst: cmdexec.Bool(true)})
	r := preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "favorites", Sort: "type"})
	if len(presentationFacts(r, "sidebar.preferences.applied")) != 1 || !reflect.DeepEqual(p.timeline.Query(), before) || len(s.current().timeline.Included()) != 0 || len(s.current().timeline.Hidden()) != 0 {
		t.Fatal("presentation changed query/scope")
	}
	state := a.UIState().Repositories[0].SidebarPreferences
	if state.Sort != "folders-recent" || state.Mode != "hidden" || len(state.Groups) < 6 {
		t.Fatal(state)
	}
	a.captureSessions()
	saved := a.prefs.OpenSessions[0]
	b := &App{prefs: defaults(), startup: startupState{}.WithSessions([]savedSession{saved})}
	other := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "history", "history"))}
	b.sessions = workspacenav.Of(other)
	b.restoreSession(other)
	if other.current().sidebar.Filter() != s.current().sidebar.Filter() || other.current().sidebar.Sort() != s.current().sidebar.Sort() || other.current().sidebar.Scope() != s.current().sidebar.Scope() || !reflect.DeepEqual(other.current().sidebar.Orders(), s.current().sidebar.Orders()) || b.commands.Count() != 0 {
		t.Fatal("sidebar session not restored")
	}
	front := newPage(p.repo, "foreground", "tag")
	s.pages.Append(front)
	s.pages.SelectAt(1)
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Repository: a.repositoryCommandKey(s), Group: "branches", Reset: cmdexec.Bool(true)})
	if s.current() != front {
		t.Fatal("sidebar configuration moved focus")
	}
	if _, ok := s.current().sidebar.Orders()["BRANCHES"]; ok {
		t.Fatal("reset did not inherit default")
	}
	for _, args := range []preferenceExample{{Group: "branches", Reset: cmdexec.Bool(true), Sort: "name"}, {Mode: "invalid"}, {Group: "tags", FoldersFirst: cmdexec.Bool(true)}, {Group: "favorites", Sort: "current"}} {
		before := a.UIState().Token
		args.Page = a.current().current().ID()
		r := a.ExecuteUICommand(a.pageCommandRequest("sidebar.configure", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || a.UIState().Token != before {
			t.Fatal("invalid sidebar changed state", args, r)
		}
	}
	a.selectPanelCommand("sidebar.configure")
	a.commandPanel.State = a.commandPanel.WithField("group", "branches")
	a.commandPanel.State = a.commandPanel.WithField("reset", "true")
	a.commandPanel.State = a.commandPanel.WithField("query", "hidden draft")
	d, _ := findCommand("sidebar.configure")
	var fields map[string]any
	json.Unmarshal(a.panelCommandArguments(d.UICommandSpec), &fields)
	if fields["sort"] != nil || fields["query"] != nil || fields["foldersFirst"] != nil || fields["reset"] != true {
		t.Fatal("reset submitted hidden drafts", fields)
	}
	c := &App{prefs: defaults()}
	c.restoreCommandPanel(a.snapshotCommandPanel())
	if c.commandPanel.Value("query") != "hidden draft" || c.commandPanel.Value("reset") != "true" || c.commands.Count() != 0 {
		t.Fatal("form replayed")
	}
}

func TestRepositoryPreferenceUIAndBoundedQuery(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.sidebar(c, s) }, 400, 700)
	if err := tt.Click("侧边栏过滤"); err != nil {
		t.Fatal(err)
	}
	tt.Type("filtered")
	if s.current().sidebar.Filter() != "filtered" {
		t.Fatal("filter candidate not applied")
	}
	if err := tt.Click("清除侧栏过滤"); err != nil {
		t.Fatal(err)
	}
	if s.current().sidebar.Filter() != "" {
		t.Fatal("clear bypassed command")
	}
	if a.commands.Execution(a.commands.LatestID()).Result.CommandID != "sidebar.configure" {
		t.Fatal("filter clear not command")
	}
	a.rememberSearch(p.repo, search.Record{Mode: "history", Worktree: p.repo.Path, Query: gitread.Query{Text: "record", Kind: "提交信息"}})
	panel := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.historyView(c, s, p) }, 440, 550)
	if err := panel.Click("搜索记录与收藏"); err != nil {
		t.Fatal(err)
	}
	if err := panel.Click("收藏搜索"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Execution(a.commands.LatestID()).Result.CommandID != "search.record.manage" {
		t.Fatal("record star not command")
	}
	for i := 0; i < 300; i++ {
		a.prefs.Stars[s.repo.Identity()] = append(a.prefs.Stars[s.repo.Identity()], bookmark.Bookmark{Kind: "commit", Target: fmt.Sprint(i)})
	}
	v := a.UIState().Repositories[0].Favorites
	if len(v.Items) != 128 || v.Omitted != 172 {
		t.Fatal("unbounded favorites", v.Count, v.Omitted)
	}
}

func TestRepositoryPreferenceBackgroundOwnerCandidatesAndGuards(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "commit", Target: "owner-commit", Enabled: cmdexec.Bool(true)})
	a.rememberSearch(p.repo, search.Record{Mode: "history", Worktree: p.repo.Path, Query: gitread.Query{Text: "owner search"}})
	ownerRecord := a.prefs.Searches[p.repo.Identity()][0].ID
	s.refs = append(s.refs, gitread.Ref{Kind: "remote", Name: "refs/remotes/owner/main"})
	r := &gitread.Repo{Path: "/other-repository", Common: "/other-repository/.git"}
	front := &session{repo: r, pages: workspacenav.Of(newPage(r, "front", "history")), refs: []gitread.Ref{{Kind: "remote", Name: "refs/remotes/front/main"}}}
	a.sessions.Append(front)
	a.sessions.SelectAt(1)
	a.prefs.Stars[r.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: "front-commit"}}
	a.rememberSearch(r, search.Record{Mode: "history", Worktree: r.Path, Query: gitread.Query{Text: "front search"}})
	for _, id := range []string{"favorite.set", "favorite.move", "search.record.manage", "sidebar.configure"} {
		a.selectPanelCommand(id)
		a.commandPanel.State = a.commandPanel.WithField("repository", a.repositoryCommandKey(s))
		a.commandPanel.State = a.commandPanel.WithField("kind", "commit")
		field, want, unwanted := "target", "owner-commit", "front-commit"
		if id == "search.record.manage" {
			want, unwanted = ownerRecord, a.prefs.Searches[r.Identity()][0].ID
		}
		if id == "sidebar.configure" {
			field, want, unwanted = "group", "remote:owner", "remote:front"
			a.commandPanel.State = a.commandPanel.WithField("page", p.ID())
		}
		a.commandPanel.State = a.commandPanel.WithField(field, "")
		got := a.commandSuggestions(id, field).IDs
		if !slices.Contains(got, want) || slices.Contains(got, unwanted) {
			t.Fatal("form ignored owner", id, got)
		}
		a.commandPanel.State = a.commandPanel.WithField("repository", "closed-repository")
		if got := a.commandSuggestions(id, field).IDs; len(got) != 0 {
			t.Fatal("invalid owner fell back to foreground", id, got)
		}
	}
	preferenceRun(t, a, "favorite.set", preferenceExample{Repository: a.repositoryCommandKey(s), Kind: "commit", Target: "background-added", Enabled: cmdexec.Bool(true)})
	if a.current() != front || len(a.prefs.Stars[r.Identity()]) != 1 || len(a.prefs.Stars[s.repo.Identity()]) != 2 {
		t.Fatal("background command used foreground")
	}
	req := a.pageCommandRequest("favorite.set", string(cmdexec.EncodeArgs(refExample{Repository: a.repositoryCommandKey(s), Kind: "commit", Target: "stale", Enabled: cmdexec.Bool(true)})))
	d, _ := findCommand(req.ID)
	prepared, err := d.formalRoute.prepare(a, req, commandInput{Repository: a.repositoryCommandKey(s)})
	if err != nil {
		t.Fatal(err)
	}
	e, err := prepared.start(cmdexec.Result{RequestID: "preference-stale", CommandID: req.ID})
	if err != nil {
		t.Fatal(err)
	}
	s.commandEpoch++
	failure := prepared.apply(a, e)
	e.Kernel.FinishBody(failure)
	if failure == nil || e.Kernel.Running() || len(e.Kernel.Result.Receipts) != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 2 {
		t.Fatal("stale source accepted")
	}
}

func TestRepositoryPreferenceAbsentResetAndSearchSaveFailure(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	if s.current().sidebar.Orders() != nil {
		t.Fatal("fixture unexpectedly configured")
	}
	before := a.UIState().Token
	r := preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "branches", Reset: cmdexec.Bool(true)})
	if len(r.Receipts) != 0 || s.current().sidebar.Orders() != nil || a.UIState().Token != before {
		t.Fatal("reset published nil-to-empty change", r)
	}
	a.rememberSearch(p.repo, search.Record{Mode: "history", Worktree: p.repo.Path, Query: gitread.Query{Text: "keep unchanged"}})
	key := p.repo.Identity()
	old := slices.Clone(a.prefs.Searches[key])
	id := old[0].ID
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	os.WriteFile(blocked, []byte("keep"), 0600)
	t.Setenv("XGGIT_STATE_DIR", blocked)
	r = a.ExecuteUICommand(a.pageCommandRequest("search.record.manage", string(cmdexec.EncodeArgs(actionExample{Mode: "star", Target: id}))))
	if r.Status != "failed" || len(r.Receipts) != 0 || !reflect.DeepEqual(old, a.prefs.Searches[key]) {
		t.Fatal("failed search save changed collection", r)
	}
}

func TestRepositoryPreferenceSidebarDefaultFolderCompatibility(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	set := func(args preferenceExample) { t.Helper(); preferenceRun(t, a, "sidebar.configure", args) }
	set(preferenceExample{Sort: "folders-recent"})
	set(preferenceExample{Group: "branches", Sort: "name", FoldersFirst: cmdexec.Bool(false)})
	set(preferenceExample{Sort: "name"})
	if sidebar.Describe(p.sidebar, "").Sort != "folders-name" || s.current().sidebar.Group("BRANCHES").FoldersFirst || !s.current().sidebar.Group("REMOTE / origin").FoldersFirst {
		t.Fatal(p.sidebar.Sort(), p.sidebar.Orders())
	}
	set(preferenceExample{FoldersFirst: cmdexec.Bool(false)})
	if sidebar.Describe(p.sidebar, "").Sort != "name" {
		t.Fatal(p.sidebar.Sort())
	}
	set(preferenceExample{Sort: "recent", FoldersFirst: cmdexec.Bool(true)})
	set(preferenceExample{Group: "branches", Reset: cmdexec.Bool(true)})
	if o := s.current().sidebar.Group("BRANCHES"); !o.FoldersFirst || o.Order != "最近提交" {
		t.Fatal(o)
	}
	a.selectPanelCommand("sidebar.configure")
	d, _ := findCommand("sidebar.configure")
	var fields map[string]any
	if err := json.Unmarshal(a.panelCommandArguments(d.UICommandSpec), &fields); err != nil {
		t.Fatal(err)
	}
	if fields["sort"] != "recent" || fields["foldersFirst"] != true || fields["starredFirst"] != nil {
		t.Fatal(fields)
	}
	if got := a.commandSuggestions("sidebar.configure", "sort").IDs; !slices.Equal(got, []string{"name", "recent"}) {
		t.Fatal(got)
	}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(savedCommandPanel{ID: "sidebar.configure", Values: map[string]string{"sort": "folders-name"}})
	if v := b.commandPanel.Values(); v["sort"] != "name" || v["foldersFirst"] != "true" || b.commands.Count() != 0 {
		t.Fatal(v)
	}
}

func TestSidebarOfABackgroundPageDoesNotDependOnTheRepositoryInFront(t *testing.T) {
	a, p, _ := readingFixture(t)
	r := &gitread.Repo{Path: "/other-repository", Common: "/other-repository/.git"}
	front := &session{repo: r, pages: workspacenav.Of(newPage(r, "front", "history")), unavailable: savedPlaceholder(savedSession{})}
	a.sessions.Append(front)
	a.sessions.SelectAt(1)
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Page: p.ID(), Query: cmdexec.Text("background")})
	if p.sidebar.Filter() != "background" || front.current().sidebar.Filter() != "" || a.current() != front {
		t.Fatal(p.sidebar.Filter(), front.current().sidebar.Filter())
	}
	refused := a.ExecuteUICommand(a.pageCommandRequest("sidebar.configure", string(cmdexec.EncodeArgs(termExample{Page: front.current().ID(), Query: cmdexec.Text("x")}))))
	if refused.Status != "rejected" || refused.Error.Message != "仓库暂不可用，请重试" {
		t.Fatal(refused.Status, refused.Error)
	}
}

func TestMovingAFavoriteEndsAnotherOrder(t *testing.T) {
	a, _, _ := readingFixture(t)
	s := a.current()
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: "1", Label: "b"}, {Kind: "commit", Target: "2", Label: "a"}, {Kind: "commit", Target: "3", Label: "c"}}
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "favorites", Sort: "name"})
	preferenceRun(t, a, "favorite.move", preferenceExample{Kind: "commit", Target: "3", Direction: "first"})
	if got := s.current().sidebar.Group(sidebar.Favorites).Order; got != sidebar.Custom || a.prefs.Stars[s.repo.Identity()][0].Target != "3" {
		t.Fatal(got, a.prefs.Stars)
	}
}

// The sidebar shows the names in order, and the favorites were already kept in
// the order that the move asks for.
func TestMovingAFavoriteToItsKeptPlaceShowsThatOrder(t *testing.T) {
	a, _, _ := readingFixture(t)
	s := a.current()
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: "1", Label: "b"}, {Kind: "commit", Target: "2", Label: "a"}}
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "favorites", Sort: "name"})
	preferenceRun(t, a, "favorite.move", preferenceExample{Kind: "commit", Target: "1", Direction: "first"})
	if got := s.current().sidebar.Group(sidebar.Favorites).Order; got != sidebar.Custom {
		t.Fatal(got)
	}
}

func TestSidebarSettingsAreSavedAtOnce(t *testing.T) {
	a, _, _ := readingFixture(t)
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "tags", Sort: "recent"})
	b := &App{}
	b.load()
	if saved := b.prefs.OpenSessions; len(saved) != 1 || saved[0].Pages[0].Sidebar.GroupSort[sidebar.Tags].Order != sidebar.ByUpdate {
		t.Fatal("not saved")
	}
}

func TestRepositoryHostRefusesWhatIsGone(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	for name, target := range map[string]availabilityContext{"no repository": {App: a, page: p}, "no reader": {App: a, owner: &session{}, page: p}, "no page": {App: a, owner: s}} {
		if target.repositoryHost().Ready() == nil {
			t.Error(name, "was accepted")
		}
	}
	h := availabilityContext{App: a, owner: s, page: p}.repositoryHost()
	if h.Ready() != nil || h.Guard().Owner.RepoIdentity != s.repo.Identity() || h.Guard().SourceEpoch == 0 {
		t.Fatal(h.Ready(), h.Guard())
	}
	if other := (availabilityContext{App: a, owner: &session{repo: s.repo}, page: p}).repositoryHost(); !reflect.DeepEqual(other.Guard(), cmdkernel.Guard{}) {
		t.Fatal(other.Guard())
	}
	if none := (availabilityContext{App: a}).repositoryHost(); !reflect.DeepEqual(none.Guard(), cmdkernel.Guard{}) {
		t.Fatal(none.Guard())
	}
}

func TestTheFirstPreferenceOfTheSettings(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	a.prefs.Stars, a.prefs.Searches = nil, nil
	preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)})
	install, err := availabilityContext{App: a, owner: a.current(), page: p}.searchHost().SavedSearches().Save([]search.Record{{ID: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if install(); len(a.prefs.Stars) != 1 || a.prefs.Searches[p.repo.Identity()][0].ID != "x" {
		t.Fatal(a.prefs.Stars, a.prefs.Searches)
	}
}

func TestAPreferenceLeavesTheUndoOfOtherRepositoriesAlone(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	r := &gitread.Repo{Path: "/other-repository", Common: "/other-repository/.git"}
	other := &session{repo: r, pages: workspacenav.Of(newPage(r, "front", "history"))}
	a.sessions.Append(other)
	stopped := map[*session]int{}
	for _, s := range a.sessions.All() {
		s.undoRun.cancel = func() { stopped[s]++ }
	}
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "tags", Sort: "recent"})
	preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)})
	if stopped[a.current()] != 2 || stopped[other] != 0 {
		t.Fatal(stopped[a.current()], stopped[other])
	}
	for id, want := range map[string]commandUndo{"favorite.set": "favorite", "favorite.move": undoNone, "sidebar.configure": undoNone} {
		if d, _ := findCommand(id); d.undo != want {
			t.Error(id, d.undo)
		}
	}
}

func TestRepositoryPreferencesWaitForAnOpenPanel(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.navigator = a.navigator.WithOpen(true)
	for id, args := range map[string]preferenceExample{
		"favorite.set":         {Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)},
		"favorite.move":        {Kind: "commit", Target: p.CommitID(), Direction: "up"},
		"search.record.manage": {Target: "record", Mode: "delete"},
		"sidebar.configure":    {Page: p.ID(), Sort: "name"},
	} {
		r := a.ExecuteUICommand(commandRequest(id, string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || r.Error.Message != "请先关闭当前面板" {
			t.Error(id, r.Status, r.Error)
		}
	}
}

// The form judges the repository that it names, with what has been entered.
func TestPreferenceFormsJudgeTheirOwnTarget(t *testing.T) {
	a, p, _ := readingFixture(t)
	target := p.CommitID()
	for _, tc := range []struct {
		id     string
		values map[string]string
		want   string
	}{
		{"favorite.set", map[string]string{"kind": "commit", "target": target, "enabled": "true"}, ""},
		{"favorite.set", map[string]string{"kind": "commit", "target": "", "enabled": "true"}, "参数不能为空：target"},
		{"favorite.move", map[string]string{"kind": "commit", "target": target, "direction": "sideways"}, "参数值无效：direction"},
		{"favorite.set", map[string]string{"kind": "commit", "target": target, "enabled": "true", "repository": "gone"}, "目标仓库或页面已关闭，请重新选择"},
		{"sidebar.configure", map[string]string{"sort": "name"}, "缺少参数：page"},
	} {
		d, _ := findCommand(tc.id)
		values := map[string]string{"repository": a.repositoryCommandKey(a.current())}
		for name, value := range tc.values {
			values[name] = value
		}
		a.commandPanel.State = a.commandPanel.WithForm(tc.id, values)
		if got := a.commandFormDisabled(d.UICommandSpec); got != tc.want {
			t.Error(tc.id, tc.values, got)
		}
	}
}

// A form must discover every mode the sidebar offers. The suggestions are
// ranked for typing, independently of the menu's presentation order.
func TestSidebarFormFindsEveryVisibleMode(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	var modes []string
	ui.NewTester(func(c *ui.Context) {
		modes = modes[:0]
		for _, m := range a.sidebarProjection(c, s).model.Values().Sidebar.Modes {
			modes = append(modes, m.ID)
		}
	}, 1100, 720)
	if !slices.Equal(modes, []string{"all", "references", "selected", "hidden"}) {
		t.Fatal("menu order", modes)
	}
	for _, id := range modes {
		result := preferenceRun(t, a, "sidebar.configure", preferenceExample{Mode: id})
		if result.Status != "completed" || p.sidebar.ModeID() != id || a.commandFormDefaults("sidebar.configure")["mode"] != id || a.UIState().Repositories[0].SidebarPreferences.Mode != id {
			t.Fatal("mode did not round-trip", id, result.Status, p.sidebar.ModeID())
		}
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "sidebar.configure"})
	slices.Sort(modes)
	// A complete value opens the full menu again so it can be replaced.
	for _, text := range append([]string{"", "sel"}, modes...) {
		want := modes
		if text == "sel" {
			want = []string{"selected"}
		}
		a.commandPanel.State = a.commandPanel.WithField("mode", text)
		panel := projectedCommandFrame(a, false).model.Values().Panel
		var got []string
		for _, f := range panel.Fields {
			if f.Name == "mode" {
				for _, v := range f.Suggestions {
					got = append(got, v.ID)
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("mode %q offered %v, want %v", text, got, want)
		}
	}
}
