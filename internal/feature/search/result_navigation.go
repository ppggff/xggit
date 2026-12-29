package search

import (
	"errors"
	"path/filepath"
	"xggit/internal/feature"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/searchread"
)

// FileOpening retains the precise match. Validate the very payload that
// will be installed; worktree search hits can go stale before publication.
type FileOpening struct {
	Hit    gitread.Match
	Target readtarget.ReadingTarget
}

func FileFor(revision string, hit gitread.Match) FileOpening {
	return FileOpening{Hit: hit, Target: readtarget.ForFile(gitread.Comparison{New: revision}, "", hit.Path, 0)}
}
func (o FileOpening) Title() string { return "文件 · " + filepath.Base(o.Hit.Path) }
func (o FileOpening) Check(content *filecontent.Content) error {
	if content.Large {
		return errors.New("搜索结果文件超过当前读取上限")
	}
	_, err := searchread.ContextLines(content.Raw, o.Hit)
	return err
}

func HistoryNavigation(text string, exact, visible, row int, more bool) *Navigation {
	if text == "" && exact == 0 {
		return nil
	}
	return &Navigation{Kind: "history", Count: visible, Index: row + 1, CanPrevious: row > 0, CanNext: visible > 0 && (row+1 < visible || more)}
}

func (s State) NavigationState(summary feature.SelectionSummary, projection, selection, contextState string) *Navigation {
	v := s.Navigation(summary)
	v.ProjectionToken, v.SelectionToken, v.ContextState = projection, selection, contextState
	return v
}
