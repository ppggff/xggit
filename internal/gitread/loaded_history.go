package gitread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// LoadedHistoryStamp covers the Git state used by complete, local branch records.
// Custom encodings and notes use Git's original search path.
func (r *Repo) LoadedHistoryStamp(ctx context.Context) string {
	if os.Getenv("GIT_NOTES_REF") != "" || os.Getenv("GIT_NOTES_DISPLAY_REF") != "" || os.Getenv("GIT_REPLACE_REF_BASE") != "" {
		return ""
	}
	refs, config := r.historySource(ctx, true)
	if refs == "" {
		return ""
	}
	for entry := range bytes.SplitSeq(config, []byte{0}) {
		key, _, _ := bytes.Cut(entry, []byte{'\n'})
		if bytes.HasPrefix(key, []byte("notes.")) || bytes.HasPrefix(key, []byte("i18n.")) || string(key) == "log.shownotes" {
			return ""
		}
	}
	return fmt.Sprintf("%s:%x", refs, sha256.Sum256(config))
}

// Compile once per search. The local Git process uses the C locale, so
// printable ASCII queries need only fold A-Z. Preserve the existing
// regexp and fallback rules for non-ASCII queries and malformed bytes.
func loadedLiteral(query string) func(string) bool {
	if query == "" {
		return nil
	}
	fold := false
	for i := range len(query) {
		c := query[i]
		switch {
		case c >= utf8.RuneSelf:
			expr := loadedLiteralPattern(query)
			if expr == nil {
				return nil
			}
			return expr.MatchString
		case c < 0x20 || c == 0x7f:
			return nil
		case 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z':
			fold = true
		}
	}
	if !fold {
		return func(s string) bool { return strings.Contains(s, query) }
	}
	return asciiHistoryMatcher(query)
}

// The query contains at least one ASCII letter. Use the KMP prefix table
// to match overlapping runs without backtracking through the message or
// allocating a lowercase copy of it.
func asciiHistoryMatcher(query string) func(string) bool {
	var lower [256]byte
	for i := range lower {
		lower[i] = byte(i)
		if i >= 'A' && i <= 'Z' {
			lower[i] += 'a' - 'A'
		}
	}
	needle := []byte(query)
	for i, c := range needle {
		needle[i] = lower[c]
	}
	if len(needle) == 1 {
		lo, hi := needle[0], needle[0]-('a'-'A')
		return func(s string) bool { return strings.IndexByte(s, lo) >= 0 || strings.IndexByte(s, hi) >= 0 }
	}
	prefix := make([]int, len(needle))
	for i, j := 1, 0; i < len(needle); i++ {
		for j > 0 && needle[i] != needle[j] {
			j = prefix[j-1]
		}
		if needle[i] == needle[j] {
			j++
		}
		prefix[i] = j
	}
	return func(s string) bool {
		if len(s) < len(needle) {
			return false
		}
		j := 0
		for i := range len(s) {
			c := lower[s[i]]
			if j == 0 && c != needle[0] {
				continue
			}
			for j > 0 && c != needle[j] {
				j = prefix[j-1]
			}
			if c == needle[j] {
				j++
				if j == len(needle) {
					return true
				}
			}
		}
		return false
	}
}

func loadedLiteralPattern(query string) *regexp.Regexp {
	if query == "" || !utf8.ValidString(query) {
		return nil
	}
	var pattern strings.Builder
	for _, r := range query {
		switch {
		case r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
			pattern.WriteByte('[')
			pattern.WriteRune(unicode.ToUpper(r))
			pattern.WriteRune(unicode.ToLower(r))
			pattern.WriteByte(']')
		case !unicode.IsPrint(r) || unicode.SimpleFold(r) != r:
			// Git splits multiline grep arguments and searches in its output
			// encoding. Only fold ASCII letters in the local C locale.
			return nil
		default:
			pattern.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	expression, _ := regexp.Compile(pattern.String())
	return expression
}

// FilterLoadedHistory always indexes the complete result, but copies
// only the requested prefix of records. -1 allows all matching bodies.
func (r *Repo) FilterLoadedHistory(ctx context.Context, q Query, source *HistoryIndex, commits []Commit, autoLimit int) ([]Commit, *HistoryIndex, error) {
	base := q
	base.Kind, base.Text, base.Regexp = source.query.Kind, "", source.query.Regexp
	index := source.WithLocalBinding(ctx, r)
	if !index.TotalKnown() || !index.Matches(r, base) || len(commits) != index.Len() || q.Skip != 0 || q.Follow {
		return nil, nil, nil
	}
	if q.Text == "" {
		if q.BranchTraversal() {
			if !index.Matches(r, q) {
				copy := *index
				copy.query.Kind, copy.query.Regexp = q.Kind, q.Regexp
				index = &copy
			}
			n := loadedWindowCount(len(commits), q.Limit, autoLimit)
			return commits[:n:n], index, nil
		}
		return nil, nil, nil
	}
	if q.Regexp || !(q.MessageTraversal() || q.Kind == "提交" && base.BranchTraversal()) {
		return nil, nil, nil
	}
	message := loadedLiteral(q.Text)
	if message == nil {
		return nil, nil, nil
	}

	ctx = r.Context(ctx)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	ids := index.idRange(0, index.Len())
	var hits loadedMatches
	for i := range commits {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		commit := &commits[i]
		if commit.OID != ids[i] {
			return nil, nil, nil
		}
		if message(commit.Message) {
			hits.add(i, len(commits))
		}
	}
	wanted := hits.membership(ids)
	var remaining []string
	if q.Kind == "提交" {
		remaining = hits.remaining(ids)
	}
	if len(remaining) != 0 {
		if err := r.addListedMetadata(ctx, q, historyIDList{ids: remaining}, wanted); err != nil {
			return nil, nil, err
		}
	}
	if len(wanted) > 0 {
		for i, id := range ids {
			if !hits.has(i) && wanted[id] {
				hits.add(i, len(commits))
			}
		}
	}
	filtered := r.newHistoryIndex(ctx, q)
	if hits.count == 0 {
		return nil, filtered, ctx.Err()
	}
	filtered.ids = make([]string, 0, hits.count)
	count := loadedWindowCount(hits.count, q.Limit, autoLimit)
	matches := make([]Commit, 0, count)
	for i := range commits {
		if hits.has(i) {
			filtered.ids = append(filtered.ids, commits[i].OID)
			if len(matches) < count {
				matches = append(matches, commits[i])
			}
		}
	}
	return matches, filtered, ctx.Err()
}

func loadedWindowCount(total, batch, autoLimit int) int {
	if autoLimit == -1 || autoLimit > 0 && total <= autoLimit {
		return total
	}
	if batch <= 0 || batch > 1000 {
		batch = 200
	}
	return min(total, batch)
}

// Both loaded filters and scoped locate use Git's identity, mailmap and
// date semantics. The workers read the same immutable names independently.
func (r *Repo) addListedMetadata(ctx context.Context, q Query, list historyIDList, wanted map[string]bool) error {
	var identities [2][]string
	var identityErrors [2]error
	var group sync.WaitGroup
	workers, cancel := context.WithCancel(ctx)
	defer cancel()
	for i, kind := range []string{"作者", "提交者"} {
		group.Go(func() {
			identities[i], identityErrors[i] = r.listedHistoryIDs(workers, q, kind, list)
			if identityErrors[i] != nil {
				cancel()
			}
		})
	}
	metadataErr := r.matchHistoryMetadata(workers, nil, q, wanted, list)
	if metadataErr != nil {
		cancel()
	}
	group.Wait()
	if err := errors.Join(metadataErr, identityErrors[0], identityErrors[1]); err != nil {
		return err
	}
	for _, rows := range identities {
		for _, id := range rows {
			wanted[id] = true
		}
	}
	return ctx.Err()
}

func (r *Repo) listedHistoryIDs(ctx context.Context, q Query, kind string, list historyIDList) ([]string, error) {
	q.Kind = kind
	empty := len(list.ids) == 0
	if empty {
		// Empty --stdin could resolve HEAD. Validate an ERE against a
		// known tip with --max-count=0, without walking its ancestry.
		if !q.Regexp || len(q.Tips) == 0 {
			return nil, ctx.Err()
		}
		q.Tips, q.Limit, q.Skip = q.Tips[:1], 0, 0
	} else {
		q.Tips = nil
	}
	args, err := historyArgs(q, "%H", empty)
	if err != nil {
		return nil, err
	}
	var batches [][]string
	parse := func(out io.Reader) error {
		rows, err := parseHistoryIDs(out)
		if err != nil {
			return err
		}
		if len(rows) != 0 {
			batches = append(batches, rows)
		}
		return nil
	}
	if empty {
		return nil, streamHistoryCommand(ctx, r.Path, args, nil, parse)
	}
	args = append([]string{"log", "--no-walk=unsorted", "--stdin"}, args[2:]...)
	if err := list.stream(ctx, r.Path, args, parse); err != nil {
		return nil, err
	}
	// Reuse a single result. For many dense batches, copy the ID headers
	// once instead of repeatedly growing the accumulated slice.
	if len(batches) == 1 {
		return batches[0], nil
	}
	return slices.Concat(batches...), nil
}
