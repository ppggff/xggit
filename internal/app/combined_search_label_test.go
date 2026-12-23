package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

func TestCombinedConditionsAreShownAsText(t *testing.T) {
	a, p, _ := resultSearchFixture(t)
	a.prefs.Language = "en"
	terms := []gitread.HistoryTerm{{Kind: "作者", Text: "Ada"}, {Kind: "提交信息", Text: "fix"}}
	q := gitread.Query{Kind: gitread.ExpressionKind, Text: gitread.EncodeTerms(terms)}
	record := makeSearchRecord(a.current(), p, q, false)
	a.rememberSearch(p.repo, record)
	page := prepareRecordedSearch(p.repo, record)
	if got := a.pageTitle(page); got != "Combined · "+q.SearchLabel() {
		t.Error("page title", got)
	}

	state, _ := json.Marshal(operationState{Page: &savedPage{Title: page.title, Kind: page.kind, Query: q}})
	if got := operationSummary(state, "en"); !strings.Contains(got, "\nCombined: "+q.SearchLabel()) || strings.Contains(got, "{") {
		t.Error("operation summary", got)
	}
	q.Text = q.Text[:len(q.Text)-1]
	state, _ = json.Marshal(operationState{Page: &savedPage{Title: "x", Kind: page.kind, Query: q}})
	if got := operationSummary(state, "en"); !strings.Contains(got, "\nCombined: …") {
		t.Error("summary of a condition cut short", got)
	}

	p.searchRecords.open = true
	for name, view := range map[string]func(*ui.Context){
		"code search": func(c *ui.Context) { a.matchesView(c, a.current(), p) },
		"history":     func(c *ui.Context) { a.historyView(c, a.current(), historyPageWithRecords(a)) },
	} {
		tt := ui.NewTester(view, 900, 450)
		tt.SetLocale("en")
		for _, want := range []string{"Run search: 作者：Ada AND 提交信息：fix", "Combined · 作者：Ada AND 提交信息：fix"} {
			if _, ok := tt.Find(want); !ok {
				t.Error(name, "does not show", want)
			}
		}
	}
}

func historyPageWithRecords(a *App) *page {
	for _, p := range a.current().pages.All() {
		if p.kind == "history" {
			p.searchRecords.open = true
			return p
		}
	}
	return nil
}
