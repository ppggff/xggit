package historyread

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
)

// Repository is a completed metadata read under the immutable binding in ctx.
// It owns no session, persistence, command, or UI lifecycle.
type Repository struct {
	Location  string
	Repo      *gitread.Repo
	Refs      []gitread.Ref
	Worktrees []gitread.Worktree
	Stashes   []gitread.Ref
}

func Discover(ctx context.Context, location, expectedIdentity string) (Repository, error) {
	var out Repository
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if location == "" {
		return out, fmt.Errorf("缺少仓库读取目标")
	}
	r, err := gitread.Open(ctx, location)
	if err != nil {
		return out, err
	}
	if expectedIdentity != "" && r.Identity() != expectedIdentity {
		return out, fmt.Errorf("仓库身份已变化，请重新登记来源；原页面保持")
	}
	out.Repo = r
	out.Refs, out.Worktrees, out.Stashes, err = r.ReadMetadata(ctx)
	if err != nil {
		return Repository{}, err
	}
	if err = ctx.Err(); err != nil {
		return Repository{}, err
	}
	out.Location = location
	return out, nil
}

// SameWorktree restricts descriptor replacement to the main checkout.
// References, worktree names and stashes are shared across its linked trees.
func (fresh Repository) SameWorktree(current *gitread.Repo) bool {
	return current.Path == fresh.Repo.Path
}

// OpenWorktree verifies both the original repository and the requested
// checkout before any owner-thread binding can be replaced.
func OpenWorktree(ctx context.Context, path, identity string) (*gitread.Repo, error) {
	r, err := gitread.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if r.Identity() != identity || r.Path != path {
		return nil, fmt.Errorf("工作树已不属于原仓库")
	}
	return r, nil
}
