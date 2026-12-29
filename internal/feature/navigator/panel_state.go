package navigator

import (
	"fmt"
	"xggit/internal/cmdkernel"
)

type ObservedCandidate[T any] struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Disabled   string `json:"disabledReason,omitempty"`
	Activation T      `json:"activation"`
}
type ObservedState[T any] struct {
	FocusRequested     bool                   `json:"focusRequested"`
	Token              string                 `json:"token"`
	Open               bool                   `json:"open"`
	Query              string                 `json:"query"`
	Category           string                 `json:"category"`
	Selected           string                 `json:"selected"`
	RequestedSelection string                 `json:"requestedSelection"`
	Count              int                    `json:"count"`
	Total              int                    `json:"total"`
	Candidates         []ObservedCandidate[T] `json:"candidates"`
}

func (n Model[O, P]) Token(run string, repository, page uint64, identity func(Candidate[O, P]) string) string {
	ids := make([]string, 0, n.Count())
	for i := range n.Count() {
		v := n.Candidate(i)
		ids = append(ids, v.ID+":"+v.Disabled+":"+identity(v))
	}

	return fmt.Sprintf("navigator:%s:%d:%d:%d:%s", run, n.Revision(), repository, page, cmdkernel.Key(struct {
		Query, Category string
		IDs             []string
	}{n.Query(), n.Category(), ids}))
}

func Observe[O, P comparable, T any](n Model[O, P], token string, activation func(Candidate[O, P]) T) ObservedState[T] {
	v := ObservedState[T]{Token: token, Open: n.Open(), Query: n.Query(), Category: CategoryID(n.Category()), Selected: n.EffectiveSelection(), RequestedSelection: n.SelectedID(), Count: n.Count(), Total: n.Total(), Candidates: make([]ObservedCandidate[T], 0, n.Count())}
	v.FocusRequested = n.Focus()
	if n.Open() {
		for i := range n.Count() {
			m := n.Candidate(i)
			v.Candidates = append(v.Candidates, ObservedCandidate[T]{m.ID, m.Kind, m.Title, m.Disabled, activation(m)})
		}
	}
	return v
}

// Selection is intentionally excluded. A hover can select a row before
// the same native gesture releases its activation.
type CandidateVersion struct {
	Run, Query, Category, Current, Owner, Page, References, Commands string
	Replay, CancelPage                                               bool
}

func (v Candidate[O, P]) Identity(b CandidateVersion, undo, tasks func() string) string {
	operation := ""
	if b.Replay {
		operation = undo()
	} else if b.CancelPage {
		operation = tasks()
	}
	return cmdkernel.Key([]any{operation, b.Run, b.Query, b.Category, b.Current, b.Owner, b.Page, b.References, v.ID, v.Kind, v.Target, v.Path, v.Command, v.Disabled, b.Commands})
}
