package workspace

import (
	"encoding/json"
	"slices"
)

// CopyValue keeps the JSON semantics used when reopening a saved reading,
// including invalid UTF-8 normalization and reporting encoding failures.
func CopyValue[T any](v T) (T, error) {
	var out T
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		var zero T
		return zero, err
	}
	return out, nil
}

// VisitFields references one frozen visit for synchronous use. Request is
// explicit because an absent request and a present one with no tips differ.
type VisitFields struct {
	ID, Path string
	Tips     VisitTips
	Request  bool
}

// ReadingCopy adapts host page values to the workspace trail. Only the copy
// made in memory may omit duplicate IDs. This is never a storage format.
type ReadingCopy[S, P any] struct {
	Visits     func(S) []P
	WithVisits func(S, []P) S
	Fields     func(*P) VisitFields
	Omit       func(*P, bool)
	Write      func(*P, VisitTips)
}

func (c ReadingCopy[S, P]) Compact(original []P) ([]P, []int) {
	var origins []int // one-based index of the normally encoded visit
	var previous map[string]int
	visits := original
	for i := range original {
		v := c.Fields(&original[i])
		ids := v.Tips.Applied
		if len(ids) < LargeVisitTips || v.ID == "" || v.Request && !slices.Equal(v.Tips.Requested, ids) {
			continue
		}
		j, known := previous[v.ID]
		if known {
			before := c.Fields(&original[j])
			known = before.Path == v.Path && slices.Equal(before.Tips.Applied, ids)
		}
		if !known {
			if previous == nil {
				previous = map[string]int{}
			}
			j = i
			previous[v.ID] = i
			if !v.Request {
				continue
			}
		}
		if origins == nil {
			origins = make([]int, len(original))
			visits = slices.Clone(original)
		}
		origins[i] = j + 1
		c.Omit(&visits[i], j != i)
	}
	return visits, origins
}

func (c ReadingCopy[S, P]) RestoreTips(visits []P, origins []int) {
	var pool TipPool
	for i := range visits {
		v := c.Fields(&visits[i])
		if origins != nil && origins[i] != 0 {
			v.Tips.Applied = c.Fields(&visits[origins[i]-1]).Tips.Applied
			if v.Request {
				v.Tips.Requested = v.Tips.Applied
			}
		}
		c.Write(&visits[i], pool.Share(v.ID, v.Path, v.Tips))
	}
}

func (c ReadingCopy[S, P]) Clone(reading S) (S, error) {
	compact, origins := c.Compact(c.Visits(reading))
	if origins != nil {
		reading = c.WithVisits(reading, compact)
	}
	out, err := CopyValue(reading)
	if err == nil {
		c.RestoreTips(c.Visits(out), origins)
	}
	return out, err
}
