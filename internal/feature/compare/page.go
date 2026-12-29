package compare

import (
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// Page is a page with what it compares, as the parts that draw it, answer
// queries or prepare a command find it.
type Page struct {
	Fixed bool // the page was opened for a comparison
	Lists bool // it lists commits, and may compare the two that are selected
	Pair  bool // two commits are selected

	Target        gitread.Comparison
	EmptyTree     string
	Commit        gitread.Commit // that is open
	Path, OldPath string         // of the file that is open
	State         State

	Reading    readtarget.ReadingTarget // the comparison with the file it is limited to
	Configured feature.ConfigurationSummary
	Working    bool // it shows the working tree
	Stash      bool
	Parts      []gitread.Comparison // of a stash

	Covered, Closed, Window bool   // Closed: the repository cannot be read at the moment
	Kept                    string // the open file, unless another commit is about to replace it
	Restoring               bool   // what was saved of the page is not shown yet
	Pending                 bool   // the details will show something else before long
	Failed                  bool   // the last read of the details failed
	Described               bool   // the details show what a commit or a comparison is about
	Blocked                 string // why nothing else can be compared now
}

// Explicit reports that the page shows the comparison of two commits, and not
// one of them.
func (p Page) Explicit() bool {
	return p.State.visit == nil && (p.Fixed || p.Pair) && FixedPair(p.Target, p.EmptyTree)
}

// Commits are the two sides as far as they are known.
func (p Page) Commits() (pair [2]gitread.Commit) {
	for i, id := range [2]string{p.Target.Old, p.Target.New} {
		if p.Commit.OID == id {
			pair[i] = p.Commit
		}
		for _, commit := range p.State.ends {
			if commit.OID == id {
				pair[i] = commit
				break
			}
		}
	}
	return pair
}

// Compared is the comparison that the list belongs to, also while one of its
// commits is looked at.
func (p Page) Compared() (gitread.Comparison, [2]gitread.Commit, bool) {
	if v := p.State.visit; v != nil {
		return v.Target.Comparison, v.Ends, true
	}
	return p.Target, p.Commits(), p.Explicit()
}

// File is the open file of that comparison, and its earlier name.
func (p Page) File() (path, old string) {
	if v := p.State.visit; v != nil {
		return v.Path, v.OldPath
	}
	return p.Path, p.OldPath
}

// Table reports that the comparison has a list of its own.
func (p Page) Table() bool {
	return (p.Fixed || p.State.only) && (p.State.visit != nil || p.Explicit())
}

// Save is how the page shows its comparison, in the workspace file.
func (p Page) Save() Saved {
	v := p.State.Save()
	v.ComparisonOnly = p.Lists && v.ComparisonOnly && (p.State.visit != nil || p.Explicit())
	return v
}

// Restored takes from a saved page what the page can still show.
func (p Page) Restored(v Saved) State {
	v.ComparisonOnly = p.Lists && v.ComparisonOnly && p.Explicit()
	v.ComparisonCompact = p.Fixed && v.ComparisonCompact
	return p.State.Restored(v)
}

// A visit keeps the comparison open. Only rebuild its presentation
// when the page isn't already showing one of the two commits.
func (s State) HasDetails(page func() Page) bool { return s.Visiting() || page().Explicit() }

// ExplicitCommits returns the endpoints for this detail read. An
// inspection of one endpoint must not restart the underlying comparison.
func (p Page) ExplicitCommits() ([2]gitread.Commit, bool) {
	if !p.Explicit() {
		return [2]gitread.Commit{}, false
	}
	return p.Commits(), true
}
