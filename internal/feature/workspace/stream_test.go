package workspace

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"io"
	"math"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/workspacesnapshot"
)

func TestWriterSeparatesDetachedAndStreamedVisitLifetimes(t *testing.T) {
	type request struct{ Tips []string }
	type visit struct {
		IDs       []string
		Requested *request
	}
	type session struct{ Visits []visit }
	type ws = workspacesnapshot.AppSavedSession
	type page = workspacesnapshot.AppSavedPage
	p := Table[int, visit, page]{encode: []func(*visit, *page){func(v *visit, w *page) {
		w.Query.Tips = slices.Clone(v.IDs)
		if v.Requested != nil {
			w.RequestedQuery = &workspacesnapshot.AppQueryFailure{}
			w.RequestedQuery.Query.Tips = slices.Clone(v.Requested.Tips)
		}
	}}}
	s := Table[int, session, ws]{encode: []func(*session, *ws){func(v *session, w *ws) { w.Trail.Visits = p.EncodeRows(v.Visits) }}}
	writer := NewSessionWriter(s, p, func(v *session) *[]visit { return &v.Visits }, func(v *visit) *[]string { return &v.IDs }, func(v *visit) **request { return &v.Requested }, func(q *request) *[]string { return &q.Tips })
	ids := make([]string, LargeVisitTips)
	ids[0] = "applied"
	src := session{Visits: []visit{{ids, &request{[]string{"requested"}}}, {ids, nil}, {[]string{"small"}, nil}}}
	detached := writer.Session(src, false)
	streamed := writer.Session(src, true)
	if !reflect.DeepEqual(detached, streamed) || !reflect.DeepEqual(writer.Sessions([]session{src, {}}, false), writer.Sessions([]session{src, {}}, true)) {
		t.Fatal("different records")
	}
	if &streamed.Trail.Visits[0].Query.Tips[0] != &ids[0] || &streamed.Trail.Visits[2].Query.Tips[0] == &src.Visits[2].IDs[0] {
		t.Fatal("wrong borrow selection")
	}
	detached.Trail.Visits[0].Query.Tips[0] = "other"
	detached.Trail.Visits[0].RequestedQuery.Query.Tips[0] = "other"
	if src.Visits[0].Requested.Tips[0] != "requested" || ids[0] != "applied" || streamed.Trail.Visits[1].RequestedQuery != nil {
		t.Fatal("source or next request changed")
	}
	if writer.Sessions(nil, true) != nil || writer.Sessions([]session{}, false) == nil {
		t.Fatal("nil and empty lists collapsed")
	}
}
func TestTipPoolPreservesIdentityAndOrder(t *testing.T) {
	ids := make([]string, LargeVisitTips, LargeVisitTips+1)
	ids[0] = "a"
	ids[1] = "b"
	copy := slices.Clone(ids)
	reverse := slices.Clone(ids)
	slices.Reverse(reverse)
	var pool TipPool
	original := pool.Share("one", "a", VisitTips{Applied: ids})
	if len(original.Applied) != cap(original.Applied) {
		t.Fatal("append can overwrite unrelated storage")
	}
	for _, pair := range [][2]string{{"", "a"}, {"one", "b"}, {"two", "a"}} {
		vv := pool.Share(pair[0], pair[1], VisitTips{Applied: copy})
		if &vv.Applied[0] != &copy[0] {
			t.Fatal("wrong page or path")
		}
	}
	shared := pool.Share("one", "a", VisitTips{Applied: copy, Requested: copy, Failed: copy})
	if &shared.Applied[0] != &ids[0] || &shared.Requested[0] != &ids[0] || &shared.Failed[0] != &ids[0] {
		t.Fatal("not shared")
	}
	changed := pool.Share("one", "a", VisitTips{Applied: reverse, Requested: ids, Failed: copy})
	if &changed.Applied[0] != &reverse[0] || &changed.Requested[0] != &ids[0] || &changed.Failed[0] != &copy[0] {
		t.Fatal("wrong order")
	}
	small := VisitTips{Applied: copy[:1]}.Shared(ids[:1])
	if &small.Applied[0] != &copy[0] {
		t.Fatal("borrowed small list")
	}
}
func TestSnapshotSizeRetainsExactV2BytesAcrossThreshold(t *testing.T) {
	wire := workspacesnapshot.State{Version: 2, ActiveRepo: "<path>&\u2028\n"}
	want, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []SnapshotSize{-1, 65535, 65536, 65537} {
		if size.Streaming() != (size >= 65536) {
			t.Fatal(size)
		}
		data, err := size.Marshal(wire)
		if err != nil || !bytes.Equal(data, want) {
			t.Fatal(size, string(data), err)
		}
		got, err := ReadSnapshot(data)
		if err != nil || got.ActiveRepo != wire.ActiveRepo {
			t.Fatal(err)
		}
		if _, err := ReadSnapshot(append(data, '!')); err == nil {
			t.Fatal("trailing input accepted")
		}
	}
	wire.Sessions = []workspacesnapshot.AppSavedSession{{}}
	wire.Sessions[0].SidePosition.Offset = math.Inf(1)
	if partial, err := SnapshotSize(65536).Marshal(wire); err == nil || partial != nil {
		t.Fatal("partial result")
	}
}

func TestLargeListEscapingMatchesWorkspaceV2(t *testing.T) {
	values := []string{"", "\\", "\"", "<git>&", "\xff", "ref\x00name", "a\nb", "分支\u2028\u2029", "😀"}
	for _, n := range []int{0, 1, LargeVisitTips - 1, LargeVisitTips, LargeVisitTips + 1, 1500} {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = values[i%len(values)]
		}
		s := workspacesnapshot.State{Version: 2, Sessions: []workspacesnapshot.AppSavedSession{{Pages: []workspacesnapshot.AppSavedPage{{Selected: ids, Query: workspacesnapshot.GitreadQuery{Tips: ids}}}}}}
		s.Sessions[0].Trail.Visits = s.Sessions[0].Pages
		if long, _ := visitLists(&s); long != (n >= LargeVisitTips) {
			t.Fatal(n)
		}
		want, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := SnapshotSize(65536).Marshal(s)
		if err != nil || !bytes.Equal(want, got) {
			t.Fatalf("length %d: mismatch %d/%d (%v)", n, len(want), len(got), err)
		}
	}
}

// A decoder can fail after filling part of the destination. Reopening
// that partial value would expose a reading that was never saved.
type partialReading struct{ Page, Offset int }

func (partialReading) MarshalJSON() ([]byte, error) {
	return []byte(`{"Page":2,"Offset":"invalid"}`), nil
}

func TestReadingCopyAndVisitWriterReturnEncodingErrors(t *testing.T) {
	if got, err := CopyValue(partialReading{Page: 1}); err == nil || got != (partialReading{}) {
		t.Fatal(got, err)
	}
	values := make([]string, LargeVisitTips)
	enc := jsontext.NewEncoder(io.Discard)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		t.Fatal(err)
	}
	if err := writeLongList(enc, &values); err == nil {
		t.Fatal("a list cannot be an object key")
	}
	values[1] = "\xff"
	if err := writeLongList(jsontext.NewEncoder(io.Discard), &values); err == nil {
		t.Fatal("strict JSON encoder accepted invalid UTF-8")
	}
}
