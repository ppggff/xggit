package gitread

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// Ask the same Git matcher for columns/matched text; do not approximate POSIX
// ERE, locale or case rules in a second regular-expression implementation.
func (r *Repo) grepRanges(ctx context.Context, rev, text string, options SearchOptions, hits []Match) error {
	ctx = r.Context(ctx)
	args := []string{"grep", "-n", "-z", "--column", "--only-matching", "--color=never", "-I", "--no-textconv"}
	if options.Regexp {
		args = append(args, "-E", "-i")
	} else {
		args = append(args, "-F")
	}
	args = append(args, "-e", text)
	if rev != "WORKTREE" {
		args = append(args, rev)
	}
	args = append(args, "--")
	data, err := run(ctx, r.Path, MaxOutput, args...)
	if err != nil {
		if !errors.Is(err, ErrObjectUnavailable) && isExitStatus(err, 1) {
			return nil
		} // zero-width matches produce no fragments
		return err
	}
	type key struct {
		path string
		line int
	}
	index := map[key]int{}
	for i, hit := range hits {
		index[key{hit.Path, hit.Line}] = i
	}
	for len(data) > 0 {
		name, rest, ok := bytes.Cut(data, []byte{0})
		if !ok {
			return errors.New("搜索匹配位置数据不完整")
		}
		line, rest, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return errors.New("搜索匹配位置数据不完整")
		}
		column, rest, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return errors.New("搜索匹配位置数据不完整")
		}
		match, rest, _ := bytes.Cut(rest, []byte{'\n'})
		data = rest
		path := string(name)
		if rev != "WORKTREE" {
			path = strings.TrimPrefix(path, rev+":")
		}
		n, e1 := strconv.Atoi(string(line))
		col, e2 := strconv.Atoi(string(column))
		if e1 != nil || e2 != nil || col < 1 {
			return errors.New("搜索匹配位置数据无效")
		}
		i, found := index[key{path, n}]
		if !found {
			continue
		}
		start, end := col-1, col-1+len(match)
		// WORKTREE may change between reads. Never use offsets which disagree with
		// the original result, and never rewrite text to manufacture a match.
		if start >= 0 && end <= len(hits[i].Text) && end > start && hits[i].Text[start:end] == string(match) {
			hits[i].Ranges = append(hits[i].Ranges, MatchRange{start, end})
		}
	}
	return nil
}
