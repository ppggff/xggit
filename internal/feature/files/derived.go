package files

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// DirectoryConfiguration binds additional reads to the exact repository
// instance and executor, including a failure to resolve that executor.
func DirectoryConfiguration(repo *gitread.Repo, executor gitread.Executor, err error) string {
	message := ""
	if err != nil {
		message = err.Error()
	}
	return cmdkernel.Key([]any{fmt.Sprintf("%p", repo), repo.Location(), executor, message})
}

// FolderDemand is independent of the command that originally expanded
// a folder. Retry and whole-tree commands retain their own lifetimes.
type FolderDemand struct {
	Mode                                               int
	Loading, Detail, Selection, Restoring, PanelHidden bool
	Busy, Window                                       bool
}
type FolderPlan struct {
	Stop   bool
	Folder string
}

func (s State) NextFolder(d FolderDemand) FolderPlan {
	if d.Loading || d.Mode != 1 || s.Directory() == nil || s.Options().Whole() || d.Detail || d.Selection || d.Restoring || s.Hidden() || d.PanelHidden {
		return FolderPlan{}
	}
	if d.Busy {
		r := s.Reading()
		return FolderPlan{Stop: !r.All && !r.Retry && !s.Expanded(r.Folder)}
	}
	if s.Reading().Paused || !d.Window {
		return FolderPlan{}
	}
	return FolderPlan{Folder: s.Unread()}
}

// The original subject guard and directory still have to match when
// metadata arrives. Never resolve a new executor for an obsolete list.
type FolderQuery struct {
	folder, configuration string
	browsed               Browsed
}

func (p FolderPlan) Query(h Host, configuration string) FolderQuery {
	return FolderQuery{folder: p.Folder, browsed: Browse(h), configuration: configuration}
}
func (q FolderQuery) Current(s State, mode int, panelHidden bool, configuration func() string) bool {
	return mode == 1 && s.Directory() != nil && !s.Options().Whole() && !s.Reading().Paused && !s.Hidden() && !panelHidden && s.Expanded(q.folder) && q.browsed.Current() && q.configuration == configuration()
}
func (q FolderQuery) Result(next *Directory, entries []gitread.File, err error) *Directory {
	if err != nil {
		return next.WithFailure(q.folder, err.Error())
	}
	return next.WithFolder(q.folder, entries)
}
