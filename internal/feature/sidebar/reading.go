package sidebar

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
	"xggit/internal/stdwidgets"
)

// Reading is the current native position, effective cursor and pending
// reveal. Only the list position is part of a durable checkpoint.
type Reading struct {
	position        stdwidgets.ListPosition
	version, serial uint64
	index, cursor   int
}

func (r Reading) Position() stdwidgets.ListPosition          { return r.position }
func (r Reading) Version() uint64                            { return r.version }
func (r Reading) Serial() uint64                             { return r.serial }
func (r Reading) Index() int                                 { return r.index }
func (r Reading) Cursor() int                                { return r.cursor }
func (r Reading) At(p stdwidgets.ListPosition) Reading       { r.position = p; return r }
func (r Reading) Restored(p stdwidgets.ListPosition) Reading { r.position = p; r.version++; return r }
func (r Reading) Showing(i int) Reading                      { r.cursor = i; return r }
func (r Reading) Revealing(i int) Reading                    { r.index = i; r.serial++; return r }

// Checkpoint is the complete, flat AppPageSidebar record. Only Position
// belongs to reading geometry, so it stays out of the command intent.
type Checkpoint struct {
	Filter, Sort, Mode, Cursor string
	Collapsed, FilterCollapsed map[string]bool
	GroupSort                  map[string]Order
	Position                   stdwidgets.ListPosition
}

func (s State) Checkpoint(r Reading) *Checkpoint {
	c := s.Save()
	return &Checkpoint{c.Filter, c.Sort, c.Mode, c.Cursor, c.Collapsed, c.FilterCollapsed, c.GroupSort, r.Position()}
}

func (c Checkpoint) controls() Saved {
	return Saved{c.Filter, c.Sort, c.Mode, c.Cursor, c.Collapsed, c.FilterCollapsed, c.GroupSort}
}
func (c Checkpoint) Install(r Reading) (State, Reading) {
	return Restore(c.controls()), r.Restored(c.Position)
}
func SameIntent(a, b *Checkpoint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return reflect.DeepEqual(a.controls(), b.controls())
}

type restoredSidebar struct {
	state   State
	reading Reading
}

func restoreCheckpoint(v Checkpoint) restoredSidebar {
	state, reading := v.Install(Reading{})
	return restoredSidebar{state, reading}
}
func (s restoredSidebar) Save() Checkpoint { return *s.state.Checkpoint(s.reading) }

// Membership is a derived reading of the applied history scope. A missing
// map and a successful read with no visible references have different meaning.
type Membership struct {
	key  string
	refs map[string]bool
	wait readwait.Wait
}

func (m Membership) Key() string                                 { return m.key }
func (m Membership) Visible() map[string]bool                    { return maps.Clone(m.refs) }
func (m Membership) Allows(target string) bool                   { return m.refs == nil || m.refs[target] }
func (m Membership) Invalidated() Membership                     { m.key = ""; m.wait.Clear(); return m }
func (m Membership) WithVisible(refs map[string]bool) Membership { m.refs = maps.Clone(refs); return m }
func StartMembership(key string, generation uint64) Membership {
	m := Membership{key: key}
	m.wait.Begin(generation)
	return m
}
func (m Membership) Reading(key string, generation uint64) bool {
	return key != "" && m.key == key && m.wait.Reading(generation)
}
func (m Membership) Delivered(generation uint64, refs map[string]bool, err error) Membership {
	if !m.wait.Reading(generation) {
		return m
	}
	m.wait.Clear()
	if err == nil {
		m = m.WithVisible(refs)
	}
	return m
}

type ReferenceRead struct {
	query gitread.Query
	refs  []gitread.Ref
}

func FullScope(q gitread.Query) gitread.Query { q.Skip, q.Limit = 0, 0; return q }
func ReadReferences(q gitread.Query, refs []gitread.Ref) ReferenceRead {
	return ReferenceRead{q.Whole(), slices.Clone(refs)}
}
func (input ReferenceRead) Read(ctx context.Context, repo *gitread.Repo) (map[string]bool, error) {
	return repo.HistoryReferences(ctx, input.query, input.refs)
}
