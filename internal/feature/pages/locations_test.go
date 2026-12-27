package pages

import (
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func TestFileLocationBindsTheSameSideForCommandsAndMenus(t *testing.T) {
	old, next := strings.Repeat("a", 40), strings.Repeat("b", 40)
	v := FileLocation{Repo: &gitread.Repo{Head: "head"}, Comparison: gitread.Comparison{Old: old, New: next}, File: gitread.File{Path: "new", OldPath: "old", Status: "R"}, Current: "file", Source: "source", Side: 1}
	if v.NavigationSide(0, true) != 0 || v.NavigationSide(1, true) != 1 || v.NavigationSide(0, false) != 1 {
		t.Fatal("side")
	}
	v.Scope = "conflicts"
	if v.NavigationSide(0, true) != 1 {
		t.Fatal("stage")
	}
	v.Scope = ""
	for _, tc := range []struct {
		history                   bool
		revision, path, rev, name string
	}{
		{true, "", "", old, "old"}, {false, "", "override", old, "override"}, {true, "fixed", "", "fixed", "file"}, {false, "fixed", "override", "fixed", "override"},
	} {
		if rev, path := v.Open(tc.history, tc.revision, tc.path); rev != tc.rev || path != tc.name {
			t.Error(tc, rev, path)
		}
	}
	v.File.Status = "D"
	if rev, _ := v.Target(true); rev != old {
		t.Error(rev)
	}
	v.Side = 0
	if rev, path := v.Target(true); rev != next || path != "new" {
		t.Error(rev, path)
	}
	if rev, path := v.Open(true, "", ""); rev != next || path != "new" {
		t.Error("history default", rev, path)
	}
	if rev, path := v.Open(false, "", ""); rev != old || path != "new" {
		t.Error("blame default", rev, path)
	}
	if rev, _ := v.Target(false); rev != old {
		t.Error(rev)
	}
	v.Scope = "staged"
	if rev, _ := v.Target(true); rev != "head" {
		t.Error(rev)
	}
	v.Scope = ""
	v.Comparison.New = "moving"
	if rev, _ := v.Target(true); rev != old {
		t.Error(rev)
	}
	v.Comparison = gitread.Comparison{New: next, Old: old}
	v.File.Status = "M"
	if rev, _ := v.Target(true); rev != next {
		t.Error(rev)
	}
	v.Comparison.Scope = "unstaged"
	if rev, _ := v.Target(true); rev != "WORKTREE" {
		t.Error("embedded worktree scope", rev)
	}
	v.Comparison = gitread.Comparison{}
	v.File = gitread.File{}
	if rev, path := v.Open(true, "", ""); rev != "source" || path != "file" {
		t.Error(rev, path)
	}
}
