package pages

import (
	"errors"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestDisplayKeysAndLiveEditing(t *testing.T) {
	s := NewState("f", "title", pagekind.File).WithMode(1).WithCommit(gitread.Commit{OID: "abc"}).WithComparison(gitread.Comparison{Old: "a", New: "b"}).WithScope("all")
	key := s.DetailKey(true, true, "q")
	if !key.Matches(key) || !key.Matches(s.WithPath("different").DetailKey(true, true, "q")) {
		t.Fatal("path is separate")
	}
	for i, v := range []State{s.WithMode(2), s.WithCommit(gitread.Commit{OID: "def"}), s.WithComparison(gitread.Comparison{Old: "c", New: "b"}), s.WithScope("staged")} {
		if key.Selection == v.Selection() || key.Matches(v.DetailKey(true, true, "q")) {
			t.Errorf("owner %d", i)
		}
	}
	for i, k := range []DetailKey{s.WithSide(1).DetailKey(true, true, "q"), s.DetailKey(false, true, "q"), s.WithOnlyFile(false).DetailKey(true, true, "q"), s.DetailKey(true, false, "q"), s.DetailKey(true, true, "r")} {
		if key.Selection != k.Selection || key.Matches(k) {
			t.Errorf("display %d", i)
		}
	}
	if !s.WithKind(pagekind.History).DetailKey(true, false, "").Matches(key) {
		t.Fatal("history depends on file filter")
	}
	var d PendingDetail[int]
	v := DetailDisplay{SameDetail: true, SamePath: true}
	if d.DisplaySnapshot(v) || d.TargetPending(func() bool { t.Fatal("no selection"); return false }) {
		t.Fatal("idle")
	}
	v.Busy = true
	if !d.DisplaySnapshot(v) {
		t.Fatal("busy")
	}
	v.Busy = false
	v.ReplacingHistory = true
	if !d.DisplaySnapshot(v) {
		t.Fatal("history")
	}
	v.ReplacingHistory = false
	d = d.ExpectSelection(true)
	if !d.DisplaySnapshot(v) || !d.TargetPending(func() bool { return false }) || d.TargetPending(func() bool { return true }) {
		t.Fatal("selection")
	}
	v.SamePath = false
	if d.DisplaySnapshot(v) {
		t.Fatal("new path")
	}
	v.SamePath = true
	v.SameDetail = false
	if d.DisplaySnapshot(v) {
		t.Fatal("new identity")
	}
	v.SameDetail = true
	v.Editing = true
	if d.DisplaySnapshot(v) {
		t.Fatal("live composer")
	}
	v.Loading = true
	if !d.DisplaySnapshot(v) || d.Park(DetailTarget[int]{Selected: true, Mode: new(int)}).DisplaySnapshot(v) {
		t.Fatal("mode replacement")
	}
}
func TestPageReadVisibilityAndRevisionPrecedence(t *testing.T) {
	f := NewState("", "", pagekind.File)
	w := f.WithKind(pagekind.Working)
	if f.HistoryReplacesDetail(true, false) || !f.HistoryReplacesDetail(true, true) || w.HistoryReplacesDetail(false, true) || !w.HistoryReplacesDetail(true, false) {
		t.Fatal("history")
	}
	never := func() map[string]int { t.Fatal("unavailable"); return nil }
	for _, v := range []WorkingStatus{{Loading: true}, {Busy: true}, {Failure: "err"}, {Dirty: true}, {RefreshPending: true}} {
		if w.WorkingCounts(v, never) != nil {
			t.Error(v)
		}
	}
	if f.WorkingCounts(WorkingStatus{}, never) != nil || w.WorkingCounts(WorkingStatus{}, func() map[string]int { return map[string]int{"k": 2} })["k"] != 2 {
		t.Fatal("visibility")
	}
	if f.SearchRevision(func() string { return "head" }) != "head" {
		t.Fatal("head")
	}
	f = f.WithRevision("src")
	if f.SearchRevision(nil) != "src" {
		t.Fatal("source")
	}
	f = f.WithComparison(gitread.Comparison{New: "pair"})
	if f.SearchRevision(nil) != "pair" || f.WithKind(pagekind.Working).SearchRevision(nil) != "WORKTREE" {
		t.Fatal("pair")
	}
	if ReadStatus(nil) != "ready" || ReadStatus(errors.New("partial")) != "failed" {
		t.Fatal("status")
	}
}

func TestDetailCompletionIsIndependentOfRenderedText(t *testing.T) {
	for i := 0; i < 8; i++ {
		if DetailSettled(i&1 != 0, i&2 != 0, i&4 != 0) != (i != 0) {
			t.Error(i)
		}
	}
}
