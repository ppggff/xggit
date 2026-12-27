package readtarget

import (
	"path"
	"strings"

	"xggit/internal/gitread"
)

// Configured moves the scope with the ordered pair before reading. Swapping
// a rename follows the earlier path only for that file's own comparison.
func (t ReadingTarget) Configured(pair gitread.Comparison, scope string, swap bool, file gitread.File) ReadingTarget {
	t.Comparison, t.Scope = pair, scope
	if swap && t.SinglePath != "" && file.Path == t.SinglePath && file.OldPath != "" && strings.HasPrefix(file.Status, "R") {
		t.SinglePath = file.OldPath
	}
	return t
}

// Renamed follows the canonical name reported by a completed single-file list.
func (t ReadingTarget) Renamed(files []gitread.File) (ReadingTarget, bool) {
	if t.SinglePath == "" || len(files) != 1 || files[0].OldPath != t.SinglePath || files[0].Path == "" {
		return t, false
	}
	t.SinglePath = files[0].Path
	return t, true
}

// Title leaves custom titles and whole comparisons alone.
func (t ReadingTarget) FileTitle(title string, next ReadingTarget) string {
	if t.SinglePath != "" && next.SinglePath != "" && title == path.Base(t.SinglePath) {
		return path.Base(next.SinglePath)
	}
	return title
}
