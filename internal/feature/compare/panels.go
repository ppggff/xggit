package compare

import (
	"errors"

	"xggit/internal/feature"
)

// The parts of a comparison that a page shows or hides on request.
const (
	Metadata = "comparison-metadata"     // what both commits are about
	Compact  = "comparison-compact"      // the two commits in one line each
	Items    = "comparison-items"        // of a history, just the two commits
	Between  = "comparison-history"      // the commits between the two
	Shared   = "comparison-common"       // with those that both sides have
	OfFile   = "comparison-file-history" // only those that change the open file
)

var errNoTimeline = errors.New("当前页面没有可读取的比较历史")

// Shows reports whether a part is asked for, although the page may not have it.
func (s State) Shows(panel string) bool {
	switch panel {
	case Metadata:
		return s.metadata
	case Compact:
		return s.compact
	case Items:
		return s.only
	case Between:
		return s.open
	case Shared:
		return s.shared
	case OfFile:
		return s.file
	}
	return false
}

// Showing shows or hides a part of the comparison on this page.
func (p Page) Showing(panel string, show bool) (State, error) {
	s := p.State
	_, _, paired := p.Compared()
	switch panel {
	case Metadata:
		if !p.Explicit() || !p.Described || p.Pending {
			return s, errors.New("请先展开比较信息")
		}
		s.metadata = show
		return s, nil
	case Items:
		if s.visit != nil {
			return s, errors.New("请先返回比较")
		}
		if !p.Lists || show && !p.Explicit() {
			return s, errors.New("请选择恰好两个提交进行比较")
		}
		s.only = show
		return s, nil
	}
	if !p.Fixed || !paired {
		return s, errNoTimeline
	}
	switch panel {
	case Compact:
		s.compact = show
		return s, nil
	case Between:
		s.open = show
	case Shared:
		s.shared = show
	case OfFile:
		if path, _ := p.File(); show && path == "" {
			return s, errNoTimeline
		}
		// The choice is made in the list, which it opens again.
		s.file, s.open = show, true
	}
	if s.timeline != nil && s.timeline.err != "" {
		s.timeline = nil // is read again
	}
	return s, nil
}

// Describe adds what the page shows of the commits between the two.
func (s State) Describe(v feature.PresentationSummary) feature.PresentationSummary {
	v.ComparisonHistory, v.ComparisonCommon, v.ComparisonFile = s.open, s.shared, s.file
	return v
}
