package versions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"xggit/internal/fuzzymatch"
	"xggit/internal/gitread"
	"xggit/internal/repopath"
)

func TestRankLongPathsMatchesAllTermsAndDetachesHighlights(t *testing.T) {
	prefix := strings.Repeat("项目/vendor/", 50)
	source := []candidate{
		{id: "b", title: prefix + "aBC_文件.go"},
		{id: "a", title: prefix + "abc_文件.go"},
		{id: "d", title: prefix + "abc.go"},
		{id: "c", title: "文件.go"},
	}
	before := slices.Clone(source)
	rows, total := rank(source, "文 Abc ab")
	if total != 2 || len(rows) != 2 || cap(rows) != 2 || rows[0].item.id != "a" || rows[1].item.id != "b" {
		t.Fatal("wrong sparse ranking", total, len(rows))
	}
	start := len([]rune(prefix))
	want := []int{start, start + 1, start + 2, start + 4}
	for i := range rows {
		if !slices.Equal(rows[i].highlight, want) {
			t.Fatal("highlight was not in rune coordinates", i, rows[i].highlight)
		}
	}
	rows[0].highlight[0] = -1
	rows[0].item.title = "changed"
	if !slices.Equal(rows[1].highlight, want) || !slices.Equal(before, source) {
		t.Fatal("rank rows alias each other or source")
	}
	empty, n := rank(source, "missing term")
	if empty == nil || n != 0 || cap(empty) != 0 {
		t.Fatal("empty result held slots")
	}
}

func TestRankKeepsScoringAfterFillingWindow(t *testing.T) {
	var source []candidate
	for i := range 120 {
		source = append(source, candidate{id: fmt.Sprint(i), title: "deep/sub/path/İtem/data.go"})
	}
	source = append(source, candidate{id: "best", title: "item.go"})
	rows, n := rank(source, " iTem   .go ")
	if n != len(source) || len(rows) != 50 || rows[0].item.id != "best" {
		t.Fatal(n, len(rows))
	}
	a, _ := fuzzymatch.Score("item.go", "item")
	b, _ := fuzzymatch.Score("item.go", ".go")
	if rows[0].score != (a+b+20000)*100 {
		t.Fatal("wrong multiword score", rows[0].score)
	}
}

func BenchmarkPickerLongPaths(b *testing.B) {
	entries := make([]gitread.File, 8_000)
	for i := range entries {
		entries[i].Path = fmt.Sprintf("%ssource/%05d/schema_文件.sql", strings.Repeat("support/vendor/", 16), i)
	}
	snap, err := list(context.Background(), entries, Source{}, "revision")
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
				got, total := rank(snap.candidates, tc.query)
				if total != tc.count || len(got) != min(total, 50) {
					b.Fatal(total, len(got))
				}
			}
		})
	}
}

func TestRankRetainsBestFiftyIncludingLateMatches(t *testing.T) {
	var candidates []candidate
	for i := 100; i >= 0; i-- {
		candidates = append(candidates, candidate{id: fmt.Sprintf("%03d", i), title: "dir/源a.txt"})
	}
	candidates = append(candidates, candidate{id: "best", title: "源a"}, candidate{id: "absent", title: "other"})
	rows, total := rank(candidates, "源a a")
	if total != 102 || len(rows) != 50 || rows[0].item.id != "best" || !slices.Equal(rows[0].highlight, []int{0, 1}) {
		t.Fatal("best match, merged highlights or count changed", total, rows[0])
	}
	for i, row := range rows[1:] {
		if row.item.id != fmt.Sprintf("%03d", i) || !slices.Equal(row.highlight, []int{4, 5}) {
			t.Fatal("unstable tie or misplaced highlights", i, row)
		}
	}
}

func candidateFixture(t *testing.T) listing {
	t.Helper()
	s, err := list(context.Background(), []gitread.File{{Path: "other.txt", Mode: "100644"}, {Path: "deep/nested/你好 file.go", Mode: "100644"}, {Path: ">special.txt", Mode: "100644"}, {Path: "ignored-submodule", Mode: "160000"}}, Source{Common: "repo", Worktree: "work", Catalog: "source"}, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCandidateDataBoundsPathIdentityAndLiteralRanking(t *testing.T) {
	s := candidateFixture(t)
	if len(s.candidates) != 3 || s.candidates[0].path != ">special.txt" || !strings.Contains(s.candidates[0].id, `"source"`) || s.candidates[0].revision != s.revision {
		t.Fatal(s)
	}
	rows, total := rank(s.candidates, ">")
	if total != 1 || rows[0].item.path != ">special.txt" || len(rows[0].highlight) != 1 || rows[0].highlight[0] != 0 {
		t.Fatal(rows, total)
	}
	rows, total = rank(s.candidates, "dnf")
	if total != 1 || rows[0].item.path != "deep/nested/你好 file.go" {
		t.Fatal(rows, total)
	}
	for _, name := range []string{"", ".", "..", "../bad", "/abs", "a/../b", "nul\x00"} {
		if repopath.Validate(name) == nil {
			t.Fatal("invalid path accepted", name)
		}
	}
	for _, entries := range [][]gitread.File{{{Path: "same"}, {Path: "same"}}, {{Path: strings.Repeat("x", pathBytes+1)}}} {
		if got, err := list(context.Background(), entries, Source{}, "fixed"); err == nil || got.candidates != nil {
			t.Fatal("invalid snapshot accepted")
		}
	}
	entries := make([]gitread.File, pathLimit+1)
	for i := range entries {
		entries[i] = gitread.File{Path: fmt.Sprintf("%06d", i)}
	}
	if s, err := list(context.Background(), entries, Source{}, "fixed"); err == nil || s.candidates != nil {
		t.Fatal("truncated snapshot accepted")
	}
}

func BenchmarkPicker50000Paths(b *testing.B) {
	entries := make([]gitread.File, pathLimit)
	for i := range entries {
		entries[i] = gitread.File{Path: fmt.Sprintf("pkg/module%05d/源_file.go", i)}
	}
	snapshot, err := list(context.Background(), entries, Source{}, "revision")
	if err != nil {
		b.Fatal(err)
	}
	s, _ := State{}.holding(snapshot, place{})
	for _, q := range []string{"", "源f", "not-found"} {
		b.Run("rank/"+q, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				rank(snapshot.candidates, q)
			}
		})
	}
	b.Run("select", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _, err := s.choosing(s.matches[10].item.path)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
