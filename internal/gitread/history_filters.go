package gitread

import (
	"bufio"
	"bytes"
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
	return q.Kind == ExpressionKind || len(q.Exact) > 0 || len(q.Filters) > 0 || q.Kind == "提交" && q.Text != ""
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
	if err := r.matchHistoryMetadata(ctx, &base, q, wanted, common.ids); err != nil {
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
// ids is the caller's verified scope. A nil base asks for object reads
// only, as used by searches over already loaded commit bodies.
func (r *Repo) matchHistoryMetadata(ctx context.Context, base *Query, query Query, wanted map[string]bool, ids []string) error {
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
	// Git's short dates and the two local dates contain only digits and
	// hyphens. Once refs are checked, a literal outside that alphabet
	// can only match a hex ID. A short ID is a prefix of the full ID.
	if !query.Regexp && strings.Trim(query.Text, "0123456789-") != "" {
		if strings.Trim(query.Text, "0123456789abcdefABCDEF") == "" {
			needle := strings.ToLower(query.Text)
			for _, id := range ids {
				if err := ctx.Err(); err != nil {
					return err
				}
				if strings.Contains(id, needle) {
					wanted[id] = true
				}
			}
		}
		return ctx.Err()
	}
	const format = "%H%x09%as%x09%cs%x09%at%x09%ct"
	var args []string
	var input io.Reader
	if base == nil || r.needsHistoryDateFallback(ctx, *base) {
		if len(ids) == 0 {
			return ctx.Err()
		}
		args = []string{"log", "--no-walk=unsorted", "--no-show-signature", "-z", "--format=" + format, "--stdin", "--"}
		input = &historyIDReader{ids: ids}
	} else {
		walk := *base
		walk.Filters = nil // common.ids already owns the OR filter intersection.
		args, err = historyArgs(walk, format, false)
		if err != nil {
			return err
		}
	}
	return streamHistoryCommand(ctx, r.Path, args, input, func(out io.Reader) error {
		return scanHistoryMetadata(ctx, out, match, wanted)
	})
}

// Use the scanner bytes only until Scan advances. Copy each matching ID
// into the result and reuse date storage for the two local calendar days.
func scanHistoryMetadata(ctx context.Context, out io.Reader, match *regexp.Regexp, wanted map[string]bool) error {
	scanner := bufio.NewScanner(out)
	scanner.Split(splitHistoryField)
	scanner.Buffer(make([]byte, 256), 1024)
	var date [32]byte
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw := bytes.TrimSpace(scanner.Bytes())
		var fields [5][]byte
		for i := range 4 {
			var ok bool
			fields[i], raw, ok = bytes.Cut(raw, []byte{'\t'})
			if !ok {
				return fmt.Errorf("历史元数据格式错误")
			}
		}
		fields[4] = raw
		id := fields[0]
		if !validOID(id) || bytes.IndexByte(raw, '\t') >= 0 {
			return fmt.Errorf("历史元数据格式错误")
		}
		// Validate both timestamps even when the ID already matches.
		var stamps [2]int64
		for i, field := range fields[3:] {
			stamp, err := strconv.ParseInt(string(field), 10, 64)
			if err != nil {
				return err
			}
			stamps[i] = stamp
		}
		found := match.Match(id) || match.Match(shortOID(id)) || match.Match(fields[1]) || match.Match(fields[2])
		for _, stamp := range stamps {
			if found {
				break
			}
			day := time.Unix(stamp, 0).Local().AppendFormat(date[:0], time.DateOnly)
			found = match.Match(day)
		}
		if found {
			wanted[string(id)] = true
		}
	}
	return scanner.Err()
}
