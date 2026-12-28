package discussion

import (
	"xggit/internal/feature"
)

// The list is local. It has no primary read for navigation to wait on.
func TodoSettled[T any](T) bool                 { return true }
func (s State) TodoHasDetails(hidden bool) bool { return s.Editing() == "" || hidden }
func (v List) Position() feature.PresentationSummary {
	return feature.PresentationSummary{Field: "todo", Size: v.ListScroll, Serial: v.FindReveal}
}
func (v View) ListAtTop() View {
	v.ListScroll, v.FindReveal = 0, 0
	return v
}
