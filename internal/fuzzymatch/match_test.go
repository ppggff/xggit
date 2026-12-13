package fuzzymatch

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// Enumerate greedy spans independently so scoring and positions cannot drift
// when the ranking-only and highlighting paths evolve.
func reference(text, term string) (int, []int) {
	rs, q := []rune(strings.ToLower(text)), []rune(strings.ToLower(term))
	if len(q) == 0 {
		return 0, nil
	}
	best := -1
	var winner []int
	for start, char := range rs {
		if char != q[0] {
			continue
		}
		match := []int{start}
		for i := start + 1; i < len(rs) && len(match) < len(q); i++ {
			if rs[i] == q[len(match)] {
				match = append(match, i)
			}
		}
		if len(match) != len(q) {
			continue
		}
		gaps := match[len(match)-1] - start + 1 - len(q)
		score := 1000 - min(500, 12*gaps+2*start)
		if gaps == 0 {
			score += 1000
		}
		if start == 0 {
			score += 500
		}
		if start == 0 || !unicode.IsLetter(rs[start-1]) && !unicode.IsDigit(rs[start-1]) {
			score += 300
		}
		if len(q) == len(rs) {
			score += 5000
		}
		if score > best {
			best, winner = score, match
		}
	}
	return best, winner
}

func TestFuzzyScoreAndRunePositionsMatchGreedyRanking(t *testing.T) {
	rng := rand.New(rand.NewSource(27))
	makeText := func(n int) string {
		var b strings.Builder
		alphabet := []rune("aAb.iİ/1图")
		for range n {
			b.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		return b.String()
	}
	for i := range 4000 {
		text, term := makeText(rng.Intn(60)), makeText(rng.Intn(9))
		if i == 0 {
			text = strings.Repeat("abc", 60)
			term = strings.Repeat("ac", 22)
		}
		want, positions := reference(text, term)
		got, match, ok := Field(text, term)
		score, scored := Score(text, term)
		if got != want || !slices.Equal(match, positions) || ok != (want >= 0) || score != want || scored != ok {
			t.Fatalf("%q / %q: score=%d,%d positions=%v, want %d %v", text, term, score, got, match, want, positions)
		}
	}
}

func TestASCIILoweringKeepsUnicodeAndBadBytes(t *testing.T) {
	raw := make([]byte, 256)
	for i := range raw {
		raw[i] = byte(i)
	}
	for _, s := range []string{string(raw), "AZ[\\]^_az/.:09", "xKİØΣß说明\xff123", "😀Á١B"} {
		want := []rune(strings.ToLower(s))
		got := Text(nil).AppendLower(s)
		if !slices.Equal(got, want) {
			t.Fatal("case mapping changed", s)
		}
		for _, term := range []string{"a", "Ø说", "说明\uFFFD", "xk", "az0", "1", "a١b"} {
			q := Text(nil).AppendLower(term)
			j := 0
			for _, r := range want {
				if j < len(q) && r == q[j] {
					j++
				}
			}
			if !slices.Equal(q.RemainingAfter(s), q[j:]) {
				t.Fatal("wrong suffix", term)
			}
		}
	}
}

func TestContiguousWordBoundaryKeepsEarliestWinningSpan(t *testing.T) {
	for _, tc := range []struct{ text, term string }{
		{"xa.b-ab-ab", "ab"},
		{"xABC ΔABC  abc.abc", "abc"},
		{"a___b a b /ab ab", "ab"},
		{"Aİ.KK-kk  KK", "kk"},
		{"١A ٢A .A", "a"},
		{"xfix" + strings.Repeat("-", 300) + "fix", "fix"},
		{strings.Repeat("字", 270) + "/中文 中文", "中文"},
		{"a☃→x☃ x☃", "x☃"},
		{"\xffα2 \ufffdα2", "�α2"},
		{"1a-2a-3a/ab", "a"},
		{"a b/c a/bc!abc", "abc"},
		{"abc abc", "abc"},
		{"no word", ""},
	} {
		want, positions := reference(tc.text, tc.term)
		got, hits, ok := Field(tc.text, tc.term)
		rank, matched := Score(tc.text, tc.term)
		if want != got || got != rank || ok != (want >= 0) || ok != matched || !slices.Equal(hits, positions) {
			t.Fatalf("%q / %q got %d %v want %d %v", tc.text, tc.term, got, hits, want, positions)
		}
	}
}
