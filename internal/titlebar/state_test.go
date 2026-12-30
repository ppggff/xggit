package titlebar

import (
	"reflect"
	"testing"
)

func TestConfigurationPartialChangesAndBounds(t *testing.T) {
	counts := SlotCounts()
	if !reflect.DeepEqual(counts, []int{0, 1, 2, 3, 4, 5}) {
		t.Fatal("published slot order", counts)
	}
	counts[0] = 99
	if SlotCounts()[0] != 0 {
		t.Fatal("shared slot counts")
	}
	before := Configuration{Slots: 3, Motion: true}
	after, err := Configure(before, Change{SetMotion: true, Motion: false})
	if err != nil || after != (Configuration{Slots: 3, Motion: false}) || before.Slots != 3 || !before.Motion {
		t.Fatal(after, err)
	}
	for _, n := range []int{-1, 6} {
		if value, err := Configure(before, Change{SetSlots: true, Slots: n, SetMotion: true, Motion: false}); err == nil || value != before {
			t.Fatal("invalid count partially applied", value, err)
		}
	}
	if value, err := Configure(before, Change{SetSlots: true, Slots: 0}); err != nil || value.Slots != 0 || !value.Motion {
		t.Fatal(value, err)
	}
}

func TestUsageCandidatesAreBoundedDetachedAndRanksStayStable(t *testing.T) {
	pool := []string{"a", "b", "c", "d"}
	before := map[string]Use{"unsafe": {Count: 99}, "a": {Count: ^uint32(0), Last: ^uint64(0)}, "b": {Count: 7, Last: 7}}
	if value, ok := Learn(pool, before, "unsafe"); ok || value != nil {
		t.Fatal("learned outside pool")
	}
	after, ok := Learn(pool, before, "c")
	if !ok || len(after) != 3 || after["a"].Count != 1000000 || after["a"].Last != 2 || after["b"].Last != 1 || after["c"] != (Use{Count: 1, Last: 3}) {
		t.Fatal(after)
	}
	after["b"] = Use{}
	if before["b"].Count != 7 || before["a"].Last != ^uint64(0) {
		t.Fatal("candidate mutated source")
	}
	// Old files can contain equal saturated timestamps. Compact those
	// deterministically even if map iteration starts with the other ID.
	tied, ok := Learn(pool, map[string]Use{"b": {Last: 1000000000}, "a": {Last: 1000000000}}, "c")
	if !ok || tied["a"].Last != 1 || tied["b"].Last != 2 || tied["c"].Last != 3 {
		t.Fatal("ambiguous rank after compaction", tied)
	}
	uses := map[string]Use{"a": {Count: 8, Last: 1}, "b": {Count: 8, Last: 2}, "d": {Count: 1, Last: 3}}
	if got := Rank(pool, uses, 3); !reflect.DeepEqual(got, []Action{{ID: "a"}, {ID: "b"}, {ID: "d", Recent: true}}) {
		t.Fatal(got)
	}
	if got := Rank(pool, uses, 1); !reflect.DeepEqual(got, []Action{{ID: "d", Recent: true}}) {
		t.Fatal(got)
	}
	if len(Rank(pool, uses, 0)) != 0 {
		t.Fatal("zero slots rendered actions")
	}
	if !reflect.DeepEqual(pool, []string{"a", "b", "c", "d"}) {
		t.Fatal("rank reordered caller pool")
	}
}

func TestFixedOrderSanitizesAndRecentIsIndependent(t *testing.T) {
	pool := []string{"a", "b", "c", "d"}
	uses := map[string]Use{"a": {Count: 9, Last: 1}, "b": {Count: 8, Last: 2}, "d": {Count: 1, Last: 3}, "unsafe": {Last: 99}}
	order := FixedOrder(pool, nil, uses, 3)
	if !reflect.DeepEqual(order, []string{"a", "b", "d", "c"}) {
		t.Fatal(order)
	}
	changed := map[string]Use{"c": {Count: 99, Last: 99}}
	if got := FixedOrder(pool, order, changed, 1); !reflect.DeepEqual(got, order) {
		t.Fatal(got)
	}
	malformed := []string{"d", "unsafe", "d", "a"}
	got := FixedOrder(pool, malformed, uses, 5)
	if !reflect.DeepEqual(got, []string{"d", "a", "b", "c"}) {
		t.Fatal(got)
	}
	got[0] = "x"
	if malformed[0] != "d" {
		t.Fatal("aliases saved order")
	}
	if got := Recent(pool, uses, 3); !reflect.DeepEqual(got, []Action{{ID: "d", Recent: true}, {ID: "b", Recent: true}, {ID: "a", Recent: true}}) {
		t.Fatal(got)
	}
}
