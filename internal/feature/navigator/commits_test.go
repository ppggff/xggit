package navigator

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestNavigatorCommitQueryMatchesFormattedText(t *testing.T) {
	rng := rand.New(rand.NewPCG(87, 14))
	sample := func(alphabet []rune, n int) string {
		var b strings.Builder
		for range n {
			b.WriteRune(alphabet[rng.IntN(len(alphabet))])
		}
		return b.String()
	}
	letters := []rune("aAefc ·/_.1Äİi界ΔKπ🔎")
	for i := range 4096 {
		row := commit{
			oid:    sample([]rune("abcdefABCDEF0123456789"), []int{7, 8, 12, 40, 64}[i%5]),
			author: sample(letters, rng.IntN(32)), subject: sample(letters, rng.IntN(84)),
		}
		if i%7 == 0 {
			row.subject += "\xffCross"
			row.author += "\xfe"
		}
		h := commitSource[int, int]{short: 7 + rng.IntN(58), prefix: sample(letters, rng.IntN(30)) + " · ", rows: []commit{row}}
		item := h.candidate(0, h.id(0))
		// Mix exact IDs, random misses and matches across each join.
		terms := []string{row.oid, "A·界", "İ k", "deadBEEF", "a\xff", "·", "a7π", "", sample(letters, 6)}
		query := terms[i%len(terms)]
		if i%4 == 1 {
			text := item.Title
			if i%2 == 0 {
				text = item.Detail
			}
			var b strings.Builder
			for _, r := range text {
				if rng.IntN(4) == 0 {
					b.WriteRune(r)
				}
			}
			query = b.String()
		}
		rank := newScorer[int, int](query)
		full, matched := rank.score(&item)
		q := h.prepare(&rank)
		got, ok := q.score(row)
		if got != full || ok != matched {
			t.Fatalf("case %d query %q in %q / %q: compact %d %v, full %d %v", i, query, item.Title, item.Detail, got, ok, full, matched)
		}
	}
}
