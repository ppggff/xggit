package app

import (
	"reflect"
	"slices"
	"testing"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestHistoryConditionsRemoveIndependentEntries(t *testing.T) {
	want := []gitread.HistoryFilter{{Path: "src", Since: "2025-01-01", Until: "2025-02-01"}, {Path: "docs", Since: "2025-06-01"}}
	p := &page{}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Filters = slices.Clone(want)
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	s := &session{}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	conditions := p.timeline.PageFilters(p.Kind(), english.Text(nil))
	left := history.WithoutConditions(p.timeline.Query(), p.Kind() == pagekind.File, conditions[0].Key)
	if len(left.Filters) != 1 || left.Filters[0] != want[1] || !slices.Equal(p.timeline.Query().Filters, want) {
		t.Fatal("removed wrong entry")
	}
	for _, condition := range conditions {
		left = history.WithoutConditions(left, p.Kind() == pagekind.File, condition.Key)
	}
	if len(left.Filters) != 0 {
		t.Fatal("clear all left shifted entries")
	}
}

func TestHistoryFiltersPersistAndCloseWithoutClearing(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.pages.At(0)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Filters = []gitread.HistoryFilter{{Path: "src", Since: "2025-01-01"}, {Until: "2025-05-01"}}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	snapshot := capturePage(p)
	fresh := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(fresh, snapshot)
	if !reflect.DeepEqual(fresh.timeline.Query().Filters, p.timeline.Query().Filters) {
		t.Fatal("restore lost OR entries")
	}
	{
		nextQuery := fresh.timeline.Query()
		nextQuery.Filters[0].Path = "changed"
		fresh.timeline = fresh.timeline.WithQuery(nextQuery)
	}
	if snapshot.Query.Filters[0].Path != "src" {
		t.Fatal("restored state aliases snapshot")
	}
	for _, width := range []int{600, 1000} {
		p.timeline = p.timeline.WithFiltersOpen(true)
		p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithFilter(gitread.HistoryFilter{Path: "draft"}))
		tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, width, 600)
		if err := tt.Click("关闭筛选条"); err != nil {
			t.Fatal(err)
		}
		if p.timeline.FiltersOpen() || len(p.timeline.Query().Filters) != 2 || p.timeline.Draft().Filter().Path != "draft" {
			t.Fatal("close changed active filters or draft", p.timeline.FiltersOpen(), len(p.timeline.Query().Filters), p.timeline.Draft().Filter(), a.error, a.commands.Len())
		}
		p.timeline = p.timeline.WithFiltersOpen(true)
		tt.Frame()
		if err := tt.Click("文件路径"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEscape)
		if p.timeline.FiltersOpen() || len(p.timeline.Query().Filters) != 2 {
			t.Fatal("Escape did not only close editor")
		}
	}
}

func TestFilterEscapeFromOutsideHistoryFocus(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.current()
	p.timeline = p.timeline.WithFiltersOpen(true)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { ui.Button(c, "Outside history"); a.historyView(c, s, p) })
	}, 1000, 600)
	if err := tt.Click("Outside history"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if p.timeline.FiltersOpen() {
		t.Fatal("window Escape did not close unfocused filter bar")
	}
}
