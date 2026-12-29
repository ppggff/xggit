package sidebar

import (
	"slices"
)

type Display struct {
	Preferences                     *Report
	Requested, Cursor, Filter, Mode string
}

// Filtering may have removed the row the user selected. Preserve both keys
// without replacing the cursor that will be restored when the filter clears.
func DescribeSidebar(s State, remotes []string, rows []Row) Display {
	return Display{Preferences: NewReport(s, remotes), Requested: s.Cursor(), Cursor: EffectiveCursor(rows, s.Cursor()), Filter: s.Filter(), Mode: s.Scope()}
}

// EnabledKeys preserves the stable order and empty JSON array of a set.
func EnabledKeys(m map[string]bool) []string {
	out := []string{}
	for key, on := range m {
		if on {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

// The query exposes each page independently, including background pages. These
// values are observations; the durable serializer uses the full savedSidebar.
type PageReport struct {
	Token             string   `json:"token"`
	Filter            string   `json:"filter"`
	Preferences       *Report  `json:"preferences"`
	Collapsed         []string `json:"collapsed"`
	FilteredCollapsed []string `json:"filteredCollapsed"`
	RequestedCursor   string   `json:"requestedCursor"`
	Cursor            string   `json:"cursor"`
}

func PageState(s State, remotes []string, rows []Row, token string) *PageReport {
	d := DescribeSidebar(s, remotes, rows)
	return &PageReport{
		Token: token, Filter: d.Filter, Preferences: d.Preferences,
		Collapsed: EnabledKeys(s.Collapsed()), FilteredCollapsed: EnabledKeys(s.FilterCollapsed()),
		RequestedCursor: d.Requested, Cursor: d.Cursor,
	}
}
