package history

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// RowProjection caches the immutable visible-row index for one page. A new
// read advances the token even when its visible rows remain identical. Copies
// may retain the old merge list, so rebuilds never overwrite its backing array.
type RowProjection struct {
	mergeSource             CommitKey
	commitCount, mergeCount int
	mergeIDs                []string
	rows                    RowsKey
	count                   int
	historyGeneration       uint64
	projection              uint64
	instance                uint64
	token                   string
	index                   *graph.CommitIndex
}

func (r *RowProjection) Observe(s State, generation, instance uint64) *RowProjection {
	first := s.RowsKey()
	rowsChanged := r.index == nil || r.rows != first || r.count != s.Visible()
	changed := rowsChanged || r.historyGeneration != generation
	if changed {
		r.historyGeneration = generation
		r.projection++
	}
	// The read and the page incarnation both identify a command target.
	// Cache only this instance's last token. Reusing the index alone must
	// never make a previous page's command valid.
	if changed || r.instance != instance {
		r.instance = instance
		r.token = ""
	}
	if rowsChanged {
		r.rows, r.count = first, s.Visible()
		r.index = s.RowIndex()
	}
	return r
}

func (r *RowProjection) Index() *graph.CommitIndex { return r.index }
func (r *RowProjection) Rows() RowsKey             { return r.rows }
func (r *RowProjection) Version() uint64           { return r.projection }

// Index-only readers never pay to format the command token.
func (r *RowProjection) Token() string {
	if r.token == "" {
		r.token = fmt.Sprintf("projection:%d:%d", r.instance, r.projection)
	}
	return r.token
}
func (r *RowProjection) Selected(s State, instance uint64) Projection {
	v := Projection{State: s, Instance: instance}
	if r.rows == s.RowsKey() && r.count == s.Visible() {
		v.Index = r.index
	}
	return v
}

func (v Projection) Bound(owner cmdkernel.Owner, token string) Projection {
	v.Owner, v.Token = owner, token
	return v
}

type DetailSelection struct {
	EmptyTree, Commit, Scope, DetailError, FileError string
	Comparison                                       gitread.Comparison
}

func (s State) SelectionMatches(c gitread.Commit, v DetailSelection) bool {
	ends := ComparisonFor(c, v.EmptyTree)
	return s.Selected().Len() == 1 && s.Selected().Has(c.OID) && v.Commit == c.OID && v.Comparison.New == ends.New && v.Comparison.Old == ends.Old && v.Scope == "" && v.DetailError == "" && v.FileError == ""
}

type UIHistoryGraphSummary = GraphSummary

type GraphCandidate struct {
	Commit    string `json:"commit"`
	Collapsed bool   `json:"collapsed"`
	Foldable  bool   `json:"foldable"`
	Visible   bool   `json:"visible"`
}

type GraphState struct {
	UIHistoryGraphSummary
	ProjectionToken string           `json:"projectionToken"`
	FoldableCount   int              `json:"foldableCount"`
	Candidates      []GraphCandidate `json:"candidates"`
	Omitted         int              `json:"omitted"`
}

func (projection *RowProjection) Graph(s State, token string) *GraphState {
	v := &GraphState{UIHistoryGraphSummary: s.GraphSummary(), ProjectionToken: token}
	v.FoldableCount = s.FoldableCount()
	first := s.CommitKey()
	if projection.mergeSource != first || projection.commitCount != s.Len() {
		projection.mergeSource, projection.commitCount = first, s.Len()
		projection.mergeCount = 0
		projection.mergeIDs = nil
		for i := range s.Len() {
			if s.IsMerge(i) {
				projection.mergeCount++
				if len(projection.mergeIDs) < 128 {
					projection.mergeIDs = append(projection.mergeIDs, s.ID(i))
				}
			}
		}
	}
	v.Omitted = projection.mergeCount - len(projection.mergeIDs)
	v.Candidates = make([]GraphCandidate, 0, len(projection.mergeIDs))
	for _, id := range projection.mergeIDs {
		_, visible := projection.index.Lookup(id)
		v.Candidates = append(v.Candidates, GraphCandidate{Commit: id, Collapsed: s.Folded(id), Foldable: s.Foldable(id), Visible: visible})
	}
	return v
}
