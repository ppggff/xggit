package graph

import (
	"fmt"
	"slices"
	"testing"
	"xggit/internal/gitread"
)

func TestColorCopiesDetachReferencesAfterCommitRebinding(t *testing.T) {
	const lanes = 259
	for _, indexed := range []bool{true, false} {
		cs := make([]gitread.Commit, lanes*5)
		for i := range cs {
			cs[i].OID = fmt.Sprintf("%040x", i+1)
		}
		for i := range len(cs) - lanes {
			cs[i].Parents = []string{cs[i+lanes].OID}
		}
		l := buildLayout(cs, nil, indexed)
		before := make([]string, len(cs))
		original := make(map[*string]bool, len(cs))
		for i := range cs {
			before[i] = l.Rows[i].ColorKey()
			if before[i] != cs[i%lanes].OID {
				t.Fatal("unexpected first-parent color", i)
			}
			original[&cs[i].OID] = true
		}
		clone := l.CloneRows()
		records := slices.Clone(cs)
		for i := range clone.Rows {
			r := &clone.Rows[i]
			r.Commit = &records[i]
			if original[r.color] || r.paletteSlot != 0 {
				t.Fatal("detached copy retained a source pointer or palette slot", i)
			}
		}
		// Release the complete old record set. A stale color pointer would
		// still read the now-empty OID, even at a different row or lane.
		clear(cs)
		for i, key := range before {
			if clone.Rows[i].ColorKey() != key || clone.ColorSlot(i) != ColorIndex(key) {
				t.Fatal("copy followed old source", i)
			}
			for j := range clone.EdgeCount(i) {
				line, k := clone.EdgeWithTarget(i, j)
				if line.Key != before[k] {
					t.Fatal("lost detached edge color", i, j)
				}
			}
		}
		clone.Rows[lanes].SetColorKey("edited")
		if clone.Rows[lanes].ColorKey() != "edited" || clone.Rows[0].ColorKey() != before[0] || clone.Rows[2*lanes].ColorKey() != before[2*lanes] {
			t.Fatal("editing one key modified the whole line")
		}
	}
}

func TestColorCopyKeepsIndependentOverrides(t *testing.T) {
	var row Row
	if row.ColorKey() != "" {
		t.Fatal("uninitialized color")
	}
	row.SetColorKey("custom")
	copy := row
	copy.SetColorKey("different")
	if row.ColorKey() != "custom" || copy.ColorKey() != "different" {
		t.Fatal("row copy changed the original")
	}
}
