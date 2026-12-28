package readtarget

import (
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func TestHeadScopedTargetsCompareWithoutTheirReadHead(t *testing.T) {
	staged := ReadingTarget{Scope: "staged", Comparison: gitread.Comparison{Old: "one", New: "INDEX"}, SinglePath: "a", Side: 1}
	later := staged
	later.Scope, later.Comparison = "", gitread.Comparison{Scope: "staged", Old: "two"}
	if !staged.SameHeadScopedTarget(later) {
		t.Error("a new HEAD made another target")
	}
	for name, change := range map[string]func(*ReadingTarget){
		"scope": func(v *ReadingTarget) { v.Scope = "all" },
		"path":  func(v *ReadingTarget) { v.SinglePath = "b" },
		"side":  func(v *ReadingTarget) { v.Side = 0 },
		"space": func(v *ReadingTarget) { v.Comparison.IgnoreSpace = true },
	} {
		other := staged
		change(&other)
		if staged.SameHeadScopedTarget(other) {
			t.Error("ignored a different", name)
		}
	}
	fixed := ReadingTarget{Comparison: gitread.Comparison{Old: "one", New: "two"}}
	if fixed.SameHeadScopedTarget(fixed) {
		t.Error("a fixed comparison follows HEAD")
	}
}

func TestSingleFileTargets(t *testing.T) {
	file := ReadingTarget{Comparison: gitread.Comparison{New: "WORKTREE"}}
	if !file.StandaloneWorktreeFile("a") || file.StandaloneWorktreeFile("") {
		t.Error("a file read without a comparison needs only its path")
	}
	file.Comparison.Old = "one"
	if file.StandaloneWorktreeFile("a") {
		t.Error("a comparison with the working tree reads its file from the change list")
	}
	file.SinglePath = "a"
	if r := file.ListRequest(1); r.FilterPath != "a" || !r.OnlyFile || !r.SingleChange || r.Mode != 0 {
		t.Error("one changed file listed the tree", r)
	}
	file.Comparison.Old = ""
	if r := file.ListRequest(1); !r.OnlyFile || r.SingleChange || r.Mode != 1 {
		t.Error("one version of a file lost its mode", r)
	}
	if r := (ReadingTarget{}).ListRequest(1); r.OnlyFile || r.FilterPath != "" {
		t.Error("an open list kept a file", r)
	}
}

func TestChangingAFileTargetKeepsThePreviousComparison(t *testing.T) {
	initial := gitread.Comparison{Old: "base", New: "head", Scope: "all"}
	fixed := gitread.Comparison{Old: "id", New: "id"}
	before := ForFile(initial, "staged", "src/a", 0)
	after := before.WithComparison(fixed).WithSide(1)
	if before != (ReadingTarget{Comparison: initial, Scope: "staged", SinglePath: "src/a"}) || after != (ReadingTarget{Comparison: fixed, Scope: "staged", SinglePath: "src/a", Side: 1}) {
		t.Fatal(before, after)
	}
}

func TestInstalledDiffSidesKeepTheWorkingBaseAndRename(t *testing.T) {
	base := strings.Repeat("a", 40)
	v := ReadingTarget{Scope: "all", Comparison: gitread.Comparison{Old: base}}
	for _, q := range []struct {
		old       bool
		path, rev string
	}{{true, "before", base}, {false, "after", "WORKTREE"}} {
		got, path := v.LoadedDiffSource(gitread.File{OldPath: "before"}, "after", q.old)
		if got != q.rev || path != q.path {
			t.Fatal(got, path)
		}
	}
}
