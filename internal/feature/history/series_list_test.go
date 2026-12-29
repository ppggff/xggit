package history

import (
	"slices"
	"testing"
	"xggit/internal/gitread"
)

func TestSharedSeriesAndCollectedItemsKeepFirstVisitOrder(t *testing.T) {
	cs := []gitread.Commit{{OID: tip}, {OID: mid}, {OID: base}}
	set := []Series{PublishedSeries(cs[:1]), {}, PublishedSeries(cs)}
	get := func(i int) Series { return set[i] }
	pageAt := func(i int) int { return i }
	if shared := SharedPrefix(len(set), pageAt, get, func(i int) bool { return i == 2 }, 2); !shared.Loaded() || !shared.Key().Identifies(cs) {
		t.Fatal(shared.Len())
	}
	if SharedPrefix(len(set), pageAt, get, func(int) bool { return false }, 2).Loaded() || SharedPrefix(len(set), pageAt, get, nil, 3).Loaded() {
		t.Fatal("unverified prefix")
	}
	set[1] = PublishedSeries([]gitread.Commit{{OID: side}, {OID: mid}})
	if SharedPrefix(len(set), pageAt, get, nil, 1).Loaded() {
		t.Fatal("shared independent rows")
	}
	rows := CollectItems(len(set), pageAt, get, true, nil, 2)
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r.ID())
	}
	if !slices.Equal(ids, []string{tip, side, mid, base}) {
		t.Fatal(ids)
	}
	if got := CollectItems(len(set), pageAt, get, false, map[string]bool{mid: true}, 2); len(got) != 1 || got[0].ID() != mid {
		t.Fatal(got)
	}
	if got := CollectItems(len(set), pageAt, get, false, nil, 2); got != nil {
		t.Fatal(got)
	}
	if got := CollectItems(2, func(i int) int { return []int{2, 0}[i] }, get, true, nil, 10); len(got) != len(cs) {
		t.Fatal("duplicate prefix")
	}
	s := State{}.WithQuery(gitread.Query{Path: "p", Tips: []string{tip}})
	if r, p := s.FileLocator(base); r != tip || p != "p" {
		t.Fatal(r, p)
	}
	if r, p := (State{}).FileLocator(base); r != base || p != "" {
		t.Fatal(r, p)
	}
}

func TestPublishedHeadingKeepsGitSubjectWithoutRetainingParentList(t *testing.T) {
	for _, co := range []gitread.Commit{
		{OID: tip, Message: "start\ncontinued\n\nbody", Parents: []string{base}, Author: "writer"},
		{OID: mid, Message: "  retained summary ", SummaryOnly: true},
		{OID: base, Message: "\n\ntext\t \r\n"},
	} {
		oid, subject, author, n := PublishedSeries([]gitread.Commit{co}).Item(0).Heading()
		if oid != co.OID || subject != co.Subject() || author != co.Author || n != len(co.Message) {
			t.Fatal(oid, subject, author, n)
		}
	}
}
