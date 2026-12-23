package app

import (
	"github.com/egoist/mygo/ui"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestHistoryConditionsRemoveIndependentEntries(t *testing.T) {
	want := []gitread.HistoryFilter{{Path: "src", Since: "2025-01-01", Until: "2025-02-01"}, {Path: "docs", Since: "2025-06-01"}}
	p := &page{}
	p.query.Filters = slices.Clone(want)
	s := &session{}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	conditions := historyConditions(s, p)
	left := withoutHistoryConditions(p, p.query, conditions[0].key)
	if len(left.Filters) != 1 || left.Filters[0] != want[1] || !slices.Equal(p.query.Filters, want) {
		t.Fatal("removed wrong entry")
	}
	for _, condition := range conditions {
		left = withoutHistoryConditions(p, left, condition.key)
	}
	if len(left.Filters) != 0 {
		t.Fatal("clear all left shifted entries")
	}
}

func TestHistoryFiltersPersistAndCloseWithoutClearing(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.pages.At(0)
	p.query.Filters = []gitread.HistoryFilter{{Path: "src", Since: "2025-01-01"}, {Until: "2025-05-01"}}
	snapshot := capturePage(p)
	fresh := newPage(p.repo, p.title, p.kind)
	applyPageInputs(fresh, snapshot)
	if !reflect.DeepEqual(fresh.query.Filters, p.query.Filters) {
		t.Fatal("restore lost OR entries")
	}
	fresh.query.Filters[0].Path = "changed"
	if snapshot.Query.Filters[0].Path != "src" {
		t.Fatal("restored state aliases snapshot")
	}
	for _, width := range []int{600, 1000} {
		p.filtersOpen = true
		p.draft = p.draft.WithFilter(gitread.HistoryFilter{Path: "draft"})
		tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, width, 600)
		if err := tt.Click("关闭筛选条"); err != nil {
			t.Fatal(err)
		}
		if p.filtersOpen || len(p.query.Filters) != 2 || p.draft.Filter().Path != "draft" {
			t.Fatal("close changed active filters or draft", p.filtersOpen, len(p.query.Filters), p.draft.Filter(), a.error, len(a.commands.order))
		}
		p.filtersOpen = true
		tt.Frame()
		if err := tt.Click("文件路径"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEscape)
		if p.filtersOpen || len(p.query.Filters) != 2 {
			t.Fatal("Escape did not only close editor")
		}
	}
}

func TestFilterEscapeFromOutsideHistoryFocus(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.current()
	p.filtersOpen = true
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { ui.Button(c, "Outside history"); a.historyView(c, s, p) })
	}, 1000, 600)
	if err := tt.Click("Outside history"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if p.filtersOpen {
		t.Fatal("window Escape did not close unfocused filter bar")
	}
}
