package history

import (
	"fmt"
	"regexp"
	"xggit/internal/gitread"
	"xggit/internal/historyrow"
	"xggit/internal/searchterm"
)

// MatchCache keeps the compiled highlights of the applied query, each with
// the conditions it was compiled from.
type MatchCache struct {
	fieldKey, termsKey string
	field              *regexp.Regexp
	terms              map[string]*regexp.Regexp
}

func (m *MatchCache) Field(s State, field string) *regexp.Regexp {
	q := s.Criteria()
	if !s.Highlights(field) {
		return nil
	}
	key := fmt.Sprintf("%t:%s", q.Regexp, q.Text)
	if key != m.fieldKey {
		m.fieldKey = key
		m.field = searchterm.Matcher(q.Text, q.Regexp)
	}
	return m.field
}

func (m *MatchCache) highlights(key string, terms []gitread.HistoryTerm) map[string]*regexp.Regexp {
	if m.termsKey != key {
		m.termsKey = key
		m.terms = searchterm.Highlights(terms)
	}
	return m.terms
}
func (m *MatchCache) Subject(q *LocateCriteria) *regexp.Regexp {
	return m.highlights(q.key, q.terms)["subject"]
}

// Decorate reads immutable query terms directly. A prepared document can keep
// an older pattern map while a new draft is being compiled.
func (m *MatchCache) Decorate(s State, locate LocateView, mode bool, enrichment Enrichment, index *gitread.HistoryIndex, commits *historyrow.Document, text func(string) string) (historyrow.Document, string, bool) {
	var hint string
	var terms []gitread.HistoryTerm
	var key string
	if mode {
		terms, key = locate.terms, locate.key
	}
	locating := len(terms) > 0
	if !locating {
		terms = s.Terms()
		key = gitread.EncodeTerms(terms)
	}
	if len(terms) > 0 || enrichment.Blocks().Len() > 0 {
		blocks := enrichment.Blocks()
		if !enrichment.Current(index) {
			blocks = Messages{}
		}
		patterns := m.highlights(key, terms)
		doc := blocks.Document(*commits, patterns)
		if locating {
			if matches := locate.Matches; matches != nil {
				doc = matches.Highlight(doc)
				// Git may have matched an email, a mailmapped identity or
				// another field with no visible range in a summary row.
				hint = text("命中")
				if len(terms) == 1 && terms[0].Kind == "作者" && patterns["author"] != nil {
					hint = text("作者命中")
				} else if len(terms) == 1 && terms[0].Kind == "提交者" && patterns["committer"] != nil {
					hint = text("提交者命中")
				}
			} else if DeferHighlights(terms) {
				doc = doc.WithLocate(map[string]struct{}{}, false, nil)
			}
		}
		return doc, hint, true
	}
	return historyrow.Document{}, "", false
}
