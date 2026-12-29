package history

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

func TestHistoryAdmissionUsesOnlyTheOwningTraversal(t *testing.T) {
	repo := &gitread.Repo{Head: tip}
	scope := Filter{ReferenceMode: "all", Query: gitread.Query{Kind: "提交"}}
	s := linear().WithAppliedFilter(&scope).WithReferenceMode("all").WithFollow(true)
	ctx := ReadOrigin{Executing: true, Lifecycle: true, OriginPage: true, Operation: "scope", HasScope: true, ReferencesOnly: true}
	before, requested := s.ReadFilters(ctx, FilterPage{Kind: pagekind.History}, Queries{})
	v := WindowInput{Origin: ctx, Before: before, Requested: requested, Kind: pagekind.History, Ready: true, PageSize: 40, AutoLimit: 52}
	initial := s.PrepareWindow(v, repo, nil, nil)
	if initial.UndoKind != "filter" || !initial.RecordUndo || !initial.Live || initial.StopDetail() || !initial.Request.Query.Follow || initial.Request.Query.Limit != 40 || !slices.Equal(initial.Request.Query.Tips, []string{tip}) || initial.Request.Folds == nil || initial.Request.Index != nil {
		t.Fatal(initial)
	}
	v.Before = initial.Requested
	if got := s.PrepareWindow(v, repo, nil, nil); got.UndoKind != "scope" {
		t.Fatal(got)
	}
	v.Origin.HasScope = false
	v.Origin.ID, v.Origin.Sort = "history.order", "date"
	v.Queries = Queries{}.Start(QueryFailure{Kind: "history", Query: gitread.Query{Text: "editing"}, Scope: &Filter{ReferenceMode: "fixed"}})
	if _, next := s.ReadFilters(v.Origin, FilterPage{}, v.Queries); next.ReferenceMode != "fixed" {
		t.Fatal(next)
	}
	if got := s.PrepareWindow(v, repo, nil, nil).Request.Query; got.Text != "editing" || got.Order != "date" {
		t.Fatal(got)
	}
	v.Saved = &SavedWindow{Range: s.RangeFor(gitread.Query{Text: "saved"}, &scope, false), Applied: &scope, Loaded: 30, Top: mid, Commit: base, Selected: []string{base}}
	v.Retry = &QueryFailure{Query: gitread.Query{Text: "retry"}, Scope: &scope}
	v.Applied = []gitread.Query{{Text: "explicit", Tips: []string{side}}}
	if q := s.PrepareWindow(v, repo, nil, nil).Request.Query; q.Text != "explicit" {
		t.Fatal(q)
	}
	v.Applied = nil
	if q := s.PrepareWindow(v, repo, nil, nil).Request.Query; q.Text != "retry" || !slices.Equal(q.Tips, []string{tip}) {
		t.Fatal(q)
	}
	v.Retry = nil
	if got := s.PrepareWindow(v, repo, nil, nil); !got.StopDetail() || got.Live || got.Request.Query.Text != "saved" || got.Request.RestoreCount != 30 || !slices.Equal(got.Request.Anchors, []string{mid, base, base}) {
		t.Fatal(got)
	}
	v.Origin.Command = "page.refresh"
	if got := s.PrepareWindow(v, repo, nil, nil); !got.Refresh || !got.Live || got.StopDetail() {
		t.Fatal(got)
	}
	v.Origin.More, v.Origin.All, v.Origin.Load = true, true, true
	v.Index = &gitread.HistoryIndex{}
	s = s.WithStart(9).WithQuery(gitread.Query{Tips: []string{mid}})
	if _, next := s.ReadFilters(v.Origin, FilterPage{}, v.Queries); next.ReferenceMode != "all" {
		t.Fatal(next)
	}
	got := s.PrepareWindow(v, repo, nil, nil)
	if !got.ReplaceWindow || got.Request.Query.Skip != 0 || !got.Continuing || got.RecordUndo || got.Request.Index != v.Index || !slices.Equal(got.ObservedTips, []string{tip}) || !slices.Equal(got.Request.Query.Tips, []string{mid}) {
		t.Fatal(got)
	}
	if v.Origin.StopLocation() || !(ReadOrigin{}).StopLocation() {
		t.Fatal("wrong location owner")
	}
}
func TestHistorySourceComparesLiveSetsAndPreservesPaginationIndex(t *testing.T) {
	s := linear().WithReferenceMode("all").WithQuery(gitread.Query{Tips: []string{mid}})
	f := Filter{ReferenceMode: "all"}
	repo := &gitread.Repo{Head: tip}
	idx := &gitread.HistoryIndex{}
	refs := []gitread.Ref{{OID: side}}
	check := SourceCheck{More: true, Requested: f, Request: historyread.WindowRequest{Index: idx, Query: s.Query()}, ObservedTips: []string{tip, side}}
	valid := func() bool { return s.AcceptsSource(check, pagekind.History, idx, repo, refs, nil) }
	if !valid() || !slices.Equal(check.ObservedTips, []string{tip, side}) {
		t.Fatal("ref reordering changed the captured set")
	}
	check.ObservedTips = []string{tip, base}
	if valid() {
		t.Fatal("replaced tip")
	}
	check.ObservedTips = []string{tip}
	if valid() {
		t.Fatal("missing tip")
	}
	check.ObservedTips = []string{side, tip}
	if !valid() {
		t.Fatal("identical set")
	}
	check.Request.Index = &gitread.HistoryIndex{}
	if valid() {
		t.Fatal("replacement index")
	}
	check.Expanding = true
	check.Requested.ReferenceMode = "fixed"
	if !valid() {
		t.Fatal("fixed expansion depends on live scope")
	}
}
func TestHistoryWorkerDispatchAndUnpublishedRequests(t *testing.T) {
	d := Dispatch{Command: "history.search", HasLifecycle: true, Scope: true}
	w := d.WorkerPlan(gitread.Query{}, nil, 128)
	if !w.FilterRunning || !w.ShareWindows || w.ReleaseWindows || !w.Options.Large || !d.TrackQuery(true, false) {
		t.Fatal(w)
	}
	d.Dirty = true
	if q := d.WorkerPlan(gitread.Query{}, nil, 128); q.ShareWindows || !q.ReleaseWindows {
		t.Fatal(q)
	}
	d.More = true
	if !d.WorkerPlan(gitread.Query{}, nil, 128).Options.IncludePrefix || d.TrackQuery(true, false) {
		t.Fatal("continuation")
	}
	request := historyread.WindowRequest{Previous: linear().Previous()}
	if !reflect.DeepEqual(ExpansionRequest(request, true, false), request) || !reflect.DeepEqual(ExpansionRequest(request, true, true).Previous, historyread.PreviousWindow{}) {
		t.Fatal("previous generation leaked")
	}
	msg := "message"
	if !errors.Is(Unpublished(true, &msg, nil), context.Canceled) || Unpublished(false, &msg, nil).Error() != msg || Unpublished(false, nil, nil) == nil || Unpublished(false, nil, errors.New("settled")) != nil {
		t.Fatal("settlement")
	}
}
func TestHistoryArrivalObservesLatestFoldsAndViewport(t *testing.T) {
	s := mergeWindow().WithFolds(map[string]bool{tip: true})
	v := ArrivalInput{Position: stdwidgets.ListPosition{Row: 1, Offset: 12}, Staged: true, Selected: tip}
	a := s.Arrival(historyread.WindowRequest{Query: gitread.Query{Skip: 8}}, historyread.WindowResult{Commits: s.Commits(), Index: &gitread.HistoryIndex{}, Start: 4}, v)
	if a.Top != side || a.Cursor != side || a.Window.Start != 4 || !a.Window.TotalKnown || a.Window.Loaded != 4 || len(a.Data.Graph.Rows) != 3 {
		t.Fatal(a.Top, a.Cursor, a.Window, len(a.Data.Graph.Rows))
	}
	v.More = true
	if got := s.Arrival(historyread.WindowRequest{}, historyread.WindowResult{}, v); got.Window.Start != s.Start() {
		t.Fatal(got)
	}
}
func TestHistoryPublicationReportsSuccessWithoutInventingScopeChanges(t *testing.T) {
	p := Publication{Command: "history.order", Count: 7, Order: "date"}
	after, effects := p.Effects(cmdkernel.Owner{}, feature.LifecycleSummary{Path: "old"}, &Window{Loaded: 1}, Window{Loaded: 7}, &feature.ConfigurationSummary{})
	if after.Phase != "body-ready" || after.Path != "" || len(effects) != 2 || HistoryWindowFact.In(effects[0].After).Loaded != 7 || feature.ConfigurationFact.In(effects[1].After).Order != "date" {
		t.Fatal(after, effects)
	}
	p.Failed = true
	after, effects = p.Effects(cmdkernel.Owner{}, feature.LifecycleSummary{}, nil, Window{}, nil)
	if len(effects) != 1 || after.Phase != "body-failed" || HistoryWindowFact.In(effects[0].After) != nil {
		t.Fatal(after, effects)
	}
	repo := &gitread.Repo{}
	for _, tc := range []struct {
		external, failed, index bool
		action                  SnapshotStep
	}{{false, false, false, InvalidSnapshot}, {true, true, false, RetryExternal}, {true, false, true, InstallExternal}, {false, false, true, RestorePage}} {
		var err error
		var idx *gitread.HistoryIndex
		if tc.index {
			idx = &gitread.HistoryIndex{}
		}
		if tc.failed {
			err = errors.New("failed")
		}
		if got := SnapshotResult(err, idx, repo, gitread.Query{}, tc.external); got != tc.action {
			t.Fatal(got, tc)
		}
	}
	if _, changed := ChangedFilter(Filter{}, Filter{}, gitread.Query{Text: "new"}); !changed || !ForUndo("scope") || ForUndo("other") {
		t.Fatal("inverse")
	}
}

func TestPreparedFilterChangesOnlyRecordAcceptedEdits(t *testing.T) {
	w := PreparedWindow{}
	if c, err := w.FilterChange(false, nil); err != nil || c != nil {
		t.Fatal("no recording")
	}
	w.RecordUndo = true
	if c, err := w.FilterChange(true, nil); err != nil || c != nil {
		t.Fatal("failed read")
	}
	present := func() bool { return false }
	if _, err := w.FilterChange(false, present); err == nil {
		t.Fatal("unknown undo kind")
	}
	w.UndoKind = "filter"
	if _, err := w.FilterChange(false, func() bool { return true }); err == nil {
		t.Fatal("no projection")
	}
	w.Before = InstalledFilter(w.Request.Query, w.Requested)
	if c, err := w.FilterChange(false, present); err != nil || c != nil {
		t.Fatal("unchanged filter")
	}
	w.Request.Query.Text = "new"
	if c, err := w.FilterChange(false, present); err != nil || c == nil || c.Kind != "filter" || c.Before.Query.Text != "" || c.After.Query.Text != "new" {
		t.Fatal(c, err)
	}
}

func TestHistoryScopeEditsKeepTheirOriginAndError(t *testing.T) {
	p := Plan{Command: "history.scope"}
	if _, err := p.ScopeOperation(false, nil); err == nil {
		t.Fatal("missing reference operation")
	}
	failure := errors.New("original")
	for _, prepared := range []bool{false, true} {
		if refs, err := p.ScopeOperation(prepared, failure); refs != prepared || err != failure {
			t.Fatal(refs, err)
		}
	}
	p.Command = "history.condition.remove"
	if refs, err := p.ScopeOperation(false, nil); refs || err != nil {
		t.Fatal(refs, err)
	}
	if (State{}).ReferenceInput() || !(State{}).WithDraft((historyread.Draft{}).WithKind("提交 ID / 引用")).ReferenceInput() {
		t.Fatal("reference draft")
	}
}

func TestHistoryDetailRequiresMatchingFollowedFileTips(t *testing.T) {
	a := State{}.WithQuery(gitread.Query{Tips: []string{"one", "two"}}).WithFollow(true)
	b := State{}.WithQuery(gitread.Query{Tips: []string{"two", "one"}})
	d := DisplayedDetail{Kind: pagekind.File, Matches: true, SameSelection: true}
	check := func(other DetailSource, ready, remember bool) {
		t.Helper()
		c := d.WithReading(ReadingContext{Commit: "id", Busy: true}, a.DetailSource(), other)
		if c.SnapshotReady != ready || c.Preservable != remember || !c.Busy || c.Commit != "id" {
			t.Fatal(d, c)
		}
	}
	check(DetailSource{}, false, false)
	check(a.DetailSource(), true, true)
	check(b.DetailSource(), false, true)
	d.Kind = pagekind.History
	check(b.DetailSource(), true, true)
	d.Partial = true
	check(b.DetailSource(), false, true)
	d.Partial, d.Pending = false, true
	check(b.DetailSource(), false, false)
	d.Pending, d.SameSelection = false, false
	check(a.DetailSource(), true, false)
}
