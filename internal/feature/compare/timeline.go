package compare

import (
	"context"
	"iter"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Query is what a list of the commits between two others was read for. Source
// stands for the repository and how it is reached.
type Query struct {
	old, next, path, oldPath string
	source                   string
}

// Timeline is the commits that only one of two sides has, or why they could not
// be read. The rows of the sides' own commits can be drawn alone.
type Timeline struct {
	query             Query
	history           gitread.ComparisonHistory
	exclusive, common graph.Layout
	shared            map[string]bool
	err               string
}

// Wanted is what the page needs to have read, unless it shows no such list.
func (p Page) Wanted(source func() string) (Query, bool) {
	if !p.Fixed || !p.State.open || p.Restoring || p.State.visit == nil && (!p.Explicit() || p.Pending) {
		return Query{}, false
	}
	pair, _, _ := p.Compared()
	q := Query{old: pair.Old, next: pair.New}
	if p.State.file {
		if q.path, q.oldPath = p.File(); q.path == "" {
			return Query{}, false
		}
	}
	q.source = source()
	return q, true
}

// Answers reports the result of a query, which may be a failure.
func (v *Timeline) Answers(q Query) bool { return v != nil && v.query == q }

// Read lists the commits. Refused is why the repository cannot be asked.
func (q Query) Read(ctx context.Context, repo *gitread.Repo, refused error) (*Timeline, error) {
	v := &Timeline{query: q}
	err := refused
	if err == nil {
		var paths []string
		if q.path != "" {
			paths = append(paths, q.path)
			if q.oldPath != "" && q.oldPath != q.path {
				paths = append(paths, q.oldPath)
			}
		}
		v.history, err = repo.ReadComparisonHistory(ctx, q.old, q.next, paths)
	}
	if err != nil {
		v.err = err.Error()
		return v, err
	}
	v.build()
	return v, nil
}

func (v *Timeline) build() {
	commits := make([]gitread.Commit, 0, len(v.history.Rows))
	exclusive := make([]gitread.Commit, 0, len(v.history.Rows))
	v.shared = make(map[string]bool, len(v.history.Rows))
	for _, row := range v.history.Rows {
		commits = append(commits, row.Commit)
		if row.Side != "common" || row.Commit.OID == v.query.old || row.Commit.OID == v.query.next {
			exclusive = append(exclusive, row.Commit)
		} else {
			v.shared[row.Commit.OID] = true
		}
	}
	v.exclusive = graph.Build(exclusive, nil)
	v.common = v.exclusive
	if len(commits) != len(exclusive) {
		v.common = graph.Build(commits, nil)
	}
}

// Sides tells of each commit whether the old side, the new one or both have it.
func (v *Timeline) Sides() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		if v == nil {
			return
		}
		for _, row := range v.history.Rows {
			if !yield(row.Commit.OID, row.Side) {
				return
			}
		}
	}
}

// Observation is what a query tells about the list.
type Observation struct {
	Compact    bool   `json:"compact"`
	Open       bool   `json:"open"`
	ShowCommon bool   `json:"showCommon"`
	FilterFile bool   `json:"filterFile"`
	Path       string `json:"path,omitempty"`
	Status     string `json:"status"`
	OldCount   int    `json:"oldCount"`
	NewCount   int    `json:"newCount"`
	Limited    bool   `json:"limited"`
	Shallow    bool   `json:"shallow"`
	Error      string `json:"error,omitempty"`
}

// Observe answers nothing for a page that was not opened for two commits.
func (p Page) Observe() *Observation {
	pair, _, paired := p.Compared()
	if !p.Fixed || !paired {
		return nil
	}
	s := p.State
	v := &Observation{Compact: s.compact, Open: s.open, ShowCommon: s.shared, FilterFile: s.file, Status: "closed"}
	if !v.Open {
		return v
	}
	if v.FilterFile {
		if v.Path, _ = p.File(); v.Path == "" {
			v.Status = "no-file"
			return v
		}
	}
	v.Status = "loading"
	if found := s.timeline; found != nil && found.query.old == pair.Old && found.query.next == pair.New && found.query.path == v.Path {
		v.Status = "ready"
		v.OldCount, v.NewCount, v.Shallow = found.history.OldCount, found.history.NewCount, found.history.Shallow
		v.Limited = v.OldCount+v.NewCount > gitread.ComparisonHistoryLimit
		if found.err != "" {
			v.Status, v.Error = "failed", found.err
		}
	}
	return v
}
