package history

import (
	"context"
	"maps"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Read is prepared from the applied window before dispatch. No worker
// closes over a page, its selection, or the live execution.
type Read struct {
	repo            *gitread.Repo
	request         historyread.WindowRequest
	selected        string
	expansion       *historyread.PendingWindow
	windows         *historyread.BranchWindows
	loaded          *historyread.LoadedFilter
	progress        *gitread.HistoryProgress
	first, remember bool
	stamp           string
}

// Options describe this traversal. The branch cache and indexes follow the
// repository lifetime and are supplied by the application.
type Options struct {
	Index                                                         *gitread.HistoryIndex
	Binding                                                       *gitread.Binding
	Expansion                                                     *historyread.PendingWindow
	Windows                                                       *historyread.BranchWindows
	Loaded                                                        *historyread.LoadedFilter
	Selected                                                      string
	More, Advance, External, Saved, Dirty, Search, Opening, Large bool
	IncludePrefix                                                 bool
}

func (s State) PrepareRead(repo *gitread.Repo, req historyread.WindowRequest, v Options) Read {
	// The caller keeps its request for the publication guard. A worker
	// cannot observe subsequent edits to filters, anchors or merge choices.
	req.Query = cloneQuery(req.Query)
	req.Anchors = slices.Clone(req.Anchors)
	req.Folds = maps.Clone(req.Folds)
	if v.IncludePrefix {
		req.Prefix = s.commits
	} else {
		req.Prefix = detachedCommits(req.Prefix)
	}
	windows, large, opening := v.Windows, v.Large, v.Opening
	fresh := !v.More && !v.Advance && !v.External && !v.Saved
	req.Compact = repo.Endpoint.Host != "" || large
	// A newly opened repository can have a deep history with very few refs.
	// Let the first traversal decide while keeping small full-text windows.
	req.CompactLarge = !req.Compact && opening && !v.More && req.Query.BranchTraversal() && !req.Query.Follow
	// Published history, including the navigation trail, is replaced as a unit.
	req.ShareCommits = true
	if req.Compact && v.Expansion == nil && v.Index.CanReuseSummaries(repo, v.Binding) {
		req.Previous = s.Previous()
	}
	remoteFirst := !v.More && !v.Advance && !v.External && req.CanStartRemote(repo)
	first := remoteFirst || fresh && (large || req.CompactLarge) && (windows != nil || opening) && req.CanStage(repo)
	var loaded *historyread.LoadedFilter
	if fresh && !v.Dirty && v.Search {
		loaded = v.Loaded
	}
	rememberLoaded := (fresh || v.Expansion != nil || v.Saved && !v.External) && req.Query.BranchTraversal() && !req.Query.Follow
	var paginationStamp string
	if v.More && v.Expansion == nil && !v.Dirty && s.Start() == 0 {
		paginationStamp = v.Loaded.PaginationStamp(repo, req.Index)
	}
	progress := gitread.NewHistoryProgress(len(req.Query.Terms()))

	return Read{repo: repo, request: req, selected: v.Selected, expansion: v.Expansion, windows: windows, loaded: loaded, progress: progress, first: first, remember: rememberLoaded, stamp: paginationStamp}
}
func (v Read) Progress() *gitread.HistoryProgress   { return v.progress }
func (v Read) Previous() historyread.PreviousWindow { return v.request.Previous }

func (v Read) Load(ctx context.Context) (historyread.WindowResult, *historyread.PendingWindow, *historyread.LoadedFilter, error) {
	ctx = v.progress.WithContext(ctx)
	var data historyread.WindowResult
	var err error
	var next *historyread.PendingWindow
	var remembered *historyread.LoadedFilter
	var stamp string
	if cached, ok := v.loaded.Read(ctx, v.repo, v.request); ok {
		data, remembered = cached, v.loaded
	} else {
		if v.remember && !v.request.Compact {
			stamp = v.repo.LoadedHistoryStamp(ctx)
		}
		if v.expansion != nil {
			data, next, err = v.expansion.Advance(ctx, v.repo, v.request)
		} else if v.first {
			data, next, err = v.windows.First(ctx, v.repo, v.request, v.selected)
		} else if v.windows != nil {
			data, err = v.windows.Read(ctx, v.repo, v.request)
		} else {
			data, err = historyread.ReadWindow(ctx, v.repo, v.request)
		}
		if err == nil && next == nil {
			if v.stamp != "" {
				base := data
				base.Start = 0 // The new window already includes the installed prefix.
				remembered = historyread.RememberLoadedFilter(ctx, v.repo, v.stamp, v.request, base)
			} else {
				remembered = historyread.RememberLoadedFilter(ctx, v.repo, stamp, v.request, data)
			}
		}
	}
	return data, next, remembered, err
}

func (s State) Installed(q gitread.Query, applied Filter, started historyread.Draft) State {
	s.draft = s.draft.Follow(started, s.query, q)
	return s.WithQuery(q).WithAppliedFilter(&applied)
}

// Published installs the completed window without changing the independent
// inputs or the scroll position that may have moved during the read.
func (s State) Published(v historyread.WindowResult) State {
	s = s.Accept(v.Commits, v.Graph)
	s.canFold, s.more = v.Foldable, v.More
	return s
}
