package search

import (
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/stdwidgets"
)

// Saved is where a page of results is read, in the workspace file. The lines
// find the matches again if they are still there, and otherwise the rows do.
type Saved struct {
	Matches              stdwidgets.ListPosition
	MatchesAnchor        *searchread.Target `json:",omitempty"` // the first line in view
	SearchX, SearchY     float32
	MatchRow             int
	MatchSelected        []int
	MatchTarget          *searchread.Target
	MatchSelectedTargets []searchread.Target
}

// Restore gives a page its scroll position at once. The matches are found when
// the search has been run again.
func Restore(v Saved) State {
	return New().ScrolledTo(v).Awaiting(Target{Place: &v})
}

// ScrolledTo asks the list to take a saved position.
func (s State) ScrolledTo(v Saved) State {
	s = s.MovedTo(v.Matches)
	s.file.x, s.file.y = v.SearchX, v.SearchY
	return s
}

// Save of a page that still waits for a saved search gives what was saved.
func (s State) Save() Saved {
	if s.next != nil && s.next.Place != nil {
		return s.next.Place.clone()
	}
	v := Saved{Matches: s.position, MatchRow: s.row}
	if s.row >= 0 && s.asked == s.row {
		v.SearchX, v.SearchY = s.file.x, s.file.y
	}
	if hit, ok := s.at(s.position.Row); ok {
		at := targetOf(hit)
		v.MatchesAnchor = &at
	}
	if hit, ok := s.Selected(); ok {
		at := targetOf(hit)
		v.MatchTarget = &at
	}
	if s.shown {
		v.MatchSelectedTargets = []searchread.Target{}
	}
	for _, row := range s.chosen.Sorted() {
		v.MatchSelected = append(v.MatchSelected, row)
		v.MatchSelectedTargets = append(v.MatchSelectedTargets, targetOf(s.results.hits[row]))
	}
	return v
}

func (v Saved) clone() Saved {
	v.MatchSelected, v.MatchSelectedTargets = slices.Clone(v.MatchSelected), slices.Clone(v.MatchSelectedTargets)
	for _, at := range []**searchread.Target{&v.MatchesAnchor, &v.MatchTarget} {
		if *at != nil {
			copied := **at
			*at = &copied
		}
	}
	return v
}

// Applied is the search whose results a page shows, in the workspace file. What
// is typed is kept elsewhere.
type Applied struct {
	query  Query
	run    bool
	subset []searchread.Target
}

type SavedQuery struct {
	SearchApplied       bool
	AppliedSearch       string
	AppliedSearchRegexp bool
	SearchSubset        []searchread.Target
}

func RestoreQuery(v SavedQuery) Applied {
	return Applied{Query{v.AppliedSearch, v.AppliedSearchRegexp}, v.SearchApplied, slices.Clone(v.SearchSubset)}
}

func (v Applied) Save() SavedQuery {
	return SavedQuery{v.run, v.query.Text, v.query.Regexp, slices.Clone(v.subset)}
}

// Applied of a page that still waits for a saved search is the saved one.
func (s State) Applied() Applied {
	if s.next != nil {
		return Applied{s.next.Query, true, s.subset}
	}
	return Applied{s.results.query, s.shown, s.subset}
}

// Panel is the list of earlier searches on a page.
type Panel struct {
	open    bool
	filter  string
	changes uint64
	inputs  uint64
}

type SavedPanel struct {
	SearchRecordsOpen   bool
	SearchRecordsFilter string
}

func RestorePanel(v SavedPanel) Panel { return Panel{}.Restored(v) }

func (p Panel) Save() SavedPanel { return SavedPanel{p.open, p.filter} }

func (p Panel) Restored(v SavedPanel) Panel {
	if p.Save() != v {
		p.changes++
		p.inputs++
	}
	p.open, p.filter = v.SearchRecordsOpen, v.SearchRecordsFilter
	return p
}

func (p Panel) Open() bool { return p.open }

func (p Panel) Filter() string { return p.filter }

// Changes tells whether the panel is still as it was.
func (p Panel) Changes() uint64 { return p.changes }

// Input changes when the field for the filter starts anew.
func (p Panel) Input() uint64 { return p.inputs }

// Showing opens or closes the panel. Opening it clears the filter.
func (p Panel) Showing(open bool) Panel {
	if open || p.open {
		p.inputs++
	}
	if p.open != open {
		p.changes++
	}
	p.open = open
	if open {
		p.filter = ""
	}
	return p
}

// Closed closes the panel after a search was chosen in it.
func (p Panel) Closed() Panel {
	p.open = false
	p.changes++
	return p
}

// CloseAfterReplay preserves the submitted filter and input lifetime.
// The two facts describe the same pair of panel values the page switches.
func (p Panel) CloseAfterReplay(owner cmdkernel.Owner) (Panel, cmdkernel.Effect) {
	target := func(v Panel) cmdkernel.Target {
		status := feature.PresentationSummary{Kind: "panel", Field: "search-records", Visible: v.Open()}
		return cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.PresentationFact.Of(&status)}}
	}
	next := p.Closed()
	return next, cmdkernel.Effect{Kind: "panel.closed", Before: target(p), After: target(next)}
}

func (p Panel) Filtered(filter string) Panel {
	if p.filter != filter {
		p.changes++
	}
	p.filter = filter
	return p
}

var (
	savedPlace = feature.NewPart("AppPageReading", Restore)
	savedQuery = feature.NewPart("AppSavedPage", RestoreQuery)
	savedPanel = feature.NewPart("AppPageInputs", RestorePanel)
)

// Older lazy searches had no input descriptor. The saved text was the
// submitted query. A new draft must never take its place on restart.
func (v SavedQuery) FromLegacy(text, query string) SavedQuery {
	v.AppliedSearch = text
	if v.AppliedSearch == "" {
		v.AppliedSearch = query
	}
	v.SearchApplied = v.AppliedSearch != ""
	return v
}
func (v SavedQuery) ShouldRestore(hasInputs bool) bool {
	return !hasInputs || v.SearchApplied || v.AppliedSearch != ""
}

// EmptyOnRestore distinguishes an unsubmitted search page from an
// applied search that still needs its result read. Legacy pages lacking
// inputs use their saved query.
func (v SavedQuery) EmptyOnRestore(kind pagekind.Kind, hasInputs bool) bool {
	return kind == pagekind.Search && !v.ShouldRestore(hasInputs)
}
