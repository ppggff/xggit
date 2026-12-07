package gitread

import (
	"context"
	"errors"
)

// ComparisonExport exports the entire explicit comparison; display-only
// whitespace/context/file filters never remove data from an applicable patch.
func (r *Repo) ComparisonExport(ctx context.Context, c Comparison, binary bool) ([]byte, error) {
	ctx = r.Context(ctx)
	if c.Scope != "" {
		return nil, errors.New("导出需要固定的两个版本")
	}
	c.IgnoreSpace = false
	args, err := r.diffArgs(c)
	if err != nil {
		return nil, err
	}
	args = append(args, "--patch", "--unified=3", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/")
	if binary {
		args = append(args, "--binary", "--full-index")
	}
	args = append(args, "--")
	return run(ctx, r.Path, MaxOutput, args...)
}

// MailPatch is for a single non-merge commit. Merge and endpoint comparisons
// use ComparisonExport(binary=true), preserving the selected parent/direction.
func (r *Repo) MailPatch(ctx context.Context, id string) ([]byte, error) {
	ctx = r.Context(ctx)
	if !validOID(id) {
		return nil, errors.New("补丁需要有效提交 ID")
	}
	co, err := r.Commit(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(co.Parents) > 1 || co.Shallow {
		return nil, errors.New("该提交需要按所选父版本生成比较补丁")
	}
	return run(ctx, r.Path, MaxOutput, "format-patch", "--stdout", "--root", "-1", "--always", "--no-ext-diff", "--no-textconv", "--no-color", "--binary", "--full-index", "--no-signature", "--unified=3", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/", id, "--")
}
