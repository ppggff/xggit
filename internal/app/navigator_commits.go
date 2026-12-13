package app

import (
	"strings"

	"xggit/internal/fuzzymatch"
	"xggit/internal/gitread"
)

// Ordinary commits share a captured repository and have no saved rank or
// flags. Keep only the text needed for scoring, never a pointer to a page's
// backing array. Bookmarks, recents, and non-hash targets use normal rows.
type navigatorCommit struct{ oid, subject, author string }
type navigatorCommitSource struct {
	owner                              *session
	common, worktree, sourceID, prefix string
	short                              int
	rows                               []navigatorCommit
}

func (h *navigatorCommitSource) append(c *gitread.Commit) {
	title := c.Subject()
	if len(c.Message) > len(title) {
		title = strings.Clone(title)
	}
	h.rows = append(h.rows, navigatorCommit{c.OID, title, c.Author})
}

func (h *navigatorCommitSource) id(i int) string {
	return navID(h.common, h.worktree, "commit", h.rows[i].oid, "", "")
}

func (h *navigatorCommitSource) candidate(i int, id string) navCandidate {
	c := h.rows[i]
	return navCandidate{
		ID:   id,
		Kind: "commit", Owner: h.owner, Common: h.common, Worktree: h.worktree, SourceID: h.sourceID, Target: c.oid,
		Title:  c.oid[:min(len(c.oid), h.short)] + " " + c.subject,
		Detail: h.prefix + c.oid + " · " + c.author,
	}
}

// A query borrows prepared terms only during one pass over the rows.
type navigatorCommitQuery struct {
	scorer           *navigatorScorer
	short            int
	prefix, required fuzzymatch.Text
	checkHash        bool
}

func afterCommitHash(word fuzzymatch.Text) fuzzymatch.Text {
	for i, c := range word {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return word[i:]
		}
	}
	return nil
}

func (h *navigatorCommitSource) prepare(s *navigatorScorer) navigatorCommitQuery {
	q := navigatorCommitQuery{scorer: s, short: h.short}
	if len(s.terms) == 0 {
		return q
	}
	q.prefix = fuzzymatch.Text(nil).AppendLower(h.prefix)
	// The detail prefix, full hash and separator also cover the shorter
	// hash and space before a title. Allow any hex digits in the hash.
	// Whatever remains must occur in the subject or the author. Check a
	// single necessary word, choosing the longest such suffix.
	var hexTerm fuzzymatch.Text
	for _, term := range s.terms {
		tail := term.RemainingAfter(h.prefix)
		suffix := afterCommitHash(tail)
		if len(suffix) == 0 {
			if len(term) >= 7 && len(tail) > len(hexTerm) {
				hexTerm = tail
			}
			continue
		}
		need := suffix.RemainingAfter(" · ")
		if len(need) > len(q.required) {
			q.required = need
		}
	}
	// For long hex queries, use the actual hash to narrow the suffix.
	if len(q.required) == 0 && len(hexTerm) != 0 {
		q.required, q.checkHash = hexTerm, true
	}
	return q
}

func (q *navigatorCommitQuery) score(c navigatorCommit) (int, bool) {
	s := q.scorer
	if len(s.terms) == 0 {
		return 0, true
	}
	need := q.required
	if q.checkHash {
		need = need.RemainingAfter(c.oid)
	}
	if len(need) != 0 && len(need.RemainingAfter(c.subject)) != 0 && len(need.RemainingAfter(c.author)) != 0 {
		return 0, false
	}
	short := c.oid[:min(len(c.oid), q.short)]
	s.title = s.title[:0].AppendLower(short).AppendLower(" ").AppendLower(c.subject)
	return s.scoreTerms(func(dst fuzzymatch.Text) fuzzymatch.Text {
		return append(dst, q.prefix...).AppendLower(c.oid).AppendLower(" · ").AppendLower(c.author).AppendLower(" ")
	})
}

func (h *navigatorCommitSource) hasMatch(s *navigatorScorer) bool {
	if h == nil {
		return false
	}
	q := h.prepare(s)
	for _, c := range h.rows {
		if _, ok := q.score(c); ok {
			return true
		}
	}
	return false
}

// Every compact row has the same JSON identity prefix and only hex digits
// in the target. Rank these rows by OID, then merge at most fifty rows into
// the normal ranking using their complete, original identities.
func (h *navigatorCommitSource) rank(s *navigatorScorer, query, category string, top []navigatorRank) ([]navigatorRank, int, bool) {
	if h == nil || category != "" && category != "提交" && (category != "全部" || query == "") {
		return top, 0, false
	}
	best := make([]navigatorRank, 0, navigatorVisibleLimit)
	total := 0
	exact := false
	q := h.prepare(s)
	for i, c := range h.rows {
		if c.oid == query {
			exact = true
		}
		if score, ok := q.score(c); ok {
			best = keepNavigatorRank(best, navigatorRank{key: c.oid, score: score, index: i})
			total++
		}
	}
	for _, row := range best {
		row.key = h.id(row.index)
		top = keepNavigatorRank(top, row)
	}
	return top, total, exact
}
