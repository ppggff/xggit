package pages

import (
	"context"
	"errors"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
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
