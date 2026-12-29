package history

import (
	"errors"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func TestHistorySearchGroupsAndLocateSummaryShareOriginalTerms(t *testing.T) {
	terms := []gitread.HistoryTerm{{Kind: "提交", Text: "first", Open: "!", Regexp: true, Exclude: true}, {Kind: "作者", Text: "second", Or: true, Close: 1}, {Kind: "提交信息", Text: "third"}}
	wire := gitread.EncodeTerms(terms)
	s := linear().WithQuery(gitread.Query{Kind: gitread.ExpressionKind, Text: wire}).WithDraft(historyread.NewDraft().WithKind(gitread.ExpressionKind)).WithTermSelection(Terms{Scope: "filter", key: wire, Anchor: 1, End: 0, Pair: "0:1"}).WithConditionsHidden(true)
	c, seen := toolbarProbe()
	v := historyview.Values{Query: historyview.Field{Value: "expression"}}
	c.Conditions(&v, s, pagekind.History, "", nil)
	c.SearchBar(s, &v, LocateView{}, 0, FilterStatus{}, nil)
	if len(v.Conditions) != 3 || !v.Conditions[0].Highlighted || !v.Conditions[1].Highlighted || v.Conditions[2].Highlighted || !v.Conditions[1].Join.Selected || v.Conditions[2].Join.Selected || len(v.Conditions[0].OpenGroups) != 1 || v.Conditions[0].OpenGroups[0].Label != "NOT (" || len(v.Conditions[1].CloseGroups) != 1 {
		t.Fatal(v.Conditions)
	}
	if seen[v.LastTerm.Key].Target != "term:2" || v.Query.Value != "" || v.Kind != "commit" || v.Query.Placeholder != "继续添加条件…" || v.HideConditions.Key == "" || !*seen[v.HideConditions.Key].Visible {
		t.Fatal(v.LastTerm, v.Query, v.HideConditions)
	}
	summary := s.SearchSummary(FilterStatus{Editable: true}, Enrichment{}, true, nil)
	if !summary.Paused || !summary.CanEdit || summary.Selection != "0:1" || summary.SelectionMode != "filter" || summary.Pair != "0:1" || summary.Incomplete {
		t.Fatal(summary)
	}
	s = s.WithFind(workspacesnapshot.AppListFind{Enabled: true, Pinned: wire}).WithTermSelection(Terms{Scope: "locate", key: wire, Anchor: 2, End: 1})
	locate := LocateView{LocateCriteria: &LocateCriteria{terms: terms, draftErr: errors.New("unfinished")}, LocateStatus: LocateStatus{Status: "canceled", Action: "retry", Failure: "read error"}}
	v = historyview.Values{LocateMode: true, FindStatus: "old"}
	c.SearchBar(s, &v, locate, 0, FilterStatus{}, nil)
	if len(v.Conditions) != 3 || v.Conditions[0].Prefix != "定位" || seen[v.LastTerm.Key].Mode != "edit" || !v.Pin.Disabled || v.SyntaxHint != "unfinished" || v.Progress != "已取消" || v.FindStatus != "" || !strings.Contains(v.ProgressAction.Tooltip, "read error") || len(v.More) != 1 || !v.More[0].Disabled {
		t.Fatal(v.Progress, v.FindStatus, v.SyntaxHint, v.LastTerm, v.More)
	}
	summary = s.SearchSummary(FilterStatus{}, Enrichment{}, false, func() LocateView { return locate })
	if !summary.Incomplete || !summary.Stopped || summary.SyntaxHint != "unfinished" || summary.LocateStatus != "canceled" || summary.Selection != "1:2" || summary.SelectionMode != "locate" {
		t.Fatal(summary)
	}
	summary.Locate[0].Text = "another"
	if locate.terms[0].Text != "first" {
		t.Fatal("shared search terms")
	}
	locate.LocateCriteria = &LocateCriteria{}
	locate.LocateStatus = LocateStatus{Status: "running", Action: "cancel"}
	v = historyview.Values{LocateMode: true, FindStatus: "stale"}
	c.SearchBar(s, &v, locate, 0, FilterStatus{}, nil)
	if v.Progress != "搜索中…" || seen[v.ProgressAction.Key].Mode != "cancel" || v.FindStatus != "" {
		t.Fatal(v.Progress, v.FindStatus)
	}
}

func TestHistorySearchDraftSubmissionRetryAndFilterStatus(t *testing.T) {
	c, seen := toolbarProbe()
	s := linear().WithQuery(gitread.Query{Kind: "提交", Text: "old"}).WithDraft(historyread.NewDraft().WithText("old"))
	v := historyview.Values{Kind: "commit", Query: historyview.Field{Value: "old"}}
	c.SearchBar(s, &v, LocateView{}, 0, FilterStatus{Action: "cancel"}, func() MenuInput { return MenuInput{Job: "job", Generation: "5"} })
	if seen[v.Search.Key].Mode != "" || seen[v.ProgressAction.Key].Generation != "5" || v.Progress != "筛选中…" {
		t.Fatal("legacy query or cancel binding lost")
	}
	s = s.WithDraft(s.Draft().EditTerm("2", gitread.HistoryTerm{Kind: "提交", Text: "old"}))
	for _, status := range []string{"canceled", "failed"} {
		filter := FilterStatus{Action: "retry", Failure: &QueryFailure{Error: "failure"}, Inline: true, Status: status}
		v = historyview.Values{Kind: "path"}
		c.SearchBar(s, &v, LocateView{}, 0, filter, nil)
		if seen[v.Search.Key].Mode != "replace" || seen[v.Search.Key].Target != "2" || v.ProgressAction.Disabled || v.ShowRegexp || v.Query.Placeholder != "文件路径" {
			t.Fatal(v.Search, v.Query)
		}
		summary := s.SearchSummary(filter, Enrichment{}, false, nil)
		if !summary.Incomplete || summary.Edit != "2" || (status == "canceled") != summary.Stopped || (status == "failed") != (summary.Failure == "failure") {
			t.Fatal(summary)
		}
	}
	s = linear().WithDraft(historyread.NewDraft().WithText("(/all test"))
	v = historyview.Values{Kind: "commit", Query: historyview.Field{Value: s.Draft().Text()}}
	c.SearchBar(s, &v, LocateView{}, 0, FilterStatus{}, nil)
	if !v.Expression || !v.Search.Disabled || v.SyntaxHint == "" || s.SearchSummary(FilterStatus{}, Enrichment{}, false, nil).SyntaxHint != v.SyntaxHint {
		t.Fatal(v.SyntaxHint, v.Search)
	}
	v = historyview.Values{Kind: "date"}
	c.SearchBar(s, &v, LocateView{}, 0, FilterStatus{}, nil)
	if !strings.Contains(v.Query.Placeholder, "..") || v.ShowRegexp {
		t.Fatal(v.Query)
	}
	v = historyview.Values{LocalSearch: true}
	c.SearchBar(s, &v, LocateView{}, 0, FilterStatus{}, nil)
	if len(v.Kinds) != 0 || v.Search.Key != "" {
		t.Fatal("comparison input rebound")
	}
}
