package workspace

import (
	"fmt"
	"slices"
	"testing"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"
)

type tabSample struct {
	LegacyLayoutValue LegacyLayout
	Mark              int
}

func (v tabSample) LegacyLayout() LegacyLayout { return v.LegacyLayoutValue }
func (v tabSample) WithoutLayout() tabSample   { v.LegacyLayoutValue = LegacyLayout{}; return v }

type layoutFixture struct {
	name, source, entry string
	index               int
	pages, work         []tabSample
}

func (s layoutFixture) Location() string                             { return s.name }
func (s layoutFixture) Source() string                               { return s.source }
func (s layoutFixture) LayoutEntry() string                          { return s.entry }
func (s layoutFixture) LayoutPages() (int, []tabSample, []tabSample) { return s.index, s.pages, s.work }
func (s layoutFixture) WithLayoutPages(pages, work []tabSample) layoutFixture {
	s.pages, s.work = pages, work
	return s
}
func TestLayoutMigrationOrderBoundsAndOwnership(t *testing.T) {
	restore := func(v tablecolumns.Columns, _ int) tablecolumns.Columns { return v }
	rules := LayoutRules{History: restore, Search: restore, Files: restore, Blame: restore}
	page := func(percent float32) tabSample {
		return tabSample{LegacyLayout{Kind: pagekind.File, Columns: LegacyColumns{DiffSplitPercent: percent}}, 42}
	}
	first := layoutFixture{name: "other", pages: []tabSample{page(61)}}
	second := layoutFixture{name: "path", source: "id", entry: "row", index: 1, pages: []tabSample{page(71), page(81)}, work: []tabSample{page(91)}}
	open := []layoutFixture{first, second}
	closed := map[string]layoutFixture{"b": first, "a": second}
	for _, key := range []string{"path", "id", "row"} {
		got := RestoreLayouts(rules, nil, key, open, closed)
		if got[pagekind.File].DiffSplit != 81 {
			t.Fatal(key, got)
		}
	}
	if got := RestoreLayouts(rules, nil, "missing", open, closed); got[pagekind.File].DiffSplit != 61 {
		t.Fatal(got)
	}
	if got := RestoreLayouts(rules, nil, "", nil, closed); got[pagekind.File].DiffSplit != 81 {
		t.Fatal(got)
	}
	if got := RestoreLayouts(rules, map[pagekind.Kind]TabLayout{}, "row", open, closed); len(got) != 0 {
		t.Fatal("empty map reimported legacy", got)
	}
	for _, pct := range []float32{-1, 0, 100, 101} {
		got := rules.Normalize(pagekind.File, TabLayout{DiffSplit: pct, CommitInfoHeight: 99}, 1, 1)
		if !got.Empty() {
			t.Fatal(got)
		}
	}
	kept := TabLayout{DiffSplit: 60, CommitInfoHeight: 10000}.After(TabLayout{})
	if got := RestoreLayouts(rules, map[pagekind.Kind]TabLayout{pagekind.File: kept}, "", open, closed)[pagekind.File]; got.DiffSplit != 60 || got.CommitInfoHeight != 10000 || got.Revision() != 0 || kept.Revision() != 1 {
		t.Fatal(got)
	}
	stripped := StripLayouts(open, closed)
	if open[1].pages[1].LegacyLayoutValue.Kind != "" || open[1].work[0].Mark != 42 || stripped["a"].work[0].LegacyLayoutValue.Kind != "" || closed["a"].pages[1].LegacyLayoutValue.Kind != pagekind.File || second.work[0].LegacyLayoutValue.Kind != pagekind.File {
		t.Fatal("page or map borrowed")
	}
	if !SupportsLayout(pagekind.History) || !SupportsLayout(pagekind.Todo) || SupportsLayout("invalid") {
		t.Fatal("unsupported layout")
	}
}
func TestLegacyColumnsUseTheirOwnRendererAndCurrentPaneDefaults(t *testing.T) {
	var calls []string
	named := func(name string) func(tablecolumns.Columns, int) tablecolumns.Columns {
		return func(c tablecolumns.Columns, rev int) tablecolumns.Columns {
			calls = append(calls, fmt.Sprint(name, rev))
			return c
		}
	}
	rules := LayoutRules{History: named("commits"), Search: named("hits"), Blame: named("blame"), Files: named("files")}
	out := map[pagekind.Kind]TabLayout{}
	cols := LegacyColumns{BlameColumnVersion: 11, MatchesColumnVersion: 12, HistoryColumnVersion: 13, FilesColumnVersion: 14, SearchSplit: 60}
	for _, kind := range []pagekind.Kind{pagekind.History, pagekind.Search, pagekind.Blame, pagekind.Todo} {
		rules.Merge(out, LegacyLayout{Kind: kind, Columns: cols, TodoSplit: 275})
	}
	for _, k := range []string{"hits12", "blame11", "commits13", "files14"} {
		if !slices.Contains(calls, k) {
			t.Fatal(calls)
		}
	}
	if out[pagekind.Search].PaneSplit != 0 || out[pagekind.Todo].PaneSplit != 275 {
		t.Fatal(out)
	}
}
