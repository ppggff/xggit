package viewui

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// ReferenceFit keeps the identifying part of a reference in view. A leading
// ellipsis is needed only when even the prefix through the anchor cannot fit.
func ReferenceFit(c *ui.Context, label string, focus int, filter string, width float32, font string, size float32) string {
	if size <= 0 {
		size = 11
	}
	fits := func(s string) bool {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Font: font, Size: size})
		return w <= width
	}
	if width <= 0 || focus <= 0 || fits(label) {
		return label
	}
	r := []rune(label)
	at := min(len(r)-1, focus-1)
	// Give the search hit (or the differing word) room before keeping a suffix.
	end := min(len(r), at+len([]rune(strings.TrimSpace(filter))))
	if end == at {
		for end < len(r) && end-at < 10 && !strings.ContainsRune("-_./", r[end]) {
			end++
		}
		end = max(end, at+1)
	}
	head := ""
	if !fits(string(r[:end]) + "…") {
		head = "…"
		r = r[at:]
		end -= at
	}
	if fits(head + string(r)) {
		return head + string(r)
	}
	suffix := ""
	for k := min(5, len(r)-end-1); k > 0; k-- {
		if fits(head + string(r[:end]) + "…" + string(r[len(r)-k:])) {
			suffix = string(r[len(r)-k:])
			break
		}
	}
	lo, hi := 0, len(r)-len([]rune(suffix))-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(head + string(r[:mid]) + "…" + suffix) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return head + string(r[:lo]) + "…" + suffix
}
