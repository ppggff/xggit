package navigator

import (
	"slices"
	"sort"
	"strings"

	"xggit/internal/fuzzymatch"
)

const VisibleLimit = 50

// A ranking borrows the input only until the visible rows are copied.
type ranking[O, P comparable] struct {
	key   string
	index int // compact commit index when item is nil
	item  *Candidate[O, P]
	score int
}

func navigatorRankBefore[O, P comparable](a, b ranking[O, P]) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	return a.key < b.key
}

// Keep only the best cap(rows) entries, leaving equal keys in input order.
func keepNavigatorRank[O, P comparable](rows []ranking[O, P], row ranking[O, P]) []ranking[O, P] {
	if len(rows) == cap(rows) {
		last := len(rows) - 1
		if !navigatorRankBefore(row, rows[last]) {
			return rows
		}
		rows = rows[:last]
	}
	at := sort.Search(len(rows), func(i int) bool { return navigatorRankBefore(row, rows[i]) })
	return slices.Insert(rows, at, row)
}

func Rank[O, P comparable](source []Candidate[O, P], query, category string) ([]Match[O, P], int) {
	return rankCandidates(source, nil, query, category, Context[O]{}, nil)
}

func rankCandidates[O, P comparable](source []Candidate[O, P], commits *commitSource[O, P], query, category string, owner Context[O], text func(string) string) ([]Match[O, P], int) {
	query = strings.TrimSpace(query)
	if strings.HasPrefix(query, ">") {
		owner = Context[O]{}
		category = "命令"
		query = strings.TrimSpace(strings.TrimPrefix(query, ">"))
	}
	scorer := newScorer[O, P](query)
	discovery := query == "" && category == "全部"
	top := make([]ranking[O, P], 0, VisibleLimit)
	recent, stars := make([]ranking[O, P], 0, 5), make([]ranking[O, P], 0, 5)
	total := 0
	add := func(candidates []Candidate[O, P]) {
		for i := range candidates {
			v := &candidates[i]
			if category != "全部" && category != "" {
				if category == "收藏" {
					if !v.Star {
						continue
					}
				} else if category == "最近" {
					if !v.Recent {
						continue
					}
				} else if navKinds[v.Kind] != category {
					continue
				}
			}
			if discovery && !v.Default && !v.Star && !v.Recent {
				continue
			}
			score, ok := scorer.score(v)
			if !ok {
				continue
			}
			candidate := ranking[O, P]{item: v, key: v.ID, score: score}
			if discovery && !v.Default {
				// In the default view the recent quota takes precedence for
				// an entry that is also starred. Count only eligible rows.
				if v.Recent {
					recent = keepNavigatorRank(recent, candidate)
				} else if v.Star {
					stars = keepNavigatorRank(stars, candidate)
				}
				continue
			}
			top = keepNavigatorRank(top, candidate)
			total++
		}
	}
	add(source)
	top, extra, exact := commits.rank(&scorer, query, category, top)
	total += extra
	if owner.present() && query != "" {
		all := category == "全部" || category == ""
		switch {
		case Hash(query) != "":
			// A short hash can resolve a commit even when other rows match.
			if !exact && (all || category == "提交") {
				add(Suggestions[O, P](source, query, owner, text))
			}
		case total == 0 && all:
			// Scoring already proved no source item matches.
			add(Suggestions[O, P](nil, query, owner, text))
		case total == 0 && category == "命令":
			// A match hidden by this category still suppresses suggestions.
			if more := Suggestions[O, P](source, query, owner, text); len(more) != 0 && !commits.hasMatch(&scorer) {
				add(more)
			}
		}
	}
	for _, group := range [][]ranking[O, P]{recent, stars} {
		total += len(group)
		for _, candidate := range group {
			top = keepNavigatorRank(top, candidate)
		}
	}
	rows := make([]Match[O, P], len(top))
	for i, v := range top {
		var item Candidate[O, P]
		if v.item == nil {
			item = commits.candidate(v.index, v.key)
		} else {
			item = *v.item
		}
		positions := []int{}
		if len(scorer.terms) > 0 {
			scorer.title = scorer.title[:0].AppendLower(item.Title)
		}
		for _, word := range scorer.terms {
			_, hits, _ := scorer.title.Field(word)
			if len(positions) == 0 && len(hits) > 0 {
				positions = hits
			} else {
				positions = append(positions, hits...)
			}
		}
		slices.Sort(positions)
		rows[i] = Match[O, P]{item, v.score, slices.Compact(positions)}
	}
	return rows, total
}

// The buffers belong to one query. Nothing in the returned rows aliases
// them, and the secondary field is folded only on the first title miss.
type scorer[O, P comparable] struct {
	terms         []fuzzymatch.Text
	title, detail fuzzymatch.Text
}

func newScorer[O, P comparable](query string) scorer[O, P] {
	var s scorer[O, P]
	for _, word := range strings.Fields(query) {
		s.terms = append(s.terms, fuzzymatch.Text(nil).AppendLower(word))
	}
	return s
}

func (s *scorer[O, P]) score(v *Candidate[O, P]) (int, bool) {
	score := v.Rank
	if len(s.terms) > 0 {
		s.title = s.title[:0].AppendLower(v.Title)
		var ok bool
		score, ok = s.scoreTerms(func(dst fuzzymatch.Text) fuzzymatch.Text {
			return dst.AppendLower(v.Detail).AppendLower(" ").AppendLower(v.Keywords)
		})
		if !ok {
			return 0, false
		}
		if v.Recent {
			score += 20
		}
		if v.Star {
			score += 10
		}
	}
	if v.Disabled != "" {
		score -= 100000000
	}
	return score, true
}

func (s *scorer[O, P]) scoreTerms(detail func(fuzzymatch.Text) fuzzymatch.Text) (int, bool) {
	score := 0
	s.detail = s.detail[:0]
	for _, word := range s.terms {
		if primary, ok := s.title.Score(word); ok {
			score += primary + 10000
			continue
		}
		// The space separating detail from keywords counts even when one
		// is empty. Materialize their runes only on the first title miss.
		if len(s.detail) == 0 {
			s.detail = detail(s.detail)
		}
		secondary, ok := s.detail.Score(word)
		if !ok {
			return 0, false
		}
		score += min(3000, secondary)
	}
	return score * 100, true
}
