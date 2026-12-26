package workspace

import (
	"maps"
	"slices"
)

// Session is the data needed to keep a repository's reading across startup.
// The host owns the flat record shared by the page features. Detached must
// return an independent value, including inputs, visits and closed pages.
type Session[S any] interface {
	Location() string
	Source() string
	Detached() S
}

// State tracks the startup order, saved focus and locations still being
// discovered. Completing a read does not discard its saved reading. A manual
// catalog reopen may need that reading after the startup queue has drained.
type State[S Session[S]] struct {
	records   []S
	pending   map[string]bool
	active    string
	navigated bool
}

func Start[S Session[S]](records []S, active string) State[S] {
	s := State[S]{}.WithSessions(records).WithActive(active)
	return s.WithPending(s.Paths()...)
}

func detached[S Session[S]](records []S) []S {
	if records == nil {
		return nil
	}
	out := make([]S, len(records))
	for i, v := range records {
		out[i] = v.Detached()
	}
	return out
}
func (s State[S]) WithSessions(records []S) State[S] { s.records = detached(records); return s }
func (s State[S]) Sessions() []S                     { return detached(s.records) }
func (s State[S]) Paths() []string {
	var out []string
	for _, v := range s.records {
		out = append(out, v.Location())
	}
	return out
}
func (s State[S]) Active() string                      { return s.active }
func (s State[S]) WithActive(location string) State[S] { s.active = location; return s }
func (s State[S]) Navigated() bool                     { return s.navigated }

// Steered preserves a newer navigation choice while restored repositories
// are still opening. A startup without an active destination does not steer.
func (s State[S]) Steered() State[S] {
	if s.PendingCount() > 0 && s.active != "" {
		s.navigated = true
		s.active = ""
	}
	return s
}
func (s State[S]) ResetNavigation() State[S] { s.navigated = false; return s }

func (s State[S]) WithPending(paths ...string) State[S] {
	s.pending = make(map[string]bool, len(paths))
	for _, path := range paths {
		s.pending[path] = true
	}
	return s
}
func (s State[S]) PendingCount() int            { return len(s.pending) }
func (s State[S]) Pending(location string) bool { return s.pending[location] }
func (s State[S]) Done(paths ...string) State[S] {
	if !slices.ContainsFunc(paths, s.Pending) {
		return s
	}
	s.pending = maps.Clone(s.pending)
	for _, path := range paths {
		delete(s.pending, path)
	}
	return s
}

// ForPath keeps order for legacy or duplicate identities. Catalog resolution
// decides which of these entries still names the discovered repository.
func (s State[S]) ForPath(path string) []S {
	var out []S
	for _, v := range s.records {
		if v.Location() == path {
			out = append(out, v.Detached())
		}
	}
	return out
}
func (s State[S]) First(path string) (S, bool) {
	for _, v := range s.records {
		if v.Location() == path {
			return v.Detached(), true
		}
	}
	var zero S
	return zero, false
}

// Remaining returns one pending reading per location in original order,
// excluding any open or unavailable tabs already captured by the caller.
func (s State[S]) Remaining(open []S) []S {
	if len(s.pending) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(open))
	for _, v := range open {
		seen[v.Location()] = true
	}
	var out []S
	for _, v := range s.records {
		path := v.Location()
		if s.Pending(path) && !seen[path] {
			out = append(out, v.Detached())
			seen[path] = true
		}
	}
	return out
}

// Remember replaces the first stable source match, falling back to path
// only for a record which did not carry a source identity.
func (s State[S]) Remember(v S) State[S] {
	source := v.Source()
	for i, old := range s.records {
		if source != "" && old.Source() == source || source == "" && old.Location() == v.Location() {
			s.records = slices.Clone(s.records)
			s.records[i] = v.Detached()
			return s
		}
	}
	s.records = append(slices.Clip(s.records), v.Detached())
	return s
}

// Offline keeps an unavailable reading and its status. A retry may
// update the displayed error without replacing this tab's identity.
type Offline[S Session[S]] struct {
	record *S
	reason string
}

func Unavailable[S Session[S]](v S) Offline[S] {
	data := v.Detached()
	return Offline[S]{record: &data}
}
func (o Offline[S]) Present() bool { return o.record != nil }
func (o Offline[S]) Source() string {
	if o.record == nil {
		return ""
	}
	return (*o.record).Source()
}
func (o Offline[S]) Snapshot() S {
	if o.record == nil {
		var zero S
		return zero
	}
	return (*o.record).Detached()
}

func (o Offline[S]) Reason() string                      { return o.reason }
func (o Offline[S]) WithReason(reason string) Offline[S] { o.reason = reason; return o }

// SameRecord tests the placeholder lifetime, independently of retry errors.
func (o Offline[S]) SameRecord(other Offline[S]) bool { return o.record == other.record }
