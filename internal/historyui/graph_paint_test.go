package historyui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

// The table clips its whole column, including the padding on both sides of
// the graph box. A sloping line can cross the column with both nodes outside.
func TestGraphPaintKeepsColumnInsetsAndCrossingLines(t *testing.T) {
	rt := New()
	v := historyview.Values{
		Scene: "graph", TargetKey: "list", Lanes: 32, GraphLaneSpacing: 24,
		Query:  historyview.Field{Key: "query", Lifetime: "graph", Label: "query"},
		Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"},
		Reading: historyview.Reading{Columns: historyview.ColumnLayout{Widths: []historyview.ColumnWidth{{ID: "graph", Width: 146}}}},
	}
	snap := historyview.New(v, nil, historyview.Style{FontSize: 12}, nil, nil)
	tt := ui.NewTester(func(c *ui.Context) { rt.Render(c, snap, historycommand.Bind(nil, nil, nil)) }, 900, 350)
	draw := func(from, to int, offset float32, ink ui.Color) []byte {
		edge := historyview.Edge{From: from, To: to, End: 1, Color: ink}
		rows := []historyview.Row{{Key: "first", OID: "a", Hash: "a", Lane: 1, Edges: []historyview.Edge{edge}}}
		snap = historyview.New(v, rows, historyview.Style{FontSize: 12}, nil, nil)
		if p := rt.panes[v.Scene]; p != nil {
			p.graphScroll.X = offset
		}
		tt.Frame()
		tt.Frame()
		return bytes.Clone(tt.Image().Pix)
	}
	dark, light := ui.Color{B: 255, A: 255}, ui.Color{R: 255, A: 255}
	draw(0, 0, 0, dark)
	width := rt.panes[v.Scene].graphViewport
	if width <= 0 {
		t.Fatal("no graph viewport")
	}
	for _, tc := range []struct {
		name     string
		from, to int
		offset   float32
		visible  bool
	}{
		{"left padding", 0, 0, historyview.GraphLaneX(0, v.GraphLaneSpacing) + 6, true},
		{"right padding", 10, 10, historyview.GraphLaneX(10, v.GraphLaneSpacing) - width - 6, true},
		{"crosses left to right", 0, 20, 120, true},
		{"crosses right to left", 20, 0, 120, true},
		{"hidden left", 1, 2, 120, false},
		{"hidden right", 19, 20, 120, false},
	} {
		first := draw(tc.from, tc.to, tc.offset, dark)
		second := draw(tc.from, tc.to, tc.offset, light)
		if visible := !bytes.Equal(first, second); visible != tc.visible {
			t.Errorf("%s visible=%t", tc.name, visible)
		}
	}
}

func TestGraphButtonsReportTheMountedFrame(t *testing.T) {
	rt := New()
	v := historyview.Values{
		Scene: "page", Token: "first", Projection: "rows", SelectionToken: "base", TargetKey: "list", Lanes: 2,
		Query:  historyview.Field{Key: "query", Lifetime: "graph", Label: "query"},
		Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"},
	}
	rows := []historyview.Row{{Key: "target", OID: "commit-a", Hash: "a", CanFold: true}, {Key: "other", OID: "commit-b", Hash: "b"}}
	labels := map[string]string{"提交": "Commit", "点击折叠支线": "Fold"}
	frame := historyview.New(v, rows, historyview.Style{FontSize: 12}, nil, labels)
	var selections []historyview.Selection
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := rt.Render(c, frame, historycommand.Bind(func(s historyview.Selection) historycommand.SelectionResult {
			selections = append(selections, s)
			return historycommand.SelectionResult{Sequence: s.Sequence, Accepted: true}
		}, nil, nil))
		actions = append(actions, report.Actions...)
	}, 900, 400)
	tt.Frame()
	if err := tt.Click("Commit · b"); err != nil {
		t.Fatal(err)
	}
	if len(selections) == 0 {
		t.Fatal("missing selection")
	}
	if s := selections[len(selections)-1]; s.Cursor != "commit-b" || s.Base != "base" || s.Projection != "rows" {
		t.Fatal(s)
	}
	v.Token = "second"
	frame = frame.Reframe(v, historyview.Style{FontSize: 12}, nil, labels)
	tt.Frame()
	actions = nil
	if err := tt.Click("Fold · a"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != historyview.Fold || actions[0].Token != "second" || actions[0].Scene != "page" || actions[0].Target != "commit-a" || !actions[0].Enabled {
		t.Fatal("wrong fold report", actions)
	}
	v.Token, v.ComparisonView = "third", "comparison"
	frame = frame.Reframe(v, historyview.Style{FontSize: 12}, nil, labels)
	tt.Frame()
	actions = nil
	if err := tt.Click("Commit · a"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != historyview.Button || actions[0].Key != "history-submit" || actions[0].Token != "third" || actions[0].Scene != "page" || actions[0].Target != "commit-a" {
		t.Fatal("wrong comparison report", actions)
	}
}
