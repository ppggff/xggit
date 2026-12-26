// Explicit workspace v2 conversions keep runtime/SDK fields out of the wire schema.
package app

import (
	"maps"
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"

	ui "github.com/egoist/mygo/ui"

	editor "github.com/egoist/mygo/ui/editor"

	diagnostic "xggit/internal/diagnostic"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/versions"

	gitread "xggit/internal/gitread"

	searchread "xggit/internal/searchread"

	themeedit "xggit/internal/themeedit"

	"xggit/internal/feature/catalog"
	viewstate "xggit/internal/viewstate"
)

func encodeState(v workspaceState) workspacesnapshot.State {
	return encodeStateWithSessions(v, encodeAppSavedSession)
}

func encodeStateWithSessions(v workspaceState, session func(savedSession) workspacesnapshot.AppSavedSession) workspacesnapshot.State {
	var out workspacesnapshot.State
	out.TabLayouts = renameKeys[string](v.TabLayouts, func(v tabLayout) workspacesnapshot.AppTabLayout {
		return workspacesnapshot.AppTabLayout{Primary: encodeUiTableLayout(v.Primary), Files: encodeUiTableLayout(v.Files), DiffSplit: v.DiffSplit, PaneSplit: v.PaneSplit, CommitInfoHeight: v.CommitInfoHeight}
	})
	out.Notifications = snapshotSlice(v.Notifications, func(v0 notificationRecord) workspacesnapshot.AppNotificationRecord {
		return encodeAppNotificationRecord(v0)
	})
	out.SourceReadings = snapshotMap(v.SourceReadings, session)
	out.Version = v.Version
	out.Sessions = snapshotSlice(v.Sessions, session)
	out.ActiveRepo = v.ActiveRepo
	out.Panels = encodeAppSavedPanels(v.Panels)
	out.Inputs = snapshotMap(v.Inputs, func(v0 inputPosition) workspacesnapshot.AppInputPosition { return encodeAppInputPosition(v0) })
	out.Focus = v.Focus
	out.ResumeToken = v.ResumeToken
	return out
}
func decodeState(v workspacesnapshot.State) workspaceState {
	var out workspaceState
	out.TabLayouts = renameKeys[pagekind.Kind](v.TabLayouts, func(v workspacesnapshot.AppTabLayout) tabLayout {
		return tabLayout{Primary: decodeUiTableLayout(v.Primary), Files: decodeUiTableLayout(v.Files), DiffSplit: v.DiffSplit, PaneSplit: v.PaneSplit, CommitInfoHeight: v.CommitInfoHeight}
	})
	out.Notifications = snapshotSlice(v.Notifications, func(v0 workspacesnapshot.AppNotificationRecord) notificationRecord {
		return decodeAppNotificationRecord(v0)
	})
	out.SourceReadings = snapshotMap(v.SourceReadings, func(v0 workspacesnapshot.AppSavedSession) savedSession { return decodeAppSavedSession(v0) })
	out.Version = v.Version
	out.Sessions = snapshotSlice(v.Sessions, func(v0 workspacesnapshot.AppSavedSession) savedSession { return decodeAppSavedSession(v0) })
	out.ActiveRepo = v.ActiveRepo
	out.Panels = decodeAppSavedPanels(v.Panels)
	out.Inputs = snapshotMap(v.Inputs, func(v0 workspacesnapshot.AppInputPosition) inputPosition { return decodeAppInputPosition(v0) })
	out.Focus = v.Focus
	out.ResumeToken = v.ResumeToken
	return out
}
func encodeAppNotificationRecord(v notificationRecord) workspacesnapshot.AppNotificationRecord {
	var out workspacesnapshot.AppNotificationRecord
	out.ID = v.ID
	out.Kind = v.Kind
	out.Message = v.Message
	out.At = v.At
	out.Unread = v.Unread
	return out
}
func decodeAppNotificationRecord(v workspacesnapshot.AppNotificationRecord) notificationRecord {
	var out notificationRecord
	out.ID = v.ID
	out.Kind = v.Kind
	out.Message = v.Message
	out.At = v.At
	out.Unread = v.Unread
	return out
}
func encodeAppSavedSession(v savedSession) workspacesnapshot.AppSavedSession {
	var out workspacesnapshot.AppSavedSession
	out.EntryID = v.EntryID
	out.SourceID = v.SourceID
	out.SideCursorKey = v.SideCursorKey
	out.SidePosition = encodeUiListPosition(v.SidePosition)
	out.FilterCollapsed = snapshotMap(v.FilterCollapsed, func(v0 bool) bool { return v0 })
	out.Temporary = v.Temporary
	out.Trail = encodeAppSavedTrail(v.Trail)
	out.Undo = snapshotSlice(v.Undo, func(v0 savedUndo) workspacesnapshot.AppSavedUndo { return encodeAppSavedUndo(v0) })
	out.Redo = snapshotSlice(v.Redo, func(v0 savedUndo) workspacesnapshot.AppSavedUndo { return encodeAppSavedUndo(v0) })
	out.GroupSort = snapshotMap(v.GroupSort, func(v0 sidebar.Order) workspacesnapshot.AppSidebarOrder { return encodeAppSidebarOrder(v0) })
	out.Collapsed = snapshotMap(v.Collapsed, func(v0 bool) bool { return v0 })
	out.Pages = snapshotSlice(v.Pages, func(v0 savedPage) workspacesnapshot.AppSavedPage { return encodeAppSavedPage(v0) })
	out.WorkPages = snapshotSlice(v.WorkPages, func(v0 savedPage) workspacesnapshot.AppSavedPage { return encodeAppSavedPage(v0) })
	out.Active = v.Active
	out.RefsOnly = v.RefsOnly
	out.SideMode = v.SideMode
	out.Path = v.Path
	out.Included = snapshotMap(v.Included, func(v0 bool) bool { return v0 })
	out.Hidden = snapshotMap(v.Hidden, func(v0 bool) bool { return v0 })
	out.Text = v.Text
	out.Kind = v.Kind
	out.QueryPath = v.QueryPath
	out.Since = v.Since
	out.Until = v.Until
	out.SideFilter = v.SideFilter
	out.SideSort = v.SideSort
	out.Folds = snapshotMap(v.Folds, func(v0 bool) bool { return v0 })
	return out
}
func decodeAppSavedSession(v workspacesnapshot.AppSavedSession) savedSession {
	var out savedSession
	out.EntryID = v.EntryID
	out.SourceID = v.SourceID
	out.SideCursorKey = v.SideCursorKey
	out.SidePosition = decodeUiListPosition(v.SidePosition)
	out.FilterCollapsed = snapshotMap(v.FilterCollapsed, func(v0 bool) bool { return v0 })
	out.Temporary = v.Temporary
	out.Trail = decodeAppSavedTrail(v.Trail)
	out.Undo = snapshotSlice(v.Undo, func(v0 workspacesnapshot.AppSavedUndo) savedUndo { return decodeAppSavedUndo(v0) })
	out.Redo = snapshotSlice(v.Redo, func(v0 workspacesnapshot.AppSavedUndo) savedUndo { return decodeAppSavedUndo(v0) })
	out.GroupSort = snapshotMap(v.GroupSort, func(v0 workspacesnapshot.AppSidebarOrder) sidebar.Order { return decodeAppSidebarOrder(v0) })
	out.Collapsed = snapshotMap(v.Collapsed, func(v0 bool) bool { return v0 })
	out.Pages = snapshotSlice(v.Pages, func(v0 workspacesnapshot.AppSavedPage) savedPage { return decodeAppSavedPage(v0) })
	out.WorkPages = snapshotSlice(v.WorkPages, func(v0 workspacesnapshot.AppSavedPage) savedPage { return decodeAppSavedPage(v0) })
	out.Active = v.Active
	out.RefsOnly = v.RefsOnly
	out.SideMode = v.SideMode
	out.Path = v.Path
	out.Included = snapshotMap(v.Included, func(v0 bool) bool { return v0 })
	out.Hidden = snapshotMap(v.Hidden, func(v0 bool) bool { return v0 })
	out.Text = v.Text
	out.Kind = v.Kind
	out.QueryPath = v.QueryPath
	out.Since = v.Since
	out.Until = v.Until
	out.SideFilter = v.SideFilter
	out.SideSort = v.SideSort
	out.Folds = snapshotMap(v.Folds, func(v0 bool) bool { return v0 })
	return out
}
func encodeAppSavedPanels(v savedPanels) workspacesnapshot.AppSavedPanels {
	var out workspacesnapshot.AppSavedPanels
	out.CommandDefinitions = encodeAppSavedDefinitionDrafts(v.CommandDefinitions)
	out.CommandSequences = snapshotSlice(v.CommandSequences, func(v0 UISequenceRun) workspacesnapshot.AppUISequenceRun { return encodeAppUISequenceRun(v0) })
	out.CommandLibrary = encodeAppSavedCommandLibrary(v.CommandLibrary)
	out.Activity = v.Activity
	out.VersionFiles = encodeAppSavedVersionFiles(v.VersionFiles)
	out.Catalog = encodeAppCatalogPanelState(v.Catalog)
	out.ThemeEditor = encodeThemeeditState(v.ThemeEditor)
	out.ThemeEditorX = v.ThemeEditorX
	out.ThemeEditorY = v.ThemeEditorY
	out.SSH = encodeAppSshOpenState(v.SSH)
	out.Commands = encodeAppSavedCommandPanel(v.Commands)
	out.Logs = encodeAppSavedLogView(v.Logs)
	out.Updates = v.Updates
	out.Numbers = snapshotMap(v.Numbers, func(v0 *viewstate.NumberInput) *workspacesnapshot.ViewstateNumberInput {
		return snapshotPointer(v0, func(v1 viewstate.NumberInput) workspacesnapshot.ViewstateNumberInput {
			return encodeViewstateNumberInput(v1)
		})
	})
	out.SettingsCategory = v.SettingsCategory
	out.SettingsX = v.SettingsX
	out.SettingsY = v.SettingsY
	out.MessageX = v.MessageX
	out.MessageY = v.MessageY
	out.DiagnosticX = v.DiagnosticX
	out.DiagnosticY = v.DiagnosticY
	out.ActionsList = encodeUiListPosition(v.ActionsList)
	out.PathInput = v.PathInput
	out.NavigatorQuery = v.NavigatorQuery
	out.NavigatorCategory = v.NavigatorCategory
	out.NavigatorSelection = v.NavigatorSelection
	out.Palette = v.Palette
	out.Settings = v.Settings
	out.Operations = v.Operations
	out.Diagnostics = v.Diagnostics
	out.Message = v.Message
	out.SettingsDraft = encodeAppReadingPrefs(v.SettingsDraft)
	out.AutoLimitText = v.AutoLimitText
	out.ActionResult = v.ActionResult
	out.ActionFilter = v.ActionFilter
	out.ActionExpanded = v.ActionExpanded
	out.ActionRepoOnly = v.ActionRepoOnly
	out.DiagnosticFilter = v.DiagnosticFilter
	out.DiagnosticSource = v.DiagnosticSource
	out.DiagnosticRepository = v.DiagnosticRepository
	out.DiagnosticKind = v.DiagnosticKind
	out.DiagnosticOperation = v.DiagnosticOperation
	out.DiagnosticAction = v.DiagnosticAction
	out.MessageCommit = encodeGitreadCommit(v.MessageCommit)
	return out
}
func decodeAppSavedPanels(v workspacesnapshot.AppSavedPanels) savedPanels {
	var out savedPanels
	out.CommandDefinitions = decodeAppSavedDefinitionDrafts(v.CommandDefinitions)
	out.CommandSequences = snapshotSlice(v.CommandSequences, func(v0 workspacesnapshot.AppUISequenceRun) UISequenceRun { return decodeAppUISequenceRun(v0) })
	out.CommandLibrary = decodeAppSavedCommandLibrary(v.CommandLibrary)
	out.Activity = v.Activity
	out.VersionFiles = decodeAppSavedVersionFiles(v.VersionFiles)
	out.Catalog = decodeAppCatalogPanelState(v.Catalog)
	out.ThemeEditor = decodeThemeeditState(v.ThemeEditor)
	out.ThemeEditorX = v.ThemeEditorX
	out.ThemeEditorY = v.ThemeEditorY
	out.SSH = decodeAppSshOpenState(v.SSH)
	out.Commands = decodeAppSavedCommandPanel(v.Commands)
	out.Logs = decodeAppSavedLogView(v.Logs)
	out.Updates = v.Updates
	out.Numbers = snapshotMap(v.Numbers, func(v0 *workspacesnapshot.ViewstateNumberInput) *viewstate.NumberInput {
		return snapshotPointer(v0, func(v1 workspacesnapshot.ViewstateNumberInput) viewstate.NumberInput {
			return decodeViewstateNumberInput(v1)
		})
	})
	out.SettingsCategory = v.SettingsCategory
	out.SettingsX = v.SettingsX
	out.SettingsY = v.SettingsY
	out.MessageX = v.MessageX
	out.MessageY = v.MessageY
	out.DiagnosticX = v.DiagnosticX
	out.DiagnosticY = v.DiagnosticY
	out.ActionsList = decodeUiListPosition(v.ActionsList)
	out.PathInput = v.PathInput
	out.NavigatorQuery = v.NavigatorQuery
	out.NavigatorCategory = v.NavigatorCategory
	out.NavigatorSelection = v.NavigatorSelection
	out.Palette = v.Palette
	out.Settings = v.Settings
	out.Operations = v.Operations
	out.Diagnostics = v.Diagnostics
	out.Message = v.Message
	out.SettingsDraft = decodeAppReadingPrefs(v.SettingsDraft)
	out.AutoLimitText = v.AutoLimitText
	out.ActionResult = v.ActionResult
	out.ActionFilter = v.ActionFilter
	out.ActionExpanded = v.ActionExpanded
	out.ActionRepoOnly = v.ActionRepoOnly
	out.DiagnosticFilter = v.DiagnosticFilter
	out.DiagnosticSource = v.DiagnosticSource
	out.DiagnosticRepository = v.DiagnosticRepository
	out.DiagnosticKind = v.DiagnosticKind
	out.DiagnosticOperation = v.DiagnosticOperation
	out.DiagnosticAction = v.DiagnosticAction
	out.MessageCommit = decodeGitreadCommit(v.MessageCommit)
	return out
}
func encodeAppInputPosition(v inputPosition) workspacesnapshot.AppInputPosition {
	var out workspacesnapshot.AppInputPosition
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}
func decodeAppInputPosition(v workspacesnapshot.AppInputPosition) inputPosition {
	var out inputPosition
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}
func encodeUiListPosition(v stdwidgets.ListPosition) workspacesnapshot.UiListPosition {
	var out workspacesnapshot.UiListPosition
	out.Row = v.Row
	out.Offset = v.Offset
	out.Following = v.Following
	return out
}
func decodeUiListPosition(v workspacesnapshot.UiListPosition) stdwidgets.ListPosition {
	var out stdwidgets.ListPosition
	out.Row = v.Row
	out.Offset = v.Offset
	out.Following = v.Following
	return out
}
func encodeAppSavedTrail(v savedTrail) workspacesnapshot.AppSavedTrail {
	var out workspacesnapshot.AppSavedTrail
	out.Visits = snapshotSlice(v.Visits, func(v0 savedPage) workspacesnapshot.AppSavedPage { return encodeAppSavedPage(v0) })
	out.Index = v.Index
	return out
}
func decodeAppSavedTrail(v workspacesnapshot.AppSavedTrail) savedTrail {
	var out savedTrail
	out.Visits = snapshotSlice(v.Visits, func(v0 workspacesnapshot.AppSavedPage) savedPage { return decodeAppSavedPage(v0) })
	out.Index = v.Index
	out.shareDecodedTips()
	return out
}
func encodeAppSavedUndo(v savedUndo) workspacesnapshot.AppSavedUndo {
	var out workspacesnapshot.AppSavedUndo
	out.Group = snapshotPointer(v.Group, func(v0 undoGroup) workspacesnapshot.AppUndoGroup { return encodeAppUndoGroup(v0) })
	out.ID = v.ID
	out.Origin = snapshotPointer(v.Origin, func(v0 UndoReceiptReference) workspacesnapshot.AppUndoReceiptReference {
		return encodeAppUndoReceiptReference(v0)
	})
	out.Latest = snapshotPointer(v.Latest, func(v0 UndoReceiptReference) workspacesnapshot.AppUndoReceiptReference {
		return encodeAppUndoReceiptReference(v0)
	})
	out.Kind = v.Kind
	out.PageID = v.PageID
	out.Worktree = v.Worktree
	out.Before = encodeAppFilterState(v.Before)
	out.After = encodeAppFilterState(v.After)
	out.Bookmark = encodeAppBookmark(v.Bookmark)
	out.WasStarred = v.WasStarred
	out.StarIndex = v.StarIndex
	out.Closed = snapshotPointer(v.Closed, func(v0 savedPage) workspacesnapshot.AppSavedPage { return encodeAppSavedPage(v0) })
	out.Index = v.Index
	return out
}
func decodeAppSavedUndo(v workspacesnapshot.AppSavedUndo) savedUndo {
	var out savedUndo
	out.Group = snapshotPointer(v.Group, func(v0 workspacesnapshot.AppUndoGroup) undoGroup { return decodeAppUndoGroup(v0) })
	out.ID = v.ID
	out.Origin = snapshotPointer(v.Origin, func(v0 workspacesnapshot.AppUndoReceiptReference) UndoReceiptReference {
		return decodeAppUndoReceiptReference(v0)
	})
	out.Latest = snapshotPointer(v.Latest, func(v0 workspacesnapshot.AppUndoReceiptReference) UndoReceiptReference {
		return decodeAppUndoReceiptReference(v0)
	})
	out.Kind = v.Kind
	out.PageID = v.PageID
	out.Worktree = v.Worktree
	out.Before = decodeAppFilterState(v.Before)
	out.After = decodeAppFilterState(v.After)
	out.Bookmark = decodeAppBookmark(v.Bookmark)
	out.WasStarred = v.WasStarred
	out.StarIndex = v.StarIndex
	out.Closed = snapshotPointer(v.Closed, func(v0 workspacesnapshot.AppSavedPage) savedPage { return decodeAppSavedPage(v0) })
	out.Index = v.Index
	return out
}
func encodeAppSidebarOrder(v sidebar.Order) workspacesnapshot.AppSidebarOrder {
	var out workspacesnapshot.AppSidebarOrder
	out.Order = v.Order
	out.FoldersFirst = v.FoldersFirst
	out.StarredFirst = v.StarredFirst
	return out
}
func decodeAppSidebarOrder(v workspacesnapshot.AppSidebarOrder) sidebar.Order {
	var out sidebar.Order
	out.Order = v.Order
	out.FoldersFirst = v.FoldersFirst
	out.StarredFirst = v.StarredFirst
	return out
}
func encodeAppSavedPage(v savedPage) workspacesnapshot.AppSavedPage {
	var out workspacesnapshot.AppSavedPage
	out.Collaboration = workspacesnapshot.AppCollaborationView(cloneCollaborationView(v.Collaboration))
	out.RelatedOrigin = v.RelatedOrigin
	out.RequestedQuery = snapshotPointer(v.RequestedQuery, encodeAppQueryFailure)
	out.AppliedFilter = snapshotPointer(v.AppliedFilter, encodeAppFilterState)
	out.ReadingOptions = cloneSavedPageReadingOptions(v.ReadingOptions)
	out.Sidebar = snapshotPointer(v.Sidebar, encodePageSidebar)
	out.Included = snapshotMap(v.Included, func(v bool) bool { return v })
	out.Hidden = snapshotMap(v.Hidden, func(v bool) bool { return v })
	out.ReferenceMode = v.ReferenceMode
	out.FailedQuery = snapshotPointer(v.FailedQuery, func(v0 QueryFailure) workspacesnapshot.AppQueryFailure { return encodeAppQueryFailure(v0) })
	out.BlameLine = v.BlameLine
	out.DetailFocus = v.DetailFocus
	out.SearchApplied = v.SearchApplied
	out.LoadedCount = v.LoadedCount
	out.AppliedSearch = v.AppliedSearch
	out.AppliedSearchRegexp = v.AppliedSearchRegexp
	out.Inputs = snapshotPointer(v.Inputs, func(v0 pageInputs) workspacesnapshot.AppPageInputs { return encodeAppPageInputs(v0) })
	out.Reading = snapshotPointer(v.Reading, func(v0 pageReading) workspacesnapshot.AppPageReading { return encodeAppPageReading(v0) })
	out.PageID = v.PageID
	out.ArtifactKind = v.ArtifactKind
	out.SearchSubset = snapshotSlice(v.SearchSubset, func(v0 searchread.Target) workspacesnapshot.SearchreadTarget { return encodeSearchreadTarget(v0) })
	out.SearchRegexp = v.SearchRegexp
	out.DiffContext = v.DiffContext
	out.Notice = v.Notice
	out.SearchKind = v.SearchKind
	out.SearchText = v.SearchText
	out.Selected = snapshotSlice(v.Selected, func(v0 string) string { return v0 })
	out.OpenDirs = snapshotSlice(v.OpenDirs, func(v0 string) string { return v0 })
	out.OtherFilesMode = cloneFilesModeReading(v.OtherFilesMode)
	out.ComparisonOnly = v.ComparisonOnly
	out.ComparisonCompact = v.ComparisonCompact
	out.ComparisonMetadata = v.ComparisonMetadata
	out.ComparisonHistoryOpen, out.ComparisonCommon, out.ComparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
	out.TopCommit = v.TopCommit
	out.Path = v.Path
	out.Title = v.Title
	out.Kind = string(v.Kind)
	out.Query = encodeGitreadQuery(v.Query)
	out.Commit = v.Commit
	out.Comparison = encodeGitreadComparison(v.Comparison)
	out.CurrentPath = v.CurrentPath
	out.SourceRev = v.SourceRev
	out.Scope = v.Scope
	out.FileFilter = v.FileFilter
	out.Mode = v.Mode
	out.Preview = v.Preview
	out.Side = v.Side
	out.Parent = v.Parent
	out.StashPart = v.StashPart
	out.BlameRow = v.BlameRow
	out.OnlyFile = v.OnlyFile
	out.FullContext = v.FullContext
	out.InfoOpen = v.InfoOpen
	out.AppFilesLayout = v.AppFilesLayout
	out.SinglePath = v.SinglePath
	out.AppFilesOrder = v.AppFilesOrder
	out.FilesHidden = v.FilesHidden
	out.DetailsHidden = v.DetailsHidden
	out.TreeCollapsed = v.TreeCollapsed
	out.Folds = snapshotMap(v.Folds, func(v0 bool) bool { return v0 })
	return out
}
func decodeAppSavedPage(v workspacesnapshot.AppSavedPage) savedPage {
	var out savedPage
	out.Collaboration = cloneCollaborationView(collaborationView(v.Collaboration))
	out.RelatedOrigin = v.RelatedOrigin
	out.RequestedQuery = snapshotPointer(v.RequestedQuery, decodeAppQueryFailure)
	out.AppliedFilter = snapshotPointer(v.AppliedFilter, decodeAppFilterState)
	out.ReadingOptions = cloneSavedPageReadingOptions(v.ReadingOptions)
	out.Sidebar = snapshotPointer(v.Sidebar, decodePageSidebar)
	out.Included = snapshotMap(v.Included, func(v bool) bool { return v })
	out.Hidden = snapshotMap(v.Hidden, func(v bool) bool { return v })
	out.ReferenceMode = v.ReferenceMode
	out.FailedQuery = snapshotPointer(v.FailedQuery, func(v0 workspacesnapshot.AppQueryFailure) QueryFailure { return decodeAppQueryFailure(v0) })
	out.BlameLine = v.BlameLine
	out.DetailFocus = v.DetailFocus
	out.SearchApplied = v.SearchApplied
	out.LoadedCount = v.LoadedCount
	out.AppliedSearch = v.AppliedSearch
	out.AppliedSearchRegexp = v.AppliedSearchRegexp
	out.Inputs = snapshotPointer(v.Inputs, func(v0 workspacesnapshot.AppPageInputs) pageInputs { return decodeAppPageInputs(v0) })
	out.Reading = snapshotPointer(v.Reading, func(v0 workspacesnapshot.AppPageReading) pageReading { return decodeAppPageReading(v0) })
	out.PageID = v.PageID
	out.ArtifactKind = v.ArtifactKind
	out.SearchSubset = snapshotSlice(v.SearchSubset, func(v0 workspacesnapshot.SearchreadTarget) searchread.Target { return decodeSearchreadTarget(v0) })
	out.SearchRegexp = v.SearchRegexp
	out.DiffContext = v.DiffContext
	out.Notice = v.Notice
	out.SearchKind = v.SearchKind
	out.SearchText = v.SearchText
	out.Selected = snapshotSlice(v.Selected, func(v0 string) string { return v0 })
	out.OpenDirs = snapshotSlice(v.OpenDirs, func(v0 string) string { return v0 })
	out.OtherFilesMode = cloneFilesModeReading(v.OtherFilesMode)
	out.ComparisonOnly = v.ComparisonOnly
	out.ComparisonCompact = v.ComparisonCompact
	out.ComparisonMetadata = v.ComparisonMetadata
	out.ComparisonHistoryOpen, out.ComparisonCommon, out.ComparisonFileHistory = v.ComparisonHistoryOpen, v.ComparisonCommon, v.ComparisonFileHistory
	out.TopCommit = v.TopCommit
	out.Path = v.Path
	out.Title = v.Title
	out.Kind = pagekind.Kind(v.Kind)
	out.Query = decodeGitreadQuery(v.Query)
	out.Commit = v.Commit
	out.Comparison = decodeGitreadComparison(v.Comparison)
	out.CurrentPath = v.CurrentPath
	out.SourceRev = v.SourceRev
	out.Scope = v.Scope
	out.FileFilter = v.FileFilter
	out.Mode = v.Mode
	out.Preview = v.Preview
	out.Side = v.Side
	out.Parent = v.Parent
	out.StashPart = v.StashPart
	out.BlameRow = v.BlameRow
	out.OnlyFile = v.OnlyFile
	out.FullContext = v.FullContext
	out.InfoOpen = v.InfoOpen
	out.AppFilesLayout = v.AppFilesLayout
	out.SinglePath = v.SinglePath
	out.AppFilesOrder = v.AppFilesOrder
	out.FilesHidden = v.FilesHidden
	out.DetailsHidden = v.DetailsHidden
	out.TreeCollapsed = v.TreeCollapsed
	out.Folds = snapshotMap(v.Folds, func(v0 bool) bool { return v0 })
	return out
}
func encodeAppSavedDefinitionDrafts(v savedDefinitionDrafts) workspacesnapshot.AppSavedDefinitionDrafts {
	var out workspacesnapshot.AppSavedDefinitionDrafts
	out.Editing = v.Editing
	out.Drafts = snapshotMap(v.Drafts, func(v0 *definitionDraft) *workspacesnapshot.AppDefinitionDraft {
		return snapshotPointer(v0, func(v1 definitionDraft) workspacesnapshot.AppDefinitionDraft { return encodeAppDefinitionDraft(v1) })
	})
	return out
}
func decodeAppSavedDefinitionDrafts(v workspacesnapshot.AppSavedDefinitionDrafts) savedDefinitionDrafts {
	var out savedDefinitionDrafts
	out.Editing = v.Editing
	out.Drafts = snapshotMap(v.Drafts, func(v0 *workspacesnapshot.AppDefinitionDraft) *definitionDraft {
		return snapshotPointer(v0, func(v1 workspacesnapshot.AppDefinitionDraft) definitionDraft { return decodeAppDefinitionDraft(v1) })
	})
	return out
}
func encodeAppUISequenceRun(v UISequenceRun) workspacesnapshot.AppUISequenceRun {
	var out workspacesnapshot.AppUISequenceRun
	out.Mode = v.Mode
	out.DetailsOmitted = v.DetailsOmitted
	out.RequestID = v.RequestID
	out.DefinitionID = v.DefinitionID
	out.Name = v.Name
	out.Revision = v.Revision
	out.Status = v.Status
	out.Cause = v.Cause
	out.ActionID = v.ActionID
	out.Started = v.Started
	out.Finished = v.Finished
	out.Historical = v.Historical
	out.HasEffects = v.HasEffects
	out.Completed = v.Completed
	out.Total = v.Total
	out.Error = snapshotPointer(v.Error, func(v0 cmdkernel.Error) workspacesnapshot.AppUICommandError { return encodeAppUICommandError(v0) })
	out.Definitions = snapshotMap(v.Definitions, func(v0 uint64) uint64 { return v0 })
	out.Steps = snapshotSlice(v.Steps, func(v0 UISequenceStep) workspacesnapshot.AppUISequenceStep { return encodeAppUISequenceStep(v0) })
	return out
}
func decodeAppUISequenceRun(v workspacesnapshot.AppUISequenceRun) UISequenceRun {
	var out UISequenceRun
	out.Mode = v.Mode
	out.DetailsOmitted = v.DetailsOmitted
	out.RequestID = v.RequestID
	out.DefinitionID = v.DefinitionID
	out.Name = v.Name
	out.Revision = v.Revision
	out.Status = v.Status
	out.Cause = v.Cause
	out.ActionID = v.ActionID
	out.Started = v.Started
	out.Finished = v.Finished
	out.Historical = v.Historical
	out.HasEffects = v.HasEffects
	out.Completed = v.Completed
	out.Total = v.Total
	out.Error = snapshotPointer(v.Error, func(v0 workspacesnapshot.AppUICommandError) cmdkernel.Error { return decodeAppUICommandError(v0) })
	out.Definitions = snapshotMap(v.Definitions, func(v0 uint64) uint64 { return v0 })
	out.Steps = snapshotSlice(v.Steps, func(v0 workspacesnapshot.AppUISequenceStep) UISequenceStep { return decodeAppUISequenceStep(v0) })
	return out
}
func encodeAppSavedCommandLibrary(v savedCommandLibrary) workspacesnapshot.AppSavedCommandLibrary {
	var out workspacesnapshot.AppSavedCommandLibrary
	out.Open = v.Open
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Source = v.Source
	out.ListY = v.ListY
	out.DetailsY = v.DetailsY
	return out
}
func decodeAppSavedCommandLibrary(v workspacesnapshot.AppSavedCommandLibrary) savedCommandLibrary {
	var out savedCommandLibrary
	out.Open = v.Open
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Source = v.Source
	out.ListY = v.ListY
	out.DetailsY = v.DetailsY
	return out
}
func encodeAppSavedVersionFiles(v versions.Saved) workspacesnapshot.AppSavedVersionFiles {
	var out workspacesnapshot.AppSavedVersionFiles
	out.Present = v.Present
	out.Open = v.Open
	out.Position = encodeUiListPosition(v.Position)
	out.Common = v.Common
	out.Worktree = v.Worktree
	out.Source = v.Source
	out.RevisionDraft = v.RevisionDraft
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Revision = v.Revision
	return out
}
func decodeAppSavedVersionFiles(v workspacesnapshot.AppSavedVersionFiles) versions.Saved {
	var out versions.Saved
	out.Present = v.Present
	out.Open = v.Open
	out.Position = decodeUiListPosition(v.Position)
	out.Common = v.Common
	out.Worktree = v.Worktree
	out.Source = v.Source
	out.RevisionDraft = v.RevisionDraft
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Revision = v.Revision
	return out
}
func encodeAppCatalogPanelState(v catalog.SavedWindow) workspacesnapshot.AppCatalogPanelState {
	var out workspacesnapshot.AppCatalogPanelState
	out.CatalogstateState = encodeCatalogstateState(v.Window)
	out.ProfileDrafts = snapshotMap(v.ProfileDrafts, func(v0 *connectionform.Draft) *workspacesnapshot.AppProfileDraft {
		return snapshotPointer(v0, func(v1 connectionform.Draft) workspacesnapshot.AppProfileDraft { return encodeAppProfileDraft(v1) })
	})
	out.Drafts = snapshotMap(v.Drafts, func(v0 *catalog.Draft) *workspacesnapshot.AppCatalogDraft {
		return snapshotPointer(v0, func(v1 catalog.Draft) workspacesnapshot.AppCatalogDraft { return encodeAppCatalogDraft(v1) })
	})
	out.Position = encodeUiListPosition(v.Position)
	out.ScrollX = v.ScrollX
	out.ScrollY = v.ScrollY
	return out
}
func decodeAppCatalogPanelState(v workspacesnapshot.AppCatalogPanelState) catalog.SavedWindow {
	var out catalog.SavedWindow
	out.Window = decodeCatalogstateState(v.CatalogstateState)
	out.ProfileDrafts = snapshotMap(v.ProfileDrafts, func(v0 *workspacesnapshot.AppProfileDraft) *connectionform.Draft {
		return snapshotPointer(v0, func(v1 workspacesnapshot.AppProfileDraft) connectionform.Draft { return decodeAppProfileDraft(v1) })
	})
	out.Drafts = snapshotMap(v.Drafts, func(v0 *workspacesnapshot.AppCatalogDraft) *catalog.Draft {
		return snapshotPointer(v0, func(v1 workspacesnapshot.AppCatalogDraft) catalog.Draft { return decodeAppCatalogDraft(v1) })
	})
	out.Position = decodeUiListPosition(v.Position)
	out.ScrollX = v.ScrollX
	out.ScrollY = v.ScrollY
	return out
}
func encodeThemeeditState(v themeedit.State) workspacesnapshot.ThemeeditState {
	var out workspacesnapshot.ThemeeditState
	out.Query = v.Query
	out.ModifiedOnly = v.ModifiedOnly
	out.ReturnSettings = v.ReturnSettings
	out.Open = v.Open
	out.Preview = v.Preview
	out.Draft = encodeThemeeditDefinition(v.Draft)
	out.Role = v.Role
	out.Hex = v.Hex
	out.Group = v.Group
	out.Error = v.Error
	return out
}
func decodeThemeeditState(v workspacesnapshot.ThemeeditState) themeedit.State {
	var out themeedit.State
	out.Query = v.Query
	out.ModifiedOnly = v.ModifiedOnly
	out.ReturnSettings = v.ReturnSettings
	out.Open = v.Open
	out.Preview = v.Preview
	out.Draft = decodeThemeeditDefinition(v.Draft)
	out.Role = v.Role
	out.Hex = v.Hex
	out.Group = v.Group
	out.Error = v.Error
	return out
}
func encodeAppSshOpenState(v connections.Form) workspacesnapshot.AppSshOpenState {
	var out workspacesnapshot.AppSshOpenState
	out.Open = v.Open
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Path = v.Path
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	return out
}
func decodeAppSshOpenState(v workspacesnapshot.AppSshOpenState) connections.Form {
	var out connections.Form
	out.Open = v.Open
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Path = v.Path
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	return out
}
func encodeAppSavedCommandPanel(v savedCommandPanel) workspacesnapshot.AppSavedCommandPanel {
	var out workspacesnapshot.AppSavedCommandPanel
	out.OutputExpanded = v.OutputExpanded
	out.Open = v.Open
	out.ID = v.ID
	out.Values = snapshotMap(v.Values, func(v0 string) string { return v0 })
	out.Reading = snapshotPointer(v.Reading, func(v0 stdreader.ReadingState) workspacesnapshot.EditorReadingState {
		return encodeEditorReadingState(v0)
	})
	out.ScrollY = v.ScrollY
	return out
}
func decodeAppSavedCommandPanel(v workspacesnapshot.AppSavedCommandPanel) savedCommandPanel {
	var out savedCommandPanel
	out.OutputExpanded = v.OutputExpanded
	out.Open = v.Open
	out.ID = v.ID
	out.Values = snapshotMap(v.Values, func(v0 string) string { return v0 })
	out.Reading = snapshotPointer(v.Reading, func(v0 workspacesnapshot.EditorReadingState) stdreader.ReadingState {
		return decodeEditorReadingState(v0)
	})
	out.ScrollY = v.ScrollY
	return out
}
func encodeAppSavedLogView(v logs.SavedConsole) workspacesnapshot.AppSavedLogView {
	var out workspacesnapshot.AppSavedLogView
	out.Present = v.Present
	out.Query = v.Query
	out.TaskRun = v.TaskRun
	out.Level = v.Level
	out.TaskID = v.TaskID
	out.FromOperations = v.FromOperations
	out.Position = encodeUiListPosition(v.Position)
	out.Anchor = v.Anchor
	out.Follow = v.Follow
	out.DetailOpen = v.DetailOpen
	out.DetailRun = v.DetailRun
	out.DetailID = v.DetailID
	out.Section = v.Section
	out.Wrap = v.Wrap
	out.Reading = snapshotMap(v.Reading, func(v0 stdreader.ReadingState) workspacesnapshot.EditorReadingState {
		return encodeEditorReadingState(v0)
	})
	return out
}
func decodeAppSavedLogView(v workspacesnapshot.AppSavedLogView) logs.SavedConsole {
	var out logs.SavedConsole
	out.Present = v.Present
	out.Query = v.Query
	out.TaskRun = v.TaskRun
	out.Level = v.Level
	out.TaskID = v.TaskID
	out.FromOperations = v.FromOperations
	out.Position = decodeUiListPosition(v.Position)
	out.Anchor = v.Anchor
	out.Follow = v.Follow
	out.DetailOpen = v.DetailOpen
	out.DetailRun = v.DetailRun
	out.DetailID = v.DetailID
	out.Section = v.Section
	out.Wrap = v.Wrap
	out.Reading = snapshotMap(v.Reading, func(v0 workspacesnapshot.EditorReadingState) stdreader.ReadingState {
		return decodeEditorReadingState(v0)
	})
	return out
}
func encodeViewstateNumberInput(v viewstate.NumberInput) workspacesnapshot.ViewstateNumberInput {
	var out workspacesnapshot.ViewstateNumberInput
	out.ViewstateNumberDraft = encodeViewstateNumberDraft(v.NumberDraft)
	out.ViewstateInputReading = encodeViewstateInputReading(v.InputReading)
	return out
}
func decodeViewstateNumberInput(v workspacesnapshot.ViewstateNumberInput) viewstate.NumberInput {
	var out viewstate.NumberInput
	out.NumberDraft = decodeViewstateNumberDraft(v.ViewstateNumberDraft)
	out.InputReading = decodeViewstateInputReading(v.ViewstateInputReading)
	return out
}
func encodeAppReadingPrefs(v preferences.Form) workspacesnapshot.AppReadingPrefs {
	var out workspacesnapshot.AppReadingPrefs
	out.LegacyAutomation = snapshotPointer(v.LegacyAutomation, func(v0 bool) bool { return v0 })
	out.AutomationEnabled = snapshotPointer(v.AutomationEnabled, func(v0 bool) bool { return v0 })
	out.CLIFeedback = snapshotPointer(v.CLIFeedback, func(v0 bool) bool { return v0 })
	out.CLIUsageRecording = snapshotPointer(v.CLIUsageRecording, func(v0 bool) bool { return v0 })
	out.AutomationContentRead = snapshotPointer(v.AutomationContentRead, func(v0 bool) bool { return v0 })
	out.ActivityMotion = snapshotPointer(v.ActivityMotion, func(v0 bool) bool { return v0 })
	out.AutoUpdateChecks = snapshotPointer(v.AutoUpdateChecks, func(v bool) bool { return v })
	out.AutoUpdateCheckIntervalHours = v.AutoUpdateCheckIntervalHours
	out.Typefaces = maps.Clone(v.Typefaces)
	out.ToolbarSlots = snapshotPointer(v.ToolbarSlots, func(v0 int) int { return v0 })
	out.GitExecutable = v.GitExecutable
	out.RecordOperations = v.RecordOperations
	out.Diagnostics = encodeDiagnosticConfig(v.Diagnostics)
	out.Font = v.Font
	out.FontSize = v.FontSize
	out.TabSize = v.TabSize
	out.DiffContext = v.DiffContext
	out.ShowWhitespace = v.ShowWhitespace
	out.Wrap = v.Wrap
	out.SourceWrap = snapshotPointer(v.SourceWrap, func(v bool) bool { return v })
	out.BlameWrap = v.BlameWrap
	out.SearchContextWrap = v.SearchContextWrap
	out.MarkdownCodeWrap = v.MarkdownCodeWrap
	out.CommandOutputWrap = v.CommandOutputWrap
	out.Layout = v.Layout
	out.Theme = v.Theme
	out.HoverModifier = v.HoverModifier
	out.AvatarSource, out.AvatarDirectory, out.AvatarShape = v.AvatarSource, v.AvatarDirectory, v.AvatarShape
	out.DiffMarkerPosition = v.DiffMarkerPosition
	if v.ListHoverDisabled != nil {
		disabled := slices.Clone(v.ListHoverDisabled)
		out.ListHoverDisabled = &disabled
	}
	out.HashLength = v.HashLength
	out.Language = v.Language
	out.HistoryBatch = v.HistoryBatch
	out.AutoHistoryLimit = v.AutoHistoryLimit
	out.GraphLaneSpacing = v.GraphLaneSpacing
	return out
}
func decodeAppReadingPrefs(v workspacesnapshot.AppReadingPrefs) preferences.Form {
	var out preferences.Form
	out.LegacyAutomation = snapshotPointer(v.LegacyAutomation, func(v0 bool) bool { return v0 })
	out.AutomationEnabled = snapshotPointer(v.AutomationEnabled, func(v0 bool) bool { return v0 })
	out.CLIFeedback = snapshotPointer(v.CLIFeedback, func(v0 bool) bool { return v0 })
	out.CLIUsageRecording = snapshotPointer(v.CLIUsageRecording, func(v0 bool) bool { return v0 })
	out.AutomationContentRead = snapshotPointer(v.AutomationContentRead, func(v0 bool) bool { return v0 })
	out.ActivityMotion = snapshotPointer(v.ActivityMotion, func(v0 bool) bool { return v0 })
	out.AutoUpdateChecks = snapshotPointer(v.AutoUpdateChecks, func(v bool) bool { return v })
	out.AutoUpdateCheckIntervalHours = v.AutoUpdateCheckIntervalHours
	out.Typefaces = maps.Clone(v.Typefaces)
	out.ToolbarSlots = snapshotPointer(v.ToolbarSlots, func(v0 int) int { return v0 })
	out.GitExecutable = v.GitExecutable
	out.RecordOperations = v.RecordOperations
	out.Diagnostics = decodeDiagnosticConfig(v.Diagnostics)
	out.Font = v.Font
	out.FontSize = v.FontSize
	out.TabSize = v.TabSize
	out.DiffContext = v.DiffContext
	out.ShowWhitespace = v.ShowWhitespace
	out.Wrap = v.Wrap
	out.SourceWrap = snapshotPointer(v.SourceWrap, func(v bool) bool { return v })
	out.BlameWrap = v.BlameWrap
	out.SearchContextWrap = v.SearchContextWrap
	out.MarkdownCodeWrap = v.MarkdownCodeWrap
	out.CommandOutputWrap = v.CommandOutputWrap
	out.Layout = v.Layout
	out.Theme = v.Theme
	out.HoverModifier = v.HoverModifier
	out.AvatarSource, out.AvatarDirectory, out.AvatarShape = v.AvatarSource, v.AvatarDirectory, v.AvatarShape
	out.DiffMarkerPosition = v.DiffMarkerPosition
	if v.ListHoverDisabled != nil {
		out.ListHoverDisabled = slices.Clone(*v.ListHoverDisabled)
	}
	out.HashLength = v.HashLength
	out.Language = v.Language
	out.HistoryBatch = v.HistoryBatch
	out.AutoHistoryLimit = v.AutoHistoryLimit
	out.GraphLaneSpacing = v.GraphLaneSpacing
	return out
}
func encodeGitreadCommit(v gitread.Commit) workspacesnapshot.GitreadCommit {
	var out workspacesnapshot.GitreadCommit
	id := v.Identity()
	out.SummaryOnly = v.SummaryOnly
	out.Shallow = v.Shallow
	out.OID = v.OID
	out.Parents = snapshotSlice(v.Parents, func(v0 string) string { return v0 })
	out.Author = v.Author
	out.Email = id.Email
	out.Committer = id.Committer
	out.CommitterEmail = id.CommitterEmail
	out.Message = v.Message
	out.Time = v.Time
	out.CommitTime = id.CommitTime
	return out
}
func decodeGitreadCommit(v workspacesnapshot.GitreadCommit) gitread.Commit {
	var out gitread.Commit
	var id gitread.CommitIdentity
	out.SummaryOnly = v.SummaryOnly
	out.Shallow = v.Shallow
	out.OID = v.OID
	out.Parents = snapshotSlice(v.Parents, func(v0 string) string { return v0 })
	out.Author = v.Author
	id.Email = v.Email
	id.Committer = v.Committer
	id.CommitterEmail = v.CommitterEmail
	out.Message = v.Message
	out.Time = v.Time
	id.CommitTime = v.CommitTime
	return out.WithIdentity(id)
}
func encodeAppUndoGroup(v undoGroup) workspacesnapshot.AppUndoGroup {
	var out workspacesnapshot.AppUndoGroup
	out.Root = v.Root
	out.Definition = v.Definition
	out.Revision = v.Revision
	out.Name = v.Name
	out.Count = v.Count
	return out
}
func decodeAppUndoGroup(v workspacesnapshot.AppUndoGroup) undoGroup {
	var out undoGroup
	out.Root = v.Root
	out.Definition = v.Definition
	out.Revision = v.Revision
	out.Name = v.Name
	out.Count = v.Count
	return out
}
func encodeAppUndoReceiptReference(v UndoReceiptReference) workspacesnapshot.AppUndoReceiptReference {
	var out workspacesnapshot.AppUndoReceiptReference
	out.Version = v.Version
	out.OperationID = v.OperationID
	out.ExecutionID = v.ExecutionID
	out.CommandID = v.CommandID
	out.Sequence = v.Sequence
	out.Effect = v.Effect
	out.Token = encodeAppUIStateToken(v.Token)
	out.PayloadKey = v.PayloadKey
	return out
}
func decodeAppUndoReceiptReference(v workspacesnapshot.AppUndoReceiptReference) UndoReceiptReference {
	var out UndoReceiptReference
	out.Version = v.Version
	out.OperationID = v.OperationID
	out.ExecutionID = v.ExecutionID
	out.CommandID = v.CommandID
	out.Sequence = v.Sequence
	out.Effect = v.Effect
	out.Token = decodeAppUIStateToken(v.Token)
	out.PayloadKey = v.PayloadKey
	return out
}
func encodeAppFilterState(v filterState) workspacesnapshot.AppFilterState {
	var out workspacesnapshot.AppFilterState
	out.ReferenceMode = v.ReferenceMode
	out.Context = snapshotSlice(v.Context, func(v0 string) string { return v0 })
	out.Query = encodeGitreadQuery(v.Query)
	out.Included = snapshotMap(v.Included, func(v0 bool) bool { return v0 })
	out.Hidden = snapshotMap(v.Hidden, func(v0 bool) bool { return v0 })
	return out
}
func decodeAppFilterState(v workspacesnapshot.AppFilterState) filterState {
	var out filterState
	out.ReferenceMode = v.ReferenceMode
	out.Context = snapshotSlice(v.Context, func(v0 string) string { return v0 })
	out.Query = decodeGitreadQuery(v.Query)
	out.Included = snapshotMap(v.Included, func(v0 bool) bool { return v0 })
	out.Hidden = snapshotMap(v.Hidden, func(v0 bool) bool { return v0 })
	return out
}
func encodeAppBookmark(v bookmark.Bookmark) workspacesnapshot.AppBookmark {
	var out workspacesnapshot.AppBookmark
	out.Kind = v.Kind
	out.Target = v.Target
	out.Label = v.Label
	out.Path = v.Path
	return out
}
func decodeAppBookmark(v workspacesnapshot.AppBookmark) bookmark.Bookmark {
	var out bookmark.Bookmark
	out.Kind = v.Kind
	out.Target = v.Target
	out.Label = v.Label
	out.Path = v.Path
	return out
}
func encodeAppQueryFailure(v QueryFailure) workspacesnapshot.AppQueryFailure {
	var out workspacesnapshot.AppQueryFailure
	out.Status = v.Status
	out.Scope = snapshotPointer(v.Scope, encodeAppFilterState)
	out.Kind = v.Kind
	out.Query = encodeGitreadQuery(v.Query)
	out.Revision = v.Revision
	out.All = v.All
	out.Error = v.Error
	return out
}
func decodeAppQueryFailure(v workspacesnapshot.AppQueryFailure) QueryFailure {
	var out QueryFailure
	out.Status = v.Status
	out.Scope = snapshotPointer(v.Scope, decodeAppFilterState)
	out.Kind = v.Kind
	out.Query = decodeGitreadQuery(v.Query)
	out.Revision = v.Revision
	out.All = v.All
	out.Error = v.Error
	return out
}
func encodeAppPageInputs(v pageInputs) workspacesnapshot.AppPageInputs {
	var out workspacesnapshot.AppPageInputs
	out.EditingTerm = v.EditingTerm
	out.Find, out.ComparisonFind = v.Find, v.ComparisonFind
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.FileFilter = v.FileFilter
	out.Regexp = v.Regexp
	out.Follow = v.Follow
	out.Filters = snapshotSlice(v.Filters, func(v0 gitread.HistoryFilter) workspacesnapshot.GitreadHistoryFilter {
		return encodeGitreadHistoryFilter(v0)
	})
	out.FilterDraft = encodeGitreadHistoryFilter(v.FilterDraft)
	out.FiltersOpen = v.FiltersOpen
	out.ConditionsHidden = v.ConditionsHidden
	out.CompareA = v.CompareA
	out.CompareB = v.CompareB
	out.SearchRecordsOpen = v.SearchRecordsOpen
	out.SearchRecordsFilter = v.SearchRecordsFilter
	return out
}
func decodeAppPageInputs(v workspacesnapshot.AppPageInputs) pageInputs {
	var out pageInputs
	out.EditingTerm = v.EditingTerm
	out.Find, out.ComparisonFind = v.Find, v.ComparisonFind
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.FileFilter = v.FileFilter
	out.Regexp = v.Regexp
	out.Follow = v.Follow
	out.Filters = snapshotSlice(v.Filters, func(v0 workspacesnapshot.GitreadHistoryFilter) gitread.HistoryFilter {
		return decodeGitreadHistoryFilter(v0)
	})
	out.FilterDraft = decodeGitreadHistoryFilter(v.FilterDraft)
	out.FiltersOpen = v.FiltersOpen
	out.ConditionsHidden = v.ConditionsHidden
	out.CompareA = v.CompareA
	out.CompareB = v.CompareB
	out.SearchRecordsOpen = v.SearchRecordsOpen
	out.SearchRecordsFilter = v.SearchRecordsFilter
	return out
}
func encodeAppPageReading(v pageReading) workspacesnapshot.AppPageReading {
	var out workspacesnapshot.AppPageReading
	out.SourceDigest, out.DiffDigest = v.SourceDigest, v.DiffDigest
	out.DiffSplitPercent = v.DiffSplitPercent
	out.TagX = v.TagX
	out.TagY = v.TagY
	out.MatchesAnchor = snapshotPointer(v.MatchesAnchor, func(v0 searchread.Target) workspacesnapshot.SearchreadTarget { return encodeSearchreadTarget(v0) })
	out.MatchesColumnVersion = v.MatchesColumnVersion
	out.BlameColumnVersion = v.BlameColumnVersion
	out.FilesColumnVersion = v.FilesColumnVersion
	out.FilesAnchor = v.FilesAnchor
	out.HistoryColumnVersion = v.HistoryColumnVersion
	out.ImageX = v.ImageX
	out.ImageY = v.ImageY
	out.InfoX = v.InfoX
	out.InfoY = v.InfoY
	out.ConditionX = v.ConditionX
	out.ConditionY = v.ConditionY
	out.History = encodeUiListPosition(v.History)
	out.Files = encodeUiListPosition(v.Files)
	out.Blame = encodeUiListPosition(v.Blame)
	out.Matches = encodeUiListPosition(v.Matches)
	out.Columns = encodeUiTableLayout(v.Columns)
	out.FilesColumns = encodeUiTableLayout(v.FilesColumns)
	out.BlameColumns = encodeUiTableLayout(v.BlameColumns)
	out.MatchesColumns = encodeUiTableLayout(v.MatchesColumns)
	out.GraphX = v.GraphX
	out.HistoryCursor = v.HistoryCursor
	out.Code = snapshotPointer(v.Code, func(v0 stdreader.ReadingState) workspacesnapshot.EditorReadingState {
		return encodeEditorReadingState(v0)
	})
	out.Diff = snapshotPointer(v.Diff, func(v0 stdreader.DiffReadingState) workspacesnapshot.EditorDiffReadingState {
		return encodeEditorDiffReadingState(v0)
	})
	out.MarkdownX = v.MarkdownX
	out.MarkdownY = v.MarkdownY
	out.TOCOpen = v.TOCOpen
	out.TOCFilter = v.TOCFilter
	out.DiagramModes = snapshotMap(v.DiagramModes, func(v0 string) string { return v0 })
	out.SearchX = v.SearchX
	out.SearchY = v.SearchY
	out.SearchSplit = v.SearchSplit
	out.MatchSelected = snapshotSlice(v.MatchSelected, func(v0 int) int { return v0 })
	out.MatchRow = v.MatchRow
	out.MatchTarget = snapshotPointer(v.MatchTarget, func(v0 searchread.Target) workspacesnapshot.SearchreadTarget { return encodeSearchreadTarget(v0) })
	out.MatchSelectedTargets = snapshotSlice(v.MatchSelectedTargets, func(v0 searchread.Target) workspacesnapshot.SearchreadTarget { return encodeSearchreadTarget(v0) })
	out.Zoom = v.Zoom
	out.ImageFit = v.ImageFit
	return out
}
func decodeAppPageReading(v workspacesnapshot.AppPageReading) pageReading {
	var out pageReading
	out.SourceDigest, out.DiffDigest = v.SourceDigest, v.DiffDigest
	out.DiffSplitPercent = v.DiffSplitPercent
	out.TagX = v.TagX
	out.TagY = v.TagY
	out.MatchesAnchor = snapshotPointer(v.MatchesAnchor, func(v0 workspacesnapshot.SearchreadTarget) searchread.Target { return decodeSearchreadTarget(v0) })
	out.MatchesColumnVersion = v.MatchesColumnVersion
	out.BlameColumnVersion = v.BlameColumnVersion
	out.FilesColumnVersion = v.FilesColumnVersion
	out.FilesAnchor = v.FilesAnchor
	out.HistoryColumnVersion = v.HistoryColumnVersion
	out.ImageX = v.ImageX
	out.ImageY = v.ImageY
	out.InfoX = v.InfoX
	out.InfoY = v.InfoY
	out.ConditionX = v.ConditionX
	out.ConditionY = v.ConditionY
	out.History = decodeUiListPosition(v.History)
	out.Files = decodeUiListPosition(v.Files)
	out.Blame = decodeUiListPosition(v.Blame)
	out.Matches = decodeUiListPosition(v.Matches)
	out.Columns = decodeUiTableLayout(v.Columns)
	out.FilesColumns = decodeUiTableLayout(v.FilesColumns)
	out.BlameColumns = decodeUiTableLayout(v.BlameColumns)
	out.MatchesColumns = decodeUiTableLayout(v.MatchesColumns)
	out.GraphX = v.GraphX
	out.HistoryCursor = v.HistoryCursor
	out.Code = snapshotPointer(v.Code, func(v0 workspacesnapshot.EditorReadingState) stdreader.ReadingState {
		return decodeEditorReadingState(v0)
	})
	out.Diff = snapshotPointer(v.Diff, func(v0 workspacesnapshot.EditorDiffReadingState) stdreader.DiffReadingState {
		return decodeEditorDiffReadingState(v0)
	})
	out.MarkdownX = v.MarkdownX
	out.MarkdownY = v.MarkdownY
	out.TOCOpen = v.TOCOpen
	out.TOCFilter = v.TOCFilter
	out.DiagramModes = snapshotMap(v.DiagramModes, func(v0 string) string { return v0 })
	out.SearchX = v.SearchX
	out.SearchY = v.SearchY
	out.SearchSplit = v.SearchSplit
	out.MatchSelected = snapshotSlice(v.MatchSelected, func(v0 int) int { return v0 })
	out.MatchRow = v.MatchRow
	out.MatchTarget = snapshotPointer(v.MatchTarget, func(v0 workspacesnapshot.SearchreadTarget) searchread.Target { return decodeSearchreadTarget(v0) })
	out.MatchSelectedTargets = snapshotSlice(v.MatchSelectedTargets, func(v0 workspacesnapshot.SearchreadTarget) searchread.Target { return decodeSearchreadTarget(v0) })
	out.Zoom = v.Zoom
	out.ImageFit = v.ImageFit
	return out
}
func encodeSearchreadTarget(v searchread.Target) workspacesnapshot.SearchreadTarget {
	var out workspacesnapshot.SearchreadTarget
	out.Path = v.Path
	out.Line = v.Line
	return out
}
func decodeSearchreadTarget(v workspacesnapshot.SearchreadTarget) searchread.Target {
	var out searchread.Target
	out.Path = v.Path
	out.Line = v.Line
	return out
}
func encodeGitreadQuery(v gitread.Query) workspacesnapshot.GitreadQuery {
	var out workspacesnapshot.GitreadQuery
	out.Filters = snapshotSlice(v.Filters, func(v0 gitread.HistoryFilter) workspacesnapshot.GitreadHistoryFilter {
		return encodeGitreadHistoryFilter(v0)
	})
	out.Order = v.Order
	out.Tips = snapshotSlice(v.Tips, func(v0 string) string { return v0 })
	out.Exact = snapshotSlice(v.Exact, func(v0 string) string { return v0 })
	out.Skip = v.Skip
	out.Limit = v.Limit
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.Follow = v.Follow
	out.Regexp = v.Regexp
	return out
}
func decodeGitreadQuery(v workspacesnapshot.GitreadQuery) gitread.Query {
	var out gitread.Query
	out.Filters = snapshotSlice(v.Filters, func(v0 workspacesnapshot.GitreadHistoryFilter) gitread.HistoryFilter {
		return decodeGitreadHistoryFilter(v0)
	})
	out.Order = v.Order
	out.Tips = snapshotSlice(v.Tips, func(v0 string) string { return v0 })
	out.Exact = snapshotSlice(v.Exact, func(v0 string) string { return v0 })
	out.Skip = v.Skip
	out.Limit = v.Limit
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.Follow = v.Follow
	out.Regexp = v.Regexp
	return out
}
func encodeGitreadComparison(v gitread.Comparison) workspacesnapshot.GitreadComparison {
	var out workspacesnapshot.GitreadComparison
	out.Old = v.Old
	out.New = v.New
	out.Scope = v.Scope
	out.IgnoreSpace = v.IgnoreSpace
	return out
}
func decodeGitreadComparison(v workspacesnapshot.GitreadComparison) gitread.Comparison {
	var out gitread.Comparison
	out.Old = v.Old
	out.New = v.New
	out.Scope = v.Scope
	out.IgnoreSpace = v.IgnoreSpace
	return out
}
func encodeAppDefinitionDraft(v definitionDraft) workspacesnapshot.AppDefinitionDraft {
	var out workspacesnapshot.AppDefinitionDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Kind = v.Kind
	out.BaseKey = v.BaseKey
	out.SelectedStep = v.SelectedStep
	out.BaseRevision = v.BaseRevision
	out.Inputs = snapshotSlice(v.Inputs, func(v0 definitionInputDraft) workspacesnapshot.AppDefinitionInputDraft {
		return encodeAppDefinitionInputDraft(v0)
	})
	out.Steps = snapshotSlice(v.Steps, func(v0 definitionStepDraft) workspacesnapshot.AppDefinitionStepDraft {
		return encodeAppDefinitionStepDraft(v0)
	})
	out.Source = snapshotPointer(v.Source, func(v0 string) string { return v0 })
	out.Reading = snapshotPointer(v.Reading, func(v0 stdreader.ReadingState) workspacesnapshot.EditorReadingState {
		return encodeEditorReadingState(v0)
	})
	return out
}
func decodeAppDefinitionDraft(v workspacesnapshot.AppDefinitionDraft) definitionDraft {
	var out definitionDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Kind = v.Kind
	out.BaseKey = v.BaseKey
	out.SelectedStep = v.SelectedStep
	out.BaseRevision = v.BaseRevision
	out.Inputs = snapshotSlice(v.Inputs, func(v0 workspacesnapshot.AppDefinitionInputDraft) definitionInputDraft {
		return decodeAppDefinitionInputDraft(v0)
	})
	out.Steps = snapshotSlice(v.Steps, func(v0 workspacesnapshot.AppDefinitionStepDraft) definitionStepDraft {
		return decodeAppDefinitionStepDraft(v0)
	})
	out.Source = snapshotPointer(v.Source, func(v0 string) string { return v0 })
	out.Reading = snapshotPointer(v.Reading, func(v0 workspacesnapshot.EditorReadingState) stdreader.ReadingState {
		return decodeEditorReadingState(v0)
	})
	return out
}
func encodeAppUICommandError(v cmdkernel.Error) workspacesnapshot.AppUICommandError {
	var out workspacesnapshot.AppUICommandError
	out.Code = v.Code
	out.Message = v.Message
	return out
}
func decodeAppUICommandError(v workspacesnapshot.AppUICommandError) cmdkernel.Error {
	var out cmdkernel.Error
	out.Code = v.Code
	out.Message = v.Message
	return out
}
func encodeAppUISequenceStep(v UISequenceStep) workspacesnapshot.AppUISequenceStep {
	var out workspacesnapshot.AppUISequenceStep
	out.RequestID = v.RequestID
	out.ParentID = v.ParentID
	out.StepID = v.StepID
	out.CommandID = v.CommandID
	out.Status = v.Status
	out.Revision = v.Revision
	out.Effect = v.Effect
	out.Error = snapshotPointer(v.Error, func(v0 cmdkernel.Error) workspacesnapshot.AppUICommandError { return encodeAppUICommandError(v0) })
	out.Outputs = snapshotMap(v.Outputs, func(v0 string) string { return v0 })
	return out
}
func decodeAppUISequenceStep(v workspacesnapshot.AppUISequenceStep) UISequenceStep {
	var out UISequenceStep
	out.RequestID = v.RequestID
	out.ParentID = v.ParentID
	out.StepID = v.StepID
	out.CommandID = v.CommandID
	out.Status = v.Status
	out.Revision = v.Revision
	out.Effect = v.Effect
	out.Error = snapshotPointer(v.Error, func(v0 workspacesnapshot.AppUICommandError) cmdkernel.Error { return decodeAppUICommandError(v0) })
	out.Outputs = snapshotMap(v.Outputs, func(v0 string) string { return v0 })
	return out
}
func encodeCatalogstateState(v catalog.Window) workspacesnapshot.CatalogstateState {
	var out workspacesnapshot.CatalogstateState
	out.Section = v.Section
	out.ProfileSelected = v.ProfileSelected
	out.Open = v.Open
	out.Query = v.Query
	out.Mode = v.Mode
	out.Selected = v.Selected
	return out
}
func decodeCatalogstateState(v workspacesnapshot.CatalogstateState) catalog.Window {
	var out catalog.Window
	out.Section = v.Section
	out.ProfileSelected = v.ProfileSelected
	out.Open = v.Open
	out.Query = v.Query
	out.Mode = v.Mode
	out.Selected = v.Selected
	return out
}
func encodeAppProfileDraft(v connectionform.Draft) workspacesnapshot.AppProfileDraft {
	var out workspacesnapshot.AppProfileDraft
	out.Name = v.Name
	out.Backend = v.Backend
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Connection = v.Connection
	return out
}
func decodeAppProfileDraft(v workspacesnapshot.AppProfileDraft) connectionform.Draft {
	var out connectionform.Draft
	out.Name = v.Name
	out.Backend = v.Backend
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Connection = v.Connection
	return out
}
func encodeAppCatalogDraft(v catalog.Draft) workspacesnapshot.AppCatalogDraft {
	var out workspacesnapshot.AppCatalogDraft
	out.Baseline = v.Baseline
	out.Connection = v.Connection
	out.Execution = v.Execution
	out.Kind = v.Kind
	out.Path = v.Path
	out.Name = v.Name
	out.Group = v.Group
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Favorite = v.Favorite
	return out
}
func decodeAppCatalogDraft(v workspacesnapshot.AppCatalogDraft) catalog.Draft {
	var out catalog.Draft
	out.Baseline = v.Baseline
	out.Connection = v.Connection
	out.Execution = v.Execution
	out.Kind = v.Kind
	out.Path = v.Path
	out.Name = v.Name
	out.Group = v.Group
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Favorite = v.Favorite
	return out
}
func encodeThemeeditDefinition(v themeedit.Definition) workspacesnapshot.ThemeeditDefinition {
	var out workspacesnapshot.ThemeeditDefinition
	out.Version = v.Version
	out.ID = v.ID
	out.Name = v.Name
	out.Base = v.Base
	out.Colors = snapshotMap(v.Colors, func(v0 string) string { return v0 })
	return out
}
func decodeThemeeditDefinition(v workspacesnapshot.ThemeeditDefinition) themeedit.Definition {
	var out themeedit.Definition
	out.Version = v.Version
	out.ID = v.ID
	out.Name = v.Name
	out.Base = v.Base
	out.Colors = snapshotMap(v.Colors, func(v0 string) string { return v0 })
	return out
}
func encodeEditorReadingState(v stdreader.ReadingState) workspacesnapshot.EditorReadingState {
	var out workspacesnapshot.EditorReadingState
	out.Selections = snapshotSlice(v.Selections, func(v0 editor.Selection) workspacesnapshot.EditorSelection { return encodeEditorSelection(v0) })
	out.FindScope = snapshotSlice(v.FindScope, func(v0 editor.Selection) workspacesnapshot.EditorSelection { return encodeEditorSelection(v0) })
	out.X = v.X
	out.Y = v.Y
	out.AnchorLine = v.AnchorLine
	out.AnchorOffset = v.AnchorOffset
	out.Folds = snapshotSlice(v.Folds, func(v0 [2]int) [2]int {
		return func() [2]int {
			var out [2]int
			for i := range v0 {
				out[i] = v0[i]
			}
			return out
		}()
	})
	out.FindOpen = v.FindOpen
	out.ReplaceOpen = v.ReplaceOpen
	out.CaseSensitive = v.CaseSensitive
	out.WholeWord = v.WholeWord
	out.Regex = v.Regex
	out.InSelection = v.InSelection
	out.Find = v.Find
	out.Replace = v.Replace
	out.GoToOpen = v.GoToOpen
	out.GoToText = v.GoToText
	out.GoToOrigin = snapshotPointer(v.GoToOrigin, func(v0 stdreader.ReadingOrigin) workspacesnapshot.EditorReadingOrigin {
		return encodeEditorReadingOrigin(v0)
	})
	return out
}
func decodeEditorReadingState(v workspacesnapshot.EditorReadingState) stdreader.ReadingState {
	var out stdreader.ReadingState
	out.Selections = snapshotSlice(v.Selections, func(v0 workspacesnapshot.EditorSelection) editor.Selection { return decodeEditorSelection(v0) })
	out.FindScope = snapshotSlice(v.FindScope, func(v0 workspacesnapshot.EditorSelection) editor.Selection { return decodeEditorSelection(v0) })
	out.X = v.X
	out.Y = v.Y
	out.AnchorLine = v.AnchorLine
	out.AnchorOffset = v.AnchorOffset
	out.Folds = snapshotSlice(v.Folds, func(v0 [2]int) [2]int {
		return func() [2]int {
			var out [2]int
			for i := range v0 {
				out[i] = v0[i]
			}
			return out
		}()
	})
	out.FindOpen = v.FindOpen
	out.ReplaceOpen = v.ReplaceOpen
	out.CaseSensitive = v.CaseSensitive
	out.WholeWord = v.WholeWord
	out.Regex = v.Regex
	out.InSelection = v.InSelection
	out.Find = v.Find
	out.Replace = v.Replace
	out.GoToOpen = v.GoToOpen
	out.GoToText = v.GoToText
	out.GoToOrigin = snapshotPointer(v.GoToOrigin, func(v0 workspacesnapshot.EditorReadingOrigin) stdreader.ReadingOrigin {
		return decodeEditorReadingOrigin(v0)
	})
	return out
}
func encodeViewstateNumberDraft(v viewstate.NumberDraft) workspacesnapshot.ViewstateNumberDraft {
	var out workspacesnapshot.ViewstateNumberDraft
	out.Valid = v.Valid
	out.Draft = v.Draft
	out.Initialized = v.Initialized
	return out
}
func decodeViewstateNumberDraft(v workspacesnapshot.ViewstateNumberDraft) viewstate.NumberDraft {
	var out viewstate.NumberDraft
	out.Valid = v.Valid
	out.Draft = v.Draft
	out.Initialized = v.Initialized
	return out
}
func encodeViewstateInputReading(v viewstate.InputReading) workspacesnapshot.ViewstateInputReading {
	var out workspacesnapshot.ViewstateInputReading
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}
func decodeViewstateInputReading(v workspacesnapshot.ViewstateInputReading) viewstate.InputReading {
	var out viewstate.InputReading
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}
func encodeDiagnosticConfig(v diagnostic.Config) workspacesnapshot.DiagnosticConfig {
	var out workspacesnapshot.DiagnosticConfig
	out.Level = v.Level
	out.Save = v.Save
	out.CaptureGit = v.CaptureGit
	out.FileMiB = v.FileMiB
	out.Files = v.Files
	out.Days = v.Days
	out.OutputKiB = v.OutputKiB
	return out
}
func decodeDiagnosticConfig(v workspacesnapshot.DiagnosticConfig) diagnostic.Config {
	var out diagnostic.Config
	out.Level = v.Level
	out.Save = v.Save
	out.CaptureGit = v.CaptureGit
	out.FileMiB = v.FileMiB
	out.Files = v.Files
	out.Days = v.Days
	out.OutputKiB = v.OutputKiB
	return out
}
func encodeAppUIStateToken(v cmdkernel.StateToken) workspacesnapshot.AppUIStateToken {
	var out workspacesnapshot.AppUIStateToken
	out.Run = v.Run
	out.Revision = v.Revision
	return out
}
func decodeAppUIStateToken(v workspacesnapshot.AppUIStateToken) cmdkernel.StateToken {
	var out cmdkernel.StateToken
	out.Run = v.Run
	out.Revision = v.Revision
	return out
}
func encodeGitreadHistoryFilter(v gitread.HistoryFilter) workspacesnapshot.GitreadHistoryFilter {
	var out workspacesnapshot.GitreadHistoryFilter
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	return out
}
func decodeGitreadHistoryFilter(v workspacesnapshot.GitreadHistoryFilter) gitread.HistoryFilter {
	var out gitread.HistoryFilter
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	return out
}
func encodeUiTableLayout(v ui.TableLayout) workspacesnapshot.UiTableLayout {
	var out workspacesnapshot.UiTableLayout
	out.Order = snapshotSlice(v.Order, func(v0 string) string { return v0 })
	out.Widths = snapshotMap(v.Widths, func(v0 float32) float32 { return v0 })
	return out
}
func decodeUiTableLayout(v workspacesnapshot.UiTableLayout) ui.TableLayout {
	var out ui.TableLayout
	out.Order = snapshotSlice(v.Order, func(v0 string) string { return v0 })
	out.Widths = snapshotMap(v.Widths, func(v0 float32) float32 { return v0 })
	return out
}
func encodeEditorDiffReadingState(v stdreader.DiffReadingState) workspacesnapshot.EditorDiffReadingState {
	var out workspacesnapshot.EditorDiffReadingState
	out.Sides = func() [2]workspacesnapshot.EditorReadingState {
		var out [2]workspacesnapshot.EditorReadingState
		for i := range v.Sides {
			out[i] = encodeEditorReadingState(v.Sides[i])
		}
		return out
	}()
	out.Y = v.Y
	out.OldActive = v.OldActive
	out.Revealed = snapshotSlice(v.Revealed, func(v0 [2]int) [2]int {
		return func() [2]int {
			var out [2]int
			for i := range v0 {
				out[i] = v0[i]
			}
			return out
		}()
	})
	out.Selected = encodeEditorDiffLineRange(v.Selected)
	out.HasSelection = v.HasSelection
	out.ExpandUnchanged = v.ExpandUnchanged
	return out
}
func decodeEditorDiffReadingState(v workspacesnapshot.EditorDiffReadingState) stdreader.DiffReadingState {
	var out stdreader.DiffReadingState
	out.Sides = func() [2]stdreader.ReadingState {
		var out [2]stdreader.ReadingState
		for i := range v.Sides {
			out[i] = decodeEditorReadingState(v.Sides[i])
		}
		return out
	}()
	out.Y = v.Y
	out.OldActive = v.OldActive
	out.Revealed = snapshotSlice(v.Revealed, func(v0 [2]int) [2]int {
		return func() [2]int {
			var out [2]int
			for i := range v0 {
				out[i] = v0[i]
			}
			return out
		}()
	})
	out.Selected = decodeEditorDiffLineRange(v.Selected)
	out.HasSelection = v.HasSelection
	out.ExpandUnchanged = v.ExpandUnchanged
	return out
}
func encodeAppDefinitionInputDraft(v definitionInputDraft) workspacesnapshot.AppDefinitionInputDraft {
	var out workspacesnapshot.AppDefinitionInputDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Type = v.Type
	out.Options = v.Options
	out.Required = v.Required
	return out
}
func decodeAppDefinitionInputDraft(v workspacesnapshot.AppDefinitionInputDraft) definitionInputDraft {
	var out definitionInputDraft
	out.ID = v.ID
	out.Name = v.Name
	out.Type = v.Type
	out.Options = v.Options
	out.Required = v.Required
	return out
}
func encodeAppDefinitionStepDraft(v definitionStepDraft) workspacesnapshot.AppDefinitionStepDraft {
	var out workspacesnapshot.AppDefinitionStepDraft
	out.Raw = v.Raw
	out.ID = v.ID
	out.Command = v.Command
	out.Version = v.Version
	out.Arguments = v.Arguments
	out.Bindings = snapshotSlice(v.Bindings, func(v0 definitionBindingDraft) workspacesnapshot.AppDefinitionBindingDraft {
		return encodeAppDefinitionBindingDraft(v0)
	})
	return out
}
func decodeAppDefinitionStepDraft(v workspacesnapshot.AppDefinitionStepDraft) definitionStepDraft {
	var out definitionStepDraft
	out.Raw = v.Raw
	out.ID = v.ID
	out.Command = v.Command
	out.Version = v.Version
	out.Arguments = v.Arguments
	out.Bindings = snapshotSlice(v.Bindings, func(v0 workspacesnapshot.AppDefinitionBindingDraft) definitionBindingDraft {
		return decodeAppDefinitionBindingDraft(v0)
	})
	return out
}
func encodeEditorSelection(v editor.Selection) workspacesnapshot.EditorSelection {
	var out workspacesnapshot.EditorSelection
	out.Anchor = v.Anchor
	out.Head = v.Head
	return out
}
func decodeEditorSelection(v workspacesnapshot.EditorSelection) editor.Selection {
	var out editor.Selection
	out.Anchor = v.Anchor
	out.Head = v.Head
	return out
}
func encodeEditorReadingOrigin(v stdreader.ReadingOrigin) workspacesnapshot.EditorReadingOrigin {
	var out workspacesnapshot.EditorReadingOrigin
	out.X = v.X
	out.Y = v.Y
	return out
}
func decodeEditorReadingOrigin(v workspacesnapshot.EditorReadingOrigin) stdreader.ReadingOrigin {
	var out stdreader.ReadingOrigin
	out.X = v.X
	out.Y = v.Y
	return out
}
func encodeEditorDiffLineRange(v editor.DiffLineRange) workspacesnapshot.EditorDiffLineRange {
	var out workspacesnapshot.EditorDiffLineRange
	out.Side = encodeEditorDiffSide(v.Side)
	out.Start = v.Start
	out.End = v.End
	return out
}
func decodeEditorDiffLineRange(v workspacesnapshot.EditorDiffLineRange) editor.DiffLineRange {
	var out editor.DiffLineRange
	out.Side = decodeEditorDiffSide(v.Side)
	out.Start = v.Start
	out.End = v.End
	return out
}
func encodeAppDefinitionBindingDraft(v definitionBindingDraft) workspacesnapshot.AppDefinitionBindingDraft {
	var out workspacesnapshot.AppDefinitionBindingDraft
	out.ID = v.ID
	out.Argument = v.Argument
	out.Source = v.Source
	out.Input = v.Input
	out.Step = v.Step
	out.Field = v.Field
	return out
}
func decodeAppDefinitionBindingDraft(v workspacesnapshot.AppDefinitionBindingDraft) definitionBindingDraft {
	var out definitionBindingDraft
	out.ID = v.ID
	out.Argument = v.Argument
	out.Source = v.Source
	out.Input = v.Input
	out.Step = v.Step
	out.Field = v.Field
	return out
}
func encodeEditorDiffSide(v editor.DiffSide) workspacesnapshot.EditorDiffSide {
	return workspacesnapshot.EditorDiffSide(v)
}
func decodeEditorDiffSide(v workspacesnapshot.EditorDiffSide) editor.DiffSide {
	return editor.DiffSide(v)
}

func encodePageSidebar(v savedSidebar) workspacesnapshot.AppPageSidebar {
	return workspacesnapshot.AppPageSidebar{Filter: v.Filter, Sort: v.Sort, Mode: v.Mode, Cursor: v.Cursor, Collapsed: snapshotMap(v.Collapsed, func(x bool) bool { return x }), FilterCollapsed: snapshotMap(v.FilterCollapsed, func(x bool) bool { return x }), GroupSort: snapshotMap(v.GroupSort, encodeAppSidebarOrder), Position: encodeUiListPosition(v.Position)}
}
func decodePageSidebar(v workspacesnapshot.AppPageSidebar) savedSidebar {
	return savedSidebar{Filter: v.Filter, Sort: v.Sort, Mode: v.Mode, Cursor: v.Cursor, Collapsed: snapshotMap(v.Collapsed, func(x bool) bool { return x }), FilterCollapsed: snapshotMap(v.FilterCollapsed, func(x bool) bool { return x }), GroupSort: snapshotMap(v.GroupSort, decodeAppSidebarOrder), Position: decodeUiListPosition(v.Position)}
}

// Retain the optional field exactly as read for pending snapshots and existing undo receipts.
func cloneSavedPageReadingOptions(v *workspacesnapshot.AppPageReadingOptions) *workspacesnapshot.AppPageReadingOptions {
	if v == nil {
		return nil
	}
	copy := *v
	copy.SourceWrap = snapshotPointer(v.SourceWrap, func(value bool) bool { return value })
	return &copy
}

func encodePageReadingOptions(v *pageReadingOptions) *workspacesnapshot.AppPageReadingOptions {
	if v == nil {
		return nil
	}
	return &workspacesnapshot.AppPageReadingOptions{SourceWrap: preferences.SourceWrap(v.Wrap, v.SourceWrap), Layout: v.Layout, Wrap: v.Wrap, ShowWhitespace: v.ShowWhitespace, Context: v.Context}
}
func decodePageReadingOptions(v *workspacesnapshot.AppPageReadingOptions) *pageReadingOptions {
	if v == nil {
		return nil
	}
	return &pageReadingOptions{SourceWrap: preferences.SourceWraps(v.Wrap, v.SourceWrap), Layout: v.Layout, Wrap: v.Wrap, ShowWhitespace: v.ShowWhitespace, Context: v.Context}
}

func cloneFilesModeReading(v *workspacesnapshot.AppFilesModeReading) *workspacesnapshot.AppFilesModeReading {
	if v == nil {
		return nil
	}
	next := *v
	next.OpenDirs = slices.Clone(v.OpenDirs)
	return &next
}
