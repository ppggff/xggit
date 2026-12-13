package graph

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"xggit/internal/gitread"
)

func BenchmarkOrderedHierarchy(b *testing.B) {
	cs := make([]gitread.Commit, 78_228)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i)
	}
	for i := range len(cs) - 1 {
		cs[i].Parents = []string{cs[i+1].OID}
		if i%67 == 0 && i+19 < len(cs) {
			cs[i].Parents = append(cs[i].Parents, cs[i+19].OID)
		}
	}
	l := BuildPublished(cs, nil)
	g := l.OrderedLineage(cs)
	if g == nil {
		b.Fatal("ordered history required")
	}
	b.ReportAllocs()
	for b.Loop() {
		flags := g.Related(len(cs) / 2)
		if flags[0] != 2 || flags[len(cs)-1] != 1 {
			b.Fatal("connections lost")
		}
	}
}

func BenchmarkScrollGraph(b *testing.B) {
	for _, lanes := range []int{1, 24, 120} {
		cs := make([]gitread.Commit, 16384)
		for i := range cs {
			cs[i].OID = fmt.Sprintf("%040x", i)
		}
		for i := 0; i < len(cs)-lanes; i++ {
			cs[i].Parents = []string{cs[i+lanes].OID}
		}
		g := BuildPublished(cs, nil)
		b.Run(fmt.Sprintf("lanes=%d", lanes), func(b *testing.B) {
			b.ReportAllocs()
			first := len(cs) / 2
			sum := 0
			for b.Loop() {
				for i := first; i < first+50; i++ {
					for j := range g.EdgeCount(i) {
						e := g.Edge(i, j)
						sum += e.To + e.From + len(e.Target)
					}
				}
			}
			if sum == 0 {
				b.Fatal("empty graph")
			}
		})
	}
}

func TestLayoutRepeatedIDsAndLateParents(t *testing.T) {
	// Two occurrences use the last row for lookup. Exercise positions
	// across checkpoints and parents already visible in other lanes.
	random := rand.New(rand.NewSource(419))
	for sample := range 120 {
		count := checkpointRows*2 + random.Intn(checkpointRows)
		// Build a DAG, then sample the commits out of order with replacement.
		source := make([]gitread.Commit, count*3/4)
		for i := range source {
			source[i].OID = fmt.Sprint(i)
			for range random.Intn(4) {
				parent := i + 1 + random.Intn(count-i)
				source[i].Parents = append(source[i].Parents, fmt.Sprint(parent))
			}
		}
		cs := make([]gitread.Commit, count)
		for i := range cs {
			cs[i] = source[random.Intn(len(source))]
		}
		g := BuildPublished(cs, nil)
		want := referenceLayout(cs, nil)
		if g.Lanes != want.Lanes {
			t.Fatalf("layout %d lanes %d want %d", sample, g.Lanes, want.Lanes)
		}
		for i, r := range g.Rows {
			row := want.Rows[i]
			if row.ColorKey != r.ColorKey() || row.Boundary != r.Boundary || row.Lane != r.Lane || len(row.edges) != g.EdgeCount(i) {
				t.Fatalf("layout %d row %d changed", sample, i)
			}
			for j, e := range row.edges {
				if got := g.Edge(i, j); got != e {
					t.Fatalf("layout %d row %d edge %d got %+v want %+v", sample, i, j, got, e)
				}
			}
		}
	}
}

func BenchmarkWideHistoryLayout(b *testing.B) {
	const lanes = 24
	cs := make([]gitread.Commit, 16384)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i+1)
		if i+lanes < len(cs) {
			cs[i].Parents = []string{fmt.Sprintf("%040x", i+lanes+1)}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		layout := BuildPublished(cs, nil)
		if layout.Lanes != lanes || len(layout.Rows) != len(cs) {
			b.Fatal("unexpected layout")
		}
	}
}

// Many short-lived tips can remain visible next to a long first-parent run.
func BenchmarkLongParallelHistoryLayout(b *testing.B) {
	const lanes = 48
	cs := make([]gitread.Commit, 16384)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i+1)
		parent := i + 1
		if i < lanes-1 {
			parent = len(cs) - 1 - i
		}
		if parent < len(cs) {
			cs[i].Parents = []string{fmt.Sprintf("%040x", parent+1)}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		layout := BuildPublished(cs, nil)
		if layout.Lanes < lanes-1 || len(layout.Rows) != len(cs) {
			b.Fatal("unexpected layout")
		}
	}
}

func TestWideNestedLayoutsMatchReference(t *testing.T) {
	random := rand.New(rand.NewSource(731))
	for sample := 0; sample < 80; sample++ {
		var cs []gitread.Commit
		for i := 0; i < 180; i++ {
			co := c(fmt.Sprint(i))
			if i < 179 {
				used := map[string]bool{}
				for j := 0; j < 1+random.Intn(4); j++ {
					id := fmt.Sprint(i + 1 + random.Intn(180-i))
					if !used[id] {
						co.Parents = append(co.Parents, id)
						used[id] = true
					}
				}
			}
			cs = append(cs, co)
		}
		for _, end := range []int{70, len(cs)} {
			window := cs[:end]
			folds := map[string]bool{}
			for _, co := range window {
				if random.Intn(3) == 0 {
					folds[co.OID] = true
				}
			}
			for _, choice := range []map[string]bool{nil, folds} {
				got, want := expandedLayout(BuildPublished(window, choice)), referenceLayout(window, choice)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("geometry changed sample=%d end=%d folded=%v", sample, end, len(choice) > 0)
				}
			}
		}
	}
}

func TestPassingLanesSurviveChangesOnSameLane(t *testing.T) {
	cs := []gitread.Commit{
		c("left", "base"), c("tip", "a"), c("right", "end"),
		c("a", "b"), c("b", "c"), c("c", "d", "end"), c("d", "base"),
		c("base", "end"), c("end"),
	}
	layout := Build(cs, nil)
	// Rows a, b and c have the same neighbors, with fresh incoming and
	// outgoing identities at the middle lane. c also joins the right lane.
	if layout.Edge(3, 1).Source != "tip" || layout.Edge(4, 1).Source != "a" || layout.Edge(5, 1).Source != "b" {
		t.Fatal("shared slots retained a previous node's incoming edge")
	}
	if !reflect.DeepEqual(expandedLayout(layout), referenceLayout(cs, nil)) {
		t.Fatal("changes to the active lane affected other paths")
	}
}

func TestCheckpointRandomAccessPreservesPassedAndJoiningPaths(t *testing.T) {
	// The two outer paths span several checkpoints. At the boundary the
	// middle lane both introduces a new parent and joins an existing one.
	cs := []gitread.Commit{c("left", "base"), c("middle", "0"), c("right", "end")}
	first := len(cs)
	for i := range checkpointRows * 4 {
		parents := []string{fmt.Sprint(i + 1)}
		if (i+first)%checkpointRows == 0 {
			parents = []string{"base", fmt.Sprint(i + 1), "end"}
		}
		cs = append(cs, c(fmt.Sprint(i), parents...))
	}
	cs = append(cs, c(fmt.Sprint(checkpointRows*4), "base"), c("base", "end"), c("end"))
	layout := BuildPublished(cs, nil)
	want := referenceLayout(cs, nil)
	total := 0
	for i := len(cs) - 1; i >= 0; i-- {
		edges := want.Rows[i].edges
		if len(edges) != layout.EdgeCount(i) {
			t.Fatalf("row %d edge count", i)
		}
		total += len(edges)
		for j := len(edges) - 1; j >= 0; j-- {
			if got := layout.Edge(i, j); got != edges[j] {
				t.Fatalf("row %d edge %d: %+v, want %+v", i, j, got, edges[j])
			}
			target, ok := layout.OutgoingTarget(i, j)
			if ok != (edges[j].Start != 0) || ok && target != edges[j].Target {
				t.Fatalf("wrong parent at row %d edge %d", i, j)
			}
		}
	}
	if len(layout.checkpoints) != (len(cs)+checkpointRows-1)/checkpointRows || layout.EdgeCapacity() != total {
		t.Fatal("unexpected checkpoint count or cache charge")
	}
}

func TestCheckpointShuffledHistoryAndShallowBoundaries(t *testing.T) {
	random := rand.New(rand.NewSource(7582))
	for sample := range 250 {
		n := 1 + random.Intn(168)
		rows := make([]gitread.Commit, n)
		for i := range rows {
			rows[i].OID = fmt.Sprint(i)
			count := random.Intn(11)
			if count > 6 {
				count = 1
			}
			for range count {
				// Include duplicate parents and parents outside the window.
				id := i + 1 + random.Intn(n-i)
				rows[i].Parents = append(rows[i].Parents, fmt.Sprint(id))
			}
			rows[i].Shallow = random.Intn(9) == 0
		}
		if sample%2 == 1 {
			random.Shuffle(n, func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
		}
		layout, want := BuildPublished(rows, nil), referenceLayout(rows, nil)
		for _, i := range random.Perm(n) {
			if layout.Rows[i].Boundary != want.Rows[i].Boundary || layout.EdgeCount(i) != len(want.Rows[i].edges) {
				t.Fatalf("sample %d row %d: changed boundary or edge count", sample, i)
			}
			for j, edge := range want.Rows[i].edges {
				if layout.Edge(i, j) != edge {
					t.Fatalf("sample %d row %d edge %d: geometry changed", sample, i, j)
				}
			}
		}
	}
}

func TestOctopusCrossesPathBlock(t *testing.T) {
	ids := make([]string, 300)
	for i := range ids {
		ids[i] = fmt.Sprint(i)
	}
	cs := []gitread.Commit{c("tip", "merge"), c("merge", ids...)}
	for _, id := range ids {
		cs = append(cs, c(id, "base"))
	}
	cs = append(cs, c("base"))
	got := Build(cs, nil)
	if !reflect.DeepEqual(expandedLayout(got), referenceLayout(cs, nil)) {
		t.Fatal("octopus exceeded path block or overwrote another row")
	}
}

func TestNestedFoldAndPaginationBoundary(t *testing.T) {
	cs := []gitread.Commit{c("outer", "main", "inner"), c("inner", "side-main", "side-tip"), c("side-tip", "base"), c("side-main", "base"), c("main", "base"), c("base")}
	if got := Foldable(cs[:3], "outer"); len(got) != 0 {
		t.Fatal("unknown side ancestors folded", got)
	}
	if got := Foldable(cs, "outer"); len(got) != 3 {
		t.Fatal("closed nested side not foldable", got)
	}
	both := Build(cs, map[string]bool{"outer": true, "inner": true})
	if len(both.Rows) != 3 || both.HiddenCount(0) != 3 {
		t.Fatal("nested folds double-counted hidden commits", both)
	}
	inner := Build(cs, map[string]bool{"inner": true})
	if len(inner.Rows) != 5 || inner.HiddenCount(1) != 1 {
		t.Fatal("inner fold did not preserve outer branch", inner)
	}
	// A second visible tip reuses the inner side; neither enclosing fold may hide it.
	shared := append([]gitread.Commit{c("other-tip", "side-tip")}, cs...)
	for _, id := range []string{"outer", "inner"} {
		if len(Foldable(shared, id)) != 0 {
			t.Fatal("shared nested history folded", id)
		}
	}
	// Appending pages changes the boundary from unknown to closed without changing order.
	expanded := Build(cs, nil)
	for i, row := range expanded.Rows {
		if row.Commit.OID != cs[i].OID {
			t.Fatal("order changed")
		}
	}
}
