// Package history owns the applied history window, its independent draft,
// query and reference choices, selection and reading position.
package history

import (
	"maps"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/rowset"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

type Filter struct {
	ReferenceMode string `json:",omitempty"`

	Context          []string
	Query            gitread.Query
	Included, Hidden map[string]bool
}

func cloneQuery(q gitread.Query) gitread.Query {
	q.Tips, q.Filters, q.Exact = slices.Clone(q.Tips), slices.Clone(q.Filters), slices.Clone(q.Exact)
	return q
}
func cloneFilter(f *Filter) *Filter {
	if f == nil {
		return nil
	}
	return &Filter{ReferenceMode: f.ReferenceMode, Context: slices.Clone(f.Context), Query: cloneQuery(f.Query), Included: maps.Clone(f.Included), Hidden: maps.Clone(f.Hidden)}
}

// State is a value. Edits replace just the affected parts, so a pending
// read and the previous frame can retain the same published rows.
type State struct {
	query             gitread.Query
	draft             historyread.Draft
	follow            bool
	termSelection     Terms
	historyFind       workspacesnapshot.AppListFind
	appliedFilter     *Filter
	included          map[string]bool
	hidden            map[string]bool
	referenceMode     string
	filtersOpen       bool
	conditionsHidden  bool
	conditionFocus    string
	commits           []gitread.Commit
	historyStart      int
	more              bool
	graph             *graph.Layout
	folds             map[string]bool
	canFold           map[string]bool
	selected          rowset.Set[string]
	row               int
	hiddenGraphCursor string
	historyPosition   stdwidgets.ListPosition
	graphX            float32
	historyConditionX float32
	historyConditionY float32
}

func (s State) Query() gitread.Query                           { return cloneQuery(s.query) }
func (s State) WithQuery(v gitread.Query) State                { s.query = cloneQuery(v); return s }
func (s State) Draft() historyread.Draft                       { return s.draft }
func (s State) WithDraft(v historyread.Draft) State            { s.draft = v; return s }
func (s State) Follow() bool                                   { return s.follow }
func (s State) WithFollow(v bool) State                        { s.follow = v; return s }
func (s State) TermSelection() Terms                           { return s.termSelection }
func (s State) WithTermSelection(v Terms) State                { s.termSelection = v; return s }
func (s State) Find() workspacesnapshot.AppListFind            { return s.historyFind }
func (s State) WithFind(v workspacesnapshot.AppListFind) State { s.historyFind = v; return s }
func (s State) AppliedFilter() *Filter                         { return cloneFilter(s.appliedFilter) }
func (s State) WithAppliedFilter(v *Filter) State              { s.appliedFilter = cloneFilter(v); return s }
func (s State) Included() map[string]bool                      { return maps.Clone(s.included) }
func (s State) WithIncluded(v map[string]bool) State           { s.included = maps.Clone(v); return s }
func (s State) Hidden() map[string]bool                        { return maps.Clone(s.hidden) }
func (s State) WithHidden(v map[string]bool) State             { s.hidden = maps.Clone(v); return s }
func (s State) ReferenceMode() string                          { return s.referenceMode }
func (s State) WithReferenceMode(v string) State               { s.referenceMode = v; return s }
func (s State) FiltersOpen() bool                              { return s.filtersOpen }
func (s State) WithFiltersOpen(v bool) State                   { s.filtersOpen = v; return s }
func (s State) ConditionsHidden() bool                         { return s.conditionsHidden }
func (s State) WithConditionsHidden(v bool) State              { s.conditionsHidden = v; return s }
func (s State) ConditionFocus() string                         { return s.conditionFocus }
func (s State) WithConditionFocus(v string) State              { s.conditionFocus = v; return s }
func (s State) Start() int                                     { return s.historyStart }
func (s State) WithStart(v int) State                          { s.historyStart = v; return s }
func (s State) More() bool                                     { return s.more }
func (s State) WithMore(v bool) State                          { s.more = v; return s }
func (s State) Folds() map[string]bool                         { return maps.Clone(s.folds) }
func (s State) WithFolds(v map[string]bool) State              { s.folds = maps.Clone(v); return s }
func (s State) CanFold() map[string]bool                       { return maps.Clone(s.canFold) }
func (s State) WithCanFold(v map[string]bool) State            { s.canFold = maps.Clone(v); return s }
func (s State) Row() int                                       { return s.row }
func (s State) WithRow(v int) State                            { s.row = v; return s }
func (s State) HiddenCursor() string                           { return s.hiddenGraphCursor }
func (s State) WithHiddenCursor(v string) State                { s.hiddenGraphCursor = v; return s }
func (s State) Position() stdwidgets.ListPosition              { return s.historyPosition }
func (s State) WithPosition(v stdwidgets.ListPosition) State   { s.historyPosition = v; return s }
func (s State) GraphX() float32                                { return s.graphX }
func (s State) WithGraphX(v float32) State                     { s.graphX = v; return s }
func (s State) ConditionX() float32                            { return s.historyConditionX }
func (s State) WithConditionX(v float32) State                 { s.historyConditionX = v; return s }
func (s State) ConditionY() float32                            { return s.historyConditionY }
func (s State) WithConditionY(v float32) State                 { s.historyConditionY = v; return s }

// Clone preserves empty and disabled flags in a persisted inverse.
func (f Filter) Clone() Filter { return *cloneFilter(&f) }
