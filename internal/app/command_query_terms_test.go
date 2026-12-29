package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

func TestCommandQueryTermEditingTarget(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	run := func(args cmdexec.Payload) {
		t.Helper()
		readRun(t, a, f.wait, "history.find", args)
	}
	run(termExample{Mode: "expression", Query: cmdexec.Text("/message First OR /message Other")})
	run(actionExample{Mode: "edit", Target: "1"})
	run(termExample{Query: cmdexec.Text("Second")})
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1060, 510)
	before := a.commands.Len()
	if err := tt.Click("OR"); err != nil {
		t.Fatal(err)
	}
	f.command(t, before, "history.find")
	terms := f.pageState(t).HistorySearch.Locate
	if len(terms) != 2 || terms[1].Or || terms[1].Text != "Second" || p.timeline.Find().Editing != "1" {
		t.Fatalf("changing a join must not append the replacement draft: %+v", terms)
	}
	run(actionExample{Mode: "remove", Target: "0"})
	if p.timeline.Find().Editing != "0" || p.timeline.Find().Query != "Second" {
		t.Fatal("removing an earlier condition lost the edit target", p.timeline.Find())
	}
	run(actionExample{Mode: "group", Target: "0:0"})
	run(actionExample{Mode: "negate-group", Target: "0:0:0"})
	saved := roundTripFindPage(t, capturePage(p))
	if v := saved.Inputs.Find; v != p.timeline.Find() || len(searchterm.Of(v)) != 1 || searchterm.Of(v)[0].Open != "!" {
		t.Fatal("edited term or its group lost on restore", v)
	}
	run(actionExample{Mode: "remove-group", Target: "0:0:0"})
	if v := p.timeline.Find(); v.Editing != "" || v.Query != "" || len(searchterm.Of(v)) != 0 {
		t.Fatal("deleting the edited group revived its draft", v)
	}
}

// A small edit must cross the command boundary as an edit, regardless of
// the length of existing terms or how much quoting their display requires.
func TestCommandQueryTermCommand(t *testing.T) {
	f := newQueryFixture(t)
	for _, scope := range []string{"filter", ""} {
		for _, r := range []automation.UIFindRequest{
			{Action: "join", Target: "1", Join: "or"},
			{Action: "replace", Target: "0", Expr: cmdexec.Text("/message Second")},
			{Action: "add", Join: "and", Expr: cmdexec.Text("/author Fixture")},
			{Action: "group", Target: "0:1"},
			{Action: "exclude", Target: "1"},
			{Action: "negate-group", Target: "0:1:0"},
			{Action: "ungroup", Target: "0:1:0"},
			{Action: "remove", Target: "1"},
			{Action: "remove-group", Target: "0:1:0"},
		} {
			r.Scope = scope
			id, args, err := f.app.cliHistoryCommand(f.app.current(), f.page, &r)
			mode, command := r.Action, "history.find"
			if mode == "add" {
				mode = "append"
			}
			if scope == "filter" {
				command = "history.search"
			}
			var wire map[string]any
			if err != nil || json.Unmarshal(cmdexec.EncodeArgs(args), &wire) != nil || id != command || args.Mode != mode ||
				args.Scope != "effective" || args.Target != r.Target || r.Join != "" && wire["join"] != r.Join ||
				r.Expr != nil && wire["query"] != *r.Expr || r.Expr == nil && wire["query"] != nil {
				t.Fatalf("lost %s %s intent: %s, %v, %v", command, r.Action, id, wire, err)
			}
		}
	}
}

func TestCommandQueryTermEffectiveDraft(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message First")})
	readRun(t, a, f.wait, "history.find", historyMenuInput{Query: cmdexec.Text("/message Second")})
	before := f.pageState(t).HistorySearch.Locate
	for range 2 {
		v := f.find(t, automation.UIFindRequest{Action: "join", Target: "1", Join: "or"})
		terms := f.pageState(t).HistorySearch.Locate
		if len(terms) != 2 || !terms[1].Or || v.Count != 1 || p.timeline.Find().Query != "" || p.timeline.Find().Editing != "" {
			t.Fatalf("explicit join did not update the live terms once: %+v, hits=%d", terms, v.Count)
		}
	}
	if !slices.Equal(before, []gitread.HistoryTerm{{Kind: "提交信息", Text: "First"}, {Kind: "提交信息", Text: "Second"}}) {
		t.Fatal("previous observation changed", before)
	}
}

// Run the same sequence as native chip commands and then through the local
// protocol. Compare both queries, the actual Git results and restored values.
func TestCommandQueryTermParity(t *testing.T) {
	for _, scope := range []string{"filter", "locate"} {
		t.Run(scope, func(t *testing.T) {
			f := newQueryFixture(t)
			a, p := f.app, f.page
			readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
			id := "history.search"
			if scope == "locate" {
				id = "history.find"
			}
			run := func(args cmdexec.Payload) {
				t.Helper()
				readRun(t, a, f.wait, id, args)
			}
			start := func() {
				run(termExample{Mode: "expression", Query: cmdexec.Text("/message First OR /message Second")})
			}
			type observed struct {
				terms []gitread.HistoryTerm
				wire  string
				ids   []string
			}
			check := func(want int) observed {
				t.Helper()
				for p.timeline.Find().Enabled && p.historyLocate().Status == "running" {
					fileSelectionApply(t, f.queue)
				}
				s := f.pageState(t).HistorySearch
				v := f.locateState(t)
				view := v.Search[scope].(map[string]any)
				terms, ids := s.Terms, p.historyIndex.IDs()
				saved := roundTripFindPage(t, capturePage(p))
				restored := saved.Query.Terms()
				if scope == "locate" {
					terms, ids = s.Locate, nil
					if matches := p.historyLocate().Matches; matches != nil {
						ids = matches.IDs()
					}
					if v.Find.Count != len(ids) {
						t.Fatal("find and Git hit count differ", v.Find.Count, ids)
					}
					restored = searchterm.Of(saved.Inputs.Find)
				}
				count := len(ids)
				if view["status"] != "complete" || count != want || view["matchCount"] != float64(want) ||
					!slices.Equal(terms, restored) || view["expression"] != searchterm.Format(terms) {
					t.Fatalf("want %d, got %d, %v, terms %v, saved %v", want, count, view, terms, restored)
				}
				return observed{terms, string(mustJSON([]any{view["terms"], view["groups"]})), slices.Clone(ids)}
			}
			steps := []struct {
				action, target, expr, join string
				hits                       int
			}{
				{"add", "", "/author Fixture OR /message Lost", "and", 2},
				{"group", "0:3", "", "", 2},
				{"negate-group", "0:3:0", "", "", 0},
				{"exclude", "1", "", "", 1},
				{"replace", "1", "/message First", "", 0},
				{"join", "1", "", "and", 2},
				{"ungroup", "0:3:0", "", "", 0},
				{"remove", "0", "", "", 1},
				{"remove-group", "1:2:0", "", "", 1},
				{"remove-group", "0:0:0", "", "", 2},
			}
			if scope == "locate" {
				// An empty locate has no hits. An empty filter shows all commits.
				steps[len(steps)-1].hits = 0
			}
			start()
			var expected []observed
			for _, step := range steps {
				args := termExample{Mode: step.action, Target: step.target}
				switch step.action {
				case "add":
					args.Mode, args.Query = "append", &step.expr
					if scope == "locate" {
						run(termExample{Query: &step.expr})
						args = termExample{Mode: "pin"}
					}
				case "replace":
					args.Query, args.Kind = cmdexec.Text("First"), "message"
					if scope == "locate" {
						run(actionExample{Mode: "edit", Target: step.target})
						run(termExample{Query: args.Query})
						args = termExample{Mode: "pin"}
					}
				}
				run(args)
				expected = append(expected, check(step.hits))
			}
			start()
			check(2)
			for i, step := range steps {
				r := automation.UIFindRequest{Action: step.action, Target: step.target, Join: step.join}
				if scope == "filter" {
					r.Scope = "filter"
				}
				if step.expr != "" {
					r.Expr = &step.expr
				}
				v := f.locateState(t)
				before := a.commands.Len()
				response := f.call(t, "cli.ui.find", automation.UIRequest{View: v.Find.ViewToken, Find: &r}, 5000, "")
				f.command(t, before, id)
				got := check(step.hits)
				if !response.Ready || !slices.Equal(got.terms, expected[i].terms) || got.wire != expected[i].wire || !slices.Equal(got.ids, expected[i].ids) {
					t.Fatalf("%s: command %v, CLI %v", step.action, expected[i], got)
				}
				if step.action == "join" {
					restored := restorePresentationPage(t, p)
					terms := restored.timeline.Query().Terms()
					if scope == "locate" {
						terms = searchterm.Of(restored.timeline.Find())
					}
					if !slices.Equal(terms, got.terms) {
						t.Fatal("workspace lost nested conditions", terms, got.terms)
					}
				}
			}
		})
	}
}

func TestCommandQueryTermRejections(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	const expr = "(/message First OR /message Second) AND /author Fixture"
	readRun(t, a, f.wait, "history.search", historyMenuInput{Mode: "expression", Query: cmdexec.Text(expr)})
	f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text(expr)})
	reject := func(id string, args termExample, r *automation.UIFindRequest) {
		t.Helper()
		token := f.locateState(t).Find.ViewToken
		roots, saved, receipt, index := a.commands.Len(), queryCheckpoint(p), a.automation.ui.Search(), p.historyIndex
		if r != nil {
			cliUICall(t, a, f.req, "find", automation.UIRequest{View: token, Find: r}, "invalid_arguments")
		}
		result := a.ExecuteUICommand(a.pageExportRequest(id, args))
		if result.Status != "rejected" || result.Error == nil || result.Error.Code != "invalid_arguments" {
			t.Fatalf("%s %v: %v %v", id, args.Mode, result.Status, result.Error)
		}
		if queryCheckpoint(p) != saved || f.locateState(t).Find.ViewToken != token || a.automation.ui.Search() != receipt || p.historyIndex != index || a.commands.Len() != roots {
			t.Fatal("rejected edit changed a command, query, token, index or receipt", args.Mode)
		}
	}
	for _, id := range []string{"history.find", "history.search"} {
		for _, r := range []automation.UIFindRequest{
			{Action: "join", Target: "0", Join: "or"},
			{Action: "replace", Target: "1", Expr: cmdexec.Text("NOT /message First")},
			{Action: "replace", Target: "0", Expr: cmdexec.Text("First AND Second")},
			{Action: "remove", Target: "99"},
			{Action: "group", Target: "1:2"},
			{Action: "ungroup", Target: "0:1:2"},
		} {
			if id == "history.search" {
				r.Scope = "filter"
			}
			reject(id, termExample{Mode: r.Action, Scope: "effective", Target: r.Target, Join: r.Join, Query: r.Expr}, &r)
		}
		for _, v := range []termExample{
			{Mode: "join", Scope: "effective", Target: "1"},
			{Mode: "append", Scope: "effective"},
			{Mode: "replace", Scope: "effective", Target: "1", Query: cmdexec.Text("x"), Kind: "message"},
			{Mode: "remove", Target: "1", Join: "or"},
			{Scope: "effective", Query: cmdexec.Text("First")},
		} {
			reject(id, v, nil)
		}
	}
	readRun(t, a, f.wait, "history.find", historyMenuInput{Query: cmdexec.Text("/message")})
	reject("history.find", termExample{Mode: "exclude", Target: "0", Scope: "effective"}, &automation.UIFindRequest{Action: "exclude", Target: "0"})
	readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "discard"})
	readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "filter"})
	reject("history.search", termExample{Mode: "convert"}, &automation.UIFindRequest{Action: "convert"})
}

func TestCommandQueryTermSmallEditLargeExpression(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	// Build valid terms in several ordinary commands. Sending their full
	// printed form back as command arguments would exceed the 16 KiB cap.
	for i := 0; i < 6; i++ {
		run := termExample{Mode: "locate", Kind: "message", Query: cmdexec.Text(strings.Repeat("x", 3000))}
		readRun(t, a, f.wait, "history.find", run)
		readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "pin"})
	}
	for p.historyLocate().Status == "running" {
		fileSelectionApply(t, f.queue)
	}
	before := f.pageState(t).HistorySearch.Locate
	if len(searchterm.Format(before)) <= 16<<10 {
		t.Fatal("short fixture")
	}
	f.find(t, automation.UIFindRequest{Action: "join", Target: "5", Join: "or"})
	after := f.pageState(t).HistorySearch.Locate
	if len(after) != 6 || !after[5].Or || !slices.Equal(before[:5], after[:5]) || before[5].Or || before[5].Text != after[5].Text {
		t.Fatal("mutated another term or lost the large edit")
	}
}

func TestCommandQueryTermPanel(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	for _, id := range []string{"history.search", "history.find"} {
		readRun(t, a, f.wait, id, termExample{Mode: "expression", Query: cmdexec.Text("/message First OR /message Second")})
		d, _ := findCommand(id)
		values := a.commandFormDefaults(id)
		// Stale text and field defaults must not leak into a join or a
		// later removal, even if a user switched operations in the form.
		values["scope"], values["mode"], values["target"], values["join"] = "effective", "join", "1", "and"
		values["kind"], values["query"], values["regexp"], values["direction"] = "message", "unused", "true", "next"
		for _, mode := range []string{"join", "remove"} {
			values["mode"] = mode
			a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), values)
			raw := a.panelCommandArguments(d.UICommandSpec)
			parsed, err := parseCommandArguments(d, raw)
			if err != nil {
				t.Fatal(err)
			}
			args, err := feature.Decode[history.FindRequest](parsed.DomainRaw)
			if err != nil || args.Mode != mode || args.Scope != "effective" || args.Target != "1" || args.Kind != "" || args.Query != nil || args.Regexp != nil || args.Direction != "" || (args.Join == "and") != (mode == "join") {
				t.Fatalf("%s %s unexpected fields: %s %v", id, mode, raw, err)
			}
			readRun(t, a, f.wait, id, termExample{Mode: args.Mode, Target: args.Target, Scope: args.Scope, Join: args.Join, Kind: args.Kind, Query: args.Query, Regexp: args.Regexp, Direction: args.Direction, Repository: args.Repository, Page: args.Page})
			terms := p.timeline.Terms()
			if id == "history.find" {
				terms = searchterm.Of(p.timeline.Find())
			}
			if mode == "join" && (len(terms) != 2 || terms[1].Or) || mode == "remove" && len(terms) != 1 {
				t.Fatal("wrong form result", terms)
			}
		}
	}
}

func TestCommandQueryTermIndependentInput(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	for _, kind := range []string{"ref", "code"} {
		readRun(t, a, f.wait, "history.search", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message First OR /message Second")})
		readRun(t, a, f.wait, "search.input", historyMenuInput{Kind: kind, Query: cmdexec.Text("")})
		readRun(t, a, f.wait, "history.search", historyMenuInput{Mode: "join", Target: "1"})
		if terms := p.timeline.Query().Terms(); len(terms) != 2 || terms[1].Or || p.historyIndex.Len() != 0 {
			t.Fatal("chip operation used the unrelated input mode", kind)
		}
		readRun(t, a, f.wait, "search.input", historyMenuInput{Kind: kind, Query: cmdexec.Text("")})
		b := a.commands.Len()
		f.call(t, "cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{Scope: "filter", Action: "join", Target: "1", Join: "or"}}, 5000, "")
		f.command(t, b, "history.search")
		if terms := p.timeline.Query().Terms(); len(terms) != 2 || !terms[1].Or || p.historyIndex.Len() != 2 || p != a.current().current() {
			t.Fatal("edit used the unrelated input mode", kind)
		}
	}
}

func TestCommandQueryTermFilterUndo(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	ensureUndoStorage(t, a)
	readRun(t, a, f.wait, "history.search", historyMenuInput{Mode: "expression", Query: cmdexec.Text("(/message First OR /message Second) AND /author Fixture")})
	readRun(t, a, f.wait, "history.filter.add", historyMenuInput{Path: "README.md"})
	before := p.timeline.Query().Terms()
	ids := slices.Clone(p.historyIndex.IDs())
	filters := slices.Clone(p.timeline.Query().Filters)
	if len(filters) == 0 || len(ids) != 2 {
		t.Fatal("expected a filtered two-commit baseline", p.timeline.Query(), ids)
	}
	roots := a.commands.Len()
	f.call(t, "cli.ui.find", automation.UIRequest{Find: &automation.UIFindRequest{
		Scope: "filter", Action: "replace", Target: "1", Expr: cmdexec.Text("/message missing"),
	}}, 5000, "")
	f.command(t, roots, "history.search")
	after := p.timeline.Query().Terms()
	if len(after) != 3 || after[1].Text != "missing" || !after[1].Or || after[1].Close != 1 ||
		!slices.Equal(p.historyIndex.IDs(), ids[1:]) || !slices.Equal(p.timeline.Query().Filters, filters) {
		t.Fatal("replacement lost grouping or the separate path filter", p.timeline.Query())
	}
	readRun(t, a, f.wait, "history.undo", cmdexec.Empty{})
	if !slices.Equal(p.timeline.Query().Terms(), before) || !slices.Equal(p.historyIndex.IDs(), ids) || !slices.Equal(p.timeline.Query().Filters, filters) {
		t.Fatal("undo did not restore the exact previous query")
	}
	readRun(t, a, f.wait, "history.redo", cmdexec.Empty{})
	if !slices.Equal(p.timeline.Query().Terms(), after) || !slices.Equal(p.historyIndex.IDs(), ids[1:]) || !slices.Equal(p.timeline.Query().Filters, filters) {
		t.Fatal("redo changed the query or scope")
	}
}
