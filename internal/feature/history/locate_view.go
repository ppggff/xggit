package history

import (
	"slices"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

// LocateCriteria caches resolved terms, including the draft error. Moving
// the highlighted hit does not change the meaning of the search.
type LocateCriteria struct {
	input    workspacesnapshot.AppListFind
	terms    []gitread.HistoryTerm
	key      string
	draftErr error
}

func (v *LocateCriteria) Resolve(find workspacesnapshot.AppListFind) *LocateCriteria {
	find.Current = ""
	if v != nil && v.input == find {
		return v
	}
	terms, err := searchterm.Resolve(find)
	return &LocateCriteria{input: find, terms: terms, key: gitread.EncodeTerms(terms), draftErr: err}
}
func (v *LocateCriteria) Key() string                  { return v.key }
func (v *LocateCriteria) DraftError() error            { return v.draftErr }
func (v *LocateCriteria) Terms() []gitread.HistoryTerm { return slices.Clone(v.terms) }
func (v *LocateCriteria) HasTerms() bool               { return len(v.terms) > 0 }

// A completed scan and a single pending body read can coexist.
type LocateView struct {
	*LocateCriteria
	LocateStatus
	Matches    *Matches
	Progress   *gitread.HistoryProgress
	Generation uint64
	Reading    bool
}
type ScanTask struct {
	Generation uint64
	Busy       bool
	Error      string
}

func (v Tracker) Locate(q *LocateCriteria, index *gitread.HistoryIndex, reading bool, task ScanTask) LocateView {
	enabled := q.input.Enabled
	l := LocateView{LocateCriteria: q, Reading: reading}
	if enabled {
		l.Matches, l.Generation = v.Complete(index, q.key), task.Generation
	}
	view := LocationProgress{Enabled: enabled, Invalid: q.draftErr != nil, Empty: q.key == "", Canceled: v.CanceledFor(q.key), Current: v.Matches(index, q.key), HasMatches: l.Matches != nil, Pending: task.Busy || v.Pending() != "" || v.Step() != "", Reading: reading, Indexed: index != nil, Problem: v.Problem(task.Error)}
	l.LocateStatus = view.Status()
	if l.ShowProgress {
		l.Progress = v.Progress()
	}
	return l
}
func (l LocateView) Incomplete() bool { return l.Status != "complete" && l.Status != "inactive" }
func (l LocateView) CheckAction(action string) *feature.Rejection {
	return CheckLocateAction(l.Status, l.Action, action, l.Reading)
}
func (l LocateView) CanStep(count int) bool {
	return CanStep(l.CheckAction("step") == nil, l.WaitForHits, count)
}
func (l LocateView) Steps(index *gitread.HistoryIndex, local func() FindResult) Steps {
	steps := FindSteps(l.Matches, l.WaitForHits, index)
	if steps.NeedsLocal() {
		steps = steps.WithLocal(local())
	}
	return steps
}
func LocalStep(local FindResult) bool { return local.Count() > 0 }

type LocateAction struct {
	After         feature.PresentationSummary
	Reset, Cancel bool
	Key           string
	Move          Move
}

func (l LocateView) ActionFor(v Plan, s State, after feature.PresentationSummary, plan func(string) Move) (LocateAction, error) {
	if err := l.CheckAction(v.Mode); err != nil {
		return LocateAction{}, err
	}
	if v.Direction == "" {
		after.Serial++
		return LocateAction{After: after, Reset: true, Cancel: v.Mode == "cancel", Key: l.key}, nil
	}
	move := plan(v.Direction)
	return LocateAction{After: move.After(s, after), Move: move}, nil
}
