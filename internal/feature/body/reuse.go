package body

import (
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
)

// SameDocument checks a mutable source after its revision and path matched.
// Only a patch depends on the old name of a renamed file.
func (s State) SameDocument(content *filecontent.Content, sameOldPath bool) bool {
	if s.large {
		return false
	}
	if content.Model.HasPatch() && content.Mode == 0 {
		if !s.model.HasPatch() || !sameOldPath {
			return false
		}
	} else if !s.model.HasSource() {
		return false
	}
	return s.raw == string(content.Raw)
}

// Placement separates a stale line from a failed content read. Callers
// publish the position only if neither occurred.
type Placement struct {
	Position filereading.Position
	Missing  string
	Failure  error
}

func (s State) Placement(side string, line int, pose filebodyview.Reading, opts filereading.DiffOptions) Placement {
	position, err := s.Model().PlanPosition(side, line, pose, opts)
	if position.Missing {
		return Placement{Position: position, Missing: "当前正文没有该行"}
	}
	return Placement{Position: position, Failure: err}
}
