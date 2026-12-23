// Package sidebar holds how one page shows its sidebar.
package sidebar

import (
	"encoding/json"
	"maps"
	"slices"
)

// Order is how the rows of one group are sorted.
type Order struct {
	Order                      string
	FoldersFirst, StarredFirst bool
}

// State is what the user chose for a page's sidebar. Methods named With return
// a changed copy; a State never changes and never lends out its maps.
type State struct {
	filter, sort, mode, cursor string
	collapsed, filterCollapsed map[string]bool // nil until the defaults apply
	orders                     map[string]Order
}

// Saved is the form kept in the workspace file.
type Saved struct {
	Filter, Sort, Mode, Cursor string
	Collapsed, FilterCollapsed map[string]bool
	GroupSort                  map[string]Order
}

func Restore(v Saved) State {
	return State{v.Filter, v.Sort, v.Mode, v.Cursor, maps.Clone(v.Collapsed), maps.Clone(v.FilterCollapsed), maps.Clone(v.GroupSort)}
}

func (s State) Save() Saved {
	return Saved{s.filter, s.sort, s.mode, s.cursor, maps.Clone(s.collapsed), maps.Clone(s.filterCollapsed), maps.Clone(s.orders)}
}

// MarshalJSON lets a digest of values that include a State depend on all of it.
func (s State) MarshalJSON() ([]byte, error) {
	return json.Marshal(Saved{s.filter, s.sort, s.mode, s.cursor, s.collapsed, s.filterCollapsed, s.orders})
}

func (s State) Filter() string { return s.filter }
func (s State) Sort() string   { return s.sort }
func (s State) Mode() string   { return s.mode }
func (s State) Cursor() string { return s.cursor } // key of the selected row

func (s State) WithFilter(v string) State { s.filter = v; return s }
func (s State) WithSort(v string) State   { s.sort = v; return s }
func (s State) WithMode(v string) State   { s.mode = v; return s }
func (s State) WithCursor(v string) State { s.cursor = v; return s }

// Collapsed lists the groups and folders with a recorded state; true is closed.
func (s State) Collapsed() map[string]bool { return maps.Clone(s.collapsed) }

// FilterCollapsed is the same while a filter is typed.
func (s State) FilterCollapsed() map[string]bool { return maps.Clone(s.filterCollapsed) }

func (s State) WithCollapsed(v map[string]bool) State {
	s.collapsed = maps.Clone(v)
	return s
}

func (s State) WithFilterCollapsed(v map[string]bool) State {
	s.filterCollapsed = maps.Clone(v)
	return s
}

// Closed reports whether a group is closed in the list now shown.
func (s State) Closed(key string) bool { return s.shown()[key] }

func (s State) shown() map[string]bool {
	if s.filter != "" {
		return s.filterCollapsed
	}
	return s.collapsed
}

// WithClosed records whether a group is closed in the list shown without a filter.
func (s State) WithClosed(key string, closed bool) State {
	s.collapsed = maps.Clone(s.collapsed)
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}
	s.collapsed[key] = closed
	return s
}

// WithDefaults records the first state of a page's groups.
func (s State) WithDefaults() State {
	if s.collapsed == nil {
		s.collapsed = map[string]bool{"最近": true, "BRANCHES": true, "TAGS": true, "REMOTES": true}
	}
	return s
}

// Recorded reports whether a group has a state in the list without a filter.
func (s State) Recorded(key string) bool {
	_, ok := s.collapsed[key]
	return ok
}

// WithGroups closes the groups seen for the first time.
func (s State) WithGroups(keys []string) State {
	keys = slices.DeleteFunc(slices.Clone(keys), s.Recorded)
	if len(keys) == 0 {
		return s
	}
	s.collapsed = maps.Clone(s.collapsed)
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}
	for _, key := range keys {
		s.collapsed[key] = true
	}
	return s
}

// Orders lists the groups with an order of their own.
func (s State) Orders() map[string]Order { return maps.Clone(s.orders) }

func (s State) Order(group string) (Order, bool) {
	v, ok := s.orders[group]
	return v, ok
}

func (s State) WithOrder(group string, v Order) State {
	s.orders = maps.Clone(s.orders)
	if s.orders == nil {
		s.orders = map[string]Order{}
	}
	s.orders[group] = v
	return s
}

func (s State) WithoutOrder(group string) State {
	s.orders = maps.Clone(s.orders)
	delete(s.orders, group)
	return s
}

func (s State) WithOrders(v map[string]Order) State {
	s.orders = maps.Clone(v)
	return s
}
