package history

import (
	"fmt"
	"regexp"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/historyrow"
)

// Series retains only one immutable published traversal, without a graph,
// drafts or a live Git reader. Visits of the same page may share it.
type Series struct{ rows []gitread.Commit }

func (s State) Series() Series            { return Series{s.commits} }
func (s State) WithSeries(v Series) State { s.commits = v.rows; return s }
func (v Series) Len() int                 { return len(v.rows) }
func (v Series) Loaded() bool             { return v.rows != nil }
func (v Series) ID(i int) string          { return v.rows[i].OID }
func (v Series) Summary(i int) bool       { return v.rows[i].SummaryOnly }
func (v Series) At(i int) gitread.Commit  { return detached(v.rows[i]) }
func (v Series) Key() CommitKey {
	if len(v.rows) == 0 {
		return CommitKey{}
	}
	return CommitKey{&v.rows[0]}
}
func (v Series) Same(w Series) bool                       { return gitread.EqualCommitWindows(v.rows, w.rows) }
func (k CommitKey) Identifies(rows []gitread.Commit) bool { return k == Series{rows}.Key() }
func (k RowsKey) String() string                          { return fmt.Sprintf("%p", k.first) }

// Item is a compact, read-only reference for deduplication. Summary values
// used by navigation and text search never need the parents.
type Item struct{ row *gitread.Commit }

func (v Series) Item(i int) Item        { return Item{&v.rows[i]} }
func (v Item) ID() string               { return v.row.OID }
func (v Item) Metadata() gitread.Commit { c := *v.row; c.Parents = nil; return c }

// Accept takes ownership of the immutable publication produced by a Git
// read or a graph build. The producer must not edit the published arrays.
// Arbitrary inputs use WithCommits and WithGraph, which detach their data.
func (s State) Accept(commits []gitread.Commit, layout graph.Layout) State {
	s.commits = commits
	s.graph = &layout
	return s
}
func (s State) Rebuilt(folds map[string]bool) State {
	s = s.WithFolds(folds)
	return s.Accept(s.commits, graph.BuildIndexed(s.commits, s.folds))
}
func (s State) WithRowsOf(src State) State { s.commits, s.graph = src.commits, src.graph; return s }
func (s State) layout() graph.Layout {
	if s.graph == nil {
		return graph.Layout{}
	}
	return *s.graph
}
func (s State) Previous() historyread.PreviousWindow {
	return historyread.Previous(s.commits, s.layout())
}
func (s State) Indexed() bool {
	index := s.layout().PublishedCommitIndex(s.commits)
	return index.MatchesOrder(s.commits)
}
func (s State) FoldIndex() *graph.FoldIndex { return graph.NewFoldIndex(s.commits) }
func (s State) Lane(i int) int              { return s.graph.Rows[i].Lane }
func (s State) Document(by *graph.CommitIndex, subject, author *regexp.Regexp) historyrow.Document {
	return historyrow.FromPublished(s.layout(), by, s.canFold, s.folds, subject, author)
}

// Table is the read-only projection shared by the history and comparison
// lists. A table never exposes the graph or any writable row pointer.
type Table struct{ layout graph.Layout }

func (s State) Table() Table                  { return Table{s.layout()} }
func ComparisonTable(rows graph.Layout) Table { return Table{rows} }
func (t Table) Len() int                      { return len(t.layout.Rows) }
func (t Table) Lanes() int                    { return t.layout.Lanes }
func (t Table) ID(i int) string               { return t.layout.Rows[i].Commit.OID }
func (t Table) Commit(i int) gitread.Commit   { return detached(*t.layout.Rows[i].Commit) }
func (t Table) Metadata(i int) gitread.Commit { return Item{t.layout.Rows[i].Commit}.Metadata() }
func (t Table) Document(subject, author *regexp.Regexp) historyrow.Document {
	return historyrow.Freeze(t.layout, nil, nil, subject, author)
}

// PublishedSeries wraps an already immutable traversal. As with Accept, no
// caller may modify its backing records after publication.
func PublishedSeries(rows []gitread.Commit) Series { return Series{rows} }
func (s State) VisibleSummary(i int) bool          { return s.graph.Rows[i].Commit.SummaryOnly }
func (t Table) Find(id string) gitread.Commit {
	if id != "" {
		for i := range t.Len() {
			if t.ID(i) == id {
				return t.Commit(i)
			}
		}
	}
	return gitread.Commit{}
}

// Heading returns only the fields needed for a search hit. The byte count
// lets a long-lived index detach a short subject from a larger message.
func (v Item) Heading() (oid, subject, author string, messageBytes int) {
	c := v.row
	return c.OID, c.Subject(), c.Author, len(c.Message)
}

// SameStorage requires the same published prefix and length. Empty
// traversals compare equally even when one was never materialized.
func (s Series) SameStorage(other Series) bool {
	return s.Len() == other.Len() && (s.Len() == 0 || s.Key() == other.Key())
}
func (s Series) SameEndpoints(other Series) bool {
	return s.Len() > 0 && s.Len() == other.Len() && s.Summary(0) == other.Summary(0) && s.ID(0) == other.ID(0) && s.ID(s.Len()-1) == other.ID(other.Len()-1)
}

// SharesStart also recognizes shorter prefixes of the installed history.
func (s Series) SharesStart(other Series) bool { return s.Key() == other.Key() }

// FixedWindow installs a detached file traversal and selects its first
// commit before the host schedules the corresponding detail read.
func (s State) FixedWindow(v historyread.FixedFileResult) State {
	s = s.Accept(v.Commits, v.Layout).WithMore(v.More).WithCanFold(v.CanFold)
	if s.Len() > 0 {
		s = s.WithRow(0).Adding(s.ID(0))
	}
	return s
}

// DisplayedDetail keeps only the previous selection and the query fields
// used by the still visible detail. Build its private set once. Each row
// still advances the detached revision exactly as a separate insertion did.
func (s State) DisplayedDetail() State {
	shown := State{follow: s.follow, query: gitread.Query{Path: s.query.Path, Tips: s.Tips()}}
	for id := range s.selected.All() {
		shown.selected.Add(id)
	}
	return shown
}
