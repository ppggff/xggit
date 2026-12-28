package pages

import (
	"xggit/internal/pagekind"
)

func ReadStatus(failure error) string {
	if failure != nil {
		return "failed"
	}
	return "ready"
}

func (s State) SearchRevision(head func() string) string {
	if s.kind == pagekind.Working {
		return "WORKTREE"
	}
	if s.target.Comparison.New != "" {
		return s.target.Comparison.New
	}
	if s.sourceRev != "" {
		return s.sourceRev
	}
	return head()
}

func DetailSettled(source, patch, completed bool) bool { return source || patch || completed }
