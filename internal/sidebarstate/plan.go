// Package sidebarstate prepares detached sidebar state changes without UI or executors.
package sidebarstate

import (
	"fmt"
	"maps"
	"slices"
)

// Rows are detached values from the owning repository projection. Both visible
// rows and the full set of projected containers are prepared before admission.
type Row struct {
	Key, Target string
	Container   bool
}
type Snapshot struct {
	Rows, Containers []Row
	Cursor           string
	Closed           map[string]bool
}
type Request struct {
	Direction, Target string
	Expanded          bool
	All               bool
}
type Plan struct {
	Cursor                          string
	Index                           int
	Closed                          map[string]bool
	CursorChanged, ExpansionChanged bool
}

// Prepare owns every returned map. It plans no Git, focus or navigation action.
// Leaf activation must have an explicit formal owner elsewhere in the registry.
func Prepare(s Snapshot, r Request) (Plan, error) {
	seen := map[string]bool{}
	for _, row := range s.Rows {
		if row.Key == "" || seen[row.Key] || row.Container && row.Target == "" {
			return Plan{}, fmt.Errorf("invalid sidebar row projection")
		}
		seen[row.Key] = true
	}
	p := Plan{Closed: maps.Clone(s.Closed), Index: -1}
	if len(s.Rows) > 0 && s.Cursor != "" {
		p.Index = slices.IndexFunc(s.Rows, func(row Row) bool { return row.Key == s.Cursor })
		if p.Index < 0 {
			p.Index = 0
		}
		p.Cursor = s.Rows[p.Index].Key
	}
	if r.Target != "" {
		at := slices.IndexFunc(s.Rows, func(row Row) bool { return row.Key == r.Target })
		if at < 0 {
			return Plan{}, fmt.Errorf("sidebar row is no longer visible")
		}
		p.Index, p.Cursor = at, r.Target
	}
	set := func(row Row, expanded bool) {
		if p.Closed[row.Target] == !expanded {
			return
		}
		if p.Closed == nil {
			p.Closed = map[string]bool{}
		}
		p.Closed[row.Target] = !expanded
		p.ExpansionChanged = true
	}
	if r.All {
		if r.Target != "" || r.Direction != "" {
			return Plan{}, fmt.Errorf("invalid bulk expansion")
		}
		for _, row := range s.Containers {
			if !row.Container || row.Key == "" || row.Target == "" {
				return Plan{}, fmt.Errorf("invalid container projection")
			}
			set(row, r.Expanded)
		}
	} else {
		switch r.Direction {
		case "next", "previous":
			if len(s.Rows) > 0 {
				delta := 1
				if r.Direction == "previous" {
					delta = -1
				}
				p.Index = max(0, min(len(s.Rows)-1, p.Index+delta))
				p.Cursor = s.Rows[p.Index].Key
			}
		case "activate", "open", "close", "expand":
			if p.Index < 0 {
				return Plan{}, fmt.Errorf("sidebar selection is empty")
			}
			row := s.Rows[p.Index]
			if r.Direction == "activate" && !row.Container {
				return Plan{}, fmt.Errorf("leaf activation requires a formal navigation handler")
			}
			if r.Direction == "expand" && (!row.Container) {
				return Plan{}, fmt.Errorf("directory expansion requires a container")
			}
			if row.Container {
				expanded := !p.Closed[row.Target]
				switch r.Direction {
				case "activate":
					expanded = p.Closed[row.Target]
				case "open":
					expanded = true
				case "close":
					expanded = false
				case "expand":
					expanded = r.Expanded
				}
				set(row, expanded)
			}
		default:
			return Plan{}, fmt.Errorf("unknown sidebar intention")
		}
	}
	p.CursorChanged = p.Cursor != s.Cursor
	return p, nil
}
