package history

import (
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type PageOverview struct {
	Window                 *Window
	OnlyFile, Follow, More bool
	Commit                 string
	Loaded                 int
}

// The active graph and history query share the same applied window. Detail
// reads and comparison inspections must not create a history window.
func WindowFor(kind pagekind.Kind, s State, index *gitread.HistoryIndex) *Window {
	if kind.Traits().List != pagekind.Commits {
		return nil
	}
	w := s.Window(index)
	return &w
}
func DescribePage(kind pagekind.Kind, s State, index *gitread.HistoryIndex, onlyFile bool, commit string) PageOverview {
	return PageOverview{Window: WindowFor(kind, s, index), OnlyFile: onlyFile, Follow: s.Follow(), More: s.More(), Commit: commit, Loaded: s.Len()}
}
