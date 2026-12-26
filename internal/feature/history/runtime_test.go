package history

import (
	"errors"
	"regexp"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

func TestScanOwnershipCancellationDebounceAndDelivery(t *testing.T) {
	t0 := time.Unix(200, 0)
	one, two := &gitread.HistoryIndex{}, &gitread.HistoryIndex{}
	f := workspacesnapshot.AppListFind{Enabled: true, Query: "search"}
	v := Track("first", one, nil, t0)
	if !v.Matches(one, "first") || v.Matches(two, "first") || v.Matches(one, "") || v.Matches(one, "other") || !v.Owns(one, "first", "first", true) || v.Owns(one, "first", "first", false) || v.Owns(one, "first", "second", true) {
		t.Fatal("incomplete scan identity")
	}
	check := func(x Tracker, now time.Time, busy bool, task string, action ScanAction, delay time.Duration) {
		t.Helper()
		if a, d := x.Advance(now, busy, task); a != action || d != delay {
			t.Fatal(a, d, action, delay)
		}
	}
	check(v, t0, false, "", Wake, 140*time.Millisecond)
	check(v, t0.Add(140*time.Millisecond), false, "", ReadMatches, 0)
	check(v, t0, true, "old", Await, 0)
	check(v, t0, false, "failed", DropMove, 0)
	check(v.Failed("explicit"), t0, false, "", DropMove, 0)
	if v.Failed("explicit").Problem("fallback") != "explicit" || v.Problem("fallback") != "fallback" {
		t.Fatal("task error precedence")
	}
	pending := v.WithStep("next").WithTarget(tip)
	check(pending, t0, false, "", OpenTarget, 0)
	check(pending, t0, true, "", Await, 0)
	check(pending, t0, false, "error", DropMove, 0)
	if dropped, stop := pending.WithoutMove(); !stop || dropped.Step() != "" || dropped.Pending() != "" || pending.Pending() != tip || pending.Step() != "next" {
		t.Fatal("cancel changed the original request")
	}
	if _, stop := v.WithStep("next").WithoutMove(); stop {
		t.Fatal("stopped a highlight scan")
	}
	hits := Matched([]string{tip, mid})
	done := v.WithStep("next").Delivered(hits)
	if done.Step() != "" || done.Complete(one, "first") != hits || done.Complete(two, "first") != nil || v.Result() != nil {
		t.Fatal("stale delivery")
	}
	check(done, t0, false, "", Idle, 0)
	canceled := Canceled("first")
	if !canceled.Stopped() || !canceled.KeepCancellation(true, "first") || canceled.KeepCancellation(false, "first") || canceled.KeepCancellation(true, "second") || canceled.CanceledFor("") || canceled.WithIndex(one).Delivered(hits).Complete(one, "first") != nil {
		t.Fatal("cancellation forgotten")
	}
	for _, tc := range []struct {
		tracker    Tracker
		input      workspacesnapshot.AppListFind
		key        string
		run, reset bool
	}{
		{v, f, "first", true, false}, {v, workspacesnapshot.AppListFind{}, "first", false, true}, {v, workspacesnapshot.AppListFind{Enabled: true}, "first", false, true}, {v, f, "", false, true}, {Tracker{}, f, "", false, false}, {canceled, f, "first", false, false}, {canceled, f, "second", true, false}, {v, workspacesnapshot.AppListFind{Enabled: true, Pinned: "term"}, "term", true, false},
	} {
		if run, reset := tc.tracker.Reconcile(tc.input, tc.key); run != tc.run || reset != tc.reset {
			t.Fatal(tc, run, reset)
		}
	}
}
func TestScanPreviewsAreBoundedAndAttachedToOriginalIndex(t *testing.T) {
	rows := []gitread.Commit{{OID: tip, Message: "summary", SummaryOnly: true}, {OID: mid, Message: "needle", SummaryOnly: true}, {OID: base, Message: "full"}}
	s := State{}.WithCommits(rows).Rebuilt(nil)
	index := &gitread.HistoryIndex{}
	v := Track("needle", index, regexp.MustCompile("needle"), time.Now()).Delivered(Matched([]string{tip}))
	b := Enrich(index, Background{}, Messages{})
	if ids := v.Candidates(s, b, index); len(ids) != 1 {
		t.Fatal(ids)
	} else if _, ok := ids[tip]; !ok {
		t.Fatal(ids)
	}
	if v.NeedsPreview(s, b, index, -1) || v.NeedsPreview(s, b, index, 3) || v.NeedsPreview(s, b, index, 1) || v.NeedsPreview(s, b, index, 2) {
		t.Fatal("unnecessary preview")
	}
	p := v.WithTarget(tip)
	if !p.CanPreview(tip, tip) || p.CanPreview(mid, tip) || p.CanPreview(tip, mid) || v.CanPreview(tip, tip) {
		t.Fatal("changed jump")
	}
	co := gitread.Commit{OID: tip, Message: "summary\nneedle"}
	if got := p.WithPreview(co); got.NeedsPreview(s, b, index, 0) || p.Result().HasPreview(tip) {
		t.Fatal("old hit list mutated")
	}
	b = b.Extended([]gitread.Commit{co}, false)
	if p.NeedsPreview(s, b, index, 0) || !p.NeedsPreview(s, b, &gitread.HistoryIndex{}, 0) {
		t.Fatal("reused another index's messages")
	}
}
func TestEnrichmentAdvanceRetryPauseAndStaleIndex(t *testing.T) {
	now := time.Unix(52, 0)
	idx, other := &gitread.HistoryIndex{}, &gitread.HistoryIndex{}
	b := Enrich(idx, Background{Generation: 8, Done: 10, Total: 12}, Messages{})
	if b.Generation(idx) != 8 || b.Generation(other) != 9 || !b.Current(idx) || b.Current(other) {
		t.Fatal("wrong index generation")
	}
	if v, d, run := b.Advance(now, Suspended(false), true); run || d != 0 || !v.Progress().Started.IsZero() {
		t.Fatal("busy worker started twice")
	}
	if v, d, run := b.Advance(now, Suspended(true), false); run || d != 0 || !v.Progress().Started.Equal(now) {
		t.Fatal("paused work did not initialize")
	}
	next, delay, read := b.Advance(now, Suspended(false), false)
	if !read || delay != 0 || !next.Progress().Started.Equal(now) || !b.Progress().Started.IsZero() || next.Batch().start != 10 || next.Batch().index != idx {
		t.Fatal("start", next, delay)
	}
	failed := next.Failed(errors.New("broken pipe"), now)
	if f := failed.Progress(); f.Attempt != 1 || f.Generation != 9 || f.Failure == "" || !f.Retry.Equal(now.Add(2*time.Second)) {
		t.Fatal(f)
	}
	if v, d, r := failed.Advance(now, Suspended(false), false); v.Progress() != failed.Progress() || d != time.Second || r {
		t.Fatal("retry too soon")
	}
	if _, d, r := failed.Advance(now.Add(1750*time.Millisecond), Suspended(false), false); r || d != 250*time.Millisecond {
		t.Fatal(d)
	}
	retry, _, r := failed.Advance(now.Add(2*time.Second), Suspended(false), false)
	if !r || retry.Progress().Generation != 10 || retry.Progress().Failure != "" || !retry.Progress().Retry.IsZero() {
		t.Fatal("retry", retry)
	}
	done := retry.Extended([]gitread.Commit{{OID: tip}, {OID: mid}}, false)
	if !done.Progress().Complete || done.Progress().Attempt != 0 || done.Progress().Done != 12 || done.Blocks().Len() != 1 || retry.Blocks().Len() != 0 {
		t.Fatal("batch did not publish atomically")
	}
	if _, _, r := done.Advance(now, Suspended(false), false); r {
		t.Fatal("completed reader restarted")
	}
	hidden, paused, stop := failed.Control("hide", Suspended(true))
	if !hidden.Hidden() || !paused.Paused() || stop || hidden.Progress().Attempt != 1 || hidden.Progress().Failure == "" {
		t.Fatal("hiding interrupted the task")
	}
	pausedReader, paused, stop := failed.Control("pause", Suspended(false))
	if !stop || !paused.Paused() || pausedReader.Hidden() || pausedReader.Progress().Attempt != 0 || pausedReader.Progress().Failure != "" || !pausedReader.Progress().Retry.IsZero() {
		t.Fatal("pause")
	}
	suspended := pausedReader.Interrupted()
	if suspended.Progress().Generation != 11 || suspended.Progress().Done != 10 {
		t.Fatal("task generation lost")
	}
	resumed, paused, stop := suspended.Control("resume", paused)
	if stop || paused.Paused() || resumed.Progress().Done != 10 {
		t.Fatal("resume lost position")
	}
	permanent := hidden.Failed(errors.New("Permission denied"), now)
	if permanent.Hidden() {
		t.Fatal("permanent failure still hidden")
	}
	if _, _, r := next.Failed(errors.New("invalid path"), now).Advance(now, Suspended(false), false); r {
		t.Fatal("permanent failure retried")
	}
	reset := done.Starting(other, State{})
	if reset.Progress().Generation != done.Progress().Generation+1 || reset.Progress().Done != 0 || reset.Blocks().Len() != 0 || !reset.Progress().Complete {
		t.Fatal(reset)
	}
}
func TestFindPlanKeepsInvalidDraftAndMovesWithinFilteredRows(t *testing.T) {
	old := workspacesnapshot.AppListFind{Enabled: true, Query: "first", Current: tip}
	bad := "(/message unfinished"
	v, err := PrepareFind(old, Plan{Query: &bad}, false, FindResult{}, 5)
	if err != nil || v.Reset || !v.DropMove || v.Next.Current != tip || v.Next.PreviousTerms == "" || v.Next.Query != bad || v.After.Serial != 5 {
		t.Fatal(v, err)
	}
	expression := "/author Person OR /message two"
	literal, err := PrepareFind(old, Plan{Mode: "set", Query: &expression}, false, FindResult{}, 6)
	if err != nil || !literal.Reset || literal.Next.Query != "" || literal.Next.Pinned == "" || !literal.ClearTerms {
		t.Fatal(literal, err)
	}
	parsed, err := PrepareFind(old, Plan{Mode: "expression", Query: &expression}, false, FindResult{}, 6)
	if err != nil || !parsed.Next.Enabled || parsed.Next.Pinned == literal.Next.Pinned {
		t.Fatal(parsed, err)
	}
	edit, err := PrepareFind(parsed.Next, Plan{Mode: "edit", Target: "1"}, false, FindResult{}, 6)
	if err != nil || !edit.FocusText || edit.Next.Query != "two" || edit.Next.Editing != "1" {
		t.Fatal(edit, err)
	}
	updated := edit.Next
	updated.Query = "changed"
	pin, err := PrepareFind(updated, Plan{Mode: "pin"}, false, FindResult{}, 6)
	if err != nil || pin.Next.Query != "" || pin.Next.Editing != "" || pin.Next.Pinned == parsed.Next.Pinned {
		t.Fatal(pin, err)
	}
	discard, err := PrepareFind(edit.Next, Plan{Mode: "discard"}, false, FindResult{}, 6)
	if err != nil || discard.Next.Current != "" || discard.Next.Query != "" || discard.Next.Pinned != parsed.Next.Pinned {
		t.Fatal(discard, err)
	}
	rows := State{}.WithCommits([]gitread.Commit{{OID: tip, Message: "skip"}, {OID: mid, Message: "match"}, {OID: base, Message: "match"}}).Rebuilt(nil)
	f := workspacesnapshot.AppListFind{Query: "match"}
	hits := FindResult{}.Search(rows.Table(), "set", f, true, Messages{})
	if hits.Count() != 2 || hits.Capacity() != 2 || hits.Hit(0).ID != mid || hits.Filtered(rows.Table()).Len() != 2 {
		t.Fatal(hits)
	}
	step, err := PrepareFind(f, Plan{Direction: "previous"}, true, hits, 8)
	if err != nil || step.Row != 1 || step.Next.Current != base || step.After.Serial != 9 || step.After.Revision != base {
		t.Fatal(step, err)
	}
	f.Enabled = true
	step, err = PrepareFind(f, Plan{Direction: "next"}, true, hits, 9)
	if err != nil || step.Row != 1 || step.Next.Current != mid {
		t.Fatal(step, err)
	}
	f.Query = "matche"
	narrowed := hits.Search(rows.Table(), "set", f, true, Messages{})
	if narrowed.Count() != 0 || hits.Count() != 2 {
		t.Fatal("mutated old hits")
	}
	copy := hits.Hits()
	copy[0].ID = side
	if hits.Hit(0).ID != mid {
		t.Fatal("escaped hit list")
	}
}

func TestMoveUsesFullHitsAndOnlyCommitsAVisibleCursor(t *testing.T) {
	idx := &gitread.HistoryIndex{}
	s := linear().WithFind(workspacesnapshot.AppListFind{Enabled: true, Current: tip})
	b := Enrich(idx, Background{}, Messages{})
	scan := Track("key", idx, nil, time.Now())
	summary := FindSummary(s.Find(), 17)
	wait := FindSteps(nil, true, idx)
	queued := wait.Plan(tip, "next")
	if wait.NeedsLocal() || wait.Count() != 0 || queued.Direction() != "next" || queued.After(s, summary).Serial != 18 || queued.After(s, summary).Revision != tip || queued.NeedsRead() {
		t.Fatal(queued)
	}
	if !CanStep(true, true, 0) || CanStep(false, true, 1) || CanStep(true, false, 0) || !CanStep(true, false, 1) {
		t.Fatal("step availability")
	}
	matches := Matched([]string{tip, mid, side})
	all := FindSteps(matches, false, idx)
	if all.Count() != 3 || all.NeedsLocal() {
		t.Fatal("full list not used")
	}
	m := all.Plan(tip, "next").At(s, s.RowIndex(), idx, scan, b)
	if m.Hit().ID != mid || m.Hit().Row != 1 || m.NeedsRead() || m.After(s, summary).Revision != mid || m.After(s, summary).Serial != 18 || s.Find().Current != tip {
		t.Fatal("bad visible movement", m)
	}
	hidden := all.Plan(tip, "previous").At(s, s.RowIndex(), idx, scan, b)
	if !hidden.NeedsRead() || hidden.Hit().ID != side || hidden.Hit().Row != -1 || hidden.After(s, summary).Revision != tip {
		t.Fatal("hidden hit overwrote current", hidden)
	}
	preview := FindResult{}.Search(s.Table(), "rows", workspacesnapshot.AppListFind{Enabled: true, Query: "bbbb"}, false, Messages{})
	local := FindSteps(nil, false, nil).WithLocal(preview)
	if !local.NeedsLocal() || local.Count() != 1 || local.Plan("", "next").Hit().ID != mid {
		t.Fatal(local)
	}
	if stale := FindSteps(nil, false, idx).WithLocal(preview); stale.Count() != 0 || stale.Plan("", "next").After(s, summary).Serial != 17 {
		t.Fatal("indexed result moved on provisional hits")
	}
}
func TestCompletedScanOnlyPreviewsCurrentMatchingSummary(t *testing.T) {
	s := State{}.WithCommits([]gitread.Commit{{OID: tip, SummaryOnly: true, Message: "summary"}}).Rebuilt(nil).WithFind(workspacesnapshot.AppListFind{Current: tip})
	idx := &gitread.HistoryIndex{}
	v := Track("key", idx, regexp.MustCompile("body"), time.Now()).Delivered(Matched([]string{tip}))
	preview := func(v Tracker, s State) Tracker { return v.PreviewCurrent(s, s.RowIndex(), idx, Enrichment{}) }
	if got := preview(v, s); got.Pending() != tip || v.Pending() != "" {
		t.Fatal("missing preview", got)
	}
	if preview(v.WithTarget(mid), s).Pending() != mid || preview(v.Delivered(Matched([]string{mid})), s).Pending() != "" || preview(v.WithPreview(gitread.Commit{OID: tip}), s).Pending() != "" || preview(v, s.WithFind(workspacesnapshot.AppListFind{})).Pending() != "" {
		t.Fatal("preview replaced target or used an unmatched row")
	}
}

func TestScanRejectsRetiredIdentityAndKeepsPublishedInputs(t *testing.T) {
	now := time.Unix(20, 0)
	empty := Track("", nil, nil, now)
	if empty.Matches(nil, "") || Canceled("").CanceledFor("") {
		t.Fatal("empty identity taken as a scan")
	}
	idx, progress := &gitread.HistoryIndex{}, &gitread.HistoryProgress{}
	original := Track("source", nil, nil, now)
	v := original.WithIndex(idx).WithProgress(progress).WithDeadline(now)
	if original.Indexed() || original.Progress() != nil || !v.Indexed() || v.Progress() != progress || !v.Matches(idx, "source") || v.Owns(nil, "source", "source", true) {
		t.Fatal("published scan inputs lost or aliased")
	}
	if next, _ := v.Advance(now, false, ""); next != ReadMatches {
		t.Fatalf("explicit deadline ignored: %v", next)
	}
	if run, reset := v.Reconcile(workspacesnapshot.AppListFind{Query: "q"}, "source"); run || !reset {
		t.Fatal("disabled editor retained an active scan")
	}
	s := linear().WithFind(workspacesnapshot.AppListFind{Current: tip})
	if v.CheckCurrent(s) || v.WithTarget(tip).CanPreview(tip, tip) || v.Candidates(s, Enrichment{}, idx) != nil {
		t.Fatal("unresolved scan produced a preview")
	}
	finished := v.Delivered(Matched([]string{tip}))
	if finished.CheckCurrent(s.WithFind(workspacesnapshot.AppListFind{})) {
		t.Fatal("missing cursor became a preview")
	}
	for _, action := range []Plan{{Direction: "next"}, {Mode: "cancel"}, {Mode: "retry"}} {
		if action.LocateAction(true) || !action.LocateAction(false) {
			t.Fatalf("local and indexed find actions confused: %v", action)
		}
	}
}
func TestMoveIgnoresProvisionalHitsUntilTheRightSourceIsReady(t *testing.T) {
	s := State{}.WithCommits([]gitread.Commit{{OID: tip, SummaryOnly: true, Message: "summary"}}).Rebuilt(nil).WithFind(workspacesnapshot.AppListFind{Current: tip, Enabled: true})
	idx := &gitread.HistoryIndex{}
	hits := Matched([]string{tip})
	tracker := Track("key", idx, regexp.MustCompile("body"), time.Now()).Delivered(hits)
	rows := s.RowIndex()
	loaded := FindSteps(hits, false, nil)
	local := FindResult{}.Search(s.Table(), "rows", workspacesnapshot.AppListFind{Enabled: true, Query: "summary"}, false, Messages{})
	if loaded.NeedsLocal() || FindSteps(nil, true, nil).NeedsLocal() || local.Count() != 1 {
		t.Fatal("bad local source")
	}
	if m := loaded.Plan("", "next").At(s, rows, idx, tracker, Enrichment{}); m.Hit().Row != 0 || !m.NeedsRead() {
		t.Fatal("matched body still needs a preview", m)
	}
	if m := FindSteps(nil, false, nil).WithLocal(local).Plan("", "next").At(s, rows, idx, tracker, Enrichment{}); m.Hit().ID != tip || m.NeedsRead() {
		t.Fatal("literal result requested a preview", m)
	}
	if m := FindSteps(Matched(nil), false, idx).Plan("", "next").At(s, rows, idx, tracker, Enrichment{}); m.Hit().ID != "" || m.NeedsRead() {
		t.Fatal("empty match advanced", m)
	}
	if m := FindSteps(nil, true, nil).WithLocal(local).Plan("", "previous").At(s, rows, idx, tracker, Enrichment{}); m.Direction() != "previous" || m.Hit().ID != "" || m.Hit().Row != 0 {
		t.Fatal("request moved before its result", m)
	}
	hidden := s.WithFind(workspacesnapshot.AppListFind{Current: mid})
	if pending := tracker.Delivered(Matched([]string{mid})).PreviewCurrent(hidden, rows, idx, Enrichment{}).Pending(); pending != "" {
		t.Fatal("hidden row requested a preview", pending)
	}
	if tracker.NeedsPreview(linear(), Enrichment{}, idx, 0) || Track("key", idx, nil, time.Now()).NeedsPreview(s, Enrichment{}, idx, 0) {
		t.Fatal("preview of a full row or a query without a message")
	}
}

func TestScanPreviewsKeepMultipleDistinctRowsBeforeDelivery(t *testing.T) {
	idx := &gitread.HistoryIndex{}
	s := State{}.WithCommits([]gitread.Commit{{OID: tip, SummaryOnly: true, Message: "tip"}, {OID: mid, SummaryOnly: true, Message: "mid"}, {OID: base, Message: "root"}}).Rebuilt(nil)
	v := Track("scan", idx, regexp.MustCompile("body"), time.Now())
	targets := v.Candidates(s, Enrichment{}, idx)
	_, first := targets[tip]
	_, second := targets[mid]
	if len(targets) != 2 || !first || !second || v.NeedsPreview(s, Enrichment{}, idx, 2) {
		t.Fatal("expected just two summary rows", targets)
	}
}
