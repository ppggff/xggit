package app

import (
	"maps"
	"slices"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/body"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/files"
	"xggit/internal/feature/search"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

type savedBlameLine = blame.SavedSelection
type savedSearch = search.SavedQuery
type savedComparison = compare.Saved

type savedPage struct {
	savedBlameLine
	savedSearch
	savedComparison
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

	FailedQuery                               *QueryFailure `json:",omitempty"`
	DetailFocus                               bool
	LoadedCount                               int
	Inputs                                    *pageInputs  `json:",omitempty"`
	Reading                                   *pageReading `json:",omitempty"`
	PageID                                    string       `json:",omitempty"`
	ArtifactKind                              string
	SearchRegexp                              bool
	DiffContext                               string
	Notice                                    string
	SearchKind, SearchText                    string
	Selected, OpenDirs                        []string
	TopCommit                                 string
	Path, Title                               string
	Kind                                      pagekind.Kind
	Query                                     gitread.Query
	Commit                                    string
	Comparison                                gitread.Comparison
	CurrentPath, SourceRev, Scope, FileFilter string
	Mode, Preview, Side, Parent, StashPart    int
	OnlyFile, FullContext, InfoOpen           bool
	workspacesnapshot.AppFilesLayout
	SinglePath string `json:",omitempty"`
	workspacesnapshot.AppFilesOrder
	FilesHidden, DetailsHidden, TreeCollapsed bool
	Folds                                     map[string]bool

	OtherFilesMode *workspacesnapshot.AppFilesModeReading `json:",omitempty"`
}

// The original flat record interleaves the file options with the reading
// target. Keep its field order when converting the feature's portion.
func (v *savedPage) savedFiles() files.Saved {
	return files.Saved{OpenDirs: v.OpenDirs, FileFilter: v.FileFilter, AppFilesLayout: v.AppFilesLayout,
		AppFilesOrder: v.AppFilesOrder, TreeCollapsed: v.TreeCollapsed, OtherFilesMode: v.OtherFilesMode}
}

func (v *savedPage) setSavedFiles(list files.Saved) {
	v.OpenDirs, v.FileFilter, v.AppFilesLayout = list.OpenDirs, list.FileFilter, list.AppFilesLayout
	v.AppFilesOrder, v.TreeCollapsed, v.OtherFilesMode = list.AppFilesOrder, list.TreeCollapsed, list.OtherFilesMode
}

func capturePage(p *page) savedPage {
	if p.compare.Visiting() {
		v := *p.compared
		if v.Inputs != nil {
			inputs := *v.Inputs
			inputs.savedComparisonInputs = p.compare.Inputs().Save()
			v.Inputs = &inputs
		}
		// The commits that are listed belong to what was shown before the visit.
		only := v.ComparisonOnly
		v.savedComparison = p.comparison().Save()
		v.ComparisonOnly = only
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
	bodyState := p.fileBody.Save()
	info := p.info.Save()
	v := savedPage{Collaboration: p.savedCollaborationView(), RelatedOrigin: p.relatedOrigin, RequestedQuery: savedRequestedQuery(p), AppliedFilter: cloneFilterState(p.appliedFilter), ReadingOptions: encodePageReadingOptions(p.readingOptions), Sidebar: capturePageSidebar(p), ReferenceMode: p.referenceMode, Included: cloneFlags(p.included), Hidden: cloneFlags(p.hidden), FailedQuery: failedQuery(p), savedBlameLine: p.blame.Selection().Save(), savedSearch: p.search.Applied().Save(), DetailFocus: info.DetailFocus, DiffContext: bodyState.DiffContext, LoadedCount: len(p.commits), Inputs: p.savedInputs(), Reading: reading, PageID: p.id, ArtifactKind: bodyState.ArtifactKind, SearchRegexp: p.draft.Regexp(), FilesHidden: p.filesHidden, DetailsHidden: info.DetailsHidden, Notice: p.notice, SearchKind: p.draft.Kind(), SearchText: p.savedSearchText(), Selected: slices.Collect(p.selected.All()), TopCommit: top, Path: p.repo.Location(), Title: p.title, Kind: p.kind, Query: q, Commit: p.commit.OID, CurrentPath: p.currentPath, SourceRev: p.sourceRev, Mode: p.mode, Preview: p.preview, Parent: info.Parent, StashPart: info.StashPart, OnlyFile: p.onlyFile, FullContext: bodyState.FullContext, InfoOpen: info.InfoOpen, Folds: maps.Clone(p.folds)}
	saveTarget(&v, p.persistentTarget())
	list := p.files.Save()
	list.OtherFilesMode = p.files.Left(1-p.mode, p.Comparison)
	v.setSavedFiles(list)
	v.savedComparison = p.comparison().Save()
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
	p.endVisit()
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
		h.selected.Replace(v.Selected)
	}
	p.detail.clear()
	p.inputsRestored = true
	p.failedQuery = cloneQueryFailure(v.FailedQuery)
	p.relatedOrigin = v.RelatedOrigin
	p.requestedQuery = cloneQueryFailure(v.RequestedQuery)
	if p.requestedQuery != nil && (p.requestedQuery.Status == "interrupted" || p.requestedQuery.Status == "failed") {
		p.failedQuery = cloneQueryFailure(p.requestedQuery)
	}
	p.info = p.info.Restored(detail.Saved{DetailFocus: v.DetailFocus, Parent: v.Parent, StashPart: v.StashPart, InfoOpen: v.InfoOpen, DetailsHidden: v.DetailsHidden})
	if v.PageID != "" {
		p.pageState = p.withID(v.PageID)
	}
	p.notice = v.Notice
	p.fileBody = p.fileBody.Restored(body.Saved{ArtifactKind: v.ArtifactKind, DiffContext: v.DiffContext, FullContext: v.FullContext})
	p.search = p.search.Within(v.SearchSubset)
	p.filesHidden = v.FilesHidden
	p.installTarget(v.target())
	p.query = cloneUIQuery(v.Query)
	p.query.Path = savedHistoryPath(v)
	p.draft, p.follow = p.draft.Show(p.query), p.query.Follow
	if v.SearchKind != "" {
		p.draft = p.draft.WithText(v.SearchText).WithKind(v.SearchKind).WithRegexp(v.SearchRegexp)
	}
	p.pageState = p.withMode(v.Mode).withPreview(v.Preview).withOnlyFile(v.OnlyFile).withRevision(v.SourceRev).withPath(v.CurrentPath)

	p.compare = p.comparison().Restored(v.savedComparison)
	list := v.savedFiles()
	if list.OtherFilesMode != nil && list.OtherFilesMode.Mode == p.mode {
		list.OtherFilesMode = nil
	}
	p.files = p.files.Restored(list, p.Comparison)

	p.blame = p.blame.WithSelection(blame.RestoreSelection(v.savedBlameLine))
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
}

// File loading installs defaults first; restore only when the successfully
// loaded payload still has the saved file/version identity and capability.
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
	if !sameLiveTarget && (saved.Comparison != p.Comparison || !sameRevision) || saved.CurrentPath != p.currentPath || saved.Mode != p.mode || saved.Side != p.Side || saved.Scope != p.Scope || saved.Kind == pagekind.Artifact && (p.kind != pagekind.Artifact || saved.ArtifactKind != p.fileBody.ArtifactKind()) {
		return
	}
	if v := saved.readingWithPageContext(p); v != nil {
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		sourceDigest, diffDigest := p.bodyDocumentValue().ReadingDigests()
		sourceMatches := sameRevision && (!readtarget.Mutable(p.sourceRev) || sourceDigest != "" && sourceDigest == v.SourceDigest)
		if p.fileBody.Model() != nil {
			reading := p.fileBody.Reading()
			if p.hasSource() && v.Code != nil {
				reading.Code = *v.Code
				if !sourceMatches {
					reading.Code = withoutTextPosition(reading.Code, saved.liveViewport)
				}
			}
			if p.hasDiff() && v.Diff != nil {
				reading.Diff = *v.Diff
				if readtarget.MutableComparison(p.Comparison, p.Scope) && (diffDigest == "" || diffDigest != v.DiffDigest) {
					reading.Diff = stdreader.DiffReadingState{OldActive: v.Diff.OldActive, ExpandUnchanged: v.Diff.ExpandUnchanged}
					if saved.liveViewport {
						reading.Diff.Y = v.Diff.Y
					}
					for i, side := range v.Diff.Sides {
						reading.Diff.Sides[i] = withoutTextPosition(side, saved.liveViewport)
					}
				}
			}
			p.fileBody = p.fileBody.WithReading(reading)
		}
		if p.fileBody.Outline() != nil {
			x, y := v.MarkdownX, v.MarkdownY
			if !sourceMatches && !saved.liveViewport {
				x, y = 0, 0
			}
			p.fileBody = p.fileBody.RestoredPanel(v.TOCOpen, v.TOCFilter, x, y, v.DiagramModes)
		}
		p.files = p.files.MovedTo(v.Files, v.FilesAnchor)
	}
	switch saved.Preview {
	case 0:
		if p.hasDiff() {
			p.installPreview(0)
		}
	case 1:
		if p.hasSource() {
			p.installPreview(1)
		}
	case 2:
		if renderedPreviewAvailable(p) {
			p.installPreview(2)
		}
	}
}

// File reading can arrive after an explicit page context change. Retain the
// file's cursors and revealed ranges, adjusting only the context-driven flag.
func (v *savedPage) readingWithPageContext(p *page) *pageReading {
	reading := v.Reading
	if reading == nil || reading.Diff == nil || p.fileBody.Context() == "" ||
		(v.DiffContext == p.fileBody.Context() && v.FullContext == p.fileBody.Full()) {
		return reading
	}
	updated, diff := *reading, *reading.Diff
	diff.ExpandUnchanged = p.fileBody.Full() || p.fileBody.Context() == "full"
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
	detailFocus := p.info.Focused()
	if p.inputsRestored {
		v.Collaboration = p.savedCollaborationView()
	}
	applyPageInputs(p, v)
	p.info = p.info.WithFocused(detailFocus)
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
