package cmdexec

import (
	"iter"
	"maps"
	"slices"
)

// Executions is the window's index of admitted requests. Entries remain live
// while the original command runs. Admission is monotonic within this run and
// never restored from the workspace.
type Executions struct {
	admission uint64
	entries   map[string]*Execution
	order     []string
}

// Remember removes the oldest completed entry first. A busy window can
// temporarily hold more than 100 requests, all of which remain queryable.
func (r *Executions) Remember(e *Execution) {
	r.admission++
	e.Admission = r.admission
	if r.entries == nil {
		r.entries = make(map[string]*Execution)
	}
	r.entries[e.Result.RequestID] = e
	r.order = append(r.order, e.Result.RequestID)
	for len(r.order) > 100 {
		removed := false
		for i, id := range r.order {
			if old := r.entries[id]; old != nil && !old.Kernel.Running() {
				delete(r.entries, id)
				r.order = slices.Delete(r.order, i, i+1)
				removed = true
				break
			}
		}
		if !removed {
			break
		}
	}
}

func (r Executions) Admission() uint64                  { return r.admission }
func (r Executions) Execution(id string) *Execution     { return r.entries[id] }
func (r Executions) All() iter.Seq2[string, *Execution] { return maps.All(r.entries) }
func (r Executions) Count() int                         { return len(r.entries) }
func (r Executions) Len() int                           { return len(r.order) }
func (r Executions) RequestID(i int) string             { return r.order[i] }
func (r Executions) LatestID() string                   { return r.order[len(r.order)-1] }
func (r Executions) RequestIDs() []string               { return slices.Clone(r.order) }
