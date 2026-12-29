package history

import (
	"reflect"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// ReadOrigin contains only facts sampled on the original page. Neither an
// executor nor a page is retained while planning an index traversal.
type ReadOrigin struct {
	Command, Operation, ID, Sort                 string
	Executing, Lifecycle, OriginPage, Foreground bool
	Load, HasScope, ReferencesOnly, UndoBusy     bool
	More, All                                    bool
}

func (o ReadOrigin) editing() bool      { return o.Executing && o.Lifecycle && o.OriginPage && !o.HasScope }
func (o ReadOrigin) StopLocation() bool { return !o.Executing || !o.Lifecycle || o.Foreground }

// An edit never retries an unsuccessful reference change. Except for explicit
// scope commands, build on the displayed or still running traversal.
func (s State) ReadFilters(o ReadOrigin, page FilterPage, pending Queries) (before, requested Filter) {
	before = s.Baseline(page)
	switch {
	case o.More:
		requested = s.Baseline(page)
	case o.editing():
		requested = pending.EditScope(func() Filter { return s.Baseline(page) })
	default:
		requested = s.CurrentFilter(page)
	}
	return
}

type SavedWindow struct {
	Range       Range
	Applied     *Filter
	Loaded      int
	Top, Commit string
	Selected    []string
}

type WindowInput struct {
	Origin                                           ReadOrigin
	Kind                                             pagekind.Kind
	Index                                            *gitread.HistoryIndex
	PageSize, AutoLimit                              int
	Ready, Advance, RecordSearch, Visit, EnteredFile bool
	Before, Requested                                Filter
	Applied                                          []gitread.Query
	Retry                                            *QueryFailure
	Saved                                            *SavedWindow
	Queries                                          Queries
}

// PreparedWindow is a one-time handoff to the original reading coordinator.
// The worker takes an independent copy in PrepareRead.
type PreparedWindow struct {
	More, Record, Advance                                            bool
	Before                                                           Filter
	Draft                                                            historyread.Draft
	SelectedID                                                       string
	RestoredCommit                                                   gitread.Commit
	Expansion                                                        *historyread.PendingWindow
	ExpansionSelection                                               uint64
	Request                                                          historyread.WindowRequest
	Requested                                                        Filter
	ObservedTips                                                     []string
	RecordUndo, RecordPage, ReplaceWindow, Continuing, Refresh, Live bool
	UndoKind                                                         string
}

func (s State) PrepareWindow(v WindowInput, repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree) PreparedWindow {
	o := v.Origin
	r := PreparedWindow{Before: v.Before, Draft: s.Draft(), More: o.More, Record: v.RecordSearch, Advance: v.Advance, Requested: v.Requested, Continuing: o.More && o.Lifecycle && o.Load, UndoKind: "filter"}
	r.RecordUndo = !o.More && !o.UndoBusy && o.Executing && (o.Operation == "filter" || o.Operation == "scope" || o.Operation == "search") && s.HasAppliedFilter()
	if o.Operation == "scope" || o.ReferencesOnly {
		r.UndoKind = "scope"
	}
	record := o.Executing && o.Operation != "refresh" && o.Operation != "navigate-history" && o.Operation != "undo" && o.Operation != "redo"
	r.RecordPage = !o.More && v.Saved == nil && !o.UndoBusy && v.Kind.Traits().RecordHistoryVisit(v.Visit || record, v.EnteredFile)

	req := historyread.WindowRequest{All: o.All, Folds: s.Folds()}
	if req.Folds == nil {
		req.Folds = map[string]bool{}
	}
	var q gitread.Query
	file := v.Kind == pagekind.File
	switch {
	case o.More:
		// Pagination follows the installed index. A second change of the
		// reference set during this read must still invalidate publication.
		r.ObservedTips = s.AppliedRange(file).Resolve(repo, refs, trees).Tips
		q = s.Query()
		q.Skip, q.Limit = s.Start()+s.Len(), v.PageSize
	case len(v.Applied) > 0:
		q = v.Applied[0]
	case v.Retry != nil:
		q = v.Retry.Query
		if scope := v.Retry.Scope; scope != nil {
			r.Requested = *SubmittedFilter(scope)
			q = s.RangeFor(q, scope, file).Resolve(repo, refs, trees)
		}
	case v.Saved != nil:
		saved := v.Saved
		q = saved.Range.Resume(repo, refs, trees, v.PageSize)
		if saved.Applied != nil {
			r.Requested = *SubmittedFilter(saved.Applied)
		}
		req.RestoreCount = saved.Loaded
		req.Anchors = append([]string{saved.Top, saved.Commit}, saved.Selected...)
	default:
		q = s.Query()
		if q.Kind == "" {
			q.Kind = "提交"
		}
		if o.editing() && o.ID == "history.order" {
			q = v.Queries.EditBase(s)
			q.Order = o.Sort
		}
		q.Skip, q.Limit, q.Follow = 0, v.PageSize, s.Follow()
		q = s.RangeFor(q, &r.Requested, file).Resolve(repo, refs, trees)
	}
	r.Requested = InstalledFilter(q, r.Requested)
	// A scope command replacing a pending query edit owns the whole filter.
	if r.RecordUndo && !reflect.DeepEqual(v.Before.Query, r.Requested.Query) {
		r.UndoKind = "filter"
	}
	if o.More {
		req.Index = v.Index
	} else {
		req.AutoLimit = v.AutoLimit
	}
	r.ReplaceWindow = o.More && o.All && s.Start() > 0
	if r.ReplaceWindow {
		q.Skip = 0
	}
	r.Refresh = o.Executing && o.Command == "page.refresh" && v.Ready && v.Saved != nil
	r.Live = !o.More && !v.Advance && v.Ready && (v.Saved == nil || r.Refresh)
	req.WithinAutoLimit = !o.More && (v.Saved == nil || r.Refresh) && v.Index.WithinAutoLimit(q, req.AutoLimit)
	req.Query = q.Clone()
	r.Request = req
	return r
}
func (r PreparedWindow) StopDetail() bool { return !r.Continuing && !r.Live }

type SourceCheck struct {
	Request         historyread.WindowRequest
	Requested       Filter
	More, Expanding bool
	ObservedTips    []string
}

// Matching the current source is independent of page lifetime, which the
// coordinator checks before committing a result.
func (s State) AcceptsSource(v SourceCheck, kind pagekind.Kind, index *gitread.HistoryIndex, repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree) bool {
	tips := v.Request.Query.Tips
	if v.More && !v.Expanding {
		if index != v.Request.Index || !slices.Equal(s.Tips(), tips) {
			return false
		}
		tips = v.ObservedTips
	}
	scope := s.RangeFor(v.Request.Query, &v.Requested, kind == pagekind.File)
	if !scope.Dynamic() {
		return true
	}
	current := scope.Resolve(repo, refs, trees).Tips
	if slices.Equal(tips, current) {
		return true
	}
	if len(current) != len(tips) {
		return false
	}
	// Discovery may list the same references in a different order.
	slices.Sort(current)
	sorted := slices.Clone(tips)
	slices.Sort(sorted)
	return slices.Equal(sorted, current)
}
