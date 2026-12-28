package app

import (
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/feature/navigator"

	"xggit/internal/feature/operations"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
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
	record.FileHistory, record.Query.Path = true, "a.go"
	if got := a.pageTitle(prepareRecordedSearch(p.repo, record)); got != "Combined · "+q.SearchLabel() {
		t.Error("file history title", got)
	}
	visit := navVisit{TargetVersion: 1, PageTarget: &navPageTarget{Query: &q}}
	if got := navigator.Detail(visit); got != q.SearchLabel() {
		t.Error("recent page", got)
	}
	draft := p.timeline.Draft()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().Show(q))
	if form := a.commandFormDefaults("history.search"); form["query"] != "" || form["regexp"] != "false" {
		t.Error("command form starts with", form["query"], form["regexp"])
	}
	p.timeline = p.timeline.WithDraft(draft)

	state, _ := json.Marshal(operations.Snapshot[savedPage]{Page: &savedPage{Title: page.Title(), Kind: page.Kind(), Query: q}})
	if got := operations.Describe(state, wordsIn("en")); !strings.Contains(got, "\nCombined: "+q.SearchLabel()) || strings.Contains(got, "{") {
		t.Error("operation summary", got)
	} else if strings.Contains(got, "组合") {
		t.Error("untranslated title", got)
	}
	q.Text = q.Text[:len(q.Text)-1]
	state, _ = json.Marshal(operations.Snapshot[savedPage]{Page: &savedPage{Title: "x", Kind: page.Kind(), Query: q}})
	if got := operations.Describe(state, wordsIn("en")); !strings.Contains(got, "\nCombined: …") {
		t.Error("summary of a condition cut short", got)
	}
	if got := navigator.Detail(visit); got != "…" {
		t.Error("recent page cut short", got)
	}

	p.searchPanel = p.searchPanel.Showing(true)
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
		if p.Kind() == "history" {
			p.searchPanel = p.searchPanel.Showing(true)
			return p
		}
	}
	return nil
}
