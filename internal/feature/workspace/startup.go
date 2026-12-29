package workspace

import (
	"iter"

	"xggit/internal/gitread"
)

// Queue keeps pending reads when explicit paths were provided. With no
// explicit arguments, the saved list replaces the previous startup state.
func (s State[S]) Queue(paths []string, records []S, active string) (State[S], []string) {
	if len(paths) != 0 {
		return s.ResetNavigation(), append([]string(nil), paths...)
	}
	s = Start(records, active)
	return s, s.Paths()
}

// Opening describes one step. An empty path in the input still denotes
// one queued argument. Focus is consumed even when the tab is absent.
type Opening struct {
	Read  bool
	Path  string
	Focus string
}

func (s State[S]) Next(queued []string, closing, busy bool) (Opening, []string, bool) {
	if closing || busy {
		return Opening{}, queued, false
	}
	if len(queued) > 0 {
		return Opening{Read: true, Path: queued[0]}, queued[1:], true
	}
	return Opening{Focus: s.active}, queued, true
}

// Called after dispatch: the read may already have started or completed.
func (s State[S]) AfterOpen(step Opening, remaining int, busy bool) State[S] {
	if step.Focus != "" {
		s = s.WithActive("")
	}
	if remaining == 0 && !busy {
		s = s.ResetNavigation()
	}
	return s
}

func (s State[S]) Captured(open []S, preferred string, front *string) ([]S, string) {
	open = append(open, s.Remaining(open)...)
	if front != nil {
		return open, *front
	}
	if !s.Pending(preferred) {
		preferred = ""
	}
	return open, preferred
}

// FirstOffline only considers unavailable tabs. An open worktree with
// the same path must never lose its existing live reading.
func FirstOffline[T any](path string, items iter.Seq2[int, T], lookup func(T) (string, bool)) (T, bool) {
	for _, t := range items {
		if location, offline := lookup(t); offline && location == path {
			return t, true
		}
	}
	var zero T
	return zero, false
}
func Placeholder(path string) *gitread.Repo {
	r := gitread.Placeholder(path)
	r.Bare = true
	return r
}

// A startup read may take focus only while the original foreground
// instance, page and their continuous selection still agree.
func StartupFocus[S, P comparable](navigated, continuous bool, foreground, current S, origin P, active func(S) P) bool {
	var none S
	return !navigated && continuous && current == foreground && (current == none || active(current) == origin)
}

// Discovery describes a completed read during owner-thread publication.
// Session identity is opaque. Describe only supplies its repository and
// whether the session is an unavailable placeholder.
type Discovery[S comparable] struct {
	Repo       *gitread.Repo
	Restoring  bool
	Foreground S
	Describe   func(S) (*gitread.Repo, bool)
}

type Arrival[S comparable] struct {
	Existing                S
	SwitchWorktree, Blocked bool
	// Activation is the checkout that belongs on the command receipt.
	// Switching in the background only dispatches the separate worktree read.
	Activation *gitread.Repo
}

// ArrivalFor reuses an already open checkout only for a new request.
// A background read must not replace a main page that has since taken focus.
func (d Discovery[S]) ArrivalFor(activate bool, current S, all iter.Seq2[int, S], mainActive func(S) bool) Arrival[S] {
	if d.Restoring {
		return Arrival[S]{}
	}
	for _, old := range all {
		prior, offline := d.Describe(old)
		if offline || prior.Identity() != d.Repo.Identity() {
			continue
		}
		plan := Arrival[S]{Existing: old, SwitchWorktree: prior.Path != d.Repo.Path}
		switch {
		case !plan.SwitchWorktree:
			plan.Activation = d.Repo
		case activate:
			plan.Activation = prior
		default:
			plan.Blocked = mainActive(old) && (d.Foreground == old || current == old)
		}
		return plan
	}
	return Arrival[S]{}
}

// A restored session coalesces other readings of the same repository.
// Preserve the prior foreground reading if a newer action has taken focus.
func (d Discovery[S]) MergedFocus(activate bool, previous S) S {
	var none S
	if d.Restoring && !activate && previous != none {
		if prior, offline := d.Describe(previous); !offline && prior.Identity() == d.Repo.Identity() {
			return previous
		}
	}
	return none
}

// FocusTarget respects saved tab order. An explicit read never changes
// focus until its own completion, even when the path is already open.
func FocusTarget[T any](step Opening, tabs iter.Seq2[int, T], location func(T) string) (T, bool) {
	if !step.Read && step.Focus != "" {
		for _, tab := range tabs {
			if location(tab) == step.Focus {
				return tab, true
			}
		}
	}
	var zero T
	return zero, false
}
