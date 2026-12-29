package workspace

import (
	"iter"

	"xggit/internal/gitread"
)

// OpenReading distinguishes restoring tabs from recording a new visit.
// A manual retry still records a visit, even when it restores a failed tab.
// The slice holds zero or one detached session for the install transaction.
type OpenReading[S any] struct {
	Snapshots           []S
	Restoring, Remember bool
}

func RequestedReading[S Session[S], T any](state State[S], path string, items iter.Seq2[int, T], describe func(T) (*gitread.Repo, Offline[S])) OpenReading[S] {
	automatic := state.Pending(path)
	result := OpenReading[S]{Restoring: automatic, Remember: !automatic}
	for _, item := range items {
		repo, offline := describe(item)
		if offline.Present() && repo.Location() == path {
			result.Snapshots = []S{offline.Snapshot()}
			result.Restoring = true
			return result
		}
	}
	if v, ok := state.First(path); ok {
		result.Snapshots = []S{v}
	}
	return result
}

// The owner checks the originating dialog even when no saved tab exists.
// A replaced dialog must still cancel the task. No live state is read by
// the worker that prepares this continuation.
func (v OpenReading[S]) Failure(err error, dialog bool, gone func() bool, install func(S, error)) (func(), error) {
	if !dialog && len(v.Snapshots) == 0 {
		return nil, err
	}
	return func() {
		if dialog && gone() {
			return
		}
		if len(v.Snapshots) != 0 {
			install(v.Snapshots[0], err)
		}
	}, err
}

// A page-addressed retry follows its own visible placeholder. Other
// requests must retain foreground continuity. Only a metadata refresh of
// the same live checkout can keep the editor in place during activation.
func (d Discovery[S]) CommandFocus(id string, current S, continuous, samePage bool, visible func() bool) (activate, handoff bool) {
	var none S
	if id == "page.refresh" {
		activate = visible()
	} else {
		activate = continuous && current == d.Foreground && (current == none || samePage)
	}
	if !activate {
		return false, false
	}
	if d.Restoring || d.Foreground == none {
		return true, true
	}
	prior, offline := d.Describe(d.Foreground)
	return true, offline || prior.Identity() != d.Repo.Identity() || prior.Path != d.Repo.Path
}
