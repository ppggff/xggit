package workspace

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"xggit/internal/workspacesnapshot"
)

func TestRepeatedVisitSnapshotIsByteExactAndIsolated(t *testing.T) {
	makeWire := func(ids []string) workspacesnapshot.State {
		page := func(ids []string) workspacesnapshot.AppSavedPage {
			return workspacesnapshot.AppSavedPage{Query: workspacesnapshot.GitreadQuery{Tips: ids}}
		}
		other := slices.Clone(ids)
		other[len(other)-1] = "independent"
		var open, hidden workspacesnapshot.AppSavedSession
		open.Trail.Visits = []workspacesnapshot.AppSavedPage{page(ids), page(ids[:len(ids)-1]), page(other)}
		hidden.Trail.Visits = []workspacesnapshot.AppSavedPage{page(ids)}
		return workspacesnapshot.State{Version: 2, Sessions: []workspacesnapshot.AppSavedSession{open}, SourceReadings: map[string]workspacesnapshot.AppSavedSession{"z": hidden, "<a>": {}}}
	}
	check := func(w workspacesnapshot.State) []byte {
		t.Helper()
		want, err := json.Marshal(w)
		if err != nil {
			t.Error(err)
			return nil
		}
		got, err := SnapshotSize(64 << 10).Marshal(w)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("different V2 snapshot (%v), got %d bytes, want %d", err, len(got), len(want))
		}
		return got
	}
	ids := make([]string, LargeVisitTips+2)
	for i := range ids {
		ids[i] = "<&>\"\\\x00\n标签\u2028\u2029😀"
	}
	w := makeWire(ids)
	if long, shared := visitLists(&w); !long || len(shared) != len(ids) || &ids[0] != &shared[0] {
		t.Fatal("identical list not found")
	}
	old := check(w)
	frozen := slices.Clone(old)
	w.Sessions[0].SidePosition.Offset = math.NaN()
	if v, err := SnapshotSize(64 << 10).Marshal(w); err == nil || v != nil {
		t.Fatal("published partial output")
	}
	w.Sessions[0].SidePosition.Offset = 0
	ids[1] = "changed"
	if now := check(w); bytes.Equal(old, now) || !bytes.Equal(frozen, old) {
		t.Fatal("cross-call alias")
	}
	w.SourceReadings = nil
	if _, shared := visitLists(&w); shared != nil {
		t.Fatal("different length or unrelated list was shared")
	}
	check(w)
	ids[0] = "bad\xff"
	check(makeWire(ids))
	ids[0] = strings.Repeat("x", 129)
	check(makeWire(ids))
	for _, n := range []int{1500, 2049} {
		many := slices.Repeat([]string{strings.Repeat("g", 80)}, n)
		check(makeWire(many))
	}
	ids[0] = "ok"
	w = makeWire(ids)
	w.Sessions[0].Trail.Visits = append(w.Sessions[0].Trail.Visits, w.Sessions[0].Trail.Visits[0])
	w.ActiveRepo = strings.Repeat("r", 300<<10)
	check(w)
	var group sync.WaitGroup
	for i := range 6 {
		group.Go(func() {
			private := slices.Clone(ids)
			private[0] = strings.Repeat("p", i+1)
			for range 5 {
				check(makeWire(private))
			}
		})
	}
	group.Wait()
}
