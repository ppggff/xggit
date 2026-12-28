package pages

import (
	"slices"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func TestRestoreContractsKeepOwnerAndBindingPrecedence(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	if MayRestoreSnapshot(true, true, nil) || MayRestoreSnapshot(false, false, nil) || MayRestoreSnapshot(false, true, no) || !MayRestoreSnapshot(false, true, yes) {
		t.Fatal("snapshot eligibility")
	}
	missing := (RestoreContract{}).Admit(nil, nil)
	if !missing.Report || missing.Fail || missing.Proceed || missing.Reason != "恢复读取缺少原执行合同" {
		t.Fatal(missing)
	}
	if c := (RestoreContract{Execution: true}).Admit(nil, nil); !c.Report || !c.Fail || c.Proceed {
		t.Fatal(c)
	}
	for _, v := range []RestoreContract{{Execution: true, Reading: true}, {Execution: true, Undo: true}} {
		if got := v.Admit(no, nil); got != (RestoreDecision{}) {
			t.Fatal(got)
		}
		if got := v.Admit(yes, no); !got.Fail || got.Report || got.Reason != MissingSnapshot || got.Proceed {
			t.Fatal(got)
		}
		if got := v.Admit(yes, yes); got != (RestoreDecision{Proceed: true}) {
			t.Fatal(got)
		}
	}
	if RestoreSource(false, false) != NewRestoreBinding || RestoreSource(false, true) != UseReadingBinding || RestoreSource(true, true) != UseUndoBinding || RestoreSource(true, false) != UseUndoBinding {
		t.Fatal("binding precedence")
	}
	if ReaderForRestore(false, false) != MissingReader || ReaderForRestore(true, true) != ReadSavedBlame || ReaderForRestore(true, false) != ReadSavedBlame || ReaderForRestore(false, true) != ReadSavedPage {
		t.Fatal("reader precedence")
	}
}
func TestRestoreTargetsRequireTheirOwnResultAndRespectLiveHead(t *testing.T) {
	repo := &gitread.Repo{Path: "tree", Common: "common"}
	v := RestoreTarget{Kind: pagekind.Commit, Commit: "c", Source: "s", Path: "file", Location: "tree"}
	req, legacy := v.Request(repo.Identity())
	want := historyread.RestoreRequest{Kind: string(pagekind.Revision), Commit: "c", Revision: "s", Path: "file", Location: "tree", Common: "common"}
	if req != want || legacy == nil || legacy.Kind != pagekind.Revision || legacy.Query.Limit != 200 || !slices.Equal(legacy.Query.Tips, []string{"c"}) || legacy.Notice != "此页显示目标提交及其祖先；原历史筛选条件已保留。" {
		t.Fatal(req, legacy)
	}
	result := historyread.RestoreResult{Request: req, Repo: repo, Commit: gitread.Commit{OID: "c"}}
	if !RestoreMatches(req, result) {
		t.Fatal("rejected own result")
	}
	for _, change := range []func(*historyread.RestoreResult){
		func(r *historyread.RestoreResult) { r.Repo = nil }, func(r *historyread.RestoreResult) { r.Repo = &gitread.Repo{Common: "another"} },
		func(r *historyread.RestoreResult) { r.Request.Location = "other" }, func(r *historyread.RestoreResult) { r.Commit.OID = "wrong" },
	} {
		bad := result
		change(&bad)
		if RestoreMatches(req, bad) {
			t.Error("accepted foreign result", bad)
		}
	}
	v.Kind = pagekind.Working
	v.Reading.Scope = "staged"
	live, legacy := v.Request(repo.Identity())
	if live.Commit != "" || legacy != nil {
		t.Fatal(live, legacy)
	}
	result.Request = live
	if !RestoreMatches(live, result) {
		t.Fatal("required old head")
	}
	v.Kind = pagekind.Commit
	v.Commit = ""
	if _, legacy := v.Request("c"); legacy != nil {
		t.Fatal("empty commit upgraded")
	}
}
func TestRestoredPageRequiresEveryDisplayedField(t *testing.T) {
	saved := RestoreIdentity{Kind: pagekind.Compare, Comparison: gitread.Comparison{Old: "a", New: "b"}, Path: "file", Scope: "scope", Mode: 2, Side: 1, Source: "source", Artifact: "diff"}
	p := NewState("p", "", saved.Kind).WithComparison(saved.Comparison).WithPath(saved.Path).WithRevision(saved.Source).WithMode(saved.Mode).WithSide(saved.Side).WithScope(saved.Scope)
	if k, ok := p.RestoredKind(saved, saved.Artifact); !ok || k != saved.Kind {
		t.Fatal(k, ok)
	}
	for i, bad := range []State{p.WithKind(pagekind.File), p.WithComparison(gitread.Comparison{Old: "b", New: "a"}), p.WithPath("new"), p.WithRevision("r"), p.WithScope("other"), p.WithMode(1), p.WithSide(0)} {
		if _, ok := bad.RestoredKind(saved, saved.Artifact); ok {
			t.Error("accepted change", i)
		}
	}
	if _, ok := p.RestoredKind(saved, "raw"); ok {
		t.Fatal("changed artifact")
	}
}
