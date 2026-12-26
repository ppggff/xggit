package app

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/undo"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func draftFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Args{})
	return a, p, wait
}

func filterConditionKeys(a *App, p *page) (keys []string) {
	for _, c := range historyConditions(a.current(), p) {
		if strings.HasPrefix(c.key, "filter:") {
			keys = append(keys, c.key)
		}
	}
	return keys
}

// startAndStop accepts a command, then cancels its read or lets Git fail.
func startAndStop(t *testing.T, a *App, p *page, wait func(cmdexec.Result) cmdexec.Result, stop, id string, args cmdexec.Args) {
	t.Helper()
	git := a.prefs.GitExecutable
	if stop == "failure" {
		a.prefs.GitExecutable = t.TempDir() + "/missing-git"
	}
	args.Page = p.id
	r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
	if r.Status != "accepted" || !p.primaryJob.Busy {
		t.Fatal(id, r.Status, r.Error)
	}
	if stop == "cancel" {
		p.primaryJob.Stop()
	}
	if r = wait(r); r.Status == "completed" {
		t.Fatal(id, "read was not stopped")
	}
	a.prefs.GitExecutable = git
}

func TestHistoryActionsNeverSubmitUnsentInput(t *testing.T) {
	for _, tc := range []struct {
		id    string
		args  func(*App, *page) cmdexec.Args
		paths int
	}{
		{"history.filter.add", func(*App, *page) cmdexec.Args { return cmdexec.Args{Path: "other.txt"} }, 2},
		{"history.condition.remove", func(a *App, p *page) cmdexec.Args { return cmdexec.Args{Target: filterConditionKeys(a, p)[0]} }, 0},
		{"history.condition.remove", func(*App, *page) cmdexec.Args { return cmdexec.Args{Target: "all"} }, 0},
		{"history.order", func(*App, *page) cmdexec.Args { return cmdexec.Args{Sort: "topo"} }, 1},
		{"page.refresh", func(*App, *page) cmdexec.Args { return cmdexec.Args{} }, 1},
	} {
		t.Run(tc.id, func(t *testing.T) {
			a, p, wait := draftFixture(t)
			readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
			readRun(t, a, wait, "search.input", cmdexec.Args{Query: cmdexec.Text("First")})
			readRun(t, a, wait, tc.id, tc.args(a, p))
			if p.timeline.Query().Text != "" || p.timeline.Draft().Text() != "First" || len(p.timeline.Query().Filters) != tc.paths || p.timeline.Len() != 2 {
				t.Fatal("unsent text was submitted or lost", p.timeline.Query(), p.timeline.Draft(), p.timeline.Len())
			}
		})
	}
}

func TestStoppedHistoryEditKeepsAppliedConditions(t *testing.T) {
	for _, stop := range []string{"cancel", "failure"} {
		for _, edit := range []string{"add", "remove", "remove-text", "clear"} {
			t.Run(stop+"/"+edit, func(t *testing.T) {
				a, p, wait := draftFixture(t)
				readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
				readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
				applied, conditions := cloneUIQuery(p.timeline.Query()), historyConditions(a.current(), p)
				id, args := "history.filter.add", cmdexec.Args{Path: "deep"}
				switch edit {
				case "remove":
					id, args = "history.condition.remove", cmdexec.Args{Target: filterConditionKeys(a, p)[0]}
				case "remove-text":
					id, args = "history.condition.remove", cmdexec.Args{Target: "text"}
				case "clear":
					id, args = "history.filters.clear", cmdexec.Args{}
				}
				startAndStop(t, a, p, wait, stop, id, args)
				if !reflect.DeepEqual(p.timeline.Query(), applied) || !reflect.DeepEqual(historyConditions(a.current(), p), conditions) || p.timeline.Len() != 1 {
					t.Fatal("conditions no longer describe the list", p.timeline.Query(), applied)
				}
				if p.failedQuery == nil || reflect.DeepEqual(p.failedQuery.Query.Filters, applied.Filters) && p.failedQuery.Query.Text == applied.Text {
					t.Fatal("the stopped edit cannot be retried", p.failedQuery)
				}
				want := cloneUIQuery(p.failedQuery.Query)
				readRun(t, a, wait, "history.order", cmdexec.Args{Sort: "topo"})
				if p.timeline.Query().Text != applied.Text || !reflect.DeepEqual(p.timeline.Query().Filters, applied.Filters) {
					t.Fatal("a later read applied the stopped edit", p.timeline.Query())
				}
				startAndStop(t, a, p, wait, stop, id, args)
				readRun(t, a, wait, "page.query.retry", cmdexec.Args{})
				if p.timeline.Query().Text != want.Text || !reflect.DeepEqual(p.timeline.Query().Filters, want.Filters) {
					t.Fatal("retry lost the stopped edit", p.timeline.Query(), want)
				}
			})
		}
	}
}

func TestRemovedSearchLeavesTheFieldOnlyAfterSuccess(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
	startAndStop(t, a, p, wait, "cancel", "history.condition.remove", cmdexec.Args{Target: "text"})
	if p.timeline.Draft().Text() != "First" {
		t.Fatal("field was emptied for a filter that still applies")
	}
	readRun(t, a, wait, "history.condition.remove", cmdexec.Args{Target: "text"})
	if p.timeline.Draft().Text() != "" || p.timeline.Draft().Kind() != "提交信息" || p.timeline.Query().Text != "" || p.timeline.Len() != 2 {
		t.Fatal("field still shows a removed search", p.timeline.Draft(), p.timeline.Query())
	}
}

func TestUndoEndsConditionEditing(t *testing.T) {
	a, p, wait := draftFixture(t)
	run := func(id string, args cmdexec.Args) { readRun(t, a, wait, id, args) }
	run("history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text("/message Second AND /message First AND /author Fixture")})
	run("history.search", cmdexec.Args{Mode: "remove", Target: "0"})
	run("search.input", cmdexec.Args{Target: "term:1"})
	if p.timeline.Draft().Term() != "1" {
		t.Fatal("condition is not being edited")
	}
	run("history.undo", cmdexec.Args{})
	if p.timeline.Draft().Term() != "" || len(p.timeline.Query().Terms()) != 3 {
		t.Fatal("undo left an index into the replaced conditions", p.timeline.Draft())
	}
}

// Only a running search can be replaced. The next edit builds on it, and
// falls back to the applied query once it is canceled.
func TestFilterEditBuildsOnTheSearchItReplaces(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "deep"})
	first := a.ExecuteUICommand(a.pageCommandRequest("history.filters.clear", `{}`))
	if first.Status != "accepted" || !p.filterRunning || len(p.timeline.Query().Filters) != 1 {
		t.Fatal(first.Status, first.Error)
	}
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
	if !reflect.DeepEqual(p.timeline.Query().Filters, []gitread.HistoryFilter{{Path: "README.md"}}) {
		t.Fatal("replacement ignored the running clear", p.timeline.Query().Filters)
	}
	if got := mustUICommandResult(t, a, first.RequestID); got.Status != "canceled" {
		t.Fatal(got.Status)
	}
	startAndStop(t, a, p, wait, "cancel", "history.filters.clear", cmdexec.Args{})
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "deep"})
	if len(p.timeline.Query().Filters) != 2 {
		t.Fatal("a canceled clear was applied later", p.timeline.Query().Filters)
	}
}

func TestSavedInputsRepeatAppliedConditionsAndMigrate(t *testing.T) {
	p := newPage(&gitread.Repo{Path: "/repo"}, "history", "history")
	p.timeline = p.timeline.WithQuery(gitread.Query{Text: "a", Kind: "作者", Path: "src", Since: "2026-01-01", Filters: []gitread.HistoryFilter{{Path: "docs"}}})
	p.timeline = p.timeline.WithDraft(historyread.RestoreDraft("typed", "提交信息", true, "1", gitread.HistoryFilter{Path: "draft"}))
	saved := roundTripFindPage(t, capturePage(p))
	in := saved.Inputs
	if in.Path != "src" || in.Since != "2026-01-01" || len(in.Filters) != 1 || in.Text != "typed" || in.FilterDraft.Path != "draft" {
		t.Fatal("saved fields changed meaning", in)
	}
	restored := newPage(p.repo, "history", "history")
	applyPageInputs(restored, saved)
	if restored.timeline.Draft() != p.timeline.Draft() || !reflect.DeepEqual(filterQuery(restored.timeline.Query()), filterQuery(p.timeline.Query())) {
		t.Fatal("restored page differs", restored.timeline.Draft(), restored.timeline.Query())
	}

	// An older workspace may hold a typed path or date that was never applied.
	in.Path, in.Since, in.Until, in.FilterDraft = "unsent", "2026-01-02", "2026-02-01", gitread.HistoryFilter{}
	old := newPage(p.repo, "history", "history")
	applyPageInputs(old, saved)
	if old.timeline.Query().Path != "src" || old.timeline.Query().Since != "2026-01-01" || old.timeline.Query().Until != "" || old.timeline.Draft().Filter() != (gitread.HistoryFilter{Path: "unsent", Since: "2026-01-02", Until: "2026-02-01"}) {
		t.Fatal("unsent values were applied or lost", old.timeline.Query(), old.timeline.Draft())
	}

	// Older file pages recorded the path only among the inputs before loading.
	var file savedPage
	data, _ := json.Marshal(saved)
	json.Unmarshal(data, &file)
	file.Kind, file.Query.Path, file.Inputs.Path = "file", "", "src/a.go"
	page := newPage(p.repo, "file", "file")
	applyPageInputs(page, file)
	if page.timeline.Query().Path != "src/a.go" || page.savedHistoryRange(&file).Query().Path != "src/a.go" || page.timeline.Draft().Filter().Path != "" {
		t.Fatal("file page lost its path", page.timeline.Query())
	}
}

func TestIdentitySearchReplacesAnAppliedExpression(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text("/message First OR /message absent")})
	readRun(t, a, wait, "identity.search", cmdexec.Args{Mode: "current", Name: "Reading Fixture", Query: cmdexec.Text("Reading"), Kind: "author"})
	if p.timeline.Query().Kind != "作者" || p.timeline.Query().Text != "Reading" || p.timeline.Draft().Text() != "Reading" || p.timeline.Len() != 2 {
		t.Fatal("identity search repeated the applied expression", p.timeline.Query(), p.timeline.Draft(), p.timeline.Len())
	}
}

// start accepts a history command and leaves its read running.
func startHistoryRead(t *testing.T, a *App, p *page, id string, args cmdexec.Args) {
	t.Helper()
	args.Page = p.id
	if r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args)))); r.Status != "accepted" || !p.primaryJob.Busy {
		t.Fatal(id, r.Status, r.Error)
	}
}

func TestHistoryEditsKeepTheEditTheyReplace(t *testing.T) {
	readme, other, deep := gitread.HistoryFilter{Path: "README.md"}, gitread.HistoryFilter{Path: "other.txt"}, gitread.HistoryFilter{Path: "deep"}
	remove := func(f gitread.HistoryFilter) cmdexec.Args {
		data, _ := json.Marshal(f)
		return cmdexec.Args{Target: "filter:" + string(data)}
	}
	add := func(f gitread.HistoryFilter) cmdexec.Args { return cmdexec.Args{Path: f.Path} }
	author := cmdexec.Args{Mode: "current", Name: "Reading Fixture", Query: cmdexec.Text("Reading"), Kind: "author"}
	for _, tc := range []struct {
		name, first, second string
		one, two            cmdexec.Args
		filters             []gitread.HistoryFilter
		text, order         string
	}{
		{"remove twice", "history.condition.remove", "history.condition.remove", remove(readme), remove(other), nil, "", ""},
		{"add then remove", "history.filter.add", "history.condition.remove", add(deep), remove(readme), []gitread.HistoryFilter{other, deep}, "", ""},
		{"add then all", "history.filter.add", "history.condition.remove", add(deep), cmdexec.Args{Target: "all"}, nil, "", ""},
		{"remove then order", "history.condition.remove", "history.order", remove(readme), cmdexec.Args{Sort: "topo"}, []gitread.HistoryFilter{other}, "", "topo"},
		{"order then remove", "history.order", "history.condition.remove", cmdexec.Args{Sort: "topo"}, remove(readme), []gitread.HistoryFilter{other}, "", "topo"},
		{"author then remove", "identity.search", "history.condition.remove", author, remove(readme), []gitread.HistoryFilter{other}, "Reading", ""},
		{"remove then author", "history.condition.remove", "identity.search", remove(readme), author, []gitread.HistoryFilter{other}, "Reading", ""},
		{"search then remove", "history.search", "history.condition.remove", cmdexec.Args{Query: cmdexec.Text("First"), Kind: "message"}, remove(readme), []gitread.HistoryFilter{other}, "First", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, p, wait := draftFixture(t)
			readRun(t, a, wait, "history.filter.add", add(readme))
			readRun(t, a, wait, "history.filter.add", add(other))
			startHistoryRead(t, a, p, tc.first, tc.one)
			readRun(t, a, wait, tc.second, tc.two)
			if !reflect.DeepEqual(p.timeline.Query().Filters, tc.filters) && len(p.timeline.Query().Filters)+len(tc.filters) > 0 || p.timeline.Query().Text != tc.text || p.timeline.Query().Order != tc.order {
				t.Fatal("the replaced edit was dropped", p.timeline.Query())
			}
		})
	}
}

func TestScopeEditKeepsTheEditItReplaces(t *testing.T) {
	a, p, wait, ref, _ := referenceFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Args{})
	startHistoryRead(t, a, p, "history.filter.add", cmdexec.Args{Path: "README.md"})
	readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: ref})
	if len(p.timeline.Query().Filters) != 1 || !p.timeline.Included()[ref] {
		t.Fatal("scope edit dropped the running filter", p.timeline.Query().Filters, p.timeline.Included())
	}
	startHistoryRead(t, a, p, "history.filter.add", cmdexec.Args{Path: "deep"})
	readRun(t, a, wait, "history.condition.remove", cmdexec.Args{Target: "all"})
	if len(p.timeline.Query().Filters) != 0 || len(p.timeline.Included()) != 0 {
		t.Fatal("remove all left the running filter", p.timeline.Query().Filters, p.timeline.Included())
	}
}

func TestAddingAFilterKeepsTheWholeField(t *testing.T) {
	for _, kind := range []string{"message", "path", "date", "hash", "branch"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait := draftFixture(t)
			readRun(t, a, wait, "search.input", cmdexec.Args{Kind: kind, Query: cmdexec.Text("typed")})
			readRun(t, a, wait, "search.input", cmdexec.Args{Target: "path", Query: cmdexec.Text("README.md")})
			want := p.timeline.Draft().WithFilter(gitread.HistoryFilter{})
			readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
			if p.timeline.Draft() != want || p.timeline.Query().Text != "" {
				t.Fatal("the field was rewritten", p.timeline.Draft(), want, p.timeline.Query())
			}
		})
	}
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text("/message Second OR /message First")})
	readRun(t, a, wait, "search.input", cmdexec.Args{Target: "term:1"})
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
	if p.timeline.Draft().Term() != "1" || p.timeline.Draft().Text() != "First" {
		t.Fatal("adding a path stopped the condition edit", p.timeline.Draft())
	}
}

func TestConditionIndexEndsWhenTheSearchChanges(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text("/message Second OR /message First OR /message Third")})
	startAndStop(t, a, p, wait, "cancel", "history.search", cmdexec.Args{Mode: "remove", Target: "0"})
	readRun(t, a, wait, "search.input", cmdexec.Args{Target: "term:1"})
	if p.timeline.Draft().Term() != "1" || p.timeline.Draft().Text() != "First" {
		t.Fatal(p.timeline.Draft())
	}
	readRun(t, a, wait, "page.query.retry", cmdexec.Args{})
	if p.timeline.Draft().Term() != "" || p.timeline.Draft().Text() != "First" || len(p.timeline.Query().Terms()) != 2 {
		t.Fatal("the index now names another condition", p.timeline.Draft(), p.timeline.Query())
	}
	readRun(t, a, wait, "search.input", cmdexec.Args{Target: "term:0"})
	readRun(t, a, wait, "history.condition.remove", cmdexec.Args{Target: "text"})
	if p.timeline.Draft().Term() != "" || p.timeline.Draft().Text() != "" {
		t.Fatal("the removed condition is still being edited", p.timeline.Draft())
	}
}

func TestTextTypedAgainDuringAClearStays(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
	r := a.ExecuteUICommand(a.pageCommandRequest("history.filters.clear", `{}`))
	readRun(t, a, wait, "search.input", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
	if wait(mustUICommandResult(t, a, r.RequestID)); p.timeline.Query().Text != "" || p.timeline.Draft().Text() != "First" {
		t.Fatal("text typed during the read was cleared", p.timeline.Query(), p.timeline.Draft())
	}
}

func TestStoppedRemovalReportsNoChange(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
	run := func(stop bool) cmdexec.Result {
		r := a.ExecuteUICommand(a.pageCommandRequest("history.condition.remove", `{"target":"all"}`))
		if stop {
			p.primaryJob.Stop()
		}
		return wait(r)
	}
	if r := run(true); r.Status != "canceled" || len(presentationFacts(r, "reading.configuration.applied")) != 0 {
		t.Fatal("a canceled removal reported a change", r.Status, r.Receipts)
	}
	if r := run(false); r.Status != "completed" || len(presentationFacts(r, "reading.configuration.applied")) != 1 {
		t.Fatal("a removal lost its receipt", r.Status, r.Receipts)
	}
}

// A page whose first read was stopped has no applied kind yet, and a rename
// option whose read was stopped still governs the next one.
func TestFirstFileHistoryEditsAreComplete(t *testing.T) {
	a, p, wait := draftFixture(t)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.history", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Revision: p.timeline.ID(0), Path: "README.md"}))))
	file := a.current().current()
	if file == p || file.kind != "file" {
		t.Fatal(r.Status, r.Error)
	}
	file.primaryJob.Stop()
	wait(r)
	for file.primaryJob.Busy {
		wait(mustUICommandResult(t, a, r.RequestID))
	}
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Since: "2001-01-01"})
	readRun(t, a, wait, "history.filter.add", cmdexec.Args{Until: "2101-01-01"})
	if file.timeline.Query().Kind != "提交" || file.timeline.Query().Path != "README.md" {
		t.Fatal(file.timeline.Query())
	}
	readRun(t, a, wait, "history.undo", cmdexec.Args{})
	if len(file.timeline.Query().Filters) != 1 {
		t.Fatal("undo unavailable", file.timeline.Query())
	}
	startAndStop(t, a, file, wait, "cancel", "file.history.configure", cmdexec.Args{Follow: cmdexec.Bool(!file.timeline.Follow())})
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
	if file.timeline.Query().Follow != file.timeline.Follow() {
		t.Fatal("list and rename option disagree", file.timeline.Query().Follow, file.timeline.Follow())
	}
}

func TestScopeEditUndoesTheEditItReplaces(t *testing.T) {
	for _, tc := range []struct {
		id   string
		args cmdexec.Args
	}{
		{"history.order", cmdexec.Args{Sort: "topo"}},
		{"history.filter.add", cmdexec.Args{Path: "README.md"}},
		{"history.condition.remove", cmdexec.Args{Target: "all"}},
		{"history.search", cmdexec.Args{Query: cmdexec.Text("First"), Kind: "message"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			a, p, wait, ref, _ := referenceFixture(t)
			first := filterQuery(p.timeline.Query())
			readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "deep"})
			before := filterQuery(p.timeline.Query())
			startHistoryRead(t, a, p, tc.id, tc.args)
			readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: ref})
			after := filterQuery(p.timeline.Query())
			if reflect.DeepEqual(before, after) || !p.timeline.Included()[ref] {
				t.Fatal("the replaced edit was dropped", after, p.timeline.Included())
			}
			readRun(t, a, wait, "history.undo", cmdexec.Args{})
			if !reflect.DeepEqual(filterQuery(p.timeline.Query()), before) || len(p.timeline.Included()) != 0 {
				t.Fatal("undo left part of the change", p.timeline.Query(), p.timeline.Included())
			}
			readRun(t, a, wait, "history.redo", cmdexec.Args{})
			if !reflect.DeepEqual(filterQuery(p.timeline.Query()), after) || !p.timeline.Included()[ref] {
				t.Fatal("redo lost part of the change", p.timeline.Query(), p.timeline.Included())
			}
			readRun(t, a, wait, "history.undo", cmdexec.Args{})
			readRun(t, a, wait, "history.undo", cmdexec.Args{})
			if !reflect.DeepEqual(filterQuery(p.timeline.Query()), first) {
				t.Fatal("the older undo is blocked", p.timeline.Query())
			}
		})
	}
}

func TestClearingFileHistoryKeepsItsPath(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "file.history", cmdexec.Args{Revision: p.timeline.ID(0), Path: "README.md"})
	file := a.current().current()
	if file.kind != "file" || file.timeline.Len() == 0 {
		t.Fatal(file.kind)
	}
	for _, tc := range []struct {
		id   string
		args cmdexec.Args
	}{
		{"history.condition.remove", cmdexec.Args{Target: "all"}},
		{"history.filters.clear", cmdexec.Args{}},
		{"history.search", cmdexec.Args{Mode: "set", Kind: "message", Query: cmdexec.Text("First")}},
	} {
		readRun(t, a, wait, "history.filter.add", cmdexec.Args{Since: "2001-01-01"})
		readRun(t, a, wait, tc.id, tc.args)
		if file.timeline.Query().Path != "README.md" || len(file.timeline.Query().Filters) != 0 {
			t.Fatal(tc.id, file.timeline.Query())
		}
	}
}

func TestHistoryInputsRejectAChangeAfterAdmission(t *testing.T) {
	for name, change := range map[string]func(*page){
		"none":  func(*page) {},
		"draft": func(p *page) { p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("typed later")) },
		"query": func(p *page) { q := p.timeline.Query(); q.Path = "elsewhere"; p.timeline = p.timeline.WithQuery(q) },
	} {
		a, p, _ := draftFixture(t)
		s := a.current()
		inputs, err := prepareHistoryInputs("history.filter.add", cmdexec.Args{Path: "README.md"}, p)
		if err != nil {
			t.Fatal(err)
		}
		e := cmdexec.New(cmdexec.Result{}, nil, &readLifecycleIntent{id: "history.filter.add", owner: s, origin: p, originGuard: a.liveOpenPageGuard(s, p), inputs: inputs})
		a.commands.active = e
		change(p)
		err = a.applyHistoryInputs(e)
		a.commands.active = nil
		if stale := err != nil && strings.Contains(err.Error(), "历史输入已变化"); stale != (name != "none") {
			t.Fatal(name, err)
		}
	}
}

func TestUndoKeepsUnsubmittedText(t *testing.T) {
	for _, kind := range []string{"message", "path", "ref", "code"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait := draftFixture(t)
			run := func(id string, args cmdexec.Args) { readRun(t, a, wait, id, args) }
			run("history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
			run("search.input", cmdexec.Args{Kind: kind, Query: cmdexec.Text("typed")})
			run("history.filter.add", cmdexec.Args{Path: "README.md"})
			typed, rows := p.timeline.Draft(), p.timeline.Len()
			check := func(text string, filters int) {
				t.Helper()
				if p.timeline.Draft() != typed || p.timeline.Query().Text != text || len(p.timeline.Query().Filters) != filters {
					t.Fatal(p.timeline.Draft(), p.timeline.Query())
				}
			}
			run("history.undo", cmdexec.Args{})
			check("First", 0)
			run("history.undo", cmdexec.Args{})
			check("", 0)
			run("history.redo", cmdexec.Args{})
			check("First", 0)
			run("history.redo", cmdexec.Args{})
			check("First", 1)
			if p.timeline.Len() != rows {
				t.Fatal("redo read another list", p.timeline.Len(), rows)
			}
		})
	}
}

func TestTextTypedDuringAnUndoStays(t *testing.T) {
	a, p, wait := draftFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
	r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if !p.primaryJob.Busy {
		t.Fatal(r.Status, r.Error)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("typed later"))
	if wait(r); p.timeline.Query().Text != "" || p.timeline.Draft().Text() != "typed later" {
		t.Fatal("text typed during the undo was replaced", p.timeline.Query(), p.timeline.Draft())
	}
	readRun(t, a, wait, "search.input", cmdexec.Args{Kind: "message", Query: cmdexec.Text("")})
	readRun(t, a, wait, "history.redo", cmdexec.Args{})
	if p.timeline.Query().Text != "First" || p.timeline.Draft().Text() != "First" {
		t.Fatal("an empty field does not show the restored search", p.timeline.Query(), p.timeline.Draft())
	}
}

// An edit made while a scope is still being read replaces that read and keeps
// its scope, so the selected references and the list agree.
func TestEditKeepsTheScopeItReplaces(t *testing.T) {
	for _, tc := range []struct {
		id   string
		args cmdexec.Args
	}{
		{"history.condition.remove", cmdexec.Args{Target: "text"}},
		{"history.order", cmdexec.Args{Sort: "topo"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			a, p, wait, main, topic := referenceFixture(t)
			s := a.current()
			readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: main})
			before := appliedFilter(s, p)
			startHistoryRead(t, a, p, "history.scope", cmdexec.Args{Mode: "only", Target: topic})
			readRun(t, a, wait, tc.id, tc.args)
			after := appliedFilter(s, p)
			if !after.Included[topic] || !history.SameReferences(after, currentFilter(s, p)) || !slices.Equal(p.timeline.Query().Tips, s.tips(p)) || reflect.DeepEqual(before.Query, after.Query) {
				t.Fatal("the edit lost the scope being read", after, p.timeline.Included(), p.timeline.Query().Tips)
			}
			readRun(t, a, wait, "history.undo", cmdexec.Args{})
			if !sameFilterState(appliedFilter(s, p), before) || !p.timeline.Included()[main] || p.timeline.Included()[topic] {
				t.Fatal("undo did not return to the list before both changes", p.timeline.Included(), p.timeline.Query())
			}
			readRun(t, a, wait, "history.redo", cmdexec.Args{})
			if !sameFilterState(appliedFilter(s, p), after) || !p.timeline.Included()[topic] {
				t.Fatal("redo differs", p.timeline.Included(), p.timeline.Query())
			}
		})
	}
}

// A selection whose read stopped stays visible but is not what the list shows,
// so it neither blocks undo nor becomes its target.
func TestStoppedScopeDoesNotTakePartInUndo(t *testing.T) {
	for _, stop := range []string{"cancel", "failure"} {
		for _, tc := range []struct {
			id   string
			args cmdexec.Args
		}{
			{},
			{"history.condition.remove", cmdexec.Args{Target: "all"}},
			{"history.filter.add", cmdexec.Args{Path: "README.md"}},
			{"history.order", cmdexec.Args{Sort: "topo"}},
			{"history.scope", cmdexec.Args{Mode: "all"}},
		} {
			t.Run(stop+"/"+tc.id, func(t *testing.T) {
				a, p, wait, main, topic := referenceFixture(t)
				s := a.current()
				first := appliedFilter(s, p)
				readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: main})
				before := appliedFilter(s, p)
				startAndStop(t, a, p, wait, stop, "history.scope", cmdexec.Args{Mode: "only", Target: topic})
				if !p.timeline.Included()[topic] || !sameFilterState(appliedFilter(s, p), before) {
					t.Fatal("the stopped selection should stay separate", p.timeline.Included())
				}
				if tc.id != "" {
					readRun(t, a, wait, tc.id, tc.args)
					readRun(t, a, wait, "history.undo", cmdexec.Args{})
					if !sameFilterState(appliedFilter(s, p), before) || !p.timeline.Included()[main] || p.timeline.Included()[topic] {
						t.Fatal("undo went to a list that was never shown", p.timeline.Included(), p.timeline.Query())
					}
				}
				readRun(t, a, wait, "history.undo", cmdexec.Args{})
				if !sameFilterState(appliedFilter(s, p), first) || len(p.timeline.Included()) != 0 {
					t.Fatal("the earlier undo is blocked", p.timeline.Included(), p.timeline.Query())
				}
			})
		}
	}
}

func TestUndoUsesThePageModeForOlderFilters(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: main})
	{
		nextAppliedFilter := p.timeline.AppliedFilter()
		nextAppliedFilter.ReferenceMode = ""
		p.timeline = p.timeline.WithAppliedFilter(nextAppliedFilter)
	}
	readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: topic})
	readRun(t, a, wait, "history.undo", cmdexec.Args{})
	if p.timeline.ReferenceMode() != "selected" || !p.timeline.Included()[main] || !p.dynamicReferences() {
		t.Fatal("undo installed an empty mode", p.timeline.ReferenceMode(), p.timeline.Included())
	}
}

func TestUndoReceiptDescribesTheList(t *testing.T) {
	for _, kind := range []string{"scope", "filter"} {
		t.Run(kind, func(t *testing.T) {
			a, p, wait, main, topic := referenceFixture(t)
			s := a.current()
			readRun(t, a, wait, "history.scope", cmdexec.Args{Mode: "only", Target: main})
			if kind == "filter" {
				readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "README.md"})
			}
			applied := appliedFilter(s, p)
			startAndStop(t, a, p, wait, "cancel", "history.scope", cmdexec.Args{Mode: "only", Target: topic})
			facts := presentationFacts(readRun(t, a, wait, "history.undo", cmdexec.Args{}), "undo.applied")
			if len(facts) != 1 || undo.UndoFact.In(facts[0].Before) == nil || undo.UndoFact.In(facts[0].Before).Kind != kind {
				t.Fatal(facts)
			}
			want := cmdkernel.Key(applied)
			if kind == "scope" {
				want = referenceScopeValue(applied.Included, applied.Hidden, applied.ReferenceMode).Key
			}
			if undo.UndoFact.In(facts[0].Before).StateKey != want {
				t.Fatal("the receipt describes a selection that was never listed")
			}
		})
	}
}

func TestUndoOfAPathKeepsConditionEditing(t *testing.T) {
	a, p, wait := draftFixture(t)
	run := func(id string, args cmdexec.Args) { readRun(t, a, wait, id, args) }
	run("history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text("/message Second OR /message First")})
	run("history.filter.add", cmdexec.Args{Path: "README.md"})
	run("search.input", cmdexec.Args{Target: "term:1"})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("Changed"))
	run("history.undo", cmdexec.Args{})
	if p.timeline.Draft().Term() != "1" || p.timeline.Draft().Text() != "Changed" || len(p.timeline.Query().Filters) != 0 {
		t.Fatal("the edited condition is no longer being replaced", p.timeline.Draft(), p.timeline.Query())
	}
}

// A page opened from an author keeps references by name, so a different set of
// tips does not make it another page.
func TestUndoOnAnAuthorPageAfterItsScopeChanges(t *testing.T) {
	for _, running := range []bool{true, false} {
		a, source, wait, _, topic := referenceFixture(t)
		readRun(t, a, wait, "history.filters.clear", cmdexec.Args{})
		readRun(t, a, wait, "identity.search", cmdexec.Args{Mode: "new", Name: "Reading Fixture", Query: cmdexec.Text("Reading"), Kind: "author"})
		s := a.current()
		p := s.current()
		if p == source || p.kind != "revision" || !p.dynamicReferences() {
			t.Fatal(p.kind, p.timeline.ReferenceMode())
		}
		first := appliedFilter(s, p)
		scope, path := cmdexec.Args{Mode: "only", Target: topic}, cmdexec.Args{Path: "README.md"}
		steps := 1
		if running {
			startHistoryRead(t, a, p, "history.filter.add", path)
			readRun(t, a, wait, "history.scope", scope)
		} else {
			steps = 2
			readRun(t, a, wait, "history.scope", scope)
			readRun(t, a, wait, "history.filter.add", path)
		}
		after := appliedFilter(s, p)
		if len(p.timeline.Query().Filters) != 1 || !after.Included[topic] {
			t.Fatal("lost a change", p.timeline.Query(), after)
		}
		for range steps {
			readRun(t, a, wait, "history.undo", cmdexec.Args{})
		}
		if !sameFilterState(appliedFilter(s, p), first) {
			t.Fatal("undo differs", p.timeline.Query(), p.timeline.Included())
		}
		for range steps {
			readRun(t, a, wait, "history.redo", cmdexec.Args{})
		}
		if !sameFilterState(appliedFilter(s, p), after) {
			t.Fatal("redo differs", p.timeline.Query(), p.timeline.Included())
		}
		if past := s.undo.Entries(false); past[len(past)-1].kind == "filter" {
			past[len(past)-1].after.Context = append(past[len(past)-1].after.Context, "older-tip")
		}
		if _, reason := a.undoReady(s, false); reason != "" {
			t.Fatal("an older command is refused", reason)
		}
	}
}
