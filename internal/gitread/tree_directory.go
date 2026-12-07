package gitread

import (
	"context"
	"errors"
	"strings"
)

// TreeDirectory reads immediate children only. The version is immutable and
// directories are addressed inside the Git tree, never via filesystem paths.
func (r *Repo) TreeDirectory(ctx context.Context, rev, dir string) ([]File, error) {
	ctx = r.Context(ctx)
	if !validOID(rev) {
		return nil, errors.New("无效版本")
	}
	spec, prefix := rev, ""
	if dir != "" {
		if err := validPath(dir); err != nil {
			return nil, err
		}
		if strings.HasSuffix(dir, "/") {
			return nil, errors.New("无效目录")
		}
		spec = rev + ":" + dir
		prefix = dir + "/"
	}
	b, err := run(ctx, r.Path, MaxOutput, "ls-tree", "-l", "-z", spec)
	if err != nil {
		return nil, err
	}
	return parseTree(b, prefix)
}
