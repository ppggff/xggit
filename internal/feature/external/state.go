// Package external notices what other programs change in an open repository.
package external

import (
	"time"

	"xggit/internal/gitread"
)

const (
	CheckInterval = 5 * time.Second
	sshInterval   = 15 * time.Second
	debounce      = time.Second
	longestDelay  = 2 * time.Minute
)

// Interval is the time between two checks of a repository.
func Interval(repo *gitread.Repo) time.Duration {
	if repo.Endpoint.Host != "" {
		return sshInterval
	}
	return CheckInterval
}

// Window says whether the application is in front; nothing is checked while it
// is not. The zero value is an application without a window, always in front.
type Window struct {
	known, foreground bool
	generation        uint64
}

func NewWindow(foreground bool) Window { return Window{known: true, foreground: foreground} }

func (w Window) Foreground() bool { return !w.known || w.foreground }

// WithForeground returns a changed copy. Every change starts a new generation.
func (w Window) WithForeground(active bool) Window {
	if w.foreground != active {
		w.generation++
	}
	w.known, w.foreground = true, active
	return w
}

// Display is one uninterrupted selection of a page in front of the user. A
// check and what it reads belong to it.
type Display struct{ Window, Repository, Page uint64 }

func (w Window) Display(repository, page uint64) Display {
	return Display{Window: w.generation, Repository: repository, Page: page}
}

// Repository is what is known about one repository and when it is checked next.
// Its methods return changed copies.
type Repository struct {
	location       string
	seen           gitread.RepositoryObservation
	ready, working bool // seen holds a check, and that check covered the working tree
	checked, next  time.Time
	issue          string
	failures       int
}

func (r Repository) Seen() gitread.RepositoryObservation { return r.seen }

// Issue is why the last check or the read after it did not work.
func (r Repository) Issue() string { return r.issue }

func (r Repository) Failures() int      { return r.failures }
func (r Repository) Checked() time.Time { return r.checked }
func (r Repository) Next() time.Time    { return r.next }

// At turns to the worktree a page shows. What was seen elsewhere no longer
// counts, but a failure still delays the next check.
func (r Repository) At(location string) Repository {
	if r.location == location {
		return r
	}
	r.location, r.ready = location, false
	if r.issue == "" {
		r.next = time.Time{}
	}
	return r
}

func (r Repository) Location() string { return r.location }

// Due reports whether to check now. A page that asks for the working tree or
// for a refresh does not wait for the interval, only for a failure's delay.
func (r Repository) Due(now time.Time, working, refresh bool) bool {
	return !now.Before(r.next) || r.issue == "" && (r.working != working || refresh)
}

func (r Repository) CheckAt(next time.Time) Repository { r.next = next; return r }

// Soon checks a page that has just come to the front.
func (r Repository) Soon() Repository {
	switch {
	case r.issue != "":
	case r.checked.IsZero():
		r.next = time.Time{}
	default:
		r.next = r.checked.Add(debounce)
	}
	return r
}

// Failed waits longer after every failure.
func (r Repository) Failed(now time.Time, interval time.Duration, err error) Repository {
	r.issue = err.Error()
	r.failures++
	r.next = now.Add(min(interval*time.Duration(1<<min(r.failures-1, 5)), longestDelay))
	return r
}

// Settled forgets earlier failures once a page shows what was found.
func (r Repository) Settled() Repository { r.failures = 0; return r }

// Freshness is what the state query says about the checks.
type Freshness struct {
	Paused      bool   `json:"paused"`
	NextCheck   string `json:"nextCheck,omitempty"`
	Supported   bool   `json:"supported"`
	Checking    bool   `json:"checking"`
	Pending     bool   `json:"pending"`
	LastChecked string `json:"lastChecked,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ForCommand keeps what a check found and whether checks are available.
// The scheduler can start, finish or reschedule an unchanged check between
// a gesture and its delivery. Those transitions belong to the status display.
func (f Freshness) ForCommand() Freshness {
	return Freshness{Paused: f.Paused, Supported: f.Supported, Pending: f.Pending, Error: f.Error}
}

// Freshness describes the checks of a repository. A pending one has pages that
// do not show the latest changes yet.
func (r Repository) Freshness(supported, paused, checking, pending bool) Freshness {
	stamp := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	return Freshness{Supported: supported, Paused: paused, Checking: checking, Pending: pending, Error: r.issue, NextCheck: stamp(r.next), LastChecked: stamp(r.checked)}
}
