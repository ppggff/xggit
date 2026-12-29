package sidebar

import (
	"errors"
	"xggit/internal/cmdkernel"
)

// Front is a read-only description of the live sidebar. Look up the
// projection only after checking that the requested tab still owns it.
type Front struct {
	Covered, Closing, Present, Unavailable, Window bool
	Page                                           string
	Binding                                        Binding
	RepositoryMatches                              func(string) bool
	Project                                        func() Projection
	HasHistory                                     func(string) bool
}
type Route uint8

const (
	MoveCursor Route = iota
	LocateHistory
	OpenTag
	OpenPage
)

type Destination struct {
	Route Route
	Key   string
	Row   Row
}

func (r Row) HistoryLocation() bool {
	return !r.Header && !r.Folder && (r.Kind == "branch" || r.Kind == "remote" || r.Kind == "tag" || r.Kind == "commit")
}

// Destination classifies a validated activation from one projection. A
// keyboard move may have a fallback, an activation must match its exact key.
func (n Navigate) Destination(f Front) (Destination, error) {
	if f.Covered {
		return Destination{}, errors.New("请先关闭当前面板")
	}
	if f.Closing || !f.Present || n.Page != "" && n.Page != f.Page || f.Binding.Epoch == 0 || f.Binding.Repository == nil || f.Unavailable || n.Repository != "" && !f.RepositoryMatches(n.Repository) {
		return Destination{}, errors.New("侧栏仓库已变化，请重新选择")
	}
	p := f.Project()
	if n.ProjectionToken != "" && n.ProjectionToken != p.Token(f.Binding) {
		return Destination{}, errors.New("侧栏视图已变化，请重新查询")
	}
	if err := n.Validate(p.rows, f.Binding.Cursor, f.Window); err != nil {
		return Destination{}, err
	}
	if n.Direction != "activate" {
		return Destination{}, nil
	}
	row, key, ok := n.PageRow(func() string { return f.Binding.Cursor }, func() []Row { return p.rows })
	if !ok {
		key = n.Target
		if key == "" {
			key = f.Binding.Cursor
		}
		if p.List().Exact(key) < 0 {
			return Destination{}, errors.New("侧栏条目已不可见，请重新选择")
		}
		return Destination{}, nil
	}
	d := Destination{Route: OpenPage, Key: key, Row: row}
	if row.HistoryLocation() {
		d.Route = LocateHistory
		if row.Kind == "tag" && !f.HasHistory(row.Target) {
			d.Route = OpenTag
		}
	}
	return d, nil
}

// Exact does not fall back to row zero if a delayed publication has lost
// its target. A cursor move and its effect are always planned together.
func (l RowList) Exact(key string) int {
	for i, r := range l.rows {
		if KeyMatches(r, key) {
			return i
		}
	}
	return -1
}
func (l RowList) Select(s State, owner cmdkernel.Owner, key string) (int, State, cmdkernel.Effect, error) {
	i := l.Exact(key)
	if i < 0 {
		return -1, s, cmdkernel.Effect{}, errors.New("页面目标已变化，请重新选择")
	}
	next, effect := s.SelectCursor(owner, key)
	return i, next, effect, nil
}
