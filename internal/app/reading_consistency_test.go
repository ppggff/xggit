package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/cli"

	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestConsistencyLocateRestoresInstalledHistoryRange(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/message Second")})
	a.stopHistoryWake()
	saved := checkpoints.page.Encoded(capturePage(p))
	old := p.CommitID()
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Second after restart")
	refreshHistoryLoadFixture(t, a, p)
	for _, fixed := range []bool{false, true} {
		name := "current branches"
		if fixed {
			name = "fixed revision"
		}
		t.Run(name, func(t *testing.T) {
			v := checkpoints.page.Decoded(saved)
			want := []string{p.repo.Head, old}
			if fixed {
				v.Kind, v.ReferenceMode = "revision", "fixed"
				v.AppliedFilter.ReferenceMode = "fixed"
				want = []string{old}
			}
			cold := newPage(p.repo, v.Title, v.Kind)
			cold.awaitRestore(&v)
			s := &session{repo: p.repo, refs: a.current().refs, pages: workspacenav.Of(cold)}
			b := &App{prefs: defaults(), sessions: workspacenav.Of(s)}
			t.Cleanup(func() {
				b.stopHistoryWake()
				s.stop()
				if b.bindingFactory != nil {
					b.bindingFactory.Close()
				}
			})
			q := fileSelectionQueue(b)
			b.readRestoredPage(s, cold)
			for cold.primaryJob.Busy || cold.detailJob.Busy || cold.fileJob.Busy || cold.treeJob.Busy || cold.historyLocate().status == "running" {
				fileSelectionApply(t, q)
			}
			if !slices.Equal(cold.historyIndex.IDs(), want) || cold.CommitID() != old || cold.CurrentPath() != v.CurrentPath {
				t.Fatal("wrong window or restored detail", cold.historyIndex.IDs(), cold.CommitID(), cold.CurrentPath())
			}
			hits := cold.scan.tracking.Result().IDs()
			if cold.historyLocate().status != "complete" || !slices.Equal(hits, want) || !cold.historyIndex.Matches(cold.repo, cold.timeline.Query()) {
				t.Fatalf("restored locate disagrees with the installed index: hits %v, want %v, tips %v", hits, want, cold.timeline.Query().Tips)
			}
			if !slices.Equal(capturePage(cold).Query.Tips, []string{want[0]}) || b.commands.Len() != 0 {
				t.Fatal("checkpoint lost the installed range or replayed a command")
			}
		})
	}
}

func TestConsistencyDateHighlights(t *testing.T) {
	t.Setenv("GIT_COMMITTER_DATE", "2020-06-10T12:00:00")
	a, p, wait := readingFixture(t)
	t.Setenv("GIT_COMMITTER_DATE", "2020-06-12T12:00:00")
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Third")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1000, 500)
	for _, tc := range []struct {
		text string
		want int
	}{
		{"/date 1999-01-01", 0},
		{"/date 2020-06-12", 1},
		{"/date 2020-06-10", 2},
		{"/date 2020-06-10..2020-06-12", 3},
		{"/date 2020-06-10 AND /message First", 1},
	} {
		readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text(tc.text)})
		tt.Frame()
		for i := 0; i < frame.model.Count(); i++ {
			if len(frame.model.Row(i).DateMatches) != 0 {
				t.Fatalf("%s: date decorated before scan", tc.text)
			}
		}
		limit := time.After(5 * time.Second)
		for p.historyLocate().status == "running" {
			select {
			case fn := <-q:
				fn()
			case <-limit:
				t.Fatal("scan timed out")
			}
		}
		tt.Frame()
		if p.historyLocate().status != "complete" || p.scan.tracking.Result().Len() != tc.want || frame.model.Count() != 3 {
			t.Fatalf("%s: status %s, hits %d, rows %d", tc.text, p.historyLocate().status, p.scan.tracking.Result().Len(), frame.model.Count())
		}
		for i := 0; i < frame.model.Count(); i++ {
			row := frame.model.Row(i)
			index, _ := p.scan.tracking.Result().Position(row.OID)
			if (len(row.DateMatches) > 0) != (index > 0) {
				t.Errorf("%s: date highlight disagrees with hit for %s", tc.text, row.Subject)
			}
		}
	}
}

func TestConsistencyLocateMatchesGitRows(t *testing.T) {
	a, p, wait := readingFixture(t)
	for _, message := range []string{"Alpha\nBravo", "One\nTwo", "One Two", "Kelvin", "CAFÉ", "Aſsure", "Subject\n\nActual body"} {
		creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", message)
	}
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	s := a.current()
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	t.Cleanup(a.stopHistoryWake)
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1000, 540)
	table := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1000, 540)
	for _, tc := range []struct {
		expr string
		want int
		hint string
	}{
		{`/message "Alpha Bravo"`, 0, ""},
		{`/all "Alpha Bravo"`, 0, ""},
		{`/message "One Two"`, 1, ""},
		{"/message kelvin", 0, ""},
		{"/message café", 0, ""},
		{"/message assure", 0, ""},
		{"/message Bravo", 1, ""},
		{`/message "Actual body"`, 1, ""},
		{`/message "Alpha Bravo" OR /message Subject`, 1, ""},
		{`/author "@example.test"`, p.timeline.Len(), "作者命中"},
		{`/committer "reading@example.test"`, p.timeline.Len(), "提交者命中"},
		{`/all "@example.test"`, p.timeline.Len(), "命中"},
		{"/author reading", p.timeline.Len(), ""},
	} {
		readRun(t, a, wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text(tc.expr)})
		limit := time.After(5 * time.Second)
		for p.historyLocate().status == "running" {
			select {
			case fn := <-q:
				fn()
			case <-limit:
				t.Fatal("locate timed out", tc.expr)
			}
		}
		tt.Frame()
		if p.historyLocate().status != "complete" || p.scan.tracking.Result().Len() != tc.want {
			t.Fatalf("%s: status %s, hits %d", tc.expr, p.historyLocate().status, p.scan.tracking.Result().Len())
		}
		for i := range frame.model.Count() {
			row := frame.model.Row(i)
			index, _ := p.scan.tracking.Result().Position(row.OID)
			painted := len(row.SubjectMatches)+len(row.AuthorMatches)+len(row.CommitterMatches)+len(row.HashMatches)+len(row.DateMatches)+len(row.FindPreviewMatches) > 0
			if painted != (index != 0 && tc.hint == "") {
				t.Errorf("%s: row %q, match index %d, highlighted %t", tc.expr, row.Subject, index, painted)
			}
			if row.IndirectMatch != (index != 0 && tc.hint != "") {
				t.Errorf("%s: row %q, match index %d, indirect %t", tc.expr, row.Subject, index, row.IndirectMatch)
			}
		}
		table.Frame()
		if tc.hint != "" && !table.HasText(tc.hint) {
			t.Errorf("%s: missing visible field hint %q", tc.expr, tc.hint)
		}
		if tc.hint == "" && (table.HasText("作者命中") || table.HasText("提交者命中")) {
			t.Errorf("%s: stale author or committer hint", tc.expr)
		}
	}
}

// Use the same local object protocol and owner queue for both observation
// and navigation. Always wait for the admitted command, including continuations.
func consistencyObject(t *testing.T, a *App, op automation.ObjectRequest, wantErr string) cli.Data {
	t.Helper()
	raw, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	instance, err := a.cliInstance()
	if err != nil {
		t.Fatal(err)
	}
	request := automation.Request{Local: true, Method: "cli.object", Instance: instance, Run: a.commandRun(), Protocol: automation.CLIProtocol, Arguments: raw}
	orig := a.uiPost
	defer func() { a.uiPost = orig }()
	q := fileSelectionQueue(a)
	result := make(chan automation.Response, 1)
	go func() { result <- a.queryAutomation(t.Context(), request) }()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("timed out", op.URI)
		case resp := <-result:
			if wantErr != "" {
				if resp.Error == nil || resp.Error.Code != wantErr {
					t.Fatalf("%s: expected %s, got %v", op.URI, wantErr, resp.Error)
				}
				return nil
			}
			if resp.Error != nil {
				t.Fatalf("%s: %v", op.URI, resp.Error)
			}
			v := cli.ObjectMap(resp)
			if op.Action == "open" || op.Action == "select" {
				id, _ := v["operationId"].(string)
				r, ok := a.UICommandResult(id)
				if !ok {
					t.Fatalf("%s: missing operation", op.URI)
				}
				r = waitReadQueue(a, q, t)(r)
				if r.Status != "completed" {
					t.Fatalf("%s: %s %v", op.URI, r.Status, r.Error)
				}
				v["executed"] = r.CommandID
			}
			return v
		}
	}
}

func readConsistencyObject(t *testing.T, a *App, uri string) cli.Data {
	t.Helper()
	return consistencyObject(t, a, automation.ObjectRequest{Action: "read", URI: uri, Include: []string{"history"}}, "")
}

func TestConsistencyViewRejectsChangedFileOrder(t *testing.T) {
	a, p, wait, _, _ := cliUIFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	const files = "xggit://ui/current/files"
	before := readConsistencyObject(t, a, files)["viewToken"].(string)
	old, code := listOf(p).Adjacent(false)
	if code != "" || old != "linked" {
		t.Fatal("expected only root files", old, code)
	}
	readRun(t, a, wait, "files.scope", filesExample{Scope: "all"})
	next, code := listOf(p).Adjacent(false)
	if code != "" || next != "deep/nested/你好 file.go" {
		t.Fatal("missing newly loaded next file", next, code)
	}
	after := readConsistencyObject(t, a, files)["viewToken"].(string)
	op := automation.ObjectRequest{Action: "open", URI: files + "/next", View: before}
	consistencyObject(t, a, op, "view_changed")
	if p.CurrentPath() != "README.md" || before == after {
		t.Fatal("stale navigation changed the original selection")
	}
	op.View = after
	consistencyObject(t, a, op, "")
	if p.CurrentPath() != next {
		t.Fatalf("fresh navigation reached %q", p.CurrentPath())
	}
}

func TestConsistencyViewRejectsChangedDiffSide(t *testing.T) {
	a, p, wait, _, _ := cliUIFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	const current = "xggit://ui/current"
	before := readConsistencyObject(t, a, current)
	link := before["relations"].(map[string]any)["displayed"].(string)
	readRun(t, a, wait, "reader.control", readerInput{Scope: "page", Page: p.ID(), Target: "old", Mode: "find.open"})
	after := readConsistencyObject(t, a, current)
	if p.displayedReading().Side != "old" || after["relations"].(map[string]any)["displayed"] == link {
		t.Fatal("expected the same file with a different active side")
	}
	op := automation.ObjectRequest{Action: "open", URI: link, View: before["viewToken"].(string)}
	consistencyObject(t, a, op, "view_changed")
	if a.current().current() != p || p.displayedReading().Side != "old" {
		t.Fatal("stale open took over the current reader")
	}
	op.View = after["viewToken"].(string)
	consistencyObject(t, a, op, "")
	if a.current().current().displayedReading().Side != "new" {
		t.Fatal("fresh open did not use the explicit new side")
	}
}

func TestConsistencyTreeFileAddresses(t *testing.T) {
	a, p, wait, _, _ := cliUIFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	const files = "xggit://ui/current/files"
	check := func(uri string) map[string]string {
		t.Helper()
		links := map[string]string{}
		for _, raw := range readConsistencyObject(t, a, uri)["items"].([]any) {
			item := raw.(map[string]any)
			path := item["path"].(string)
			link, _ := item["address"].(string)
			loc, err := address.Parse(link)
			if err != nil || loc.Path != "blob/"+path || loc.Get("rev") != p.Comparison().New {
				t.Fatalf("file %q has no fixed tree address: %q", path, link)
			}
			// A symlink is a Git blob, but the text reader must not follow it.
			wantErr := ""
			if path == "linked" {
				wantErr = "capability_unavailable"
			}
			data := consistencyObject(t, a, automation.ObjectRequest{Action: "read", URI: link}, wantErr)
			if wantErr == "" && (data["kind"] != "blob" || data["oid"] != p.Comparison().New) {
				t.Fatal("address did not read the listed version", path)
			}
			links[path] = link
		}
		return links
	}
	root := check(files)
	readRun(t, a, wait, "files.scope", filesExample{Scope: "all"})
	const unchanged = "deep/nested/你好 file.go"
	all := check(files)
	if len(root) != 3 || len(all) != 4 || all[unchanged] == "" || root["other.txt"] != all["other.txt"] {
		t.Fatal("file identity changed while expanding the tree")
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: unchanged})
	if check(files + "/selection")[unchanged] != all[unchanged] || check(files)[unchanged] != all[unchanged] {
		t.Fatal("the same unchanged file acquired a different address on selection")
	}
}

// Use the actual rendered model as a second oracle, and check expected
// full commit IDs separately so a shared projection error cannot pass.
func checkHistoryTable(t *testing.T, a *App, want []string, cursor string, selected ...string) string {
	t.Helper()
	s := a.current()
	p := s.current()
	var frame historyFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1000, 500)
	tt.Frame()
	v := frame.model.Values()
	if frame.model.Count() != len(want) || v.Cursor != cursor || len(v.Selected) != len(selected) {
		t.Fatalf("UI rows %d cursor %q selected %v, want %v %q %v", frame.model.Count(), v.Cursor, v.Selected, want, cursor, selected)
	}
	for i, oid := range want {
		if frame.model.OID(i) != oid || slices.Contains(v.Selected, oid) != slices.Contains(selected, oid) {
			t.Fatalf("UI row %d differs from %s", i, oid)
		}
	}
	before := a.cliViewToken(s, p)
	for _, region := range []string{"list", "list/selection", "list/cursor", "list/current", "query"} {
		data := readConsistencyObject(t, a, "xggit://ui/current/"+region)
		h := data["history"].(map[string]any)
		if h["rows"] != float64(len(want)) || h["selectionCount"] != float64(len(selected)) || h["cursor"] != cursor {
			t.Fatalf("%s: wrong history %v", region, h)
		}
		if p.hasComparisonTable() && data["historyWindow"].(map[string]any)["loaded"] != float64(len(want)) {
			t.Fatalf("wrong window %v", data["historyWindow"])
		}
		if region == "query" {
			if data["query"].(map[string]any)["cursor"] != cursor {
				t.Fatal("query cursor")
			}
			continue
		}
		var got, expected []string
		for _, oid := range want {
			if region == "list" || region == "list/selection" && slices.Contains(selected, oid) || (region == "list/cursor" || region == "list/current") && cursor == oid {
				expected = append(expected, oid)
			}
		}
		for _, item := range data["items"].([]any) {
			row := item.(map[string]any)
			oid := row["oid"].(string)
			got = append(got, oid)
			if row["selected"] != slices.Contains(selected, oid) || row["cursor"] != (oid == cursor) {
				t.Errorf("%s: wrong row flags %v", region, row)
			}
		}
		if !slices.Equal(got, expected) {
			t.Fatalf("%s: expected %v, got %v", region, expected, got)
		}
	}
	if s.current() != p || a.cliViewToken(s, p) != before {
		t.Fatal("observation changed the view")
	}
	return before
}

func TestConsistencyComparisonList(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	old, next := p.ParentAt(0), p.repo.Head
	cmp := showFile(t, a, req, wait)(automation.GitRequest{Old: old, New: next})
	pair := cmp.persistentTarget()
	order := []string{next, old}
	token := checkHistoryTable(t, a, order, "", old, next)
	move := func(dir, view, wantErr string) {
		t.Helper()
		v := consistencyObject(t, a, automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/" + dir, View: view}, wantErr)
		if wantErr == "" && v["executed"] != "comparison.inspect" {
			t.Fatal(v)
		}
		if saved := capturePage(cmp); a.current().current() != cmp || cmp.persistentTarget() != pair || saved.target() != pair {
			t.Fatal("replaced comparison or saved inspection")
		}
	}
	find := func(q string) {
		t.Helper()
		readRun(t, a, wait, "history.find", historyMenuInput{Mode: "filter", Query: cmdexec.Text(q)})
	}
	find("First")
	move("next", token, "view_changed")
	move("next", checkHistoryTable(t, a, []string{old}, "", old), "")
	move("next", checkHistoryTable(t, a, []string{old}, old, old), "end_of_window")
	find("Second")
	checkHistoryTable(t, a, []string{next}, "")
	find("no matching endpoint")
	move("prev", checkHistoryTable(t, a, nil, ""), "end_of_window")
	find("")
	move("prev", checkHistoryTable(t, a, order, old, old), "")
	checkHistoryTable(t, a, order, next, next)
	readRun(t, a, wait, "comparison.inspect", cmdexec.Empty{})
	move("prev", checkHistoryTable(t, a, order, "", old, next), "")
	checkHistoryTable(t, a, order, old, old)
	// A snapshot stores the pair, not the temporary cursor. Restoring it must
	// not issue an inspection or an implicit relative movement.
	cold := dormantReader(t, a, p, cmp)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: cold.ID()})
	checkHistoryTable(t, a, order, "", old, next)
	if cold.compare.Visiting() || cold.persistentTarget() != pair {
		t.Fatal("inspection replayed during restore")
	}
}

func TestConsistencyHistoryComparisonOnly(t *testing.T) {
	a, p, wait, _, _ := cliUIFixture(t)
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Third")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	next, middle, old := p.timeline.ID(0), p.timeline.ID(1), p.timeline.ID(2)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{next, old}, Cursor: next})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "comparison-items", Visible: cmdexec.Bool(true)})
	token := checkHistoryTable(t, a, []string{next, old}, next, next, old)
	move := automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/next", View: token}
	if got := consistencyObject(t, a, move, ""); got["executed"] != "comparison.inspect" {
		t.Fatal(got)
	}
	checkHistoryTable(t, a, []string{next, old}, old, old)
	readRun(t, a, wait, "comparison.inspect", cmdexec.Empty{})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "comparison-items", Visible: cmdexec.Bool(false)})
	move.View = checkHistoryTable(t, a, []string{next, middle, old}, next, next, old)
	if got := consistencyObject(t, a, move, ""); got["executed"] != "history.select" {
		t.Fatal(got)
	}
	checkHistoryTable(t, a, []string{next, middle, old}, middle, middle)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{next, old}, Cursor: old})
	// Multi-selection compares a pair; its cursor can differ from p.commit.
	checkHistoryTable(t, a, []string{next, middle, old}, old, next, old)
}

func TestConsistencyComparisonGap(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	first, old := p.ParentAt(0), p.repo.Head
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Third")
	next := recentTagGit(t, a, "rev-parse", "HEAD")
	cmp := showFile(t, a, req, wait)(automation.GitRequest{Old: old, New: next})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "comparison-history", Visible: cmdexec.Bool(true)})
	pending := cliUIViewFor(t, a, req)
	if w := pending.HistoryWindow; w == nil || w.TotalKnown || w.Loaded != 0 {
		t.Fatalf("unread gap reported as complete: %+v", w)
	}
	original := a.uiPost
	q := fileSelectionQueue(a)
	a.maintainComparisonHistoryRead()
	for a.comparisonHistoryRead.job.Busy {
		fileSelectionApply(t, q)
	}
	a.uiPost = original
	if status := cmp.comparison().Observe(); status.Status != "ready" {
		t.Fatal(status)
	}
	consistencyObject(t, a, automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/next", View: pending.View}, "view_changed")
	token := checkHistoryTable(t, a, []string{next, old}, "", old, next)
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "comparison-common", Visible: cmdexec.Bool(true)})
	consistencyObject(t, a, automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/prev", View: token}, "view_changed")
	token = checkHistoryTable(t, a, []string{next, old, first}, "", old, next)
	consistencyObject(t, a, automation.ObjectRequest{Action: "open", URI: "xggit://ui/history/prev", View: token}, "")
	checkHistoryTable(t, a, []string{next, old, first}, first, first)
}

// Reopen the actual displayed link through the local object protocol.
// Identical paths on both sides ensure a file name cannot decide the side.
func TestConsistencyDisplayedAddress(t *testing.T) {
	for _, side := range []string{"old", "new"} {
		t.Run(side, func(t *testing.T) {
			a, p, wait, req, _ := cliUIFixture(t)
			cmp := showFile(t, a, req, wait)(automation.GitRequest{Old: p.ParentAt(0), New: p.repo.Head, Path: "other.txt", Side: side})
			before := cmp.displayedReading()
			if before.Kind != "diff" || before.Side != side {
				t.Fatalf("initial target %+v", before)
			}
			checkDisplayedLink(t, a, cmp)
		})
	}
}

func checkDisplayedLink(t *testing.T, a *App, p *page) {
	t.Helper()
	before := p.displayedReading()
	files := readConsistencyObject(t, a, "xggit://ui/current/files")
	row := files["items"].([]any)[0].(map[string]any)
	change, err := address.Parse(row["address"].(string))
	if err != nil || change.Get("side") != "" || change.Path != "diff/"+p.CurrentPath() {
		t.Fatalf("expected a whole change in the file list: %v", row)
	}
	v := readConsistencyObject(t, a, "xggit://ui/current")
	loc, _ := v["relations"].(map[string]any)["displayed"].(string)
	link, err := address.Parse(loc)
	if err != nil || link.Get("side") != before.Side || link.Path != "diff/"+p.CurrentPath() {
		t.Fatalf("displayed address %q for %+v", loc, before)
	}
	data := consistencyObject(t, a, automation.ObjectRequest{Action: "read", URI: loc}, "")
	src := data["source"].(map[string]any)
	if src["version"] != before.Version || src["path"] != before.Path || src["side"] != before.Side {
		t.Fatalf("address read wrong side %v", src)
	}
	consistencyObject(t, a, automation.ObjectRequest{Action: "open", URI: loc}, "")
	after := a.current().current()
	if after != p || before != after.displayedReading() {
		t.Fatalf("%s: target changed from %+v to %+v", loc, before, after.displayedReading())
	}
}

func TestConsistencyRenamedDiffAddress(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	dir := p.repo.Path
	const prev, next = "before #.txt", "after #.txt"
	write := func(name, last string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Repeat("stable text\n", 40)+last+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(prev, "old line")
	creationGit(t, dir, "add", prev)
	creationGit(t, dir, "commit", "-m", "before")
	old := recentTagGit(t, a, "rev-parse", "HEAD")
	creationGit(t, dir, "mv", prev, next)
	write(next, "new line")
	creationGit(t, dir, "commit", "-am", "after")
	newID := recentTagGit(t, a, "rev-parse", "HEAD")
	cmp := showFile(t, a, req, wait)(automation.GitRequest{Old: old, New: newID, Path: next, Side: "old"})
	if d := cmp.displayedReading(); d.Path != prev || d.Version != old {
		t.Fatal(d)
	}
	checkDisplayedLink(t, a, cmp)
	v := readConsistencyObject(t, a, "xggit://ui/current/viewer/lines?side=new#L41")
	line := v["lines"].([]any)[0].(map[string]any)
	if line["text"] != "new line" || line["path"] != next || line["version"] != newID || cmp.displayedReading().Side != "old" {
		t.Fatal(line)
	}
	readRun(t, a, wait, "comparison.swap", cmdexec.Empty{})
	if d := cmp.displayedReading(); d.ListPath != prev || d.Path != next || d.Version != newID {
		t.Fatal(d)
	}
	checkDisplayedLink(t, a, cmp)
}

func TestConsistencyRootAndDeletion(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	root := p.ParentAt(0)
	open := showFile(t, a, req, wait)
	created := open(automation.GitRequest{Commit: root, Path: "other.txt", Side: "new"})
	checkDisplayedLink(t, a, created)
	creationGit(t, p.repo.Path, "rm", "other.txt")
	creationGit(t, p.repo.Path, "commit", "-m", "remove")
	deleted := open(automation.GitRequest{Old: p.repo.Head, New: recentTagGit(t, a, "rev-parse", "HEAD"), Path: "other.txt", Side: "old"})
	checkDisplayedLink(t, a, deleted)
}

func TestConsistencyHistorySelectionSnapshot(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	next, old := p.timeline.ID(0), p.timeline.ID(1)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "all", ProjectionToken: historyProjectionToken(p)})
	both := p.displayedHistory()
	again := p.displayedHistory()
	if len(both.selected) != 2 || !both.isSelected(old) || !both.isSelected(next) || &both.selected[0] != &again.selected[0] {
		t.Fatal("ordinary history rebuilt the selection")
	}
	var frame historyFrame
	ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 900, 480)
	frame.model.Values().Selected[0] = "modified"
	a.UIState().Repositories[0].Pages[0].Selected[0] = "modified"
	if !p.displayedHistory().isSelected(old) || !p.displayedHistory().isSelected(next) {
		t.Fatal("external selection aliases cache")
	}
	selectOne := func(id string) historyTable {
		t.Helper()
		readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{id}, Cursor: id})
		return p.displayedHistory()
	}
	first := selectOne(old)
	second := selectOne(next)
	if !first.isSelected(old) || first.isSelected(next) || !second.isSelected(next) || second.isSelected(old) || len(both.selected) != 2 || !both.isSelected(next) || !both.isSelected(old) {
		t.Fatal("selection changed an earlier snapshot")
	}
	copy := *p
	copy.timeline = copy.timeline.WithoutSelection()
	for i := range p.timeline.Selected().Revision() - 1 {
		copy.timeline = copy.timeline.Selecting([]string{fmt.Sprint(i)})
	}
	copy.timeline = copy.timeline.Selecting([]string{old})
	if copy.timeline.Selected().Revision() != p.timeline.Selected().Revision() {
		t.Fatal("the copy needs the same revision")
	}
	if got := copy.displayedHistory(); !got.isSelected(old) || got.isSelected(next) {
		t.Fatal("copied page reused a different owner's snapshot")
	}
}
