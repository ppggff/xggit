package gitread

import (
	"context"
	"reflect"
	"testing"
)

func TestGrepRangesUseGitByteColumns(t *testing.T) {
	dir, g := fixture(t)
	path := "空 格\tfile.txt"
	write(t, dir, path, "before\n图 a 图 A\na.b axb\nafter\n")
	g("add", ".")
	g("commit", "-m", "ranges")
	r, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		text   string
		regex  bool
		line   int
		ranges []MatchRange
	}{
		{"图", false, 2, []MatchRange{{0, 3}, {6, 9}}},
		{"a", false, 2, []MatchRange{{4, 5}}},
		{"^图|A$", true, 2, []MatchRange{{0, 3}, {10, 11}}},
		{"a.b", false, 3, []MatchRange{{0, 3}}},
		{"a.b", true, 3, []MatchRange{{0, 3}, {4, 7}}},
	}
	for _, tc := range cases {
		hits, err := r.Grep(context.Background(), r.Head, tc.text, SearchOptions{Regexp: tc.regex, WithRanges: true})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, hit := range hits {
			if hit.Line == tc.line {
				found = true
				if hit.Path != path || !reflect.DeepEqual(hit.Ranges, tc.ranges) {
					t.Fatalf("%q: %+v want %+v", tc.text, hit, tc.ranges)
				}
			}
		}
		if !found {
			t.Fatalf("missing line: %q %+v", tc.text, hits)
		}
	}
	hits, err := r.Grep(context.Background(), "WORKTREE", "图", SearchOptions{WithRanges: true})
	if err != nil || len(hits) != 1 || len(hits[0].Ranges) != 2 {
		t.Fatal(hits, err)
	}
	hits, err = r.Grep(context.Background(), r.Head, "^", SearchOptions{Regexp: true, WithRanges: true})
	if err != nil || len(hits) != 4 {
		t.Fatal(hits, err)
	}
	for _, hit := range hits {
		if len(hit.Ranges) != 0 {
			t.Fatal("zero-width fragment", hit)
		}
	}
}
