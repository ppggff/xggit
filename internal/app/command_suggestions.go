package app

import (
	"slices"
	"strings"

	"xggit/internal/fuzzymatch"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

const commandSuggestionLimit = 200

type commandSuggestionMatch struct {
	value string
	score int
}

func compareCommandSuggestion(a, b commandSuggestionMatch) int {
	if a.score != b.score {
		if a.score > b.score {
			return -1
		}
		return 1
	}
	return strings.Compare(a.value, b.value)
}

// A complete input selects the unfiltered menu, even if the exact
// candidate arrives last. Defer ranking while all values still fit.
type commandSuggestionList struct {
	needle  string
	first   [commandSuggestionLimit]string
	count   int
	sorted  bool
	ranking *commandSuggestionScores
}

type commandSuggestionScores struct {
	term, field fuzzymatch.Text
	matches     [commandSuggestionLimit]commandSuggestionMatch
	matched     int
}

// Sort and deduplicate the first group once. Subsequent candidates
// enter in order only while they can still reach the menu.
func (s *commandSuggestionList) prepare() {
	if !s.sorted {
		first := s.first[:s.count]
		slices.Sort(first)
		s.count = len(slices.Compact(first))
		s.sorted = true
	}
}

func (s *commandSuggestionList) add(values ...string) {
	// An entire batch may already be available, e.g. previous request IDs.
	if s.needle != "" && len(values) > commandSuggestionLimit && slices.Contains(values, s.needle) {
		s.needle = ""
	}
	for _, value := range values {
		if value == "" {
			continue
		}
		if value == s.needle {
			s.needle = ""
		}
		if !s.sorted && s.count < len(s.first) {
			s.first[s.count] = value
			s.count++
			continue
		}
		s.prepare()
		first := s.first[:s.count]
		if s.needle != "" {
			// A late exact match can still restore the alphabetical list.
			if s.ranking == nil {
				s.ranking = &commandSuggestionScores{term: fuzzymatch.Text(nil).AppendLower(s.needle)}
				for _, prior := range first {
					s.ranking.score(prior)
				}
			}
			s.ranking.score(value)
		}
		if len(first) == cap(first) && value >= first[len(first)-1] {
			continue
		}
		i, exists := slices.BinarySearch(first, value)
		if exists {
			continue
		}
		if len(first) == cap(first) {
			first = first[:len(first)-1]
		}
		s.count = len(slices.Insert(first, i, value))
	}
}

func (s *commandSuggestionScores) score(value string) {
	// Avoid decoding a long field for a sparse miss. A dense search
	// can score each field directly after filling the visible window.
	if s.matched < commandSuggestionLimit && len(s.term.RemainingAfter(value)) > 0 {
		return
	}
	s.field = s.field[:0].AppendLower(value)
	if score, ok := s.field.Score(s.term); ok {
		s.keep(commandSuggestionMatch{value, score})
	}
}

func (s *commandSuggestionScores) keep(row commandSuggestionMatch) {
	best := s.matches[:s.matched]
	if len(best) == cap(best) {
		if compareCommandSuggestion(row, best[len(best)-1]) >= 0 {
			return
		}
		best = best[:len(best)-1]
	}
	i, exists := slices.BinarySearchFunc(best, row, compareCommandSuggestion)
	if !exists {
		s.matched = len(slices.Insert(best, i, row))
	}
}

func (s *commandSuggestionList) values() []string {
	s.prepare()
	if s.needle == "" {
		out := make([]string, s.count)
		copy(out, s.first[:s.count])
		return out
	}
	if s.ranking != nil {
		return s.ranking.values()
	}
	// Small menus never needed a second window while collecting.
	var local commandSuggestionScores
	for _, value := range s.first[:s.count] {
		if score, ok := fuzzymatch.Score(value, s.needle); ok {
			local.keep(commandSuggestionMatch{value, score})
		}
	}
	return local.values()
}

func (s *commandSuggestionScores) values() []string {
	if s.matched == 0 {
		return nil
	}
	out := make([]string, s.matched)
	for i := range out {
		out[i] = s.matches[i].value
	}
	return out
}

// Fold eligibility is sparse in large histories. Check the candidate
// IDs against this exact graph so stale filters never add missing rows.
func (s *commandSuggestionList) addFolds(commits []gitread.Commit, layout graph.Layout, eligible, folded map[string]bool) {
	candidates := len(eligible) + len(folded)
	if candidates == 0 {
		return
	}
	// Prefer a sequential scan when the candidate maps are dense.
	if candidates <= len(commits)/2 {
		index := layout.PublishedCommitIndex(commits)
		if index.MatchesOrder(commits) {
			// An exact match restores the unfiltered menu regardless of map order.
			if s.needle != "" && (eligible[s.needle] || folded[s.needle]) {
				if _, ok := index.Lookup(s.needle); ok {
					s.needle = ""
				}
			}
			for _, ids := range []map[string]bool{eligible, folded} {
				for id, on := range ids {
					if !on {
						continue
					}
					if _, ok := index.Lookup(id); ok {
						s.add(id)
					}
				}
			}
			return
		}
	}
	// A folded layout can omit older candidates, so it cannot validate
	// membership. Independently assembled rows also take this path.
	for i := range commits {
		id := commits[i].OID
		if eligible[id] || folded[id] {
			s.add(id)
		}
	}
}
