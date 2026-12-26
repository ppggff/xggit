package history

import (
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

func projection(s State) Projection {
	return Projection{State: s, Index: s.RowIndex(), Token: "rows", Instance: 4}
}

func TestChoiceValidatesVersionsAndArgumentsBeforeChangingSelection(t *testing.T) {
	p := projection(linear().Adding(mid).WithRow(1))
	token := p.State.SelectionToken(p.Instance)
	for _, a := range []SelectRequest{
		{}, {Mode: "all"}, {Mode: "toggle", Target: tip, ProjectionToken: p.Token}, {Mode: "toggle", Target: tip, ProjectionToken: p.Token, SelectionToken: "stale"},
		{Mode: "replace"}, {Mode: "replace", Commits: []string{tip, side}}, {Mode: "clear", Cursor: side}, {Mode: "clear", ProjectionToken: "old"},
		{Mode: "range", ProjectionToken: p.Token, First: mid, Last: base, Operation: "remove"},
		{Mode: "range", ProjectionToken: p.Token, SelectionToken: token, First: mid, Last: base, Operation: "bad"},
		{Mode: "range", ProjectionToken: p.Token, First: side, Last: base, Operation: "replace"},
		{Mode: "range", ProjectionToken: p.Token, First: mid, Last: side, Operation: "replace"},
		{Mode: "ranges", ProjectionToken: p.Token},
	} {
		if v, err := p.Choose(a, nil); err == nil || v != nil {
			t.Fatalf("accepted invalid request %+v", a)
		}
	}
	if _, err := p.Choose(SelectRequest{Mode: "clear"}, map[string]bool{"commits": true}); err == nil {
		t.Fatal("extra argument accepted")
	}
	if p.State.SelectionToken(p.Instance) != token || !p.State.Selected().Is([]string{mid}) || p.State.Cursor() != mid {
		t.Fatal("failed plan changed original")
	}
}
func TestChoicePublishesOnceInTraversalOrder(t *testing.T) {
	p := projection(linear().Adding(mid).WithRow(1))
	token := p.State.SelectionToken(p.Instance)
	for _, test := range []struct {
		a      SelectRequest
		ids    []string
		cursor string
	}{
		{SelectRequest{Mode: "replace", Commits: []string{base, tip, base}}, []string{tip, base}, tip},
		{SelectRequest{Mode: "replace", Commits: []string{mid}}, []string{mid}, mid},
		{SelectRequest{Mode: "all"}, []string{tip, mid, base}, tip},
		{SelectRequest{Mode: "clear"}, nil, ""},
		{SelectRequest{Mode: "toggle", Target: mid}, nil, ""},
		{SelectRequest{Mode: "toggle", Target: tip}, []string{tip, mid}, mid},
		{SelectRequest{Mode: "range", First: base, Last: mid, Operation: "replace", Cursor: base}, []string{mid, base}, base},
		{SelectRequest{Mode: "range", First: tip, Last: tip, Operation: "add"}, []string{tip, mid}, mid},
		{SelectRequest{Mode: "ranges", Ranges: []cmdexec.SelectionRange{{First: base, Last: tip, Operation: "replace"}, {First: mid, Last: mid, Operation: "remove"}}}, []string{tip, base}, tip},
		{SelectRequest{Mode: "ranges", Cursor: tip}, []string{mid}, tip},
	} {
		a := test.a
		a.ProjectionToken = p.Token
		a.SelectionToken = token
		v, err := p.Choose(a, nil)
		if err != nil {
			t.Fatal(a, err)
		}
		next := p.State.WithGraphX(27).WithChoice(v)
		effect := v.Effect(p.State)
		b, z := v.Targets()
		if !next.Selected().Is(test.ids) || !slices.Equal(projection(next).SelectedIDs(), test.ids) || next.Cursor() != test.cursor || v.Row() != next.Row() || next.GraphX() != 27 {
			t.Fatal("selection", test.a, next.Selected().Sorted(), next.Cursor())
		}
		if !p.State.Selected().Is([]string{mid}) || effect.Before.CursorOID != mid || effect.After.CursorOID != test.cursor || b.SelectionKey != token || z.SelectionKey != next.SelectionToken(4) || v.Unchanged() != p.State.Selected().Is(test.ids) || z.SelectionCount != len(test.ids) {
			t.Fatal("effect", a, effect)
		}
		if len(test.ids) > 2 {
			if z.ObjectIDs != nil || v.Commits() != nil {
				t.Fatal("unbounded facts")
			}
		} else {
			if !slices.Equal(z.ObjectIDs, test.ids) || len(v.Commits()) != len(test.ids) {
				t.Fatal("small set", a, z)
			}
			if len(test.ids) > 0 {
				z.ObjectIDs[0] = "changed"
				_, again := v.Targets()
				if again.ObjectIDs[0] != test.ids[0] || v.Commits()[0].OID != test.ids[0] {
					t.Fatal("shared receipt")
				}
			}
		}
	}
}
func mergeWindow() State {
	cs := []gitread.Commit{{OID: tip, Parents: []string{mid, side}}, {OID: side, Parents: []string{base}}, {OID: mid, Parents: []string{base}}, {OID: base}}
	return State{}.WithCommits(cs).Rebuilt(nil).WithCanFold(map[string]bool{tip: true, mid: false}).Adding(side).WithRow(1)
}
func TestFoldRemapsHiddenCursorWithoutLosingScrollOrSelection(t *testing.T) {
	s := mergeWindow()
	for _, bad := range []FoldRequest{{}, {Mode: "collapse", Target: side}, {Mode: "reveal"}, {Mode: "collapse-all", Target: tip}, {Mode: "expand", Target: tip, ProjectionToken: "old"}} {
		if _, err := s.PrepareFold(bad, "rows", false); err == nil {
			t.Fatal(bad)
		}
	}
	pos := stdwidgets.ListPosition{Row: 1, Offset: 3.5}
	apply := func(s State, a FoldRequest, change bool) State {
		t.Helper()
		v, err := s.PrepareFold(a, "rows", false)
		if err != nil {
			t.Fatal(err)
		}
		next, changed := s.ApplyFold(v, a, pos)
		if change != changed {
			t.Fatal(a, changed)
		}
		return next
	}
	folded := apply(s, FoldRequest{Mode: "collapse", Target: tip}, true)
	g := folded.GraphSummary()
	if s.Visible() != 4 || s.Folded(tip) || folded.Row() != -1 || folded.Cursor() != side || !folded.Selected().Has(side) || !folded.Folded(tip) || folded.Position().Offset != pos.Offset || folded.Position().Row != 0 || g.CollapsedCount != 1 || g.VisibleCount != 3 || g.HiddenCount != 1 || g.CursorVisible || g.Cursor != side {
		t.Fatal("bad fold", g, folded.Position())
	}
	apply(folded, FoldRequest{Mode: "collapse-all"}, false)
	if _, err := folded.PrepareFold(FoldRequest{Mode: "reveal"}, "rows", true); err == nil {
		t.Fatal("comparison reveal allowed")
	}
	if _, err := folded.Clearing().PrepareFold(FoldRequest{Mode: "reveal"}, "rows", false); err == nil {
		t.Fatal("unselected reveal allowed")
	}
	for _, a := range []FoldRequest{{Mode: "reveal"}, {Mode: "expand", Target: tip}, {Mode: "expand-all"}} {
		shown := apply(folded, a, true)
		if shown.GraphSummary() != s.GraphSummary() || shown.Row() != 1 || shown.HiddenCursor() != "" || shown.Folded(tip) {
			t.Fatal(a, shown.GraphSummary())
		}
	}
	if v, ok := folded.Revealed(side); !ok || v.Visible() != 4 || v.Row() != 1 || !v.Selected().Has(side) {
		t.Fatal("folded reveal")
	}
	if v, ok := folded.Revealed(mid); !ok || v.RowsKey() != folded.RowsKey() || v.Cursor() != mid {
		t.Fatal("visible reveal rebuilt graph")
	}
	if _, ok := s.Revealed("unknown"); ok {
		t.Fatal("unknown commit revealed")
	}
	if !slices.Equal(projection(folded).SelectedIDs(), []string{side}) {
		t.Fatal("hidden selection lost")
	}
}
