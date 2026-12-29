package history

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func TestHistoryLocationPreparationAndAppliedScope(t *testing.T) {
	repo := &gitread.Repo{Path: "repo", Head: tip}
	s := linear().WithQuery(gitread.Query{Tips: []string{tip}}).WithFolds(map[string]bool{tip: true})
	input := LocationInputState{Kind: pagekind.History, OID: mid, Target: "main", PageSize: 20, AutoLimit: 200}
	if !input.StopPrimary() {
		t.Fatal("ordinary history read not stopped")
	}
	if _, hit := s.PrepareLocation(input, repo, nil, nil, nil); hit == nil || !hit.KeepWindow || hit.Commit.OID != mid {
		t.Fatal(hit)
	}
	input.Busy = true
	if read, hit := s.PrepareLocation(input, repo, nil, nil, nil); hit != nil || read.Target != mid || !read.FromHistory {
		t.Fatal(read, hit)
	}
	input.Busy = false
	input.Refresh = true
	if input.StopPrimary() {
		t.Fatal("refresh discarded its primary read")
	}
	read, hit := s.PrepareLocation(input, repo, nil, nil, nil)
	if hit != nil || !read.Refresh || read.Target != mid || read.Scope.Query().Limit != 20 || read.Scope.Query().Skip != 0 || !read.Folds[tip] || read.AutoLimit != 200 {
		t.Fatal(read, hit)
	}
	delete(read.Folds, tip)
	if !s.Folds()[tip] {
		t.Fatal("caller owns live folds")
	}
	input.Refresh = false
	input.OID = ""
	if read, hit = s.PrepareLocation(input, repo, nil, nil, nil); hit != nil || read.Target != "main" {
		t.Fatal(read, hit)
	}
	input.Kind = pagekind.Search
	if input.StopPrimary() {
		t.Fatal("stopped unrelated primary")
	}
}

func TestHistoryLocationContractAndSource(t *testing.T) {
	p := Plan{Target: "branch"}
	latest, e := p.LocateRoute("history.latest", "button")
	if e != nil || !latest.Main || !latest.Latest || latest.Request.Target != "HEAD" || p.Target != "branch" {
		t.Fatal(latest, e)
	}
	if dest, ref, oid := latest.MainTarget("branch", "ref", tip); dest != "latest" || ref != "" || oid != "" {
		t.Fatal(dest, ref, oid)
	}
	v, e := (Plan{Target: "HEAD"}).LocateRoute("history.locate", "automation")
	if e != nil || !v.Main || v.Latest {
		t.Fatal(v, e)
	}
	if d, r, oid := v.MainTarget("head", "ref", tip); d != "head" || r != "ref" || oid != "" {
		t.Fatal(d, r, oid)
	}
	if got, err := v.Request.Destination("repo", tip, nil); err != nil || got.OID != tip {
		t.Fatal(got, err)
	}
	if _, e = p.LocateRoute("unknown", ""); e == nil {
		t.Fatal("unsupported")
	}
	ready := MainLocation{Active: true, Present: true, SameRepository: true, Kind: pagekind.History}
	if ready.Check() != nil {
		t.Fatal("not ready")
	}
	ready.Dormant = true
	ready.Inputs = true
	if ready.Check() == nil {
		t.Fatal("unverified dormant page")
	}
	ready.MatchingSnapshot = true
	if ready.Check() != nil {
		t.Fatal("valid saved snapshot")
	}
	ready.Busy = true
	if ready.Check() == nil || LocationAvailable(true, false) == nil || LocationAvailable(false, true) == nil || LocationAvailable(false, false) != nil {
		t.Fatal("busy or modal state ignored")
	}
	if _, ok := p.SearchLocation(historyread.NewDraft()); ok {
		t.Fatal("plain search interpreted as revision")
	}
	args := Plan{Kind: "ref", Query: cmdexec.Text("main"), Regexp: cmdexec.Bool(true)}
	d := State{}.WithLocationDraft(args).Draft()
	if v, ok := args.SearchLocation(d); !ok || v.Target != "main" || d.Text() != "main" || d.Kind() != "提交 ID / 引用" || !d.Regexp() {
		t.Fatal(d, v)
	}
	before := cmdkernel.Target{Reference: "current"}
	if e := LocationInput(before, "", "old"); e.Kind != "history.location.requested" || e.Before.Reference != "old" || e.After.Reference != "current" {
		t.Fatal(e)
	}
	if e := LocationInput(before, "new", "old"); e.Kind != "sidebar.cursor.applied" || e.After.Reference != "new" || before.Reference != "current" {
		t.Fatal(e)
	}
	state := LocationState{RequestID: "r"}
	chosen := []gitread.Commit{{OID: tip}}
	if state.Observed(nil, "", false).Phase != "locating" || state.Observed(chosen, "d", true).Phase != "reading" || state.Observed(chosen, "d", false).Phase != "ready" || state.Phase != "" {
		t.Fatal("location phase")
	}
}
