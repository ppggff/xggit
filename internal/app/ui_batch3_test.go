package app

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"

	"github.com/egoist/mygo/ui"
)

func historyGraphFocus(commits []gitread.Commit, cursor string) map[string]bool {
	flags := history.NewLineage(commits, nil, graph.Layout{}).Related(cursor)
	out := map[string]bool{}
	for i, f := range flags {
		if f != 0 {
			out[commits[i].OID] = true
		}
	}
	return out
}
func TestGraphFocusUsesAncestryNotLane(t *testing.T) {
	cs := []gitread.Commit{{OID: "main", Parents: []string{"m"}}, {OID: "feature", Parents: []string{"f"}}, {OID: "m", Parents: []string{"base"}}, {OID: "f", Parents: []string{"base"}}, {OID: "base", Parents: []string{"missing"}}}
	if got := historyGraphFocus(cs, "f"); !reflect.DeepEqual(got, map[string]bool{"feature": true, "f": true, "base": true}) {
		t.Fatal(got)
	}
	if got := historyGraphFocus(cs, "base"); len(got) != 5 {
		t.Fatal(got)
	}
	if got := historyGraphFocus(cs, "missing"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestGraphNodeSelectDoesNotFoldOrChangeScope(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{side}, Cursor: side})
	before := captureInputs(p)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.historyView(c, a.current(), p) }, 950, 550)
	_, ok := tt.Find("Merge graph-side")
	if !ok {
		t.Fatal("missing row")
	}
	if err := tt.Click("提交 · " + a.short(merge)); err != nil {
		t.Fatal(err)
	}
	if historyGraphCursor(p) != merge || p.timeline.Folds()[merge] {
		t.Fatal("node did not select without fold", historyGraphCursor(p), p.timeline.Folds())
	}
	if !reflect.DeepEqual(before, captureInputs(p)) {
		t.Fatal("selection changed search drafts")
	}
	last := a.commands.executions[a.commands.order[len(a.commands.order)-1]].Result
	if last.CommandID != "history.select" {
		t.Fatal(last.CommandID)
	}
}

func TestCompactFileTreeDoesNotRewriteSavedColumns(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.setTabLayout(p.kind, tabLayout{Files: ui.TableLayout{Order: []string{"name", "status", "stats"}, Widths: map[string]float32{"name": 190, "status": 30, "stats": 65}}})
	before := ui.TableLayout{Order: slices.Clone(a.tabLayouts[p.kind].Files.Order), Widths: maps.Clone(a.tabLayouts[p.kind].Files.Widths)}
	for _, width := range []int{260, 450, 260} {
		tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, width, 450)
		tt.Frame()
		tt.Frame()
		if !reflect.DeepEqual(before, a.tabLayouts[p.kind].Files) {
			t.Fatal("responsive width changed saved columns", a.tabLayouts[p.kind].Files)
		}
	}
}

func TestGraphNodeReplacesHiddenSelection(t *testing.T) {
	a, p, merge, side, wait := historyGraphFixture(t)
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{side}, Cursor: side})
	readRun(t, a, wait, "history.fold", cmdexec.Args{Mode: "collapse", Target: merge, ProjectionToken: historyProjectionToken(p)})
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 950, 550)
	_, ok := tt.Find("Merge graph-side")
	if !ok {
		t.Fatal("missing merge")
	}
	if err := tt.Click("提交 · " + a.short(merge)); err != nil {
		t.Fatal(err)
	}
	if p.timeline.Selected().Len() != 1 || !p.timeline.Selected().Has(merge) || !p.timeline.Folds()[merge] {
		t.Fatal("node retained hidden selection or unfolded", p.timeline.Selected().Len(), p.timeline.Folds())
	}
}

func TestGraphFocusContinuesAfterConvergingBranches(t *testing.T) {
	a, s, p := selectionFixture(t, 0, 40)
	p.timeline = p.timeline.WithCommits([]gitread.Commit{{OID: "b", Parents: []string{"parent"}}, {OID: "a", Parents: []string{"parent"}}, {OID: "x"}, {OID: "parent"}})
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	p.timeline = p.timeline.WithRow(1)
	p.timeline = p.timeline.Adding("a")
	var f historyFrame
	_ = ui.NewTester(func(c *ui.Context) { f = a.projectHistory(c, s, p) }, 900, 500)
	found := 0
	for i := 2; i < f.model.Count(); i++ {
		row := f.model.Row(i)
		for _, edge := range row.Edges {
			if edge.Target == "parent" {
				found++
				if !edge.Focused {
					t.Fatalf("continuation dimmed row %s: %+v", row.OID, edge)
				}
			}
		}
	}
	if found < 2 {
		t.Fatal("missing converging segments", found)
	}
}

func BenchmarkGraphFocus55k(b *testing.B) {
	cs := make([]gitread.Commit, 55512)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i+1)
		if i+1 < len(cs) {
			cs[i].Parents = []string{fmt.Sprintf("%040x", i+2)}
		}
	}
	layout := graph.BuildPublished(cs, nil)
	index := graph.IndexRows(layout.Rows)
	for _, tc := range []struct {
		name   string
		layout graph.Layout
	}{{"Adjacency", graph.Layout{}}, {"Published", layout}} {
		b.Run(tc.name, func(b *testing.B) {
			lineage := history.NewLineage(cs, index, tc.layout)
			b.ReportAllocs()
			for b.Loop() {
				if flags := lineage.Related(cs[23].OID); flags[0] != 2 || flags[len(cs)-1] != 1 {
					b.Fatal("broken lineage")
				}
			}
		})
	}
}

func TestDetailSingleRowAtWideAndNarrowWidths(t *testing.T) {
	a, p, _ := readingFixture(t)
	for _, width := range []int{1200, 850, 600, 420} {
		tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, a.current(), p) }, width, 500)
		tt.Frame()
		tt.Frame()
		title, ok := tt.Find(p.commit.Subject())
		if !ok {
			t.Fatal("missing title", width)
		}
		info, ok := tt.Find("完整信息")
		if !ok {
			t.Fatal("missing details control", width)
		}
		if title.X < 0 || title.W <= 0 || title.X+title.W > float32(width)+1 || info.X+info.W > float32(width)+1 || title.Y > info.Y+info.H || info.Y > title.Y+title.H {
			t.Fatalf("single row overlap/overflow width %d title=%v info=%v", width, title, info)
		}
	}
}
