package app

// Cross-feature coordination. Coordinate the operation store lifetime and observation with
// application state.

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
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
		stars := a.prefs.Stars[s.repo.Identity()]
		if len(stars) <= 128 {
			for _, star := range stars {
				state.Stars = append(state.Stars, operations.Favorite(star))
			}
		} else {
			state.Complete = false
		}
		p := s.current()
		if len(target) > 0 {
			p = target[0]
		}
		if p != nil {
			if p.timeline.IncludedCount() > 256 {
				state.Complete = false
			} else {
				for key, on := range p.timeline.Included() {
					if on {
						state.Included = append(state.Included, key)
					}
				}
			}
			sort.Strings(state.Included)
			if p.timeline.HiddenCountRefs() > 256 {
				state.Complete = false
			} else {
				for key, on := range p.timeline.Hidden() {
					if on {
						state.Hidden = append(state.Hidden, key)
					}
				}
			}
			sort.Strings(state.Hidden)
			state.PageID = p.id
			// Capture inputs/identities only. Never copy commit caches, graph, diff or file contents.
			q := p.timeline.Query()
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
			v := savedPage{PageID: p.id, Title: p.title, Kind: p.kind, Path: p.repo.Location(), Query: state.AppliedQuery, Commit: p.commit.OID, Comparison: p.Comparison, CurrentPath: p.currentPath, SourceRev: p.sourceRev, Scope: p.Scope, Mode: p.mode, Preview: p.preview, Side: p.Side, Parent: p.info.Parent(), OnlyFile: p.onlyFile, FullContext: p.fileBody.Full(), SearchText: p.savedSearchText(), SearchKind: p.timeline.Draft().Kind(), SearchRegexp: p.timeline.Draft().Regexp(), ArtifactKind: p.fileBody.ArtifactKind()}
			v.Query.Text, v.Query.Kind, v.Query.Regexp = shownHistorySearch(p)
			for _, field := range []*string{&state.AppliedQuery.Text, &v.Query.Text, &v.SearchText} {
				if len(*field) > 4096 {
					*field = (*field)[:4096]
					state.Complete = false
				}
			}
			v.InfoOpen = p.info.Info()
			v.FileFilter, v.AppFilesLayout, v.AppFilesOrder = p.files.Options().Saved()
			v.FilesHidden = p.files.Hidden()
			v.DetailsHidden = p.info.Hidden()
			v.TreeCollapsed = p.files.Collapsed()
			v.StashPart = p.info.Part()
			v.BlameRow = p.blame.Row()
			v.SearchSubset = p.search.Subset()
			v.Folds = p.timeline.Folds()
			if p.timeline.Selected().Len() <= 256 {
				for id := range p.timeline.Selected().All() {
					v.Selected = append(v.Selected, id)
				}
			} else {
				state.Complete = false
			}
			for dir := range p.files.OpenFolders() {
				if len(v.OpenDirs) >= 256 {
					state.Complete = false
					break
				}
				v.OpenDirs = append(v.OpenDirs, dir)
			}
			if p.restorePending() {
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
