package app

import (
	"crypto/sha256"
	"encoding/json"

	"fmt"
	"maps"
	"slices"
	"sort"
	"time"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/external"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/keyboard"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/restart"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/filecontent"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/operation"
	"xggit/internal/workspacesnapshot"
)

type UIJobState struct {
	Lifecycle       *feature.LifecycleSummary `json:"lifecycle,omitempty"`
	Cancel          *UICommandRequest         `json:"cancel,omitempty"`
	ExecutionID     string                    `json:"executionId,omitempty"`
	ExecutionTaskID uint64                    `json:"executionTaskId,omitempty"`
	SourceID        string                    `json:"sourceId,omitempty"`
	Binding         *gitread.BindingInfo      `json:"executionBinding,omitempty"`
	Executor        gitread.Executor          `json:"gitExecutor"`
	Name            string                    `json:"name"`
	Owner           string                    `json:"owner,omitempty"`
	Generation      uint64                    `json:"generation"`
	Loading         bool                      `json:"loading"`
	Error           string                    `json:"error,omitempty"`
}
type UIPageState struct {
	HistorySearch          *UIHistorySearch         `json:"historySearch,omitempty"`
	Collaboration          collaborationView        `json:"collaboration"`
	WorkingComments        *UIWorkingComments       `json:"workingComments,omitempty"`
	ExternalDirty          bool                     `json:"externalDirty,omitempty"`
	RefreshPending         bool                     `json:"refreshPending"`
	RelatedOrigin          string                   `json:"relatedOrigin,omitempty"`
	RequestedQuery         *QueryFailure            `json:"requestedQuery,omitempty"`
	EffectiveOptions       pageReadingOptions       `json:"effectiveOptions"`
	Sidebar                *UIPageSidebarState      `json:"sidebar"`
	ReferenceScope         *UIReferenceScopeState   `json:"referenceScope,omitempty"`
	FileHistoryStart       string                   `json:"fileHistoryStart,omitempty"`
	BlameRevision          string                   `json:"blameRevision,omitempty"`
	CopyTargets            []UICopyTarget           `json:"copyTargets"`
	FilesColumns           *feature.ColumnsState    `json:"filesColumns,omitempty"`
	HistoryColumns         *feature.ColumnsState    `json:"historyColumns,omitempty"`
	PreviewResourceRead    string                   `json:"previewResourceRead,omitempty"`
	PreviewResourceError   string                   `json:"previewResourceError,omitempty"`
	PrimaryReady           bool                     `json:"primaryReady"`
	SearchSplitPercent     float32                  `json:"searchSplitPercent,omitempty"`
	DiffSplitPercent       float32                  `json:"diffSplitPercent,omitempty"`
	Graph                  *UIHistoryGraphState     `json:"graph,omitempty"`
	HistoryWindow          *UIHistoryWindow         `json:"historyWindow,omitempty"`
	InfoOpen               bool                     `json:"commitInfoOpen"`
	CommitInfoHeight       float32                  `json:"commitInfoHeight,omitempty"`
	OnlyFile               bool                     `json:"onlyFile"`
	Follow                 bool                     `json:"followRenames"`
	ImageFit               bool                     `json:"imageFit,omitempty"`
	ImageZoom              float32                  `json:"imageZoom"`
	Markdown               *UIMarkdownState         `json:"markdown,omitempty"`
	ComparisonOptions      *UIComparisonOptions     `json:"comparisonOptions,omitempty"`
	Tag                    *tag.Summary             `json:"tag,omitempty"`
	DirectoryRead          *UIDirectoryRead         `json:"directoryRead,omitempty"`
	DirectoryReadPaused    bool                     `json:"directoryReadPaused"`
	FilesView              *UIFilesViewState        `json:"filesView,omitempty"`
	FileTreeToken          string                   `json:"fileTreeToken,omitempty"`
	FileDirectories        []UIFileDirectory        `json:"fileDirectories"`
	FileDirectoryCount     int                      `json:"fileDirectoryCount"`
	FileDirectoriesOmitted int                      `json:"fileDirectoriesOmitted"`
	FileRequest            *UIFileRequest           `json:"fileRequest,omitempty"`
	SelectionState         *UIHistorySelectionState `json:"selectionState,omitempty"`
	SelectedTarget         *UIReadingTarget         `json:"selectedTarget,omitempty"`
	DisplayedTarget        *UIReadingTarget         `json:"displayedTarget,omitempty"`
	ReadingPending         bool                     `json:"readingPending,omitempty"`
	ReadingError           string                   `json:"readingError,omitempty"`
	AppliedCodeQuery       *UIAppliedCodeQuery      `json:"appliedCodeQuery,omitempty"`
	FailedQuery            *UIQueryFailure          `json:"failedQuery,omitempty"`
	Content                *UIContentState          `json:"content,omitempty"`
	SearchColumns          *feature.ColumnsState    `json:"searchColumns,omitempty"`
	BlameColumns           *feature.ColumnsState    `json:"blameColumns,omitempty"`
	BlameNavigation        *UIBlameNavigation       `json:"blameNavigation,omitempty"`
	ResultNavigation       *UIResultNavigation      `json:"resultNavigation,omitempty"`
	AvailableFileViews     []string                 `json:"availableFileViews"`
	Diff                   *UIDiffState             `json:"diff,omitempty"`
	ExpandedDirectories    []string                 `json:"expandedDirectories"`
	DetailFocused          bool                     `json:"detailFocused"`
	Reading                *readingSummary          `json:"reading,omitempty"`
	AvailableFileSides     []string                 `json:"availableFileSides"`
	PendingDetailMode      string                   `json:"pendingDetailMode,omitempty"`
	DetailMode             string                   `json:"detailMode"`
	ContentMessage         string                   `json:"contentMessage,omitempty"`
	ID                     string                   `json:"id"`
	Kind                   string                   `json:"kind"`
	Title                  string                   `json:"title"`
	Worktree               string                   `json:"worktree"`
	Active                 bool                     `json:"active"`
	Commit                 string                   `json:"commit,omitempty"`
	Selected               []string                 `json:"selectedCommits,omitempty"`
	Comparison             gitread.Comparison       `json:"comparison"`
	File                   string                   `json:"file,omitempty"`
	FileMode               string                   `json:"fileMode"`
	WorkingCounts          map[string]int           `json:"workingCounts,omitempty"`
	Scope                  string                   `json:"scope,omitempty"`
	Applied                gitread.Query            `json:"appliedQuery"`
	Draft                  *pageInputs              `json:"inputDrafts"`
	HistoryState           string                   `json:"historyState"`
	DetailState            string                   `json:"detailState"`
	FileState              string                   `json:"fileState"`
	TreeState              string                   `json:"treeState"`
	LoadedCommits          int                      `json:"loadedCommitCount"`
	More                   bool                     `json:"hasMoreHistory"`
	LoadedFiles            int                      `json:"loadedFileCount"`
	DetailsVisible         bool                     `json:"detailsVisible"`
	DetailsAvailable       bool                     `json:"detailsAvailable"`
	FilesVisible           bool                     `json:"filesVisible"`
	TreeCollapsed          bool                     `json:"treeCollapsed"`
}
type UIRepositoryState struct {
	DisplayLabel              string                 `json:"displayLabel"`
	Freshness                 external.Freshness     `json:"freshness"`
	Favorites                 *favorites.Report      `json:"favorites"`
	SidebarPreferences        *sidebar.Report        `json:"sidebarPreferences"`
	ReferenceScope            *UIReferenceScopeState `json:"referenceScope,omitempty"`
	SearchRecords             []UISearchRecordState  `json:"searchRecords"`
	SearchRecordCount         int                    `json:"searchRecordCount"`
	SearchRecordsOmitted      int                    `json:"searchRecordsOmitted"`
	SidebarDirectories        []UISidebarDirectory   `json:"sidebarDirectories"`
	LocationRequest           *UILocationRequest     `json:"locationRequest,omitempty"`
	RecentPages               []UIRecentPageState    `json:"recentPages"`
	ProviderInfo              gitread.ProviderInfo   `json:"providerInfo"`
	EntryID                   string                 `json:"entryId,omitempty"`
	SourceID                  string                 `json:"sourceId,omitempty"`
	Provider                  string                 `json:"provider,omitempty"`
	SidebarToken              string                 `json:"sidebarToken"`
	SidebarCursorKey          string                 `json:"sidebarCursorKey"`
	SidebarRequestedCursorKey string                 `json:"sidebarRequestedCursorKey"`
	Endpoint                  gitread.SSHConfig      `json:"endpoint"`
	Location                  string                 `json:"location"`
	SidebarCollapsed          []string               `json:"sidebarCollapsed"`
	FilteredSidebarCollapsed  []string               `json:"filteredSidebarCollapsed"`
	Navigation                UINavState             `json:"navigation"`
	Undo                      UIUndoState            `json:"undo"`
	Head                      string                 `json:"head"`
	Branch                    string                 `json:"branch"`
	ID                        string                 `json:"id"`
	Name                      string                 `json:"name"`
	Worktree                  string                 `json:"worktree"`
	Active                    bool                   `json:"active"`
	Available                 bool                   `json:"available"`
	Error                     string                 `json:"error,omitempty"`
	Included                  []string               `json:"includedRefs"`
	Hidden                    []string               `json:"hiddenRefs"`
	SidebarFilter             string                 `json:"sidebarFilter"`
	SidebarMode               string                 `json:"sidebarMode"`
	LoadedRefs                int                    `json:"loadedRefCount"`
	Pages                     []UIPageState          `json:"pages"`
}
type UINavState struct {
	Index   int    `json:"index"`
	Count   int    `json:"count"`
	Back    string `json:"back,omitempty"`
	Forward string `json:"forward,omitempty"`
}
type UIUndoState struct {
	NextUndo *UIUndoEntry `json:"nextUndo,omitempty"`
	NextRedo *UIUndoEntry `json:"nextRedo,omitempty"`
	Past     int          `json:"pastCount"`
	Future   int          `json:"futureCount"`
	Busy     bool         `json:"busy"`
	Digest   string       `json:"digest"`
	Token    string       `json:"token"`
}

func navState(s *session) UINavState {
	n := s.navigation
	out := UINavState{Index: n.index, Count: len(n.visits)}
	key := func(v visit) string {
		page := ""
		if v.page != nil {
			page = v.page.id
		} else if v.saved != nil {
			page = v.saved.PageID
		}
		return navID(page, v.commit.OID, v.Comparison.Old, v.Comparison.New, fmt.Sprint(v.start))
	}
	if n.can(-1) {
		out.Back = key(n.visits[n.index-1])
	}
	if n.can(1) {
		out.Forward = key(n.visits[n.index+1])
	}
	return out
}
func undoState(s *session) UIUndoState {
	out := UIUndoState{Past: len(s.undo.past), Future: len(s.undo.future), Busy: s.undo.busy}
	var states []any
	if out.Past > 0 {
		states = append(states, savedUndoFrom(s.undo.past[out.Past-1]))
		out.NextUndo = undoStackEntryState(s.undo.past)
	}
	if out.Future > 0 {
		states = append(states, savedUndoFrom(s.undo.future[out.Future-1]))
		out.NextRedo = undoStackEntryState(s.undo.future)
	}
	var undoRemaining, redoRemaining int
	if out.NextUndo != nil {
		undoRemaining = out.NextUndo.GroupRemaining
	}
	if out.NextRedo != nil {
		redoRemaining = out.NextRedo.GroupRemaining
	}
	states = append(states, undoRemaining, redoRemaining)
	data, _ := json.Marshal(states)
	out.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	return out
}

type UILayoutState struct {
	InterfaceZoom        int                                      `json:"interfaceZoom"`
	Typefaces            map[string]workspacesnapshot.AppTypeface `json:"typefaces,omitempty"`
	TitlebarToken        string                                   `json:"titlebarToken"`
	ToolbarFixedActions  []settings.Shown                         `json:"toolbarFixedActions"`
	ToolbarRecentActions []settings.Shown                         `json:"toolbarRecentActions"`
	ToolbarSlots         int                                      `json:"toolbarSlots"`
	ToolbarActions       []settings.Shown                         `json:"toolbarCandidates"`
	Font                 string                                   `json:"font"`
	FontSize             float32                                  `json:"fontSize"`
	TabSize              int                                      `json:"tabSize"`
	SidebarVisible       bool                                     `json:"sidebarVisible"`
	SidebarWidth         float32                                  `json:"sidebarWidth"`
	HistoryHeight        float32                                  `json:"historyHeight"`
	GraphLaneSpacing     int                                      `json:"graphLaneSpacing"`
	FilesWidth           float32                                  `json:"filesWidth"`
	Theme                string                                   `json:"theme"`
	Language             string                                   `json:"language"`
	ListHoverDisabled    []string                                 `json:"listHoverDisabled,omitempty"`
	DiffMarkerPosition   string                                   `json:"diffMarkerPosition"`
	AvatarSource         string                                   `json:"avatarSource"`
	AvatarShape          string                                   `json:"avatarShape"`
	DiffColumns          int                                      `json:"diffColumns"`
	Wrap                 bool                                     `json:"wrap"`
	DiffWrap             bool                                     `json:"diffWrap"`
	SourceWrap           bool                                     `json:"sourceWrap"`
	BlameWrap            bool                                     `json:"blameWrap"`
	SearchContextWrap    bool                                     `json:"searchContextWrap"`
	MarkdownCodeWrap     bool                                     `json:"markdownCodeWrap"`
	CommandOutputWrap    bool                                     `json:"commandOutputWrap"`
	ShowWhitespace       bool                                     `json:"showWhitespace"`
	DiffContext          string                                   `json:"defaultDiffContext"`

	SidebarPreferredVisible bool `json:"sidebarPreferredVisible"`
}
type UIPanelState struct {
	CommandLibrary bool `json:"commandLibrary"`
	Catalog        bool `json:"catalog"`
	ThemeEditor    bool `json:"themeEditor"`
	SSH            bool `json:"ssh"`
	Commands       bool `json:"commands"`
	Settings       bool `json:"settings"`
	Navigator      bool `json:"navigator"`
	Operations     bool `json:"operations"`
	Diagnostics    bool `json:"diagnostics"`
	Updates        bool `json:"updates"`
	CommitMessage  bool `json:"commitMessage"`
	About          bool `json:"about"`
}
type UIAppDrafts struct {
	ThemeEditor              *theme.Report     `json:"themeEditor,omitempty"`
	SSH                      *connections.Form `json:"ssh,omitempty"`
	Settings                 *preferences.Form `json:"settings,omitempty"`
	SettingsHistoryLimitText string            `json:"settingsHistoryLimitText,omitempty"`
	RepositoryPath           string            `json:"repositoryPath"`
	NavigatorQuery           string            `json:"navigatorQuery"`
	OperationFilter          string            `json:"operationFilter"`
	DiagnosticQuery          string            `json:"diagnosticQuery"`
	DiagnosticLevel          string            `json:"diagnosticLevel"`
	CommandID                string            `json:"commandId"`
	CommandArguments         map[string]string `json:"commandArguments"`
}
type SSHProbeState struct {
	Endpoint gitread.SSHConfig     `json:"endpoint"`
	Info     *gitread.Capabilities `json:"info,omitempty"`
	Loading  bool                  `json:"loading"`
	Error    string                `json:"error,omitempty"`
}
type UICommandOutputState struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
	Bytes           int    `json:"bytes"`
	PreviewLimit    int    `json:"previewLimit"`
	Limited         bool   `json:"limited"`
	Expanded        bool   `json:"expanded"`
}
type UIStateSnapshot struct {
	RepositoryBrowser    browse.Report               `json:"repositoryBrowser"`
	Collaboration        map[string]any              `json:"collaboration"`
	Restart              restart.Status              `json:"restart"`
	Readers              []UIReaderState             `json:"readers"`
	Automation           UIAutomationState           `json:"automation"`
	UserShortcuts        []keyboard.UserShortcut     `json:"userShortcuts"`
	CommitMessage        UICommitMessageState        `json:"commitMessage"`
	Operations           operations.Summary          `json:"operations"`
	DraftForms           map[string]UIDraftFormState `json:"draftForms"`
	ManagementRepository string                      `json:"managementRepository,omitempty"`
	ManagementClient     string                      `json:"managementClient,omitempty"`
	ManagementSection    string                      `json:"managementSection,omitempty"`
	SettingsForm         settings.Report             `json:"settingsForm"`
	SettingsNumbers      map[string]settings.Number  `json:"settingsNumbers,omitempty"`
	Navigator            UINavigatorState            `json:"navigator"`
	CommandForm          UICommandFormState          `json:"commandForm"`
	CommandLibrary       UICommandLibraryState       `json:"commandLibrary"`
	CommandSequences     UISequenceState             `json:"commandSequences"`
	CommandDefinitions   UICommandDefinitionsState   `json:"commandDefinitions"`
	Notifications        UINotificationState         `json:"notifications"`
	ExportNotice         string                      `json:"exportNotice,omitempty"`
	SettingsSession      uint64                      `json:"settingsSession,omitempty"`
	Activity             activity.Summary            `json:"activity"`
	VersionFiles         versions.Report             `json:"versionFiles"`
	Diagnostics          logs.Summary                `json:"diagnostics"`
	Updates              updates.Summary             `json:"updates"`
	About                about.Summary               `json:"about"`
	FilePayloadCache     filecontent.Usage           `json:"filePayloadCache"`
	Catalog              UICatalogState              `json:"catalog"`
	CommandOutput        UICommandOutputState        `json:"commandOutput"`
	Focus                keyboard.Summary            `json:"focus"`
	Themes               []theme.Listed              `json:"themes"`
	ThemePreview         bool                        `json:"themePreview"`
	SSHProbe             SSHProbeState               `json:"sshProbe"`
	SSHConnections       []gitread.SSHConfig         `json:"sshConnections"`
	Git                  connections.ProgramState    `json:"git"`
	AppVersion           string                      `json:"appVersion"`
	Build                string                      `json:"build"`
	Channel              string                      `json:"channel"`
	Version              int                         `json:"version"`
	Token                cmdkernel.StateToken        `json:"token"`
	ActiveRepository     string                      `json:"activeRepository,omitempty"`
	ActivePage           string                      `json:"activePage,omitempty"`
	Repositories         []UIRepositoryState         `json:"repositories"`
	Layout               UILayoutState               `json:"layout"`
	Panels               UIPanelState                `json:"panels"`
	Drafts               UIAppDrafts                 `json:"inputDrafts"`
	Jobs                 []UIJobState                `json:"jobs"`
	Commands             []UICommandSpec             `json:"commands"`
	Error                string                      `json:"error,omitempty"`
}

func mapKeys(m map[string]bool) []string {
	out := []string{}
	for key, on := range m {
		if on {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}
func loadState(j cmdexec.Slot, loaded, pending bool) string {
	if j.Busy {
		return "loading"
	}
	if j.Err != "" {
		return "error"
	}
	if pending {
		return "unloaded"
	}
	if loaded || j.Completed {
		return "loaded"
	}
	if j.Result == "canceled" {
		return "canceled"
	}
	return "unloaded"
}

// UIState must run on the UI thread. It snapshots descriptors, never Git bodies,
// editor buffers, preferences secrets, or transient tooltip/menu windows.
func (a *App) UIState() UIStateSnapshot { return a.observeUIState(true) }

type uiObservationMode uint8

const (
	observeTokenOnly uiObservationMode = iota
	observeForPanel
	observePublicState
)

type pageCollections struct{ Query, Selected string }

// Keep the normalized state and large collection fingerprints together.
// The public query replaces summaries with independently owned values.
type uiStateObservation struct {
	State       UIStateSnapshot
	Collections []pageCollections
	Builtins    [][4]string
}

func (a *App) observeUIState(full bool) UIStateSnapshot {
	if full {
		return a.observeState(observePublicState).State
	}
	return a.observeState(observeTokenOnly).State
}

func (a *App) observeState(mode uiObservationMode) uiStateObservation {
	var collections []pageCollections
	var pages []*page
	var pageOwners []*session
	commands := a.commandObservationSpecs()
	runtime := &a.commands
	if runtime.run == "" {
		runtime.run = operation.Token()
	}
	columns := 2
	if a.prefs.Layout == 1 {
		columns = 1
	}
	v := UIStateSnapshot{Collaboration: a.collaborationUIState(), Restart: a.restarts.Status(a.restartHost()), UserShortcuts: a.userShortcutState(), CommandSequences: a.sequenceState(), CommandForm: a.commandFormState(), ExportNotice: a.exports.State.Path(), Notifications: a.notificationUIState(), SettingsSession: a.settings.State.Session(), CommandOutput: UICommandOutputState{ProjectionToken: a.commandOutputToken(), Bytes: len(runtime.panel.resultJSON), PreviewLimit: commandPreviewBytes, Limited: runtime.panel.outputLimited, Expanded: runtime.panel.outputExpanded}, Focus: a.keyboardSnapshot(), Themes: a.themeList(a.prefs.Language), ThemePreview: a.themes.State.Previewing(), SSHConnections: connections.Known(a.prefs.SSHProfiles), Git: a.connections.Program(a.prefs.GitExecutable), AppVersion: buildinfo.Version, Build: buildinfo.Build, Channel: buildinfo.Channel, Version: UICommandSchema, Repositories: make([]UIRepositoryState, 0, a.sessions.Len()), Jobs: []UIJobState{}, Commands: commands.users, Error: a.applicationError(),
		Layout:         UILayoutState{InterfaceZoom: preferences.Zoom(a.prefs.InterfaceZoom), Typefaces: maps.Clone(a.prefs.Typefaces), TitlebarToken: settings.TitlebarToken(a.settingsHost()), ToolbarSlots: titlebar.SlotCount(a.prefs.ToolbarSlots), ToolbarActions: settings.Summary(settings.Ranked(a.prefs.Values)), ToolbarFixedActions: settings.Summary(settings.Fixed(a.prefs.Values)), ToolbarRecentActions: settings.Summary(settings.Latest(a.prefs.Values)), Font: a.prefs.Font, FontSize: a.prefs.FontSize, TabSize: a.prefs.TabSize, SidebarVisible: !a.sidebarHidden(), SidebarPreferredVisible: !a.prefs.SidebarHidden, SidebarWidth: a.prefs.Sidebar, HistoryHeight: a.prefs.History, GraphLaneSpacing: historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing), FilesWidth: a.prefs.Files, Theme: a.prefs.Theme, Language: preferences.Language(a.prefs.Language), ListHoverDisabled: slices.Clone(a.prefs.ListHoverDisabled), DiffMarkerPosition: preferences.Markers(a.prefs.DiffMarkerPosition), AvatarSource: a.prefs.Avatars().Known().Source, AvatarShape: a.prefs.Avatars().Known().Shape, DiffColumns: columns, Wrap: a.prefs.Wrap, DiffWrap: a.prefs.Wrap, SourceWrap: preferences.SourceWraps(a.prefs.Wrap, a.prefs.SourceWrap), BlameWrap: a.prefs.BlameWrap, SearchContextWrap: a.prefs.SearchContextWrap, MarkdownCodeWrap: a.prefs.MarkdownCodeWrap, CommandOutputWrap: a.prefs.CommandOutputWrap, ShowWhitespace: a.prefs.ShowWhitespace, DiffContext: preferences.DiffContext(a.prefs.DiffContext)},
		CommandLibrary: a.commandLibraryStateFrom(commands), CommandDefinitions: a.definitionState(),
		Panels: UIPanelState{a.commands.library.open, a.catalog.State.Shown().Open, a.themes.State.Open(), a.connections.State.Open(), runtime.panel.open, a.settings.State.Open(), a.palette, a.operations.State.Open(), a.logs.State.Open(), a.updates.State.Open(), a.messageOpen, a.about.state.Open()},
		About:  a.about.state.Summary(a.commandRun()),
		Drafts: UIAppDrafts{RepositoryPath: a.catalog.State.Path(), NavigatorQuery: a.navigator.query, OperationFilter: a.operations.State.Query(), DiagnosticQuery: a.logs.State.Query(), DiagnosticLevel: a.logs.State.Level(), CommandID: runtime.panel.id, CommandArguments: runtime.panel.values}}
	v.Automation = a.automationState()
	// Observe the current file once for this state. The reader catalog
	// validates its own mount before using the resulting side values.
	var readerPage *page
	var readerContent *UIContentState
	if current := a.current(); current != nil {
		readerPage = current.current()
		readerContent = a.contentUIState(readerPage)
	}
	v.Readers = a.readerStates(readerPage, readerContent)
	v.FilePayloadCache = a.fileCache.Usage()
	v.SettingsForm = a.settings.Report(a.settingsHost())
	v.ManagementSection = a.managementDestination()
	if v.ManagementSection == "drafts" {
		v.ManagementRepository = a.managementRepoFilter()
	}
	if v.ManagementSection == "grants" {
		v.ManagementClient = a.managementClientID
	}
	v.DraftForms = a.draftFormStates()
	v.RepositoryBrowser = a.browse.Report(a.browseHost())
	v.Operations = a.operations.Summary(a.operationsHost())
	v.CommitMessage = a.commitMessageState()
	if a.settings.State.Open() {
		v.SettingsNumbers = a.settings.State.Numbers(a.tr)
	}
	v.Navigator = a.navigatorUIState()
	refs := a.commandJobRefs()
	v.Activity = a.activity.Summary(activityHost{featureHost{a}, refs})
	v.Updates = a.updates.Summary(a.updatesHost())
	v.Catalog = a.catalogUIState()
	v.Diagnostics = a.logs.Summary(a.logsHost())
	v.VersionFiles = a.versions.Report(a.versionsHost())
	_, server := a.connections.Slots()
	v.SSHProbe = SSHProbeState{Loading: server.Busy, Error: server.Err}
	v.SSHProbe.Endpoint, v.SSHProbe.Info = a.connections.State.Tested()
	v.Drafts.CommandArguments = maps.Clone(runtime.panel.values)
	if a.themes.State.Open() {
		draft := a.themes.Report(a.themeHost())
		v.Drafts.ThemeEditor = &draft
	}
	sshDraft := a.connections.State.Form()
	v.Drafts.SSH = &sshDraft
	if a.settings.State.Open() {
		draft := a.settings.State.Form()
		v.Drafts.Settings = &draft
		v.Drafts.SettingsHistoryLimitText = a.settings.State.LimitText()
	}
	// The state projection and the activity list share one ordered set of
	// owners and generations. Never retain these references across observations.
	v.Jobs = make([]UIJobState, 0, len(refs))
	addJob := func(ref commandJobRef) {
		j := ref.job
		state := UIJobState{SourceID: j.SourceID, Executor: j.Executor, Name: ref.name, Generation: j.Seq, Loading: j.Busy, Error: j.Err}
		if ref.page != nil {
			state.Owner = ref.page.id
		} else if ref.owner != nil {
			state.Owner = ref.owner.repo.Identity()
		}
		if j != a.updates.Task() && j.Busy {
			state.Cancel = a.taskCancelRequest(ref)
		}
		if j.Command != nil {
			state.ExecutionID = j.Command.Execution.Result.RequestID
			state.ExecutionTaskID = j.Command.Kernel.State.ID
			if v := lifecycleOf(j.Command.Execution); v != nil {
				value := v.state
				state.Lifecycle = &value
			} else if v := feature.LifecycleFact.In(j.Command.Execution.Kernel.Result.Target); v != nil {
				value := *v
				state.Lifecycle = &value
			}
		}
		if j.Binding != nil {
			info := j.Binding.Info()
			state.Binding = &info
		}
		v.Jobs = append(v.Jobs, state)
	}
	for len(refs) > 0 && refs[0].owner == nil {
		if _, follow := a.logs.Slots(); refs[0].job != follow {
			addJob(refs[0])
		}
		refs = refs[1:]
	}
	addJob(commandJobRef{job: a.updates.Task(), name: "updates"})
	for _, ref := range refs {
		if ref.name != "file-statistics" { // Exposed via filesView.statisticsLoading.
			addJob(ref)
		}
	}
	// These three lists follow exactly the same page order. Preserve a
	// nil collection when the workspace has no observable pages.
	pageCount := 0
	for _, s := range a.sessions.All() {
		if s.repo != nil {
			pageCount += s.pages.Len()
		}
	}
	if pageCount > 0 {
		collections = make([]pageCollections, 0, pageCount)
		if mode != observeTokenOnly {
			pages = make([]*page, 0, pageCount)
			pageOwners = make([]*session, 0, pageCount)
		}
	}
	displayLabels := repositoryLabels(a.sessions)
	for _, s := range a.sessions.All() {
		if s.repo == nil {
			continue
		}
		repo := UIRepositoryState{DisplayLabel: displayLabels[s], Freshness: a.repositoryFreshness(s), Favorites: favorites.NewReport(a.prefs.Stars[s.repo.Identity()]), Endpoint: s.repo.Endpoint, Location: s.repo.Location(), Navigation: navState(s), Undo: a.undoState(s), Head: s.repo.Head, Branch: s.repo.Branch, ID: s.repo.Identity(), Name: repoName(s), Worktree: s.repo.Path, Active: s == a.current(), Available: s.unavailable == nil, Error: s.unavailableError, LoadedRefs: len(s.refs), Pages: make([]UIPageState, 0, s.pages.Len())}
		// All pages of this repository see the same reference and worktree
		// snapshot during this observation. Revalidate on the next query.
		var sidebarRows sidebarRowsProjection
		var sidebarRefs *sessionReferences
		if p := s.current(); p != nil {
			sidebarRefs = s.referenceLookup()
			sidebarRows = a.cachedSidebarRows(s, sidebarRefs)
			repo.SidebarPreferences = sidebar.NewReport(p.sidebar, sidebarRefs.remoteGroups)
			if index := sidebarCursorIndex(sidebarRows.rows, p.sidebar.Cursor()); index >= 0 {
				repo.SidebarCursorKey = sidebarRowKey(sidebarRows.rows[index])
			}
			repo.SidebarRequestedCursorKey = p.sidebar.Cursor()
			repo.Included, repo.Hidden = mapKeys(p.included), mapKeys(p.hidden)
			repo.SidebarFilter, repo.SidebarMode = p.sidebar.Filter(), p.sidebar.Scope()
		}
		repo.LocationRequest = a.locationRequestState(s)
		repo.SearchRecords, repo.SearchRecordCount = a.searchRecordStates(s)
		repo.ReferenceScope = referenceScopeState(s)
		repo.SearchRecordsOmitted = repo.SearchRecordCount - len(repo.SearchRecords)
		if c := v.Catalog.Data; c != nil {
			// Catalog source identity and CLI implementation capabilities are
			// distinct; neither requires a probe during a UI state query.
			ref, ok := c.Resolve(s.repo.Identity())
			if !ok {
				ref, ok = c.Resolve(s.repo.Location())
			}
			if ok {
				repo.EntryID, repo.SourceID = ref.EntryID, ref.SourceID
				repo.Provider = string(c.Entries[ref.EntryID].Sources[ref.SourceID].Kind)
			}
		}
		repo.ProviderInfo = s.repo.ProviderInfo()
		repo.RecentPages = a.recentPageStates(s)
		if repo.Active {
			v.ActiveRepository = repo.ID
		}
		for _, p := range s.pages.All() {
			pending := p.restorePending()
			fileMode := "diff"
			if p.mode == 1 {
				fileMode = "diff"
			}
			if p.preview == 1 {
				fileMode = "source"
			}
			if p.preview == 2 {
				fileMode = "preview"
			}
			detailMode := "changes"
			if p.mode == 1 {
				detailMode = "tree"
			}
			directories := []string{}
			for dir := range p.openDirs.All() {
				directories = append(directories, dir)
			}
			sort.Strings(directories)
			pendingMode := ""
			if p.detail.next.mode != nil {
				pendingMode = "changes"
				if *p.detail.next.mode == 1 {
					pendingMode = "tree"
				}
			}
			content := readerContent
			if p != readerPage {
				content = a.contentUIState(p)
			} else { // Reuse the detached content only once.
				readerPage = nil
			}
			reading := readingValue(p)
			page := UIPageState{Collaboration: p.collaborationValue(), RefreshPending: p.refreshPending, ExternalDirty: p.externalDirty, RelatedOrigin: p.relatedOrigin, RequestedQuery: cloneQueryFailure(p.requestedQuery), EffectiveOptions: a.effectiveReadingOptions(p), Sidebar: a.pageSidebarState(s, p, sidebarRefs), ReferenceScope: pageReferenceScopeState(p), PreviewResourceRead: p.previewResources.ID(), PreviewResourceError: p.previewResourceError, PrimaryReady: primaryPageReady(p), Graph: historyGraphState(p), HistoryColumns: a.historyColumnsState(p), FilesColumns: a.filesColumnsState(p), HistoryWindow: historyWindow(p), HistorySearch: historySearchState(s, p), InfoOpen: p.infoOpen, OnlyFile: p.onlyFile, Follow: p.follow, ImageZoom: p.zoom, ImageFit: p.imageFit, Markdown: markdownUIState(p), Reading: &reading, AvailableFileSides: availableFileSides(p), PendingDetailMode: pendingMode, AppliedCodeQuery: appliedCodeQueryState(p), FailedQuery: queryFailureState(p), Content: content, SearchColumns: a.searchColumnsState(p), BlameColumns: a.blameColumnsState(p), BlameNavigation: blameNavigationState(p), ResultNavigation: resultNavigationState(p), AvailableFileViews: availableReadingViews(p), Diff: a.diffUIState(p), ExpandedDirectories: directories, DetailFocused: p.detailFocus, DetailMode: detailMode, ContentMessage: p.message, ID: p.id, Kind: string(p.kind), Title: p.title, Worktree: p.repo.Path, Active: p == s.current(), Commit: p.commit.OID, Comparison: p.Comparison, File: p.currentPath, FileMode: fileMode, Scope: p.Scope, WorkingCounts: maps.Clone(p.visibleWorkingCounts()), Draft: captureInputs(p), HistoryState: loadState(p.primaryJob, p.commits != nil || p.blame.Lines() != nil || p.matches != nil || p.kind == pagekind.Search && p.searchReading.index != nil || tagShown(p), pending), DetailState: loadState(p.detailJob, p.files != nil, pending), FileState: loadState(p.fileJob, p.hasSource() || p.hasDiff() || p.hasImage() || p.md != nil || p.raw != nil, pending), TreeState: loadState(p.treeJob, p.directory != nil || p.files != nil, pending), LoadedCommits: len(p.commits), More: p.more, LoadedFiles: len(p.files), DetailsVisible: !p.detailsHidden, DetailsAvailable: s.unavailable == nil && detailsPanelAvailable(p), FilesVisible: !p.filesHidden, TreeCollapsed: p.treeCollapsed}
			if p.largeFile && !p.fileJob.Busy && p.fileJob.Err == "" {
				page.FileState = "deferred"
			}
			page.FileRequest = a.fileRequestState(s, p)
			page.FilesView = a.filesViewState(p)
			if p.kind == pagekind.File && len(p.query.Tips) == 1 {
				page.FileHistoryStart = p.query.Tips[0]
			}
			if p.kind == pagekind.Blame {
				page.BlameRevision = p.sourceRev
			}
			page.ComparisonOptions = comparisonOptions(p)
			page.DirectoryRead = directoryReadState(p)
			page.Tag = tagUIState(p)
			page.DirectoryReadPaused = p.directoryReadPaused
			page.FileDirectories = fileDirectoriesState(p)
			page.FileDirectoryCount = len(p.children)
			page.FileDirectoriesOmitted = page.FileDirectoryCount - len(page.FileDirectories)
			if readingPage(p) {
				page.FileTreeToken = fileTreeToken(p)
			}
			queryKey, selectionKey := p.observation.fingerprints(p)
			collections = append(collections, pageCollections{queryKey, selectionKey})
			if hasHistory(p) {
				populateHistoryReadingState(&page, p)
			}
			if page.BlameNavigation != nil {
				for _, e := range a.commands.executions {
					if opensFromBlame(e, p) {
						page.BlameNavigation.OpeningCommit = locateOf(e).oid
						page.BlameNavigation.OpenRequestID = e.Result.RequestID
						break
					}
				}
			}
			if mode != observeTokenOnly {
				pages = append(pages, p)
				pageOwners = append(pageOwners, s)
			}
			page.WorkingComments = a.workingCommentsUIState(s, p, false)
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
			if repo.Active && page.Active {
				v.ActivePage = p.id
			}
			repo.Pages = append(repo.Pages, page)
		}
		repo.SidebarDirectories = sidebarRows.directoryStates()
		repo.SidebarToken = a.sidebarTokenForRows(s, sidebarRows.key)
		repo.SidebarCollapsed, repo.FilteredSidebarCollapsed = mapKeys(sidebarRows.view.collapsed), mapKeys(sidebarRows.view.filterCollapsed)
		v.Repositories = append(v.Repositories, repo)
	}
	// Descriptive records change while a command is being recorded. Keep those
	// observations out of the UI model token; operations has its own collection
	// token. Its user-controlled filters/expansion still belong to UI state.
	history := v.Operations
	readers := v.Readers
	// The command output may itself display ui.state. Its document generation
	// has a separate reader token; including it in the model revision would
	// make displaying a query invalidate that same query forever.
	isOutput := func(r UIReaderState) bool { return r.Scope == "command-output" }
	if slices.ContainsFunc(readers, isOutput) {
		v.Readers = slices.DeleteFunc(slices.Clone(readers), isOutput)
	}
	v.Operations = a.operations.Choices(history)
	outputToken := v.CommandOutput.ProjectionToken
	v.CommandOutput.ProjectionToken = ""
	freshness := make([]external.Freshness, len(v.Repositories))
	for i := range v.Repositories {
		freshness[i] = v.Repositories[i].Freshness
		v.Repositories[i].Freshness = external.Freshness{}
	}
	// The state portion encodes just user commands (including an empty
	// array). Builtins have their own fixed-width entry in the fingerprint.
	hash := cmdkernel.StateFingerprint(uiStateObservation{v, collections, commands.builtins})
	for i := range v.Repositories {
		v.Repositories[i].Freshness = freshness[i]
	}
	v.CommandOutput.ProjectionToken = outputToken
	v.Operations = history
	v.Readers = readers
	if !runtime.initialized || hash != runtime.fingerprint {
		runtime.revision++
		runtime.fingerprint = hash
		runtime.initialized = true
	}
	v.Token = cmdkernel.StateToken{Run: runtime.run, Revision: runtime.revision}
	if mode == observeTokenOnly {
		v.Commands = nil
	} else {
		// A pending Execute gesture also depends on discovery, progress,
		// freshness and comment details, even for background pages.
		v.Activity.Progress = a.shellProgressUIState(time.Now())
		if mode == observePublicState {
			v.Commands = a.UICommands()
		}
		index := 0
		for ri := range v.Repositories {
			for pi := range v.Repositories[ri].Pages {
				p := pages[index]
				index++
				v.Repositories[ri].Pages[pi].CopyTargets = a.copyTargets(p)
				if p.kind == pagekind.Working {
					v.Repositories[ri].Pages[pi].WorkingComments = a.workingCommentsUIState(pageOwners[index-1], p, true)
				}
				if mode == observePublicState {
					v.Repositories[ri].Pages[pi].Applied = cloneUIQuery(p.query)
					v.Repositories[ri].Pages[pi].Selected = slices.Clone(p.observation.selected)
				}
			}
		}
	}
	return uiStateObservation{v, collections, commands.builtins}
}

// Clone at the ownership boundary instead of decoding the complete snapshot
// again. Returned mutable containers must never alias application state.
func cloneUIQuery(q gitread.Query) gitread.Query {
	q.Tips = slices.Clone(q.Tips)
	q.Exact = slices.Clone(q.Exact)
	q.Filters = slices.Clone(q.Filters)
	return q
}
