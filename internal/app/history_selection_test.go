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
	p.row = -1
	for i := 0; i < n; i++ {
		c := gitread.Commit{OID: fmt.Sprintf("%0*x", width, i+1), Message: fmt.Sprintf("selection subject %d", i), Shallow: true}
		p.commits = append(p.commits, c)
		row := graph.Row{Commit: &c}
		row.SetColorKey(c.OID)
		p.graph.Rows = append(p.graph.Rows, row)
	}
	p.graph.Lanes = 1
	t.Cleanup(func() {
		s.stop()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	return a, s, p
}

func selectHistory(t *testing.T, a *App, p *page, args cmdexec.Args) cmdexec.Result {
	t.Helper()
	args.Page = p.id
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
	all := cmdexec.Args{Mode: "all", Page: p.id, ProjectionToken: historyProjectionToken(p)}
	if len(cmdexec.EncodeArgs(all)) > 1024 {
		t.Fatal("bulk command expanded hashes")
	}
	r := selectHistory(t, a, p, all)
	if r.Status != "completed" || p.selected.Len() != 100000 || len(r.Receipts) != 1 || r.Target.SelectionCount != 100000 || len(r.Target.ObjectIDs) != 0 {
		t.Fatal(r.Status, p.selected.Len(), r.Target)
	}
	if encoded, _ := json.Marshal(r); len(encoded) > 8<<10 {
		t.Fatal("result retained full selected set", len(encoded))
	}
	if selectionOf(a.commands.executions[r.RequestID]).page != nil {
		t.Fatal("completed result retained page graph")
	}
	toggle := selectHistory(t, a, p, cmdexec.Args{Mode: "toggle", Target: p.commits[500].OID})
	if toggle.Status != "completed" || p.selected.Len() != 99999 || p.selected.Has(p.commits[500].OID) {
		t.Fatal(toggle.Status, p.selected.Len())
	}
	// The concrete native component verifies compression separately. Core accepts
	// the same compact actual visible interval without retaining widget state.
	args := cmdexec.Args{Mode: "ranges", Ranges: []cmdexec.SelectionRange{{First: p.commits[1500].OID, Last: p.commits[1999].OID, Operation: "remove"}}}
	if len(cmdexec.EncodeArgs(args)) > 1024 {
		t.Fatal("candidate delta was not compact", len(cmdexec.EncodeArgs(args)))
	}
	delta := selectHistory(t, a, p, args)
	if delta.Status != "completed" || p.selected.Len() != 99499 {
		t.Fatal(delta.Status, p.selected.Len(), string(cmdexec.EncodeArgs(args)))
	}
	if len(s.navigation.visits) > 2 {
		t.Fatal("paint/selection duplicated trail", len(s.navigation.visits))
	}
	clear := selectHistory(t, a, p, cmdexec.Args{Mode: "clear"})
	if clear.Status != "completed" || p.selected.Len() != 0 || p.commit.OID != "" {
		t.Fatal(clear)
	}
}

func TestHistorySelectionRejectsStaleAndMalformedWithoutCanceling(t *testing.T) {
	a, _, p := selectionFixture(t, 4, 40)
	first := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.commits[0].OID}})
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
	r := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.commits[0].OID}})
	if r.Status != "completed" {
		t.Fatal(r)
	}
	p.mode, p.Side, p.currentPath = 1, 1, "second.go"
	setBodySourceFixture(p, textCode("second.go", []byte("old-side source\n")))
	rememberDetail(p)
	seq := p.detailJob.Seq
	ready := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.commits[0].OID}})
	if ready.Status != "completed" || p.mode != 1 || p.Side != 1 || p.currentPath != "second.go" || !p.hasSource() || p.detailJob.Seq != seq {
		t.Fatal("ready path reset loaded reading", ready.Status, p.mode, p.Side)
	}
	otherRepo := &gitread.Repo{Path: "/other", Common: "/other/.git", EmptyTree: strings.Repeat("0", 40)}
	otherPage := newPage(otherRepo, "other", "history")
	otherPage.commits = slices.Clone(p.commits)
	otherPage.graph = graph.Layout{Rows: slices.Clone(p.graph.Rows), Lanes: 1}
	other := &session{repo: otherRepo, pages: workspacenav.Of(otherPage)}
	a.sessions.Append(other)
	// Explicit repository and page must not fall back to the foreground.
	args := cmdexec.Args{Repository: otherRepo.Identity(), Page: otherPage.id, Mode: "replace", Commits: []string{p.commits[1].OID}}
	result := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(args))))
	if result.Status != "completed" || !otherPage.selected.Has(p.commits[1].OID) || p.selected.Has(p.commits[1].OID) || a.current() != first || result.Target.Owner.RepoIdentity != otherRepo.Identity() {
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
	if p.selected.Len() != 1 || !p.selected.Has(p.commits[0].OID) {
		t.Fatal("native click did not commit selection", p.selected.Len(), a.error, len(a.commands.order))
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
	if p.selected.Len() != 2 || p.Comparison.New != p.commits[0].OID || p.Comparison.Old != p.commits[2].OID {
		t.Fatal("native pair/direction changed", p.Comparison)
	}
	if err := clickCommitTitle(tt, "selection subject 4", ui.Shift, false); err != nil {
		t.Fatal(err)
	}
	if p.selected.Len() < 3 {
		t.Fatal("native Shift lost multiple selection", p.selected.Len())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	if p.selected.Len() != 5 {
		t.Fatal("native select all failed", p.selected.Len())
	}
	tt.Key(0, ui.KeyUp)
	if p.selected.Len() != 1 {
		t.Fatal("native keyboard did not route through command", p.selected.Len())
	}
	count := len(a.actions.Snapshot())
	row := p.row
	tt.Command("selectAll")
	if p.selected.Len() != 5 || p.row != row || len(a.actions.Snapshot()) != count+1 {
		t.Fatal("native Edit-menu select-all bypassed/duplicated command", p.selected.Len(), len(a.actions.Snapshot())-count)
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
		row := p.row
		if menu {
			tt.Command("selectAll")
		} else {
			tt.Key(ui.Cmd, ui.KeyA)
		}
		if p.row != row || p.selected.Len() != 5 {
			t.Fatalf("menu=%v all changed focus: %d -> %d", menu, row, p.row)
		}
		tt.Key(ui.Shift, ui.KeyDown)
		selected := make([]bool, len(p.commits))
		for i, c := range p.commits {
			selected[i] = p.selected.Has(c.OID)
		}
		if !menu {
			expectedRow, expected = p.row, selected
		} else if p.row != expectedRow || !slices.Equal(selected, expected) {
			t.Fatalf("menu Shift navigation differs: row=%d selected=%v; want %d %v", p.row, selected, expectedRow, expected)
		}
	}
}

func TestHistorySelectionFormModesKeepIndependentArrayDrafts(t *testing.T) {
	a, _, p := selectionFixture(t, 3, 40)
	openTestPanel(t, a, "commands.open", cmdexec.Args{Target: "history.select"})
	d, _ := findCommand("history.select")
	for _, mode := range []string{"all", "clear", "replace"} {
		a.commands.panel.values["mode"] = mode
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
	if a.commands.panel.values["commits"] != "[]" {
		t.Fatal("switching mode destroyed array draft")
	}
	args := cmdexec.Args{Mode: "replace", Page: p.id, Commits: []string{p.commits[0].OID, p.commits[0].OID}}
	if got := selectHistory(t, a, p, args); got.Status != "completed" || p.selected.Len() != 1 {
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
