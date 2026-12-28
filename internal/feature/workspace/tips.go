package workspace

import (
	"slices"
)

const LargeVisitTips = 128

// Only frozen visits of the same page may share backing arrays.
// Applied order and even one differing ID are significant.
type VisitTips struct{ Applied, Requested, Failed []string }

func (v VisitTips) Shared(previous []string) VisitTips {
	if len(v.Applied) < LargeVisitTips {
		return v
	}
	if slices.Equal(v.Applied, previous) {
		v.Applied = previous
	}
	v.Applied = slices.Clip(v.Applied)
	if slices.Equal(v.Requested, v.Applied) {
		v.Requested = v.Applied
	}
	if slices.Equal(v.Failed, v.Applied) {
		v.Failed = v.Applied
	}
	return v
}

type ownerKey struct{ page, path string }

// TipPool lives for one private decoded trail, retaining at most one
// candidate per identity. Missing IDs are never combined.
type TipPool struct{ last map[ownerKey][]string }

func (p *TipPool) Share(page, path string, v VisitTips) VisitTips {
	if page == "" || len(v.Applied) < LargeVisitTips {
		return v
	}
	if p.last == nil {
		p.last = make(map[ownerKey][]string)
	}
	key := ownerKey{page, path}
	v = v.Shared(p.last[key])
	p.last[key] = v.Applied
	return v
}
