package body

import (
	"path/filepath"
	"strings"
)

// HasContent includes empty files, images, modules and size notices.
func (s State) HasContent() bool {
	return s.model.HasSource() || s.model.HasPatch() || s.image != "" || s.module != nil || s.large || s.loaded
}

// CanPreview is shared by command admission and the displayed document.
func (s State) CanPreview(path string, markdown bool) bool {
	return s.image != "" || markdown && s.model.HasSource() && strings.EqualFold(filepath.Ext(path), ".md")
}
