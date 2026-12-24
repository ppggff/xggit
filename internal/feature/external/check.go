package external

import (
	"context"
	"errors"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Check is one look at a repository.
type Check struct {
	repo          *gitread.Repo
	working, full bool
	path          string
	references    string
}

// Check prepares a look at what a page shows. path is the file whose content
// matters besides the status, and refresh reads the references in any case.
func (r Repository) Check(repo *gitread.Repo, working bool, path string, refresh bool) Check {
	return Check{repo: repo, working: working, path: path, full: refresh || !r.ready, references: r.seen.References}
}

// Found is the result of a check. Fresh is read only when references changed.
type Found struct {
	seen  gitread.RepositoryObservation
	fresh historyread.Repository
}

func (c Check) Run(ctx context.Context) (Found, error) {
	ctx, cancel := context.WithTimeout(ctx, max(10*time.Second, Interval(c.repo)))
	defer cancel()
	seen, err := c.repo.Observe(ctx, c.working, c.path)
	f := Found{seen: seen}
	if err == nil && (c.full || seen.References != c.references) {
		f.fresh, err = historyread.Discover(ctx, c.repo.Location(), c.repo.Identity())
	}
	return f, err
}

// Change is what a check found that pages may not show yet.
type Change struct {
	References, Worktree bool
	Fresh                *historyread.Repository // to show in the lists of the repository, if read
}

// Affects reports whether a page has to read again. same says that it shows the
// worktree that was checked.
func (c Change) Affects(history, working, same bool) bool {
	return c.References && (history || working) || c.Worktree && working && same
}

// Observed takes the result of a check. shown is what the application lists as
// references now; the first check compares with it.
func (r Repository) Observed(now time.Time, c Check, f Found, err error, shown []gitread.Ref) (Repository, Change) {
	r.checked = now
	if err == nil && f.fresh.Repo != nil && f.fresh.Repo.Identity() != c.repo.Identity() {
		r.next, r.issue = now.Add(Interval(c.repo)), errReplaced.Error()
		return r, Change{}
	}
	if err != nil {
		return r.Failed(now, Interval(c.repo), err), Change{}
	}
	r.issue, r.next = "", now.Add(Interval(c.repo))
	change := Change{
		References: f.seen.References != r.seen.References,
		Worktree:   c.working && (!r.ready || !r.working || f.seen.Worktree != r.seen.Worktree),
	}
	if fresh := f.fresh; fresh.Repo != nil {
		change.Fresh = &fresh
		if !r.ready {
			change.References = cmdkernel.Key(shown) != cmdkernel.Key(fresh.Refs) || c.repo.Head != fresh.Repo.Head || c.repo.Branch != fresh.Repo.Branch
		}
	}
	r.seen, r.ready, r.working = f.seen, true, c.working
	return r, change
}

var errReplaced = errors.New("仓库身份已变化，保留原页面")
