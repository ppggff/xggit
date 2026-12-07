package gitread

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// ContainingReferences reads local reachability only. Git peels annotated tags
// recursively and omits non-commit objects for --contains. Symbolic aliases are
// excluded so a remote's HEAD cannot become an independently selected branch.
func (r *Repo) ContainingReferences(ctx context.Context, oid string) ([]string, error) {
	ctx = r.Context(ctx)
	resolved, err := r.Resolve(ctx, oid)
	if err != nil {
		return nil, err
	}
	if resolved != oid {
		return nil, fmt.Errorf("需要完整提交 ID")
	}
	raw, err := run(ctx, r.Path, MaxOutput, "for-each-ref", "--contains="+resolved, "--format=%(refname)%00%(symref)", "refs/heads/", "refs/remotes/", "refs/tags/")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range bytes.Split(bytes.TrimSuffix(raw, []byte{'\n'}), []byte{'\n'}) {
		fields := strings.Split(string(line), "\x00")
		if len(fields) == 2 && fields[0] != "" && fields[1] == "" {
			names = append(names, fields[0])
		}
	}
	return names, nil
}
