package app

import (
	"encoding/json"
	"sort"
	"xggit/internal/gitread"
	"xggit/internal/operation"
)

type operationState struct {
	Version              int
	Repository, Worktree string
	RepositoryOpen       bool
	ActivePage           int
	PageID               string
	Page                 *savedPage `json:",omitempty"`
	AppliedQuery         gitread.Query
	Included, Hidden     []string
	Stars                []Bookmark
	Complete             bool
}

func (a *App) operationStore() *operation.Store {
	if a.actions == nil {
		a.actions = operation.New()
		a.actions.SetEnabled(!a.prefs.OperationsDisabled)
	}
	return a.actions
}
func (a *App) operationState(s *session, target ...*page) []byte {
	state := operationState{Version: 1, Complete: true}
	if s == nil {
		s = a.current()
	}
	if s != nil && s.repo != nil {
		state.Repository = s.repo.Identity()
		state.Worktree = s.repo.Path
		state.ActivePage = s.pages.Index()
		for _, candidate := range a.sessions.All() {
			if candidate == s {
				state.RepositoryOpen = true
				break
			}
		}
		stars := a.prefs.Stars[s.repo.Identity()]
		if len(stars) <= 128 {
			state.Stars = append([]Bookmark(nil), stars...)
		} else {
			state.Complete = false
		}
		p := s.current()
		if len(target) > 0 {
			p = target[0]
		}
		if p != nil {
			if len(p.included) > 256 {
				state.Complete = false
			} else {
				for key, on := range p.included {
					if on {
						state.Included = append(state.Included, key)
					}
				}
			}
			sort.Strings(state.Included)
			if len(p.hidden) > 256 {
				state.Complete = false
			} else {
				for key, on := range p.hidden {
					if on {
						state.Hidden = append(state.Hidden, key)
					}
				}
			}
			sort.Strings(state.Hidden)
			state.PageID = p.id
			// Capture inputs/identities only. Never copy commit caches, graph, diff or file contents.
			q := p.query
			state.AppliedQuery = q
			if len(q.Filters) > 128 {
				state.AppliedQuery.Filters = nil
				state.Complete = false
			}
			if len(q.Exact) > 256 {
				state.AppliedQuery.Exact = nil
				state.Complete = false
			}
			if len(q.Tips) > 256 {
				state.AppliedQuery.Tips = nil
				state.Complete = false
			}
			v := savedPage{PageID: p.id, Title: p.title, Kind: p.kind, Path: p.repo.Location(), Query: state.AppliedQuery, Commit: p.commit.OID, Comparison: p.comparison, CurrentPath: p.currentPath, SourceRev: p.sourceRev, Scope: p.scope, Mode: p.mode, Preview: p.preview, Side: p.side, Parent: p.parent, OnlyFile: p.onlyFile, FullContext: p.fullContext, SearchText: p.queryText, SearchKind: p.queryKind, SearchRegexp: p.searchRegexp, ArtifactKind: p.artifactKind, FileFilter: p.fileFilter}
			if len(p.historyFilters) <= 128 {
				v.Query.Filters = p.historyFilters
			} else {
				v.Query.Filters = nil
				state.Complete = false
			}
			v.Query.Text, v.Query.Kind = historySearchInputs(p)
			v.Query.Path, v.Query.Since, v.Query.Until = p.queryPath, p.since, p.until
			v.Query.Regexp = historySearchRegexp(p)
			for _, field := range []*string{&state.AppliedQuery.Text, &v.Query.Text, &v.SearchText} {
				if len(*field) > 4096 {
					*field = (*field)[:4096]
					state.Complete = false
				}
			}
			v.InfoOpen = p.infoOpen
			v.WholeTree = p.wholeTree
			v.FlatFiles = p.flatFiles
			v.FileSort, v.FilesFoldersFirst = p.fileSort, p.filesFoldersFirst
			v.FilesHidden = p.filesHidden
			v.DetailsHidden = p.detailsHidden
			v.TreeCollapsed = p.treeCollapsed
			v.StashPart = p.stashPart
			v.BlameRow = p.blameRow
			v.SearchSubset = p.searchSubset
			v.Folds = p.folds
			if p.selected.Len() <= 256 {
				for id := range p.selected.All() {
					v.Selected = append(v.Selected, id)
				}
			} else {
				state.Complete = false
			}
			for dir := range p.openDirs.All() {
				if len(v.OpenDirs) >= 256 {
					state.Complete = false
					break
				}
				v.OpenDirs = append(v.OpenDirs, dir)
			}
			if p.restore != nil || p.restoreIdentity != nil {
				v = pageSnapshot(p)
			}
			v.PageID = p.id
			if len(v.Query.Exact) > 256 {
				v.Query.Exact = nil
				state.Complete = false
			}
			if len(v.Query.Tips) > 256 {
				v.Query.Tips = nil
				state.Complete = false
			}
			if len(v.Query.Filters) > 128 {
				v.Query.Filters = nil
				state.Complete = false
			}
			if len(v.SearchSubset) > 256 {
				v.SearchSubset = nil
				state.Complete = false
			}
			if len(v.Selected) > 256 {
				v.Selected = nil
				state.Complete = false
			}
			if len(v.OpenDirs) > 256 {
				v.OpenDirs = nil
				state.Complete = false
			}
			if len(v.Folds) > 256 {
				v.Folds = nil
				state.Complete = false
			}
			for _, field := range []*string{&v.Query.Text, &v.SearchText, &v.Notice} {
				if len(*field) > 4096 {
					*field = (*field)[:4096]
					state.Complete = false
				}
			}
			state.Page = &v
		}
	}
	data, _ := json.Marshal(state)
	if len(data) > operation.MaxStateBytes {
		return []byte(`{"Version":1,"Complete":false}`)
	}
	return data
}

func (a *App) retirePage(s *session, p *page) {
	a.cancelLocationPageCommands(p)
	if s.current() == p {
		cancelResultOpen(s)
		s.workJob.stop()
		s.locateJob.stop()
	}
	s.navigation.remove(p)
	stopPreviewResources(p)
	p.sourceJob.stop()
	p.locationJob.stop()
	p.metadataJob.stop()
	p.stopHistoryWorkers()
	p.referenceJob.stop()
	p.historyJob.stop()
	p.searchReading.job.stop()
	p.detailJob.stop()
	p.statsJob.stop()
	p.fileJob.stop()
	p.treeJob.stop()
}
func (a *App) removeUserCondition(s *session, p *page, key string) {
	a.invokePageCommand("history.condition.remove", "button", s, p, uiCommandArgs{Target: key})
}
func (a *App) userSearchCode(s *session, p *page) {
	a.invokePageCommand("history.search", "button", s, p, uiCommandArgs{Kind: "code", Query: uiText(p.queryText), Regexp: uiBool(p.searchRegexp)})
}

func (a *App) sessionForPage(p *page) *session {
	for _, s := range a.sessions.All() {
		for _, candidate := range s.pages.All() {
			if candidate == p {
				return s
			}
		}
	}
	return nil
}
