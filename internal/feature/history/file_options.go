package history

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// FileControls is sampled both before admission and after task handoff.
type FileControls struct {
	Kind                                                         pagekind.Kind
	Restoring, Primary, Detail, File, Selected, OnlyFile, Follow bool
}
type FileChange struct{ Before, After feature.PresentationSummary }

func (v Plan) FileChange(p FileControls) (FileChange, error) {
	c := Conditions{Restoring: p.Restoring, Busy: p.Primary || p.Detail || p.File, File: p.Kind == pagekind.File}
	before, after, err := (FileRequest{OnlyFile: v.OnlyFile, Follow: v.Follow}).FileOptions(c, p.Selected, p.OnlyFile, p.Follow)
	return FileChange{before, after}, err
}
func (v FileChange) Different() bool { return v.Before != v.After }
func (v FileChange) Targets() (cmdkernel.Target, cmdkernel.Target) {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&v.Before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&v.After)}}
}
func (v FileChange) Refresh(s State) (gitread.Query, bool) {
	if v.Before.Follow == v.After.Follow {
		return gitread.Query{}, false
	}
	q := s.Query()
	q.Follow = v.After.Follow
	return q, true
}
