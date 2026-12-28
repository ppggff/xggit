package gitread

import (
	"reflect"
	"testing"
)

func TestQueryClonePreservesExactSetAndPaging(t *testing.T) {
	q := Query{Filters: []HistoryFilter{{Path: "src"}}, Tips: []string{"head"}, Exact: []string{"id"}, Skip: 30, Limit: 20}
	clone := q.Clone()
	if !reflect.DeepEqual(q, clone) {
		t.Fatal(clone)
	}
	for _, v := range []Query{clone, q.Whole()} {
		v.Exact[0], v.Tips[0], v.Filters[0].Path = "different", "branch", "other"
	}
	if q.Exact[0] != "id" || q.Tips[0] != "head" || q.Filters[0].Path != "src" {
		t.Fatal(q)
	}
	if all := q.Whole(); all.Limit != 0 || all.Skip != 0 || q.Limit != 20 || q.Skip != 30 {
		t.Fatal(q, all)
	}
	if (Query{}).Clone().Exact != nil || (Query{Exact: []string{}}).Clone().Exact == nil {
		t.Fatal("empty exact selection is distinct from unrestricted")
	}
}
