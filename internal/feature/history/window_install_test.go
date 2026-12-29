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
