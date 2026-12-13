package versionfiles

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"xggit/internal/fuzzymatch"
)

func TestRankLongPathsMatchesAllTermsAndDetachesHighlights(t *testing.T) {
	prefix := strings.Repeat("项目/vendor/", 50)
	source := []Candidate{
		{ID: "b", Title: prefix + "aBC_文件.go"},
		{ID: "a", Title: prefix + "abc_文件.go"},
		{ID: "d", Title: prefix + "abc.go"},
		{ID: "c", Title: "文件.go"},
	}
	before := slices.Clone(source)
	rows, total := Rank(source, "文 Abc ab")
	if total != 2 || len(rows) != 2 || cap(rows) != 2 || rows[0].Item.ID != "a" || rows[1].Item.ID != "b" {
		t.Fatal("wrong sparse ranking", total, len(rows))
	}
	start := len([]rune(prefix))
	want := []int{start, start + 1, start + 2, start + 4}
	for i := range rows {
		if !slices.Equal(rows[i].Highlight, want) {
			t.Fatal("highlight was not in rune coordinates", i, rows[i].Highlight)
		}
	}
	rows[0].Highlight[0] = -1
	rows[0].Item.Title = "changed"
	if !slices.Equal(rows[1].Highlight, want) || !slices.Equal(before, source) {
		t.Fatal("rank rows alias each other or source")
	}
	empty, n := Rank(source, "missing term")
	if empty == nil || n != 0 || cap(empty) != 0 {
		t.Fatal("empty result held slots")
	}
}

func TestRankKeepsScoringAfterFillingWindow(t *testing.T) {
	var source []Candidate
	for i := range 120 {
		source = append(source, Candidate{ID: fmt.Sprint(i), Title: "deep/sub/path/İtem/data.go"})
	}
	source = append(source, Candidate{ID: "best", Title: "item.go"})
	rows, n := Rank(source, " iTem   .go ")
	if n != len(source) || len(rows) != 50 || rows[0].Item.ID != "best" {
		t.Fatal(n, len(rows))
	}
	a, _ := fuzzymatch.Score("item.go", "item")
	b, _ := fuzzymatch.Score("item.go", ".go")
	if rows[0].Score != (a+b+20000)*100 {
		t.Fatal("wrong multiword score", rows[0].Score)
	}
}

func BenchmarkPickerLongPaths(b *testing.B) {
	entries := make([]Entry, 8_000)
	for i := range entries {
		entries[i].Path = fmt.Sprintf("%ssource/%05d/schema_文件.sql", strings.Repeat("support/vendor/", 16), i)
	}
	snap, err := Build(entries, Identity{}, "revision")
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name, query string
		count       int
	}{
		{"common", "schema", len(entries)}, {"multiple", "schema source 文件", len(entries)}, {"absent", "absent-path", 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				got, total := Rank(snap.Candidates, tc.query)
				if total != tc.count || len(got) != min(total, 50) {
					b.Fatal(total, len(got))
				}
			}
		})
	}
}
