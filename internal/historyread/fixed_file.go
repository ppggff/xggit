package historyread

import (
	"context"
	"encoding/hex"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/repopath"
)

type FixedFileRequest struct {
	Location, Common, Revision, Path, Kind string
	Batch, AutoLimit                       int
	All                                    bool
}

type FixedFileResult struct {
	Repo    *gitread.Repo
	Query   gitread.Query
	Lines   []gitread.BlameLine
	Commits []gitread.Commit
	Index   *gitread.HistoryIndex
	Layout  graph.Layout
	More    bool
	CanFold map[string]bool
}

func FixedRevision(revision string) bool {
	if len(revision) != 40 && len(revision) != 64 {
		return false
	}
	_, err := hex.DecodeString(revision)
	return err == nil
}

// FixedFile uses the immutable execution binding in ctx. It resolves no moving
// ref and validates the repository identity before preparing a full primary
// history/blame result. Publication and derived UI tokenization are separate.
func FixedFile(ctx context.Context, req FixedFileRequest) (FixedFileResult, error) {
	var out FixedFileResult
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if !FixedRevision(req.Revision) {
		return out, fmt.Errorf("版本或文件路径无效")
	}
	if err := repopath.Validate(req.Path); err != nil {
		return out, err
	}
	if req.Kind != "file" && req.Kind != "blame" {
		return out, fmt.Errorf("文件跳转方式无效")
	}
	r, err := gitread.Open(ctx, req.Location)
	if err != nil {
		return out, err
	}
	if r.Identity() != req.Common {
		return out, fmt.Errorf("仓库身份已变化，原页面保持")
	}
	if _, err := r.Commit(ctx, req.Revision); err != nil {
		return out, err
	}
	out.Repo = r
	out.Query = gitread.Query{Tips: []string{req.Revision}, Path: req.Path, Kind: "提交", Limit: req.Batch}
	out.CanFold = map[string]bool{}
	if req.Kind == "blame" {
		out.Lines, err = r.Blame(ctx, req.Revision, req.Path)
	} else {
		out.Commits, out.More, out.Index, err = Indexed(ctx, r, out.Query, req.All, nil, req.AutoLimit)
		if err == nil && len(out.Commits) == 0 {
			err = fmt.Errorf("该版本没有此路径的提交历史")
		}
		if err == nil {
			out.Layout = graph.Build(out.Commits, nil)
			folds := graph.NewFoldIndex(out.Commits)
			for _, co := range out.Commits {
				if err = ctx.Err(); err != nil {
					return FixedFileResult{}, err
				}
				if len(co.Parents) == 2 {
					out.CanFold[co.OID] = len(folds.Foldable(co.OID)) > 0
				}
			}
		}
	}
	if err != nil {
		return FixedFileResult{}, err
	}
	if err = ctx.Err(); err != nil {
		return FixedFileResult{}, err
	}
	return out, nil
}
