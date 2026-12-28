package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/operations"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func selectionFixture(t *testing.T, n, width int) (*App, *session, *page) {
	t.Helper()
	a, s, p := operationFixture(t)
	a.uiPost = func(func()) {} // Synthetic shallow commits do not require Git.
	p.timeline = p.timeline.WithRow(-1)
	{
		nextCommits := p.timeline.Commits()
		nextGraph := p.timeline.Graph()
		for i := 0; i < n; i++ {
			c := gitread.Commit{OID: fmt.Sprintf("%0*x", width, i+1), Message: fmt.Sprintf("selection subject %d", i), Shallow: true}
			nextCommits = append(nextCommits, c)
			row := graph.Row{Commit: &c}
			row.SetColorKey(c.OID)
			nextGraph.Rows = append(nextGraph.Rows, row)
		}
		nextGraph.Lanes = 1
		p.timeline = p.timeline.WithCommits(nextCommits).WithGraph(nextGraph)
	}

	t.Cleanup(func() {
		s.stop()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	return a, s, p
}

func selectHistory(t *testing.T, a *App, p *page, args historyChoiceInput) cmdexec.Result {
	t.Helper()
	args.Page = p.ID()
	if args.ProjectionToken == "" {
		args.ProjectionToken = historyProjectionToken(p)
	}
	if args.SelectionToken == "" {
		args.SelectionToken = historySelectionToken(p)
	}
	return a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(args))))
}

func TestHistorySelectionLargeSHA256CommandsStayCompact(t *testing.T) {
	a, s, p := selectionFixture(t, 100000, 64)
	all := historyChoiceInput{Mode: "all", Page: p.ID(), ProjectionToken: historyProjectionToken(p)}
	if len(cmdexec.EncodeArgs(all)) > 1024 {
		t.Fatal("bulk command expanded hashes")
	}
	r := selectHistory(t, a, p, all)
	if r.Status != "completed" || p.timeline.Selected().Len() != 100000 || len(r.Receipts) != 1 || r.Target.SelectionCount != 100000 || len(r.Target.ObjectIDs) != 0 {
		t.Fatal(r.Status, p.timeline.Selected().Len(), r.Target)
	}
	if encoded, _ := json.Marshal(r); len(encoded) > 8<<10 {
		t.Fatal("result retained full selected set", len(encoded))
	}
	if selectionOf(a.commands.Execution(r.RequestID)).page != nil {
		t.Fatal("completed result retained page graph")
	}
	toggle := selectHistory(t, a, p, historyChoiceInput{Mode: "toggle", Target: p.timeline.ID(500)})
	if toggle.Status != "completed" || p.timeline.Selected().Len() != 99999 || p.timeline.Selected().Has(p.timeline.ID(500)) {
		t.Fatal(toggle.Status, p.timeline.Selected().Len())
	}
	// The concrete native component verifies compression separately. Core accepts
	// the same compact actual visible interval without retaining widget state.
	args := historyChoiceInput{Mode: "ranges", Ranges: []cmdexec.SelectionRange{{First: p.timeline.ID(1500), Last: p.timeline.ID(1999), Operation: "remove"}}}
	if len(cmdexec.EncodeArgs(args)) > 1024 {
		t.Fatal("candidate delta was not compact", len(cmdexec.EncodeArgs(args)))
	}
	delta := selectHistory(t, a, p, args)
	if delta.Status != "completed" || p.timeline.Selected().Len() != 99499 {
		t.Fatal(delta.Status, p.timeline.Selected().Len(), string(cmdexec.EncodeArgs(args)))
	}
	if s.navigation.Len() > 2 {
		t.Fatal("paint/selection duplicated trail", s.navigation.Len())
	}
	clear := selectHistory(t, a, p, historyChoiceInput{Mode: "clear"})
	if clear.Status != "completed" || p.timeline.Selected().Len() != 0 || p.CommitID() != "" {
		t.Fatal(clear)
	}
}

func TestHistorySelectionRejectsStaleAndMalformedWithoutCanceling(t *testing.T) {
	a, _, p := selectionFixture(t, 4, 40)
	first := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0)}})
	if first.Status != "completed" {
		t.Fatal(first)
	}
	before := capturePage(p)
	seq := p.detailJob.Seq
	records := len(a.actions.Snapshot())
	cases := []string{
		`{"mode":"replace","commits":"oops"}`, `{"mode":"replace","commits":[null]}`, `{"mode":"replace","commits":[42]}`,
		`{"mode":"replace","commits":["deadbeef"]}`, `{"mode":"all","commits":[]}`, `{"mode":"toggle","target":"x"}`,
		`{"mode":"ranges","ranges":[{"first":"x","last":"x","operation":"add","shell":"bad"}]}`,
		`{"mode":"ranges","ranges":[null]}`, `{"mode":"range","first":"x","last":"x","operation":"invalid"}`,
		`{"mode":"all","projectionToken":"stale"}`, `{"mode":"clear","selectionToken":"stale"}`,
	}
	for _, args := range cases {
		r := a.ExecuteUICommand(a.pageCommandRequest("history.select", args))
		if r.Status != "rejected" || p.detailJob.Seq != seq || len(a.actions.Snapshot()) != records || !reflect.DeepEqual(before, capturePage(p)) {
			t.Fatal("rejection changed selection/read", args, r)
		}
	}
	tooLarge := `{"mode":"replace","commits":["` + strings.Repeat("a", 17000) + `"]}`
	if r := a.ExecuteUICommand(a.pageCommandRequest("history.select", tooLarge)); r.Status != "rejected" {
		t.Fatal("argument budget bypassed")
	}
}

func TestHistorySelectionExplicitOwnerAndReadyReadingArePreserved(t *testing.T) {
	a, first, p := selectionFixture(t, 3, 40)
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0)}})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	p.installPageState(p.WithMode(1).WithSide(1).WithPath("second.go"))
	setBodySourceFixture(p, textCode("second.go", []byte("old-side source\n")))
	rememberDetail(p)
	seq := p.detailJob.Seq
	ready := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0)}})
	if ready.Status != "completed" || p.Mode() != 1 || p.Side() != 1 || p.CurrentPath() != "second.go" || !p.hasSource() || p.detailJob.Seq != seq {
		t.Fatal("ready path reset loaded reading", ready.Status, p.Mode(), p.Side())
	}
	otherRepo := &gitread.Repo{Path: "/other", Common: "/other/.git", EmptyTree: strings.Repeat("0", 40)}
	otherPage := newPage(otherRepo, "other", "history")
	otherPage.timeline = otherPage.timeline.WithCommits(slices.Clone(p.timeline.Commits()))
	otherPage.timeline = otherPage.timeline.WithGraph(graph.Layout{Rows: slices.Clone(p.timeline.Graph().Rows), Lanes: 1})
	other := &session{repo: otherRepo, pages: workspacenav.Of(otherPage)}
	a.sessions.Append(other)
	// Explicit repository and page must not fall back to the foreground.
	args := historyChoiceInput{Repository: otherRepo.Identity(), Page: otherPage.ID(), Mode: "replace", Commits: []string{p.timeline.ID(1)}}
	result := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(args))))
	if result.Status != "completed" || !otherPage.timeline.Selected().Has(p.timeline.ID(1)) || p.timeline.Selected().Has(p.timeline.ID(1)) || a.current() != first || result.Target.Owner.RepoIdentity != otherRepo.Identity() {
		t.Fatal("explicit owner used active repository", result)
	}
}

func TestHistorySelectionNativeTableGesturesUseCommandAndOldBefore(t *testing.T) {
	a, _, p := selectionFixture(t, 5, 40)
	queue, _ := gitSettingQueue(t, a)
	_ = queue // Pair comparison reads are asynchronous; selection applies first.
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1100, 500)
	if err := clickCommitTitle(tt, "selection subject 0", 0, false); err != nil {
		t.Fatal(err)
	}
	if p.timeline.Selected().Len() != 1 || !p.timeline.Selected().Has(p.timeline.ID(0)) {
		t.Fatal("native click did not commit selection", p.timeline.Selected().Len(), a.error, a.commands.Len())
	}
	firstRecord := a.actions.Snapshot()[0]
	var before operations.Snapshot[savedPage]
	if json.Unmarshal(firstRecord.Before, &before) != nil || before.Page == nil || len(before.Page.Selected) != 0 {
		t.Fatal("before already contained widget candidate", string(firstRecord.Before))
	}
	if firstRecord.Command == nil || firstRecord.Command.ID != "history.select" {
		t.Fatal("click bypassed command", firstRecord)
	}
	if err := clickCommitTitle(tt, "selection subject 2", ui.Cmd, false); err != nil {
		t.Fatal(err)
	}
	if p.timeline.Selected().Len() != 2 || p.Comparison().New != p.timeline.ID(0) || p.Comparison().Old != p.timeline.ID(2) {
		t.Fatal("native pair/direction changed", p.Comparison())
	}
	if err := clickCommitTitle(tt, "selection subject 4", ui.Shift, false); err != nil {
		t.Fatal(err)
	}
	if p.timeline.Selected().Len() < 3 {
		t.Fatal("native Shift lost multiple selection", p.timeline.Selected().Len())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	if p.timeline.Selected().Len() != 5 {
		t.Fatal("native select all failed", p.timeline.Selected().Len())
	}
	tt.Key(0, ui.KeyUp)
	if p.timeline.Selected().Len() != 1 {
		t.Fatal("native keyboard did not route through command", p.timeline.Selected().Len())
	}
	count := len(a.actions.Snapshot())
	row := p.timeline.Row()
	tt.Command("selectAll")
	if p.timeline.Selected().Len() != 5 || p.timeline.Row() != row || len(a.actions.Snapshot()) != count+1 {
		t.Fatal("native Edit-menu select-all bypassed/duplicated command", p.timeline.Selected().Len(), len(a.actions.Snapshot())-count)
	}
	for _, record := range a.actions.Snapshot() {
		if record.Command == nil || record.Command.ID != "history.select" {
			t.Fatal("native gesture bypassed command", record.Kind)
		}
	}
}

func TestHistorySelectionMenuSelectAllKeepsKeyboardPivot(t *testing.T) {
	var expectedRow int
	var expected []bool
	for _, menu := range []bool{false, true} {
		a, _, p := selectionFixture(t, 5, 40)
		gitSettingQueue(t, a)
		tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1100, 500)
		if err := clickCommitTitle(tt, "selection subject 2", 0, false); err != nil {
			t.Fatal(err)
		}
		row := p.timeline.Row()
		if menu {
			tt.Command("selectAll")
		} else {
			tt.Key(ui.Cmd, ui.KeyA)
		}
		if p.timeline.Row() != row || p.timeline.Selected().Len() != 5 {
			t.Fatalf("menu=%v all changed focus: %d -> %d", menu, row, p.timeline.Row())
		}
		tt.Key(ui.Shift, ui.KeyDown)
		selected := make([]bool, p.timeline.Len())
		for i, c := range p.timeline.Commits() {
			selected[i] = p.timeline.Selected().Has(c.OID)
		}
		if !menu {
			expectedRow, expected = p.timeline.Row(), selected
		} else if p.timeline.Row() != expectedRow || !slices.Equal(selected, expected) {
			t.Fatalf("menu Shift navigation differs: row=%d selected=%v; want %d %v", p.timeline.Row(), selected, expectedRow, expected)
		}
	}
}

func TestHistorySelectionFormModesKeepIndependentArrayDrafts(t *testing.T) {
	a, _, p := selectionFixture(t, 3, 40)
	openTestPanel(t, a, "commands.open", formExample{Target: "history.select"})
	d, _ := findCommand("history.select")
	for _, mode := range []string{"all", "clear", "replace"} {
		a.commandPanel.State = a.commandPanel.WithField("mode", mode)
		raw := a.panelCommandArguments(d.UICommandSpec)
		var fields map[string]json.RawMessage
		json.Unmarshal(raw, &fields)
		if mode != "replace" && fields["commits"] != nil {
			t.Fatal("hidden array leaked into another mode", string(raw))
		}
		result := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(raw)))
		if result.Status != "completed" {
			t.Fatal(mode, result, string(raw))
		}
	}
	if a.commandPanel.Value("commits") != "[]" {
		t.Fatal("switching mode destroyed array draft")
	}
	args := historyChoiceInput{Mode: "replace", Page: p.ID(), Commits: []string{p.timeline.ID(0), p.timeline.ID(0)}}
	if got := selectHistory(t, a, p, args); got.Status != "completed" || p.timeline.Selected().Len() != 1 {
		t.Fatal("duplicate OIDs did not normalize", got)
	}
}

// The commit title is a passive hover anchor. Send input to the table row
// under its real bounds, which owns the selection and context menu.
func clickCommitTitle(tt *ui.Tester, label string, mods ui.Modifiers, menu bool) error {
	r, ok := tt.Find(label)
	if !ok || r.W <= 0 || r.H <= 0 {
		return fmt.Errorf("commit title %q is not visible", label)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	if menu {
		tt.RightClickAt(x, y)
	} else {
		tt.ClickAtWith(mods, x, y)
	}
	return nil
}

func TestHistorySelectionKeepsCrossRepositoryUndoSteering(t *testing.T) {
	a, p, q := historyReadFixture(t)
	owner := a.current()
	repo := &gitread.Repo{Path: "/another", Common: "/another/.git"}
	other := &session{repo: repo, pages: workspacenav.Of(newPage(repo, "other", "history"))}
	a.sessions.Append(other)
	stopped := map[*session]int{}
	for _, s := range a.sessions.All() {
		s.undoRun.cancel = func() { stopped[s]++ }
	}
	defer func() { owner.undoRun.cancel = nil; other.undoRun.cancel = nil }()
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, q, r) }
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if stopped[owner] != 1 || stopped[other] != 1 {
		t.Fatalf("selection canceled %d/%d pending undos", stopped[owner], stopped[other])
	}
	readRun(t, a, wait, "history.order", historyMenuInput{Sort: "topo"})
	if stopped[owner] != 2 || stopped[other] != 1 {
		t.Fatalf("page traversal canceled %d/%d pending undos", stopped[owner], stopped[other])
	}
}
