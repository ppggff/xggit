package compare

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Identity is also the comparison tooltip; keep the exact displayed text
// in the document key when both ends are known.
func Identity(c gitread.Comparison) string {
	if c.Old == "" {
		return c.New
	}
	return c.Old + " → " + c.New
}
func (p Page) InfoDocument() string {
	if p.Explicit() {
		return cmdkernel.Key(p.Commits()) + Identity(p.Target)
	}
	return cmdkernel.Key(p.Commit)
}
