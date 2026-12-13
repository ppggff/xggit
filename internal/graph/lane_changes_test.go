package graph

import (
	"fmt"
	"reflect"
	"testing"

	"xggit/internal/gitread"
)

func TestCheckpointChangesMatchExpandedLanes(t *testing.T) {
	for _, width := range []int{31, 32, 33, 65, 127, 128, 141} {
		// The second row inserts a whole frontier in front of the first
		// one's surviving lanes. Higher lanes share mask slots with lower
		// lanes, and removals shift them back across the same checkpoints.
		cs := make([]gitread.Commit, 2*width+12)
		for i := range cs {
			cs[i].OID = fmt.Sprint(i)
		}
		for i := 1; i <= width; i++ {
			cs[0].Parents = append(cs[0].Parents, cs[i].OID)
			cs[1].Parents = append(cs[1].Parents, cs[width+i].OID)
		}
		// One insertion can also be accompanied by a link to an existing lane.
		cs[2].Parents = []string{cs[width+1].OID, cs[2*width+1].OID}
		cs[3].Parents = []string{cs[width+2].OID}
		cs[4].Parents = []string{cs[2*width+2].OID}
		l := BuildIndexed(cs, nil)
		if l.shift(1) != width-1 {
			t.Fatal("lost exact width", width, l.shift(1))
		}
		want := referenceLayout(cs, nil)
		if got := expandedLayout(l); !reflect.DeepEqual(got, want) {
			for i := range want.Rows {
				if !reflect.DeepEqual(got.Rows[i], want.Rows[i]) {
					t.Fatalf("different edges for width %d at row %d", width, i)
				}
			}
			t.Fatal("different lane count", width, got.Lanes, want.Lanes)
		}
		// Child links are grouped by source, even for rows with no parent.
		ancestry := l.OrderedLineage(cs)
		if ancestry == nil || ancestry.Related(-1) != nil || ancestry.Related(len(cs)) != nil {
			t.Fatal("invalid ancestry window", width)
		}
		flags := ancestry.Related(1)
		if flags[0] != 2 || flags[1] != 3 || flags[2] != 0 || flags[width+1] != 1 || flags[2*width] != 1 {
			t.Fatal("wrong ancestry at merge", width, flags)
		}
		tip := len(cs) - 1
		if isolated := ancestry.Related(tip); isolated[tip] != 3 || isolated[0] != 0 {
			t.Fatal("unrelated tip gained ancestors")
		}
	}
}
