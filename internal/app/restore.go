package app

import "xggit/internal/stdreader"

import "xggit/internal/stdwidgets"

import (
	"maps"
	"slices"
	"xggit/internal/filebodyview"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/searchread"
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
	Path, Title, Kind                                string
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
	v := savedPage{Collaboration: p.savedCollaborationView(), RelatedOrigin: p.relatedOrigin, RequestedQuery: savedRequestedQuery(p), AppliedFilter: cloneFilterState(p.appliedFilter), ReadingOptions: encodePageReadingOptions(p.readingOptions), Sidebar: capturePageSidebar(p), ReferenceMode: p.referenceMode, Included: cloneFlags(p.included), Hidden: cloneFlags(p.hidden), FailedQuery: failedQuery(p), BlameLine: selectedBlameLine(p), DetailFocus: p.detailFocus, DiffContext: p.diffContext, SearchApplied: p.searchReading.index != nil, LoadedCount: len(p.commits), AppliedSearch: p.searchReading.text, AppliedSearchRegexp: p.searchReading.regexp, Inputs: captureInputs(p), Reading: reading, PageID: p.id, ArtifactKind: p.artifactKind, SearchSubset: slices.Clone(p.searchSubset), SearchRegexp: p.searchRegexp, FilesHidden: p.filesHidden, DetailsHidden: p.detailsHidden, TreeCollapsed: p.treeCollapsed, Notice: p.notice, SearchKind: p.queryKind, SearchText: p.queryText, Selected: slices.Collect(p.selected.All()), OpenDirs: openDirs, TopCommit: top, Path: p.repo.Location(), Title: p.title, Kind: p.kind, Query: q, Commit: p.commit.OID, CurrentPath: p.currentPath, SourceRev: p.sourceRev, Mode: p.mode, Preview: p.preview, Parent: p.parent, StashPart: p.stashPart, BlameRow: p.blameRow(), OnlyFile: p.onlyFile, FullContext: p.fullContext, InfoOpen: p.infoOpen, Folds: maps.Clone(p.folds)}
	p.persistentTarget().save(&v)
	v.FileFilter, v.AppFilesLayout, v.AppFilesOrder = p.fileOptions.Saved()
	v.OtherFilesMode = p.savedOtherFilesMode(1 - p.mode)
	v.ComparisonOnly = hasHistory(p) && p.comparisonOnly && p.explicitCommitComparison()
	v.ComparisonCompact = p.comparisonCompact
	v.ComparisonMetadata = p.comparisonMetadata
	v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory = p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory
	if p.selectionPending || !detailFileBelongsToSelection(p) {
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
	if hasHistory(p) || p.kind == "commit" && v.Commit != "" {
		h := &p.historyPageState
		h.appliedFilter = cloneFilterState(v.AppliedFilter)
		h.referenceMode = v.ReferenceMode
		if h.referenceMode == "" && p.kind == "history" {
			h.referenceMode = "all"
		}
		h.included, h.hidden = cloneFlags(v.Included), cloneFlags(v.Hidden)
		h.historyStart = v.Query.Skip
		if v.Folds != nil {
			h.folds = maps.Clone(v.Folds)
		}
		h.selected.replace(v.Selected)
	}
	p.selectionPending = false
	p.pendingDetailMode = nil
	p.pendingFileSide = nil
	p.inputsRestored = true
	p.failedQuery = cloneQueryFailure(v.FailedQuery)
	p.relatedOrigin = v.RelatedOrigin
	p.requestedQuery = cloneQueryFailure(v.RequestedQuery)
	if p.requestedQuery != nil && (p.requestedQuery.Status == "interrupted" || p.requestedQuery.Status == "failed") {
		p.failedQuery = cloneQueryFailure(p.requestedQuery)
	}
	p.detailFocus = v.DetailFocus
	if v.PageID != "" {
		p.id = v.PageID
	}
	p.notice = v.Notice
	p.diffContext = validDiffContext(v.DiffContext)
	p.artifactKind = v.ArtifactKind
	p.searchSubset = slices.Clone(v.SearchSubset)
	p.filesHidden, p.detailsHidden, p.treeCollapsed = v.FilesHidden, v.DetailsHidden, v.TreeCollapsed
	p.installTarget(v.target())
	p.fileOptions = filelist.Restore(v.FileFilter, v.AppFilesLayout, v.AppFilesOrder)
	p.searchRegexp = v.Query.Regexp
	p.query = cloneUIQuery(v.Query)
	p.historyFilters = slices.Clone(v.Query.Filters)
	p.queryText, p.queryKind, p.queryPath, p.since, p.until, p.follow = v.Query.Text, v.Query.Kind, v.Query.Path, v.Query.Since, v.Query.Until, v.Query.Follow
	if v.SearchKind != "" {
		p.queryKind, p.queryText = v.SearchKind, v.SearchText
		p.searchRegexp = v.SearchRegexp
	}
	p.mode, p.preview, p.parent = v.Mode, v.Preview, v.Parent
	p.comparisonOnly = hasHistory(p) && v.ComparisonOnly && p.explicitCommitComparison()
	p.comparisonCompact = p.kind == "compare" && v.ComparisonCompact
	p.comparisonMetadata = v.ComparisonMetadata
	p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
	p.otherFilesMode = nil
	if other := v.OtherFilesMode; other != nil && (other.Mode == 0 || other.Mode == 1) && other.Mode != p.mode {
		p.otherFilesMode = &otherFilesModeReading{comparison: p.comparison, value: *cloneFilesModeReading(other)}
	}
	p.onlyFile, p.fullContext, p.infoOpen = v.OnlyFile, v.FullContext, v.InfoOpen
	p.sourceRev, p.currentPath = v.SourceRev, v.CurrentPath
	p.stashPart = v.StashPart
	p.selectBlameRow(v.BlameRow)
	applyInputs(p, v.Inputs)
	restorePageReading(p, v.Reading)
	p.restoreFile = v.CurrentPath
	p.restoreReading = nil
	// Blame restores its own lines through its content slot. Its
	// path identifies the annotation target, with no file body to await.
	if v.Kind == "blame" {
		p.restoreFile = ""
	} else if v.CurrentPath != "" || v.Kind == "artifact" {
		reading := v
		p.restoreReading = &reading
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
	saved := p.restoreReading
	if saved == nil {
		return
	}
	p.restoreReading = nil
	sameRevision := saved.SourceRev == "" || saved.SourceRev == p.sourceRev
	sameLiveTarget := saved.target().sameHeadScopedTarget(p.readingTarget)
	if !sameLiveTarget && (saved.Comparison != p.comparison || !sameRevision) || saved.CurrentPath != p.currentPath || saved.Mode != p.mode || saved.Side != p.side || saved.Scope != p.scope || saved.Kind == "artifact" && (p.kind != "artifact" || saved.ArtifactKind != p.artifactKind) {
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
				if mutableReadingComparison(p.comparison, p.scope) && (diffDigest == "" || diffDigest != v.DiffDigest) {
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
			p.preview = 0
		}
	case 1:
		if p.hasSource() {
			p.preview = 1
		}
	case 2:
		if renderedPreviewAvailable(p) {
			p.preview = 2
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
	if v.Kind == "search" && v.Inputs == nil {
		v.AppliedSearch = v.SearchText
		if v.AppliedSearch == "" {
			v.AppliedSearch = v.Query.Text
		}
		v.SearchApplied = v.AppliedSearch != ""
	}
}

// awaitRestore replaces what a page shows with a saved reading that has yet to
// be read. Nothing starts until the page is in front or a command asks.
func (p *page) awaitRestore(saved *savedPage) {
	p.restore, p.restoreIdentity, p.restoreDetail = nil, nil, nil
	if p.kind == "blame" {
		p.awaitBlame(*saved)
		return
	}
	p.restore = saved
}

// restoreParked reports a saved reading whose read has not started.
func (p *page) restoreParked() bool {
	_, waiting := p.blameRestore()
	return p.restore != nil || waiting && p.blame.phase == slotParked
}

// restoring reports a saved reading being read, or whose read ended without a result.
func (p *page) restoring() bool {
	_, waiting := p.blameRestore()
	return p.restoreIdentity != nil || waiting && p.blame.phase != slotParked
}
func (p *page) restorePending() bool { return p.restoreParked() || p.restoring() }

func (p *page) restoreLocation() string {
	if p.restore != nil {
		return p.restore.Path
	}
	if p.restoreIdentity != nil {
		return p.restoreIdentity.Path
	}
	next, _ := p.blameRestore()
	return next.Location
}

// restoreSnapshot returns the saved reading a page still waits for.
func (p *page) restoreSnapshot() *savedPage {
	if p.restore != nil {
		return p.restore
	}
	if p.restoreIdentity != nil {
		return p.restoreIdentity
	}
	if _, waiting := p.blameRestore(); waiting {
		v := pageSnapshot(p)
		return &v
	}
	return nil
}
