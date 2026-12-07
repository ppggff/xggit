package gitread

import (
	"bytes"
	"context"
	"errors"
)

// A rename joins a deletion and an addition. The full raw Git walk must
// reproduce exactly the same paths, modes and full object IDs on each side
// as the original unpaired walk. This walk itself verifies the tree data.
func (r *Repo) checkedMergePaths(ctx context.Context, c Comparison, plain []byte) ([]File, error) {
	args, err := r.diffArgs(c)
	if err != nil {
		return nil, err
	}
	raw, err := run(r.Context(ctx), r.Path, MaxOutput, append(args, "--raw", "--no-abbrev", "-z", "--")...)
	if err != nil {
		return nil, err
	}
	type entry struct {
		path, mode, oid string
		new             bool
	}
	entries := make(map[entry]struct{})
	consume := func(data []byte, verify bool) ([]File, error) {
		var files []File
		for len(data) > 0 {
			f, header, rest, err := takeRawChange(data)
			if err != nil {
				return nil, err
			}
			fields := bytes.Fields(header)
			if len(fields) != 5 || len(fields[0]) != 7 || fields[0][0] != ':' || len(fields[1]) != 6 || len(fields[2]) != len(c.Old) || len(fields[3]) != len(c.New) {
				return nil, errors.New("合并对象记录不完整")
			}
			for _, e := range [2]entry{
				{f.OldPath, string(fields[0][1:]), string(fields[2]), false},
				{f.Path, string(fields[1]), string(fields[3]), true},
			} {
				if e.mode == "000000" {
					continue
				}
				_, seen := entries[e]
				// Insert each side once in the unpaired walk, then consume it once.
				if seen != verify {
					return nil, errors.New("合并对象已变化，请刷新详情")
				}
				if verify {
					delete(entries, e)
				} else {
					entries[e] = struct{}{}
				}
			}
			if verify {
				files = append(files, f)
			}
			data = rest
		}
		return files, nil
	}
	if _, err := consume(plain, false); err != nil {
		return nil, err
	}
	files, err := consume(raw, true)
	if err != nil {
		return nil, err
	}
	if len(entries) != 0 {
		return nil, errors.New("合并对象范围已变化，请刷新详情")
	}
	return files, nil
}
