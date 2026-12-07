package filereading

import (
	"slices"
	"xggit/internal/filebodyview"
)

// Reveal is a business range calculation over Git's original change runs,
// independent of native layout. Only the private UI reader scrolls afterward.
func (m *Model) revealLine(reading *filebodyview.Reading, target string, line int, options DiffOptions) {
	if !m.document.Values().FullPatch || reading.Diff.ExpandUnchanged {
		return
	}
	context := options.ContextLines
	if context == 0 {
		context = 3
	}
	if context < 0 {
		context = 0
	}
	pa, pb := 0, 0
	for i := 0; i <= len(m.hunks); i++ {
		na, nb := m.old.LineCount(), m.next.LineCount()
		if i < len(m.hunks) {
			na, nb = m.hunks[i].OldStart, m.hunks[i].NewStart
		}
		count := min(na-pa, nb-pb)
		top, bottom := context, context
		if i == 0 {
			top = 0
		}
		if i == len(m.hunks) {
			bottom = 0
		}
		for _, span := range reading.Diff.Revealed {
			if span[0] <= pa+top && span[1] >= pa+top {
				top = min(count, span[1]+1-pa)
			}
			if span[0] <= pa+count-1-bottom && span[1] >= pa+count-1-bottom {
				bottom = min(count, pa+count-span[0])
			}
		}
		hidden := count - top - bottom
		start := pb + top
		if target == "old" {
			start = pa + top
		}
		if (hidden > 1 || options.Dynamic && hidden > 0) && line >= start && line < start+hidden {
			at := pa + top + line - start
			from, to := pa, pa+count-1
			if line-start < hidden/2 {
				to = min(to, at+max(1, context))
			} else {
				from = max(from, at-max(1, context))
			}
			reading.Diff.Revealed = mergeRanges(append(reading.Diff.Revealed, [2]int{from, to}))
			return
		}
		if i < len(m.hunks) {
			pa, pb = m.hunks[i].OldEnd, m.hunks[i].NewEnd
		}
	}
}
func mergeRanges(ranges [][2]int) [][2]int {
	slices.SortFunc(ranges, func(a, b [2]int) int {
		if a[0] < b[0] {
			return -1
		}
		if a[0] > b[0] {
			return 1
		}
		return 0
	})
	out := ranges[:0]
	for _, span := range ranges {
		if len(out) > 0 && span[0] <= out[len(out)-1][1]+1 {
			out[len(out)-1][1] = max(out[len(out)-1][1], span[1])
		} else {
			out = append(out, span)
		}
	}
	return out
}
