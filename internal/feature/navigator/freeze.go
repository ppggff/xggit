package navigator

import (
	"slices"
)

type FrozenTips struct {
	Path string
	Tips []string
}

func (v ReadingStop[O, S, W]) Freeze(n Trail[O, ReadingStop[O, S, W]], comparing bool, limit int,
	capture func(O) *S, describe func(*S) FrozenTips, share func(*S, []string, bool) *S) ReadingStop[O, S, W] {
	cold := v.Saved != nil
	if !cold {
		v.Saved = capture(v.Page)
	}
	if comparing {
		return v
	}
	current := describe(v.Saved)
	if len(current.Tips) < limit {
		return v
	}
	var previous []string
	for i := n.Len() - 1; i >= 0; i-- {
		prior := n.At(i)
		if prior.Page != v.Page || prior.Saved == nil {
			continue
		}
		candidate := describe(prior.Saved)
		if candidate.Path == current.Path && len(candidate.Tips) == len(current.Tips) {
			previous = candidate.Tips
			break
		}
	}
	if cold && previous == nil {
		return v
	}
	v.Saved = share(v.Saved, previous, cold)
	frozen := describe(v.Saved).Tips
	if slices.Equal(v.Query.Tips, frozen) {
		v.Query.Tips = frozen
	}
	return v
}
