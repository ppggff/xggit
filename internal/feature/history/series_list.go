package history

// SharedPrefix can borrow the longest shared prefix if an immutable
// position index proves uniqueness and order. Independent traversals fall
// back to CollectItems, even if their first IDs happen to be equal.
func SharedPrefix[P comparable](count int, pageAt func(int) P, published func(P) Series, indexed func(P) bool, limit int) Series {
	var owner P
	var longest Series
	for i := range count {
		p := pageAt(i)
		rows := published(p)
		if rows.Len() == 0 {
			continue
		}
		if longest.Loaded() && longest.Key() != rows.Key() {
			return Series{}
		}
		if rows.Len() > longest.Len() {
			owner, longest = p, rows
		}
	}
	if longest.Len() <= limit || !indexed(owner) {
		return Series{}
	}
	return longest
}

// CollectItems borrows only the rows needed during candidate construction.
// The caller supplies a private working set of wanted IDs for early exit.
func CollectItems[P any](count int, pageAt func(int) P, published func(P) Series, includeAll bool, wanted map[string]bool, limit int) []Item {
	if !includeAll && len(wanted) == 0 {
		return nil
	}
	// A second tab can expose a longer prefix of the same backing array.
	// Keep just its new tail, without changing precedence across windows.
	prefix := map[CommitKey]int{}
	type span struct {
		series Series
		start  int
	}
	var windows []span
	capacity := len(wanted)
	for i := range count {
		p := pageAt(i)
		series := published(p)
		if series.Len() == 0 {
			continue
		}
		first := series.Key()
		start := prefix[first]
		if start >= series.Len() {
			continue
		}
		prefix[first] = series.Len()
		windows = append(windows, span{series, start})
		if includeAll {
			capacity = max(capacity, series.Len())
		}
	}
	var seen map[string]bool
	if includeAll && (len(windows) > 1 || capacity > limit) {
		seen = make(map[string]bool, capacity)
	}
	out := make([]Item, 0, capacity)
	for _, window := range windows {
		for i := window.start; i < window.series.Len(); i++ {
			co := window.series.Item(i)
			if !includeAll {
				if !wanted[co.ID()] {
					continue
				}
				delete(wanted, co.ID())
			} else if seen != nil {
				if seen[co.ID()] {
					continue
				}
				seen[co.ID()] = true
			}
			out = append(out, co)
			if !includeAll && len(wanted) == 0 {
				return out
			}
		}
	}
	return out
}
