package historyui

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func TestCompactHistoryHeaderAndOverlayKeepReading(t *testing.T) {
	r := New()
	v := historyview.Values{Scene: "test", TargetKey: "table", Lanes: 100, Query: historyview.Field{Key: "query", Lifetime: "test", Label: "query"}, Search: historyview.Control{Key: "search"}, Records: historyview.Control{Key: "records"}, Filters: historyview.Control{Key: "filters"}, Reading: historyview.Reading{Position: stdwidgets.ListPosition{Row: 2, Offset: 3}, Columns: historyview.ColumnLayout{Widths: []historyview.ColumnWidth{{ID: "graph", Width: 90}}}}}
	rows := make([]historyview.Row, 100)
	for i := range rows {
		rows[i] = historyview.Row{OID: string(rune(1000 + i)), Key: string(rune(1000 + i)), Subject: "commit", Lane: 0}
	}
	snap := historyview.New(v, rows, historyview.Style{}, nil, map[string]string{"历史列表": "history", "分支图横向滚动": "graph"})
	tt := ui.NewTester(func(c *ui.Context) { r.Render(c, snap, historycommand.Bind(nil, nil, nil)) }, 1000, 600)
	tt.Frame()
	tt.Frame()
	p := r.panes["test"]
	before := p.reading()
	if before.Position.Row != 2 || before.Position.Offset != 3 {
		t.Fatal("compact header lost restored anchor", before.Position)
	}
	list, _ := tt.Find("history")
	scroll, _ := tt.Find("graph")
	if list.Y+list.H < 599 || scroll.Y < list.Y || scroll.Y+scroll.H > list.Y+list.H {
		t.Fatal("overlay takes footer space", list, scroll)
	}
	p.showColumns = true
	tt.Frame()
	tt.Frame()
	shown := p.reading()
	if shown.Position != before.Position || !sameColumnLayout(shown.Columns, before.Columns) {
		t.Fatal("showing column editor changed state", shown, before)
	}
	p.showColumns = false
	tt.Frame()
	tt.Frame()
	after := p.reading()
	if after.Position != before.Position || !sameColumnLayout(after.Columns, before.Columns) {
		t.Fatal("hiding column editor changed state", after, before)
	}
	thumb, _ := tt.Find("graph")
	x, y := thumb.X+thumb.W/2, thumb.Y+thumb.H/2
	tt.Press(x, y)
	tt.Move(x+5, y)
	tt.Frame()
	first := p.graphScroll.X
	tt.Move(x+10, y)
	tt.Frame()
	second := p.graphScroll.X
	tt.Frame()
	tt.Frame()
	if first <= 0 || second <= first || p.graphScroll.X != second {
		t.Fatal("drag not cumulative/stable", first, second, p.graphScroll.X)
	}
	tt.Release(x+10, y)
	// A wheel above the tiny visible thumb must still scroll the list.
	pos := stdwidgets.SnapshotPosition(&p.list)
	tt.Scroll(70, 570, 0, 60)
	tt.Frame()
	if stdwidgets.SnapshotPosition(&p.list) == pos {
		t.Fatal("graph overlay blocked vertical wheel")
	}
}

func TestGraphLaneSpacingMovesNodesAndClampsHorizontalScroll(t *testing.T) {
	r := New()
	v := historyview.Values{Scene: "test", TargetKey: "table", Lanes: 7,
		Query:   historyview.Field{Key: "query", Lifetime: "test", Label: "query"},
		Search:  historyview.Control{Key: "search"},
		Records: historyview.Control{Key: "records"},
		Filters: historyview.Control{Key: "filters"},
		Reading: historyview.Reading{Columns: historyview.ColumnLayout{Widths: []historyview.ColumnWidth{{ID: "graph", Width: 150}}}}}
	rows := []historyview.Row{{OID: "a", Key: "a", Hash: "a", Lane: 0}, {OID: "b", Key: "b", Hash: "b", Lane: 2}}
	snap := historyview.New(v, rows, historyview.Style{}, nil, map[string]string{"提交": "Commit"})
	tt := ui.NewTester(func(c *ui.Context) { r.Render(c, snap, historycommand.Bind(nil, nil, nil)) }, 1000, 500)
	tt.Frame()
	nodeDistance := func() float32 {
		t.Helper()
		a, aOK := tt.Find("Commit · a")
		b, bOK := tt.Find("Commit · b")
		if !aOK || !bOK {
			t.Fatal("branch nodes are unavailable", a, b)
		}
		return b.X - a.X
	}
	if got := nodeDistance(); got != 48 {
		t.Fatal("default graph node positions changed", got)
	}
	v.GraphLaneSpacing = 40
	snap = snap.Reframe(v, historyview.Style{}, nil, map[string]string{"提交": "Commit"})
	tt.Frame()
	tt.Frame()
	if got := nodeDistance(); got != 80 {
		t.Fatal("branch hit targets did not follow the new spacing", got)
	}
	p := r.panes[v.Scene]
	p.graphScroll.X = 100
	v.GraphLaneSpacing = 16
	snap = snap.Reframe(v, historyview.Style{}, nil, map[string]string{"提交": "Commit"})
	tt.Frame()
	tt.Frame()
	if p.graphScroll.X != 0 || nodeDistance() != 32 {
		t.Fatal("narrower graph retained stale horizontal bounds", p.graphScroll.X)
	}
}
