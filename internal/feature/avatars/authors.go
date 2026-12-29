package avatars

import (
	"context"
	"iter"
	"maps"
	"time"

	"xggit/internal/avatar"
	"xggit/internal/gitread"
	"xggit/internal/rowset"
)

// Rows is how many commits after the reading position get pictures.
const Rows = 60

// Authors is what a page knows about the people it lists. It is read again from
// Git in every run. Its methods return changed copies.
type Authors struct {
	location string
	ready    bool // host was looked up
	host     string
	emails   map[string]string
	asked    map[string]time.Time // when an author may be looked up again
	retry    time.Time
}

// Emails looks up addresses for rows that carry only a name.
func (a Authors) Emails() rowset.Lookup[string] { return rowset.Published(a.emails) }

// Host is where the repository is hosted, or "".
func (a Authors) Host() string { return a.host }

func (a Authors) Location() string { return a.location }

// At starts over for another repository.
func (a Authors) At(location string) Authors {
	if a.location == location {
		return a
	}
	return Authors{location: location}
}

// Stopped lets a lookup that was cut short start again at once.
func (a Authors) Stopped() Authors {
	a.asked, a.retry = nil, time.Time{}
	return a
}

// Lookup reads what the commits in a list do not say.
type Lookup struct {
	commits []string
	host    bool
}

// Next names the people whose pictures can be requested, and the lookup to
// start, if any. While one runs, another does not start.
func (a Authors) Next(now time.Time, commits iter.Seq[*gitread.Commit], running bool) (next Authors, people []avatar.Person, lookup Lookup, start bool) {
	var unknown []string
	for commit := range commits {
		email, known := commit.Identity().Email, true
		if email == "" {
			email, known = a.emails[commit.Author]
		}
		if known {
			if a.ready {
				people = append(people, avatar.Person{Email: email, Host: a.host})
			}
			continue
		}
		if now.After(a.asked[commit.Author]) && commit.OID != "" && !running {
			if unknown == nil {
				a.asked = maps.Clone(a.asked)
				if a.asked == nil {
					a.asked = map[string]time.Time{}
				}
			}
			a.asked[commit.Author] = now.Add(avatar.RetryAfter)
			unknown = append(unknown, commit.OID)
		}
	}
	if running || len(unknown) == 0 && (a.ready || now.Before(a.retry)) {
		return a, people, Lookup{}, false
	}
	a.retry = now.Add(avatar.RetryAfter)
	return a, people, Lookup{commits: unknown, host: !a.ready}, true
}

// Answer is the result of a Lookup.
type Answer struct {
	commits  []gitread.Commit
	host     string
	withHost bool
}

func (l Lookup) Run(ctx context.Context, repo *gitread.Repo) (Answer, error) {
	v := Answer{withHost: l.host}
	var err error
	if len(l.commits) > 0 {
		v.commits, err = repo.CommitObjects(ctx, l.commits)
	}
	if l.host {
		for _, remote := range repo.RemoteURLs(ctx) {
			if v.host = avatar.HostOf(remote); v.host != "" {
				break
			}
		}
	}
	return v, err
}

func (a Authors) With(v Answer) Authors {
	if v.withHost {
		a.ready, a.host = true, v.host
	}
	emails := make(map[string]string, len(a.emails)+len(v.commits))
	maps.Copy(emails, a.emails)
	for _, commit := range v.commits {
		emails[commit.Author] = commit.Identity().Email
	}
	a.emails = emails
	return a
}

// Request identifies work for the current repository. The application
// owns cancellation and the task slot, never the selection of author rows.
type Request struct {
	Stop, Reset, Read bool
	Location          string
}

func (a Authors) Request(enabled, busy bool, repo *gitread.Repo) Request {
	if !enabled || repo == nil {
		return Request{Stop: busy}
	}
	location := repo.Location()
	return Request{Read: true, Reset: a.location != location, Location: location}
}
func Visible(row, count int, at func(int) gitread.Commit) iter.Seq[*gitread.Commit] {
	return func(yield func(*gitread.Commit) bool) {
		start := max(0, min(row, count))
		for i := start; i < min(count, start+Rows); i++ {
			co := at(i)
			if !yield(&co) {
				return
			}
		}
	}
}
