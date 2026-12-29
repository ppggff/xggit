package navigator

import (
	"slices"
	"strings"
)

var legacy = map[string]string{"repo.open": "open", "settings.open": "settings", "app.restart": "restart", "app.updates": "updates", "diagnostics.open": "diagnostics", "operations.open": "operations", "history.undo": "undo", "history.redo": "redo", "workspace.open": "working", "history.main": "history", "page.refresh": "refresh", "navigation.back": "back", "navigation.forward": "forward"}

func CommandName(id string) string {
	if name := legacy[id]; name != "" {
		return name
	}
	return id
}

// Source is a published list. A committed row stores only its search fields.
type Source[O, P comparable] struct {
	rows    []Candidate[O, P]
	commits *commitSource[O, P]
}

func (s Source[O, P]) Len() int                 { return len(s.rows) }
func (s Source[O, P]) At(i int) Candidate[O, P] { return s.rows[i] }
func (s Source[O, P]) Rows() []Candidate[O, P]  { return slices.Clone(s.rows) }

// CommitSource is a comparable read-only handle. Replacing a handle does
// not replace the storage of a previously published source.
type CommitSource[O, P comparable] struct{ data *commitSource[O, P] }

func (s Source[O, P]) Commits() CommitSource[O, P]    { return CommitSource[O, P]{s.commits} }
func (c CommitSource[O, P]) Present() bool            { return c.data != nil }
func (c CommitSource[O, P]) Len() int                 { return c.data.Len() }
func (c CommitSource[O, P]) At(i int) Candidate[O, P] { return c.data.At(i) }

func Snapshot[O, P comparable](rows []Candidate[O, P], commits CommitSource[O, P]) Source[O, P] {
	return Source[O, P]{rows: slices.Clone(rows), commits: commits.data}
}

// Builder owns the only writer until Publish transfers the storage. Copies
// of the builder share its lifetime and cannot modify published rows.
type Builder[O, P comparable] struct{ data *builder[O, P] }
type builder[O, P comparable] struct {
	Source[O, P]
	indices map[string]int
}

func NewBuilder[O, P comparable](capacity int) Builder[O, P] {
	return Builder[O, P]{&builder[O, P]{Source: Source[O, P]{rows: make([]Candidate[O, P], 0, capacity)}, indices: make(map[string]int, capacity)}}
}

func (v Builder[O, P]) BeginCommits(owner O, common, worktree, sourceID, prefix string, short, count int) {
	v.data.commits = &commitSource[O, P]{owner: owner, common: common, worktree: worktree, sourceID: sourceID, prefix: prefix, short: short, rows: make([]commit, 0, count)}
}
func (v Builder[O, P]) AddCommit(oid, subject, author string, messageBytes int) {
	if messageBytes > len(subject) {
		subject = strings.Clone(subject)
	}
	h := v.data.commits
	h.rows = append(h.rows, commit{oid, subject, author})
}
func (builderValue Builder[O, P]) Add(v Candidate[O, P]) {
	b := builderValue.data
	if i, ok := b.indices[v.ID]; ok {
		old := &b.rows[i]
		old.Star = old.Star || v.Star
		old.Recent = old.Recent || v.Recent
		old.Default = old.Default || v.Default
		old.Rank = max(old.Rank, v.Rank)
		// A recent target merged into a live page still represents the
		// captured target; do not follow later query/endpoint changes.
		var empty P
		if old.Page != empty && old.Page == v.Page && v.Target != "" {
			old.Target, old.Path = v.Target, v.Path
			old.SourceID = v.SourceID
		}
		return
	}
	b.indices[v.ID] = len(b.rows)
	b.rows = append(b.rows, v)
}
func (v Builder[O, P]) Publish() Source[O, P] {
	s := v.data.Source
	*v.data = builder[O, P]{}
	if s.commits.Len() == 0 {
		s.commits = nil
	}
	return s
}
