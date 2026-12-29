package catalog

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/repocatalog"
)

type sourceEpoch int

func (v sourceEpoch) SameRecord(other sourceEpoch) bool { return v == other }

func TestSourceOwnersCaptureAllOriginalPagesOnlyOnce(t *testing.T) {
	ref := repocatalog.Reference{EntryID: "a", SourceID: "s"}
	sessions := LiveSessions[int]{All: slices.All([]int{1, 2}), Reference: func(s int) (repocatalog.Reference, bool) { return ref, s == 1 }, UndoBusy: func(int) bool { return false }}
	work := map[string]int{"first": 1, "parked": 3}
	pages := []int{1, 2}
	epoch := sourceEpoch(1)
	var reads int
	selection := uint64(1)
	v := SourceView[int, int, sourceEpoch]{
		LiveSessions: sessions, Active: func(int) int { return 2 },
		PageCount:     func(int) int { return len(pages) },
		PageAt:        func(_ int, i int) int { return pages[i] },
		WorkPages:     func(int) iter.Seq2[string, int] { return maps.All(work) },
		OfflineRecord: func(int) sourceEpoch { return epoch },
		Guard:         func(s, p int) cmdkernel.Guard { return cmdkernel.Guard{PageIncarnation: uint64(p)} },
		Key:           func(p int) string { reads++; return PageIdentity{Path: fmt.Sprint(p), Selection: selection}.Key() },
	}
	owners, err := v.Capture("a")
	if err != nil || len(owners) != 1 || reads != 3 || !v.Current("a", owners) {
		t.Fatal(owners, err, reads)
	}
	o := owners.Prior(ref)
	if o == nil || o.Active() != 2 || o.Session() != 1 || o.Reference() != ref || owners.Prior(repocatalog.Reference{}) != nil {
		t.Fatal(o)
	}
	changed := func() {
		t.Helper()
		if v.Current("a", owners) {
			t.Fatal("stale sources")
		}
	}
	pages = append(pages, 3)
	changed()
	pages = pages[:2]
	delete(work, "parked")
	changed()
	work["other"] = 3
	changed()
	delete(work, "other")
	work["parked"] = 1
	changed()
	work["parked"] = 3
	selection++
	changed()
	selection--
	epoch++
	changed()
	epoch--
	pages[0], pages[1] = pages[1], pages[0]
	changed()
	slots := []int{11, 12, 14}
	mains := map[string]int{"main": 13}
	if err := o.Reuse(slots, mains, func(p int) string { return fmt.Sprint(p % 10) }); err != nil || !slices.Equal(slots, []int{1, 2, 14}) || mains["main"] != 3 {
		t.Fatal(slots, mains, err)
	}
	if err := o.Reuse(nil, nil, func(int) string { return "duplicate" }); err == nil {
		t.Fatal("duplicate identity")
	}
	live := func() bool { return true }
	stale := func() bool { return false }
	if owners.Validate(false, true, live, func() int { return 1 }, nil) == nil || owners.Validate(false, false, stale, nil, nil) == nil || owners.Validate(true, false, nil, nil, stale) == nil {
		t.Fatal("stale activation")
	}
	if owners.Validate(true, false, nil, nil, live) != nil || owners.Validate(false, true, live, func() int { return 3 }, nil) != nil {
		t.Fatal("live")
	}
	owners.Release()
	if o.Session() != 0 || o.Active() != 0 || o.work != nil || o.pages != nil || o.fences != nil || o.offline != 0 {
		t.Fatal("retained original pages")
	}
	v.Reference = func(int) (repocatalog.Reference, bool) { return ref, true }
	if _, err := v.Capture("a"); err == nil {
		t.Fatal("duplicate source")
	}
	v.UndoBusy = func(int) bool { return true }
	if _, err := v.Capture("a"); err == nil {
		t.Fatal("busy")
	}
	v.UndoBusy = sessions.UndoBusy
	pages = nil
	if _, err := v.Capture("a"); err == nil {
		t.Fatal("empty tabs")
	}
	pages = []int{0}
	if _, err := v.Capture("a"); err == nil {
		t.Fatal("nil page")
	}
	pages = []int{1}
	work["parked"] = 0
	if _, err := v.Capture("a"); err == nil {
		t.Fatal("nil worktree")
	}
}
