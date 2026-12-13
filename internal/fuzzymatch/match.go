// Package fuzzymatch computes scores and rune positions from text values.
package fuzzymatch

import (
	"slices"
	"unicode"
)

// Text holds lowercase runes owned by a single search. AppendLower reuses
// the caller's storage. Reset to [:0] only after scoring that field.
type Text []rune

// AppendLower appends the lowercased runes of s to dst.
func (dst Text) AppendLower(s string) Text {
	if len(s) > cap(dst)-len(dst) {
		n := 0
		for range s {
			n++
		}
		dst = slices.Grow(dst, n)
	}
	for _, r := range s {
		dst = append(dst, lowerRune(r))
	}
	return dst
}

// Common history fields contain ASCII IDs and mixed-case subjects.
// Map ASCII using the same per-rune lowercase rule as the Unicode path.
const lowerASCII = "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f" +
	"\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f" +
	" !\"#$%&'()*+,-./0123456789:;<=>?" +
	"@abcdefghijklmnopqrstuvwxyz[\\]^_" +
	"`abcdefghijklmnopqrstuvwxyz{|}~\x7f"

func lowerRune(r rune) rune {
	if uint32(r) < uint32(len(lowerASCII)) {
		return rune(lowerASCII[r])
	}
	return unicode.ToLower(r)
}

// RemainingAfter skips the longest prefix of this search term matched as a
// subsequence of s. The returned suffix borrows the prepared term.
func (q Text) RemainingAfter(s string) Text {
	if len(q) == 0 {
		return q
	}
	for _, r := range s {
		if q[0] == lowerRune(r) {
			q = q[1:]
			if len(q) == 0 {
				return q
			}
		}
	}
	return q
}

// Score uses the same ranking as Field without allocating highlights.
func Score(text, term string) (int, bool) {
	if term == "" {
		return 0, true
	}
	var field [192]rune
	var word [64]rune
	return Text(field[:0]).AppendLower(text).Score(Text(word[:0]).AppendLower(term))
}

// Field also returns winning rune positions, detached from the input.
func Field(text, term string) (int, []int, bool) {
	if term == "" {
		return 0, nil, true
	}
	var field [192]rune
	var word [64]rune
	return Text(field[:0]).AppendLower(text).Field(Text(word[:0]).AppendLower(term))
}

// Score compares two already normalized sequences.
func (rs Text) Score(q Text) (int, bool) {
	score, _ := bestMatch(rs, q)
	return score, score >= 0
}

// Field returns the earliest winning greedy subsequence in rune coordinates.
// Only the resulting positions are retained by the caller.
func (rs Text) Field(q Text) (int, []int, bool) {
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
	// Keep full SHA-1 and SHA-256 search terms on the stack.
	var short [64]int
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
		boundary := start == 0 || !unicode.IsLetter(rs[start-1]) && !unicode.IsDigit(rs[start-1])
		if boundary {
			score += 300
		}
		if len(q) == len(rs) {
			score += 5000
		}
		if score > best {
			best, winner = score, start
		}
		// A later start can only add distance and cannot receive a
		// stronger bonus than a contiguous match on a word boundary.
		if boundary && span == len(q) {
			break
		}
	}
	return best, winner
}
