package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/pagekind"
)

func plain(key string) string { return key }

func TestRecordsAreNamedForTheUser(t *testing.T) {
	english := func(key string) string { return "[" + key + "]" }
	if Kind("search", english) == "search" || Status("partial", english) == "partial" || Outcome("canceled", english) == "canceled" {
		t.Error("known names are not translated", Kind("search", english), Status("partial", english), Outcome("canceled", english))
	}
	expect(t, "unknown kind", Kind("no-such-kind", plain), named(kinds, "no-such-kind", plain))
	expect(t, "task", TaskKey(operation.Task{Run: "older", ID: 7}), "older/7")
}

func TestTargetOfARecord(t *testing.T) {
	page := func(commit, title string) json.RawMessage {
		raw, _ := json.Marshal(Snapshot[any]{Page: new(any(map[string]string{"Commit": commit, "Title": title}))})
		return raw
	}
	star := func(args string) *operation.CommandInfo {
		return &operation.CommandInfo{ID: "favorite.set", Arguments: json.RawMessage(args)}
	}
	for _, tc := range []struct {
		name string
		r    operation.Record
		want string
	}{
		{"its own", operation.Record{Target: "main", After: page("abc", "t")}, "main"},
		{"commit", operation.Record{After: page("abc", "t")}, "abc"},
		{"page", operation.Record{After: page("", "History")}, "History"},
		{"nothing", operation.Record{}, ""},
		{"no page", operation.Record{After: json.RawMessage(`{}`)}, ""},
		{"unreadable", operation.Record{After: json.RawMessage(`{`)}, ""},
		{"named favorite", operation.Record{Target: "x", Command: star(`{"name":"Fix","target":"abc"}`)}, "Fix"},
		{"favorite file", operation.Record{Target: "x", Command: star(`{"target":"abc","path":"a.go"}`)}, "abc a.go"},
		{"favorite without a name", operation.Record{Target: "x", Command: star(`{}`)}, "x"},
	} {
		expect(t, tc.name, target(tc.r), tc.want)
	}
}

func TestSnapshotIsDescribedLineByLine(t *testing.T) {
	expect(t, "none", Describe(nil, plain), "没有状态快照")
	expect(t, "unreadable", Describe(json.RawMessage(`{`), plain), "状态快照不可读")
	old, new := strings.Repeat("a", 40), strings.Repeat("b", 40)
	v := Snapshot[page]{Worktree: "/work", RepositoryOpen: true, Included: []string{"main", "dev"}, Hidden: []string{"old"}, Page: &page{
		Title: "Two commits", Kind: pagekind.Compare, Commit: new, Comparison: gitread.Comparison{Old: old, New: new}, CurrentPath: "a.go",
		Query: gitread.Query{Text: "fix", Kind: "message"},
	}}
	describe := func() []string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(Describe(raw, plain), "\n")
	}
	name := pagekind.Compare.Traits().Name
	expectList(t, "comparison", describe(), []string{"/work", name + " · " + pagekind.Compare.Title("Two commits", plain), gitread.Short(old) + " → " + gitread.Short(new), "a.go", gitread.SearchKindLabel("message") + ": fix", "显示引用：main, dev", "隐藏引用：old", "此状态仅保存了部分参数"})
	v.Page.Comparison.Old = ""
	expect(t, "one side", describe()[2], gitread.Short(new))
	v = Snapshot[page]{Hidden: []string{"a", "b"}, Complete: true}
	expectList(t, "references", describe(), []string{"隐藏引用：a, b"})
	v = Snapshot[page]{Worktree: "/work", Complete: true, Page: &page{Title: "One", Kind: pagekind.Working, Commit: new}}
	expectList(t, "closed", describe(), []string{"仓库已关闭", "/work", pagekind.Working.Traits().Name + " · " + pagekind.Working.Title("One", plain), gitread.Short(new)})
}

func favoriteEffect(before, after bool) operation.Receipt {
	state := func(present bool) json.RawMessage {
		raw, _ := json.Marshal(map[string]any{"favorite": map[string]bool{"present": present}})
		return raw
	}
	return operation.Receipt{Effects: []operation.Effect{{Kind: "favorite.applied", Before: state(before), After: state(after)}}}
}

// What a command did to a favorite comes from its receipts: the first effect
// says how it was, the last one how it is.
func TestFavoriteIsDescribedByItsReceipts(t *testing.T) {
	r := operation.Record{Command: &operation.CommandInfo{ID: "favorite.set"}, Receipts: &operation.ReceiptHistory{Items: []operation.Receipt{
		{Effects: []operation.Effect{{Kind: "other", Before: json.RawMessage(`{}`), After: json.RawMessage(`{}`)}}},
		favoriteEffect(true, false), favoriteEffect(false, true),
		{Effects: []operation.Effect{{Kind: "favorite.applied", Before: json.RawMessage(`{}`), After: json.RawMessage(`{}`)}, {Kind: "favorite.applied", Before: json.RawMessage(`[`), After: json.RawMessage(`[`)}}},
	}}}
	expect(t, "before", Before(r, plain), "已收藏")
	expect(t, "after", After(r, plain), "已收藏")
	r.Receipts = nil
	expect(t, "without receipts", After(r, plain), "没有状态快照")
	r.Receipts = &operation.ReceiptHistory{}
	expect(t, "without effects", After(r, plain), "没有状态快照")
}

func TestOlderFavoriteIsDescribedByItsSnapshot(t *testing.T) {
	record := func(v Snapshot[page]) operation.Record {
		raw, _ := json.Marshal(v)
		return operation.Record{Kind: "favorite-add", Target: "abc a.go", Before: json.RawMessage(`{}`), After: raw}
	}
	star := []Favorite{{Target: "abc", Path: "a.go"}}
	expect(t, "listed", After(record(Snapshot[page]{Stars: star}), plain), "已收藏")
	expect(t, "not listed", After(record(Snapshot[page]{Complete: true}), plain), "未收藏")
	expect(t, "not known", After(record(Snapshot[page]{}), plain), "收藏状态未完整保留")
	expect(t, "before", Before(record(Snapshot[page]{Stars: star}), plain), "收藏状态未完整保留")
	r := record(Snapshot[page]{Complete: true})
	r.Command = &operation.CommandInfo{ID: "history.undo"}
	expect(t, "of another command", After(r, plain), "")
	r = record(Snapshot[page]{Stars: star})
	r.Kind = "search"
	expect(t, "another operation", After(r, plain), "此状态仅保存了部分参数")
}
