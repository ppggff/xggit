package historyread

import (
	"testing"

	"xggit/internal/gitread"
)

func TestDraftEditsReturnNewValues(t *testing.T) {
	filter := gitread.HistoryFilter{Path: "src"}
	live := NewDraft()
	edited := live.WithText("a").WithKind("作者").WithRegexp(true).WithFilter(filter)
	if live != NewDraft() || edited != RestoreDraft("a", "作者", true, "", filter) {
		t.Fatal(live, edited)
	}
	term := edited.EditTerm("1", gitread.HistoryTerm{Text: "b", Kind: "提交信息"})
	if term != RestoreDraft("b", "提交信息", false, "1", filter) || term.StopTermEdit() != RestoreDraft("b", "提交信息", false, "", filter) {
		t.Fatal(term)
	}
	if got := term.Show(gitread.Query{Text: "c", Kind: "提交", Regexp: true}); got != RestoreDraft("c", "提交", true, "", filter) {
		t.Fatal("showing a query kept the edited condition or lost other fields", got)
	}
}

func TestDraftFollowsTheAppliedSearch(t *testing.T) {
	none := gitread.HistoryFilter{Path: "src"}
	old := gitread.Query{Text: "old", Kind: "作者"}
	expression := gitread.Query{Kind: gitread.ExpressionKind, Text: gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "提交", Text: "a"}, {Kind: "作者", Text: "b"}})}
	removed := gitread.Query{Kind: "作者"}
	shown := RestoreDraft("old", "作者", false, "", none)
	for name, tc := range map[string]struct {
		draft, started Draft
		before, after  gitread.Query
		want           Draft
	}{
		"removed":                {shown, shown, old, removed, shown.WithText("")},
		"typed later":            {shown.WithText("new"), shown, old, removed, shown.WithText("new")},
		"typed the same again":   {shown, shown.WithText(""), old, removed, shown},
		"other text":             {shown.WithText("new"), shown.WithText("new"), old, removed, shown.WithText("new")},
		"regexp differs":         {shown.WithRegexp(true), shown.WithRegexp(true), old, removed, shown.WithRegexp(true)},
		"other conditions":       {shown.EditTerm("0", gitread.HistoryTerm{Text: "x"}), shown, old, gitread.Query{Text: "old", Kind: "作者", Path: "p"}, shown.EditTerm("0", gitread.HistoryTerm{Text: "x"})},
		"no search":              {shown, shown, gitread.Query{}, removed, shown},
		"edited condition":       {RestoreDraft("b", "作者", false, "1", none), RestoreDraft("b", "作者", false, "1", none), expression, old, RestoreDraft("b", "作者", false, "", none)},
		"edited kind only":       {RestoreDraft("old", "作者", false, "0", none), RestoreDraft("old", "作者", false, "0", none), old, gitread.Query{Text: "old", Kind: "提交"}, shown},
		"removed with condition": {RestoreDraft("b", "作者", false, "1", none), RestoreDraft("b", "作者", false, "1", none), expression, removed, RestoreDraft("", "作者", false, "", none)},
		"removed after typing":   {RestoreDraft("c", "作者", false, "1", none), RestoreDraft("c", "作者", false, "1", none), expression, removed, RestoreDraft("c", "作者", false, "", none)},
		"stale condition":        {RestoreDraft("b", "作者", false, "7", none), RestoreDraft("b", "作者", false, "7", none), expression, removed, RestoreDraft("b", "作者", false, "", none)},
	} {
		if got := tc.draft.Follow(tc.started, tc.before, tc.after); got != tc.want {
			t.Error(name, got, tc.want)
		}
	}
}

func TestDraftRestoreKeepsUnsubmittedText(t *testing.T) {
	none := gitread.HistoryFilter{Path: "src"}
	applied, target := gitread.Query{Text: "old", Kind: "作者"}, gitread.Query{Text: "back", Kind: "提交", Regexp: true}
	expression := gitread.Query{Kind: gitread.ExpressionKind, Text: gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "提交", Text: "a"}, {Kind: "作者", Text: "b"}})}
	restored := RestoreDraft("back", "提交", true, "", none)
	for name, tc := range map[string]struct {
		draft  Draft
		before gitread.Query
		want   Draft
	}{
		"shows the applied search": {RestoreDraft("old", "作者", false, "", none), applied, restored},
		"empty":                    {RestoreDraft("", "文件路径", false, "", none), applied, restored},
		"typed":                    {RestoreDraft("new", "作者", false, "", none), applied, RestoreDraft("new", "作者", false, "", none)},
		"other kind":               {RestoreDraft("old", "提交", false, "", none), applied, RestoreDraft("old", "提交", false, "", none)},
		"typed without a search":   {RestoreDraft("new", "文件路径", true, "", none), gitread.Query{Kind: "提交"}, RestoreDraft("new", "文件路径", true, "", none)},
		"typed over an expression": {RestoreDraft("new", "提交", false, "", none), expression, RestoreDraft("new", "提交", false, "", none)},
		"untouched condition":      {RestoreDraft("b", "作者", false, "1", none), expression, restored},
		"edited condition":         {RestoreDraft("c", "作者", false, "1", none), expression, RestoreDraft("c", "作者", false, "", none)},
	} {
		if got := tc.draft.Restore(tc.before, target); got != tc.want {
			t.Error(name, got, tc.want)
		}
		if got := tc.draft.Restore(tc.before, tc.before); got != tc.draft {
			t.Error(name, "changed although the search did not", got)
		}
	}
}
