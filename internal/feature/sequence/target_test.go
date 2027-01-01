package sequence

import (
	"encoding/json"
	"errors"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestCapturedOwnersRejectAmbiguityReplacementAndImplicitRetargeting(t *testing.T) {
	owner := Owners[string, string, string]{
		Owner: "r", Page: "b", Sources: map[string]string{"r": "a", "other": "c"}, Pages: map[string]uint64{"a": 1, "b": 2, "c": 3},
		Original:          func(v string) string { return v },
		RepositoryMatches: func(r, key string) bool { return r == key || key == "alias" },
		PageMatches: func(r, p, id string) bool {
			return (r == "r" && p != "c" || r == "other" && p == "c") && (id == p || id == "shared")
		},
		Available:     func(r, c string) bool { return c != "gone" },
		Present:       func(r, p string, n uint64) bool { return n > 0 },
		RepositoryKey: func(r string) string { return r }, PageKey: func(p string) string { return p },
		Current: func(r, p string) (bool, bool) { return r == "r", p == "a" },
	}
	rule, _, _, _ := (feature.Definition{Target: feature.TargetPolicy{WhenPage: feature.ByPageScope}, Parameters: []feature.Parameter{{Name: "page"}, {Name: "repository"}}}).TargetParameters()
	scope := Scope{Repository: true, Target: rule}
	for _, tc := range []struct{ repository, page, expectedRepo, expectedPage string }{
		{"", "", "r", "b"}, {"r", "", "r", "b"}, {"other", "", "other", "c"}, {"", "a", "r", "a"},
		{"r", "a", "r", "a"}, {"alias", "", "", ""}, {"", "shared", "", ""}, {"missing", "", "", ""}, {"other", "a", "", ""},
	} {
		values := map[string]json.RawMessage{"scope": []byte(`"page"`)}
		if tc.repository != "" {
			values["repository"], _ = JSON(tc.repository)
		}
		if tc.page != "" {
			values["page"], _ = JSON(tc.page)
		}
		r, p, err := owner.Resolve(scope, values)
		if (err == nil) != (tc.expectedRepo != "") || r != tc.expectedRepo || p != tc.expectedPage {
			t.Fatal(tc, r, p, err)
		}
		if err == nil && (string(values["repository"]) != `"`+r+`"` || string(values["page"]) != `"`+p+`"`) {
			t.Fatal(values)
		}
	}
	for _, bad := range []string{"{", "2"} {
		if _, _, err := owner.Resolve(scope, map[string]json.RawMessage{"panel": []byte(bad)}); err == nil {
			t.Fatal("wrong selector type", bad)
		}
	}
	noScope := Scope{Target: scope.Target}
	if r, p, err := owner.Resolve(noScope, nil); err != nil || r != "" || p != "" {
		t.Fatal(r, p, err)
	}
	scope.Target = feature.TargetPolicy{WhenPage: feature.ByPageScope}
	if _, _, err := owner.Resolve(scope, nil); err == nil {
		t.Fatal("implicit command followed replacement page")
	}
	scope.Inverse = true
	if _, p, err := owner.Resolve(scope, nil); err != nil || p != "b" {
		t.Fatal("repository-only replay", p, err)
	}
	if _, _, err := owner.Resolve(scope, map[string]json.RawMessage{"scope": []byte(`"page"`)}); err == nil {
		t.Fatal("inverse followed another page")
	}
	owner.Pages["b"] = 0
	if _, _, err := owner.Resolve(scope, nil); err == nil {
		t.Fatal("page generation")
	}
	owner.Sources["r"] = "gone"
	if _, _, err := owner.Resolve(scope, nil); err == nil {
		t.Fatal("owner changed")
	}
}
func TestGroupAndInverseRequireAnUnchangedStack(t *testing.T) {
	refused := errors.New("refused")
	check := func(map[string]json.RawMessage) error { return refused }
	if CheckGroup("", "anything", nil, check) != nil || CheckGroup("a", "", nil, nil) != nil || CheckGroup("a", "b", nil, nil) == nil || CheckGroup("a", "a", nil, check) != refused {
		t.Fatal("group eligibility")
	}
	if CheckInverse(false, 0, 1, nil) == nil || CheckInverse(true, 1, 1, nil) == nil || CheckInverse(true, 0, 1, func() bool { return false }) == nil || CheckInverse(true, 0, 1, func() bool { return true }) != nil {
		t.Fatal("inverse stack eligibility")
	}
}
func TestStepBindingsUseLastArrivalAcrossReceipts(t *testing.T) {
	arrival := cmdkernel.Effect{Kind: "page.activated"}
	feature.LifecycleFact.Set(&arrival.After, &feature.LifecycleSummary{Repository: "repo", PageID: "b"})
	read := cmdkernel.Effect{Kind: "page.body.ready", After: cmdkernel.Target{Owner: cmdkernel.Owner{RepoIdentity: "other", PageID: "a"}, Path: "file"}}
	result := cmdexec.Result{Receipts: []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{arrival}}, {Effects: []cmdkernel.Effect{read}}}}
	if got, _ := feature.FileExports().Outputs(result); got["page"] != "b" || got["repository"] != "repo" || got["path"] != "" {
		t.Fatal(got)
	}
	another := cmdkernel.Effect{Kind: "navigation.applied", After: cmdkernel.Target{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: "c"}}}
	result.Receipts[1].Effects = append(result.Receipts[1].Effects, another, read)
	if got, _ := feature.FileExports().Outputs(result); got["page"] != "c" {
		t.Fatal(got)
	}
	empty := cmdkernel.Effect{Kind: "repository.closed"}
	feature.WorkspaceFact.Set(&empty.After, &feature.WorkspaceSummary{})
	result.Receipts[1].Effects = append(result.Receipts[1].Effects, empty, read)
	if got, _ := feature.FileExports().Outputs(result); got["page"] != "" || got["repository"] != "" {
		t.Fatal(got)
	}
}

func TestOnlyPublishedEffectsSupplyOutputsAndSavedAncestry(t *testing.T) {
	target := cmdkernel.Target{Owner: cmdkernel.Owner{RepoIdentity: "owner", PageID: "old"}, DestinationPageID: "destination", Path: "path", ObjectIDs: []string{"oid"}}
	feature.LifecycleFact.Set(&target, &feature.LifecycleSummary{Repository: "lifecycle", PageID: "new", Path: "path"})
	effect := cmdkernel.Effect{Kind: "page.created", After: target}
	outcome := cmdexec.Result{RequestID: "leaf", RootRequestID: "root", ParentRequestID: "child", StepID: "s", Receipts: []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{effect}}}}
	if got, _ := feature.HistoryExports().Outputs(outcome); got["repository"] != "lifecycle" || got["page"] != "new" || got["commit"] != "" || got["path"] != "path" {
		t.Fatal(got)
	}
	if d := feature.PublishedPage(effect); d.Address.PageID != "new" || !d.Handoff || d.Address.RepoIdentity != "lifecycle" {
		t.Fatal(d)
	}
	w := &feature.WorkspaceSummary{}
	feature.WorkspaceFact.Set(&effect.After, w)
	outcome.Receipts[0].Effects[0] = effect
	if got, _ := feature.HistoryExports().Outputs(outcome); got["page"] != "" || got["repository"] != "" {
		t.Fatal("explicit empty workspace", got)
	}
	w.RepositoryOpen, w.ActivePage, w.ActiveRepository = true, "p", "r"
	if d := feature.PublishedPage(effect); d.Address.PageID != "p" || d.Address.RepoIdentity != "r" || !d.Handoff {
		t.Fatal(d)
	}
	effect.After.CursorOID = "WORKTREE"
	outcome.Receipts[0].Effects[0] = effect
	if got, _ := feature.HistoryExports().Outputs(outcome); got["commit"] != "" {
		t.Fatal(got)
	}
	effect.After.CursorOID = "1234567890123456789012345678901234567890"
	outcome.Receipts[0].Effects[0] = effect
	if got, _ := feature.HistoryExports().Outputs(outcome); got["commit"] != effect.After.CursorOID || !hasEffects(false, outcome) || hasEffects(true, outcome) {
		t.Fatal(got)
	}
	outcome.Receipts[0].Effects[0].Kind = "undo.applied"
	if !hasEffects(true, outcome) {
		t.Fatal("missing stack movement")
	}
	runs := []Run{{RequestID: "other"}, {RequestID: "root", Steps: []Step{{ParentID: "root", RequestID: "child"}, {ParentID: "child", StepID: "s"}}}}
	MarkPaired(runs, cmdexec.Result{})
	MarkPaired(runs, outcome)
	if runs[0].HasEffects || !runs[1].HasEffects || !runs[1].Steps[0].Effect || !runs[1].Steps[1].Effect || runs[1].Steps[1].RequestID != "leaf" || runs[1].Completed != 0 {
		t.Fatal(runs)
	}
	outcome.ParentRequestID = "missing"
	MarkPaired(runs, outcome)
}

func TestEmptyExplicitOwnerIsNotAnImplicitTarget(t *testing.T) {
	owner := Owners[int, int, int]{Owner: 1, Page: 2, Sources: map[int]int{1: 2}, Pages: map[int]uint64{2: 3}}
	scope := Scope{Repository: true, Target: feature.TargetPolicy{Page: feature.NamedPage}}
	for _, key := range []string{"page", "repository"} {
		values := map[string]json.RawMessage{key: json.RawMessage(`""`)}
		if _, _, err := owner.Resolve(scope, values); err == nil || string(values[key]) != `""` {
			t.Fatal("empty explicit owner became the foreground", key)
		}
	}
}
