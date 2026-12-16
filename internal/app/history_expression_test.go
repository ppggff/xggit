package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/gitread"
)

func TestHistoryExpressionCommands(t *testing.T) {
	a, p, wait := readingFixture(t)
	run := func(id string, args uiCommandArgs) { readRun(t, a, wait, id, args) }
	run("history.search", uiCommandArgs{Mode: "append", Kind: "author", Query: uiText("Reading Fixture")})
	if len(p.commits) != 1 || len(p.query.Terms()) != 2 {
		t.Fatalf("author intersection %+v %v", p.query, len(p.commits))
	}
	run("history.search", uiCommandArgs{Mode: "append", Kind: "message", Query: uiText("First")})
	if len(p.commits) != 0 {
		t.Fatal("AND")
	}
	run("history.search", uiCommandArgs{Mode: "group", Target: "1:2"})
	run("history.search", uiCommandArgs{Mode: "join", Target: "2"})
	if len(p.commits) != 1 || p.commits[0].Subject() != "Second" {
		t.Fatal("OR group", p.query)
	}
	run("history.search", uiCommandArgs{Mode: "exclude", Target: "0"})
	if len(p.commits) != 1 || p.commits[0].Subject() != "First" {
		t.Fatal("NOT")
	}
	run("history.search", uiCommandArgs{Mode: "remove", Target: "1"})
	if len(p.query.Terms()) != 2 || p.query.Terms()[1].Or {
		t.Fatal("removing group head")
	}
	run("search.input", uiCommandArgs{Target: "term:1"})
	if p.queryText != "First" || p.editingTerm != "1" {
		t.Fatal("edit")
	}
	run("history.search", uiCommandArgs{Mode: "replace", Target: "1", Kind: "hash", Query: uiText(p.commits[0].OID[8:])})
	if len(p.commits) != 1 {
		t.Fatal("hash")
	}
	rec := a.prefs.Searches[recordKey(p.repo)][0]
	if prepareRecordedSearch(p.repo, rec).query.Text != p.query.Text {
		t.Fatal("record")
	}
	run("history.find", uiCommandArgs{Mode: "locate", Kind: "message", Query: uiText("First")})
	run("history.find", uiCommandArgs{Mode: "pin"})
	if p.historyFind.Query != "" || len(findTerms(p.historyFind)) != 1 {
		t.Fatal(p.historyFind)
	}
	restored := roundTripFindPage(t, capturePage(p))
	if restored.Inputs.Find != p.historyFind || restored.Query.Text != p.query.Text {
		t.Fatal("restored search changed")
	}
	run("history.search", uiCommandArgs{Mode: "convert"})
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
	readRun(t, a, wait, "history.search", uiCommandArgs{Query: uiText("")})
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
	readRun(t, a, wait, "history.background", uiCommandArgs{Mode: "pause"})
	if !a.current().enrichmentPaused || p.enrich.task.busy {
		t.Fatal("pause")
	}
	readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "locate", Query: uiText("body token"), Kind: "message"})
	tt.Frame()
	p.scan.due = time.Time{}
	for i := 0; i < 4 && !p.scan.ready; i++ {
		tick()
	}
	if len(p.scan.hits) != 1 || p.scan.hits[0].row != -1 {
		t.Fatalf("missing body %+v %v", p.scan.hits, p.scan.failure)
	}
	readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "next"})
	for i := 0; i < 4 && p.scan.pending != ""; i++ {
		tick()
	}
	if p.historyRevealIndex != 1 || !strings.Contains(p.commits[1].Message, "body token") || p.commit.OID != original || !a.current().enrichmentPaused {
		t.Fatalf("reveal %d %v %s", p.historyRevealIndex, p.scan.failure, p.commit.OID)
	}
	tt.Frame()
	readRun(t, a, wait, "history.background", uiCommandArgs{Mode: "resume"})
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
	readRun(t, a, wait, "history.search", uiCommandArgs{Mode: "append", Kind: "author", Query: uiText("Fixture")})
	for _, mode := range []string{"filter", "locate"} {
		if mode == "locate" {
			readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "locate", Query: uiText("Second")})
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
	readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "locate"})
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
			resume = entry.Cancel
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
	readRun(t, a, wait, "history.search", uiCommandArgs{Query: uiText(""), Kind: "commit"})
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
	if p.editingTerm != "0" || p.queryText != "Second" {
		t.Fatal(p.editingTerm, p.queryText)
	}
}

func TestHistoryLocateFoldedBeforeSearchCompletes(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.fold", uiCommandArgs{Mode: "collapse", Target: merge})
	selected, detail := historySelectionToken(p), p.body
	readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "locate", Kind: "hash", Query: uiText(side)})
	readRun(t, a, wait, "history.find", uiCommandArgs{Direction: "next"})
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
	if p.historyFind.Current != side || p.folds[merge] || p.historyRevealIndex < 0 || p.graph.Rows[p.historyRevealIndex].Commit.OID != side || p.body != detail || historySelectionToken(p) != selected {
		t.Fatalf("wrong target or changed reading: %+v, %v", p.historyFind, p.scan.failure)
	}
}

func TestHistoryConditionLineHeightAndJoin(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", uiCommandArgs{Kind: "commit", Query: uiText("")})
	readRun(t, a, wait, "history.search", uiCommandArgs{Mode: "append", Kind: "message", Query: uiText("Second")})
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
	readRun(t, a, wait, "history.search", uiCommandArgs{Mode: "append", Kind: "author", Query: uiText("Fixture")})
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
	readRun(t, a, wait, "history.search", uiCommandArgs{Mode: "remove", Target: "1"})
	check("one-dark", "")
}
