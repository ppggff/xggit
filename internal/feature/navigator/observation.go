package navigator

import (
	"strconv"
)

type Navigation struct {
	Index   int    `json:"index"`
	Count   int    `json:"count"`
	Back    string `json:"back,omitempty"`
	Forward string `json:"forward,omitempty"`
}

// Describe reads only the adjacent visits. Prefer the live page name when a
// restored visit has both a page and a saved snapshot.
func (n Trail[O, V]) Describe(live func(O) string, saved func(V) string) Navigation {
	out := Navigation{Index: n.Index(), Count: n.Len()}
	key := func(v V) string {
		stop := v.Stop()
		var zero O
		var page string
		if stop.Page != zero {
			page = live(stop.Page)
		} else {
			page = saved(v)
		}
		return ID(page, stop.Commit, stop.Target.Comparison.Old, stop.Target.Comparison.New, strconv.Itoa(stop.Start))
	}
	if n.Can(-1) {
		out.Back = key(n.At(n.Index() - 1))
	}
	if n.Can(1) {
		out.Forward = key(n.At(n.Index() + 1))
	}
	return out
}
