package app

// Cross-feature coordination. Combine the shared table with history or
// comparison selection and local filtering.

import "slices"

// historyTable is the displayed row order, distinct from both the repository
// traversal and the full range of a locate scan. Only comparison filtering
// changes that order. It never changes the persisted pair or history selection.
type historyTable struct {
	historyListProjection
	unfiltered int
	find       historyFindCache
	selected   []string
	cursor     string
	cursorRow  int
}

func (p *page) displayedHistory() historyTable {
	list := p.historyListProjection()
	t := historyTable{historyListProjection: list, unfiltered: list.layout.Len(), cursor: historyGraphCursor(p), cursorRow: p.timeline.Row()}
	if list.mode == "" {
		t.selected = p.observation.selectedIDs(p)
		return t
	}
	f := p.compare.Find()
	t.find = p.findInHistoryList(list, f)
	t.historyListProjection = p.filteredHistoryList(list, f, t.find)
	pair, _, _ := p.comparison().Compared()
	if list.fixed {
		t.cursor = ""
	}
	if p.compare.Visiting() {
		t.cursor = p.commit.OID
	}
	// A comparison may hide one or both endpoints. Only visible rows
	// participate in selection and relative navigation, even during inspection.
	t.cursorRow = -1
	for i := range t.layout.Len() {
		id := t.layout.ID(i)
		if id == t.cursor {
			t.cursorRow = i
		}
		selected := id == pair.Old || id == pair.New
		if p.compare.Visiting() {
			selected = id == t.cursor
		}
		if selected {
			t.selected = append(t.selected, id)
		}
	}
	if t.cursorRow < 0 {
		t.cursor = ""
	}
	return t
}

// Ordinary history keeps pagination metadata even when folding hides rows.
// A comparison is a separate, locally filtered list with no next page.
func (t historyTable) window(p *page) *UIHistoryWindow {
	if t.mode == "" {
		return historyWindow(p)
	}
	w := &UIHistoryWindow{Loaded: t.layout.Len(), TotalKnown: !t.partial}
	if w.TotalKnown {
		w.Total = w.Loaded
	}
	return w
}

func (t historyTable) isSelected(id string) bool {
	if t.mode != "" {
		return slices.Contains(t.selected, id)
	}
	_, ok := slices.BinarySearch(t.selected, id)
	return ok
}

func (t historyTable) adjacent(previous bool) string {
	rows := t.layout
	i := t.cursorRow
	if i < 0 && previous && t.mode != "" {
		i = rows.Len()
	}
	if previous {
		i--
	} else {
		i++
	}
	if i < 0 || i >= rows.Len() {
		return ""
	}
	return rows.ID(i)
}
