package search

import (
	"errors"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

// RestoredTarget preserves the applied query independently of the editable
// field. Only older snapshots without an input record use the draft.
func (v SavedQuery) RestoredTarget(hasInputs bool, draft Query, legacy string, place *Saved) Target {
	q := Query{Text: v.AppliedSearch, Regexp: v.AppliedSearchRegexp}
	if !hasInputs {
		q = draft
		if q.Text == "" {
			q.Text = legacy
		}
	}
	return Target{Query: q, Place: place}.detached()
}

func (s State) SelectedResults() ([]searchread.Target, Results, bool) {
	hits := s.MarkedMatches()
	if len(hits) == 0 {
		return nil, Results{}, false
	}
	subset := make([]searchread.Target, 0, len(hits))
	for _, hit := range hits {
		subset = append(subset, targetOf(hit))
	}
	return subset, ResultsOf(s.Query(), searchread.Result{Hits: hits, Index: searchread.Index(hits)}), true
}

func ResultStep(modal, closing bool, direction, projection, selection string) (StepRequest, error) {
	if modal {
		return StepRequest{}, errors.New("请先关闭当前面板")
	}
	if closing {
		return StepRequest{}, errors.New("应用正在关闭")
	}
	return StepRequest{Previous: direction == "previous", ProjectionToken: projection, SelectionToken: selection}, nil
}

// StartQuery captures the current native pose only after accepting a read.
// A refresh may target an older applied query than the current text field.
func (s State) StartQuery(query Query, record bool, capture func() State) (Target, bool) {
	waiting, saved := s.Waiting()
	if !record && !s.Shown() && !saved {
		return Target{}, false
	}
	s = capture()
	switch {
	case !record && saved:
		return waiting, true
	case !record, s.Shown() && query == s.Query():
		return s.Again(), true
	}
	return Target{Query: query}, true
}

type ReadPlan struct {
	Revision string
	Subset   []searchread.Target
	Next     Target
	record   *Record
}

// Freeze captures only detached data; the page retains the live owner.
func (s State) Freeze(revision string, next Target) ReadPlan {
	return ReadPlan{Revision: revision, Subset: s.Subset(), Next: next}
}
func (p ReadPlan) RecordQuery() gitread.Query {
	return gitread.Query{Text: p.Next.Query.Text, Kind: "版本代码", Regexp: p.Next.Query.Regexp}
}

// WithRecording freezes one submitted code query before the task starts.
// Passive restores and refreshes must not create a recent search.
func (p ReadPlan) WithRecording(worktree string, record bool) ReadPlan {
	p.record = nil
	if record {
		r := NewRecord(worktree, p.Revision, pagekind.Search, p.RecordQuery(), true, nil)
		p.record = &r
	}
	return p
}
func (p ReadPlan) TrackedQuery() (gitread.Query, bool) {
	if p.record == nil {
		return gitread.Query{}, false
	}
	return p.record.Query.Clone(), true
}

type Delivery struct {
	Body     feature.BodySummary
	Remember *Record
	Context  bool
}

func (p ReadPlan) Delivery(results Results, status string, failed bool) Delivery {
	v := Delivery{Body: feature.BodySummary{Kind: "search", Status: status, Revision: p.Revision}}
	if !failed {
		v.Body.Count = results.Len()
		if p.record != nil && len(p.Subset) == 0 {
			saved := *p.record
			saved.Query = saved.Query.Clone()
			v.Remember = &saved
		}
		v.Context = true
	}
	return v
}
