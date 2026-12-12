package historyview

import (
	"regexp"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
)

func TestVirtualCommitRowsDetachInputsAndMatchOffscreenRows(t *testing.T) {
	cs := []gitread.Commit{{OID: "child", Parents: []string{"parent"}, Author: "A", Time: 10, Message: "subject\nbody"}, {OID: "parent", Author: "B", Time: 9, Message: "second"}}
	layout := graph.Build(cs, nil)
	fold := map[string]bool{"child": true}
	doc := historyrow.Freeze(layout.Rows, nil, fold, nil, nil)
	badges := map[string][]Badge{"child": {{Label: "branch", Menu: []MenuItem{{Label: "open"}}}}}
	view := NewCommitRows(doc, CommitStyle{Short: 4, Projection: "v1", Now: time.Unix(60, 0), Palette: [5]ui.Color{{A: 255}}}, badges)
	cs[0].Parents[0] = "mut"
	layout.Rows[0] = graph.Build([]gitread.Commit{{OID: "new", Parents: []string{"mut"}}, {OID: "mut"}}, nil).Rows[0]
	fold["child"] = false
	badges["child"][0].Menu[0].Label = "mut"
	row := view.Row(0)
	if row.Subject != "subject body" || row.MessageTooltip != "subject\nbody" || row.Edges[0].Target != "parent" || !row.Folded || row.Badges[0].Menu[0].Label != "open" || view.Row(1).Subject != "second" {
		t.Fatal("virtual snapshot aliases mutable sources", row)
	}
	row.Edges[0].Target = "changed"
	row.Badges[0].Menu[0].Label = "changed"
	if fresh := view.Row(0); fresh.Edges[0].Target != "parent" || fresh.Badges[0].Menu[0].Label != "open" {
		t.Fatal("returned rows alias the snapshot")
	}
}

func TestCommitFocusDetachesFlagsAndKeepsPassingEdges(t *testing.T) {
	commits := []gitread.Commit{{OID: "a", Parents: []string{"base"}}, {OID: "b", Parents: []string{"base"}}, {OID: "other"}, {OID: "base"}}
	rows := graph.Build(commits, nil).Rows
	base := NewCommitRows(historyrow.Freeze(rows, nil, nil, nil, nil), CommitStyle{}, nil)
	flags := []uint8{0, 3, 0, 1}
	focused := base.WithCommitFocus(flags)
	clear(flags)
	if !focused.Row(1).Focused || focused.Row(0).Focused || base.Row(1).Focused {
		t.Fatal("cursor flags overlap input or base")
	}
	for i := range rows {
		view := focused.Row(i)
		for _, edge := range view.Edges {
			if edge.Target == "base" && edge.Focused != (i >= 1 && (i > 1 || edge.Start != 0)) {
				t.Fatalf("incorrect entering or passing edge at %d: %+v", i, edge)
			}
		}
	}
}

func TestCommitRowsDimSharedHistoryWithoutDimmingExclusiveConnections(t *testing.T) {
	commits := []gitread.Commit{{OID: "tip", Parents: []string{"shared"}}, {OID: "shared", Parents: []string{"root"}}, {OID: "root"}}
	rows := graph.Build(commits, nil).Rows
	shared := map[string]bool{"root": true, "shared": true}
	color := ui.Color{A: 255}
	view := NewCommitRows(historyrow.Freeze(rows, nil, nil, nil, nil), CommitStyle{Shared: shared, Palette: [5]ui.Color{color, color, color, color, color}}, nil)
	clear(shared)
	if view.Row(0).Dimmed || !view.Row(1).Dimmed || !view.Row(2).Dimmed {
		t.Fatal("shared styling did not remain local to the shared rows")
	}
	for i := range rows {
		for _, edge := range view.Row(i).Edges {
			if edge.Target == "root" && edge.Source == "shared" && edge.Color.A >= color.A || edge.Source == "tip" && edge.Color.A != color.A {
				t.Fatal("inconsistent dimming of graph connection", edge)
			}
		}
	}
}

func TestBodyExcerptUsesAppliedMatchAndLeavesTitleIntact(t *testing.T) {
	commits := []gitread.Commit{{OID: "a", Message: "First\n\n正文 xggitctl"}, {OID: "b", Message: "xggit\n\n正文 xggitctl"}}
	doc := historyrow.Freeze(graph.Build(commits, nil).Rows, nil, nil, regexp.MustCompile("xggit"), nil)
	model := NewCommitRows(doc, CommitStyle{}, nil)
	r := model.Row(0)
	if !r.BodyMatch || r.Subject != "First" || len(r.FindPreviewMatches) != 1 || model.Row(1).BodyMatch {
		t.Fatal(r)
	}
	span := r.FindPreviewMatches[0]
	if r.FindPreview[span.Start:span.End] != "xggit" {
		t.Fatal(r.FindPreview)
	}
}
