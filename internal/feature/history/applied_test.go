package history

import (
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func TestAppliedConditionsDescribeAndRemoveTheSameTargets(t *testing.T) {
	text := func(key string) string { return key }
	q := gitread.Query{Text: "fix", Kind: "提交信息", Regexp: true, Path: "file", Since: "yesterday", Until: "today", Filters: []gitread.HistoryFilter{{Path: "other"}}}
	s := State{}.WithReferenceMode("selected").WithIncluded(map[string]bool{"refs/heads/b": true, "refs/heads/a": true}).WithHidden(map[string]bool{"refs/tags/y": true, "refs/tags/x": true}).WithQuery(q)
	items := s.AppliedConditions(false, text)
	if len(items) != 9 || items[0].Reference() != "refs/heads/a" || items[1].Reference() != "refs/heads/b" || items[2].Reference() != "refs/tags/x" || items[3].Reference() != "refs/tags/y" || items[4].Reference() != "" || !strings.HasPrefix(items[8].Key, "filter:") {
		t.Fatal(items)
	}
	if got := SummarizeConditions(items, text); got != "引用：a、b · 隐藏：x、y · 正则 · 提交信息：fix · 路径：file · 起始：yesterday · 结束：today · 路径：other" {
		t.Error(got)
	}
	if items[0].Label != "显示：a" || items[3].Label != "隐藏：y" || items[7].Key != "until" {
		t.Error(items)
	}
	if len(s.AppliedConditions(true, text)) != 4 || len(s.WithReferenceMode("fixed").AppliedConditions(false, text)) != 5 || !s.WithReferenceMode("all").DynamicReferences(false) || len((State{}).AppliedConditions(false, text)) != 0 {
		t.Error("scope")
	}
	left := WithoutConditions(q, false, "text", "since", "until", items[8].Key)
	if left.Path != "file" || left.Text+left.Since+left.Until != "" || left.Filters != nil || !s.QueryMatches(q) {
		t.Error(left, s.Query())
	}
	if cleared := WithoutConditions(q, true, "all"); cleared.Path != "file" || cleared.Text+cleared.Since+cleared.Until != "" || cleared.Filters != nil {
		t.Error(cleared)
	}
	if cleared := WithoutConditions(q, false, "all"); cleared.Path != "" {
		t.Error(cleared)
	}
	partial := WithoutConditions(q, true, "path", "filter:bad", "include:ref", strings.TrimPrefix(items[8].Key, "filter:"))
	if partial.Path != "" || partial.Text != "fix" || !slices.Equal(partial.Filters, q.Filters) {
		t.Fatal(partial)
	}
	partial.Filters[0].Path = "elsewhere"
	if q.Filters[0].Path != "other" {
		t.Error("borrowed filter")
	}
	plain := State{}.WithQuery(gitread.Query{Kind: "提交信息", Text: "fix"}).AppliedConditions(false, text)
	if got := SummarizeConditions(plain, text); got != "提交信息：fix" {
		t.Error(got)
	}
	if SummarizeConditions(nil, text) != "" {
		t.Fatal("empty summary")
	}
}
