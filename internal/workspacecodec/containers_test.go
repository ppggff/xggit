package workspacecodec

import (
	"reflect"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"
)

func TestContainerPresenceAndNoBorrowedStorage(t *testing.T) {
	type source string
	type dest string
	x := 7
	convert := func(a int) int { return a + 3 }
	fill := func(in, out *int) { *out = convert(*in) }
	if Pointer(nil, convert) != nil || Copy[int](nil) != nil || Optional(nil, fill) != nil || Slice(nil, convert) != nil || Records(nil, fill) != nil || Map[dest](nil, convert) != nil || RenameKeys[dest, source](nil, convert) != nil {
		t.Fatal("invented data")
	}
	empty := []int{}
	if Slice(empty, convert) == nil || Records(empty, fill) == nil || Map(map[string]int{}, convert) == nil || RenameKeys[dest](map[source]int{}, convert) == nil {
		t.Fatal("lost present containers")
	}
	a, b, c := Copy(&x), Pointer(&x, convert), Optional(&x, fill)
	x = 9
	if *a != 7 || *b != 10 || *c != 10 {
		t.Fatal("pointers alias source")
	}
	src := []int{1, 4, 5}
	dst := Records(src, fill)
	src[1] = 2
	if !reflect.DeepEqual(dst, []int{4, 7, 8}) || !reflect.DeepEqual(Slice(src, convert), []int{4, 5, 8}) {
		t.Fatal(dst, src)
	}
	m := map[source]int{"first": 5, "second": 3}
	dstMap := RenameKeys[dest](m, convert)
	out := Map(m, convert)
	clear(m)
	if !reflect.DeepEqual(dstMap, map[dest]int{"first": 8, "second": 6}) || !reflect.DeepEqual(out, map[source]int{"first": 8, "second": 6}) {
		t.Fatal(dstMap, out)
	}
}
func TestRecordConversionsRespectBothOwnershipBoundaries(t *testing.T) {
	q := gitread.Query{Tips: []string{"a"}, Exact: []string{"b"}, Filters: []gitread.HistoryFilter{{}}}
	w := EncodeQuery(q)
	v := DecodeQuery(w)
	if !reflect.DeepEqual(q, v) {
		t.Fatal(v)
	}
	v.Tips[0] = "changed"
	w.Exact[0] = "changed"
	if q.Tips[0] != "a" || w.Tips[0] != "a" || q.Exact[0] != "b" || v.Exact[0] != "b" {
		t.Fatal("query aliases wire")
	}
	r := stdreader.DiffReadingState{Revealed: [][2]int{{1, 2}}}
	r.Sides[0].Folds = [][2]int{{3, 4}}
	r.Sides[1].GoToOrigin = &stdreader.ReadingOrigin{Y: 6}
	wire := EncodeDiffReadingState(r)
	got := DecodeDiffReadingState(wire)
	if !reflect.DeepEqual(got, r) {
		t.Fatal(got)
	}
	got.Sides[1].GoToOrigin.Y = 10
	got.Sides[0].Folds[0][1] = 22
	got.Revealed[0][1] = 21
	if !reflect.DeepEqual(r, DecodeDiffReadingState(wire)) || r.Sides[0].Folds[0][1] != 4 || r.Revealed[0][1] != 2 || r.Sides[1].GoToOrigin.Y != 6 {
		t.Fatal("borrowed reader data")
	}
}
