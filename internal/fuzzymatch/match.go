// Package fuzzymatch computes scores and rune positions from text values.
package fuzzymatch

import (
	"strings"
	"unicode"
)

// Score uses the same ranking as Field without allocating highlights.
func Score(text, term string) (int, bool) {
	score, _ := bestMatch([]rune(strings.ToLower(text)), []rune(strings.ToLower(term)))
	return score, score >= 0
}

// Field returns the earliest winning greedy subsequence in rune coordinates.
func Field(text, term string) (int, []int, bool) {
	rs, q := []rune(strings.ToLower(text)), []rune(strings.ToLower(term))
	score, start := bestMatch(rs, q)
	if score < 0 || len(q) == 0 {
		return score, nil, score >= 0
	}
	positions := make([]int, 0, len(q))
	for i := start; len(positions) < len(q); i++ {
		if rs[i] == q[len(positions)] {
			positions = append(positions, i)
		}
	}
	return score, positions, true
}

func bestMatch(rs, q []rune) (best, winner int) {
	if len(q) == 0 {
		return 0, 0
	}
	if len(q) > len(rs) {
		return -1, -1
	}
	// Each suffix position only moves forward. If one remains valid, so
	// do all later positions from the preceding greedy match.
	var short [32]int
	at := short[:]
	if len(q) > len(at) {
		at = make([]int, len(q))
	}
	best, winner = -1, -1
	for start := 0; start <= len(rs)-len(q); start++ {
		if rs[start] != q[0] {
			continue
		}
		at[0] = start
		for j := 1; j < len(q) && at[j] <= at[j-1]; j++ {
			i := at[j-1] + 1
			for i < len(rs) && rs[i] != q[j] {
				i++
			}
			if i == len(rs) {
				return best, winner
			}
			at[j] = i
		}
		span := at[len(q)-1] - start + 1
		score := 1000 - min(500, (span-len(q))*12+start*2)
		if span == len(q) {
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
			best, winner = score, start
		}
		if start == 0 && span == len(q) {
			break
		}
	}
	return best, winner
}
