package body

// SidePreview restores the same viewer only when the newly installed
// document supports it. Otherwise leave the initial view unchanged.
func (s State) SidePreview(preview int, path string, markdown bool) bool {
	return preview == 1 && s.Model().HasSource() || preview == 2 && s.CanPreview(path, markdown)
}
