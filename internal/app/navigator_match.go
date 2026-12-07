package app

import (
	"sort"
	"strings"
	"xggit/internal/fuzzymatch"
)

func rankNavigator(source []navCandidate, query, category string) ([]navMatch, int) {
	return rankCandidates(source, query, category, true)
}
func rankCandidates(source []navCandidate, query, category string, commandPrefix bool) ([]navMatch, int) {
	query = strings.TrimSpace(query)
	if commandPrefix && strings.HasPrefix(query, ">") {
		category = "命令"
		query = strings.TrimSpace(strings.TrimPrefix(query, ">"))
	}
	terms := strings.Fields(query)
	out := make([]navMatch, 0, len(source))
	for _, v := range source {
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
		if len(terms) == 0 && category == "全部" && !v.Default && !v.Star && !v.Recent {
			continue
		}
		score := 0
		high := map[int]bool{}
		matched := true
		for _, term := range terms {
			primary, pos, ok := fuzzymatch.Field(v.Title, term)
			// An auxiliary exact match must not beat a good primary name match.
			if ok {
				score += primary + 10000
				for _, i := range pos {
					high[i] = true
				}
			} else {
				secondary, _, aux := fuzzymatch.Field(v.Detail+" "+v.Keywords, term)
				if !aux {
					matched = false
					break
				}
				score += min(3000, secondary)
			}
		}
		if !matched {
			continue
		}
		if len(terms) == 0 {
			score = v.Rank
		} else {
			score *= 100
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
		positions := make([]int, 0, len(high))
		for i := range high {
			positions = append(positions, i)
		}
		sort.Ints(positions)
		out = append(out, navMatch{v, score, positions})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Item.ID < out[j].Item.ID
	})
	if query == "" && category == "全部" {
		// Keep discovery targets visible instead of filling all fifty slots
		// with the existing commit MRU.
		filtered := out[:0]
		recent, stars := 0, 0
		for _, v := range out {
			if !v.Item.Default {
				if v.Item.Recent {
					recent++
					if recent > 5 {
						continue
					}
				} else if v.Item.Star {
					stars++
					if stars > 5 {
						continue
					}
				}
			}
			filtered = append(filtered, v)
		}
		out = filtered
	}
	total := len(out)
	if len(out) > 50 {
		out = out[:50]
	}
	return out, total
}
