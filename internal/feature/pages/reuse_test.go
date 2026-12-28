package pages

import (
	"context"
	"errors"
	"strings"
	"testing"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestExplicitReaderReuseRequiresPresentationAndAddresses(t *testing.T) {
	yes, no := func() bool { return true }, func() bool { return false }
	p := NewState("", "", pagekind.File)
	v := ReaderMatch{SameKey: true, ReusableFile: yes}
	if !p.SameReader(p, nil, v) || p.SameReader(p, nil, ReaderMatch{}) {
		t.Fatal("key")
	}
	v.ReusableFile = no
	if p.SameReader(p, nil, v) {
		t.Fatal("unusable file")
	}
	v.Visiting = true
	if p.WithKind(pagekind.History).SameReader(p, nil, v) {
		t.Fatal("temporary visit")
	}
	v.Visiting = false
	if !p.WithKind(pagekind.History).SameReader(p, nil, v) {
		t.Fatal("history")
	}
	rev := strings.Repeat("a", 40)
	pair := gitread.Comparison{Old: strings.Repeat("b", 40), New: rev}
	p = p.WithKind(pagekind.Compare).WithComparison(pair).WithPath("f")
	content := &filecontent.Content{Revision: rev}
	if !p.SameReader(p, content, v) || p.SameReader(p.WithMode(1), content, v) || p.SameReader(p.WithPath("other"), content, v) || p.SameReader(p.WithComparison(gitread.Comparison{New: "WORKTREE"}), content, v) {
		t.Fatal("comparison")
	}
	v.Explicit = no
	if p.SameReader(p, nil, v) {
		t.Fatal("implicit")
	}
	v.Explicit = yes
	if !p.SameReader(p, nil, v) {
		t.Fatal("explicit")
	}
	s := p.WithMode(1)
	if !s.SameReader(s, content, v) || s.SameReader(s, &filecontent.Content{Revision: "next"}, v) {
		t.Fatal("source")
	}
	s = s.WithComparison(gitread.Comparison{New: rev})
	if !s.SameReader(s, nil, v) {
		t.Fatal("ordinary file")
	}
	v.FileCount = 1
	v.FileMode = func() string { return "160000" }
	if s.SameReader(s, nil, v) || !s.WithFile(gitread.File{Mode: "160000"}).SameReader(s, nil, v) {
		t.Fatal("module")
	}
}
func TestWaitingForFixedContentMustStillVerifyTheLoadedBytes(t *testing.T) {
	no, yes := func() bool { return false }, func() bool { return true }
	fixed := &filecontent.Content{Revision: strings.Repeat("a", 40), Path: "new"}
	live := &filecontent.Content{Revision: "WORKTREE", Path: "new"}
	if MayWaitForReader(false, live, nil, nil) || !MayWaitForReader(true, nil, nil, nil) || !MayWaitForReader(true, fixed, nil, nil) || MayWaitForReader(true, live, yes, nil) || MayWaitForReader(true, live, no, no) || !MayWaitForReader(true, live, no, yes) {
		t.Fatal("before wait")
	}
	if VerifyReader(false, fixed, nil) || VerifyReader(true, fixed, no) || !VerifyReader(true, fixed, yes) || !VerifyReader(true, nil, nil) {
		t.Fatal("after wait")
	}
	p := NewState("", "", pagekind.Compare).WithSource("WORKTREE", "new").WithFile(gitread.File{OldPath: "old"})
	check := func(v *filecontent.Content, same bool) bool { return v == live && same }
	if !p.MatchesContent(p, live, check) || p.MatchesContent(p.WithFile(gitread.File{OldPath: "other"}), live, check) || p.MatchesContent(p, fixed, nil) || p.WithSource("WORKTREE", "other").MatchesContent(p, live, nil) {
		t.Error("content")
	}
}
func TestReaderAdmissionRereadsJobAfterStartingAParkedSnapshot(t *testing.T) {
	yes, no := func() bool { return true }, func() bool { return false }
	var d PendingDetail[int]
	if d.ReadingPending(false, false, false, false) || !d.ReadingPending(true, false, false, false) || !d.ReadingPending(false, true, false, false) || !d.ReadingPending(false, false, true, false) || !d.ReadingPending(false, false, false, true) || !d.ExpectSelection(true).ReadingPending(false, false, false, false) || !d.Park(DetailTarget[int]{Reading: new(int)}).ReadingPending(false, false, false, false) {
		t.Fatal("pending")
	}
	w := ReadWindow{}
	if x := w.InspectReader(true, no, nil, nil, nil); x.Blocked != "此命令需要应用窗口" {
		t.Fatal(x)
	}
	if x := w.InspectReader(true, yes, nil, nil, nil); !x.Wait {
		t.Fatal(x)
	}
	w.Posted = true
	busy := false
	if x := w.InspectReader(true, func() bool { return busy }, func() { busy = true }, nil, nil); !x.Wait || !busy {
		t.Fatal("did not join new job")
	}
	if x := w.InspectReader(false, no, nil, yes, nil); x.Blocked != "页面目标已变化，请重新选择" {
		t.Fatal(x)
	}
	if x := w.InspectReader(false, no, nil, no, no); x.Blocked == "" {
		t.Fatal(x)
	}
	if x := w.InspectReader(false, no, nil, no, yes); x != (ReaderDecision{}) {
		t.Fatal(x)
	}
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitForReader(ctx, done); err != context.Canceled {
		t.Fatal(err)
	}
	for _, want := range []error{nil, errors.New("read failed")} {
		done <- want
		if err := WaitForReader(t.Context(), done); err != want {
			t.Fatal(err)
		}
	}
}
func TestReadingArrivalOnlyChangesRequestedPresentation(t *testing.T) {
	if !(Arrival{}).PrepareNew(false, nil, nil) {
		t.Error("empty")
	}
	for _, s := range []string{"source", "old", "new", ""} {
		a := Arrival{Side: s, Line: 9}
		installed := false
		if a.PrepareNew(true, func(source bool) {
			installed = true
			if source != (s == "source") {
				t.Fatal(s)
			}
		}, func() bool {
			if !installed {
				t.Fatal("position before content")
			}
			return false
		}) {
			t.Fatal("failed position")
		}
		v := a.Reveal(true, true)
		if v.Phase != "positioned" || v.ShowDetails != (s != "") || (v.Preview == 1) != (s == "source") {
			t.Error(s, v)
		}
		if q := a.Reveal(false, false); q.Phase != "activated" || (q.Preview == 1) != (s != "") {
			t.Error(q)
		}
	}
	if (Arrival{Side: "new"}).Reveal(true, true).Phase != "activated" {
		t.Fatal("omitted line")
	}
}
