package app

import (
	"fmt"
	"slices"
	"testing"
)

func TestNavigatorRankingBoundsResultsAndDeduplicatesHighlights(t *testing.T) {
	var source []navCandidate
	for i := 999; i >= 0; i-- {
		source = append(source, navCandidate{ID: fmt.Sprintf("item-%03d", i), Title: "修复 abc abc", Kind: "commit"})
	}
	source = append(source, navCandidate{ID: "winner", Title: "abc", Kind: "commit"})
	rows, total := rankNavigator(source, "abc ab", "全部")
	if total != 1001 || len(rows) != 50 || cap(rows) != 50 || rows[0].Item.ID != "winner" || !slices.Equal(rows[0].Highlight, []int{0, 1, 2}) {
		t.Fatal(total, len(rows), cap(rows))
	}
	for i, row := range rows[1:] {
		if row.Item.ID != fmt.Sprintf("item-%03d", i) || !slices.Equal(row.Highlight, []int{3, 4, 5}) {
			t.Fatal(i, row)
		}
	}
	rows[0].Highlight[0] = 100
	if source[len(source)-1].Title != "abc" || rows[1].Highlight[0] != 3 {
		t.Fatal("visible rows share writable highlights")
	}
	none, total := rankNavigator(source, "absent", "全部")
	if none == nil || len(none) != 0 || cap(none) != 0 || total != 0 {
		t.Fatal("empty results held input capacity", total, cap(none))
	}
}

func TestNavigatorRankingAppliesDiscoveryQuotasBeforeTopRows(t *testing.T) {
	source := []navCandidate{
		{ID: "current", Title: "page", Default: true, Recent: true, Rank: 500},
		{ID: "inactive", Disabled: "offline", Default: true, Rank: 5000},
		{ID: "hidden", Rank: 10000},
	}
	for i := range 12 {
		source = append(source, navCandidate{ID: fmt.Sprint("both", i), Star: true, Recent: true, Rank: 100 + i},
			navCandidate{ID: fmt.Sprint("star", i), Star: true, Rank: i})
	}
	rows, total := rankNavigator(source, "  ", "全部")
	if total != 12 || len(rows) != 12 || rows[0].Item.ID != "current" || rows[11].Item.ID != "inactive" {
		t.Fatal(total, rows)
	}
	for i := range 5 {
		if rows[1+i].Item.ID != fmt.Sprint("both", 11-i) || rows[6+i].Item.ID != fmt.Sprint("star", 11-i) {
			t.Fatal(i, rows)
		}
	}
	if _, total = rankNavigator(source, "", "收藏"); total != 24 {
		t.Fatal(total)
	}
	if _, total = rankNavigator(source, "", "最近"); total != 13 {
		t.Fatal(total)
	}
	if rows, total = rankNavigator([]navCandidate{{Title: "unrelated", Detail: "fix"}}, "fix", "全部"); total != 1 || rows[0].Highlight == nil || len(rows[0].Highlight) != 0 {
		t.Fatal("changed secondary-only result")
	}
}
