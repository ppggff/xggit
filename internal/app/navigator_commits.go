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

func (h *navigatorCommitSource) score(s *navigatorScorer, c navigatorCommit) (int, bool) {
	if len(s.terms) == 0 {
		return 0, true
	}
	short := c.oid[:min(len(c.oid), h.short)]
	s.title = s.title[:0].AppendLower(short).AppendLower(" ").AppendLower(c.subject)
	return s.scoreTerms(func(dst fuzzymatch.Text) fuzzymatch.Text {
		return dst.AppendLower(h.prefix).AppendLower(c.oid).AppendLower(" · ").AppendLower(c.author).AppendLower(" ")
	})
}

func (h *navigatorCommitSource) hasMatch(s *navigatorScorer) bool {
	if h == nil {
		return false
	}
	for _, c := range h.rows {
		if _, ok := h.score(s, c); ok {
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
	for i, c := range h.rows {
		if c.oid == query {
			exact = true
		}
		if score, ok := h.score(s, c); ok {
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
