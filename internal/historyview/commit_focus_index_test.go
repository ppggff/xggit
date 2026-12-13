package historyview

import (
	"fmt"
	"slices"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
)

func TestCommitFocusFallbackAndExplicitOverrides(t *testing.T) {
	for _, children := range []int{3, 140} {
		cs := make([]gitread.Commit, 300)
		flags := make([]uint8, len(cs))
		focus := make([]GraphFocus, len(cs))
		for i := range cs {
			cs[i].OID = fmt.Sprint(i)
			if i < children {
				cs[i].Parents = []string{"299"}
			}
			if i == 1 || i == 299 {
				flags[i] = 1
			}
			focus[i] = GraphFocus{Active: true, Node: flags[i] != 0, Ancestor: flags[i] == 1}
		}
		l := graph.BuildPublished(cs, nil)
		doc := historyrow.FromPublished(l, graph.IndexRows(l.Rows), nil, nil, nil, nil)
		base := NewCommitRows(doc, CommitStyle{}, nil)
		got := base.WithCommitFocus(flags)
		if (got.firstFocusedChild == nil) != l.HasChildIndex() || got.firstRelatedChild(299) != 2 {
			t.Fatal("wrong focus path", children)
		}
		want := base.WithGraphFocus(focus)
		for i := range cs {
			if !slices.Equal(want.Row(i).Edges, got.Row(i).Edges) {
				t.Fatal("changed incoming or outgoing connection", children, i)
			}
		}
		focus[0].Edges = []bool{true}
		override := got.WithGraphFocus(focus)
		focus[0].Edges[0] = false
		if !override.Row(0).Edges[0].Focused || got.Row(0).Edges[0].Focused || override.WithCommitFocus(flags).Row(0).Edges[0].Focused {
			t.Fatal("explicit edge override leaked or was lost")
		}
		clear(flags)
		if got.firstRelatedChild(299) != 2 || got.WithCommitFocus(nil).Row(1).FocusActive {
			t.Fatal("borrowed flags or stale highlight")
		}
	}
}
