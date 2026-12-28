package history

import (
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

// Fold eligibility is sparse in large histories. Check the candidate
// IDs against this exact graph so stale filters never add missing rows.
func (s State) SuggestFolds(needle string, reset func(), add func(...string)) {
	commits, layout, eligible, folded := s.commits, s.layout(), s.canFold, s.folds
	candidates := len(eligible) + len(folded)
	if candidates == 0 {
		return
	}
	// Prefer a sequential scan when the candidate maps are dense.
	if candidates <= len(commits)/2 {
		index := layout.PublishedCommitIndex(commits)
		if index.MatchesOrder(commits) {
			// An exact match restores the unfiltered menu regardless of map order.
			if needle != "" && (eligible[needle] || folded[needle]) {
				if _, ok := index.Lookup(needle); ok {
					reset()
				}
			}
			for _, ids := range []map[string]bool{eligible, folded} {
				for id, on := range ids {
					if !on {
						continue
					}
					if _, ok := index.Lookup(id); ok {
						add(id)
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
			add(id)
		}
	}
}

func SuggestScope(s State, refs []gitread.Ref, add func(string)) {
	for _, ref := range refs {
		if ref.IsCommit() && refname.IsReference(ref.Kind) {
			add(ref.Name)
		}
	}
	for _, current := range []map[string]bool{s.included, s.hidden} {
		for key, on := range current {
			if on {
				add(key)
			}
		}
	}
}
