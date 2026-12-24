package operations

import (
	"fmt"
	"slices"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
	"xggit/internal/operationsview"
)

// Engine is the operation history: what the user has chosen, the records as
// they were last read, and what the component shows.
type Engine struct {
	State State

	records  []operation.Record // of the store, as they were last read
	store    *operation.Store
	revision uint64

	mounted Component
	scene   string // of the frame that the component has drawn
	undone  undone
}

// Component draws the window and reports where the list stands.
type Component interface {
	Reading() (scene string, reading operationsview.Reading, ok bool)
}

// undone is a step back or forward that was made in this window. It is shown
// until something else happens.
type undone struct{ label, token string }

// Refresh reads the records again if there are others. The store hands out a
// new copy each time.
func (l *Engine) Refresh(h Host) {
	store := h.Store()
	if revision := store.Revision(); l.store != store || l.revision != revision {
		l.records, l.store, l.revision = store.Snapshot(), store, revision
	}
}

// Restore takes over a saved state. A record that is no longer retained is not
// opened again.
func (l *Engine) Restore(h Host, v SavedHistory) {
	l.State = l.State.restored(v)
	if _, ok := retained(h, l.State.expanded); !ok {
		l.State = l.State.withExpanded("")
	}
	if l.State.open {
		l.Refresh(h)
	}
}

// Save is the state with the list where the user has left it.
func (l *Engine) Save(h Host) SavedHistory { return l.State.withPosition(l.reading(h).Position).Save() }

func retained(h Host, id string) (operation.Record, bool) {
	if id != "" {
		for _, r := range h.Store().Snapshot() {
			if r.ID == id {
				return r, true
			}
		}
	}
	return operation.Record{}, false
}

// Retained finds a record that the store still has.
func (l *Engine) Retained(h Host, id string) (operation.Record, bool) { return retained(h, id) }

// Listed finds a record that the window has shown.
func (l *Engine) Listed(id string) (operation.Record, bool) {
	i := slices.IndexFunc(l.records, func(r operation.Record) bool { return r.ID == id })
	if i < 0 {
		return operation.Record{}, false
	}
	return l.records[i], true
}

// Names are the first of the records that the window has shown, oldest first.
func (l *Engine) Names(limit int) []string {
	out := []string{}
	for _, r := range l.records[:min(limit, len(l.records))] {
		out = append(out, r.ID)
	}
	return out
}

func (s State) keeps(r operation.Record) bool {
	switch s.Result() {
	case abnormal:
		return r.Status == "failed" || r.Status == "partial" || r.Status == "interrupted"
	case running:
		return r.Status == "running"
	case canceled:
		return r.Status == "canceled"
	}
	return true
}

// visible lists the records that meet the conditions, latest first.
func (l *Engine) visible(h Host) []operation.Record {
	var out []operation.Record
	needle, here := strings.ToLower(strings.TrimSpace(l.State.query)), h.Repository()
	for _, r := range slices.Backward(l.records) {
		if !l.State.keeps(r) || l.State.here && r.RepositoryPath != here || needle != "" && !strings.Contains(searched(r, h.Text), needle) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// Token names what the window shows. It changes with every record.
func (l *Engine) Token(h Host) string {
	here, store := "", h.Store()
	if l.State.here {
		here = h.Repository()
	}
	return fmt.Sprintf("operations:%s:%d:%p:%d:%s:%s", h.Run(), l.State.session, store, store.Revision(), l.State.key(), cmdkernel.Key(here))
}
