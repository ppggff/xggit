// Package titlebar prepares detached application preferences and toolbar values.
// It owns no UI component, persistence, application model or executable action.
package titlebar

import (
	"fmt"
	"slices"
	"sort"
)

type Configuration struct {
	Slots  int  `json:"slots"`
	Motion bool `json:"motion"`
}
type Change struct {
	SetSlots, SetMotion bool
	Slots               int
	Motion              bool
}

const maxSlots = 5

func InvalidSlotCount() error {
	return fmt.Errorf("快捷入口数必须在 0 到 %d 之间", maxSlots)
}

func SlotCount(n int) int { return max(0, min(maxSlots, n)) }

// SlotCounts is the menu and command order, including no shortcuts.
func SlotCounts() []int {
	counts := make([]int, maxSlots+1)
	for n := range counts {
		counts[n] = n
	}
	return counts
}

func Configure(before Configuration, change Change) (Configuration, error) {
	after := before
	if change.SetSlots {
		if change.Slots != SlotCount(change.Slots) {
			return before, InvalidSlotCount()
		}
		after.Slots = change.Slots
	}
	if change.SetMotion {
		after.Motion = change.Motion
	}
	return after, nil
}

type Use struct {
	Count uint32
	Last  uint64
}
type Action struct {
	ID     string
	Recent bool
}

func Normalize(pool []string, in map[string]Use) map[string]Use {
	out := map[string]Use{}
	for _, id := range pool {
		if u, ok := in[id]; ok {
			u.Count = min(u.Count, 1000000)
			u.Last = min(u.Last, 1000000000)
			out[id] = u
		}
	}
	return out
}

// Learn is a candidate only. Its caller must establish an actual eligible use,
// then persist the result before publishing; inputs are never mutated/shared.
func Learn(pool []string, before map[string]Use, id string) (map[string]Use, bool) {
	if !slices.Contains(pool, id) {
		return nil, false
	}
	uses := Normalize(pool, before)
	var last uint64
	for _, u := range uses {
		last = max(last, u.Last)
	}
	if last >= 1000000000 {
		ids := make([]string, 0, len(uses))
		for id := range uses {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			x, y := uses[ids[i]], uses[ids[j]]
			if x.Last != y.Last {
				return x.Last < y.Last
			}
			return ids[i] < ids[j]
		})
		for i, id := range ids {
			u := uses[id]
			u.Last = uint64(i + 1)
			uses[id] = u
		}
		last = uint64(len(ids))
	}
	u := uses[id]
	u.Count = min(u.Count+1, 1000000)
	u.Last = last + 1
	uses[id] = u
	return uses, true
}

func Rank(pool []string, uses map[string]Use, slots int) []Action {
	count := SlotCount(slots)
	if count == 0 {
		return nil
	}
	ids := slices.Clone(pool)
	sort.SliceStable(ids, func(i, j int) bool { return uses[ids[i]].Count > uses[ids[j]].Count })
	recent := ""
	var last uint64
	for _, id := range pool {
		if u := uses[id]; u.Last > last {
			recent, last = id, u.Last
		}
	}
	regular := count
	if recent != "" {
		regular--
	}
	out := make([]Action, 0, count)
	for _, id := range ids {
		if id != recent && len(out) < regular {
			out = append(out, Action{ID: id})
		}
	}
	if recent != "" {
		out = append(out, Action{ID: recent, Recent: true})
	}
	return out
}

// FixedOrder migrates the legacy visible prefix once, then sanitizes a detached
// full order. Appending new eligible actions never moves existing entries.
func FixedOrder(pool []string, saved []string, uses map[string]Use, slots int) []string {
	out := []string{}
	add := func(id string) {
		if slices.Contains(pool, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(saved) == 0 {
		for _, item := range Rank(pool, uses, slots) {
			add(item.ID)
		}
	} else {
		for _, id := range saved {
			add(id)
		}
	}
	for _, id := range pool {
		add(id)
	}
	return out
}

// Recent returns eligible openers by recency, independently of fixed slots.
func Recent(pool []string, uses map[string]Use, limit int) []Action {
	ids := slices.Clone(pool)
	sort.SliceStable(ids, func(i, j int) bool { return uses[ids[i]].Last > uses[ids[j]].Last })
	out := []Action{}
	for _, id := range ids {
		if uses[id].Last > 0 && len(out) < limit {
			out = append(out, Action{ID: id, Recent: true})
		}
	}
	return out
}
