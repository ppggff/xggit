package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestNavigatorOpenDefersOrdinaryCommitsAndPreservesSavedCandidates(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	s := a.current()
	recent := gitread.Commit{OID: strings.Repeat("1", 40), Message: "Current recent subject"}
	ordinary := gitread.Commit{OID: strings.Repeat("2", 40), Message: "Ordinary searchable subject"}
	favorite := gitread.Commit{OID: strings.Repeat("3", 40), Message: "Current favorite subject"}
	s.current().timeline = s.current().timeline.WithCommits([]gitread.Commit{recent, ordinary, favorite})
	p := newPage(s.repo, "second history tab", "history")
	p.timeline = p.timeline.WithCommits([]gitread.Commit{{OID: recent.OID, Message: "Duplicate subject on second tab"}})
	s.pages.Append(p)
	a.prefs.Recent[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: recent.OID, Label: "old recent label"}}
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: favorite.OID, Label: "old favorite label"}}

	want, total := rankNavigator(a.navigatorSources(), "", "全部")
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	n := &a.navigator
	if n.SourceIncludesCommits() || n.Total() != total || !reflect.DeepEqual(n.Matches(), want) {
		t.Fatal("deferred discovery diverged from full discovery")
	}
	for _, candidate := range n.Source().Rows() {
		if candidate.Target == ordinary.OID {
			t.Fatal("opening built an ordinary commit candidate")
		}
	}

	auxiliaryRun(t, a, "navigation.input", navigatorInput{Category: "commits", ProjectionToken: a.navigatorToken()})
	if !n.SourceIncludesCommits() || n.Total() != 3 {
		t.Fatal("unfiltered commit category did not include every distinct loaded commit")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "navigator"})
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "navigation.input", navigatorInput{Query: cmdexec.Text("Ordinary searchable"), ProjectionToken: a.navigatorToken()})
	if !n.SourceIncludesCommits() || n.Count() != 1 || n.Candidate(0).Target != ordinary.OID {
		t.Fatal("first search after reopen missed an ordinary commit")
	}
}

func TestNavigatorSlashSelectsCategoryAndKeepsLiteralRefSlash(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	tt := ui.NewTester(func(c *ui.Context) { a.paletteView(c) }, 540, 540)
	if err := tt.Click("快速跳转输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	if _, ok := tt.Find("筛选跳转类型"); !ok || a.navigator.Query() != "" {
		t.Fatal("slash did not open a local category picker", a.navigator.Query())
	}
	tt.Type("本地")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.UIState().Navigator; !got.Open || got.Category != "branches" || got.Query != "" {
		t.Fatal("category selection changed the query", got)
	}
	last := mustUICommandResult(t, a, a.commands.LatestID())
	if last.CommandID != "navigation.input" || last.Status != "completed" {
		t.Fatal("chooser bypassed the shared input command", last)
	}
	tt.Type("team")
	tt.Type("/")
	if a.navigator.Query() != "team/" {
		t.Fatal("literal slash in branch name was lost", a.navigator.Query())
	}
	if err := tt.Click("跳转类型"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("筛选跳转类型"); ok || !a.navigator.Open() || a.navigator.Query() != "team/" {
		t.Fatal("Escape closed the main panel or changed the draft", a.navigator.Open(), a.navigator.Query())
	}
	if err := tt.Click("恢复全部跳转类型"); err != nil {
		t.Fatal(err)
	}
	if state := a.UIState().Navigator; state.Category != "all" || state.Query != "team/" {
		t.Fatal("clearing the inline category changed the query", state)
	}
	if _, ok := tt.Find("恢复全部跳转类型"); ok {
		t.Fatal("default category still has a chip")
	}
	tt.Type("topic")
	if a.navigator.Query() != "team/topic" {
		t.Fatal("input lost focus or caret after clearing the category", a.navigator.Query())
	}
}

func TestNavigatorHashOffersVersionFilesThroughStableCommand(t *testing.T) {
	for _, keyboard := range []bool{true, false} {
		t.Run(map[bool]string{true: "abbreviation keyboard", false: "full hash command"}[keyboard], func(t *testing.T) {
			a, p, wait := readingFixture(t)
			full, err := p.repo.Resolve(t.Context(), "HEAD~1")
			if err != nil {
				t.Fatal(err)
			}
			hash := full
			if keyboard {
				hash = full[:10]
			}
			auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
			auxiliaryRun(t, a, "navigation.input", navigatorInput{Query: cmdexec.Text(hash)})
			state := a.UIState().Navigator
			if len(state.Candidates) < 2 || state.Candidates[0].Activation.ID != "history.locate" || state.Candidates[1].Activation.ID != "navigation.files.open" || state.Selected != state.Candidates[0].ID {
				t.Fatal("expected the existing default and one visible alternate", state)
			}
			action := state.Candidates[1].Activation
			if keyboard {
				tt := ui.NewTester(func(c *ui.Context) { a.paletteView(c) }, 540, 540)
				tt.Key(0, ui.KeyDown)
				tt.Key(0, ui.KeyEnter)
			} else {
				rejected := a.ExecuteUICommand(commandRequest("navigation.files.open", string(cmdexec.EncodeArgs(tabExample{Revision: full, Worktree: "/different-worktree"}))))
				if rejected.Status != "rejected" || versionWindow(a).Open {
					t.Fatal("different worktree was admitted", rejected)
				}
				if r := a.ExecuteUICommand(action); r.Status != "completed" {
					t.Fatal(r)
				}
			}
			v := a.UIState().VersionFiles
			if a.navigator.Open() || !v.Open || v.Loaded || v.Loading || v.RevisionDraft != hash {
				t.Fatal("picker did not receive an unloaded revision draft", v)
			}
			saved := a.versions.Save(a.versionsHost())
			a.restoreVersions(saved)
			if v := a.UIState().VersionFiles; !v.Open || v.RevisionDraft != hash || v.Loaded || v.Loading {
				t.Fatal("picker restore replayed or lost the revision draft", v)
			}
			readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			if v := a.UIState().VersionFiles; !v.Loaded || v.Revision != full {
				t.Fatal("explicit load did not read the target revision", v)
			}
		})
	}
}

func TestNavigationCommandsWithoutUIFrameAndPureState(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	s := a.UIState().Navigator
	if !s.Open || len(s.Candidates) == 0 || s.Selected == "" {
		t.Fatal("open requires UI frame", s)
	}
	first := ""
	for _, candidate := range s.Candidates {
		if candidate.ID != s.Selected && candidate.Disabled == "" {
			first = candidate.ID
			break
		}
	}
	if first == "" {
		t.Fatal("fixture has no other enabled candidate")
	}
	r := auxiliaryRun(t, a, "navigation.select", navigatorInput{Target: first, ProjectionToken: s.Token})
	if a.navigator.SelectedID() != first || len(a.operationStore().Snapshot()) != 2 {
		t.Fatal("selection not recorded", r)
	}
	query := "settings"
	selected := a.UIState().Navigator
	if selected.Token == s.Token {
		t.Fatal("selection did not invalidate old projection")
	}
	stale := a.ExecuteUICommand(a.pageCommandRequest("navigation.input", string(cmdexec.EncodeArgs(navigatorInput{Query: &query, ProjectionToken: s.Token}))))
	if stale.Status != "rejected" || len(stale.Receipts) != 0 || a.navigator.Query() != s.Query {
		t.Fatal("old selection projection accepted", stale)
	}
	auxiliaryRun(t, a, "navigation.input", navigatorInput{Query: &query, Category: "commands", ProjectionToken: selected.Token})
	n := a.UIState().Navigator
	if n.Query != query || n.Category != "commands" || len(n.Candidates) == 0 {
		t.Fatal("input not ranked", n)
	}
	if s.Token == n.Token {
		t.Fatal("input didn't fence old projection")
	}
	before := a.UIState()
	count := len(a.operationStore().Snapshot())
	for i := 0; i < 3; i++ {
		after := a.UIState()
		if !reflect.DeepEqual(before.Navigator, after.Navigator) || len(a.operationStore().Snapshot()) != count {
			t.Fatal("query executed/rebuilt")
		}
	}
	bad := a.ExecuteUICommand(a.pageCommandRequest("navigation.select", string(cmdexec.EncodeArgs(navigatorInput{Target: first, ProjectionToken: s.Token}))))
	if bad.Status != "rejected" || a.navigator.Query() != query {
		t.Fatal("stale projection accepted", bad)
	}
	for _, c := range n.Candidates {
		if c.Activation.ID == "" {
			t.Fatal("candidate has no stable activation", c)
		}
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "navigator"})
	bad = a.ExecuteUICommand(a.pageCommandRequest("navigation.input", `{"query":"closed"}`))
	if bad.Status != "rejected" {
		t.Fatal(bad)
	}
}

func TestNavigationInputRecoveryPreservesNonBestChoiceAndDoesNotExecute(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "navigation.input", navigatorInput{Query: cmdexec.Text("settings"), Category: "commands"})
	n := &a.navigator
	if n.Count() < 2 {
		t.Fatal("need choices", n.Count())
	}
	id := n.Candidate(1).ID
	auxiliaryRun(t, a, "navigation.select", navigatorInput{Target: id})
	token := a.navigatorToken()
	data, _ := a.workspaceSnapshot()
	var w workspaceState
	json.Unmarshal(data, &w)
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &w.Panels, input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}}
	b.restorePanels()
	tt := ui.NewTester(func(c *ui.Context) { b.beginWorkspaceFrame(); b.paletteView(c) }, 900, 650)
	tt.Frame()
	if !b.navigator.Open() || b.navigator.Query() != "settings" || b.navigator.Category() != "命令" || b.navigator.SelectedID() != id || b.settings.State.Open() || b.commands.Count() != 0 || b.navigatorToken() == token {
		t.Fatal("restoration lost selection or executed", b.navigator.SelectedID(), id, b.error)
	}
}

func TestCoordinatedCommandPrefillAndApplicationFactsStayWithParent(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.selectPanelCommand("history.search")
	r := auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	fs := presentationFacts(r, "panel.closed")
	if len(fs) != 1 || feature.PanelFact.In(fs[0].After).Panel != "commands" || !a.settings.State.Open() || a.commandPanel.Open() {
		t.Fatal("coordinator bypassed shared close", r)
	}
	if len(a.operationStore().Snapshot()) != 1 {
		t.Fatal("internal coordination created synthetic intent")
	}
	r = auxiliaryRun(t, a, "commands.open", formExample{Target: "history.select", Fields: []cmdexec.FormField{{Name: "mode", Value: "range"}, {Name: "ranges", Value: `[{"first":"1","last":"2"}]`}}})
	if !a.commandPanel.Open() || !a.settings.State.Open() || a.commandPanel.ID() != "history.select" || len(presentationFacts(r, "command.form.applied")) != 1 || len(presentationFacts(r, "panel.opened")) != 1 {
		t.Fatal("prefill did not publish", r)
	}
	before := a.snapshotCommandPanel()
	bad := a.ExecuteUICommand(a.pageCommandRequest("commands.open", `{"target":"history.search","fields":[{"name":"bogus","value":"no"}]}`))
	if bad.Status != "rejected" || !reflect.DeepEqual(before.Values, a.commandPanel.Values()) {
		t.Fatal("invalid prefill changed panel", bad)
	}
}

func TestRecordedCommandPrefillRestoresArraysWithoutRunning(t *testing.T) {
	a, _, _ := operationFixture(t)
	showHistory(a, true)
	id := a.operationStore().Begin("select-commit", "", "", "", nil)
	a.operationStore().Command(id, "history.select", "button", "recorded", json.RawMessage(`{"mode":"range","ranges":[{"first":"1","last":"2"}],"target":"pending"}`), 0)
	a.operationStore().Finish(id, "succeeded", nil, true)
	result := a.ExecuteUICommand(a.pageCommandRequest("commands.open", `{"operation":"`+id+`"}`))
	if a.operations.State.Open() || !a.commandPanel.Open() || a.commandPanel.ID() != "history.select" || !strings.Contains(a.commandPanel.Value("ranges"), `"first":"1"`) || a.commands.Count() != 1 || result.Status != "completed" || len(presentationFacts(result, "panel.closed")) != 1 {
		t.Fatal("record inspection executed/lost structured arguments", a.commandPanel.Values(), a.error, result.Status, result.Error)
	}
}

func TestNavigatorActivationClosesWithinOriginalCommand(t *testing.T) {
	a, _, _ := operationFixture(t)
	opened := auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	before := a.commands.Len()
	a.executeNavigator(navCandidate{Kind: "command", Command: "settings", Title: "Settings"})
	if a.navigator.Open() || a.navigator.Context() != nil || !a.settings.State.Open() || a.commands.Len() != before+1 {
		t.Fatal("activation changed original intent", a.error, a.commands.RequestIDs())
	}
	r, _ := a.UICommandResult(a.commands.RequestID(before))
	fs := presentationFacts(r, "panel.closed")
	if r.CommandID != "settings.open" || r.ActionID == opened.ActionID || len(fs) != 1 || feature.PanelFact.In(fs[0].After).Panel != "navigator" || len(a.operationStore().Snapshot()) != 2 {
		t.Fatal("closure detached from parent", r)
	}
}

func TestClosedNavigatorReleasesRepositoryContext(t *testing.T) {
	a, s, _ := operationFixture(t)
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	if a.navigator.Context() != s {
		t.Fatal("missing navigator owner")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "navigator"})
	a.prepareNavigatorPresentation()
	if n := &a.navigator; n.Context() != nil || n.Source().Rows() != nil || n.Matches() != nil || n.HasSourceHead() {
		t.Fatal("closed navigator retained its repository or candidates")
	}
	a.resume = &workspaceRuntime{panels: &savedPanels{savedNavigator: savedNavigator{NavigatorQuery: "kept"}}}
	a.restorePanels()
	if a.navigator.Context() != nil || a.navigator.Query() != "kept" {
		t.Fatal("restored closed navigator retained its repository or lost its query")
	}
}

func TestNavigationOpenLeavesCommandLayerAndDoesNotCancelUndo(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.selectPanelCommand("navigation.open")
	cancelled := false
	s.undoRun.cancel = func() { cancelled = true }
	r := auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	if a.commandPanel.Open() || !a.navigator.Open() || cancelled || len(presentationFacts(r, "panel.closed")) != 1 || len(a.operationStore().Snapshot()) != 1 {
		t.Fatal("navigator hidden under command layer or steered undo", r)
	}
}
