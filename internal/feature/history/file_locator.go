package history

// The only applied tip identifies a single-revision file history. A
// multi-tip traversal keeps the page's original source revision.
func (s State) FileLocator(revision string) (string, string) {
	if s.TipCount() == 1 {
		revision = s.Tip(0)
	}
	return revision, s.Criteria().Path
}
