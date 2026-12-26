// Cross-feature coordination. Project page reports without advancing any reader.
package app

import (
	"maps"
	"sort"
	"xggit/internal/feature/cli"
	"xggit/internal/pagekind"
)

func summarizePageWorkspace(f *pageSummary) {
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.ID = p.id
	page.Kind = string(p.kind)
	page.Title = p.title
	page.Worktree = p.repo.Path
	page.Active = p == s.current()
	page.RefreshPending = p.refreshPending
	page.ExternalDirty = p.externalDirty
	page.RelatedOrigin = p.relatedOrigin
	page.PrimaryReady = primaryPageReady(p)
}

func summarizePageDiscussion(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.Collaboration = p.collaborationValue()
}

func summarizePageOptions(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.RequestedQuery = cloneQueryFailure(p.requestedQuery)
	page.EffectiveOptions = a.effectiveReadingOptions(p)
}

func summarizePageSidebar(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.Sidebar = a.pageSidebarState(s, p, f.repository.refs)
	page.ReferenceScope = pageReferenceScopeState(p)
}

func summarizePagePreview(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.PreviewResourceRead = p.previewResources.ID()
	page.PreviewResourceError = p.previewResourceError
}

func summarizePageHistory(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.Graph = historyGraphState(p)
	page.HistoryColumns = a.historyColumnsState(p)
	page.HistoryWindow = historyWindow(p)
	page.HistorySearch = historySearchState(s, p)
	page.OnlyFile = p.onlyFile
	page.Follow = p.timeline.Follow()
	page.Commit = p.commit.OID
	page.LoadedCommits = p.timeline.Len()
	page.More = p.timeline.More()
}

func summarizePageFiles(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.FilesColumns = a.filesColumnsState(p)
	page.LoadedFiles = p.files.Len()
	page.FilesVisible = !p.filesHidden
	page.TreeCollapsed = p.files.Collapsed()
}

func summarizePageReading(f *pageSummary) {
	p := f.target.page
	page := f.state
	reading := readingValue(p)
	page.Reading = &reading
	page.AvailableFileSides = availableFileSides(p)
	page.AvailableFileViews = availableReadingViews(p)
}

func summarizePageBody(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	fileMode := "diff"
	if p.preview == 1 {
		fileMode = "source"
	}
	if p.preview == 2 {
		fileMode = "preview"
	}
	content := f.frame.readerContent
	if p != f.frame.readerPage {
		content = a.contentUIState(p)
	} else {
		f.frame.readerPage = nil
	}
	page.ImageZoom = p.fileBody.Zoom()
	page.ImageFit = p.fileBody.Fit()
	page.Markdown = markdownUIState(p)
	page.Content = content
	page.Diff = a.diffUIState(p)
	page.File = p.currentPath
	page.FileMode = fileMode
}

func summarizePageQueries(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.AppliedCodeQuery = appliedCodeQueryState(p)
	page.FailedQuery = queryFailureState(p)
	page.SearchColumns = a.searchColumnsState(p)
}

func summarizePageBlame(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.BlameColumns = a.blameColumnsState(p)
	page.BlameNavigation = a.blameNavigationState(p)
	page.ResultNavigation = resultNavigationState(p)
}

func summarizePageFolders(f *pageSummary) {
	p := f.target.page
	page := f.state
	directories := []string{}
	for dir := range p.files.OpenFolders() {
		directories = append(directories, dir)
	}
	sort.Strings(directories)

	page.ExpandedDirectories = directories
}

func summarizePageDetail(f *pageSummary) {
	s := f.target.owner
	p := f.target.page
	page := f.state
	detailMode := "changes"
	if p.mode == 1 {
		detailMode = "tree"
	}
	pendingMode := ""
	if p.detail.next.mode != nil {
		pendingMode = "changes"
		if *p.detail.next.mode == 1 {
			pendingMode = "tree"
		}
	}

	page.InfoOpen = p.info.Info()
	page.PendingDetailMode = pendingMode
	page.DetailFocused = p.info.Focused()
	page.DetailMode = detailMode
	page.ContentMessage = p.info.Notice()
	page.DetailsVisible = !p.info.Hidden()
	page.DetailsAvailable = !s.unavailable.Present() && detailsPanelAvailable(p)
}

func summarizePageSelection(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.Comparison = p.Comparison
	page.Scope = p.Scope
	page.WorkingCounts = maps.Clone(p.visibleWorkingCounts())
	page.Draft = captureInputs(p)
}

func summarizePageLoading(f *pageSummary) {
	p := f.target.page
	page := f.state
	pending := p.restorePending()
	page.HistoryState = cli.LoadState(p.primaryJob, p.timeline.Loaded() || p.blame.Lines() != nil || p.search.Shown() || tagShown(p), pending)
	page.DetailState = cli.LoadState(p.detailJob, p.files.Loaded(), pending)
	page.FileState = cli.LoadState(p.fileJob, p.hasSource() || p.hasDiff() || p.hasImage() || p.md != nil || p.fileBody.Loaded(), pending)
	page.TreeState = cli.LoadState(p.treeJob, p.files.Directory() != nil || p.files.Loaded(), pending)
	if p.fileBody.Large() && !p.fileJob.Busy && p.fileJob.Err == "" {
		page.FileState = "deferred"
	}
}

func summarizePageFileRequest(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.FileRequest = a.fileRequestState(s, p)
	page.FilesView = a.filesPage(p).Summary()
}

func summarizePageRevision(f *pageSummary) {
	p := f.target.page
	page := f.state
	if p.kind == pagekind.File && p.timeline.TipCount() == 1 {
		page.FileHistoryStart = p.timeline.Tip(0)
	}
	if p.kind == pagekind.Blame {
		page.BlameRevision = p.sourceRev
	}
}

func summarizePageCompare(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.ComparisonOptions = comparisonOptions(p)
}

func summarizePageDirectories(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.DirectoryRead = a.folderReadState(p)

	page.DirectoryReadPaused = p.files.Reading().Paused
	page.FileDirectories = p.files.Folders()
	page.FileDirectoryCount = p.files.Tree().FolderCount()
	page.FileDirectoriesOmitted = page.FileDirectoryCount - len(page.FileDirectories)
	if readingPage(p) {
		page.FileTreeToken = fileTreeToken(p)
	}
}

func summarizePageTag(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.Tag = tagUIState(p)
}

func summarizePageCollections(f *pageSummary) {
	p := f.target.page
	page := f.state
	queryKey, selectionKey := p.observation.fingerprints(p)
	f.collections = pageCollections{Query: queryKey, Selected: selectionKey}
	if hasHistory(p) {
		populateHistoryReadingState(page, p)
	}
}

func summarizePageComments(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.WorkingComments = a.workingCommentsUIState(s, p, false)
}

func summarizePageSplits(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	if p.kind == pagekind.Search {
		page.SearchSplitPercent = a.layoutSize("search-results", p)
	}
	if p.kind == pagekind.Todo {
		page.Collaboration.Split = a.tabLayouts[p.kind].PaneSplit
	}
	if readingPage(p) {
		page.DiffSplitPercent = a.layoutSize("diff-sides", p)
		page.CommitInfoHeight = a.layoutSize("commit-info", p)
	}
}
