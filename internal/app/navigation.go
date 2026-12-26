package app

import (
	"reflect"
	"slices"

	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// One trail per repository, shared by all its content tabs. Page pointers keep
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
type navigation struct {
	visits []visit
	index  int
}

func sameVisit(a, b visit) bool {
	return sameVisitTarget(a, b) && a.start == b.start && reflect.DeepEqual(filterQuery(a.query), filterQuery(b.query)) && reflect.DeepEqual(a.query.Tips, b.query.Tips) && reflect.DeepEqual(a.query.Exact, b.query.Exact)
}

func sameVisitTarget(a, b visit) bool {
	return a.page == b.page && (a.ReadingTarget.SameHeadScopedTarget(b.ReadingTarget) ||
		a.commit.OID == b.commit.OID && a.ReadingTarget == b.ReadingTarget)
}

func fillsUnloadedVisit(old, next visit) bool {
	return old.page == next.page && old.commit.OID == "" &&
		(old.ReadingTarget == (readtarget.ReadingTarget{}) || old.ReadingTarget == next.ReadingTarget)
}

// Freeze the reading at the visit. Later changes to a hidden page must not
// leak into the saved trail when the workspace is captured.
func (n *navigation) freeze(v visit) visit {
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
	for i := len(n.visits) - 1; i >= 0; i-- {
		prior := &n.visits[i]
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
func (n *navigation) releaseSupersededWindows(p *page) {
	if p.repo == nil || p.repo.Endpoint.Host != "" || !hasHistory(p) || p.restorePending() || p.compare.Visiting() {
		return
	}
	for i := range n.visits {
		stop := &n.visits[i]
		if stop.page != p || stop.saved == nil || stop.commits.Len() < largeVisitCommits || stop.saved.LoadedCount != stop.commits.Len() {
			continue
		}
		if p.timeline.Len() != 0 && stop.commits.Key() == p.timeline.CommitKey() {
			continue
		}
		if stop.saved.PageID != p.id || stop.saved.Path != p.repo.Location() || stop.saved.Commit != stop.commit.OID || stop.saved.target() != stop.ReadingTarget {
			continue
		}
		if !navigationContextChanged(p, *stop) {
			continue
		}
		stop.commits = history.Series{}
		stop.commit = gitread.Commit{OID: stop.commit.OID}
		stop.needsRestore = true
	}
}

// Published commit slices are immutable. When revisiting a scope, let old
// stops share the newly installed window while retaining their own reading
// positions and selections. Skip incompatible ranges and summary formats
// before doing at most one full comparison on the owner thread.
func (n *navigation) shareWindow(v visit) {
	// An asynchronous command can still supply the origin captured before
	// the new query. Only the installed window may retire older ones.
	if v.commits.Len() == v.page.timeline.Len() && (v.commits.Len() == 0 || v.commits.Key() == v.page.timeline.CommitKey()) {
		n.releaseSupersededWindows(v.page)
	}
	if v.commits.Len() == 0 || v.commits.Len() > parkedHistoryCommits {
		return
	}
	for i := n.index; i >= 0; i-- {
		previous := &n.visits[i]
		if previous.page != v.page || previous.commits.Len() != v.commits.Len() {
			continue
		}
		old := previous.commits.Key()
		if old == v.commits.Key() {
			return
		}
		// Clearing a search and selecting all branches can alternate
		// full and summary windows for the very same set of IDs.
		last := v.commits.Len() - 1
		if previous.commits.Summary(0) != v.commits.Summary(0) || previous.commits.ID(0) != v.commits.ID(0) ||
			previous.commits.At(last).OID != v.commits.At(last).OID {
			continue
		}
		if !previous.commits.Same(v.commits) {
			return
		}
		for j := range n.visits {
			stop := &n.visits[j]
			if stop.page == v.page && stop.commits.Len() == v.commits.Len() && stop.commits.Key() == old {
				stop.commits = v.commits
			}
		}
		return
	}
}

func (n *navigation) replaceVisit(index int, v visit) {
	n.shareWindow(v)
	n.visits[index] = n.freeze(v)
}

func (n *navigation) push(v visit) {
	if v.page == nil {
		return
	}
	v = n.freeze(v)
	v.needsRestore = !v.commits.Loaded() && v.saved != nil
	if len(n.visits) > 0 {
		n.shareWindow(v)
		old := n.visits[n.index]
		if sameVisit(old, v) {
			n.visits[n.index] = v
			return
		}
		// Initial asynchronous loading fills the existing page entry.
		if fillsUnloadedVisit(old, v) {
			n.visits[n.index] = v
			return
		}
		// Forward visits may retain entire history windows through the backing array.
		clear(n.visits[n.index+1:])
		n.visits = n.visits[:n.index+1]
	}
	n.visits = append(n.visits, v)
	if len(n.visits) > 100 {
		n.visits[0] = visit{}
		n.visits = n.visits[1:]
	}
	n.index = len(n.visits) - 1
}
func (n *navigation) can(delta int) bool {
	return len(n.visits) > 0 && n.index+delta >= 0 && n.index+delta < len(n.visits)
}
func (n *navigation) remove(p *page) {
	out := n.visits[:0]
	index := -1
	for i, v := range n.visits {
		if v.page != p {
			out = append(out, v)
			if i <= n.index {
				index = len(out) - 1
			}
		}
	}
	// Clear tail pointers so closed tabs can be collected.
	clear(n.visits[len(out):])
	n.visits = out
	n.index = max(0, index)
}

// workPages is the explicit worktree-main registry; content kind is not a role.
// An additional ordinary history tab must never replace the primary slot.
func (s *session) isWorktreeMain(p *page) bool {
	if p == nil || p.repo == nil {
		return false
	}
	return s.workPages[p.repo.Path] == p || p.restoreParked() && s.workPages[gitread.Placeholder(p.restoreLocation()).Path] == p
}
