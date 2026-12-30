package navigator

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
	"xggit/internal/bookmark"

	"xggit/internal/gitread"
	"xggit/internal/historyorder"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

func TestRecentDescriptorsAreBoundedOwnedAndRoundTrip(t *testing.T) {
	id := strings.Repeat("b", 40)
	query := gitread.Query{Tips: []string{id}, Exact: []string{id}, Filters: []gitread.HistoryFilter{{Path: "source"}}, Order: "date", Kind: "提交"}
	target := &PageTarget{Kind: pagekind.Revision, Query: &query, Comparison: &gitread.Comparison{Old: "a", New: "b"}, Path: "README", Subset: []searchread.Target{{Path: "code", Line: 1}}}
	key, _ := TargetKey(target)
	v := Record{Kind: "page", PageKind: target.Kind, Common: "repo", Worktree: "dir", Target: key, Path: target.Path, TargetVersion: 1, PageTarget: target, Label: "last"}
	if InvalidTarget(v) != "" || RecordID(v) != ID("recent-page", "repo", "", "dir", string(target.Kind), "1", key, "README") {
		t.Fatal(v)
	}
	original := []Record{v}
	raw, _ := json.Marshal(original)
	captured := Records(original)
	added := Recents{}.Remember(v)
	target.Query.Tips[0] = "mutate"
	target.Subset[0].Line = 99
	if InvalidTarget(v) == "" {
		t.Fatal("mismatched descriptor admitted")
	}
	for _, store := range []Recents{captured, added} {
		if store.Len() != 1 || !store.SameEntries(store) {
			t.Fatal("missing record")
		}
		row := store.At(0)
		row.PageTarget.Query.Tips[0] = "out"
		row.PageTarget.Query.Exact[0] = "out"
		row.PageTarget.Query.Filters[0].Path = "out"
		row.PageTarget.Comparison.Old = "out"
		row.PageTarget.Subset[0].Line++
		store.Save()[0].PageTarget.Subset[0].Line++
		for _, r := range store.All() {
			r.PageTarget.Query.Tips[0] = "out"
			break
		}
		data, err := json.Marshal(store)
		if err != nil || !slices.Equal(data, raw) || InvalidTarget(store.At(0)) != "" {
			t.Fatal("exposed snapshot", err)
		}
		var decoded Recents
		if err := json.Unmarshal(data, &decoded); err != nil || !reflect.DeepEqual(decoded.Save(), store.Save()) {
			t.Fatal("legacy settings changed", err)
		}
		if err := decoded.UnmarshalJSON([]byte("true")); err == nil || decoded.Len() != 1 {
			t.Fatal("failed restore mutated recents")
		}
	}
	small := CaptureTarget(target)
	if small == target || !reflect.DeepEqual(small, target) {
		t.Fatal("metadata not detached")
	}
	target.Text = strings.Repeat("x", TargetBudget)
	if CaptureTarget(target) != nil || CaptureTarget(nil) != nil {
		t.Fatal("unbounded metadata")
	}
	v.Target, _ = TargetKey(target)
	if InvalidTarget(v) == "" {
		t.Fatal("oversized payload accepted")
	}
	v.PageTarget = nil
	if InvalidTarget(v) != "" || Detail(v) != v.Label {
		t.Fatal("identity-only location unusable")
	}
	for _, label := range []string{strings.Repeat("a", 513), strings.Repeat("界", 201), "invalid\xff"} {
		bounded := BoundedLabel(label)
		if len(bounded) > 515 || !utf8.ValidString(bounded) || len(label) > 512 && !strings.HasSuffix(bounded, "…") {
			t.Fatal(len(bounded))
		}
	}
	for _, store := range []Recents{{}, Records([]Record{})} {
		data, _ := json.Marshal(store)
		if string(data) != "null" && string(data) != "[]" {
			t.Fatal(string(data))
		}
	}
}

func TestRecentTargetCanonicalizationAndValidation(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	raw := gitread.Query{Skip: 10, Limit: 20, Tips: []string{b, a, b}, Exact: []string{b, b}, Filters: []gitread.HistoryFilter{{Path: "z"}, {Path: "a", Since: "new"}, {Path: "a"}, {Path: "a"}, {Path: "a", Until: "u"}}}
	q := CanonicalQuery(raw)
	if raw.Skip != 10 || raw.Tips[0] != b || raw.Filters[0].Path != "z" || q.Skip != 0 || q.Limit != 0 || q.Kind != "提交" || q.Order != "date" || !slices.Equal(q.Tips, []string{a, b}) || len(q.Exact) != 1 || len(q.Filters) != 4 || q.Filters[1].Until != "u" || q.Filters[2].Since != "new" || !ValidHistoryQuery(&q) {
		t.Fatal(q)
	}
	for _, order := range historyorder.Values() {
		candidate := q
		candidate.Order = order
		if !ValidHistoryQuery(&candidate) || CanonicalQuery(candidate).Order != order {
			t.Fatal("recent visit lost a declared order", order)
		}
	}
	empty := CanonicalQuery(gitread.Query{Filters: []gitread.HistoryFilter{}, Tips: []string{}, Exact: []string{}})
	if empty.Tips != nil || empty.Exact != nil || empty.Filters != nil {
		t.Fatal(empty)
	}
	for _, edit := range []func(*gitread.Query){
		func(v *gitread.Query) { v.Tips = nil }, func(v *gitread.Query) { v.Skip = 1 }, func(v *gitread.Query) { v.Limit = 1 },
		func(v *gitread.Query) { v.Order = "bad" }, func(v *gitread.Query) { v.Tips = []string{"HEAD"} }, func(v *gitread.Query) { v.Exact = []string{"main"} },
		func(v *gitread.Query) { v.Path = "../foreign" }, func(v *gitread.Query) { v.Until = "\x00" },
		func(v *gitread.Query) { v.Filters = []gitread.HistoryFilter{{Path: "/root"}} },
		func(v *gitread.Query) { v.Filters = []gitread.HistoryFilter{{Since: "x\x00"}} },
	} {
		candidate := q
		edit(&candidate)
		if ValidHistoryQuery(&candidate) {
			t.Fatal("unsafe query", candidate)
		}
	}
	if ValidHistoryQuery(nil) {
		t.Fatal("missing query")
	}
	subset := []searchread.Target{{Path: "b", Line: 1}, {Path: "a", Line: 3}, {Path: "a", Line: 1}, {Path: "a", Line: 1}}
	sorted := CanonicalSubset(subset)
	if len(sorted) != 3 || sorted[0].Line != 1 || sorted[1].Line != 3 || sorted[2].Path != "b" || subset[0].Path != "b" || CanonicalSubset([]searchread.Target{}) != nil {
		t.Fatal(sorted, subset)
	}
	legacy := Record{Common: "r", SourceID: "s", Worktree: "w", PageKind: pagekind.File, Target: a, Path: "a/b"}
	if InvalidTarget(legacy) != "" || !ValidFile(legacy) || RecordID(legacy) != ID("recent-page", "r", "s", "w", string(pagekind.File), a, "a/b") || !strings.Contains(Detail(legacy), "a/b") {
		t.Fatal(legacy)
	}
	for _, path := range []string{"", ".", "..", "../a", "a/../b", "a//b", "/file", "x\x00"} {
		if SafePath(path) {
			t.Fatal(path)
		}
	}
	legacy.PageTarget = &PageTarget{}
	if InvalidTarget(legacy) == "" {
		t.Fatal("legacy metadata")
	}
	legacy.PageTarget = nil
	legacy.TargetVersion = 1
	if InvalidTarget(legacy) == "" {
		t.Fatal("versioned legacy target")
	}
	legacy.PageKind = pagekind.Revision
	for _, bad := range []string{"x", "page:v1:not-hex", "page:v1:" + strings.Repeat("g", 64)} {
		legacy.Target = bad
		if InvalidTarget(legacy) == "" {
			t.Fatal(bad)
		}
	}
	legacy.TargetVersion = 2
	if InvalidTarget(legacy) != "页面目标版本不受支持" {
		t.Fatal(legacy)
	}
	legacy.TargetVersion = 0
	if !strings.Contains(InvalidTarget(legacy), "旧记录") {
		t.Fatal(legacy)
	}
	shown := Record{TargetVersion: 1, PageTarget: &PageTarget{Query: &q, Comparison: &gitread.Comparison{Old: "before", New: "after"}, Text: "term"}}
	if detail := Detail(shown); !strings.Contains(detail, "before → after") || !strings.Contains(detail, a) || !strings.Contains(detail, "term") {
		t.Fatal(detail)
	}
}

func TestRecentsKeepSourceScopeAndPendingArrival(t *testing.T) {
	old := Record{Common: "r", Worktree: "w", Kind: "branch", Target: "a"}
	next := old
	next.SourceID = "s"
	other := old
	other.SourceID = "other"
	r := Records([]Record{old, other})
	n := r.Remember(next)
	if n.Len() != 2 || n.At(1).SourceID != "other" || n.At(0) != next || r.At(0) != old {
		t.Fatal(n, r)
	}
	for i := range 120 {
		next.Target = fmt.Sprint(i)
		n = n.Remember(next)
	}
	if n.Len() != 100 || n.At(0).Target != "119" || n.At(99).Target != "20" {
		t.Fatal(n.Len())
	}
	for _, kind := range []string{"branch", "worktree"} {
		v := item{Owner: 7, Target: "x", Worktree: "w", Kind: kind}
		p := WaitingFor(v)
		want := "w"
		if kind == "worktree" {
			want = "x"
		}
		for _, tc := range []struct {
			owner              int
			kind, target, tree string
		}{{9, kind, "x", want}, {7, "other", "x", want}, {7, kind, "none", want}, {7, kind, "x", "other"}} {
			if _, ok := p.Arrived(tc.owner, tc.kind, tc.target, tc.tree); ok {
				t.Fatal(tc)
			}
		}
		if row, ok := p.Arrived(7, kind, "x", want); !ok || row.Worktree != want {
			t.Fatal(row, ok)
		}
		if row, ok := p.Current(); !ok || row.Worktree != "w" {
			t.Fatal("mutated pending value")
		}
	}
	if _, ok := (Pending[int, int]{}).Current(); ok {
		t.Fatal("invented pending record")
	}
}

func TestRecentsPreserveIndependentSourceAndReadingDimensions(t *testing.T) {
	original := Record{Kind: "page", Common: "r", Worktree: "w", SourceID: "s", Target: "revision", Path: "path", PageKind: pagekind.File}
	var variants []Record
	for _, edit := range []func(*Record){
		func(v *Record) { v.Common += "x" }, func(v *Record) { v.Worktree += "x" }, func(v *Record) { v.SourceID += "x" },
		func(v *Record) { v.Kind += "x" }, func(v *Record) { v.Target += "x" }, func(v *Record) { v.Path += "x" },
		func(v *Record) { v.PageKind = pagekind.Blame }, func(v *Record) { v.TargetVersion = 1 },
	} {
		v := original
		edit(&v)
		variants = append(variants, v)
	}
	n := Records(append([]Record{original}, variants...)).Remember(original)
	if n.Len() != 9 || n.At(0) != original || !slices.Equal(n.Save()[1:], variants) {
		t.Fatal(n)
	}
	count := 0
	for range n.All() {
		count++
		if count == 2 {
			break
		}
	}
	if count != 2 {
		t.Fatal("iterator", count)
	}
	oid := strings.Repeat("a", 40)
	for _, v := range []Record{{Target: oid, Path: "../bad"}, {Target: "HEAD", Path: "file"}} {
		if ValidFile(v) {
			t.Fatal(v)
		}
	}
	t1 := PageTarget{Kind: pagekind.Search, Text: "find"}
	key, _ := TargetKey(&t1)
	entry := Record{PageKind: pagekind.Search, TargetVersion: 1, Target: key, PageTarget: &t1}
	if InvalidTarget(entry) != "" || Detail(entry) != "find" {
		t.Fatal(entry)
	}
	entry.Path = "other"
	if InvalidTarget(entry) == "" {
		t.Fatal("different path accepted")
	}
	entry.Path = ""
	entry.PageKind = pagekind.Revision
	if InvalidTarget(entry) == "" {
		t.Fatal("different type accepted")
	}
	entry.PageTarget = nil
	entry.PageKind = pagekind.File
	if InvalidTarget(entry) == "" {
		t.Fatal("path target given a digest")
	}
	entry.PageKind = pagekind.Revision
	for _, key := range []string{"page:v1:aa", "other:v1:" + strings.Repeat("a", 64)} {
		entry.Target = key
		if InvalidTarget(entry) == "" {
			t.Fatal(key)
		}
	}
	q := CanonicalQuery(gitread.Query{Kind: "作者", Order: "topo", Tips: []string{oid}, Exact: []string{strings.Repeat("b", 40), oid}, Since: "2020"})
	if q.Exact[0] != oid || q.Kind != "作者" || q.Order != "topo" || !ValidHistoryQuery(&q) {
		t.Fatal(q)
	}
	q.Kind = "bad"
	if ValidHistoryQuery(&q) {
		t.Fatal(q)
	}
	q.Kind = "作者"
	for _, path := range []string{"..", "a\x00"} {
		q.Path = path
		if ValidHistoryQuery(&q) {
			t.Fatal(q)
		}
	}
}

func TestPlacesPreserveFirstLabelsAndLimitScope(t *testing.T) {
	id := strings.Repeat("a", 40)
	input := Records([]Record{
		{Common: "repository", Worktree: "here", Kind: "page", PageKind: pagekind.Blame, Path: "dir/f.go", Target: id},
		{Common: "repository", Worktree: "there", Kind: "tag", Target: "other"},
		{Common: "repository", Worktree: "here", Kind: "branch", Target: "main", Label: "main label"},
		{Common: "repository", Worktree: "here", Kind: "command", Target: "ignored"},
	})
	legacy := []bookmark.Bookmark{{Kind: "branch", Target: "main", Label: "stale"}, {Kind: "file", Path: "ignored"}, {Kind: "commit", Target: id}}
	legacy = append(legacy, bookmark.Bookmark{Kind: "commit", Target: id, Label: "stale duplicate"})
	all := input.Places("repository", "here", legacy)
	visits := slices.Collect(all)
	if len(visits) != 3 || input.Len() != 4 || visits[1].Label != "main label" || visits[2].Target != id || visits[2].Label != "" {
		t.Fatal(visits)
	}
	for row := range all {
		if row != visits[0] {
			t.Fatal("iterator was consumed", row)
		}
		break
	}
	done := 0
	for range Records(nil).Places("repository", "here", legacy) {
		done++
		break
	}
	if done != 1 {
		t.Fatal("did not stop in the older sidebar")
	}
	short := func(s string) string { return s[:min(5, len(s))] }
	page := PlaceCandidate[int, int](visits[0], 7, original)
	if !page.Recent || page.Owner != 7 || page.Title != "Blame · f.go" || page.RecentID != RecordID(visits[0]) || visits[0].Summary(original, short) != "aaaaa · dir" || RecentIcon("page", pagekind.Blame) != "blame" {
		t.Fatal(page)
	}
	commit := PlaceCandidate[int, int](visits[2], 7, original)
	if commit.Title != id || visits[2].Summary(original, short) != "提交 · aaaaa" || visits[1].Summary(original, short) != "本地分支 · main" || RecentIcon("branch", "") != Icon("branch") {
		t.Fatal(commit)
	}
	comparison := Record{Kind: "page", PageKind: pagekind.Compare, Label: "diff", PageTarget: &PageTarget{Comparison: &gitread.Comparison{Old: "old", New: "new"}}}
	if !strings.HasSuffix(comparison.Summary(original, short), " · old → new") {
		t.Fatal(comparison)
	}
}
