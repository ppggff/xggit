package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"

	"github.com/egoist/mygo/ui"
)

func TestObjectHistoryLatest(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Fresh after opening")
	readRun(t, a, wait, "history.latest", cmdexec.Empty{})
	if a.current().current() != p || p.CommitSubject() != "Fresh after opening" || p.timeline.Selected().Len() != 1 || p.timeline.Row() != 0 {
		t.Fatalf("wrong landing %s %s row %d", a.current().current().Kind(), p.CommitSubject(), p.timeline.Row())
	}
}

// Opt-in black-box exercise with two disposable repositories. The supplied
// directory receives only an endpoint pointer, never the private discovery data.
func TestObjectBlindSession(t *testing.T) {
	dir := os.Getenv("XGGITCTL_BLIND")
	if dir == "" {
		t.Skip("interactive CLI acceptance")
	}
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	key := a.collaborationSpace(a.current())
	readRun(t, a, wait, "catalog.edit", sourceExample{Repository: key, Target: "demo"})
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "Review the new greeting", Body: "Check README.md and other.txt"})
	var body strings.Builder
	for i := 1; i <= 237; i++ {
		fmt.Fprintf(&body, "row %d\n", i)
	}
	body.WriteString("final marker: cerulean\n")
	if err := os.WriteFile(filepath.Join(p.repo.Path, "long.txt"), []byte(body.String()), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, p.repo.Path, "add", "long.txt")
	creationGit(t, p.repo.Path, "commit", "-m", "Long fixture")
	openOtherNavigationRepo(t, a, wait)
	readRun(t, a, wait, "catalog.edit", sourceExample{Repository: a.collaborationSpace(a.current()), Target: "other"})
	collabRun(t, a, a.current().current(), "todo.create", collaboration.Request{Title: "Other repository review", Body: "A second discussion"})
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := make(chan func(), 64)
	a.uiPost = func(fn func()) { q <- fn }
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	a.reconcileAutomation()
	if a.automation.server == nil {
		t.Fatal(a.automation.err)
	}
	defer a.automation.server.Close()
	if err := os.WriteFile(filepath.Join(dir, "location"), []byte(automationDirectory()), 0600); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 980, 400)
	deadline := time.After(45 * time.Minute)
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case f := <-q:
			f()
		case <-tick.C:
			tt.Frame()
			if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
				return
			}
		case <-deadline:
			return
		}
	}
}

func TestObjectHeadRefreshesStaleHistory(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	count := a.current().pages.Len()
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "New HEAD")
	for range 2 {
		origin := a.current().current()
		result := wait(a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, Source: "automation", ID: "history.locate", Arguments: cmdexec.EncodeArgs(actionExample{Repository: a.repositoryCommandKey(a.current()), Page: origin.ID(), Target: "HEAD"})}))
		if result.Error != nil || a.current().current() != p || p.CommitSubject() != "New HEAD" || a.current().pages.Len() != count {
			t.Fatal("stale main index", result.Error, p.CommitSubject(), a.current().pages.Len())
		}
	}
}
func TestObjectProtocolState(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	id, _ := a.cliInstance()
	for _, uri := range []string{"xggit://app/info", "xggit://ui", "xggit://ui/current/list/selection", "xggit://ui/tabs", "xggit://collab/todos"} {
		raw, _ := json.Marshal(automation.ObjectRequest{Action: "inspect", URI: uri})
		// Run synchronous projections on this owner thread.
		a.uiPost = func(f func()) { f() }
		v := a.queryAutomation(t.Context(), automation.Request{Local: true, Method: "cli.object", Instance: id, Run: a.commandRun(), Protocol: automation.CLIProtocol, Arguments: raw})
		if v.Error != nil {
			t.Fatalf("%s: %v", uri, v.Error)
		}
	}
}

func TestObjectLatestKeepsFilterAndRestoresSelection(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("First"), Kind: "message"})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	count := a.current().pages.Len()
	for range 2 {
		readRun(t, a, wait, "history.latest", cmdexec.Empty{})
		if a.current().current() != p || p.CommitSubject() != "First" || a.current().pages.Len() != count {
			t.Fatal("filtered location changed scope", p.CommitSubject(), p.timeline.Query())
		}
	}
}

func TestObjectFilePagingAndStaleView(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	instance, _ := a.cliInstance()
	req := automation.Request{Local: true, Method: "cli.object", Instance: instance, Run: a.commandRun(), Protocol: automation.CLIProtocol}
	before := a.cliViewToken(a.current(), p)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	a.uiPost = func(f func()) { f() }
	query := func(r automation.ObjectRequest) automation.Response {
		req.Arguments, _ = json.Marshal(r)
		return a.queryAutomation(t.Context(), req)
	}
	result := query(automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/latest", View: before})
	if result.Error == nil || result.Error.Code != "view_changed" {
		t.Fatal(result.Error)
	}
	r := automation.ObjectRequest{Action: "read", URI: "xggit://git/blob/README.md?rev=HEAD", Limit: 2}
	first := contextData(t, query(r))
	cursor, _ := first["nextCursor"].(string)
	if cursor == "" {
		t.Fatal(first)
	}
	r.Cursor = cursor
	second := contextData(t, query(r))
	if !strings.Contains(fmt.Sprint(second["source"]), "hello") {
		t.Fatal(second)
	}
	r.URI = "xggit://git/blob/other.txt?rev=HEAD"
	if got := query(r); got.Error == nil || got.Error.Code != "cursor_expired" {
		t.Fatal(got.Error)
	}
	if a.current().current().Kind() != "todo" {
		t.Fatal("read or stale action changed view")
	}
}

// Follow only addresses returned by the application. Reading latest from a
// stale Todo view must not publish a navigation or depend on a loaded first row.
func TestObjectReviewThroughReturnedAddresses(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	if err := os.WriteFile(filepath.Join(p.repo.Path, "changes.txt"), []byte(strings.Repeat("change\n", 237)+"last-line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, p.repo.Path, "add", "changes.txt")
	creationGit(t, p.repo.Path, "commit", "-m", "A long patch")
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	id, _ := a.cliInstance()
	a.uiPost = func(f func()) { f() }
	read := func(uri, cursor string) cli.Data {
		t.Helper()
		raw, _ := json.Marshal(automation.ObjectRequest{Action: "read", URI: uri, Cursor: cursor})
		resp := a.queryAutomation(t.Context(), automation.Request{Local: true, Method: "cli.object", Instance: id, Run: a.commandRun(), Protocol: automation.CLIProtocol, Arguments: raw})
		if resp.Error != nil {
			t.Fatalf("%s: %v", uri, resp.Error)
		}
		return cli.ObjectMap(resp)
	}
	relation := func(data cli.Data, key string) string {
		t.Helper()
		links, _ := data["relations"].(map[string]any)
		target, _ := links[key].(string)
		if target == "" {
			t.Fatalf("missing relation %s", key)
		}
		return target
	}
	item := func(data cli.Data) map[string]any {
		t.Helper()
		entries, _ := data["items"].([]any)
		if len(entries) != 1 {
			t.Fatalf("expected one result, got %d", len(entries))
		}
		return entries[0].(map[string]any)
	}
	before := read("xggit://ui/current", "")
	latest := item(read(relation(before, "latest"), ""))
	if latest["subject"] != "A long patch" {
		t.Fatal("stale latest", latest)
	}
	commit := read(latest["address"].(string), "")
	file := item(read(relation(commit, "files"), ""))
	addr := file["address"].(string)
	first := read(addr, "")
	if first["complete"] != false || first["returned"] != float64(200) {
		t.Fatal("missing page boundary", first["returned"])
	}
	last := read(addr, first["nextCursor"].(string))
	patch := last["source"].(map[string]any)["patch"].(string)
	if last["complete"] != true || !strings.HasSuffix(patch, "+last-line\n") {
		t.Fatal("lost patch tail")
	}
	after := read("xggit://ui/current", "")
	if before["page"] != after["page"] || before["viewToken"] != after["viewToken"] || after["kind"] != "todo" {
		t.Fatal("read moved foreground")
	}
}
