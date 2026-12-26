package listfind

import "testing"

func TestOffsetWrapsAndSearchesByIdentity(t *testing.T) {
	rows := []Hit{{"one", 4}, {"two", 7}, {"three", 20}}
	if v := Step(nil, "", "next"); v.ID != "" || v.Row != -1 {
		t.Fatal(v)
	}
	for _, tc := range []struct {
		current           string
		index, prev, next int
	}{{"", 0, 2, 0}, {"gone", 0, 2, 0}, {"one", 1, 2, 1}, {"two", 2, 0, 2}, {"three", 3, 1, 0}} {
		if i, n := Count(rows, tc.current); i != tc.index || n != 3 {
			t.Fatal(tc, i, n)
		}
		if u, v := Step(rows, tc.current, "previous"), Step(rows, tc.current, "next"); u != rows[tc.prev] || v != rows[tc.next] {
			t.Fatal(tc, u, v)
		}
	}
}
