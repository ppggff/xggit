package searchterm

import (
	"reflect"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

func terms(t *testing.T, text string) []gitread.HistoryTerm {
	t.Helper()
	ts, err := Parse(text, nil)
	if err != nil {
		t.Fatal(text, err)
	}
	return ts
}

func TestKindsHaveOneIDEach(t *testing.T) {
	for _, id := range []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"} {
		if kind := Kind(id); kind == "" || KindID(kind) != id {
			t.Error(id, kind)
		}
	}
	if Kind("other") != "" || KindID("other") != "commit" {
		t.Error("an unknown kind is not the default one")
	}
	for kind, alias := range map[string]string{"提交": "all", "代码变更": "change", "分支或标签": "ref", "作者": "author", "提交 ID": "hash"} {
		if Alias(kind) != alias || expressionField(alias) != kind {
			t.Error(kind, Alias(kind))
		}
	}
}

func TestOnlyExplicitSyntaxIsAnExpression(t *testing.T) {
	for _, text := range []string{"/message x", "/AND x", "/( x", "NOT x", "(/message x", "a AND b", "a OR b", " /expr a"} {
		if !IsExpression("", text, false) || !IsExpression("commit", text, false) {
			t.Error("not read as an expression:", text)
		}
		if IsExpression("message", text, false) || IsExpression("commit", text, true) {
			t.Error("another kind or a regular expression was read as an expression:", text)
		}
	}
	for _, text := range []string{"", "plain words", "(a) b", "/usr/bin", "and or not", "a and b"} {
		if IsExpression("", text, false) {
			t.Error("read as an expression:", text)
		}
	}
}

func TestExpressionsReadBack(t *testing.T) {
	for text, want := range map[string]string{
		"a b":                                     `/all "a b"`,
		`/expr /author "x \"y\"" /or b`:           `/author "x \"y\"" OR /all "b"`,
		"/message a /and /not /( b /or c /)":      `/message "a" AND NOT (/all "b" OR /all "c")`,
		"NOT /regex /message ^a":                  `NOT /regex /message "^a"`,
		"((/message a OR b) AND NOT c) OR /ref d": `((/message "a" OR /all "b") AND NOT /all "c") OR /ref "d"`,
	} {
		ts := terms(t, text)
		if got := Format(ts); got != want {
			t.Errorf("%s\n%s\n%s", text, got, want)
		}
		if back := terms(t, want); !reflect.DeepEqual(back, ts) {
			t.Errorf("%s reads back as %+v", want, back)
		}
	}
	for text, want := range map[string]string{"": "请继续输入条件", "AND a": "连接词前缺少条件", "a AND": "请继续输入条件", "a /expr b": "表达式标记应位于开头", "/author NOT a": "搜索类型后缺少内容", "/author /message a": "搜索类型后缺少内容", "/author ( a )": "搜索类型后缺少内容", "a )": "多余的右括号", `/author "a`: "请补全引号", "( )": "右括号前缺少条件"} {
		if _, err := Parse(text, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestParseAddsToTheConditionsThatAreThere(t *testing.T) {
	base := terms(t, "a OR b")
	got, err := Parse("/message c", base)
	if err != nil || Format(got) != `(/all "a" OR /all "b") AND /message "c"` {
		t.Error(Format(got), err)
	}
	if Format(base) != `/all "a" OR /all "b"` {
		t.Error("the conditions it was given changed", Format(base))
	}
	if got, err = Parse("OR c", base); err != nil || Format(got) != `/all "a" OR /all "b" OR /all "c"` {
		t.Error("the first word joins it to what is there", Format(got), err)
	}
	if got, err = Parse("OR c", nil); err == nil {
		t.Error("there is nothing to join", Format(got))
	}
	if got, err = Parse("/expr c", base); err != nil || Format(got) != `/all "c"` {
		t.Error("/expr starts over", Format(got), err)
	}
}

func TestChangeEditsOneConditionOrGroup(t *testing.T) {
	const text = "NOT (a OR b) AND c"
	term := gitread.HistoryTerm{Kind: "作者", Text: "d"}
	for _, c := range []struct {
		mode, target, join string
		term               gitread.HistoryTerm
		want               string
	}{
		{"append", "", "", term, `NOT (/all "a" OR /all "b") AND /all "c" AND /author "d"`},
		{"pin", "", "", term, `NOT (/all "a" OR /all "b") AND /all "c" AND /author "d"`},
		{"append", "", "", gitread.HistoryTerm{Text: " "}, "请输入搜索内容"},
		{"replace", "1", "", term, `NOT (/all "a" OR /author "d") AND /all "c"`},
		{"remove", "0", "", term, `NOT (/all "b") AND /all "c"`},
		{"remove", "2", "", term, `NOT (/all "a" OR /all "b")`},
		{"exclude", "2", "", term, `NOT (/all "a" OR /all "b") AND NOT /all "c"`},
		{"join", "2", "", term, `NOT (/all "a" OR /all "b") OR /all "c"`},
		{"join", "1", "and", term, `NOT (/all "a" AND /all "b") AND /all "c"`},
		{"join", "1", "or", term, `NOT (/all "a" OR /all "b") AND /all "c"`},
		{"join", "0", "or", term, "首条件没有连接符"},
		{"remove", "3", "", term, "搜索条件已变化"},
		{"remove", "x", "", term, "搜索条件已变化"},
		{"other", "0", "", term, "未知条件操作"},
		{"group", "1:2", "", term, "不能跨越半个分组"},
		{"group", "0:2", "", term, `(NOT (/all "a" OR /all "b") AND /all "c")`},
		{"ungroup", "0:1:0", "", term, `/all "a" OR /all "b" AND /all "c"`},
		{"negate-group", "0:1:0", "", term, `(/all "a" OR /all "b") AND /all "c"`},
		{"remove-group", "0:1:0", "", term, `/all "c"`},
		{"ungroup", "0:2:0", "", term, "分组已变化"},
	} {
		got, err := Change(terms(t, text), c.mode, c.target, c.join, c.term)
		if err != nil {
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s %s: %v", c.mode, c.target, err)
			}
		} else if Format(got) != c.want {
			t.Errorf("%s %s: %s", c.mode, c.target, Format(got))
		}
	}
}

func TestGroupsTellNestedOnesApart(t *testing.T) {
	got := Groups(terms(t, "(NOT (a OR b)) AND c"))
	want := []Group{{First: 0, Last: 1, Depth: 1}, {First: 0, Last: 1, Depth: 2, Negative: true, slot: 1}}
	if !reflect.DeepEqual(got, want) || got[0].Target() == got[1].Target() {
		t.Errorf("%+v", got)
	}
}

func TestInsertEditsTheDraftOnly(t *testing.T) {
	for _, c := range []struct {
		kind, text string
		regexp     bool
		action     string
		want       string
	}{
		{"", "a b", false, "and", `/all "a b" /and `},
		{"author", "a", true, "or", `/regex /author "a" /or `},
		{"", "/author a ", false, ")", "/author a /) "},
		{"", "", false, "(", "/( "},
		{"message", "a", false, "expr", "/expr a"},
		{"", " ", false, "author", "/author "},
	} {
		if got := Insert(c.kind, c.text, c.regexp, c.action); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestFindBarKeepsTheConditionItEdits(t *testing.T) {
	for _, c := range []struct{ editing, target, want string }{{"3", "1", "2"}, {"3", "0:1:0", "1"}, {"0", "1", "0"}, {"1", "1", ""}, {"", "1", ""}} {
		removed := 1
		if strings.Contains(c.target, ":") {
			removed = 2
		}
		find := workspacesnapshot.AppListFind{Editing: c.editing, Query: "q", Kind: "author", Regexp: true}
		MoveEditing(&find, c.target, removed)
		if find.Editing != c.want || (find.Query == "") != (c.editing != "" && c.want == "") {
			t.Errorf("%+v: %+v", c, find)
		}
	}
}

func TestResolveFallsBackToTheLastUsableConditions(t *testing.T) {
	pinned := gitread.EncodeTerms(terms(t, "a AND b"))
	find := workspacesnapshot.AppListFind{Pinned: pinned, Query: "c", Kind: "author"}
	if got, err := Resolve(find); err != nil || Format(got) != `/all "a" AND /all "b" AND /author "c"` {
		t.Error(Format(got), err)
	}
	find.Editing = "1"
	if got, err := Resolve(find); err != nil || Format(got) != `/all "a" AND /author "c"` {
		t.Error("the edited condition is replaced", Format(got), err)
	}
	find = workspacesnapshot.AppListFind{Pinned: pinned, Query: "x AND OR"}
	if got, err := Resolve(find); err == nil || Format(got) != `/all "a" AND /all "b"` {
		t.Error(Format(got), err)
	}
	find.PreviousTerms = gitread.EncodeTerms(terms(t, "x"))
	if got, err := Resolve(find); err == nil || Format(got) != `/all "x"` || !reflect.DeepEqual(Of(find), got) {
		t.Error(Format(got), err)
	}
}

func TestHighlightsMarkOnlyWhatIsAskedFor(t *testing.T) {
	marks := Highlights(terms(t, "/message a.b AND NOT /author x AND NOT (/committer y AND NOT /hash f) AND /date 2020"))
	for field, want := range map[string]bool{"subject": true, "author": false, "committer": false, "hash": true, "date": true, "ref": false} {
		if (marks[field] != nil) != want {
			t.Error(field, marks[field])
		}
	}
	if m := marks["subject"]; m == nil || m.MatchString("axb") || !m.MatchString("A.B") {
		t.Error("plain text is literal and ignores case")
	}
	if m := Highlights(terms(t, "a OR /ref b"))["ref"]; m == nil || !m.MatchString("a") || !m.MatchString("b") {
		t.Error("two conditions on one field", m)
	}
	if Matcher("", false) != nil || Matcher("[", true) != nil {
		t.Error("nothing to mark")
	}
	if m := Matcher("a|ab", true); m == nil || m.FindString("xAB") != "AB" {
		t.Error("an ERE takes the longest match and ignores case")
	}
}

func TestChangeKeepsTheOtherGroupsWhole(t *testing.T) {
	for _, c := range []struct{ text, mode, target, want string }{
		{"(a OR (b AND c)) AND d", "remove", "0", `((/all "b" AND /all "c")) AND /all "d"`},
		{"(a OR (b AND c)) AND d", "remove", "1", `(/all "a" OR (/all "c")) AND /all "d"`},
		{"(a OR (b AND c)) AND d", "remove", "2", `(/all "a" OR (/all "b")) AND /all "d"`},
		{"(a OR (b AND c)) AND d", "remove-group", "1:2:0", `(/all "a") AND /all "d"`},
		{"(a OR (b AND c)) AND d", "remove-group", "0:2:0", `/all "d"`},
		{"a AND (b OR c OR d) AND e", "remove", "1", `/all "a" AND (/all "c" OR /all "d") AND /all "e"`},
		{"a AND (b OR c OR d) AND e", "remove", "2", `/all "a" AND (/all "b" OR /all "d") AND /all "e"`},
		{"a AND (b OR c OR d) AND e", "remove", "0", `(/all "b" OR /all "c" OR /all "d") AND /all "e"`},
		{"a AND b OR (c OR d)", "remove", "1", `/all "a" OR (/all "c" OR /all "d")`},
		{"a OR b", "remove", "0", `/all "b"`},
		{"(a AND b) OR (c AND d) AND e", "remove-group", "0:1:0", `(/all "c" AND /all "d") AND /all "e"`},
		{"NOT (a OR b OR c) AND d", "group", "0:1", `NOT ((/all "a" OR /all "b") OR /all "c") AND /all "d"`},
		{"NOT (a OR b OR c) AND d", "group", "2:1", `NOT (/all "a" OR (/all "b" OR /all "c")) AND /all "d"`},
		{"NOT (a OR b OR c) AND d", "group", "1", `NOT (/all "a" OR (/all "b") OR /all "c") AND /all "d"`},
		{"NOT (a OR b OR c) AND d", "group", "0:2", `(NOT (/all "a" OR /all "b" OR /all "c")) AND /all "d"`},
		{"(a OR b) AND (c OR d)", "group", "2:3", `(/all "a" OR /all "b") AND ((/all "c" OR /all "d"))`},
		{"(a OR b) AND (c OR d)", "group", "0:3", `((/all "a" OR /all "b") AND (/all "c" OR /all "d"))`},
		{"(a OR b) AND (c OR d)", "group", "1:3", "不能跨越半个分组"},
		{"(a OR b) AND (c OR d)", "group", "0:2", "不能跨越半个分组"},
		{"a OR b", "group", "0:2", "搜索条件已变化"},
	} {
		got, err := Change(terms(t, c.text), c.mode, c.target, "", gitread.HistoryTerm{})
		if err != nil {
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %s %s: %v", c.text, c.mode, c.target, err)
			}
		} else if Format(got) != c.want {
			t.Errorf("%s: %s %s: %s", c.text, c.mode, c.target, Format(got))
		}
	}
}

func TestSavedConditionsWithTooManyClosingMarksAreRead(t *testing.T) {
	ts := []gitread.HistoryTerm{{Kind: "作者", Text: "a", Close: 2}, {Kind: "提交者", Text: "b"}}
	if got := Groups(ts); len(got) != 0 {
		t.Error(got)
	}
	if marks := Highlights(ts); marks["author"] == nil || marks["committer"] == nil {
		t.Error(marks)
	}
}

func TestUnfinishedExpressionsAreRefused(t *testing.T) {
	base := terms(t, "x")
	for text, want := range map[string]string{"a NOT NOT": "请继续输入条件", "a (": "请继续输入条件", "( /expr a": "表达式标记应位于开头", "a ( AND b": "连接词前缺少条件", "a ( )": "右括号前缺少条件", ")": "右括号前缺少条件"} {
		for _, before := range [][]gitread.HistoryTerm{nil, base} {
			if got, err := Parse(text, before); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%q after %q: %q %v", text, Format(before), Format(got), err)
			}
		}
	}
	if IsExpression("", "/", false) {
		t.Error("a slash alone is text")
	}
}

func TestDraftWithoutAKindSearchesCommits(t *testing.T) {
	got, err := Resolve(workspacesnapshot.AppListFind{Query: "c"})
	if err != nil || len(got) != 1 || got[0].Kind != "提交" {
		t.Error(got, err)
	}
	find := workspacesnapshot.AppListFind{Editing: "2", Query: "q"}
	if MoveEditing(&find, "1", 1); find.Editing != "1" || find.Query != "q" {
		t.Error("the condition after the removed one", find)
	}
	find = workspacesnapshot.AppListFind{Editing: "1", Query: "q", Regexp: true}
	if MoveEditing(&find, "1", 1); find != (workspacesnapshot.AppListFind{}) {
		t.Error("the removed one", find)
	}
}

func TestHighlightsFollowNestedGroups(t *testing.T) {
	marks := Highlights(terms(t, "NOT (a AND NOT (/author b AND /committer c)) AND /ref d"))
	for field, want := range map[string]bool{"subject": false, "author": true, "committer": true, "ref": true} {
		if (marks[field] != nil) != want {
			t.Error(field, marks[field])
		}
	}
}
