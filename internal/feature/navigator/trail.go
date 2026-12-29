package navigator

import (
	"iter"
	"reflect"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/readtarget"
)

const trailLimit = 100

// Stop is a borrowed comparison key. The host keeps the immutable snapshots
// of its other features in V. A window's skip is compared separately.
type Stop[O comparable] struct {
	Page   O
	Commit string
	Target readtarget.ReadingTarget
	Start  int
	Query  gitread.Query
}

func (a Stop[O]) SameTarget(b Stop[O]) bool {
	return a.Page == b.Page && (a.Target.SameHeadScopedTarget(b.Target) || a.Commit == b.Commit && a.Target == b.Target)
}
func (a Stop[O]) Same(b Stop[O]) bool {
	return a.SameTarget(b) && a.Start == b.Start && reflect.DeepEqual(historyread.FilterQuery(a.Query), historyread.FilterQuery(b.Query)) && reflect.DeepEqual(a.Query.Tips, b.Query.Tips) && reflect.DeepEqual(a.Query.Exact, b.Query.Exact)
}
func (old Stop[O]) FilledBy(next Stop[O]) bool {
	return old.Page == next.Page && old.Commit == "" && (old.Target == (readtarget.ReadingTarget{}) || old.Target == next.Target)
}
func (old Stop[O]) Reconciles(next Stop[O], windowChanged bool) bool {
	return old.Same(next) || old.FilledBy(next) || windowChanged && old.SameTarget(next)
}

type Visit[O comparable] interface{ Stop() Stop[O] }

// Trail is immutable. Large snapshots stay shared until replacement. Each
// branch owns an exact-length array of the entries that are still reachable.
type Trail[O comparable, V Visit[O]] struct {
	visits []*V
	index  int
}

func (n Trail[O, V]) Len() int   { return len(n.visits) }
func (n Trail[O, V]) Index() int { return n.index }
func (n Trail[O, V]) At(i int) V { return *n.visits[i] }
func (n Trail[O, V]) All() iter.Seq2[int, V] {
	return func(yield func(int, V) bool) {
		for i, v := range n.visits {
			if !yield(i, *v) {
				return
			}
		}
	}
}

// IndexAt resolves both the current visit and a relative step without
// exposing the backing slice or moving the cursor.
func (n Trail[O, V]) IndexAt(delta int) (int, bool) {
	i := n.index + delta
	return i, i >= 0 && i < len(n.visits)
}
func (n Trail[O, V]) Can(delta int) bool { _, ok := n.IndexAt(delta); return ok }
func (n Trail[O, V]) AtIndex(index int) Trail[O, V] {
	if index >= 0 && index < len(n.visits) {
		n.index = index
	}
	return n
}
func (n Trail[O, V]) Replaced(index int, v V) Trail[O, V] {
	n.visits = slices.Clone(n.visits)
	n.visits[index] = &v
	return n
}

// Update retains untouched snapshots, including an earlier trail value.
func (n Trail[O, V]) Update(change func(V) (V, bool)) Trail[O, V] {
	changed := false
	for i, old := range n.visits {
		if v, ok := change(*old); ok {
			if !changed {
				n.visits = slices.Clone(n.visits)
				changed = true
			}
			n.visits[i] = &v
		}
	}
	return n
}

func (n Trail[O, V]) Push(v V) Trail[O, V] {
	var empty O
	next := v.Stop()
	if next.Page == empty {
		return n
	}
	end := 0
	if n.Len() > 0 {
		old := n.At(n.index).Stop()
		if old.Same(next) || old.FilledBy(next) {
			return n.Replaced(n.index, v)
		}
		end = n.index + 1
	}
	first := max(0, end+1-trailLimit)
	rows := make([]*V, end+1-first)
	copy(rows, n.visits[first:end])
	rows[len(rows)-1] = &v
	return Trail[O, V]{visits: rows, index: len(rows) - 1}
}

func (n Trail[O, V]) WithoutPage(page O) Trail[O, V] {
	keep := 0
	for _, v := range n.visits {
		if (*v).Stop().Page != page {
			keep++
		}
	}
	if keep == len(n.visits) {
		return n
	}
	rows := make([]*V, 0, keep)
	index := -1
	for i, v := range n.visits {
		if (*v).Stop().Page != page {
			rows = append(rows, v)
			if i <= n.index {
				index = len(rows) - 1
			}
		}
	}
	return Trail[O, V]{visits: rows, index: max(0, index)}
}

// RestoreTrail binds only live pages after applying the persisted bound.
// A missing stop selects the last retained predecessor, never replaying it.
func RestoreTrail[O comparable, V Visit[O], S any](saved []S, index int, bind func(S) (V, bool)) Trail[O, V] {
	if drop := len(saved) - trailLimit; drop > 0 {
		saved = saved[drop:]
		index = max(0, index-drop)
	}
	var n Trail[O, V]
	for i, item := range saved {
		if v, ok := bind(item); ok {
			n.visits = append(n.visits, &v)
			if i <= index {
				n.index = len(n.visits) - 1
			}
		}
	}
	return n
}
