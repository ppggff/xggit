package historyui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func TestHistoryEmptyFooterReleasesSpaceAndKeepsRealControls(t *testing.T) {
	for _, mode := range []string{"empty", "load", "graph", "compare", "warning"} {
		withControl := mode != "empty"
		r := New()
		v := historyview.Values{Scene: "test", TargetKey: "table", Query: historyview.Field{Key: "query", Lifetime: "test", Label: "query"}, Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"}}
		if mode == "load" {
			v.LoadControls = []historyview.Control{{Key: "load", Label: "load-more"}}
		}
		if mode == "graph" {
			v.Lanes = 100
		}
		if mode == "compare" {
			v.Compare = historyview.Control{Key: "compare", Label: "compare"}
		}
		if mode == "warning" {
			v.SelectionWarning = "warning"
		}
		snap := historyview.New(v, nil, historyview.Style{}, nil, map[string]string{"历史列表": "history", "分支图横向滚动": "graph"})
		tt := ui.NewTester(func(c *ui.Context) { r.Render(c, snap, historycommand.Bind(nil, nil, nil)) }, 1000, 600)
		tt.Frame()
		tt.Frame()
		table, ok := tt.Find("history")
		if !ok {
			t.Fatal("missing table")
		}
		if (!withControl || mode == "graph") && table.Y+table.H < 599 {
			t.Fatalf("empty footer still reserves height: %v", table)
		}
		if withControl {
			label := map[string]string{"load": "load-more", "graph": "graph", "compare": "compare", "warning": "warning"}[mode]
			if _, ok := tt.Find(label); !ok {
				t.Fatal("real footer control disappeared")
			}
		}
	}
}
