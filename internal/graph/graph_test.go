package graph

import (
	"testing"
	"xggit/internal/gitread"
)

func c(id string, p ...string) gitread.Commit { return gitread.Commit{OID: id, Parents: p} }
func TestPublishedLayoutSharesOnlyItsOwnVisibleRecords(t *testing.T) {
	cs := []gitread.Commit{c("m", "a", "b"), c("a", "r"), c("b", "r"), c("r")}
	normal := Build(cs, nil)
	folded := BuildPublished(cs, map[string]bool{"m": true})
	if len(folded.Rows) != 3 {
		t.Fatal("unexpected fold")
	}
	for i, j := range []int{0, 1, 3} {
		if folded.Rows[i].Commit != &cs[j] {
			t.Fatalf("row %d points at the wrong source commit", i)
		}
	}
	if normal.Rows[0].Commit == &cs[0] {
		t.Fatal("ordinary Build retained caller-owned records")
	}
}

func TestFoldAndSharedHistory(t *testing.T) {
	cs := []gitread.Commit{c("m", "a", "b"), c("a", "r"), c("b", "r"), c("r")}
	l := Build(cs, map[string]bool{"m": true})
	if len(l.Rows) != 3 || l.Rows[0].Hidden != 1 {
		t.Fatalf("fold %+v", l)
	}
	shared := append([]gitread.Commit{c("x", "b")}, cs...)
	if len(Foldable(shared, "m")) != 0 {
		t.Fatal("shared commit hidden")
	}
	if len(Foldable(cs[:3], "m")) != 1 {
		t.Fatal("common known boundary should be allowed")
	}
}
func TestUnknownAndOctopus(t *testing.T) {
	if len(Foldable([]gitread.Commit{c("m", "a", "b"), c("a", "r"), c("b", "missing")}, "m")) != 0 {
		t.Fatal("unknown boundary folded")
	}
	if len(Foldable([]gitread.Commit{c("m", "a", "b", "c")}, "m")) != 0 {
		t.Fatal("octopus folded")
	}
}
func TestLanes(t *testing.T) {
	l := Build([]gitread.Commit{c("m", "a", "b"), c("a", "r"), c("b", "r"), c("r")}, nil)
	if len(l.Rows) != 4 || l.Lanes != 2 {
		t.Fatalf("layout %+v", l)
	}
	for _, r := range l.Rows {
		for j := range r.EdgeCount() {
			e := r.Edge(j)
			if e.From < 0 || e.To < 0 || e.From >= l.Lanes || e.To >= l.Lanes {
				t.Fatal("bad edge")
			}
		}
	}
	b := Build([]gitread.Commit{c("x", "unloaded")}, nil)
	if !b.Rows[0].Boundary {
		t.Fatal("missing boundary")
	}
}

func TestNodesOccupyBothLanesAndColorsFollowPaths(t *testing.T) {
	l := Build([]gitread.Commit{c("m", "a", "b"), c("b", "d"), c("a", "r"), c("d", "r"), c("r")}, nil)
	lanes := map[int]int{}
	for _, row := range l.Rows {
		lanes[row.Lane]++
		if row.ColorKey == "" {
			t.Fatal("missing node color")
		}
	}
	if lanes[0] == 0 || lanes[1] == 0 {
		t.Fatalf("nodes missing from lane: %v", lanes)
	}
	// First-parent path carries its color through successive commit identities.
	if l.Rows[0].ColorKey != l.Rows[2].ColorKey {
		t.Fatal("first-parent color changed")
	}
	if l.Rows[1].ColorKey != l.Rows[3].ColorKey {
		t.Fatal("side-path color changed")
	}
	// Every entering/outgoing graph segment must stay inside the allocated lanes.
	for _, row := range l.Rows {
		for j := range row.EdgeCount() {
			edge := row.Edge(j)
			if edge.Key == "" || edge.From >= l.Lanes || edge.To >= l.Lanes {
				t.Fatal("invalid colored edge")
			}
		}
	}
}

func TestSavedFoldCannotHideNewSharedHistory(t *testing.T) {
	cs := []gitread.Commit{c("m", "a", "b"), c("b", "d"), c("d", "r"), c("a", "r"), c("r")}
	folds := map[string]bool{"m": true}
	folded := Build(cs, folds)
	if len(folded.Rows) != 3 || folded.Rows[0].Hidden != 2 {
		t.Fatal("expected two side commits folded")
	}
	shared := append([]gitread.Commit{c("x", "b")}, cs...)
	layout := Build(shared, folds)
	if len(layout.Rows) != len(shared) {
		t.Fatal("stale fold hid newly shared history")
	}
	for _, row := range layout.Rows {
		if row.Hidden != 0 {
			t.Fatal("shared merge marked folded")
		}
	}
	unfolded := Build(cs, nil)
	for i, row := range unfolded.Rows {
		if row.Commit.OID != cs[i].OID {
			t.Fatal("unfold changed commit order")
		}
	}
}
