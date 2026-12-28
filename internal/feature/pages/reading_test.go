package pages

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestDestinationAndNavigationKeepExplicitScopeAndPath(t *testing.T) {
	target := readtarget.ForFile(gitread.Comparison{New: "new", Scope: "inside"}, "outside", "path", 1)
	d := (DestinationRecord{Commit: "known"}).WithReading(target)
	if d.Target() != target || d.Commit != "known" {
		t.Fatal(d)
	}
	p := NewState("", "", pagekind.File).WithPath("current")
	if p.NavigationTarget(target, 1, nil) != target {
		t.Fatal("lost explicit path")
	}
	target.SinglePath = ""
	if v := p.NavigationTarget(target, 1, nil); v.SinglePath != "current" {
		t.Fatal(v)
	}
	p = p.WithPath("")
	if v := p.NavigationTarget(target, 1, func() string { return "only" }); v.SinglePath != "only" {
		t.Fatal(v)
	}
	if p.NavigationTarget(target, 2, nil) != target {
		t.Error("ambiguous fallback")
	}
	target.Comparison.Old = "old"
	if p.NavigationTarget(target, 1, nil) != target {
		t.Error("comparison changed")
	}
}
