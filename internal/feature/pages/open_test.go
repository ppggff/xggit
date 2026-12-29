package pages

import (
	"context"
	"errors"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestSidebarLeavesOpenOnlyTheirAddressedPage(t *testing.T) {
	owner := cmdexec.Address{Repository: "r"}
	for kind, want := range map[string]string{"working": "workspace.open", "stash": "stash.open", "worktree": "worktree.activate", "file": "file.history", "blame": "file.blame", "submodule": "submodule.open", "branch": ""} {
		head := false
		r, ok := SidebarRequest(owner, kind, "rev", "file", func() string { head = true; return "head" })
		if head != (kind == "submodule") || ok != (want != "") || r.Command != want || ok && r.Owner != owner {
			t.Error(kind, ok, r.Command)
		}
	}
}
func TestModuleReadRejectsChangedFilesAndPreservesTheRequestedPath(t *testing.T) {
	fail := errors.New("lookup failed")
	for _, mode := range []string{"", "100644", "160000"} {
		v, err := ReadModule(t.Context(), "rev", "module", func(ctx context.Context, rev, path string) (gitread.File, error) {
			if ctx != t.Context() || rev != "rev" || path != "module" {
				t.Fatal(rev, path)
			}
			if mode == "" {
				return gitread.File{}, fail
			}
			return gitread.File{Mode: mode, Path: "ignored"}, nil
		})
		switch mode {
		case "":
			if err != fail {
				t.Fatal(err)
			}
		case "100644":
			if err == nil || err.Error() != "该路径不是子模块" {
				t.Fatal(err)
			}
		default:
			if err != nil || v.Title != "Submodule · module" || v.ReadingTarget.Comparison.New != "rev" || v.Mode != 1 || len(v.Files) != 1 || v.Files[0].Status != "submodule" || v.Files[0].Mode != mode || v.Files[0].Path != "module" {
				t.Fatal(v, err)
			}
		}
	}
}

func TestWorkingReusesOnlyVisibleMatchingCheckout(t *testing.T) {
	type tab struct {
		kind pagekind.Kind
		repo *gitread.Repo
	}
	repo := &gitread.Repo{Path: "/source", Common: "shared"}
	other := &gitread.Repo{Path: "/other", Common: "shared"}
	main, foreign, local := &tab{pagekind.History, repo}, &tab{pagekind.Working, other}, &tab{pagekind.Working, repo}
	tabs := slices.All([]*tab{main, foreign, local})
	yes := func() bool { return true }
	inspect := func(p *tab) (pagekind.Kind, *gitread.Repo) { return p.kind, p.repo }
	if v, err := OpenWorking(repo, main, yes, tabs, inspect); err != nil || v.Existing != local {
		t.Fatal(v, err)
	}
	if v, err := OpenWorking(repo, local, yes, nil, inspect); err != nil || v.Existing != local {
		t.Fatal(v, err)
	}
	if v, err := OpenWorking(repo, local, func() bool { return false }, nil, inspect); err != nil || v.Existing != nil || v.Title != "未提交 · source" || v.Scope != "unstaged" {
		t.Fatal(v, err)
	}
	if _, err := OpenWorking(&gitread.Repo{Bare: true}, main, nil, nil, nil); err == nil {
		t.Fatal("bare checkout")
	}
}
func TestNewPageRejectsStaleOwnerBeforeFocus(t *testing.T) {
	origin := cmdkernel.Guard{SourceEpoch: 3}
	if _, err := AdmitNewPage(false, origin, nil, nil); err == nil {
		t.Fatal("other owner")
	}
	if _, err := AdmitNewPage(true, origin, func() cmdkernel.Guard { return cmdkernel.Guard{} }, nil); err == nil {
		t.Fatal("stale guard")
	}
	if activate, err := AdmitNewPage(true, origin, func() cmdkernel.Guard { return origin }, func() bool { return false }); err != nil || activate {
		t.Fatal(activate, err)
	}
}
