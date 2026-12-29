package navigator

import (
	"errors"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestRecentPageLookupRechecksOwnerAndMatchesBeforeRebuild(t *testing.T) {
	owner := VisitOwner{Ready: true, Common: "repo", Worktree: "tree", Source: func() (string, bool) { return "source", true }}
	file := Record{Kind: "page", Common: "repo", Worktree: "tree", SourceID: "source", PageKind: pagekind.File, Target: strings.Repeat("a", 40), Path: "file"}
	bad := file
	bad.Target = "bad"
	typed := file
	typed.PageKind = pagekind.Tag
	typed.TargetVersion = TargetVersion
	typed.Path = ""
	typed.PageTarget = TagTarget("v", file.Target, "")
	typed.Target, _ = TargetKey(typed.PageTarget)
	digest := typed
	digest.PageTarget = nil
	digest.Target = "page:v1:" + strings.Repeat("b", 64)
	foreign := file
	foreign.Common = "other"
	records := Records([]Record{file, bad, typed, digest, foreign})
	for _, v := range []Record{file, typed} {
		got, e := records.PageVisit(owner, RecordID(v), func(Record) bool { return true }, nil)
		if e != nil || got.Target != v.Target {
			t.Fatal(got, e)
		}
	}
	closed := func(Record) bool { return false }
	unavailable := func(Record) string { return "not available" }
	if _, e := records.PageVisit(owner, RecordID(typed), closed, func(Record) string { return "" }); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"absent", RecordID(digest), RecordID(bad), RecordID(foreign)} {
		if _, e := records.PageVisit(owner, id, closed, unavailable); e == nil {
			t.Fatal(id)
		}
	}
	missing := owner
	missing.Source = func() (string, bool) { return "new", true }
	if _, e := records.PageVisit(missing, RecordID(file), closed, nil); e == nil {
		t.Fatal("changed source")
	}
	if _, e := records.PageVisit(VisitOwner{}, RecordID(file), nil, nil); e == nil {
		t.Fatal("closed session")
	}
	malformed := typed
	malformed.Target = "bad"
	if _, e := Records([]Record{malformed}).PageVisit(owner, RecordID(malformed), nil, nil); e == nil {
		t.Fatal("malformed target")
	}
	index := map[ReadingKey]int{typed.ReadingKey(): 2}
	legacy := func(string) error { return nil }
	if p, reason := PageStatus(owner, typed, index, nil, nil); p != 2 || reason != "" {
		t.Fatal(p, reason)
	}
	if p, reason := PageStatus(owner, file, index, legacy, nil); p != 0 || reason != "" {
		t.Fatal(p, reason)
	}
	if _, reason := PageStatus(owner, digest, index, nil, unavailable); reason != "not available" {
		t.Fatal(reason)
	}
	if _, reason := PageStatus(owner, file, index, func(string) error { return errors.New("gone") }, nil); reason != "gone" {
		t.Fatal(reason)
	}
	if _, reason := PageStatus(owner, malformed, index, nil, nil); reason == "" {
		t.Fatal("invalid target")
	}
	if _, reason := PageStatus(owner, foreign, index, nil, nil); reason == "" {
		t.Fatal("foreign owner")
	}
	if MatchReader[int](malformed, nil) != 0 || MatchReader(typed, func(k ReadingKey) int { return index[k] }) != 2 {
		t.Fatal("incorrect match")
	}
	rows := records.PageStates("repo", "tree", func(v Record) (string, string) { return "id", "reason" })
	if len(rows) != 4 || rows[0].Revision != file.Target || rows[2].Revision != typed.PageTarget.Revision || !rows[3].IdentityOnly || rows[2].PageID != "id" || rows[0].Disabled != "reason" {
		t.Fatal(rows)
	}
	rows[2].PageTarget.Name = "updated"
	if records.At(2).PageTarget.Name != "v" {
		t.Fatal("aliased state")
	}
}

func TestReaderIndexUsesCurrentPageAndVerifiedWorktree(t *testing.T) {
	r := &gitread.Repo{Common: "repo", Path: "tree"}
	visit := Record{Kind: "page", Common: r.Identity(), Worktree: r.Path, PageKind: pagekind.File, Target: "oid", Path: "file"}
	want := visit.ReadingKey()
	got := ReaderIndex(r, Records([]Record{visit}), 6, func(i int) int { return i + 1 },
		func(i int) (*gitread.Repo, pagekind.Kind) {
			if i == 6 {
				return nil, ""
			}
			return r, pagekind.File
		},
		func(i int) ReadingKey {
			if i == 5 {
				return ReadingKey{}
			}
			return want
		},
		func(i int) string {
			if i == 4 {
				return "other"
			}
			return ""
		},
		func(i int) bool { return i == 3 || i == 4 }, func(i int) bool { return i == 1 })
	if len(got) != 1 || got[want] != 3 {
		t.Fatal(got)
	}
}
