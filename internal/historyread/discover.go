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
	if out.Refs, err = r.Refs(ctx); err != nil {
		return Repository{}, err
	}
	if out.Worktrees, err = r.Worktrees(ctx); err != nil {
		return Repository{}, err
	}
	if out.Stashes, err = r.Stashes(ctx); err != nil {
		return Repository{}, err
	}
	if err = ctx.Err(); err != nil {
		return Repository{}, err
	}
	out.Location = location
	return out, nil
}
