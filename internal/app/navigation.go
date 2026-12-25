package app

import (
	"reflect"
	"slices"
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
	commits           []gitread.Commit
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
	if len(v.saved.Query.Tips) < largeVisitTips || v.page.comparisonInspection != nil {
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
	if p.repo == nil || p.repo.Endpoint.Host != "" || !hasHistory(p) || p.restorePending() || p.comparisonInspection != nil {
		return
	}
	for i := range n.visits {
		stop := &n.visits[i]
		if stop.page != p || stop.saved == nil || len(stop.commits) < largeVisitCommits || stop.saved.LoadedCount != len(stop.commits) {
			continue
		}
		if len(p.commits) != 0 && &stop.commits[0] == &p.commits[0] {
			continue
		}
		if stop.saved.PageID != p.id || stop.saved.Path != p.repo.Location() || stop.saved.Commit != stop.commit.OID || stop.saved.target() != stop.ReadingTarget {
			continue
		}
		if !navigationContextChanged(p, *stop) {
			continue
		}
		stop.commits = nil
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
	if len(v.commits) == len(v.page.commits) && (len(v.commits) == 0 || &v.commits[0] == &v.page.commits[0]) {
		n.releaseSupersededWindows(v.page)
	}
	if len(v.commits) == 0 || len(v.commits) > parkedHistoryCommits {
		return
	}
	for i := n.index; i >= 0; i-- {
		previous := &n.visits[i]
		if previous.page != v.page || len(previous.commits) != len(v.commits) {
			continue
		}
		old := &previous.commits[0]
		if old == &v.commits[0] {
			return
		}
		// Clearing a search and selecting all branches can alternate
		// full and summary windows for the very same set of IDs.
		last := len(v.commits) - 1
		if old.SummaryOnly != v.commits[0].SummaryOnly || old.OID != v.commits[0].OID ||
			previous.commits[last].OID != v.commits[last].OID {
			continue
		}
		if !gitread.EqualCommitWindows(previous.commits, v.commits) {
			return
		}
		for j := range n.visits {
			stop := &n.visits[j]
			if stop.page == v.page && len(stop.commits) == len(v.commits) && &stop.commits[0] == old {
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
	v.needsRestore = v.commits == nil && v.saved != nil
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
