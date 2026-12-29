package history

import (
	"context"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

func TestWindowUpdateDistinguishesReplacementFromExpansion(t *testing.T) {
	v := WindowUpdate{}
	if v.Step(0) != ResetRows || v.Step(3) != ResumeLive || !v.ReplaceFilter(nil) || !v.StopDetail() {
		t.Fatal(v)
	}
	v.More = true
	if _, _, ok := v.Start(gitread.Query{}, Window{}, 0); ok || v.Step(1) != KeepRows || v.ReplaceFilter(nil) {
		t.Fatal(v)
	}
	v.Replace, v.External, v.Expansion = true, true, true
	if q, start, ok := v.Start(gitread.Query{}, Window{Start: 3}, 5); !ok || start != 5 || q.Skip != 5 || v.Step(3) != FinishExpansion || v.StopDetail() {
		t.Fatal(q, start)
	}
	s := linear().WithGraphX(9).WithRow(2).Adding(base)
	next := s.ResetWindow().RestoredSelection(nil, mid)
	if !next.Selected().Has(mid) || next.Selected().Has(base) || next.Row() != -1 || next.GraphX() != 0 || !s.Selected().Has(base) {
		t.Fatal("selection replacement")
	}
	if s.RestoredSelection([]string{tip, mid}, base).Selected().Len() != 2 || s.InitialCommit(side).OID != tip || s.InitialCommit(mid).OID != mid {
		t.Fatal("initial commit")
	}
	if !s.ExternalRow(mid).ReplaceSummary(tip, true) || s.ExternalRow(side).ReplaceSummary(tip, true) || !s.ParentNowAvailable(true, false, 1, "") {
		t.Fatal("external update")
	}
	if !s.ExpandDetail(base, base, s.Selected().Revision(), false, func() bool { return false }) || s.ExpandDetail(base, mid, s.Selected().Revision(), false, nil) {
		t.Fatal("expansion identity")
	}
}
func TestWindowUpdateKeepsLiveDetailAndRemapsAnchors(t *testing.T) {
	s := linear().WithRow(0).Adding(tip)
	v := ReadingContext{Commit: tip, SameParents: true, SnapshotReady: true, Preservable: true}
	if c := s.ReadingChange(v, s.Commit(0), 1); !c.KeepSelection || !c.KeepDetail || c.Remember {
		t.Fatal(c)
	}
	v.Refresh, v.ExplicitPair = true, true
	if c := s.Adding(mid).ReadingChange(v, s.Commit(0), 2); !c.KeepSelection || c.KeepDetail || !c.Remember || !c.ClearPair {
		t.Fatal(c)
	}
	if c := s.ReadingChange(v, s.Commit(0), 0); c.KeepSelection || !c.Remember {
		t.Fatal(c)
	}
	at := stdwidgets.ListPosition{Row: 1, Offset: 5}
	if p, ok := s.PagedPosition(tip, at); !ok || p.Offset != 5 || p.Row != 0 {
		t.Fatal(p)
	}
	if p, ok := s.PagedPosition(side, at); ok || p != at {
		t.Fatal(p)
	}
	if a := s.ReadingAnchor(mid, at); a.Restore || a.Reveal {
		t.Fatal(a)
	}
	if !s.ReadingAnchor(base, at).Restore || !s.ReadingAnchor(side, at).Reveal || s.ResumeCursor(side, mid).Cursor() != mid || s.ResumeCursor(tip, mid).Cursor() != tip {
		t.Fatal("anchor")
	}
	if !NeedDetail(false, false) || NeedDetail(true, false) {
		t.Fatal("stage")
	}
}
func TestWindowUpdateContinuesOnlyTheOriginalRequest(t *testing.T) {
	if a := AfterRead(true, false, true, true, true, true); !a.Advance || !a.Page || !a.Search || a.Recent || a.Detail {
		t.Fatal(a)
	}
	if !CommandRead(false, true) || CommandRead(false, false) {
		t.Fatal("admission")
	}
	if _, err := (Queries{}).Retry(RetryContext{}); err == nil {
		t.Fatal("missing retry")
	}
	q := Queries{}.Start(QueryFailure{Kind: "code"})
	q = q.Settled(q.Attempt(), context.Canceled)
	if f, err := q.Retry(RetryContext{Search: true}); err != nil || !f.CodeSearch() {
		t.Fatal(f, err)
	}
	if linear().MetadataRow(mid, nil, Enrichment{}).OID != mid || linear().MetadataRow(side, nil, Enrichment{}).OID != "" {
		t.Fatal("metadata")
	}
	if v := (&InputChange{}).Route("history.search", "convert", "code.search"); !v.Convert || !v.OpenCode || v.Record {
		t.Fatal(v)
	}
}

func TestReceiveRowsRestoresSelectionAndViewportIndependently(t *testing.T) {
	initial := linear().WithRow(2).Adding(base)
	saved := &RowCheckpoint{Selected: []string{mid, tip}, Commit: mid, Top: tip}
	got, change := initial.ReceiveRows(false, 3, base, "", saved)
	if !change.Restore || change.Action != RestoreDetails || change.Center != 1 || change.Top != 0 || got.Row() != 1 || !got.Selected().Is([]string{tip, mid}) {
		t.Fatal(got.Row(), change)
	}
	saved.Selected[0] = base
	if !got.Selected().Has(mid) || !initial.Selected().Has(base) || initial.Row() != 2 {
		t.Fatal("changed the original or kept the checkpoint slice")
	}
	saved = &RowCheckpoint{Commit: side, Top: base}
	got, change = initial.ResetWindow().ReceiveRows(false, 3, mid, "", saved)
	if !change.Restore || change.Action != RestoreDetails || change.Center != -1 || change.Top != 2 || got.Row() != -1 || !got.Selected().Has(side) {
		t.Fatal(got.Row(), change)
	}
	saved = &RowCheckpoint{Commit: tip, Top: side}
	_, change = initial.ReceiveRows(false, 3, mid, "", saved)
	if change.Center != 0 || change.Top != -1 {
		t.Fatal(change)
	}
	saved.Top = ""
	if _, change = initial.ReceiveRows(false, 3, mid, "", saved); change.Top != -1 {
		t.Fatal(change)
	}
}
func TestReceiveRowsHonorsAdvancementCurrentAndFirstSelection(t *testing.T) {
	s := linear().WithRow(2).Adding(base)
	for _, id := range []string{side, mid} {
		got, change := s.ReceiveRows(true, 3, id, "", &RowCheckpoint{Commit: tip})
		if change.Restore || change.Action != KeepDetails || change.Center != -1 || change.Top != -1 || !got.Selected().Has(base) || got.Row() != map[string]int{side: 2, mid: 1}[id] {
			t.Fatal(id, got.Row(), change)
		}
	}
	if _, change := s.ReceiveRows(false, 0, mid, tip, nil); change.Action != KeepDetails {
		t.Fatal(change)
	}
	if _, change := (State{}).ReceiveRows(false, 0, mid, "", nil); change.Action != ClearDetails {
		t.Fatal(change)
	}
	got, change := s.ReceiveRows(false, 3, mid, "", &RowCheckpoint{Selected: []string{tip}, Top: tip})
	if !change.Restore || change.Action != ChooseCommit || change.Center != 1 || change.Top != -1 || change.Initial.OID != mid || got.Row() != 1 || !got.Selected().Has(tip) || !got.Selected().Has(mid) {
		t.Fatal(change)
	}
	change.Initial.Parents[0] = "edit"
	if got.Commit(1).Parents[0] != base {
		t.Fatal("commit aliases the returned plan")
	}
	hidden := State{}.WithCommits([]gitread.Commit{{OID: tip}}).WithRow(-1)
	got, change = hidden.ReceiveRows(false, 1, side, "", nil)
	if change.Action != ChooseCommit || change.Center != -1 || got.Row() != -1 || change.Initial.OID != tip || !got.Selected().Has(tip) {
		t.Fatal(change)
	}
}
