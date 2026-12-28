package history

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

func TestConditionCopyUsesTheAppliedNamesAndSeparateExpressions(t *testing.T) {
	s := State{}
	if _, err := ConditionText(s, "expression", nil); err == nil {
		t.Fatal("empty expression")
	}
	s = s.WithQuery(gitread.Query{Kind: "作者", Text: "author-text"}).WithFind(workspacesnapshot.AppListFind{Kind: "message", Query: "locate-text"})
	for target, want := range map[string]string{"expression": "author-text", "locate-expression": "locate-text"} {
		if got, err := ConditionText(s, target, nil); err != nil || !strings.Contains(got, want) {
			t.Fatal(target, got, err)
		}
	}
	current := func() []Condition {
		return []Condition{{Key: "include:refs/heads/a", Label: "included"}, {Key: "text", Label: "visible"}, {Key: "empty"}}
	}
	for key, want := range map[string]string{"include:refs/heads/a": "refs/heads/a", "text": "visible", "missing": "", "empty": ""} {
		got, err := ConditionText(s, key, current)
		if got != want || (err != nil) != (want == "") {
			t.Fatal(key, got, err)
		}
	}
}
