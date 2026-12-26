// Package listfind provides ordered movement for literal and indexed lists.
package listfind

import "slices"

type Hit struct {
	ID  string
	Row int
}

func Step(hits []Hit, current, direction string) Hit {
	index, count := Count(hits, current)
	offset := Offset(index, count, direction)
	if offset < 0 {
		return Hit{Row: -1}
	}
	return hits[offset]
}

// The reported index is one-based, or zero before the first movement.
// Both local rows and the full Git order wrap from that same position.
func Offset(index, count int, direction string) int {
	if count == 0 {
		return -1
	}
	if direction == "previous" {
		if index <= 1 {
			return count - 1
		}
		return index - 2
	}
	return index % count
}

func Count(hits []Hit, current string) (index, count int) {
	if current == "" {
		return 0, len(hits)
	}
	return slices.IndexFunc(hits, func(hit Hit) bool { return hit.ID == current }) + 1, len(hits)
}
