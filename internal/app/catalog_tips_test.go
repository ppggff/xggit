package app

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestCatalogReadingCloneRepeatedTipsMatchesCompleteJSON(t *testing.T) {
	tips := manyVisitTips(largeVisitTips)
	tips[3] = "<ref&>\x00\u2028"
	tips[4] = "invalid\xffname"
	tips[5] = "分支/摘要"
	changed := slices.Clone(tips)
	changed[65], changed[66] = changed[66], changed[65]
	visit := func(id, path string, ids, requested []string) savedPage {
		p := savedPage{PageID: id, Path: path, Query: gitread.Query{Tips: ids, Order: "date", Skip: 3, Limit: 50, Exact: []string{"exact"}}}
		if requested != nil {
			p.RequestedQuery = &QueryFailure{Kind: "history", Status: "interrupted", Query: gitread.Query{Tips: requested, Text: "submitted"}}
		}
		return p
	}
	trail := savedTrail{Index: 3, Visits: []savedPage{
		visit("p", "a", tips, nil),
		visit("p", "a", tips, slices.Clone(tips)),
		visit("p", "a", tips, changed),
		visit("p", "a", slices.Clone(tips), tips),
		visit("p", "a", changed, changed),
		visit("q", "a", changed, changed),
		visit("p", "b", changed, nil),
		visit("p", "b", changed, nil),
		visit("", "a", tips, tips),
		visit("p", "a", nil, []string{}),
		visit("q", "b", tips[:largeVisitTips-1], tips[:largeVisitTips-1]),
	}}
	trail.Visits[3].FailedQuery = &QueryFailure{Kind: "history", Status: "failed", Query: gitread.Query{Tips: changed}}
	session := savedSession{Trail: trail, Pages: []savedPage{trail.Visits[1]}}
	raw, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	var reference savedSession
	if err := json.Unmarshal(raw, &reference); err != nil {
		t.Fatal(err)
	}
	shortened, origins := catalogCloneTrail(trail)
	if !slices.Equal(origins, []int{0, 1, 0, 1, 5, 6, 0, 7, 0, 0, 0}) || shortened.Visits[1].Query.Tips != nil || shortened.Visits[1].RequestedQuery.Query.Tips != nil ||
		!slices.Equal(shortened.Visits[2].RequestedQuery.Query.Tips, changed) || !slices.Equal(shortened.Visits[3].FailedQuery.Query.Tips, changed) {
		t.Fatal("shortened the wrong query", origins)
	}
	got, err := cloneCatalogReading(session)
	if err != nil || !reflect.DeepEqual(got, reference) {
		t.Fatal("in-memory clone differs from normal decoding", err)
	}
	if got.Trail.Visits[0].Query.Tips[4] != "invalid�name" {
		t.Fatal("invalid UTF-8 skipped JSON normalization")
	}
	got.Trail.Visits[3].Query.Tips[0] = "changed in copy"
	got.Trail.Visits[4].RequestedQuery.Query.Tips[0] = "edited request"
	got.Trail.Visits[3].FailedQuery.Query.Tips[0] = "edited failure"
	got.Trail.Visits[3].Query.Exact[0] = "new selection"
	got.Pages[0].Query.Tips[0] = "new page"
	again, err := json.Marshal(session)
	if err != nil || !bytes.Equal(raw, again) {
		t.Fatal("source changed")
	}
	session.SidePosition.Offset = math.NaN()
	if _, err := cloneCatalogReading(session); err == nil {
		t.Fatal("ignored invalid independent state")
	}
	if trail.Visits[1].Query.Tips == nil || trail.Visits[1].RequestedQuery.Query.Tips == nil {
		t.Fatal("error damaged original reading")
	}
}

func TestCatalogReadingCloneLeavesSmallAndUnrelatedTipsAlone(t *testing.T) {
	p := savedPage{PageID: "one", Query: gitread.Query{Tips: manyVisitTips(largeVisitTips)}}
	q := p
	q.PageID = "two"
	trail := savedTrail{Visits: []savedPage{p, q}}
	plain, origins := catalogCloneTrail(trail)
	if origins != nil || &plain.Visits[0] != &trail.Visits[0] {
		t.Fatal("copied unrelated pages")
	}
	for _, n := range []int{0, 1, largeVisitTips - 1} {
		p.Query.Tips = manyVisitTips(n)
		p.RequestedQuery = &QueryFailure{Query: p.Query}
		_, origins = catalogCloneTrail(savedTrail{Visits: []savedPage{p, p}})
		if origins != nil {
			t.Fatal("small query took the large path", n)
		}
	}
}
