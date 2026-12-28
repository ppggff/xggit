package pages

import (
	"xggit/internal/pagekind"
)

// Revisions describes only the visible revision of file history or blame.
// A multi-tip history has no single starting commit.
func Revisions(kind pagekind.Kind, source string, count int, tip func(int) string) (history, blame string) {
	traits := kind.Traits()
	if traits.ByPath {
		if traits.List == pagekind.Commits && count == 1 {
			history = tip(0)
		}
		if traits.List == pagekind.Lines {
			blame = source
		}
	}
	return history, blame
}
