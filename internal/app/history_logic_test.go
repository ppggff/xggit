package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

func TestHistoryLogicPrecedenceAndLegacy(t *testing.T) {
	a, p, wait := readingFixture(t)
	run := func(expr string, want int) {
		t.Helper()
		readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text(expr)})
		if p.timeline.Len() != want {
			t.Fatalf("%q got %d want %d", expr, p.timeline.Len(), want)
		}
		ts := p.timeline.Query().Terms()
		copy := searchterm.Format(ts)
		back, err := searchterm.Parse(copy, nil)
		if err != nil || !searchterm.IsExpression("commit", copy, false) || !reflect.DeepEqual(ts, back) {
			t.Fatal(copy, err, ts, back)
		}
	}
	run("/message First OR /message Second AND /message absent", 1)
	run("(/message First /or /message Second) /and /message absent", 0)
	run("/not /( /message First /or /( /message Second /and /author nobody /) /)", 1)
	run("NOT (NOT (/message First OR /message Second))", 2)
	run(`/message "a (b) OR c" OR /regex /message "^(First|Second)$"`, 2)
	run("/author Fixture AND NOT (/message First OR /message Second)", 0)
	run("/message First OR (/message Second AND NOT /author nope)", 2)
	legacy := `[{"kind":"提交信息","text":"First"},{"kind":"提交信息","text":"Second","or":true},{"kind":"提交信息","text":"absent"}]`
	restored, err := gitread.DecodeTerms(legacy)
	if err != nil || restored[0].Open != "(" || restored[1].Close != 1 {
		t.Fatal(restored, err)
	}
	q := p.timeline.Query()
	q.Text = legacy
	index, err := p.repo.HistoryIndex(t.Context(), q)
	if err != nil || index.Len() != 0 {
		t.Fatal("legacy OR priority changed", index, err)
	}
	for _, invalid := range []string{"()", "OR a", "a AND", "a AND OR b", "(a", "a)", "(a OR )", "a NOT", "/author", "/message \"x"} {
		if _, err := searchterm.Parse(invalid, nil); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}
func TestHistoryLogicGroupControls(t *testing.T) {
	a, p, wait := readingFixture(t)
	expr := "/message First OR /message Second AND /author Fixture"
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "expression", Query: cmdexec.Text(expr)})
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.historyView(c, a.current(), p) }, 820, 184)
	selectRange := func(first, last string) {
		t.Helper()
		for _, label := range []string{first, last} {
			if err := tt.ClickWith(ui.Shift, label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		if err := tt.RightClick(last); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("添加分组"); err != nil {
			t.Fatal(err, p.timeline.TermSelection(), tt.Texts())
		}
		r := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
		if r.Status != "completed" {
			t.Fatal(r.Error)
		}
		tt.Frame()
	}
	selectRange("提交信息：First", "提交信息：Second")
	selectRange("提交信息：First", "作者：Fixture")
	terms := p.timeline.Query().Terms()
	if len(searchterm.Groups(terms)) != 2 || terms[0].Open != "((" {
		t.Fatal(terms)
	}
	if _, err := searchterm.Change(terms, "group", "1:2", "", gitread.HistoryTerm{}); err == nil {
		t.Fatal("crossing group accepted")
	}
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.Frame()
		bar, ok := tt.Find("当前筛选条件")
		if !ok || bar.H != 26 {
			t.Fatal(bar)
		}
		for _, label := range []string{"(", ")", "AND", "OR", "提交信息：First"} {
			box, ok := tt.Find(label)
			if !ok || absCenter(box, bar) > .5 {
				t.Fatal(label, bar, box)
			}
		}
		if dir := os.Getenv("XGGIT_HISTORY_CAPTURE"); dir != "" {
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("nested-%t.png", dark)))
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
	if err := tt.Click("("); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.timeline.TermSelection().Pair == "" {
		t.Fatal("pair selection", a.error)
	}
	if err := tt.RightClick("("); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("排除整组"); err != nil {
		t.Fatal(err)
	}
	r := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if r.Status != "completed" || p.timeline.Len() != 0 {
		t.Fatal(r.Error, p.timeline.Query().SearchLabel())
	}
	tt.Frame()
	copyRun(t, a, cmdexec.Args{Kind: "condition", Target: "expression"})
	if tt.Clipboard() != searchterm.Format(p.timeline.Query().Terms()) {
		t.Fatal(tt.Clipboard())
	}
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "ungroup", Target: "0:2:0"})
	if len(searchterm.Groups(p.timeline.Query().Terms())) != 1 {
		t.Fatal(p.timeline.Query())
	}
	readRun(t, a, wait, "history.search", cmdexec.Args{Mode: "remove-group", Target: "0:1:0"})
	if len(p.timeline.Query().Terms()) != 1 || p.timeline.Query().Terms()[0].Or || p.timeline.Query().Terms()[0].Close != 0 {
		t.Fatal(p.timeline.Query())
	}
}
func TestHistoryLogicDraftAndLocate(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "commit", Query: cmdexec.Text("")})
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 960, 580)
	if err := tt.Click("历史搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/")
	tt.Type("(")
	tt.Frame()
	if !strings.Contains(p.timeline.Draft().Text(), "(") {
		t.Fatal("open", p.timeline.Draft().Text(), tt.Texts())
	}
	tt.Type("First ")
	tt.Type("/")
	if _, ok := tt.Find("筛选搜索类型"); !ok {
		t.Fatal("missing chooser after value", p.timeline.Draft().Text(), tt.Texts())
	}
	tt.Type("or")
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !strings.Contains(p.timeline.Draft().Text(), "/or") {
		t.Fatal("or", p.timeline.Draft().Text(), tt.Texts())
	}
	tt.Type("Second ")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if p.timeline.Query().Text != "" || p.primaryJob.Busy {
		t.Fatal("unfinished draft submitted", p.timeline.Query(), p.timeline.Draft().Text(), p.primaryJob.Busy, a.error)
	}
	tt.Type("/")
	tt.Type(")")
	tt.Frame()
	if !strings.Contains(p.timeline.Draft().Text(), ")") {
		t.Fatal("close", p.timeline.Draft().Text(), tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	r := wait(mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]))
	if r.CommandID != "history.search" || r.Status != "completed" || len(p.timeline.Query().Terms()) != 2 || p.timeline.Len() != 2 {
		t.Fatal(r.CommandID, r.Error, p.timeline.Query(), p.timeline.Draft().Text(), a.error)
	}
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "locate", Query: cmdexec.Text("First")})
	readRun(t, a, wait, "history.find", cmdexec.Args{Query: cmdexec.Text("/( ")})
	if got := searchterm.Of(p.timeline.Find()); len(got) != 1 || got[0].Text != "First" {
		t.Fatal("lost complete match", got)
	}
	readRun(t, a, wait, "history.find", cmdexec.Args{Query: cmdexec.Text("/( First /or Second /)")})
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "pin"})
	if got := searchterm.Of(p.timeline.Find()); len(got) != 2 || got[0].Open != "(" {
		t.Fatal(got)
	}
	readRun(t, a, wait, "history.find", cmdexec.Args{Mode: "negate-group", Target: "0:1:0"})
	if !strings.HasPrefix(searchterm.Format(searchterm.Of(p.timeline.Find())), "NOT (") {
		t.Fatal(p.timeline.Find())
	}
}
