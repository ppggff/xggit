package app

// Cross-feature coordination. The public wire format joins the reports from the individual
// owners.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/external"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/files"
	"xggit/internal/feature/keyboard"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/restart"
	"xggit/internal/feature/search"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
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
	ComparisonOptions      *compare.Options         `json:"comparisonOptions,omitempty"`
	Tag                    *tag.Summary             `json:"tag,omitempty"`
	DirectoryRead          *files.FolderRead        `json:"directoryRead,omitempty"`
	DirectoryReadPaused    bool                     `json:"directoryReadPaused"`
	FilesView              *files.Summary           `json:"filesView,omitempty"`
	FileTreeToken          string                   `json:"fileTreeToken,omitempty"`
	FileDirectories        []files.Folder           `json:"fileDirectories"`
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
	BlameNavigation        *blame.Navigation        `json:"blameNavigation,omitempty"`
	ResultNavigation       *search.Navigation       `json:"resultNavigation,omitempty"`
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
type UIUndoState = undo.Summary
type UIUndoEntry = undo.Entry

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

type UIAutomationState = cli.Status
