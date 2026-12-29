package workspace

import (
	"iter"
	"maps"
	"slices"
	"xggit/internal/gitread"
)

// Installation places a recovered repository in the first matching
// unavailable slot. Only recovery coalesces live copies of that repository.
// Each merge is delivered in tab order, before the final selection changes.
func Installation[O comparable](sessions iter.Seq2[int, O], previous, added O, path string, restoring, activate bool,
	describe func(O) (*gitread.Repo, bool)) (order []O, selected O, merged []O) {
	repo, _ := describe(added)
	replaced := false
	for _, old := range sessions {
		r, unavailable := describe(old)
		switch {
		case !replaced && unavailable && (r.Location() == path || r.Location() == repo.Location()):
			order = append(order, added)
			replaced = true
		case restoring && !unavailable && r.Identity() == repo.Identity():
			merged = append(merged, old)
		default:
			order = append(order, old)
		}
	}
	if !replaced {
		order = append(order, added)
	}
	if activate || !slices.Contains(order, previous) {
		previous = added
	}
	return order, previous, merged
}

type Worktrees[P comparable] struct {
	Path  string
	Pages []P
	Main  map[string]P
}

// Merged preserves known worktree mains, then fills missing locations
// from a duplicate. Other tabs remain visible in their previous order.
func (w Worktrees[P]) Merged(old Worktrees[P]) (map[string]P, []P) {
	var absent P
	mains := maps.Clone(w.Main)
	if mains == nil {
		mains = map[string]P{w.Path: w.Pages[0]}
	}
	for key, p := range old.Main {
		if mains[key] == absent {
			mains[key] = p
		}
	}
	if old.Path != w.Path && mains[old.Path] == absent && len(old.Pages) > 0 {
		mains[old.Path] = old.Pages[0]
	}
	var extra []P
	if len(old.Pages) > 1 {
		extra = old.Pages[1:]
	}
	return mains, extra
}
func MergedReading[P comparable](pages []P, current P) (main, selected P, ok bool) {
	if len(pages) == 0 {
		return main, selected, false
	}
	return pages[0], current, true
}
