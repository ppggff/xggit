package historyread

import (
	"context"
	"fmt"
	"xggit/internal/gitread"
)

// RestoreRequest is only the immutable identity needed to rebuild saved content.
// Saved inputs, component readings, publication and task ownership stay outside.
type RestoreRequest struct {
	Location, Common, Kind, Commit, Revision, Path string
}

type RestoreResult struct {
	Request    RestoreRequest
	Repo       *gitread.Repo
	Commit     gitread.Commit
	StashParts []gitread.Comparison
	Blame      []gitread.BlameLine
}

func Restore(ctx context.Context, req RestoreRequest) (RestoreResult, error) {
	var out RestoreResult
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if req.Location == "" || req.Common == "" {
		return out, fmt.Errorf("缺少恢复读取目标")
	}
	switch req.Kind {
	case "history", "file", "revision", "tag", "blame", "artifact", "search", "compare", "stash", "working", "todo":
	default:
		return out, fmt.Errorf("未知恢复页面类型：%s", req.Kind)
	}
	r, err := gitread.Open(ctx, req.Location)
	if err != nil {
		return out, err
	}
	if r.Identity() != req.Common {
		return out, fmt.Errorf("恢复页面的路径已属于另一个仓库")
	}
	out.Repo = r
	out.Request = req
	if req.Commit != "" {
		out.Commit, err = r.Commit(ctx, req.Commit)
		if err != nil {
			return RestoreResult{}, err
		}
	}
	if req.Kind == "stash" {
		out.Commit, out.StashParts, err = r.StashComparisons(ctx, req.Commit)
		if err != nil {
			return RestoreResult{}, err
		}
	}
	if req.Kind == "blame" {
		out.Blame, err = r.Blame(ctx, req.Revision, req.Path)
		if err != nil {
			return RestoreResult{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return RestoreResult{}, err
	}
	return out, nil
}
