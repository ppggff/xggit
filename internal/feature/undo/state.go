// Package undo owns the two stacks of a repository. A record is created by
// the feature that committed a change. Looking at it never replays an action.
package undo

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"xggit/internal/cmdkernel"
)

const (
	Capacity        = 50
	PayloadLimit    = 256 << 10
	ProvenanceLimit = 4 << 10
)

// Record keeps the snapshot type private to its owner. InversePayload is
// the stable v2 identity, while SavedEntry also includes observational links.
type Record[T any] interface {
	Detached() T
	Metadata() Metadata
	WithMetadata(Metadata) T
	InversePayload() any
	SavedEntry() any
}

type Metadata struct {
	ID, Kind       string
	Origin, Latest *Reference
	Group          *Group
}

type State[T Record[T]] struct {
	past, future []T
}

type Saved[T any] struct{ Undo, Redo []T }

func detached[T Record[T]](values []T) []T {
	values = slices.Clone(values)
	for i, v := range values {
		values[i] = v.Detached()
	}
	return values
}

// Restore takes already decoded records. The decoder checks the registered
// payload kind and proof of origin before an entry reaches the live stack.
func Restore[T Record[T]](stored Saved[T]) State[T] {
	return State[T]{past: detached(stored.Undo), future: detached(stored.Redo)}
}
func (s State[T]) Save() Saved[T] { return Saved[T]{s.Entries(false), s.Entries(true)} }
func (s State[T]) stack(redo bool) []T {
	if redo {
		return s.future
	}
	return s.past
}
func (s State[T]) Len(redo bool) int         { return len(s.stack(redo)) }
func (s State[T]) Entries(redo bool) []T     { return detached(s.stack(redo)) }
func (s State[T]) At(redo bool, index int) T { return s.stack(redo)[index].Detached() }
func (s State[T]) Top(redo bool) (T, bool) {
	if n := s.Len(redo); n != 0 {
		return s.At(redo, n-1), true
	}
	var empty T
	return empty, false
}

// Push cuts the redo branch even when a published change is too large to keep.
// A partially evicted group stops being a group on both sides of the cursor.
func (s State[T]) Push(c T) (State[T], bool) {
	s = s.withoutGroups(s.future)
	s.future = nil
	if !Fits(c) {
		return s, false
	}
	s.past = append(slices.Clip(s.past), c.Detached())
	if count := len(s.past) - Capacity; count > 0 {
		s = s.withoutGroups(s.past[:count])
		s.past = slices.Clone(s.past[count:])
	}
	return s, true
}

// Move is prepared after the endpoint guard. The caller installs this value
// in the same commit as the feature change and publishes its receipt later.
func (s State[T]) Move(redo bool, entry T) State[T] {
	from, to := s.stack(redo), s.stack(!redo)
	from = slices.Clone(from[:len(from)-1])
	to = append(slices.Clip(to), entry.Detached())
	if redo {
		return State[T]{past: to, future: from}
	}
	return State[T]{past: from, future: to}
}

func (s State[T]) Matches(redo bool, entry T) bool {
	stack := s.stack(redo)
	if len(stack) == 0 {
		return false
	}
	top := stack[len(stack)-1]
	return SamePayload(top, entry) && SameGroup(top.Metadata().Group, entry.Metadata().Group)
}

// Linked attaches a receipt only to the exact top that was just installed.
func (s State[T]) Linked(future bool, id, kind string, ref Reference) State[T] {
	stack := s.stack(future)
	i := len(stack) - 1
	if i < 0 {
		return s
	}
	top := stack[i]
	m := top.Metadata()
	if m.ID != id || m.Kind != kind || ref.PayloadKey != Key(top) {
		return s
	}
	m.Latest = &ref
	next := slices.Clone(stack)
	next[i] = top.WithMetadata(m)
	if future {
		s.future = next
	} else {
		s.past = next
	}
	return s
}

type Summary struct {
	NextUndo *Entry `json:"nextUndo,omitempty"`
	NextRedo *Entry `json:"nextRedo,omitempty"`
	Past     int    `json:"pastCount"`
	Future   int    `json:"futureCount"`
	Busy     bool   `json:"busy"`
	Digest   string `json:"digest"`
	Token    string `json:"token"`
}

func (s State[T]) Summary(busy bool) Summary {
	out := Summary{Past: len(s.past), Future: len(s.future), Busy: busy}
	var values []any
	var undoRemaining, redoRemaining int
	if out.Past > 0 {
		values = append(values, s.past[out.Past-1].SavedEntry())
		out.NextUndo = Describe(s.past)
		undoRemaining = out.NextUndo.GroupRemaining
	}
	if out.Future > 0 {
		values = append(values, s.future[out.Future-1].SavedEntry())
		out.NextRedo = Describe(s.future)
		redoRemaining = out.NextRedo.GroupRemaining
	}
	data, _ := json.Marshal(append(values, undoRemaining, redoRemaining))
	out.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	return out
}

func (v Summary) WithToken(run, repository string, epoch, generation uint64) Summary {
	v.Token = cmdkernel.Key([]any{run, repository, epoch, generation, v.Digest, v.Busy})
	return v
}

type Group struct {
	Root       string `json:"root"`
	Definition string `json:"definition"`
	Revision   uint64 `json:"revision"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
}

func ValidGroup(g *Group) bool {
	return g == nil || Identity(g.Root, 80) && strings.HasPrefix(g.Definition, "user.") && Identity(g.Definition, 80) && g.Revision > 0 && len(g.Name) <= 128 && g.Count > 0 && g.Count <= Capacity
}
func SameGroup(a, b *Group) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func CloneGroup(g *Group) *Group {
	if g == nil {
		return nil
	}
	v := *g
	return &v
}

// Seal accepts a complete, contiguous sequence prefix with origin receipts.
func (s State[T]) Seal(ids []string, g Group) State[T] {
	n := len(ids)
	if n == 0 || n > Capacity || n > len(s.past) || g.Count != n {
		return s
	}
	first := len(s.past) - n
	for i, c := range s.past[first:] {
		m := c.Metadata()
		if m.ID != ids[i] || m.Origin == nil {
			return s
		}
	}
	s.past = slices.Clone(s.past)
	for i := first; i < len(s.past); i++ {
		item := s.past[i]
		m := item.Metadata()
		m.Group = CloneGroup(&g)
		s.past[i] = item.WithMetadata(m)
	}
	return s
}

func (s State[T]) withoutGroups(discarded []T) State[T] {
	var roots map[string]bool
	for _, c := range discarded {
		if g := c.Metadata().Group; g != nil {
			if roots == nil {
				roots = map[string]bool{}
			}
			roots[g.Root] = true
		}
	}
	return s.clearGroups(roots)
}
func (s State[T]) clearGroups(roots map[string]bool) State[T] {
	if len(roots) == 0 {
		return s
	}
	clear := func(stack []T) []T {
		var next []T
		for i, c := range stack {
			m := c.Metadata()
			if m.Group == nil || !roots[m.Group.Root] {
				continue
			}
			if next == nil {
				next = slices.Clone(stack)
			}
			m.Group = nil
			next[i] = c.WithMetadata(m)
		}
		if next != nil {
			return next
		}
		return stack
	}
	return State[T]{clear(s.past), clear(s.future)}
}
func (s State[T]) Normalized() State[T] {
	counts := map[string]int{}
	groups := map[string]Group{}
	bad := map[string]bool{}
	for _, stack := range [][]T{s.past, s.future} {
		for _, c := range stack {
			g := c.Metadata().Group
			if g == nil {
				continue
			}
			if old, ok := groups[g.Root]; ok && old != *g {
				bad[g.Root] = true
			}
			groups[g.Root] = *g
			counts[g.Root]++
		}
	}
	for root, g := range groups {
		if counts[root] != g.Count {
			bad[root] = true
		}
	}
	return s.clearGroups(bad)
}

// GroupRemaining counts the contiguous part on this side of the cursor.
func (s State[T]) GroupRemaining(redo bool) int { return groupRemaining(s.stack(redo)) }

// GroupEntries returns a frozen execution plan starting at the current top.
// A legacy entry without a group is handled as one ordinary command.
func (s State[T]) GroupEntries(redo bool) []T {
	n := min(Capacity, s.GroupRemaining(redo))
	if n == 0 {
		return nil
	}
	xs := s.stack(redo)
	plan := detached(xs[len(xs)-n:])
	slices.Reverse(plan)
	return plan
}

// Next rejects a concurrent command before inspecting the endpoint. The
// registered owner must still check that its live target has not changed.
func (s State[T]) Next(redo, busy bool) (T, string) {
	if busy {
		var zero T
		return zero, "正在恢复筛选…"
	}
	c, ok := s.Top(redo)
	if !ok {
		return c, "没有可撤销的操作"
	}
	if !Fits(c) {
		return c, "逆向载荷无效或不支持"
	}
	return c, ""
}
