package history

import (
	"context"
	"errors"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Dispatch is sampled again for a staged expansion. The application keeps
// the actual binding, worker slot and repository budget.
type Dispatch struct {
	Command                                                           string
	More, Replacing, Saved, Snapshot, Ready, External, Dirty, Advance bool
	HasLifecycle, Scope                                               bool
}

type WorkerPlan struct {
	Options                                     Options
	ShareWindows, ReleaseWindows, FilterRunning bool
}

func (v Dispatch) WorkerPlan(q gitread.Query, index *gitread.HistoryIndex, refCount int) WorkerPlan {
	large := refCount >= 128 || index != nil && index.Len() >= historyread.LargeBranchCommits
	search := v.Command == "history.search"
	messageSearch := search && q.MessageTraversal()
	share := v.HasLifecycle && (v.Scope || messageSearch) && !v.Saved && !v.External && !v.Dirty && large
	return WorkerPlan{
		Options:      Options{Index: index, More: v.More, IncludePrefix: v.More && !v.Replacing, Advance: v.Advance, External: v.External, Saved: v.Saved, Dirty: v.Dirty, Search: search, Opening: v.Snapshot && !v.Ready || v.Command == "repo.open", Large: large},
		ShareWindows: share, ReleaseWindows: !share && !v.More, FilterRunning: search || v.Command == "history.filters.clear" || v.Command == "page.query.retry",
	}
}

func (v Dispatch) TrackQuery(busy, refresh bool) bool { return busy && !v.More && !v.Saved && !refresh }

// Only an unchanged, local branch expansion can keep the immutable prefix.
func ExpansionRequest(r historyread.WindowRequest, shared, remote bool) historyread.WindowRequest {
	if !shared || remote || !r.Query.BranchTraversal() {
		r.Previous = historyread.PreviousWindow{}
	}
	return r
}

// A callback reporting a worker failure was already settled by its task.
// An otherwise successful read that lost publication must not stay running.
func Unpublished(canceled bool, executionFailure *string, worker error) error {
	switch {
	case canceled:
		return context.Canceled
	case executionFailure != nil:
		return errors.New(*executionFailure)
	case worker == nil:
		return errors.New("历史结果未能发布")
	default:
		return nil
	}
}
