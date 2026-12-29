package historyread

import (
	"testing"

	"xggit/internal/gitread"
)

func TestMetadataOnlyReplacesMatchingWorktree(t *testing.T) {
	data := Repository{Repo: &gitread.Repo{Path: "/linked", Common: "/shared"}}
	if data.SameWorktree(&gitread.Repo{Path: "/main", Common: "/shared"}) || !data.SameWorktree(&gitread.Repo{Path: "/linked", Common: "/other"}) {
		t.Fatal("descriptor matched by common identity instead of checkout path")
	}
}

func TestOpenWorktreeOnlyAcceptsOriginalIdentityAndPath(t *testing.T) {
	repo := localBranchHistoryFixture(t, 1)
	if opened, err := OpenWorktree(t.Context(), repo.Path, repo.Identity()); err != nil || opened.Path != repo.Path {
		t.Fatal(opened, err)
	}
	for _, tc := range []struct{ path, id string }{{repo.Path, "other"}, {repo.Path + "/.", repo.Identity()}, {t.TempDir(), repo.Identity()}} {
		if opened, err := OpenWorktree(t.Context(), tc.path, tc.id); err == nil || opened != nil {
			t.Fatal("unverified checkout", tc)
		}
	}
}
