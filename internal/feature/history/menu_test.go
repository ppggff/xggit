package history

import (
	"slices"
	"strconv"
	"testing"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func TestHistoryMenuOnlyOffersCurrentEnabledItems(t *testing.T) {
	const input = historyview.GraphSpacingInputKey
	items := []historyview.MenuItem{{Key: "disabled", Disabled: true}, {Key: historyview.HistoryColumnsMenuKey}, {Children: []historyview.MenuItem{{Key: "regular"}, {Key: input, InputValue: "12"}}}}
	scope := OfferMenu("frame", "selection", items)
	items[2].Children[0].Key = "other"
	for _, key := range []string{"", "disabled", "other", historyview.HistoryColumnsMenuKey} {
		if _, ok := scope.Entry(key); ok {
			t.Fatal(key)
		}
	}
	if v, ok := scope.Entry("regular"); v || !ok {
		t.Fatal("regular item lost")
	}
	if v, ok := scope.Entry(input); !v || !ok {
		t.Fatal("input lost")
	}
	if !scope.Matches("frame", func() string { return "selection" }) || scope.Matches("frame", func() string { return "changed" }) || scope.Matches("stale", nil) {
		t.Fatal("stale scope accepted")
	}
	spacing := strconv.Itoa(historyview.MinGraphLaneSpacing)
	for _, tc := range []struct {
		key, value        string
		input, registered bool
		want              string
		fail              bool
	}{
		{input, " " + spacing, true, false, spacing, false}, {input, "?", true, true, "", true}, {input, spacing, false, true, "", true},
		{"regular", "", false, true, "", false}, {"regular", "", false, false, "", true}, {"regular", spacing, true, true, "", true},
	} {
		got, fail := ResolveChoice(historycommand.MenuChoice{Key: tc.key, Scope: "scope", Value: tc.value}, tc.input, tc.registered, func(s string) string { return s })
		if got != tc.want || (fail.Error != "") != tc.fail || tc.fail && fail.Status != "rejected" || tc.value == "?" && fail.Scope != "scope" {
			t.Fatal(tc, got, fail)
		}
	}
}

func TestHistoryMenuUsesOnlyRequestedColumnAndReference(t *testing.T) {
	model := historyview.New(historyview.Values{GraphLaneSpacing: 14, TableMenu: []historyview.MenuItem{{Key: "table"}}}, nil, historyview.Style{}, nil, nil)
	var visits []string
	render := func(column, key string) ([]historyview.MenuItem, string) {
		visits = nil
		return ColumnItems(historycommand.MenuRequest{Column: column, Reference: key}, model, func(s string) string { return s },
			func() []refname.Badge {
				return []refname.Badge{{Label: "main", Target: "head"}, {Label: "v1", Kind: "tag", Target: "tag"}}
			},
			func(b refname.Badge) []navigationview.MenuItem {
				visits = append(visits, b.Key())
				return []navigationview.MenuItem{{Key: b.Key()}}
			},
			func([]refname.Badge) ([]historyview.MenuItem, []historyview.MenuItem) {
				return []historyview.MenuItem{{Key: "row"}}, []historyview.MenuItem{{Key: "author"}}
			},
			func(n int) historyview.MenuItem {
				if n != 14 {
					t.Fatal(n)
				}
				return historyview.MenuItem{Key: "spacing"}
			})
	}
	if m, e := render("reference", ""); e != "" || len(m) != 2 || m[1].Label != "tag: v1" || m[1].Children[0].Key != "tag" || !slices.Equal(visits, []string{"head", "tag"}) {
		t.Fatal(m, e, visits)
	}
	if m, e := render("reference", "tag"); e != "" || len(m) != 1 || m[0].Key != "tag" || !slices.Equal(visits, []string{"tag"}) {
		t.Fatal(m, e, visits)
	}
	for _, r := range [][2]string{{"reference", "missing"}, {"graph", "tag"}, {"unknown", ""}} {
		if _, e := render(r[0], r[1]); e == "" || len(visits) != 0 {
			t.Fatal(r, e, visits)
		}
	}
	for _, column := range []string{"id", "author", "subject", "date", "graph"} {
		m, e := render(column, "")
		if e != "" || len(visits) != 0 {
			t.Fatal(column, m, e)
		}
		if column == "graph" {
			if len(m) != 5 || m[0].Key != "spacing" || m[1].Key != historyview.HistoryColumnsMenuKey || !m[2].Separator {
				t.Fatal(m)
			}
			m = m[3:]
		}
		if len(m) != 2 || m[1].Key != "table" || (column == "author") != (m[0].Key == "author") {
			t.Fatal(column, m)
		}
	}
}
