// Package compare is the comparison of two commits on a page: how it is shown,
// the commits that lie between them, a commit of it that is looked at for a
// while, and the commands that choose what is compared.
package compare

import (
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/readtarget"
	"xggit/internal/workspacesnapshot"
)

// State is how a page shows its comparison. The methods that change something
// return a changed copy.
type State struct {
	only     bool // of a history, just the two commits
	compact  bool
	metadata bool

	open   bool // the commits between the two are listed
	shared bool // with those that both sides have
	file   bool // only those that change the open file

	find     workspacesnapshot.AppListFind
	inputs   [2]string // an earlier version kept what was typed for both sides
	ends     [2]gitread.Commit
	timeline *Timeline
	visit    *Visit
}

// Visit is a commit of the comparison that the page shows instead. The list goes
// on to belong to the comparison, which is kept here to come back to.
type Visit struct {
	Target        readtarget.ReadingTarget
	Commit        gitread.Commit // that was open
	Ends          [2]gitread.Commit
	Path, OldPath string // of the file that was open
}

func (s State) Only() bool     { return s.only }
func (s State) Compact() bool  { return s.compact }
func (s State) Metadata() bool { return s.metadata }
func (s State) Listed() bool   { return s.open }

// Visit reports the comparison under the commit that is looked at.
func (s State) Visit() (Visit, bool) {
	if s.visit == nil {
		return Visit{}, false
	}
	return *s.visit, true
}

func (s State) Visiting() bool { return s.visit != nil }

func (s State) WithVisit(v Visit) State {
	s.visit = &v
	return s
}

func (s State) WithoutVisit() State {
	s.visit = nil
	return s
}

func (s State) WithOnly(only bool) State {
	s.only = only
	return s
}

// Ends are the two commits as they have been read, with empty ones for those
// that have not.
func (s State) Ends() [2]gitread.Commit { return s.ends }

func (s State) WithEnds(ends [2]gitread.Commit) State {
	s.ends = ends
	return s
}

func (s State) Find() workspacesnapshot.AppListFind { return s.find }

func (s State) WithFind(find workspacesnapshot.AppListFind) State {
	s.find = find
	return s
}

func (s State) Timeline() *Timeline { return s.timeline }

func (s State) WithTimeline(v *Timeline) State {
	s.timeline = v
	return s
}

// OfDetails keeps only what the details of the page are drawn from.
func (s State) OfDetails() State { return State{ends: s.ends, visit: s.visit} }

// FixedPair reports two commits that are compared with each other, and not with
// the working tree, a name that can move or nothing.
func FixedPair(c gitread.Comparison, emptyTree string) bool {
	return c.Scope == "" && historyread.FixedRevision(c.Old) && historyread.FixedRevision(c.New) && c.Old != emptyTree && c.New != emptyTree
}

// Persist the original comparison while one endpoint is being inspected.
func (s State) PersistentTarget(current readtarget.ReadingTarget) readtarget.ReadingTarget {
	if s.visit != nil {
		return s.visit.Target
	}
	return current
}
