package detail

import (
	"xggit/internal/gitread"
)

// Completion fills an abbreviated commit, with verified comparison ends
// taking precedence over the separately loaded summary.
func (r Result) Completion(id string, ends [2]gitread.Commit) (gitread.Commit, bool) {
	v, ok := r.Complete, r.Complete.OID == id
	for _, co := range ends {
		if co.OID == id && !co.SummaryOnly {
			v, ok = co, true
		}
	}
	return v, ok
}

type Delivery uint8

const (
	InstallContent Delivery = iota
	StatisticsError
	MergePaths
	MergeCounts
	KeepDisplay
	RemoveDisplay
)

// Delivery separates additions to the current list from replacement of a
// document. A failed side or mode request must leave the old display intact.
func (plan Read) Delivery(result Result, modeChange bool) Delivery {
	if plan.MergeStats != nil {
		if result.Failure != nil {
			return StatisticsError
		}
		if plan.MergeStats.NeedsPaths() {
			return MergePaths
		}
		return MergeCounts
	}
	if result.Failure != nil {
		if modeChange || plan.Kind == Side {
			return KeepDisplay
		}
		return RemoveDisplay
	}
	return InstallContent
}

// ContinueMerge ties each incremental statistics read to successful
// publication of the preceding list and its selected content.
func (r *Result) ContinueMerge(published bool, pending *gitread.PendingMerge) bool {
	return published && pending != nil && r.Failure == nil && r.ContentError == nil
}

// ContentUpdate is used only after Delivery selected InstallContent.
// A tree without a selected file shows the source pane with its notice.
// Changes without a notice keep any message from the installed content.
type ContentUpdate struct {
	Mode                                           int
	Notice                                         string
	EmptyTree, CompleteSelection, Shallow, HasFile bool
}

func (plan *Read) ContentUpdate(r *Result, primary bool) ContentUpdate {
	v := ContentUpdate{Mode: plan.Mode, Shallow: plan.Kind == Shallow, HasFile: r.SelectedFile.Path != ""}
	v.CompleteSelection = primary || v.Shallow
	if plan.Kind == Tree {
		v.Mode = 1
		v.EmptyTree = !v.HasFile
	}
	if v.Shallow || plan.Kind == Changes || v.EmptyTree {
		v.Notice = plan.Notice(*r)
	}
	return v
}
