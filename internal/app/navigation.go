package app

import (
	"slices"
	"xggit/internal/feature/navigator"

	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// Cross-feature coordination. One trail per repository, shared by its tabs.
// Page pointers keep
// loaded view state alive; closing a tab explicitly removes its trail entries.
type visit struct {
	selectionRevision uint64
	historyGeneration uint64
	saved             *savedPage
	needsRestore      bool
	commits           history.Series
	query             gitread.Query
	start             int
	more              bool
	page              *page
	commit            gitread.Commit
	readtarget.ReadingTarget
	selected []string
	cursor   string
	parent   int
}
type navigation = navigator.Trail[*page, visit]

func (v visit) Stop() navigator.Stop[*page] {
	return navigator.Stop[*page]{Page: v.page, Commit: v.commit.OID, Target: v.ReadingTarget, Start: v.start, Query: v.query}
}
func sameVisit(a, b visit) bool       { return a.Stop().Same(b.Stop()) }
func sameVisitTarget(a, b visit) bool { return a.Stop().SameTarget(b.Stop()) }

// Freeze the reading at the visit. Later changes to a hidden page must not
// leak into the saved trail when the workspace is captured.
func freezeVisit(n navigation, v visit) visit {
	if v.page.repo == nil {
		return v
	}
	cold := v.saved != nil
	if !cold {
		snapshot := capturePage(v.page)
		snapshot.Inputs = nil
		v.saved = &snapshot
	}
	// A comparison can borrow a snapshot from another reading.
	if len(v.saved.Query.Tips) < largeVisitTips || v.page.compare.Visiting() {
		return v
	}
	var previous []string
	for i := n.Len() - 1; i >= 0; i-- {
		prior := n.At(i)
		if prior.page == v.page && prior.saved != nil && prior.saved.Path == v.saved.Path && len(prior.saved.Query.Tips) == len(v.saved.Query.Tips) {
			previous = prior.saved.Query.Tips
			break
		}
	}
	if cold {
		// During reopen a temporary stop can replace the last visit before
		// the history is ready. Do not let its independent tip list become
		// the source for every subsequent stop. Own the request headers
		// before rebinding them, leaving the restore source unchanged.
		if previous == nil {
			return v
		}
		snapshot := *v.saved
		if request := snapshot.RequestedQuery; request != nil {
			copy := *request
			snapshot.RequestedQuery = &copy
		}
		if failure := snapshot.FailedQuery; failure != nil {
			copy := *failure
			snapshot.FailedQuery = &copy
		}
		v.saved = &snapshot
	}
	v.saved.shareFrozenTips(previous)
	if slices.Equal(v.query.Tips, v.saved.Query.Tips) {
		v.query.Tips = v.saved.Query.Tips
	}
	return v
}

const largeVisitCommits = 2_000

// A different query already goes through the saved-page restore path in
// applyVisit. Keep its anchors and explicit selection, not the old traversal.
// Leave same-context visits warm and never require a new SSH read to go back.
func releaseSupersededWindows(n navigation, p *page) navigation {
	if p.repo == nil || p.repo.Endpoint.Host != "" || !hasHistory(p) || p.restorePending() || p.compare.Visiting() {
		return n
	}
	return n.Update(func(stop visit) (visit, bool) {
		if stop.page != p || stop.saved == nil || stop.commits.Len() < largeVisitCommits || stop.saved.LoadedCount != stop.commits.Len() {
			return stop, false
		}
		if p.timeline.Len() != 0 && stop.commits.Key() == p.timeline.CommitKey() {
			return stop, false
		}
		if stop.saved.PageID != p.id || stop.saved.Path != p.repo.Location() || stop.saved.Commit != stop.commit.OID || stop.saved.target() != stop.ReadingTarget {
			return stop, false
		}
		if !navigationContextChanged(p, stop) {
			return stop, false
		}
		stop.commits = history.Series{}
		stop.commit = gitread.Commit{OID: stop.commit.OID}
		stop.needsRestore = true
		return stop, true
	})
}

// Published commit slices are immutable. When revisiting a scope, let old
// stops share the newly installed window while retaining their own reading
// positions and selections. Skip incompatible ranges and summary formats
// before doing at most one full comparison on the owner thread.
func shareWindow(n navigation, v visit) navigation {
	// An asynchronous command can still supply the origin captured before
	// the new query. Only the installed window may retire older ones.
	if v.commits.Len() == v.page.timeline.Len() && (v.commits.Len() == 0 || v.commits.Key() == v.page.timeline.CommitKey()) {
		n = releaseSupersededWindows(n, v.page)
	}
	if v.commits.Len() == 0 || v.commits.Len() > parkedHistoryCommits {
		return n
	}
	for i := n.Index(); i >= 0; i-- {
		previous := n.At(i)
		if previous.page != v.page || previous.commits.Len() != v.commits.Len() {
			continue
		}
		old := previous.commits.Key()
		if old == v.commits.Key() {
			return n
		}
		// Clearing a search and selecting all branches can alternate
		// full and summary windows for the very same set of IDs.
		last := v.commits.Len() - 1
		if previous.commits.Summary(0) != v.commits.Summary(0) || previous.commits.ID(0) != v.commits.ID(0) ||
			previous.commits.At(last).OID != v.commits.At(last).OID {
			continue
		}
		if !previous.commits.Same(v.commits) {
			return n
		}
		return n.Update(func(stop visit) (visit, bool) {
			if stop.page == v.page && stop.commits.Len() == v.commits.Len() && stop.commits.Key() == old {
				stop.commits = v.commits
				return stop, true
			}
			return stop, false
		})
	}
	return n
}

func replaceVisit(n navigation, index int, v visit) navigation {
	n = shareWindow(n, v)
	return n.Replaced(index, freezeVisit(n, v))
}
func pushVisit(n navigation, v visit) navigation {
	if v.page == nil {
		return n
	}
	v = freezeVisit(n, v)
	v.needsRestore = !v.commits.Loaded() && v.saved != nil
	if n.Len() > 0 {
		n = shareWindow(n, v)
	}
	return n.Push(v)
}

// workPages is the explicit worktree-main registry; content kind is not a role.
// An additional ordinary history tab must never replace the primary slot.
func (s *session) isWorktreeMain(p *page) bool {
	if p == nil || p.repo == nil {
		return false
	}
	return s.workPages[p.repo.Path] == p || p.restoreParked() && s.workPages[gitread.Placeholder(p.restoreLocation()).Path] == p
}
