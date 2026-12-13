package fuzzymatch

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestFuzzyLongAndMalformedFields(t *testing.T) {
	rnd := rand.New(rand.NewPCG(23, 455))
	for i := range 1536 {
		n := []int{0, 1, 31, 32, 33, 63, 64, 65, 127, 128, 129, 191, 192, 193, 255, 256, 257, 511, 512, 513}[i%20]
		var raw strings.Builder
		alphabet := []rune("aBbC/._-快İi1Σς大🦊éÅ")
		for j := 0; j < n; j++ {
			if rnd.IntN(14) == 0 {
				raw.WriteByte(0xff)
			} else {
				raw.WriteRune(alphabet[rnd.IntN(len(alphabet))])
			}
		}
		text := raw.String()
		query := []string{"", "a", "B", "i快", "a_1", "Σ", "�", "z", "🦊c"}[i%9]
		if i%7 == 0 && n > 0 {
			runes := []rune(text)
			query = string(runes[:min(37, len(runes))])
		}
		if i%17 == 0 {
			query = "\xffA"
		}
		want, pos := reference(text, query)
		term := Text(nil).AppendLower(query)
		rest := term.RemainingAfter(text)
		if (len(rest) == 0) != (want >= 0) || !slices.Equal(term, []rune(strings.ToLower(query))) {
			t.Fatalf("case %d remaining term %q on %q / %q", i, string(rest), text, query)
		}
		got, indices, ok := Field(text, query)
		score, exists := Score(text, query)
		if got != want || score != want || !slices.Equal(indices, pos) || ok != (want >= 0) || exists != ok {
			t.Fatalf("case %d, %q in %q: got %d %v, want %d %v", i, query, text, got, indices, want, pos)
		}
	}
}

func TestReusableTextScoresJoinedFieldsWithoutRetainingHighlights(t *testing.T) {
	var field, query Text
	var saved []int
	for _, tc := range []struct{ title, keywords, term string }{
		{"aBaba", "abc", "ABa"},
		{"abc", "", "abc"},
		{" ", "", " "},
		{"\xff标题", "ÄK𐐀", "标k"},
		{"", "abc", "a"},
		{strings.Repeat("a", 64), strings.Repeat("中", 160), "a中"},
		{strings.Repeat("bb", 750), "tail", strings.Repeat("B", 65)},
		{strings.Repeat("a", 64), "hash", strings.Repeat("A", 64)},
		{"end", "end", "missing"},
		{"", "", ""},
	} {
		title := tc.title + " " + tc.keywords
		field = field[:0].AppendLower(tc.title).AppendLower(" ").AppendLower(tc.keywords)
		query = query[:0].AppendLower(tc.term)
		score, positions, ok := field.Field(query)
		value, found := field.Score(query)
		want, indices := reference(title, tc.term)
		if !slices.Equal(field, []rune(strings.ToLower(title))) || value != want || score != want || ok != found || ok != (want >= 0) || !slices.Equal(positions, indices) {
			t.Fatalf("score %d/%d match=%v for %q, want %d", score, value, ok, tc.term, want)
		}
		if saved == nil {
			saved = positions
		}
	}
	if !slices.Equal(saved, []int{0, 1, 2}) {
		t.Fatal("corrupted earlier highlights", saved)
	}
}

func BenchmarkFuzzyHistoryFields(b *testing.B) {
	for _, tc := range []struct{ name, field, term string }{
		{"ASCII", "e08712af9 Keep the transaction state across fixture retries", "calibration"},
		{"Mixed", "source · " + strings.Repeat("a1b2c3d4", 5) + " · Author Name · 2026", "calibration"},
		{"Unicode", "同时核对Öß与İ的大小写，提取提交记录中的作者和时间，并验证跨分支的完整历史。", "提作支"},
		{"Long", strings.Repeat("Record updates from a second workspace", 40), "updsec"},
		{"LargeTerm", strings.Repeat("aBc", 150), strings.Repeat("ac", 22)},
	} {
		for _, high := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/highlight=%v", tc.name, high), func(b *testing.B) {
				want, _ := reference(tc.field, tc.term)
				b.ReportAllocs()
				for b.Loop() {
					var score int
					if high {
						score, _, _ = Field(tc.field, tc.term)
					} else {
						score, _ = Score(tc.field, tc.term)
					}
					if score != want {
						b.Fatal(score, want)
					}
				}
			})
		}
	}
}
