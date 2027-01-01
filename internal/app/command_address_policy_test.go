package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/feature/body"
	"xggit/internal/feature/sidebar"
)

func TestSidebarFormSubmitsBoundPageWithoutExposingIt(t *testing.T) {
	for _, mode := range []string{"filter", "group", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			a, home, _ := definitionFixture(t)
			q := fileSelectionQueue(a)
			wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
			readRun(t, a, wait, "file.history", tabExample{Path: "README.md", Revision: home.CommitID()})
			other := a.current().current()
			if other == home {
				t.Fatal("need a second page")
			}
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
			preferenceRun(t, a, "sidebar.configure", preferenceExample{Page: home.ID(), Sort: "name"})
			sort := "name"
			if mode == "filter" {
				sort = "recent"
			}
			preferenceRun(t, a, "sidebar.configure", preferenceExample{Page: other.ID(), Sort: sort})
			fields := []cmdexec.FormField{{Name: "page", Value: other.ID()}, {Name: "query", Value: "only second"}}
			if mode == "group" {
				fields = append(fields, cmdexec.FormField{Name: "group", Value: "branches"}, cmdexec.FormField{Name: "sort", Value: "recent"})
			}
			openTestPanel(t, a, "commands.open", formExample{Target: "sidebar.configure", Fields: fields})
			tt := ui.NewTester(a.view, 1260, 920)
			settleKeyboard(tt)
			f := projectedCommandFrame(a, false)
			for _, field := range f.model.Values().Panel.Fields {
				if field.Name == "page" {
					t.Fatal("internal address exposed")
				}
			}
			var values map[string]json.RawMessage
			if json.Unmarshal(f.execute.Arguments, &values) != nil || string(values["page"]) != fmt.Sprintf("%q", other.ID()) || f.model.Values().Panel.Disabled != "" {
				t.Fatalf("page or enabled action missing: %s %s", f.execute.Arguments, f.model.Values().Panel.Disabled)
			}
			if mode == "group" && values["query"] != nil {
				t.Fatal("hidden filter leaked")
			}
			if mode == "filter" && string(values["sort"]) != fmt.Sprintf("%q", other.sidebar.BaseOrder()) {
				t.Fatal("foreground order leaked", string(values["sort"]))
			}
			if mode == "replacement" {
				s := a.current()
				replacement := newPage(home.repo, "replacement", "history")
				replacement.installPageState(replacement.WithID(other.ID()))
				s.pages.Replace(s.pages.IndexOf(other), replacement)
				a.historyOwnerGuard(s, replacement)
				settleKeyboard(tt)
				before := f.model.Values().Panel
				report := emptyCommandReport(f)
				report.Actions = []commandui.Action{{Kind: commandview.Execute, Scene: before.Scene, Token: before.ExecuteToken, Source: "button"}}
				roots := a.commands.Len()
				err := a.consumeCommandReport(f, report)
				after := projectedCommandFrame(a, false).model.Values().Panel
				if err == nil || a.commands.Len() != roots || after.Disabled == "" || replacement.sidebar.Filter() != "" {
					t.Fatalf("old event=%v, disabled=%q, target=%d/%d, roots=%d", err, after.Disabled, a.commandPanel.PageTarget(), replacement.commandInstance, a.commands.Len()-roots)
				}
				a.executePanelRequest(f.execute)
				if r := a.commandPanel.result; r.Error == nil || r.Error.Code != "invalid_target" || replacement.sidebar.Filter() != "" || a.commands.Len() != roots {
					t.Fatal("reopened page inherited pending form", r.Status, r.Error)
				}
				return
			}
			if err := tt.Click("执行命令"); err != nil {
				t.Fatal(err)
			}
			settleKeyboard(tt)
			r := a.commandPanel.result
			if r.Status != "completed" || a.current().current() != home || home.sidebar.Filter() != "" || r.Target == nil || r.Target.Owner.PageID != other.ID() {
				t.Fatal(mode, r.Status, r.Error)
			}
			if mode == "group" && other.sidebar.Group(sidebar.Branches).Order != sidebar.ByCommit {
				t.Fatal("group order not applied")
			}
			if (other.sidebar.Filter() == "only second") != (mode == "filter") {
				t.Fatal("incorrect filter", mode, other.sidebar.Filter())
			}
		})
	}
}

func TestReaderAddressPolicyUsesTheSameSelectorsAtAdmission(t *testing.T) {
	d, _ := findCommand("reader.control")
	for _, scope := range []string{"page", "definition", "command-output", "diagnostic"} {
		raw := fmt.Sprintf(`{"scope":%q,"mode":"find.open"}`, scope)
		input, err := parseCommandArguments(d, []byte(raw))
		if err != nil || input.Scope != scope || commandNeedsPage(d, input) != (scope == "page") {
			t.Fatal(scope, input, err)
		}
	}
}

func TestBlameFirstMovementUsesAbsoluteEndsOnly(t *testing.T) {
	a, home, wait := readingFixture(t)
	for _, direction := range []string{"first", "last", "previous", "next", "previous-commit", "next-commit"} {
		readRun(t, a, wait, "file.blame", tabExample{Revision: home.CommitID(), Path: "README.md"})
		b := a.current().current()
		if b.blame.Count() < 2 || b.blame.Row() != -1 {
			t.Fatal("need a fresh page", b.blame.Row())
		}
		got := wait(a.ExecuteUICommand(commandRequest("blame.move", fmt.Sprintf(`{"page":%q,"direction":%q}`, b.ID(), direction))))
		want := 0
		if direction == "last" {
			want = b.blame.Count() - 1
		}
		if got.Status != "completed" || b.blame.Row() != want {
			t.Errorf("%s: want %d got %d %v", direction, want, b.blame.Row(), got.Error)
		}
		readRun(t, a, wait, "page.close", cmdexec.Address{Page: b.ID()})
	}
}

func TestReaderImplicitAndExplicitAddressesAcrossEntryPoints(t *testing.T) {
	a, p, _ := definitionFixture(t)
	q := fileSelectionQueue(a)
	wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "other.txt"})
	readRun(t, a, wait, "file.view", displayExample{Page: p.ID(), Mode: "source"})
	// A page can disappear after an address was accepted, before
	// reading the native component. Exercise the host's independent check.
	host := &bodyHost{pageHost: pageHost{featureHost: featureHost{a}, owner: a.current(), page: p}}
	beforeNative := captureReading(p).Code
	if _, err := host.Reader(body.ReaderRequest{Scope: "page", Address: body.Address{Page: "retired"}, Target: "source"}, true); err == nil || !reflect.DeepEqual(beforeNative, captureReading(p).Code) {
		t.Fatal("native observation captured the foreground for a missing original page")
	}
	for _, bad := range []string{`"page":""`, `"page":"gone"`, `"source":"another-document"`, `"page":null`} {
		raw := `{"scope":"page","mode":"find.all","target":"source","query":"new",` + bad + `}`
		before := captureReading(p)
		res := wait(a.ExecuteUICommand(commandRequest("reader.control", raw)))
		after := captureReading(p)
		if res.Status != "rejected" || len(res.Receipts) > 0 || !reflect.DeepEqual(before.Code, after.Code) {
			t.Fatal("stale or empty address fell back", bad, res.Status, res.Error)
		}
	}
	raw := `{"scope":"page","mode":"find.all","target":"source","query":"new"}`
	res := wait(a.ExecuteUICommand(commandRequest("reader.control", raw)))
	got := captureReading(p).Code
	if res.Status != "completed" || got == nil || len(got.Selections) != 1 || got.Selections[0].Head == got.Selections[0].Anchor {
		t.Fatal("omission did not use active reader", res.Status, res.Error)
	}
	for _, scope := range []string{"diagnostic", "definition", "command-output", "page"} {
		openTestPanel(t, a, "commands.open", formExample{Target: "reader.control", Fields: []cmdexec.FormField{{Name: "mode", Value: "find.open"}, {Name: "scope", Value: scope}, {Name: "page", Value: "gone"}}})
		f := projectedCommandFrame(a, false)
		var submitted map[string]json.RawMessage
		if err := json.Unmarshal(f.execute.Arguments, &submitted); err != nil {
			t.Fatal(err)
		}
		if (submitted["page"] != nil) != (scope == "page") || (submitted["repository"] != nil) != (scope == "page") {
			t.Fatal("other reader inherited page", scope, submitted)
		}
	}
}

func TestNamedSidebarAcrossNestedStepsAndRestoredForms(t *testing.T) {
	a, home, _ := definitionFixture(t)
	q := fileSelectionQueue(a)
	wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	readRun(t, a, wait, "file.history", tabExample{Path: "README.md", Revision: home.CommitID()})
	other := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	child := saveSequence(t, a, fmt.Sprintf(`{"name":"named sidebar","steps":[{"id":"field","command":"sidebar.configure","arguments":{"page":%q,"query":"file only"}}]}`, other.ID()))
	parent := saveSequence(t, a, fmt.Sprintf(`{"name":"group","steps":[{"id":"inner","command":%q,"arguments":{}},{"id":"order","command":"sidebar.configure","arguments":{"page":%q,"group":"branches","sort":"recent"}}]}`, child, other.ID()))
	if r := drainSequence(t, a, q, a.ExecuteUICommand(commandRequest(parent, "{}"))); r.Status != "completed" || other.sidebar.Filter() != "file only" || other.sidebar.Group(sidebar.Branches).Order != sidebar.ByCommit || home.sidebar.Filter() != "" || a.current().current() != home {
		t.Fatal(r.Status, r.Error, other.sidebar.Filter(), other.sidebar.Group(sidebar.Branches))
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "sidebar.configure", Fields: []cmdexec.FormField{{Name: "page", Value: "retired"}, {Name: "sort", Value: "name"}}})
	if projectedCommandFrame(a, false).model.Values().Panel.Disabled == "" || a.commandPanel.Value("page") != "retired" {
		t.Fatal("an unresolved page was replaced during initial projection")
	}
	auxiliaryRun(t, a, "commands.form", formExample{Mode: "edit", Fields: []cmdexec.FormField{{Name: "query", Value: "still typing"}}})
	if a.commandPanel.Value("page") != "retired" || a.commandPanel.Value("query") != "still typing" || home.sidebar.Filter() != "" || other.sidebar.Filter() != "file only" {
		t.Fatal("text edits changed or activated the target")
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "sidebar.configure", Fields: []cmdexec.FormField{{Name: "query", Value: "pending"}, {Name: "page", Value: other.ID()}}})
	saved := a.snapshotCommandPanel()
	n := a.commands.Len()
	a.restoreCommandPanel(saved)
	if a.commandPanel.PageTarget() != other.commandInstance || a.commands.Len() != n || other.sidebar.Filter() != "file only" {
		t.Fatal("restoring form executed it or lost its target")
	}
	// An unresolved draft must not acquire whatever later uses that saved ID.
	s := a.current()
	replaced := newPage(home.repo, "other", "history")
	pos := s.pages.IndexOf(other)
	s.pages.Replace(pos, replaced)
	a.restoreCommandPanel(saved)
	s.pages.Replace(pos, other)
	if a.commandPanel.MatchesPage(other.commandInstance) || projectedCommandFrame(a, false).model.Values().Panel.Disabled == "" {
		t.Fatal("unresolved restored target adopted a later page")
	}
	auxiliaryRun(t, a, "commands.form", formExample{Mode: "edit", Fields: []cmdexec.FormField{{Name: "page", Value: other.ID()}}})
	if a.commandPanel.PageTarget() != other.commandInstance || other.sidebar.Filter() != "file only" {
		t.Fatal("explicitly selected target was not rebound")
	}
}
