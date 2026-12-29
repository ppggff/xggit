package detail

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// SelectionEffect describes only the selected page's part of a history
// command. A later statistics delivery must not rewind file navigation.
func (plan Read) SelectionEffect(r Result, path string, before, after cmdkernel.Target) cmdkernel.Effect {
	status := r.Status()
	kind := "history.detail." + status
	before.Path, after.Path = path, r.SelectedFile.Path
	if plan.MergeStats != nil {
		after.Path = path
		kind = "history.detail.statistics." + status
		if plan.MergeStats.NeedsPaths() {
			kind = "history.detail.paths." + status
		}
	}
	return cmdkernel.Effect{Kind: kind, Before: before, After: after}
}

func (plan Read) PageEffect(r Result, id string, owner cmdkernel.Owner, before feature.LifecycleSummary) (cmdkernel.Effect, *feature.LifecycleSummary) {
	status := r.Status()
	after := before
	before.Operation, after.Operation = id, id
	after.Phase, after.Revision, after.Path = "body-"+status, plan.Comparison.New, r.SelectedFile.Path
	body := feature.BodySummary{Kind: "detail", Status: status, Revision: plan.Comparison.New, Path: r.SelectedFile.Path}
	fact := cmdkernel.Effect{Kind: "page.body." + status, Before: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after), feature.BodyFact.Of(&body)}}}

	return fact, &after
}

func (plan Read) RememberComparison(r Result, history bool) bool {
	return r.Failure == nil && r.ContentError == nil && !history && plan.Kind == Changes
}

type SnapshotDisposition uint8

const (
	RestorePage SnapshotDisposition = iota
	RefreshPage
	RetryRefresh
)

// An external check with a failed result leaves the old page visible.
// Ordinary snapshot restoration still installs the recorded failure state.
func (r Result) Snapshot(external bool) SnapshotDisposition {
	if !external {
		return RestorePage
	}
	if r.Failure != nil {
		return RetryRefresh
	}
	return RefreshPage
}
