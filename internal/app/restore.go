package app

import (
	"maps"
	"slices"
	"xggit/internal/filebodyview"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

type savedPage struct {
	// The live observer may retain scroll while replacing a visible body. Never serialized.
	liveViewport     bool
	Collaboration    collaborationView                        `json:",omitzero"`
	RelatedOrigin    string                                   `json:",omitempty"`
	RequestedQuery   *QueryFailure                            `json:",omitempty"`
	AppliedFilter    *filterState                             `json:",omitempty"`
	ReadingOptions   *workspacesnapshot.AppPageReadingOptions `json:",omitempty"`
	Sidebar          *savedSidebar                            `json:",omitempty"`
	ReferenceMode    string                                   `json:",omitempty"`
	Included, Hidden map[string]bool                          `json:",omitzero"`

	FailedQuery                                      *QueryFailure `json:",omitempty"`
	BlameLine                                        int
	DetailFocus                                      bool
	SearchApplied                                    bool
	LoadedCount                                      int
	AppliedSearch                                    string
	AppliedSearchRegexp                              bool
	Inputs                                           *pageInputs  `json:",omitempty"`
	Reading                                          *pageReading `json:",omitempty"`
	PageID                                           string       `json:",omitempty"`
	ArtifactKind                                     string
	SearchSubset                                     []searchread.Target
	SearchRegexp                                     bool
	DiffContext                                      string
	Notice                                           string
	SearchKind, SearchText                           string
	Selected, OpenDirs                               []string
	TopCommit                                        string
	Path, Title                                      string
	Kind                                             pagekind.Kind
	Query                                            gitread.Query
	Commit                                           string
	Comparison                                       gitread.Comparison
	CurrentPath, SourceRev, Scope, FileFilter        string
	Mode, Preview, Side, Parent, StashPart, BlameRow int
	OnlyFile, FullContext, InfoOpen                  bool
	workspacesnapshot.AppFilesLayout
	SinglePath string `json:",omitempty"`
	workspacesnapshot.AppFilesOrder
	FilesHidden, DetailsHidden, TreeCollapsed bool
	Folds                                     map[string]bool

	OtherFilesMode        *workspacesnapshot.AppFilesModeReading `json:",omitempty"`
	ComparisonOnly        bool                                   `json:",omitempty"`
	ComparisonCompact     bool                                   `json:",omitempty"`
	ComparisonMetadata    bool                                   `json:",omitempty"`
	ComparisonHistoryOpen bool                                   `json:",omitempty"`
	ComparisonCommon      bool                                   `json:",omitempty"`
	ComparisonFileHistory bool                                   `json:",omitempty"`
}

func capturePage(p *page) savedPage {
	if inspection := p.comparisonInspection; inspection != nil {
		v := inspection.saved
		if v.Inputs != nil {
			inputs := *v.Inputs
			inputs.ComparisonFind = p.comparisonFind
			v.Inputs = &inputs
		}
		v.ComparisonCompact = p.comparisonCompact
		v.ComparisonMetadata = p.comparisonMetadata
		v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory = p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory
		return v
	}
	q := p.query
	q.Filters = slices.Clone(p.query.Filters)
	q.Exact = slices.Clone(p.query.Exact)
	q.Tips = slices.Clone(p.query.Tips)
	// Applied query and unsubmitted input drafts are independent.
	q.Skip = p.historyStart

	top := ""
	// A restored background list may never have been drawn: Visible still
	// reports zero (or its old layout), while the logical anchor already moved
	// to keep the saved commit in view after new commits were inserted.
	reading := captureReading(p)
	first := reading.History.Row
	if first >= 0 && first < len(p.graph.Rows) {
		top = p.graph.Rows[first].Commit.OID
	}
	openDirs := slices.Collect(p.openDirs.All())
	if p.filterTreeActive {
		openDirs = append([]string(nil), p.filterTreeOpen...)
	}
	v := savedPage{Collaboration: p.savedCollaborationView(), RelatedOrigin: p.relatedOrigin, RequestedQuery: savedRequestedQuery(p), AppliedFilter: cloneFilterState(p.appliedFilter), ReadingOptions: encodePageReadingOptions(p.readingOptions), Sidebar: capturePageSidebar(p), ReferenceMode: p.referenceMode, Included: cloneFlags(p.included), Hidden: cloneFlags(p.hidden), FailedQuery: failedQuery(p), BlameLine: p.blame.SelectedLine(), DetailFocus: p.detailFocus, DiffContext: p.diffContext, SearchApplied: p.searchReading.index != nil, LoadedCount: len(p.commits), AppliedSearch: p.searchReading.text, AppliedSearchRegexp: p.searchReading.regexp, Inputs: p.savedInputs(), Reading: reading, PageID: p.id, ArtifactKind: p.artifactKind, SearchSubset: slices.Clone(p.searchSubset), SearchRegexp: p.draft.Regexp(), FilesHidden: p.filesHidden, DetailsHidden: p.detailsHidden, TreeCollapsed: p.treeCollapsed, Notice: p.notice, SearchKind: p.draft.Kind(), SearchText: p.savedSearchText(), Selected: slices.Collect(p.selected.All()), OpenDirs: openDirs, TopCommit: top, Path: p.repo.Location(), Title: p.title, Kind: p.kind, Query: q, Commit: p.commit.OID, CurrentPath: p.currentPath, SourceRev: p.sourceRev, Mode: p.mode, Preview: p.preview, Parent: p.parent, StashPart: p.stashPart, BlameRow: p.blame.Row(), OnlyFile: p.onlyFile, FullContext: p.fullContext, InfoOpen: p.infoOpen, Folds: maps.Clone(p.folds)}
	saveTarget(&v, p.persistentTarget())
	v.FileFilter, v.AppFilesLayout, v.AppFilesOrder = p.fileOptions.Saved()
	v.OtherFilesMode = p.savedOtherFilesMode(1 - p.mode)
	v.ComparisonOnly = hasHistory(p) && p.comparisonOnly && p.explicitCommitComparison()
	v.ComparisonCompact = p.comparisonCompact
	v.ComparisonMetadata = p.comparisonMetadata
	v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory = p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory
	if p.detail.next.selected || !detailFileBelongsToSelection(p) {
		v.CurrentPath, v.SourceRev, v.Preview = "", "", 0
		if v.Reading != nil {
			reading := *v.Reading
			reading.Code, reading.Diff = nil, nil
			reading.SourceDigest, reading.DiffDigest = "", ""
			reading.Files = stdwidgets.ListPosition{}
			reading.FilesAnchor = ""
			reading.ImageX, reading.ImageY, reading.InfoX, reading.InfoY = 0, 0, 0, 0
			reading.MarkdownX, reading.MarkdownY = 0, 0
			reading.TOCOpen, reading.TOCFilter = false, ""
			v.Reading = &reading
		}
	}
	return v
}
func applyPageInputs(p *page, v savedPage) {
	p.comparisonInspection = nil
	p.restoreCollaborationView(v.Collaboration)
	p.readingOptions = decodePageReadingOptions(v.ReadingOptions)
	restorePageSidebar(p, v.Sidebar)
	// A legacy commit tab becomes a revision tab when its identity read
	// starts. A checkpoint of the still-dormant tab also needs its range.
	if hasHistory(p) || p.kind == pagekind.Commit && v.Commit != "" {
		h := &p.historyPageState
		h.appliedFilter = cloneFilterState(v.AppliedFilter)
		h.referenceMode = v.ReferenceMode
		if h.referenceMode == "" && p.kind == pagekind.History {
			h.referenceMode = "all"
		}
		h.included, h.hidden = cloneFlags(v.Included), cloneFlags(v.Hidden)
		h.historyStart = v.Query.Skip
		if v.Folds != nil {
			h.folds = maps.Clone(v.Folds)
		}
		h.selected.replace(v.Selected)
	}
	p.detail.clear()
	p.inputsRestored = true
	p.failedQuery = cloneQueryFailure(v.FailedQuery)
	p.relatedOrigin = v.RelatedOrigin
	p.requestedQuery = cloneQueryFailure(v.RequestedQuery)
	if p.requestedQuery != nil && (p.requestedQuery.Status == "interrupted" || p.requestedQuery.Status == "failed") {
		p.failedQuery = cloneQueryFailure(p.requestedQuery)
	}
	p.detailFocus = v.DetailFocus
	if v.PageID != "" {
		p.pageState = p.withID(v.PageID)
	}
	p.notice = v.Notice
	p.diffContext = validDiffContext(v.DiffContext)
	p.artifactKind = v.ArtifactKind
	p.searchSubset = slices.Clone(v.SearchSubset)
	p.filesHidden, p.detailsHidden, p.treeCollapsed = v.FilesHidden, v.DetailsHidden, v.TreeCollapsed
	p.installTarget(v.target())
	p.fileOptions = filelist.Restore(v.FileFilter, v.AppFilesLayout, v.AppFilesOrder)
	p.query = cloneUIQuery(v.Query)
	p.query.Path = savedHistoryPath(v)
	p.draft, p.follow = p.draft.Show(p.query), p.query.Follow
	if v.SearchKind != "" {
		p.draft = p.draft.WithText(v.SearchText).WithKind(v.SearchKind).WithRegexp(v.SearchRegexp)
	}
	p.pageState = p.withMode(v.Mode).withPreview(v.Preview).withOnlyFile(v.OnlyFile).withRevision(v.SourceRev).withPath(v.CurrentPath)
	p.parent = v.Parent
	p.comparisonOnly = hasHistory(p) && v.ComparisonOnly && p.explicitCommitComparison()
	p.comparisonCompact = p.kind == pagekind.Compare && v.ComparisonCompact
	p.comparisonMetadata = v.ComparisonMetadata
	p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
	p.otherFilesMode = nil
	if other := v.OtherFilesMode; other != nil && (other.Mode == 0 || other.Mode == 1) && other.Mode != p.mode {
		p.otherFilesMode = &otherFilesModeReading{comparison: p.Comparison, value: *cloneFilesModeReading(other)}
	}
	p.fullContext, p.infoOpen = v.FullContext, v.InfoOpen
	p.stashPart = v.StashPart
	p.blame.Select(v.BlameRow)
	applyInputs(p, v.Inputs)
	if p.kind == pagekind.Tag {
		p.tag = p.tag.WithName(p.draft.Text())
	}
	p.draft = p.draft.WithFilter(savedFilterDraft(p, v))
	restorePageReading(p, v.Reading)
	// Blame restores its own lines through its content slot. Its
	// path identifies the annotation target, with no file body to await.
	if v.Kind != pagekind.Blame && (v.CurrentPath != "" || v.Kind == pagekind.Artifact) {
		reading := v
		p.reopenAt(&reading)
	}
	p.openDirs.Clear()
	for _, path := range v.OpenDirs {
		p.openDirs.Add(path)
	}
}

// File loading installs defaults first; restore only when the successfully
// loaded payload still has the saved file/version identity and capability.
func mutableReadingRevision(rev string) bool {
	switch rev {
	case "WORKTREE", "INDEX", "STAGE1", "STAGE2", "STAGE3":
		return true
	}
	return false
}
func mutableReadingComparison(comp gitread.Comparison, scope string) bool {
	return scope != "" || comp.Scope != "" || mutableReadingRevision(comp.Old) || mutableReadingRevision(comp.New)
}

// Preserve editable reader controls while dropping coordinates that referred to
// a different text, including the saved search range and the goto return point.
func withoutTextPosition(r stdreader.ReadingState, liveViewport bool) stdreader.ReadingState {
	r.Selections, r.FindScope, r.Folds, r.GoToOrigin = nil, nil, nil, nil
	if !liveViewport {
		r.X, r.Y, r.AnchorLine, r.AnchorOffset = 0, 0, 0, 0
	}
	r.InSelection = false
	return r
}
func restoreReadingPreview(p *page) {
	saved := p.detail.next.reading
	if saved == nil {
		return
	}
	p.dropReading()
	sameRevision := saved.SourceRev == "" || saved.SourceRev == p.sourceRev
	sameLiveTarget := saved.target().SameHeadScopedTarget(p.ReadingTarget)
	if !sameLiveTarget && (saved.Comparison != p.Comparison || !sameRevision) || saved.CurrentPath != p.currentPath || saved.Mode != p.mode || saved.Side != p.Side || saved.Scope != p.Scope || saved.Kind == pagekind.Artifact && (p.kind != pagekind.Artifact || saved.ArtifactKind != p.artifactKind) {
		return
	}
	if v := saved.readingWithPageContext(p); v != nil {
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		sourceDigest, diffDigest := p.bodyDocumentValue().ReadingDigests()
		sourceMatches := sameRevision && (!mutableReadingRevision(p.sourceRev) || sourceDigest != "" && sourceDigest == v.SourceDigest)
		if p.body != nil {
			reading := p.body.Reading()
			if p.hasSource() && v.Code != nil {
				reading.Code = *v.Code
				if !sourceMatches {
					reading.Code = withoutTextPosition(reading.Code, saved.liveViewport)
				}
			}
			if p.hasDiff() && v.Diff != nil {
				reading.Diff = *v.Diff
				if mutableReadingComparison(p.Comparison, p.Scope) && (diffDigest == "" || diffDigest != v.DiffDigest) {
					reading.Diff = stdreader.DiffReadingState{OldActive: v.Diff.OldActive, ExpandUnchanged: v.Diff.ExpandUnchanged}
					if saved.liveViewport {
						reading.Diff.Y = v.Diff.Y
					}
					for i, side := range v.Diff.Sides {
						reading.Diff.Sides[i] = withoutTextPosition(side, saved.liveViewport)
					}
				}
			}
			p.body.Install(reading)
		}
		if p.toc != nil {
			p.diagramModes = validDiagramModes(p, v.DiagramModes)
			if sourceMatches || saved.liveViewport {
				p.toc.scroll.X, p.toc.scroll.Y = v.MarkdownX, v.MarkdownY
			} else {
				p.toc.scroll.X, p.toc.scroll.Y = 0, 0
			}
			p.toc.restoreVersion++
			p.toc.open, p.toc.filter = v.TOCOpen, v.TOCFilter
		}
		p.restoreFilesPosition(v.Files, v.FilesAnchor)
	}
	switch saved.Preview {
	case 0:
		if p.hasDiff() {
			p.pageState = p.withPreview(0)
		}
	case 1:
		if p.hasSource() {
			p.pageState = p.withPreview(1)
		}
	case 2:
		if renderedPreviewAvailable(p) {
			p.pageState = p.withPreview(2)
		}
	}
}

// File reading can arrive after an explicit page context change. Retain the
// file's cursors and revealed ranges, adjusting only the context-driven flag.
func (v *savedPage) readingWithPageContext(p *page) *pageReading {
	reading := v.Reading
	if reading == nil || reading.Diff == nil || p.diffContext == "" ||
		(v.DiffContext == p.diffContext && v.FullContext == p.fullContext) {
		return reading
	}
	updated, diff := *reading, *reading.Diff
	diff.ExpandUnchanged = p.fullContext || p.diffContext == "full"
	updated.Diff = &diff
	return &updated
}

// A file page saved before its first list arrived recorded the path only
// among its inputs.
func savedHistoryPath(v savedPage) string {
	if v.Kind == pagekind.File && v.Query.Path == "" && v.Inputs != nil {
		return v.Inputs.Path
	}
	return v.Query.Path
}

// Older versions could save a path or date that was typed but not applied.
// Offer it in the filter fields, where it takes effect only when submitted.
func savedFilterDraft(p *page, v savedPage) gitread.HistoryFilter {
	draft := p.draft.Filter()
	if v.Inputs == nil || !hasHistory(p) || draft != (gitread.HistoryFilter{}) {
		return draft
	}
	if p.kind != pagekind.File && v.Inputs.Path != v.Query.Path {
		draft.Path = v.Inputs.Path
	}
	if v.Inputs.Since != v.Query.Since {
		draft.Since = v.Inputs.Since
	}
	if v.Inputs.Until != v.Query.Until {
		draft.Until = v.Inputs.Until
	}
	return draft
}

func applyRestoredPageInputs(p *page, v savedPage) {
	live := captureInputs(p)
	detailFocus := p.detailFocus
	if p.inputsRestored {
		v.Collaboration = p.savedCollaborationView()
	}
	applyPageInputs(p, v)
	p.detailFocus = detailFocus
	applyInputs(p, live)
}

func restoreHistoryQuery(s *session, p *page, v savedPage, batch int) gitread.Query {
	q := p.savedHistoryRange(&v).resolve(s, p.repo)
	q.Limit = batch
	return q
}
func restoreHistoryReading(p *page, v savedPage) {
	reading := v.Reading
	if reading == nil {
		return
	}
	if reading.HistoryCursor != "" {
		remapHistoryGraphCursor(p, reading.HistoryCursor)
	}
	p.graphX = reading.GraphX
	p.historyGraphReadingVersion++
	position := reading.History
	if v.TopCommit != "" {
		for i, row := range p.graph.Rows {
			if row.Commit.OID == v.TopCommit {
				position.Row = i
				break
			}
		}
	}
	p.restoreHistoryPosition(position)
}

func restoreCodeSearch(v savedPage) bool {
	return v.Inputs == nil || v.SearchApplied || v.AppliedSearch != ""
}

// Older lazy search pages stored only their submitted query fields. Preserve
// that legacy meaning before adding a separate modern draft descriptor.
func normalizeLegacySearch(v *savedPage) {
	if v.Kind == pagekind.Search && v.Inputs == nil {
		v.AppliedSearch = v.SearchText
		if v.AppliedSearch == "" {
			v.AppliedSearch = v.Query.Text
		}
		v.SearchApplied = v.AppliedSearch != ""
	}
}
