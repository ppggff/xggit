// Package rowset is the set of rows a list has chosen or opened. Its revision
// tells whether the set changed since a command, a frame or a read looked at it.
package rowset

import (
	"cmp"
	"iter"
	"maps"
	"slices"
)

// Set is the published choice. Native controls edit a candidate of their own.
type Set[K cmp.Ordered] struct {
	keys     map[K]struct{}
	revision uint64
}

func (s Set[K]) Has(k K) bool     { _, ok := s.keys[k]; return ok }
func (s Set[K]) Len() int         { return len(s.keys) }
func (s Set[K]) Revision() uint64 { return s.revision }

// All returns the keys in no order.
func (s Set[K]) All() iter.Seq[K] { return maps.Keys(s.keys) }

func (s Set[K]) Sorted() []K { return slices.Sorted(s.All()) }

// Is reports whether the set holds exactly these keys. Callers give each
// key once.
func (s Set[K]) Is(keys []K) bool {
	return len(keys) == s.Len() && !slices.ContainsFunc(keys, func(k K) bool { return !s.Has(k) })
}

func (s *Set[K]) Add(k K) {
	if s.Has(k) {
		return
	}
	if s.keys == nil {
		s.keys = map[K]struct{}{}
	}
	s.keys[k] = struct{}{}
	s.revision++
}

func (s *Set[K]) Remove(k K) {
	if s.Has(k) {
		delete(s.keys, k)
		s.revision++
	}
}

func (s *Set[K]) Clear() {
	if s.Len() > 0 {
		clear(s.keys)
		s.revision++
	}
}

// Replace counts as one change, and as none when the keys are the same.
func (s *Set[K]) Replace(keys []K) {
	if s.Is(keys) {
		return
	}
	s.keys = make(map[K]struct{}, len(keys))
	for _, k := range keys {
		s.keys[k] = struct{}{}
	}
	s.revision++
}

// Edited returns the set after a change, and leaves this one as it is. The
// revision goes on from here.
func (s Set[K]) Edited(change func(*Set[K])) Set[K] {
	next := Set[K]{keys: maps.Clone(s.keys), revision: s.revision}
	change(&next)
	return next
}

// Clone is a new set with the same keys; it counts its own changes.
func (s Set[K]) Clone() Set[K] {
	return Set[K]{keys: maps.Clone(s.keys), revision: uint64(s.Len())}
}
