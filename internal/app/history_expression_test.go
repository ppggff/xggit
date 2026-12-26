package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

func TestHistoryExpressionCommands(t *testing.T) {
	a, p, wait := readingFixture(t)
	run := func(id string, args cmdexec.Args) { readRun(t, a, wait, id, args) }
	run("history.search", cmdexec.Args{Mode: "append", Kind: "author", Query: cmdexec.Text("Reading Fixture")})
	if len(p.commits) != 1 || len(p.query.Terms()) != 2 {
		t.Fatalf("author intersection %+v %v", p.query, len(p.commits))
	}
	run("history.search", cmdexec.Args{Mode: "append", Kind: "message", Query: cmdexec.Text("First")})
	if len(p.commits) != 0 {
		t.Fatal("AND")
	}
	run("history.search", cmdexec.Args{Mode: "group", Target: "1:2"})
	run("history.search", cmdexec.Args{Mode: "join", Target: "2"})
	if len(p.commits) != 1 || p.commits[0].Subject() != "Second" {
		t.Fatal("OR group", p.query)
	}
	run("history.search", cmdexec.Args{Mode: "exclude", Target: "0"})
	if len(p.commits) != 1 || p.commits[0].Subject() != "First" {
		t.Fatal("NOT")
	}
	run("history.search", cmdexec.Args{Mode: "remove", Target: "1"})
	if len(p.query.Terms()) != 2 || p.query.Terms()[1].Or {
		t.Fatal("removing group head")
	}
	run("search.input", cmdexec.Args{Target: "term:1"})
	if p.draft.Text() != "First" || p.draft.Term() != "1" {
		t.Fatal("edit")
	}
	run("history.search", cmdexec.Args{Mode: "replace", Target: "1", Kind: "hash", Query: cmdexec.Text(p.commits[0].OID[8:])})
	if len(p.commits) != 1 {
		t.Fatal("hash")
	}
	rec := a.prefs.Searches[recordKey(p.repo)][0]
	if prepareRecordedSearch(p.repo, rec).query.Text != p.query.Text {
		t.Fatal("record")
	}
	run("history.find", cmdexec.Args{Mode: "locate", Kind: "message", Query: cmdexec.Text("First")})
	run("history.find", cmdexec.Args{Mode: "pin"})
	if p.historyFind.Query != "" || len(searchterm.Of(p.historyFind)) != 1 {
		t.Fatal(p.historyFind)
	}
	restored := roundTripFindPage(t, capturePage(p))
	if restored.Inputs.Find != p.historyFind || restored.Query.Text != p.query.Text {
		t.Fatal("restored search changed")
	}
	run("history.search", cmdexec.Args{Mode: "convert"})
	if p.historyFind.Enabled || len(p.query.Terms()) != 3 {
		t.Fatal("convert")
	}
}
func TestHistoryFullScanPausedPaginationAndResume(t *testing.T) {
	a, p, wait := readingFixture(t)
	cmd := exec.Command("git", "-C", p.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "--allow-empty", "-m", "title", "-m", "body token")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	cmd = exec.Command("git", "-C", p.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "--allow-empty", "-m", "newest")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	repo, err := gitread.Open(context.Background(), p.repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	a.current().repo, p.repo = repo, repo
	a.prefs.HistoryBatch = 1
	a.prefs.AutoHistoryLimit = 0
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("")})
	if !p.more {
		t.Fatal("expected page", len(p.commits), p.query)
	}
	original := p.commit.OID
	queue := make(chan func(), 20)
	a.uiPost = func(fn func()) { queue <- fn }
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 980, 400)
	tick := func() {
		t.Helper()
		tt.Frame()
		select {
		case f := <-queue:
			f()
		case <-time.After(4 * time.Second):
			t.Fatalf("worker stalled %v %v %v", p.scan.failure, p.enrich.failure, p.scan.key)
		}
	}
	tt.Frame()
	readRun(t, a, wait, "history.background", cmdexec.Args{Mode: "pause"})
	if !a.current().enrichmentPaused || p.enrich.task.Busy {
		t.Fatal("pause")
	}
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("body token"), Kind: "message"})
	tt.Frame()
	p.scan.due = time.Time{}
	for i := 0; i < 4 && p.scan.result == nil; i++ {
		tick()
	}
	if p.scan.result == nil || len(p.scan.result.ids) != 1 {
		t.Fatal("expected one Git match")
	}
	if _, visible := historyProjection(p).index.Lookup(p.scan.result.ids[0]); visible {
		t.Fatalf("missing body %+v %v", p.scan.result.ids, p.scan.failure)
	}
	matches := p.scan.result
	readRun(t, a, wait, "history.find", cmdexec.Args{Direction: "next"})
	for i := 0; i < 4 && p.scan.pending != ""; i++ {
		tick()
	}
	if p.scan.result != matches || matches.ids[0] != p.historyFind.Current || p.historyRevealIndex != 1 ||
		!strings.Contains(p.commits[1].Message, "body token") || p.commit.OID != original || !a.current().enrichmentPaused {
		t.Fatalf("reveal %d %v %s", p.historyRevealIndex, p.scan.failure, p.commit.OID)
	}
	tt.Frame()
	readRun(t, a, wait, "history.background", cmdexec.Args{Mode: "resume"})
	tick()
	if !p.enrich.complete || !strings.Contains(p.fullHistoryRow(p.commits[1]).Message, "body token") {
		t.Fatal("incomplete", p.enrich.failure, p.enrich.done)
	}
}
func TestHistoryRetrySchedule(t *testing.T) {
	b := historyEnrichment{done: 512}
	now := time.Now()
	for _, delay := range []time.Duration{2, 5, 15, 0} {
		b.retry = time.Time{}
		b.failed(errors.New("connection reset by peer"), now)
		if delay == 0 && !b.retry.IsZero() || delay != 0 && b.retry.Sub(now) != delay*time.Second || b.done != 512 {
			t.Fatal(delay, b)
		}
	}
	b = historyEnrichment{}
	b.failed(errors.New("Permission denied"), now)
	if !b.retry.IsZero() {
		t.Fatal("authentication retried")
	}
}

func TestHistorySearchBarAlignment(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "append", Kind: "author", Query: cmdexec.Text("Fixture")})
	for _, mode := range []string{"filter", "locate"} {
		if mode == "locate" {
			readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("Second")})
		}
		for _, w := range []int{430, 760, 1140} {
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, w, 220)
			tt.Frame()
			name := "历史搜索"
			if mode == "locate" {
				name = "定位历史匹配项"
			}
			field, ok := tt.Find(name)
			if !ok {
				t.Fatal(name)
			}
			for _, label := range []string{"选择搜索类型", "搜索模式 · " + map[string]string{"locate": "定位", "filter": "过滤"}[mode]} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.X+r.W > field.X+1 || absCenter(r, field) > 1.5 || field.W < 48 || field.X+field.W > float32(w) {
					t.Errorf("%s %d %s %+v %+v", mode, w, label, r, field)
				}
			}
			if dir := os.Getenv("XGGIT_HISTORY_CAPTURE"); dir != "" {
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d.png", mode, w)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
func absCenter(a, b ui.Rect) float32 { d := a.Y + a.H/2 - b.Y - b.H/2; return max(d, -d) }

func TestHistorySlashAliasAndPinKeys(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate"})
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 900, 500)
	if err := tt.Click("定位历史匹配项"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	tt.Type("author")
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if p.historyFind.Kind != "author" {
		t.Fatal("alias", p.historyFind, tt.Texts(), a.error)
	}
	tt.Type("Reading Fixture")
	if p.historyFind.Query != "Reading Fixture" {
		t.Fatal("focus", p.historyFind, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if p.historyFind.Pinned == "" || p.historyFind.Query != "" {
		t.Fatal("pin", p.historyFind, a.error)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if p.historyFind.Query != "Reading Fixture" || p.historyFind.Editing != "0" {
		t.Fatal("edit", p.historyFind, a.error)
	}
}

func TestHistoryBackgroundFloatAndStaleActions(t *testing.T) {
	a, p, wait := readingFixture(t)
	b := &p.enrich
	b.index = p.historyIndex
	b.started = time.Now().Add(-time.Second)
	b.version = 1
	b.done = 100
	b.total = 1000
	s := a.current()
	tt := newShellProgressTester(t, a)
	tt.Frame()
	old := a.backgroundRequest(s, p, "pause")
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !s.enrichmentPaused {
		t.Fatal("not paused")
	}
	if err := tt.Click("×"); err != nil {
		t.Fatal(err)
	}
	if !b.hidden || !s.enrichmentPaused {
		t.Fatal("hidden state")
	}
	if got := a.ExecuteUICommand(old); got.Status == "completed" {
		t.Fatal("stale action")
	}
	var resume *UICommandRequest
	for _, entry := range a.activityJobs() {
		if entry.Name == "history-enrich" {
			resume = offered(entry.Cancel)
		}
	}
	if resume == nil || wait(a.ExecuteUICommand(*resume)).Status != "completed" || s.enrichmentPaused || b.done != 100 || b.hidden {
		t.Fatal("panel resume")
	}
	b.failed(errors.New("Permission denied"), time.Now())
	tt.Frame()
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if b.failure != "" || b.done != 100 {
		t.Fatal("manual retry reset")
	}
}

func TestHistoryExpressionNativeSubmission(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text(""), Kind: "commit"})
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 780, 360)
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	enter := func(text string) {
		tt.Type(text)
		tt.Key(0, ui.KeyEnter)
		result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
		result = wait(result)
		if result.Status != "completed" || result.CommandID != "history.search" {
			t.Fatalf("%s %s %v %s", result.CommandID, result.Status, result.Error, a.error)
		}
		tt.Frame()
	}
	enter("Second")
	if len(p.query.Terms()) != 1 || len(p.commits) != 1 {
		t.Fatal(p.query)
	}
	tt.Type("/")
	tt.Type("author")
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	enter("Reading Fixture")
	if len(p.query.Terms()) != 2 || p.query.Terms()[1].Kind != "作者" || len(p.commits) != 1 {
		t.Fatal("append", p.query, tt.Texts())
	}
	if err := tt.Click("AND"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	got := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if got.Status != "completed" || len(p.commits) != 2 {
		t.Fatal("toggle OR", got.Error, p.query)
	}
	tt.Frame()
	if err := tt.Click("综合：Second"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if p.draft.Term() != "0" || p.draft.Text() != "Second" {
		t.Fatal(p.draft.Term(), p.draft.Text())
	}
}

func TestHistoryAppendKeepsDisjunctionAcrossNativeAndCLI(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	req.Local, req.Grant, req.Author = true, "", ""
	const expression = "/message First OR /message Second"
	set := func() {
		t.Helper()
		readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text(expression)})
		if len(p.commits) != 2 {
			t.Fatal("expected both initial matches", p.query.Terms())
		}
	}
	check := func() {
		t.Helper()
		if len(p.commits) != 1 || p.commits[0].Subject() != "Second" {
			t.Fatalf("AND append must constrain both OR alternatives: %+v", p.query.Terms())
		}
	}
	set()
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 880, 460)
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Second")
	tt.Key(0, ui.KeyEnter)
	got := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if got.CommandID != "history.search" || got.Status != "completed" {
		t.Fatal(got)
	}
	check()
	set()
	var view cliUIView
	data := cliUICall(t, a, req, "state", automation.UIRequest{Include: []string{"find"}}, "")
	if err := json.Unmarshal(data, &view); err != nil || view.Find == nil {
		t.Fatalf("missing find state: %s, %v", data, err)
	}
	cliUICall(t, a, req, "find", automation.UIRequest{
		View: view.Find.ViewToken,
		Find: &automation.UIFindRequest{Scope: "filter", Action: "add", Expr: cmdexec.Text("Second")},
	}, "")
	got = wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if got.CommandID != "history.search" || got.Status != "completed" {
		t.Fatal(got)
	}
	check()

	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "expression", Query: cmdexec.Text(expression)})
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate", Kind: "message", Query: cmdexec.Text("Second")})
	live := searchterm.Format(searchterm.Of(p.historyFind))
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "pin"})
	if fixed := searchterm.Format(searchterm.Of(p.historyFind)); fixed != live ||
		fixed != `(/message "First" OR /message "Second") AND /message "Second"` {
		t.Fatalf("the live and pinned queries must agree: %q vs %q", live, fixed)
	}

	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text(expression + " AND /message Second")})
	if len(p.commits) != 2 {
		t.Fatal("an explicitly entered full expression must keep AND precedence", p.query.Terms())
	}
}

func TestHistoryDateFallbackThroughHistoryCommand(t *testing.T) {
	a, p, wait := readingFixture(t)
	days := []string{"12", "10", "13"}
	ids := make([]string, 0, len(days))
	for _, day := range days {
		t.Setenv("GIT_AUTHOR_DATE", "2026-01-"+day+"T12:00:00Z")
		t.Setenv("GIT_COMMITTER_DATE", "2026-01-"+day+"T12:00:00Z")
		creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "Date "+day)
		ids = append(ids, recentTagGit(t, a, "rev-parse", "HEAD"))
	}
	wrapper := appGitWrapper(t)
	body, err := os.ReadFile(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	shim := `for arg; do
    case "$arg" in
        --version) echo "git version 2.34.1"; exit ;;
        --since-as-filter=*) echo "fatal: unrecognized argument: $arg" >&2; exit 128 ;;
    esac
done
`
	if err := os.WriteFile(wrapper, []byte(strings.Replace(string(body), "#!/bin/sh\n", "#!/bin/sh\n"+shim, 1)), 0700); err != nil {
		t.Fatal(err)
	}
	a.prefs.GitExecutable = wrapper
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
	readRun(t, a, wait, "page.refresh", cmdexec.Args{})
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text("/date 2026-01-12..2026-01-13")})
	if len(p.commits) != 1 || p.commits[0].OID != ids[2] || !p.more || p.historyIndex.Len() != 2 {
		t.Fatal("first date page or total is incorrect", p.commits, p.more, p.historyIndex.Len())
	}
	readRun(t, a, wait, "history.load", cmdexec.Args{Mode: "next"})
	if len(p.commits) != 2 || p.commits[1].OID != ids[0] || p.more {
		t.Fatal("second date page omitted the newer ancestor", p.commits, p.more)
	}
}

func TestFollowedFileHistoryDateFiltersKeepPreRenameMatch(t *testing.T) {
	for _, tc := range []struct {
		name, root, rename, tip, since, until string
	}{
		{"since", "13", "10", "14", "2026-01-12T00:00:00Z", ""},
		{"until", "12", "15", "13", "", "2026-01-14T23:59:59Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			dir := p.repo.Path
			commit := func(day, message string) {
				t.Helper()
				stamp := "2026-01-" + day + "T12:00:00Z"
				t.Setenv("GIT_AUTHOR_DATE", stamp)
				t.Setenv("GIT_COMMITTER_DATE", stamp)
				creationGit(t, dir, "commit", "-m", message)
			}
			write := func(name, text string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write("before.txt", "first content\n")
			creationGit(t, dir, "add", "before.txt")
			commit(tc.root, "Before rename")
			first := recentTagGit(t, a, "rev-parse", "HEAD")
			creationGit(t, dir, "mv", "before.txt", "after.txt")
			commit(tc.rename, "Rename")
			write("after.txt", "later content\n")
			creationGit(t, dir, "add", "after.txt")
			commit(tc.tip, "After rename")
			tip := recentTagGit(t, a, "rev-parse", "HEAD")
			readRun(t, a, wait, "file.history", cmdexec.Args{Revision: tip, Path: "after.txt"})
			readRun(t, a, wait, "file.history.configure", cmdexec.Args{Follow: cmdexec.Bool(true)})
			file := a.current().current()
			if !file.query.Follow || len(file.commits) != 3 {
				t.Fatal("fixture must follow the rename", file.query, file.commits)
			}
			readRun(t, a, wait, "history.filter.add", cmdexec.Args{Path: "after.txt", Since: tc.since, Until: tc.until})
			if len(file.commits) != 2 || file.commits[0].OID != tip || file.commits[1].OID != first ||
				file.historyIndex.Position(first) != 1 {
				t.Fatal("date filter removed a commit reached through the rename", file.commits)
			}
		})
	}
}

func TestHistoryNativePreviousWaitsForFullList(t *testing.T) {
	t.Run("stays on page", func(t *testing.T) { testHistoryNativePreviousWaitsForFullList(t, false) })
	t.Run("leaves and returns", func(t *testing.T) { testHistoryNativePreviousWaitsForFullList(t, true) })
}

func testHistoryNativePreviousWaitsForFullList(t *testing.T, leavePage bool) {
	a, p, wait := readingFixture(t)
	var other *page
	if leavePage {
		readRun(t, a, wait, "todo.open", cmdexec.Args{})
		other = a.current().current()
		readRun(t, a, wait, "page.activate", cmdexec.Args{Page: p.id})
	}
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
	readRun(t, a, wait, "history.filters.clear", cmdexec.Args{})
	if !p.more || len(p.commits) != 1 {
		t.Fatal("expected a single loaded row")
	}
	selected := p.commit.OID
	oldest := recentTagGit(t, a, "rev-parse", "HEAD^")
	queue := make(chan func(), 32)
	a.uiPost = func(fn func()) { queue <- fn }
	t.Cleanup(a.stopHistoryWake)
	wait = waitReadQueue(a, queue, t)
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("Reading Fixture")})
	if results := p.historyFindResults(); len(results.hits) != 1 || results.hits[0].id != selected || p.scan.result != nil {
		t.Fatalf("expected a provisional match: %+v", results.hits)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 880, 460)
	if err := tt.Click("上一个命中"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	got := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if got.CommandID != "history.find" || got.Status != "completed" || p.historyFind.Current != "" || p.scan.step != "previous" {
		t.Fatalf("previous moved on a provisional result: %+v, %+v", got, p.historyFind)
	}
	if other != nil {
		readRun(t, a, wait, "page.activate", cmdexec.Args{Page: other.id})
		readRun(t, a, wait, "page.activate", cmdexec.Args{Page: p.id})
		oldest = ""
	}
	deadline := time.After(8 * time.Second)
	for p.historyLocate().status == "running" {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("queued previous did not settle")
		}
	}
	if p.historyLocate().status != "complete" || len(p.scan.result.ids) != 2 || p.scan.pending != "" ||
		p.historyFind.Current != oldest || p.commit.OID != selected {
		t.Fatalf("wrong complete locate target or selection: %+v, wanted %s", p.historyFind, oldest)
	}
}

func TestHistoryLocateFoldedBeforeSearchCompletes(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge})
	selected, detail := historySelectionToken(p), p.fileBody.Model()
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate", Kind: "hash", Query: cmdexec.Text(side)})
	readRun(t, a, wait, "history.find", cmdexec.Args{Direction: "next"})
	queue := make(chan func(), 3)
	a.uiPost = func(fn func()) { queue <- fn }
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 900, 320)
	tt.Frame()
	p.scan.due = time.Time{}
	for range 2 {
		tt.Frame()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatalf("no completion %s %s %s", p.scan.step, p.scan.failure, p.scan.pending)
		}
	}
	if p.historyFind.Current != side || p.folds[merge] || p.historyRevealIndex < 0 || p.graph.Rows[p.historyRevealIndex].Commit.OID != side || p.fileBody.Model() != detail || historySelectionToken(p) != selected {
		t.Fatalf("wrong target or changed reading: %+v, %v", p.historyFind, p.scan.failure)
	}
}

func TestHistoryConditionLineHeightAndJoin(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "commit", Query: cmdexec.Text("")})
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "append", Kind: "message", Query: cmdexec.Text("Second")})
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 760, 150)
	var listTop float32
	check := func(name, join string) {
		t.Helper()
		tt.Frame()
		bar, ok := tt.Find("当前筛选条件")
		if !ok || bar.H != 26 {
			t.Fatalf("%s: bar %+v", name, bar)
		}
		table, ok := tt.Find("历史列表")
		if !ok || listTop != 0 && table.Y != listTop {
			t.Fatalf("%s: list moved from %v to %v", name, listTop, table.Y)
		}
		listTop = table.Y
		chip, ok := tt.Find("提交信息：Second")
		if !ok || absCenter(chip, bar) > 0.5 {
			t.Fatalf("%s: chip %+v", name, chip)
		}
		if join != "" {
			button, ok := tt.Find(join)
			if !ok || button.W <= 0 || button.H != 22 || absCenter(button, bar) > 0.5 {
				t.Fatalf("%s: button %+v", name, button)
			}
		}
		if dir := os.Getenv("XGGIT_HISTORY_CAPTURE"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	toggle := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		result := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
		if result.Status != "completed" || result.CommandID != "history.search" {
			t.Fatal(result.Status, result.Error)
		}
	}
	check("one", "")
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "append", Kind: "author", Query: cmdexec.Text("Fixture")})
	check("and", "AND")
	toggle("AND")
	check("or", "OR")
	if len(p.commits) != 2 {
		t.Fatal("OR did not expand results")
	}
	tt.SetDark(true)
	check("or-dark", "OR")
	toggle("OR")
	check("and-dark", "AND")
	if len(p.commits) != 1 {
		t.Fatal("AND did not narrow results")
	}
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "remove", Target: "1"})
	check("one-dark", "")
}
