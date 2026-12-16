package historyview

import (
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
)

func TestVirtualCommitRowsDetachInputsAndMatchOffscreenRows(t *testing.T) {
	cs := []gitread.Commit{{OID: "child", Parents: []string{"parent"}, Author: "A", Time: 10, Message: "subject\nbody"}, {OID: "parent", Author: "B", Time: 9, Message: "second"}}
	layout := graph.BuildPublished(cs, nil)
	fold := map[string]bool{"child": true}
	doc := historyrow.Freeze(layout, nil, fold, nil, nil)
	badges := map[string][]Badge{"child": {{Label: "branch", Menu: []MenuItem{{Label: "open"}}}}}
	view := NewCommitRows(doc, CommitStyle{Short: 4, Projection: "v1", Now: time.Unix(60, 0), Palette: [5]ui.Color{{A: 255}}}, badges)
	cs[0].Parents[0] = "mut"
	cs[0].Message = "replaced"
	if doc.Commit(0).Parents[0] != "parent" {
		t.Fatal("frozen document retained a mutable parent list")
	}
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
	layout := graph.Build(commits, nil)
	base := NewCommitRows(historyrow.Freeze(layout, nil, nil, nil, nil), CommitStyle{}, nil)
	flags := []uint8{0, 3, 0, 1}
	focused := base.WithCommitFocus(flags)
	clear(flags)
	if !focused.Row(1).Focused || focused.Row(0).Focused || base.Row(1).Focused {
		t.Fatal("cursor flags overlap input or base")
	}
	for i := range layout.Rows {
		view := focused.Row(i)
		for _, edge := range view.Edges {
			if edge.Target == "base" && edge.Focused != (i >= 1 && (i > 1 || edge.Start != 0)) {
				t.Fatalf("incorrect entering or passing edge at %d: %+v", i, edge)
			}
		}
	}
}

func (s Snapshot) firstRelatedChild(parent int) int {
	if s.firstFocusedChild != nil {
		return s.firstFocusedChild[parent]
	}
	return s.doc.FirstRelatedChild(parent, s.commitFocus)
}

func TestVisibleParentLinksMatchRawFocus(t *testing.T) {
	// The raw snapshot resolves targets by OID. The virtual snapshot must
	// produce the same first highlighted child and the same passing edges.
	rng := rand.New(rand.NewSource(717))
	for sample := range 36 {
		cs := make([]gitread.Commit, 40)
		folds := map[string]bool{}
		for i := range cs {
			cs[i].OID = fmt.Sprint(i)
			cs[i].Shallow = rng.Intn(8) == 0
			for range rng.Intn(4) {
				cs[i].Parents = append(cs[i].Parents, fmt.Sprint(i+1+rng.Intn(len(cs)-i)))
			}
			if len(cs[i].Parents) == 2 {
				folds[cs[i].OID] = true
			}
		}
		if sample%2 == 1 {
			rng.Shuffle(len(cs), func(i, j int) { cs[i], cs[j] = cs[j], cs[i] })
		}
		layout := graph.BuildPublished(cs, folds)
		doc := historyrow.FromPublished(layout, graph.IndexRows(layout.Rows), nil, nil, nil, nil)
		virtual := NewCommitRows(doc, CommitStyle{}, nil)
		rows := make([]Row, virtual.Count())
		for i := range rows {
			rows[i] = virtual.Row(i)
		}
		raw := New(Values{}, rows, Style{}, nil, nil)
		if virtual.parentLinks != nil {
			t.Fatal("virtual history duplicated layout links")
		}
		for _, n := range []int{0, len(rows) / 2, len(rows)} {
			flags := make([]uint8, n)
			focus := make([]GraphFocus, n)
			for i := range flags {
				flags[i] = uint8(rng.Intn(4))
				focus[i] = GraphFocus{Active: true, Node: flags[i] != 0, Ancestor: flags[i]&1 != 0, Badges: flags[i]&2 != 0}
			}
			want, got := raw.WithGraphFocus(focus), virtual.WithCommitFocus(flags)
			if !slices.Equal(want.firstFocusedChild, virtual.WithGraphFocus(focus).firstFocusedChild) {
				t.Fatalf("sample %d, focus length %d: first child changed", sample, n)
			}
			for i := range rows {
				if i < n && want.firstFocusedChild[i] != got.firstRelatedChild(i) {
					t.Fatalf("sample %d row %d: first highlighted child changed", sample, i)
				}
				a, b := want.Row(i), got.Row(i)
				if a.Focused != b.Focused || !slices.Equal(a.Edges, b.Edges) {
					t.Fatalf("sample %d row %d, focus length %d: changed highlights", sample, i, n)
				}
			}
		}
	}
}

func BenchmarkCommitFocusRemount(b *testing.B) {
	cs := make([]gitread.Commit, 55512)
	flags := make([]uint8, len(cs))
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i)
		if i > 0 {
			cs[i-1].Parents = []string{cs[i].OID}
		}
		flags[i] = 1
	}
	layout := graph.BuildPublished(cs, nil)
	doc := historyrow.FromPublished(layout, graph.IndexRows(layout.Rows), nil, nil, nil, nil)
	b.ReportAllocs()
	for b.Loop() {
		rows := NewCommitRows(doc, CommitStyle{}, nil).WithCommitFocus(flags)
		if rows.firstRelatedChild(len(cs)-1) != len(cs)-1 {
			b.Fatal("missing last link")
		}
	}
}

func TestCommitRowsDimSharedHistoryWithoutDimmingExclusiveConnections(t *testing.T) {
	commits := []gitread.Commit{{OID: "tip", Parents: []string{"shared"}}, {OID: "shared", Parents: []string{"root"}}, {OID: "root"}}
	layout := graph.Build(commits, nil)
	shared := map[string]bool{"root": true, "shared": true}
	color := ui.Color{A: 255}
	view := NewCommitRows(historyrow.Freeze(layout, nil, nil, nil, nil), CommitStyle{Shared: shared, Palette: [5]ui.Color{color, color, color, color, color}}, nil)
	clear(shared)
	if view.Row(0).Dimmed || !view.Row(1).Dimmed || !view.Row(2).Dimmed {
		t.Fatal("shared styling did not remain local to the shared rows")
	}
	for i := range layout.Rows {
		for _, edge := range view.Row(i).Edges {
			if edge.Target == "root" && edge.Source == "shared" && edge.Color.A >= color.A || edge.Source == "tip" && edge.Color.A != color.A {
				t.Fatal("inconsistent dimming of graph connection", edge)
			}
		}
	}
}

func TestBodyExcerptUsesAppliedMatchAndLeavesTitleIntact(t *testing.T) {
	commits := []gitread.Commit{{OID: "a", Message: "First\n\n正文 xggitctl"}, {OID: "b", Message: "xggit\n\n正文 xggitctl"}}
	doc := historyrow.Freeze(graph.Build(commits, nil), nil, nil, regexp.MustCompile("xggit"), nil)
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

func TestEndpointPlaceholderHasNoSyntheticDate(t *testing.T) {
	commits := []gitread.Commit{{OID: "missing"}, {OID: "epoch", Author: "A", Message: "at epoch"}}
	doc := historyrow.Freeze(graph.Build(commits, nil), nil, nil, nil, nil)
	rows := NewCommitRows(doc, CommitStyle{Short: 4}, nil)
	if rows.Row(0).Date != "" || rows.Row(0).DateTooltip != "" || rows.Row(1).Date == "" {
		t.Fatal("only the placeholder should hide its date")
	}
}
