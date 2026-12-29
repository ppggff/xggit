package app

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchview"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func resultFacts(r cmdexec.Result, kind string) []cmdkernel.Effect {
	var out []cmdkernel.Effect
	for _, rec := range r.Receipts {
		for _, f := range rec.Effects {
			if f.Kind == kind {
				out = append(out, f)
			}
		}
	}
	return out
}
func resultSearchFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
	return a, a.current().current(), wait
}
func TestResultSelectionCandidatesDoNotMutateModelAndUseCompactCommands(t *testing.T) {
	a, p, wait := resultSearchFixture(t)
	s := a.current()
	selectIntent := func(intent searchview.Selection) {
		t.Helper()
		var frame searchFrame
		ui.NewTester(func(c *ui.Context) { frame = a.projectSearch(c, s, p) }, 900, 450)
		_, client := a.bindSearchCommands(frame)
		intent.Projection, intent.Base, intent.Source = frame.drawn.Document, frame.model.Values().SelectionToken, "button"
		got := client.Select(intent)
		if !got.Accepted || got.Error != "" {
			t.Fatal("finite native selection rejected", got)
		}
		wait(mustUICommandResult(t, a, a.commands.LatestID()))
	}
	row, selected := p.search.Row(), p.search.Marked().Sorted()
	intent := searchview.Selection{Mode: "ranges", Cursor: 3, Ranges: []searchview.Range{{First: 1, Last: 1, Operation: "remove"}, {First: 2, Last: 2, Operation: "add"}, {First: 4, Last: 4, Operation: "add"}}}
	if p.search.Row() != row || !reflect.DeepEqual(selected, p.search.Marked().Sorted()) {
		t.Fatal("candidate mutated canonical model")
	}
	selectIntent(intent)
	if p.search.Row() != 2 || !reflect.DeepEqual(p.search.Marked().Sorted(), []int{1, 3}) {
		t.Fatal("cursor and set conflated", p.search.Row(), p.search.Marked().Sorted())
	}
	state := a.UIState().Repositories[0].Pages[s.pages.Index()].ResultNavigation
	if state.SelectedCount != 2 || state.Index != 3 || state.ProjectionToken == "" || state.SelectionToken == "" || state.SelectionKey == "" {
		t.Fatal(state)
	}
	selectIntent(searchview.Selection{Mode: "ranges", Cursor: 2, Ranges: []searchview.Range{{First: 1, Last: 1, Operation: "remove"}}})
	if p.search.Row() != 1 || p.search.Marked().Len() != 2 {
		t.Fatal("cursor-only gesture replaced selection")
	}
	selectIntent(searchview.Selection{Mode: "clear", Cursor: 4})
	if p.search.Marked().Len() != 0 || p.search.Row() != 3 {
		t.Fatal("empty selection lost cursor")
	}
}
func TestResultSelectionLargeAllRangesTokensAndDetachedFacts(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	p.installPageState(p.WithKind("search"))
	p.installPageState(p.WithRevision(strings.Repeat("a", 64)))
	hits := make([]gitread.Match, 100000)
	for i := range hits {
		hits[i] = gitread.Match{Path: "file.txt", Line: i + 1}
	}
	showMatches(p, search.Query{Text: "x"}, hits...)
	showNearby(p, "cached")
	args := searchExample{Mode: "all", ProjectionToken: resultProjectionToken(p), SelectionToken: resultSelectionToken(p)}
	r := a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" || p.search.Marked().Len() != len(p.search.Matches()) || len(cmdexec.EncodeArgs(args)) > 1024 {
		t.Fatal("large all", r.Status, r.Error)
	}
	facts := resultFacts(r, "search.selection.applied")
	if len(facts) != 1 || feature.SelectionFact.In(facts[0].After).SelectedCount != 100000 || len(feature.SelectionFact.In(facts[0].After).SelectionKey) != 64 {
		t.Fatal("bounded fact", facts)
	}
	b, _ := json.Marshal(r)
	if len(b) > 8192 {
		t.Fatal("selection body leaked", len(b))
	}
	feature.SelectionFact.In(facts[0].After).Path = "external mutation"
	r2, _ := a.UICommandResult(r.RequestID)
	if feature.SelectionFact.In(resultFacts(r2, "search.selection.applied")[0].After).Path == "external mutation" {
		t.Fatal("fact alias")
	}
	stale := args
	stale.Mode = "clear"
	r = a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(stale))))
	if r.Status != "rejected" || p.search.Marked().Len() != 100000 {
		t.Fatal("stale selection accepted")
	}
	for _, raw := range []string{`{"mode":"all"}`, `{"mode":"range","first":"0","last":"2"}`, `{"mode":"clear","path":"x"}`} {
		r = a.ExecuteUICommand(a.pageCommandRequest("search.select", raw))
		if r.Status != "rejected" {
			t.Fatal("invalid admitted", raw, r.Status)
		}
	}
	args = searchExample{Mode: "ranges", ProjectionToken: resultProjectionToken(p), Ranges: []cmdexec.SelectionRange{{First: "2", Last: "99999", Operation: "remove"}}}
	r = a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" || !reflect.DeepEqual(p.search.Marked().Sorted(), []int{0, 99999}) {
		t.Fatal("range removal", r.Error)
	}
	old := resultProjectionToken(p)
	showMatches(p, p.search.Query(), slices.Clone(p.search.Matches())...)
	args.ProjectionToken = old
	r = a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(args))))
	if r.Status != "rejected" {
		t.Fatal("replaced results accepted")
	}
}
func TestResultSelectionTableKeyboardAndNativeEditAll(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	tt := ui.NewTester(a.view, 1100, 800)
	settleKeyboard(tt)
	if err := tt.Click("deep/nested/你好 file.go"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.commands.Len() == 0 || a.commands.Execution(a.commands.LatestID()).Result.CommandID != "search.select" {
		t.Fatal("mouse bypassed command")
	}
	tt.Key(ui.Cmd, ui.Key2)
	settleKeyboard(tt)
	tt.Command("selectAll")
	settleKeyboard(tt)
	if p.search.Marked().Len() != len(p.search.Matches()) {
		t.Fatal("native Edit All bypassed", p.search.Marked().Len(), len(p.search.Matches()))
	}
	tt.Key(0, ui.KeyDown)
	settleKeyboard(tt)
	if p.search.Marked().Len() != 1 {
		t.Fatal("keyboard selection")
	}
	p.searchJob.Stop()
}
func TestResultSelectionContextFailureCancellationStaleAndBackground(t *testing.T) {
	for _, change := range []string{"cancel", "selection", "projection", "source", "epoch", "closed", "background", "failure"} {
		t.Run(change, func(t *testing.T) {
			a, p, _ := resultSearchFixture(t)
			s := a.current()
			q := fileSelectionQueue(a)
			if change == "failure" {
				p.installPageState(p.WithRevision(strings.Repeat("f", 40)))
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("search.select", `{"path":"other.txt","line":"1"}`))
			if r.Status != "accepted" || len(resultFacts(r, "search.selection.applied")) != 1 {
				t.Fatal("missing selection publication", r.Status, r.Error)
			}
			switch change {
			case "cancel":
				rr := a.ExecuteUICommand(a.pageCommandRequest("task.cancel", string(cmdexec.EncodeArgs(jobExample{Job: "search-context", Page: p.ID()}))))
				if rr.Status != "completed" {
					t.Fatal(rr.Error)
				}
			case "selection":
				selectRows(p, 0, 0)
			case "projection":
				p.search = p.search.WithResults(p.search.Again(), foundMatches(p.search.Query(), slices.Clone(p.search.Matches())...))
			case "source":
				p.installPageState(p.WithRevision(strings.Repeat("b", 40)))
			case "epoch":
				s.commandEpoch++
			case "closed":
				s.pages = workspacenav.Restore(s.pages.Snapshot()[:1], 0)
			case "background":
				s.pages.Append(newPage(p.repo, "foreground", "tag"))
				s.pages.SelectAt(s.pages.Len() - 1)
			}
			fileSelectionApply(t, q)
			done, _ := a.UICommandResult(r.RequestID)
			ready := 0
			for _, rec := range done.Receipts {
				for _, fact := range rec.Effects {
					if feature.BodyFact.In(fact.After) != nil && feature.BodyFact.In(fact.After).Kind == "search-context" && feature.BodyFact.In(fact.After).Status == "ready" {
						ready++
					}
				}
			}
			if change == "background" {
				if done.Status != "completed" || ready != 1 || s.current() == p {
					t.Fatal("background publication", done.Status)
				}
			} else if change == "failure" {
				if done.Status != "failed" || p.searchJob.Err == "" || ready != 0 {
					t.Fatal("failed context", done.Status)
				}
			} else if done.Status != "canceled" || ready != 0 {
				t.Fatal("late context", done.Status, ready)
			}
		})
	}
}
func TestBlameSelectionCandidateCommandsAndCancelPendingOpen(t *testing.T) {
	a, source, wait := readingFixture(t)
	readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: source.Comparison().New})
	p := a.current().current()
	s := a.current()
	old := p.blame.Row()
	frame := blameFrame{}
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectBlame(c, s, p) }, 800, 400)
	_ = tt
	row, _ := frame.model.Document().Row(2)
	args := searchExample{Page: p.ID(), ProjectionToken: frame.drawn.Document, SelectionToken: frame.model.Values().SelectionToken, Line: strconv.Itoa(row.Line), Target: row.OID, Reveal: cmdexec.Bool(false)}
	if p.blame.Row() != old {
		t.Fatal("projection mutated Blame")
	}
	r := readRun(t, a, wait, "blame.select", args)
	facts := resultFacts(r, "blame.selection.applied")
	if len(facts) != 1 || feature.SelectionFact.In(facts[0].After).Line != 3 {
		t.Fatal("Blame fact", facts)
	}
	q := fileSelectionQueue(a)
	s.pages.At(0).timeline = s.pages.At(0).timeline.WithCommits(nil)
	{
		nextGraph := s.pages.At(0).timeline.Graph()
		nextGraph.Rows = nil
		s.pages.At(0).timeline = s.pages.At(0).timeline.WithGraph(nextGraph)
	}
	opening := a.ExecuteUICommand(a.pageCommandRequest("blame.open", `{"line":"1"}`))
	if opening.Status != "accepted" {
		t.Fatal(opening.Status, opening.Error)
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("blame.select", `{"line":"3"}`))
	done, _ := a.UICommandResult(opening.RequestID)
	if r.Status != "completed" || done.Status != "canceled" || p.blame.SelectedLine() != 3 {
		t.Fatal("selection failed to cancel old open", r.Status, done.Status)
	}
	fileSelectionApply(t, q)
	if s.current() != p {
		t.Fatal("late old open stole focus")
	}
	state := a.blameNavigationState(p)
	before := a.UIState().Token
	bad := a.ExecuteUICommand(a.pageCommandRequest("blame.select", string(cmdexec.EncodeArgs(searchExample{Line: "1", ProjectionToken: state.ProjectionToken, SelectionToken: "stale"}))))
	if bad.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("stale Blame changed state")
	}
}
func TestResultSelectionRestorationAndExplicitOwner(t *testing.T) {
	for _, kind := range []string{"search", "blame"} {
		t.Run(kind, func(t *testing.T) {
			a, source, wait := readingFixture(t)
			if kind == "search" {
				readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
			} else {
				readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: source.Comparison().New})
			}
			s, p := a.current(), a.current().current()
			if kind == "search" {
				readRun(t, a, wait, "search.select", searchExample{Mode: "all", ProjectionToken: resultProjectionToken(p)})
				readRun(t, a, wait, "search.select", searchExample{Mode: "toggle", Path: "other.txt", Line: "1", Cursor: "2"})
			} else {
				readRun(t, a, wait, "blame.select", searchExample{Line: "3"})
			}
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted selection draft"))
			data, _ := json.Marshal(capturePage(p))
			var saved savedPage
			json.Unmarshal(data, &saved)
			b := &App{prefs: defaults()}
			dest := newPage(p.repo, "restored", pagekind.Kind(kind))
			owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
			b.sessions = workspacenav.Of(owner)
			rq := fileSelectionQueue(b)
			dest.awaitRestore(&saved)
			b.readRestoredPage(owner, dest)
			for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy || dest.searchJob.Busy {
				fileSelectionApply(t, rq)
			}
			if b.commands.Count() != 0 || dest.timeline.Draft().Text() != p.timeline.Draft().Text() {
				t.Fatal("restore replayed/lost draft")
			}
			if kind == "search" {
				if !reflect.DeepEqual(p.search.MarkedMatches(), dest.search.MarkedMatches()) || p.search.Matches()[p.search.Row()].Path != dest.search.Matches()[dest.search.Row()].Path || p.search.Matches()[p.search.Row()].Line != dest.search.Matches()[dest.search.Row()].Line {
					t.Fatal("selection identity restoration")
				}
			} else if dest.blame.SelectedLine() != 3 {
				t.Fatal("Blame line restoration")
			}
			owner.stop()
			if b.bindingFactory != nil {
				b.bindingFactory.Close()
			}
			other := newPage(p.repo, "foreground", "tag")
			s.pages.Append(other)
			s.pages.SelectAt(s.pages.Len() - 1)
			id, args := "blame.select", searchExample{Line: "1", Page: p.ID()}
			if kind == "search" {
				id, args = "search.select", searchExample{Mode: "clear", Page: p.ID()}
			}
			r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
			if r.Status != "completed" || s.current() != other {
				t.Fatal("explicit background", r.Status, r.Error)
			}
		})
	}
}
func TestResultSelectionFormDoesNotSendHiddenArguments(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	a.selectPanelCommand("search.select")
	spec, _ := findCommand("search.select")
	v := a.commandPanel.Values()
	v["mode"] = "all"
	v["path"] = "stale"
	v["line"] = "stale"
	v["first"] = "bad"
	v["ranges"] = "invalid json"
	v["projectionToken"] = resultProjectionToken(p)
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), v)
	args, err := parseCommandArguments(spec, a.panelCommandArguments(spec.UICommandSpec))
	if err != nil {
		t.Fatal("hidden fields leaked", err)
	}
	selection, err := feature.Decode[search.SelectRequest](args.DomainRaw)
	if err != nil || selection.Path != "" || selection.Line != "" || len(selection.Ranges) != 0 || selection.First != "" {
		t.Fatal(args)
	}
	if !search.AsksToSelect("line", "replace") || search.AsksToSelect("line", "all") {
		t.Fatal("form visibility")
	}
}

func TestResultSelectionSetChangeKeepsPendingCursorContext(t *testing.T) {
	for _, mode := range []string{"all", "clear"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := resultSearchFixture(t)
			q := fileSelectionQueue(a)
			first := a.ExecuteUICommand(a.pageCommandRequest("search.select", `{"path":"other.txt","line":"1"}`))
			if first.Status != "accepted" {
				t.Fatal(first.Status, first.Error)
			}
			second := a.ExecuteUICommand(a.pageCommandRequest("search.select", string(cmdexec.EncodeArgs(searchExample{Mode: mode, ProjectionToken: resultProjectionToken(p)}))))
			if second.Status != "completed" || p.search.Ready() {
				t.Fatal("fixture", second.Status)
			}
			fileSelectionApply(t, q)
			done, _ := a.UICommandResult(first.RequestID)
			if path, _ := p.search.File(); done.Status != "completed" || !p.search.Ready() || path != "other.txt" {
				t.Fatal("set change stranded cursor context", done.Status)
			}
			if mode == "all" && p.search.Marked().Len() != len(p.search.Matches()) || mode == "clear" && p.search.Marked().Len() != 0 {
				t.Fatal("body reverted selected set")
			}
		})
	}
}

func TestResultSelectionDigestUsesResultIdentity(t *testing.T) {
	p := newPage(&gitread.Repo{}, "search", "search")
	digest := func(first, second string) string {
		showMatches(p, search.Query{}, gitread.Match{Path: first, Line: 1}, gitread.Match{Path: second, Line: 2})
		selectRows(p, 0, 0, 1)
		return resultProjection(p).Summary().SelectionKey
	}
	a, b := digest("a", "b"), digest("c", "d")
	if a == b {
		t.Fatal("different result identities share a selected-set digest")
	}
}
