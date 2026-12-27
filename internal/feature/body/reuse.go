package body

import "xggit/internal/filecontent"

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
