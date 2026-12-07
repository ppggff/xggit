// Package workspacenav owns ordered, visible workspace targets and selection.
// The host resolves public identities to live instances and performs effects.
package workspacenav

import (
	"iter"
	"slices"
	"sync/atomic"
)

// Tabs has value semantics. A copy can be used to plan a transition without
// changing the live tabs. Its zero value is an empty workspace or repository.
type Tabs[T comparable] struct {
	items     []T
	active    int
	selection uint64
}

// Selection identifies a continuous foreground lifetime, including a return to
// the same instance between two renders. It is never persisted.
func (t Tabs[T]) Selection() uint64 { return t.selection }

// Lifetime is a read-only witness for the continuous selection of a live tab list.
type Lifetime struct {
	selection  *uint64
	generation uint64
}

func (t *Tabs[T]) Lifetime() Lifetime { return Lifetime{&t.selection, t.selection} }
func (v Lifetime) Current() bool      { return v.selection != nil && *v.selection == v.generation }

var nextSelection atomic.Uint64

// Of opens the supplied tabs in order, selecting the first.
func Of[T comparable](items ...T) Tabs[T] { return Restore(items, 0) }

// Restore installs a saved order and selects the saved v2 index if available.
func Restore[T comparable](items []T, active int) Tabs[T] {
	var t Tabs[T]
	t.Install(items, active)
	return t
}

// Install keeps the active lifetime when installing a roster with the same
// foreground instance, for example after closing a background repository.
func (t *Tabs[T]) Install(items []T, active int) {
	prior := t.Current()
	t.items = slices.Clone(items)
	t.active = max(0, min(active, len(items)-1))
	t.changedFrom(prior)
}
func (t *Tabs[T]) changedFrom(prior T) {
	if prior != t.Current() {
		t.selection = nextSelection.Add(1)
	}
}

func (t Tabs[T]) Len() int               { return len(t.items) }
func (t Tabs[T]) Index() int             { return t.active }
func (t Tabs[T]) At(index int) T         { return t.items[index] }
func (t Tabs[T]) All() iter.Seq2[int, T] { return slices.All(t.items) }
func (t Tabs[T]) Snapshot() []T          { return slices.Clone(t.items) }
func (t Tabs[T]) IndexOf(target T) int   { return slices.Index(t.items, target) }
func (t Tabs[T]) Contains(target T) bool { return slices.Contains(t.items, target) }

func (t Tabs[T]) Current() T {
	if len(t.items) == 0 {
		var zero T
		return zero
	}
	return t.items[t.active]
}

// Select only accepts an instance in the visible order.
func (t *Tabs[T]) Select(target T) bool {
	index := t.IndexOf(target)
	if index < 0 {
		return false
	}
	t.SelectAt(index)
	return true
}

// SelectAt is for positions already resolved in this order.
func (t *Tabs[T]) SelectAt(index int) {
	if index >= 0 && index < t.Len() && index != t.active {
		t.active = index
		t.selection = nextSelection.Add(1)
	}
}

func (t *Tabs[T]) Append(items ...T) {
	prior := t.Current()
	t.items = append(slices.Clip(t.items), items...)
	t.changedFrom(prior)
}

func (t *Tabs[T]) Replace(index int, item T) {
	prior := t.Current()
	next := slices.Clone(t.items)
	next[index] = item
	t.items = next
	t.changedFrom(prior)
}

// Reopen restores a closed tab at its former position and selects it.
func (t *Tabs[T]) Reopen(index int, item T) {
	prior := t.Current()
	t.items = slices.Insert(slices.Clip(t.items), index, item)
	t.active = index
	t.changedFrom(prior)
}

type CloseSelection bool

const (
	SelectPrevious CloseSelection = false
	SelectNext     CloseSelection = true
)

// Closing the active page prefers its previous neighbor. At repository level
// the next neighbor is preferred. Closing a background tab preserves focus.
func (t *Tabs[T]) CloseAt(index int, fallback CloseSelection) {
	prior := t.Current()
	next := make([]T, 0, len(t.items)-1)
	next = append(next, t.items[:index]...)
	next = append(next, t.items[index+1:]...)
	switch {
	case index < t.active:
		t.active--
	case index == t.active && fallback == SelectPrevious:
		t.active = max(0, index-1)
	case index == t.active:
		t.active = max(0, min(index, len(next)-1))
	}
	t.items = next
	t.changedFrom(prior)
}
