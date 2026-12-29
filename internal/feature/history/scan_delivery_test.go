package history

import (
	"errors"
	"testing"
	"time"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func TestScanCompletionRejectsAnUnrelatedRowOrFocusBeforeErrors(t *testing.T) {
	s := linear().WithFind(workspacesnapshot.AppListFind{Enabled: true, Query: "key", Current: mid})
	q := (*LocateCriteria)(nil).Resolve(s.Find())
	terms := q.Terms()
	terms[0].Text = "changed"
	if !q.HasTerms() || q.Terms()[0].Text == "changed" || q.DraftError() != nil {
		t.Fatal("mutable resolution")
	}
	idx := &gitread.HistoryIndex{}
	scan := Track(q.Key(), idx, nil, time.Time{}).Delivered(Matched([]string{mid})).WithTarget(mid)
	if q.NeedsScan(scan, idx) || !q.NeedsScan(scan, nil) || q.DropMove(func() bool { return false }) || q.Scan(s, idx, scan, Enrichment{}).Progress() != nil {
		t.Fatal("single term should not start a progress counter")
	}
	multi := &LocateCriteria{terms: []gitread.HistoryTerm{{Text: "x"}, {Text: "y"}}}
	if multi.Scan(s, idx, scan, Enrichment{}).Progress() == nil {
		t.Fatal("multi-term progress missing")
	}
	yes, no := func() bool { return true }, func() bool { return false }
	fail := errors.New("failed")
	row := gitread.Commit{OID: mid}
	if v, clear := scan.ReceivePreview(mid, base, nil, row, nil); clear || v.Pending() != mid {
		t.Fatal("other preview")
	}
	if v, clear := scan.ReceivePreview(mid, mid, no, row, fail); !clear || v.Pending() != "" || v.Failure() != "" {
		t.Fatal("lost focus")
	}
	if v, clear := scan.ReceivePreview(mid, mid, yes, row, fail); clear || v.Failure() != "failed" {
		t.Fatal("missing failure")
	}
	if v, clear := scan.ReceivePreview(mid, mid, yes, row, nil); clear || !v.Result().HasPreview(mid) || scan.Result().HasPreview(mid) {
		t.Fatal("aliased preview")
	}
	for _, tc := range []struct {
		id               string
		focused, current func() bool
		err              error
		action           JumpResult
		failure          string
	}{
		{tip, nil, nil, nil, IgnoreJump, ""}, {mid, no, nil, fail, ClearJumpError, ""}, {mid, yes, no, fail, IgnoreJump, StaleProjection}, {mid, yes, yes, fail, IgnoreJump, "failed"}, {mid, yes, yes, nil, ApplyJump, ""},
	} {
		next, action := scan.ReceiveJump(tc.id, tc.focused, tc.current, tc.err)
		if action != tc.action || next.Failure() != tc.failure || (next.Pending() != "") != (tc.id != mid) {
			t.Fatal(tc.id, action, next.Failure())
		}
	}
	rows := s.RowIndex()
	if got := s.AfterJump(rows, mid); got.Row() != 1 || got.AfterJump(rows, "absent").Row() != -1 {
		t.Fatal("cursor remap")
	}
	if a := scan.TargetStep(s, rows, idx, Enrichment{}, mid); !a.Visible || a.Reveal || a.Row != 1 || scan.TargetStep(s, rows, idx, Enrichment{}, side).Visible {
		t.Fatal(a)
	}
	if !(ScanPage{Kind: pagekind.File, Indexed: true}).Available() || (ScanPage{Kind: pagekind.History, Indexed: true, Comparing: true}).Available() {
		t.Fatal("comparison was scanned")
	}
}

func TestScanActionUsesOnlyTheMatchingQuery(t *testing.T) {
	s := linear().WithFind(workspacesnapshot.AppListFind{Enabled: true, Query: "x", Current: mid})
	q := (*LocateCriteria)(nil).Resolve(s.Find())
	index := &gitread.HistoryIndex{}
	v := Track(q.Key(), index, nil, time.Time{})
	pending := v.Locate(q, index, false, ScanTask{Generation: 3, Busy: true})
	if pending.Generation != 3 || !pending.WaitForHits || !pending.Incomplete() || !pending.CanStep(0) {
		t.Fatal(pending)
	}
	cancel, err := pending.ActionFor(Plan{Mode: "cancel"}, s, feature.PresentationSummary{}, nil)
	if err != nil || !cancel.Reset || !cancel.Cancel || cancel.Key != q.Key() || cancel.After.Serial != 1 {
		t.Fatal(cancel, err)
	}
	if _, err := pending.ActionFor(Plan{Mode: "retry"}, s, feature.PresentationSummary{}, nil); err == nil {
		t.Fatal("invalid action")
	}
	v = v.Delivered(Matched([]string{mid, base}))
	view := v.Locate(q, index, false, ScanTask{})
	m := view.Steps(index, nil).ResolveMove(s, "next", index, v, Enrichment{}, s.RowIndex)
	action, err := view.ActionFor(Plan{Mode: "step", Direction: "next"}, s, feature.PresentationSummary{}, func(string) Move { return m })
	if err != nil || !action.Move.Delivery().Reveal || action.Move.Delivery().ID != base {
		t.Fatal(action, err)
	}
	steps := pending.Steps(index, nil).Plan(mid, "next").Delivery()
	if !steps.Queue || steps.Reveal || (Move{}).Delivery().Replace {
		t.Fatal(steps)
	}
	if view.FollowUp(v, s, "next", func() bool { return true }) != AdvanceHit || view.FollowUp(v, s, "", nil) != PreviewHit || view.FollowUp(v, linear(), "", nil) != Stay || v.Locate(q, index, true, ScanTask{}).FollowUp(v, s, "", nil) != Stay {
		t.Fatal("scan follow-up")
	}
	if v.Locate(q, nil, false, ScanTask{}).Steps(nil, func() FindResult { return FindResult{} }).Count() != 0 || LocalStep(FindResult{}) {
		t.Fatal("local fallback")
	}
}
func TestEnrichmentDelayAndBatchAdmissionAreIndependentOfTheHost(t *testing.T) {
	idx := &gitread.HistoryIndex{}
	now := time.Unix(1, 0)
	clock := func() time.Time { return now }
	e := Enrich(idx, Background{Started: now, Total: 8, Generation: 7}, Messages{})
	if e.Input("r", "p", "pause").Generation != "7" || e.CheckWindow(nil) != NoHistory {
		t.Fatal("worker ownership")
	}
	if !e.AcceptsBatch(idx, idx, Suspended(false)) || e.AcceptsBatch(idx, nil, Suspended(false)) || e.AcceptsBatch(idx, idx, Suspended(true)) {
		t.Fatal("accepted retired batch")
	}
	for _, task := range []WorkerTask{{Detail: true}, {Metadata: true}, {Busy: true}} {
		if _, _, read, clear := e.Schedule(task, Suspended(false), clock); read || clear {
			t.Fatal(task)
		}
	}
	if _, _, read, clear := e.Schedule(WorkerTask{}, Suspended(false), clock); !read || clear {
		t.Fatal("no work")
	}
	if next, _, read, clear := e.Schedule(WorkerTask{Error: "failed"}, Suspended(false), clock); read || !clear || next.Progress().Failure != "failed" {
		t.Fatal(next)
	}
	if next, changed := e.AddRows([]gitread.Commit{{OID: mid}}, true); !changed || next.Progress().Done != 1 || e.Progress().Done != 0 {
		t.Fatal("snapshot")
	}
	text := func(s string) string { return s }
	for _, reading := range []bool{true, false} {
		_, _, err := e.PrepareControl(Plan{Mode: "hide", Generation: "7"}, true, Suspended(false), idx, reading, now, text)
		if (err != nil) != reading {
			t.Fatal(reading, err)
		}
	}
}

func TestBatchOutcomeRejectsOldFailuresAndKeepsCacheOnRetry(t *testing.T) {
	idx := &gitread.HistoryIndex{}
	e := Enrich(idx, Background{Total: 4, Generation: 7}, Messages{})
	if next, got := e.Deliver(idx, nil, Suspended(false), nil, false, errors.New("late"), nil); got.Accepted || next.Progress().Failure != "" {
		t.Fatal(got)
	}
	if next, got := e.Deliver(idx, idx, Suspended(false), nil, false, errors.New("failed"), time.Now); !got.Accepted || !got.ClearError || got.InvalidateFind || next.Progress().Failure != "failed" {
		t.Fatal(got)
	}
	if next, got := e.Deliver(idx, idx, Suspended(false), []gitread.Commit{{OID: mid}}, true, nil, nil); !got.Accepted || !got.InvalidateFind || got.ClearError || next.Progress().Done != 1 {
		t.Fatal(got)
	}
}

func TestJumpRowUsesFinalProjection(t *testing.T) {
	rows := linear().RowIndex()
	var initial Tracker
	if v, row, ok := initial.JumpRow(rows, mid); !ok || row != 1 || v.Failure() != "" {
		t.Fatal(v, row, ok)
	}
	if v, _, ok := initial.JumpRow(rows, "missing"); ok || v.Failure() != MissingHit || initial.Failure() != "" {
		t.Fatal(v, ok)
	}
}
