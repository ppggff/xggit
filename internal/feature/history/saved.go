package history

import (
	"maps"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

// Saved names the history fields interleaved with other features in the
// workspace. Only traversal anchors are kept, never rows or graph data.
type Saved struct {
	AppliedFilter          *Filter         `json:",omitempty"`
	ReferenceMode          string          `json:",omitempty"`
	Included, Hidden       map[string]bool `json:",omitzero"`
	LoadedCount            int
	SearchRegexp           bool
	SearchKind, SearchText string
	Selected               []string
	TopCommit              string
	Query                  gitread.Query
	Folds                  map[string]bool
}

// Visit carries the applied query and its window, never the current filter
// editor, reference controls or fold choices. Its storage belongs to the
// frozen checkpoint, just like the query in a parked window.
type Visit struct {
	query    gitread.Query
	applied  *Filter
	selected []string
	top      string
	count    int
}

func (v Saved) Visit() Visit {
	return Visit{v.Query, v.AppliedFilter, v.Selected, v.TopCommit, v.LoadedCount}
}

func (v Saved) AtVisit(place Visit) Saved {
	v.Query, v.AppliedFilter, v.Selected = place.query, place.applied, place.selected
	v.TopCommit, v.LoadedCount = place.top, place.count
	return v
}

type Checkpoint struct {
	state State
	count int
	top   string
}

func (s State) Checkpoint(first int) Checkpoint {
	v := Checkpoint{state: s, count: s.Len()}
	if first >= 0 && first < s.Visible() {
		v.top = s.VisibleID(first)
	}
	return v
}

// Restore only decodes choices. Installing the graph and resolving the
// selection against the newly read rows is a later operation.
func Restore(v Saved) Checkpoint {
	s := State{}.WithAppliedFilter(v.AppliedFilter).WithReferenceMode(v.ReferenceMode).WithStart(v.Query.Skip).
		WithIncluded(v.Included).WithHidden(v.Hidden).WithFolds(v.Folds).Selecting(v.Selected).
		WithQuery(v.Query).WithDraft(historyread.RestoreDraft(v.SearchText, v.SearchKind, v.SearchRegexp, "", gitread.HistoryFilter{}))
	return Checkpoint{state: s, count: v.LoadedCount, top: v.TopCommit}
}

func (c Checkpoint) Save() Saved {
	s := c.state
	q := s.Query()
	q.Skip = s.historyStart
	return Saved{AppliedFilter: s.AppliedFilter(), ReferenceMode: s.referenceMode, Included: s.Included(), Hidden: s.Hidden(), LoadedCount: c.count,
		SearchRegexp: s.draft.Regexp(), SearchKind: s.draft.Kind(), SearchText: s.draft.Text(), Selected: slices.Collect(s.selected.All()), TopCommit: c.top, Query: q, Folds: maps.Clone(s.folds)}
}

func (s State) Restored(c Checkpoint, hasList, main bool) State {
	v := c.state
	if hasList {
		s.appliedFilter, s.referenceMode, s.included, s.hidden, s.historyStart = v.appliedFilter, v.referenceMode, v.included, v.hidden, v.historyStart
		if main && s.referenceMode == "" {
			s.referenceMode = "all"
		}
		if v.folds != nil {
			s.folds = v.folds
		}
		s = s.Selecting(slices.Collect(v.selected.All()))
	}
	s.query = v.query
	s.draft, s.follow = s.draft.Show(s.query), s.query.Follow
	if v.draft.Kind() != "" {
		s.draft = s.draft.WithText(v.draft.Text()).WithKind(v.draft.Kind()).WithRegexp(v.draft.Regexp())
	}
	return s
}

type SavedInputs struct {
	EditingTerm                    string                        `json:",omitempty"`
	Find                           workspacesnapshot.AppListFind `json:",omitzero"`
	Text, Kind, Path, Since, Until string
	Regexp, Follow                 bool
	Filters                        []gitread.HistoryFilter
	FilterDraft                    gitread.HistoryFilter
	FiltersOpen                    bool
	ConditionsHidden               bool `json:",omitempty"`
}

// InputState keeps the unapplied text distinct from the path and date
// recorded when the applied query last changed.
type InputState struct {
	draft                historyread.Draft
	find                 workspacesnapshot.AppListFind
	path, since, until   string
	filters              []gitread.HistoryFilter
	follow, open, hidden bool
}

func (s State) Inputs() InputState {
	return InputState{s.draft, s.historyFind, s.query.Path, s.query.Since, s.query.Until, s.query.Filters, s.follow, s.filtersOpen, s.conditionsHidden}
}
func RestoreInputs(v SavedInputs) InputState {
	return InputState{historyread.RestoreDraft(v.Text, v.Kind, v.Regexp, v.EditingTerm, v.FilterDraft), v.Find, v.Path, v.Since, v.Until, slices.Clone(v.Filters), v.Follow, v.FiltersOpen, v.ConditionsHidden}
}
func (i InputState) Save() SavedInputs {
	d := i.draft
	return SavedInputs{EditingTerm: d.Term(), Find: i.find, Text: d.Text(), Kind: d.Kind(), Path: i.path, Since: i.since, Until: i.until, Regexp: d.Regexp(), Follow: i.follow, Filters: slices.Clone(i.filters), FilterDraft: d.Filter(), FiltersOpen: i.open, ConditionsHidden: i.hidden}
}
func (s State) WithInputs(i InputState) State {
	s.draft, s.historyFind, s.follow, s.filtersOpen, s.conditionsHidden = i.draft, i.find, i.follow, i.open, i.hidden
	return s
}

// LegacyFilter retains unsubmitted paths and dates from old checkpoints.
// A file page's single path always belongs to its applied target.
func (s State) LegacyFilter(file bool, path, since, until string) gitread.HistoryFilter {
	d := s.draft.Filter()
	if d != (gitread.HistoryFilter{}) {
		return d
	}
	if !file && path != s.query.Path {
		d.Path = path
	}
	if since != s.query.Since {
		d.Since = since
	}
	if until != s.query.Until {
		d.Until = until
	}
	return d
}

type SavedReading struct {
	ConditionX, ConditionY float32
	History                stdwidgets.ListPosition
	GraphX                 float32
	HistoryCursor          string `json:",omitempty"`
}
type Reading struct {
	position    stdwidgets.ListPosition
	graph, x, y float32
	cursor      string
}

func (s State) Reading() Reading {
	return Reading{s.historyPosition, s.graphX, s.historyConditionX, s.historyConditionY, s.Cursor()}
}
func RestoreReading(v SavedReading) Reading {
	return Reading{v.History, v.GraphX, v.ConditionX, v.ConditionY, v.HistoryCursor}
}
func (r Reading) Save() SavedReading { return SavedReading{r.x, r.y, r.position, r.graph, r.cursor} }
func (s State) Positioned(r Reading) State {
	s.graphX, s.historyConditionX, s.historyConditionY = r.graph, r.x, r.y
	s.historyPosition = r.position
	if r.cursor != "" {
		s = s.Remapped(r.cursor)
	}
	return s
}
