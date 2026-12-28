package history

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestCommandDefaultsUseVisibleRowsAndExistingScope(t *testing.T) {
	s := State{}.WithCommits([]gitread.Commit{{OID: strings.Repeat("a", 40)}}).Rebuilt(nil).WithQuery(gitread.Query{Order: "topo"}).WithRow(0)
	if TargetDefault(s, "fallback") != s.VisibleID(0) || TargetDefault(s.WithRow(-1), "fallback") != "fallback" || OrderDefault(s) != "topo" || OrderDefault(State{}) != "date" {
		t.Fatal("selection or order")
	}
	v := map[string]string{}
	ScopeDefaults(v, "main", []gitread.Ref{{Name: "refs/heads/main", TargetType: "tree"}})
	if v["target"] != "" {
		t.Fatal(v)
	}
	ScopeDefaults(v, "main", []gitread.Ref{{Name: "refs/heads/main"}})
	if v["target"] != "refs/heads/main" {
		t.Fatal(v)
	}
	NormalizeScope(v)
	if v["enabled"] != "true" {
		t.Fatal(v)
	}
	FileDefaults(v, true, false)
	if v["onlyFile"] != "true" || v["follow"] != "false" {
		t.Fatal(v)
	}
	FoldDefaults(v, false, nil)
	SelectionDefaults(v, "", nil)
	if v["commits"] != "[]" || v["projectionToken"] != "" {
		t.Fatal(v)
	}
	FoldDefaults(v, true, func() string { return "fold" })
	if v["projectionToken"] != "fold" {
		t.Fatal(v)
	}
	SelectionDefaults(v, s.VisibleID(0), func() (string, string) { return "projected", "selected" })
	if v["selectionToken"] != "selected" || v["commits"] != "[\""+s.VisibleID(0)+"\"]" {
		t.Fatal(v)
	}
}

func TestSuggestScopeIncludesAppliedNamesWithoutNonCommitRefs(t *testing.T) {
	s := State{included: map[string]bool{"selected": true, "off": false}, hidden: map[string]bool{"hidden": true}}
	seen := map[string]bool{}
	SuggestScope(s, []gitread.Ref{{Kind: "branch", Name: "main"}, {Kind: "tag", Name: "blob", TargetType: "blob"}}, func(name string) { seen[name] = true })
	if !seen["main"] || !seen["selected"] || !seen["hidden"] || len(seen) != 3 {
		t.Fatal(seen)
	}
}
