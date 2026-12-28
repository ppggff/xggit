package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/historyview"

	"github.com/egoist/mygo/ui"
)

// comparisonStrip is what the list of a comparison says about itself and the
// controls it offers, each with the command behind it.
func comparisonStrip(a *App, p *page) string {
	var f historyFrame
	ui.NewTester(func(c *ui.Context) { f = a.projectHistory(c, a.current(), p) }, 1100, 720)
	v := f.model.Values()
	var out []string
	add := func(name string, values ...any) {
		if s := strings.TrimSpace(fmt.Sprintln(values...)); s != "" {
			out = append(out, name+": "+s)
		}
	}
	side := func(oid string) string { return oid[:min(len(oid), 4)] }
	add("view", v.ComparisonView)
	add("sides", side(v.ComparisonOld), v.OldLabel, side(v.ComparisonNew), v.NewLabel)
	add("state", fmt.Sprint(v.FixedComparison, v.ComparisonOpen, v.Reading.RevealIndex))
	controls := append([]historyview.Control{v.Compare, v.Compact}, v.LoadControls...)
	for _, c := range append(controls, v.ScopeControls...) {
		if c.Label == "" {
			continue
		}
		state := ""
		if c.Disabled {
			state = " disabled"
		}
		if c.Selected {
			state += " selected"
		}
		request := f.plan.requests[c.Key]
		var args panelExample
		if err := json.Unmarshal(request.Arguments, &args); err != nil {
			panic(err)
		}
		visible := ""
		if args.Visible != nil {
			visible = fmt.Sprint(" ", *args.Visible)
		}
		add(c.Label+state, request.ID, args.Panel+visible)
	}
	add("empty", v.Empty)
	add("count", v.Count)
	add("warning", v.SelectionWarning)
	add("short", v.ComparisonCount)
	add("path", v.ComparisonPath)
	add("notice", v.ComparisonNotice)
	add("error", v.JobError)
	return strings.Join(out, "\n")
}

func TestComparisonListControls(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	sides := "sides: " + old.OID[:4] + " 旧 " + next.OID[:4] + " 新"
	shows := func(name string, p *page, want ...string) {
		t.Helper()
		if got, want := comparisonStrip(a, p), strings.Join(want, "\n"); got != want {
			t.Fatalf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
	panel := func(name string, visible bool) {
		t.Helper()
		readRun(t, a, wait, "layout.panel", panelExample{Panel: name, Visible: cmdexec.Bool(visible)})
	}

	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old.OID, next.OID}})
	shows("two commits of the history", p, sides, "state: false false 0",
		"固定比较: comparison.pin", "仅显示比较项: layout.panel comparison-items true", "count: 2 条")
	panel(compare.Items, true)
	shows("only the two", p, "view: endpoints", sides, "state: false false -1",
		"固定比较: comparison.pin", "显示全部历史: layout.panel comparison-items false", "count: 2 条")
	readRun(t, a, wait, "history.find", historyMenuInput{Query: cmdexec.Text("First")})
	readRun(t, a, wait, "history.find", historyMenuInput{Direction: "next"})
	if p.historyFindReveal == 0 {
		t.Fatal("the search did not move to its match")
	}
	if got := comparisonStrip(a, p); !strings.Contains(got, "state: false false 0\n") {
		t.Fatal("a match of the search in this list is not scrolled to", got)
	}
	p.historyRevealSerial++
	if got := comparisonStrip(a, p); !strings.Contains(got, "state: false false -1\n") {
		t.Fatal("a row of the whole history is scrolled to", got)
	}
	readRun(t, a, wait, "history.find", historyMenuInput{Query: cmdexec.Text("")})
	readRun(t, a, wait, "comparison.inspect", compareExample{Target: old.OID})
	shows("only the two, one opened", p, "view: endpoints", sides, "state: false false -1",
		"返回比较: comparison.inspect", "count: 2 条")
	readRun(t, a, wait, "comparison.inspect", cmdexec.Empty{})

	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	q := a.current().current()
	shows("pinned", q, "view: endpoints", sides, "state: true false -1",
		"提交差距: layout.panel comparison-history true", "紧凑显示: layout.panel comparison-compact true")
	panel(compare.Compact, true)
	shows("compact", q, "view: endpoints", sides, "state: true false -1",
		"提交差距: layout.panel comparison-history true", "紧凑显示 selected: layout.panel comparison-compact false")

	panel(compare.Between, true)
	open := []string{sides, "state: true true -1", "收起提交差距: layout.panel comparison-history false"}
	scope := []string{"显示共同提交: layout.panel comparison-common true", "只看当前文件: layout.panel comparison-file-history true"}
	between := func(name, view string, scope []string, want ...string) {
		t.Helper()
		shows(name, q, slices.Concat([]string{"view: difference:" + view}, open, scope, want)...)
	}
	between("being read", "", scope, "empty: 正在读取比较历史…")
	read := func(refused error) {
		t.Helper()
		query, ok := a.wantedComparisonHistory(q)
		if !ok {
			t.Fatal("nothing to read")
		}
		found, err := query.Read(t.Context(), q.repo, refused)
		if refused == nil && err != nil {
			t.Fatal(err)
		}
		q.compare = q.compare.WithTimeline(found)
	}
	read(errors.New("refused"))
	between("not read", "", scope, "error: 比较历史读取失败 · refused")
	read(nil)
	between("read", "", scope, "warning: 旧侧独有 0 · 新侧独有 1", "short: 旧 0 · 新 1")
	panel(compare.Shared, true)
	between("with the shared commits", ":shared", []string{"显示共同提交 selected: layout.panel comparison-common false", scope[1]},
		"warning: 旧侧独有 0 · 新侧独有 1", "short: 旧 0 · 新 1")
	panel(compare.OfFile, true)
	ofFile := []string{"显示共同提交 disabled: layout.panel comparison-common false", "只看当前文件 selected: layout.panel comparison-file-history false"}
	between("of the file, being read", "README.md", ofFile, "empty: 正在读取比较历史…")
	read(nil)
	between("of the file", "README.md", ofFile, "warning: 旧侧独有 0 · 新侧独有 1 · README.md", "short: 旧 0 · 新 1", "path: README.md")
	readRun(t, a, wait, "comparison.inspect", compareExample{Target: next.OID})
	between("of the file, one opened", "README.md", append([]string{"返回比较: comparison.inspect"}, ofFile...),
		"warning: 旧侧独有 0 · 新侧独有 1 · README.md", "short: 旧 0 · 新 1", "path: README.md")
	readRun(t, a, wait, "comparison.inspect", cmdexec.Empty{})

	q.installPageState(q.WithPath(""))
	between("of no file", "", ofFile, "empty: 选择文件以筛选比较历史")
	panel(compare.OfFile, false)
	if got := comparisonStrip(a, q); !strings.Contains(got, "\n只看当前文件 disabled: layout.panel comparison-file-history true") {
		t.Fatal("a comparison without a file offers the history of one", got)
	}
}

func TestComparisonListTellsWhatItLeavesOut(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	q := newPage(p.repo, "comparison", "compare")
	base := p.timeline.ID(0)
	var stream strings.Builder
	stream.WriteString("reset refs/heads/long\nfrom " + base + "\n\n")
	for i := range gitread.ComparisonHistoryLimit + 1 {
		fmt.Fprintf(&stream, "commit refs/heads/long\ncommitter Test <test@example.com> %d +0000\ndata 1\nx\n", 1700000000+i)
	}
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", p.repo.Path}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(string(out), err)
		}
		return strings.TrimSpace(string(out))
	}
	git(stream.String(), "fast-import", "--quiet")
	tip := git("", "rev-parse", "refs/heads/long")
	shows := func(name string, want ...string) {
		t.Helper()
		query, ok := a.wantedComparisonHistory(q)
		if !ok {
			t.Fatal("nothing to read")
		}
		found, err := query.Read(t.Context(), q.repo, nil)
		if err != nil {
			t.Fatal(err)
		}
		q.compare = q.compare.WithTimeline(found)
		got := comparisonStrip(a, q)
		for _, line := range want {
			if !strings.Contains("\n"+got+"\n", "\n"+line+"\n") {
				t.Fatalf("%s: no %q in\n%s", name, line, got)
			}
		}
	}
	q.installPageState(q.WithComparison(gitread.Comparison{Old: base, New: tip}))
	for _, name := range []string{compare.Between, compare.Shared} {
		state, err := q.comparison().Showing(name, true)
		if err != nil {
			t.Fatal(err)
		}
		q.compare = state
	}
	shows("too many", "显示共同提交 disabled: layout.panel comparison-common false", "notice: 图中显示前 160 个独有提交",
		"warning: 旧侧独有 0 · 新侧独有 161 · 图中显示前 160 个独有提交")

	if err := os.WriteFile(filepath.Join(p.repo.Path, ".git", "shallow"), []byte(base+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := gitread.Open(t.Context(), p.repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	q.repo = repo
	shows("shallow and too many", "notice: 浅克隆 · 数量只覆盖可读取的历史 · 图中显示前 160 个独有提交")
}
