package gitread

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"time"
)

// Build union membership from Git's own path/date traversal semantics, then
// select IDs in the common traversal's topology order. Never sort by timestamps:
// commit dates need not be monotonic. Pagination uses this immutable result.
func (r *Repo) filteredHistoryIndex(ctx context.Context, q Query, result *HistoryIndex) (*HistoryIndex, error) {
	ctx = r.Context(ctx)
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	base := q
	base.Filters = nil
	// The common case needs only one traversal, retaining --follow semantics.
	if len(q.Filters) == 1 && base.Path == "" && base.Since == "" && base.Until == "" {
		f := q.Filters[0]
		base.Path, base.Since, base.Until = f.Path, f.Since, f.Until
		h, err := r.HistoryIndex(ctx, base)
		if err != nil {
			return nil, err
		}
		result.ids = h.ids
		return result, nil
	}
	common, err := r.HistoryIndex(ctx, base)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, f := range q.Filters {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		term := base
		term.Path, term.Since, term.Until = f.Path, f.Since, f.Until
		// Follow only makes sense for a single explicit path. The common traversal
		// still constrains file-history queries to their original followed file.
		term.Follow = q.Follow && f.Path != ""
		// Text/pickaxe belongs to the common intersection; avoid repeating an
		// expensive content scan once per alternative.
		term.Text = ""
		h, err := r.HistoryIndex(ctx, term)
		if err != nil {
			return nil, err
		}
		for _, id := range h.ids {
			wanted[id] = true
		}
	}
	for _, id := range common.ids {
		if wanted[id] {
			result.ids = append(result.ids, id)
		}
	}
	return result, nil
}

func indexedSearch(q Query) bool {
	return len(q.Exact) > 0 || len(q.Filters) > 0 || q.Kind == "提交" && q.Text != ""
}

// Gitweb's commit search includes identity metadata. Union Git's own grep,
// author and committer matching, then intersect the common path/date scope.
func (r *Repo) combinedHistoryIndex(ctx context.Context, q Query, result *HistoryIndex) (*HistoryIndex, error) {
	ctx = r.Context(ctx)
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	base := q
	base.Text = ""
	common, err := r.HistoryIndex(ctx, base)
	if err != nil {
		return nil, err
	}
	if len(common.ids) == 0 {
		return result, nil
	}
	wanted := map[string]bool{}
	for _, kind := range []string{"提交信息", "作者", "提交者"} {
		term := q
		term.Kind = kind
		term.Filters = nil
		term.Path, term.Since, term.Until = "", "", ""
		term.Follow = false
		h, err := r.HistoryIndex(ctx, term)
		if err != nil {
			return nil, err
		}
		for _, id := range h.ids {
			wanted[id] = true
		}
	}
	if err := r.matchHistoryMetadata(ctx, base, q, wanted); err != nil {
		return nil, err
	}
	for _, id := range common.ids {
		if wanted[id] {
			result.ids = append(result.ids, id)
		}
	}
	return result, nil
}

// Metadata extends the existing OR search; the caller intersects it with the
// immutable scoped traversal, retaining topology, path/date filters and paging.
// References match the row they decorate, never every ancestor of a branch.
func (r *Repo) matchHistoryMetadata(ctx context.Context, base, query Query, wanted map[string]bool, restricted ...[]string) error {
	expression := "(?i)" + regexp.QuoteMeta(query.Text)
	if query.Regexp {
		tree, err := syntax.Parse(query.Text, syntax.POSIX|syntax.FoldCase)
		if err != nil {
			// Git has already validated and evaluated its extended ERE syntax
			// above. Keep those matches (notably backreferences); unsupported
			// metadata expressions must not break existing message/people search.
			return nil
		}
		expression = tree.String()
	}
	match, err := regexp.Compile(expression)
	if err != nil {
		return err
	}
	if validOID(r.Head) && match.MatchString("HEAD") {
		wanted[r.Head] = true
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		name := ref.Name
		for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
			name = strings.TrimPrefix(name, prefix)
		}
		if match.MatchString(ref.Name) || match.MatchString(name) {
			wanted[ref.OID] = true
		}
	}
	base.Filters = nil // common.ids already owns the OR filter intersection.
	const format = "%H%x09%as%x09%cs%x09%at%x09%ct"
	var args []string
	var input io.Reader
	if len(restricted) != 0 {
		if len(restricted[0]) == 0 {
			return nil
		}
		args = []string{"log", "--no-walk=unsorted", "--no-show-signature", "-z", "--format=" + format, "--stdin", "--"}
		input = strings.NewReader(strings.Join(restricted[0], "\n") + "\n")
	} else {
		args, err = historyArgs(base, format, false)
		if err != nil {
			return err
		}
	}
	return streamHistoryCommand(ctx, r.Path, args, input, func(out io.Reader) error {
		scanner := bufio.NewScanner(out)
		scanner.Split(splitHistoryField)
		scanner.Buffer(make([]byte, 256), 1024)
		for scanner.Scan() {
			if err := ctx.Err(); err != nil {
				return err
			}
			fields := strings.Split(strings.TrimSpace(scanner.Text()), "\t")
			if len(fields) != 5 || !validOID(fields[0]) {
				return fmt.Errorf("历史元数据格式错误")
			}
			values := []string{fields[0], Short(fields[0]), fields[1], fields[2]}
			for _, stamp := range fields[3:] {
				unix, err := strconv.ParseInt(stamp, 10, 64)
				if err != nil {
					return err
				}
				values = append(values, time.Unix(unix, 0).Local().Format("2006-01-02"))
			}
			for _, value := range values {
				if match.MatchString(value) {
					wanted[fields[0]] = true
					break
				}
			}
		}
		return scanner.Err()
	})
}
