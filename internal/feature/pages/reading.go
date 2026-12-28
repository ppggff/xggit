package pages

import (
	"xggit/internal/readtarget"
)

func (v DestinationRecord) Target() readtarget.ReadingTarget {
	return readtarget.ForFile(v.Comparison, v.Scope, v.SinglePath, v.Side)
}
func (v DestinationRecord) WithReading(t readtarget.ReadingTarget) DestinationRecord {
	return DestinationRecord{Commit: v.Commit, Comparison: t.Comparison, Scope: t.Scope, SinglePath: t.SinglePath, Side: t.Side}
}
func (s State) NavigationTarget(t readtarget.ReadingTarget, files int, first func() string) readtarget.ReadingTarget {
	if t.Comparison.Old == "" && t.SinglePath == "" {
		t.SinglePath = s.currentPath
		if t.SinglePath == "" && files == 1 {
			t.SinglePath = first()
		}
	}
	return t
}
