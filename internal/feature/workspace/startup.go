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
