package app

import "xggit/internal/cmdkernel"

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
	t := historyTable{historyListProjection: list, unfiltered: len(list.layout.Rows), cursor: historyGraphCursor(p), cursorRow: p.row}
	if list.mode == "" {
		t.selected = p.observation.selectedIDs(p)
		return t
	}
	f := p.comparisonFind
	t.find = p.findInHistoryList(list, f)
	t.historyListProjection = p.filteredHistoryList(list, f, t.find)
	pair, _, _ := p.comparisonListPair()
	if list.fixed {
		t.cursor = ""
	}
	if p.comparisonInspection != nil {
		t.cursor = p.commit.OID
	}
	// A comparison may hide one or both endpoints. Only visible rows
	// participate in selection and relative navigation, even during inspection.
	t.cursorRow = -1
	for i, row := range t.layout.Rows {
		id := row.Commit.OID
		if id == t.cursor {
			t.cursorRow = i
		}
		selected := id == pair.Old || id == pair.New
		if p.comparisonInspection != nil {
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
func (t historyTable) window(p *page) *cmdkernel.UIHistoryWindow {
	if t.mode == "" {
		return historyWindow(p)
	}
	w := &cmdkernel.UIHistoryWindow{Loaded: len(t.layout.Rows), TotalKnown: !t.partial}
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
	rows := t.layout.Rows
	i := t.cursorRow
	if i < 0 && previous && t.mode != "" {
		i = len(rows)
	}
	if previous {
		i--
	} else {
		i++
	}
	if i < 0 || i >= len(rows) {
		return ""
	}
	return rows[i].Commit.OID
}
