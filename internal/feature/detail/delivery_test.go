package detail

import (
	"errors"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestDetailReadSourceAndMergeStages(t *testing.T) {
	q := Read{Mode: 1}
	old := "kept"
	tree := q.PrepareList(List{Changing: true}, pagekind.History, false, false, func() string { return old })
	if tree.Kind != Tree || !tree.PreserveOnFileError || tree.ListRequest.RestorePath != "kept" || !tree.ListRequest.ExactPath {
		t.Fatal(tree.ListRequest)
	}
	if _, err := q.SideRequest(1, 1, gitread.File{}); err == nil {
		t.Fatal("empty side target")
	}
	if r, err := q.SideRequest(1, 1, gitread.File{Path: "p"}); err != nil || r.Kind != Side || r.File.Path != "p" {
		t.Fatal(r, err)
	}
	fixed := Read{}.PrepareList(List{}, pagekind.History, false, true, nil)
	if !fixed.Immediate(gitread.Commit{}) || fixed.Immediate(gitread.Commit{SummaryOnly: true}) {
		t.Fatal(fixed.Kind)
	}
	merge := Read{Kind: Changes, Pair: true}
	if !merge.LocalMerge(pagekind.History, 2, 1, false) || merge.LocalMerge(pagekind.History, 2, 1, true) || merge.LocalMerge(pagekind.History, 2, 2, false) || !merge.NeedsEndpoints(Result{}) {
		t.Fatal("wrong merge plan")
	}
	failure := Result{Failure: errors.New("list")}
	if merge.NeedsEndpoints(failure) || !merge.NeedsInputHandoff(failure, false) || merge.NeedsInputHandoff(failure, true) {
		t.Fatal("wrong failed replacement")
	}
	if merge.Delivery(failure, true) != KeepDisplay || merge.Delivery(failure, false) != RemoveDisplay || merge.Delivery(Result{}, false) != InstallContent {
		t.Fatal("old display")
	}
	merge.MergeStats = &gitread.PendingMerge{}
	if merge.NeedsInputHandoff(Result{}, false) || merge.Delivery(failure, false) != StatisticsError || merge.Delivery(Result{}, false) != MergeCounts {
		t.Fatal("statistics touched the document")
	}
}

func TestDetailReceiptsSeparateSnapshotAndCommand(t *testing.T) {
	r := Result{SelectedFile: gitread.File{Path: "new"}, Complete: gitread.Commit{OID: "abc"}}
	q := Read{Kind: Changes}
	q.Comparison.New = "abc"
	if _, ok := r.Completion("other", [2]gitread.Commit{}); ok {
		t.Fatal("wrong completion")
	}
	if v, ok := r.Completion("abc", [2]gitread.Commit{{OID: "abc", Author: "end"}, {OID: "abc", SummaryOnly: true}}); !ok || v.Author != "end" {
		t.Fatal(v, ok)
	}
	if r.Snapshot(false) != RestorePage || r.Snapshot(true) != RefreshPage || !q.RememberComparison(r, false) || q.RememberComparison(r, true) {
		t.Fatal("wrong snapshot")
	}
	if e := q.SelectionEffect(r, "old", cmdkernel.Target{}, cmdkernel.Target{}); e.Kind != "history.detail.ready" || e.Before.Path != "old" || e.After.Path != "new" {
		t.Fatal(e)
	}
	q.MergeStats = &gitread.PendingMerge{}
	if e := q.SelectionEffect(r, "later", cmdkernel.Target{}, cmdkernel.Target{}); e.Kind != "history.detail.statistics.ready" || e.After.Path != "later" {
		t.Fatal(e)
	}
	r.ContentError = errors.New("content")
	e, after := q.PageEffect(r, "open", cmdkernel.Owner{PageID: "p"}, feature.LifecycleSummary{Phase: "reading"})
	if e.Kind != "page.body.content-failed" || after.Phase != "body-content-failed" || after.Operation != "open" || after.Path != "new" || after.Revision != "abc" || feature.BodyFact.In(e.After).Path != "new" {
		t.Fatal(e, after)
	}
	r.Failure = r.ContentError
	if r.Snapshot(true) != RetryRefresh || r.Snapshot(false) != RestorePage || q.RememberComparison(r, false) {
		t.Fatal("lost refresh retry")
	}
}

func TestDetailAdmissionAndContinuationAreIndependent(t *testing.T) {
	r := Read{Kind: Shallow}
	err := errors.New("failed")
	if !r.CanBegin(false, false, nil) || r.CanBegin(true, false, nil) || !r.CanBegin(true, true, nil) || !r.CanBegin(true, false, err) {
		t.Fatal("shallow admission")
	}
	for _, kind := range []Kind{0, Changes, Tree, Side, Shallow + 1} {
		r.Kind = kind
		if r.CanBegin(false, false, nil) || r.CanBegin(false, true, nil) != (kind >= Changes && kind <= Side) {
			t.Fatal(kind)
		}
	}
	yes := func() bool { return true }
	if RetryHead(false, gitread.ErrReadHeadChanged, nil) || RetryHead(true, err, nil) || !RetryHead(true, gitread.ErrReadHeadChanged, yes) || RetryHead(true, gitread.ErrReadHeadChanged, func() bool { return false }) {
		t.Fatal("stale head retry")
	}
	pending := &gitread.PendingMerge{}
	v := Result{}
	if !v.ContinueMerge(true, pending) || v.ContinueMerge(true, nil) || v.ContinueMerge(false, pending) {
		t.Fatal("publication")
	}
	v.Failure = err
	if v.ContinueMerge(true, pending) {
		t.Fatal("list failure")
	}
	v.Failure, v.ContentError = nil, err
	if v.ContinueMerge(true, pending) {
		t.Fatal("content failure")
	}
}

func TestContentUpdateKeepsTreePreviewAndMessageSeparate(t *testing.T) {
	r := Read{Mode: 2, Kind: Tree}
	if v := r.ContentUpdate(&Result{}, false); v.Mode != 1 || !v.EmptyTree || v.Notice != "选择文件查看内容" || v.CompleteSelection {
		t.Fatal(v)
	}
	loaded := Result{SelectedFile: gitread.File{Path: "path"}}
	if v := r.ContentUpdate(&loaded, true); !v.HasFile || v.EmptyTree || v.Notice != "" || !v.CompleteSelection {
		t.Fatal(v)
	}
	r.Kind = Changes
	if v := r.ContentUpdate(&Result{}, true); v.Mode != 2 || v.EmptyTree || v.Notice != "此范围没有文件改动" {
		t.Fatal(v)
	}
	loaded.Files = []gitread.File{loaded.SelectedFile}
	if v := r.ContentUpdate(&loaded, false); v.Notice != "" || v.Shallow || v.CompleteSelection {
		t.Fatal(v)
	}
	r.Kind = Shallow
	if v := r.ContentUpdate(&Result{}, false); !v.Shallow || !v.CompleteSelection || v.Notice == "" {
		t.Fatal(v)
	}
	r.Kind = Side
	if v := r.ContentUpdate(&Result{}, false); v.CompleteSelection || v.EmptyTree || v.Notice != "" {
		t.Fatal(v)
	}
}
