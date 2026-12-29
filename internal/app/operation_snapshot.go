package app

// Cross-feature coordination. Coordinate the operation store lifetime and observation with
// application state.

import (
	"context"
	"path/filepath"
	"time"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"
)

func (a *App) operationStore() *operation.Store {
	if a.actions == nil {
		a.actions = operation.New()
		a.actions.SetEnabled(!a.prefs.OperationsDisabled)
	}
	return a.actions
}
func (a *App) operationState(s *session, target ...*page) []byte {
	state := operations.Snapshot[savedPage]{Version: 1, Complete: true}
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
		state.SetFavorites(a.prefs.Stars[s.repo.Identity()])
		p := s.current()
		if len(target) > 0 {
			p = target[0]
		}
		if p != nil {
			state.Included = state.References(p.timeline.IncludedCount(), p.timeline.Included)
			state.Hidden = state.References(p.timeline.HiddenCountRefs(), p.timeline.Hidden)
			state.PageID = p.ID()
			// Only active inputs and identities enter the record.
			state.AppliedQuery = state.BoundedQuery(p.timeline.LimitedQuery)
			v := savedPage{PageID: p.ID(), Title: p.Title(), Kind: p.Kind(), Path: p.repo.Location(), Query: state.AppliedQuery, Commit: p.CommitID(), Comparison: p.Comparison(), CurrentPath: p.CurrentPath(), SourceRev: p.SourceRevision(), Scope: p.Scope(), Mode: p.Mode(), Preview: p.Preview(), Side: p.Side(), Parent: p.info.Parent(), OnlyFile: p.OnlyFile(), FullContext: p.fileBody.Full(), SearchText: p.savedSearchText(), SearchKind: p.timeline.Draft().Kind(), SearchRegexp: p.timeline.Draft().Regexp(), ArtifactKind: p.fileBody.ArtifactKind()}
			v.Query.Text, v.Query.Kind, v.Query.Regexp = p.timeline.ShownSearch()
			state.LimitText(&state.AppliedQuery.Text, &v.Query.Text, &v.SearchText)
			v.InfoOpen = p.info.Info()
			v.FileFilter, v.AppFilesLayout, v.AppFilesOrder = p.files.Options().Saved()
			v.FilesHidden = p.files.Hidden()
			v.DetailsHidden = p.info.Hidden()
			v.TreeCollapsed = p.files.Collapsed()
			v.StashPart = p.info.Part()
			v.BlameRow = p.blame.Row()
			v.SearchSubset = p.search.Subset()
			v.Folds = p.timeline.Folds()
			selection := p.timeline.Selected()
			v.Selected = state.Selection(selection.Len(), selection.All())
			v.OpenDirs = state.Folders(p.files.OpenFolders())
			if p.restorePending() {
				v = pageSnapshot(p)
			}
			v.PageID = p.ID()
			v.Query = state.BoundedQuery(v.Query.LimitLists)
			state.LimitPage(&v.SearchSubset, &v.Selected, &v.OpenDirs, &v.Folds)
			state.LimitText(&v.Query.Text, &v.SearchText, &v.Notice)
			state.Page = &v
		}
	}
	return state.Encode()
}

func (a *App) startOperationStore(path string) {
	if path != "" {
		a.actions = operation.Open(filepath.Join(filepath.Dir(path), "operations"))
	} else {
		a.actions = operation.New()
	}
	a.actions.SetEnabled(!a.prefs.OperationsDisabled)
}

func (a *App) closeOperationStore() {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	a.actions.Close(ctx)
}
