// Workspace v2 wire types, frozen from the 2026-11-12 schema.
// Edit explicitly with compatibility fixtures; never regenerate from runtime types at build time.
package workspacesnapshot

import "time"

type State struct {
	TabLayouts     map[string]AppTabLayout    `json:",omitzero"`
	Notifications  []AppNotificationRecord    `json:",omitempty"`
	SourceReadings map[string]AppSavedSession `json:",omitempty"`
	Version        int
	Sessions       []AppSavedSession
	ActiveRepo     string
	Panels         AppSavedPanels
	Inputs         map[string]AppInputPosition
	Focus          string
	ResumeToken    string
}

type AppTabLayout struct {
	Primary, Files       UiTableLayout `json:",omitzero"`
	DiffSplit, PaneSplit float32       `json:",omitempty"`
	CommitInfoHeight     float32       `json:",omitempty"`
}

type AppNotificationRecord struct {
	ID      string
	Kind    string
	Message string
	At      time.Time
	Unread  bool `json:",omitempty"`
}

type AppSavedSession struct {
	EntryID         string `json:",omitempty"`
	SourceID        string `json:",omitempty"`
	SideCursorKey   string
	SidePosition    UiListPosition
	FilterCollapsed map[string]bool
	Temporary       string
	Trail           AppSavedTrail
	Undo            []AppSavedUndo
	Redo            []AppSavedUndo
	GroupSort       map[string]AppSidebarOrder
	Collapsed       map[string]bool
	Pages           []AppSavedPage
	WorkPages       []AppSavedPage
	Active          int
	RefsOnly        bool `json:",omitempty"`
	SideMode        string
	Path            string
	Included        map[string]bool
	Hidden          map[string]bool
	Text            string
	Kind            string
	QueryPath       string
	Since           string
	Until           string
	SideFilter      string
	SideSort        string
	Folds           map[string]bool
}

type AppSavedPanels struct {
	CommandDefinitions   AppSavedDefinitionDrafts `json:",omitempty"`
	CommandSequences     []AppUISequenceRun       `json:",omitempty"`
	CommandLibrary       AppSavedCommandLibrary   `json:",omitempty"`
	Activity             bool
	VersionFiles         AppSavedVersionFiles
	Catalog              AppCatalogPanelState
	ThemeEditor          ThemeeditState
	ThemeEditorX         float32
	ThemeEditorY         float32
	SSH                  AppSshOpenState
	Commands             AppSavedCommandPanel
	Logs                 AppSavedLogView
	Updates              bool
	Numbers              map[string]*ViewstateNumberInput
	SettingsCategory     string `json:",omitempty"`
	SettingsX            float32
	SettingsY            float32
	MessageX             float32
	MessageY             float32
	DiagnosticX          float32
	DiagnosticY          float32
	ActionsList          UiListPosition
	PathInput            string
	NavigatorQuery       string
	NavigatorCategory    string
	NavigatorSelection   string
	Palette              bool
	Settings             bool
	Operations           bool
	Diagnostics          bool
	Message              bool
	SettingsDraft        AppReadingPrefs
	AutoLimitText        string
	ActionResult         string
	ActionFilter         string
	ActionExpanded       string
	ActionRepoOnly       bool
	DiagnosticFilter     string
	DiagnosticSource     string
	DiagnosticRepository string
	DiagnosticKind       string
	DiagnosticOperation  string
	DiagnosticAction     string
	MessageCommit        GitreadCommit
}

type AppInputPosition struct {
	Anchor  int
	Caret   int
	Focused bool
}

type UiListPosition struct {
	Row       int
	Offset    float64
	Following bool
}

type AppSavedTrail struct {
	Visits []AppSavedPage
	Index  int
}

type AppSavedUndo struct {
	Group      *AppUndoGroup            `json:",omitempty"`
	ID         string                   `json:",omitempty"`
	Origin     *AppUndoReceiptReference `json:",omitempty"`
	Latest     *AppUndoReceiptReference `json:",omitempty"`
	Kind       string
	PageID     string
	Worktree   string
	Before     AppFilterState
	After      AppFilterState
	Bookmark   AppBookmark
	WasStarred bool
	StarIndex  int
	Closed     *AppSavedPage
	Index      int
}

type AppSidebarOrder struct {
	Order        string
	FoldersFirst bool
	StarredFirst bool
}

type AppDiscussionPosition struct {
	RowKey  string
	Offset  float64
	Ordinal int
}

type AppCollaborationView struct {
	Find                                     AppListFind `json:",omitzero"`
	FindReveal                               uint64      `json:"-"`
	HistoryOpen                              bool        `json:"-"`
	HistoryThread, HistoryConfirm            string      `json:"-"`
	HistoryConfirmRevision                   uint64      `json:"-"`
	Tag, Branch                              string
	Split                                    float32
	Expanded                                 map[string]bool
	Positions                                map[string]float32
	DiscussionReading                        map[string]AppDiscussionPosition `json:",omitempty"`
	Collapsed                                map[string]bool
	Open                                     bool
	Selected, Thread, Query, Filter, Editing string
	Scroll, ListScroll                       float32
}
type AppSavedPage struct {
	Collaboration    AppCollaborationView   `json:",omitzero"`
	RelatedOrigin    string                 `json:",omitempty"`
	RequestedQuery   *AppQueryFailure       `json:",omitempty"`
	AppliedFilter    *AppFilterState        `json:",omitempty"`
	ReadingOptions   *AppPageReadingOptions `json:",omitempty"`
	Sidebar          *AppPageSidebar        `json:",omitempty"`
	ReferenceMode    string                 `json:",omitempty"`
	Included, Hidden map[string]bool        `json:",omitzero"`

	FailedQuery         *AppQueryFailure `json:",omitempty"`
	BlameLine           int
	DetailFocus         bool
	SearchApplied       bool
	LoadedCount         int
	AppliedSearch       string
	AppliedSearchRegexp bool
	Inputs              *AppPageInputs  `json:",omitempty"`
	Reading             *AppPageReading `json:",omitempty"`
	PageID              string          `json:",omitempty"`
	ArtifactKind        string
	SearchSubset        []SearchreadTarget
	SearchRegexp        bool
	DiffContext         string
	Notice              string
	SearchKind          string
	SearchText          string
	Selected            []string
	OpenDirs            []string
	TopCommit           string
	Path                string
	Title               string
	Kind                string
	Query               GitreadQuery
	Commit              string
	Comparison          GitreadComparison
	CurrentPath         string
	SourceRev           string
	Scope               string
	FileFilter          string
	Mode                int
	Preview             int
	Side                int
	Parent              int
	StashPart           int
	BlameRow            int
	OnlyFile            bool
	FullContext         bool
	InfoOpen            bool
	AppFilesLayout
	SinglePath string `json:",omitempty"`
	AppFilesOrder
	FilesHidden   bool
	DetailsHidden bool
	TreeCollapsed bool
	Folds         map[string]bool

	OtherFilesMode        *AppFilesModeReading `json:",omitempty"`
	ComparisonOnly        bool                 `json:",omitempty"`
	ComparisonCompact     bool                 `json:",omitempty"`
	ComparisonMetadata    bool                 `json:",omitempty"`
	ComparisonHistoryOpen bool                 `json:",omitempty"`
	ComparisonCommon      bool                 `json:",omitempty"`
	ComparisonFileHistory bool                 `json:",omitempty"`
}

// AppFilesLayout and AppFilesOrder are embedded so the encoded page keeps its
// original flat fields and their order.
type AppFilesLayout struct {
	WholeTree bool
	FlatFiles bool
}
type AppFilesOrder struct {
	FileSort          string `json:",omitempty"`
	FilesFoldersFirst bool   `json:",omitempty"`
}

type AppFilesModeReading struct {
	Mode      int
	Path      string
	Anchor    string
	Position  UiListPosition
	OpenDirs  []string
	Collapsed bool
}

type AppSavedDefinitionDrafts struct {
	Editing string
	Drafts  map[string]*AppDefinitionDraft
}

type AppUISequenceRun struct {
	Mode           string              `json:"mode,omitempty"`
	DetailsOmitted bool                `json:"detailsOmitted,omitempty"`
	RequestID      string              `json:"requestId"`
	DefinitionID   string              `json:"definitionId"`
	Name           string              `json:"name"`
	Revision       uint64              `json:"revision"`
	Status         string              `json:"status"`
	Cause          string              `json:"cause,omitempty"`
	ActionID       string              `json:"actionId,omitempty"`
	Started        time.Time           `json:"started"`
	Finished       time.Time           `json:"finished,omitempty"`
	Historical     bool                `json:"historical"`
	HasEffects     bool                `json:"hasEffects"`
	Completed      int                 `json:"completed"`
	Total          int                 `json:"total"`
	Error          *AppUICommandError  `json:"error,omitempty"`
	Definitions    map[string]uint64   `json:"definitions"`
	Steps          []AppUISequenceStep `json:"steps"`
}

type AppSavedCommandLibrary struct {
	Open     bool
	Query    string
	Kind     string
	Selected string
	Source   string
	ListY    float32
	DetailsY float32
}

type AppSavedVersionFiles struct {
	Present       bool
	Open          bool
	Position      UiListPosition
	Common        string
	Worktree      string
	Source        string
	RevisionDraft string
	Query         string
	Kind          string
	Selected      string
	Revision      string
}

type AppCatalogPanelState struct {
	CatalogstateState
	ProfileDrafts map[string]*AppProfileDraft
	Drafts        map[string]*AppCatalogDraft
	Position      UiListPosition
	ScrollX       float32
	ScrollY       float32
}

type ThemeeditState struct {
	Query          string              `json:"query"`
	ModifiedOnly   bool                `json:"modifiedOnly"`
	ReturnSettings bool                `json:"returnSettings"`
	Open           bool                `json:"open"`
	Preview        bool                `json:"preview"`
	Draft          ThemeeditDefinition `json:"draft"`
	Role           string              `json:"role"`
	Hex            string              `json:"hex"`
	Group          string              `json:"group"`
	Error          string              `json:"error,omitempty"`
}

type AppSshOpenState struct {
	Open    bool
	Host    string
	User    string
	Port    string
	Path    string
	Git     string
	Python  string
	Adapter string
}

type AppSavedCommandPanel struct {
	OutputExpanded bool
	Open           bool
	ID             string
	Values         map[string]string
	Reading        *EditorReadingState
	ScrollY        float32
}

type AppSavedLogView struct {
	Present        bool
	Query          string
	TaskRun        string
	Level          string
	TaskID         uint64
	FromOperations bool
	Position       UiListPosition
	Anchor         string
	Follow         bool
	DetailOpen     bool
	DetailRun      string
	DetailID       uint64
	Section        string
	Wrap           bool
	Reading        map[string]EditorReadingState
}

type ViewstateNumberInput struct {
	ViewstateNumberDraft
	ViewstateInputReading
}

type AppTypeface struct {
	Family string `json:"family,omitempty"`
	Size   int    `json:"size,omitempty"`
}

// AppOptIns are independent switches that default to off. A draft uses
// *bool to distinguish an explicit false from a field absent in an old file.
// Keep fields in file order. The settings window has its own display order.
type AppOptIns[T bool | *bool] struct {
	CLIFeedback       T `json:"cliFeedback,omitempty"`
	CLIUsageRecording T `json:"cliUsageRecording,omitempty"`
}

// These two groups are copied unchanged between the draft and its wire
// representation. The list between them distinguishes missing from empty.
type AppTextSettings struct {
	Font               string
	FontSize           float32
	TabSize            int
	DiffContext        string
	DiffMarkerPosition string `json:",omitempty"`
}

type AppDisplaySettings struct {
	ShowWhitespace    bool
	Wrap              bool
	SourceWrap        *bool `json:",omitempty"`
	BlameWrap         bool  `json:",omitempty"`
	SearchContextWrap bool  `json:",omitempty"`
	MarkdownCodeWrap  bool  `json:",omitempty"`
	CommandOutputWrap bool  `json:",omitempty"`
	Layout            int
	Theme             string
	HoverModifier     string
	AvatarSource      string `json:",omitempty"`
	AvatarDirectory   string `json:",omitempty"`
	AvatarShape       string `json:",omitempty"`
	HashLength        int
}

// AppDraftControls preserves every missing or explicit choice. In
// particular LegacyAutomation is carried through and never enables access.
type AppDraftControls struct {
	LegacyAutomation  *bool `json:"AutomationEnabled,omitempty"`
	AutomationEnabled *bool `json:"localCLIEnabled,omitempty"`
	AppOptIns[*bool]
	AutomationContentRead *bool
	ActivityMotion        *bool
	AutoUpdateChecks      *bool `json:",omitempty"`
	ToolbarSlots          *int
}

type AppReadingPrefs struct {
	AppDraftControls
	GitExecutable    string
	RecordOperations bool
	Diagnostics      DiagnosticConfig
	AppTextSettings
	ListHoverDisabled *[]string `json:",omitempty"`
	AppDisplaySettings
	Language         string
	HistoryBatch     int
	AutoHistoryLimit int
	GraphLaneSpacing int `json:",omitempty"`

	AutoUpdateCheckIntervalHours int                    `json:",omitempty"`
	Typefaces                    map[string]AppTypeface `json:",omitzero"`
}

type GitreadCommit struct {
	SummaryOnly    bool `json:",omitempty"`
	Shallow        bool
	OID            string
	Parents        []string
	Author         string
	Email          string
	Committer      string
	CommitterEmail string
	Message        string
	Time           int64
	CommitTime     int64
}

type AppUndoGroup struct {
	Root       string `json:"root"`
	Definition string `json:"definition"`
	Revision   uint64 `json:"revision"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
}

type AppUndoReceiptReference struct {
	Version     int             `json:"version"`
	OperationID string          `json:"operationId,omitempty"`
	ExecutionID string          `json:"executionId"`
	CommandID   string          `json:"commandId"`
	Sequence    uint64          `json:"sequence"`
	Effect      string          `json:"effect"`
	Token       AppUIStateToken `json:"committedToken"`
	PayloadKey  string          `json:"payloadKey"`
}

type AppFilterState struct {
	ReferenceMode string `json:",omitempty"`

	Context  []string
	Query    GitreadQuery
	Included map[string]bool
	Hidden   map[string]bool
}

type AppBookmark struct {
	Kind   string
	Target string
	Label  string
	Path   string
}

type AppQueryFailure struct {
	Status   string          `json:"status,omitempty"`
	Scope    *AppFilterState `json:"scope,omitempty"`
	Kind     string          `json:"kind"`
	Query    GitreadQuery    `json:"query"`
	Revision string          `json:"revision,omitempty"`
	All      bool            `json:"all"`
	Error    string          `json:"error"`
}

type AppPageInputs struct {
	EditingTerm         string      `json:",omitempty"`
	Find                AppListFind `json:",omitzero"`
	ComparisonFind      AppListFind `json:",omitzero"`
	Text                string
	Kind                string
	Path                string
	Since               string
	Until               string
	FileFilter          string
	Regexp              bool
	Follow              bool
	Filters             []GitreadHistoryFilter
	FilterDraft         GitreadHistoryFilter
	FiltersOpen         bool
	ConditionsHidden    bool `json:",omitempty"`
	CompareA            string
	CompareB            string
	SearchRecordsOpen   bool
	SearchRecordsFilter string
}

type AppListFind struct {
	PreviousTerms string `json:"previousTerms,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Pinned        string `json:"pinned,omitempty"`
	Editing       string `json:"editing,omitempty"`
	Regexp        bool   `json:"regexp,omitempty"`
	Enabled       bool   `json:"enabled"`
	Query         string `json:"query"`
	Current       string `json:"current,omitempty"`
}

type AppPageReading struct {
	SourceDigest         string            `json:",omitempty"`
	DiffDigest           string            `json:",omitempty"`
	PendingReveal        string            `json:",omitempty"`
	DiffSplitPercent     float32           `json:",omitempty"`
	TagX                 float32           `json:",omitempty"`
	TagY                 float32           `json:",omitempty"`
	MatchesAnchor        *SearchreadTarget `json:",omitempty"`
	MatchesColumnVersion int               `json:",omitempty"`
	BlameColumnVersion   int               `json:",omitempty"`
	FilesColumnVersion   int               `json:",omitempty"`
	FilesAnchor          string            `json:",omitempty"`
	HistoryColumnVersion int               `json:",omitempty"`
	ImageX               float32
	ImageY               float32
	InfoX                float32
	InfoY                float32
	ConditionX           float32
	ConditionY           float32
	History              UiListPosition
	Files                UiListPosition
	Blame                UiListPosition
	Matches              UiListPosition
	Columns              UiTableLayout `json:",omitzero"`
	FilesColumns         UiTableLayout `json:",omitzero"`
	BlameColumns         UiTableLayout `json:",omitzero"`
	MatchesColumns       UiTableLayout `json:",omitzero"`
	GraphX               float32
	HistoryCursor        string `json:",omitempty"`
	Code                 *EditorReadingState
	Diff                 *EditorDiffReadingState
	MarkdownX            float32
	MarkdownY            float32
	TOCOpen              bool
	TOCFilter            string
	DiagramModes         map[string]string `json:",omitempty"`
	SearchX              float32
	SearchY              float32
	SearchSplit          float32 `json:",omitempty"`
	MatchSelected        []int
	MatchRow             int
	MatchTarget          *SearchreadTarget
	MatchSelectedTargets []SearchreadTarget
	Zoom                 float32
	ImageFit             bool `json:",omitempty"`
}

type SearchreadTarget struct {
	Path string
	Line int
}

type GitreadQuery struct {
	Filters []GitreadHistoryFilter
	Order   string
	Tips    []string
	Exact   []string
	Skip    int
	Limit   int
	Text    string
	Kind    string
	Path    string
	Since   string
	Until   string
	Follow  bool
	Regexp  bool
}

type GitreadComparison struct {
	Old         string
	New         string
	Scope       string
	IgnoreSpace bool
}

type AppDefinitionDraft struct {
	ID           string                    `json:"id"`
	Name         string                    `json:"name"`
	Kind         string                    `json:"kind"`
	BaseKey      string                    `json:"baseKey"`
	SelectedStep string                    `json:"selectedStep"`
	BaseRevision uint64                    `json:"baseRevision"`
	Inputs       []AppDefinitionInputDraft `json:"inputs"`
	Steps        []AppDefinitionStepDraft  `json:"steps"`
	Source       *string                   `json:"source,omitempty"`
	Reading      *EditorReadingState       `json:"reading,omitempty"`
}

type AppUICommandError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type AppUISequenceStep struct {
	RequestID string             `json:"requestId,omitempty"`
	ParentID  string             `json:"parentRequestId,omitempty"`
	StepID    string             `json:"stepId"`
	CommandID string             `json:"commandId"`
	Status    string             `json:"status"`
	Revision  uint64             `json:"revision,omitempty"`
	Effect    bool               `json:"effect"`
	Error     *AppUICommandError `json:"error,omitempty"`
	Outputs   map[string]string  `json:"outputs,omitempty"`
}

type CatalogstateState struct {
	Section         string
	ProfileSelected string
	Open            bool
	Query           string
	Mode            string
	Selected        string
}

type AppProfileDraft struct {
	Name       string
	Backend    string
	Host       string
	User       string
	Port       string
	Git        string
	Python     string
	Adapter    string
	Connection string
}

type AppCatalogDraft struct {
	Baseline   string
	Connection string
	Execution  string
	Kind       string
	Path       string
	Name       string
	Group      string
	Host       string
	User       string
	Port       string
	Git        string
	Python     string
	Adapter    string
	Favorite   bool
}

type ThemeeditDefinition struct {
	Version int               `json:"version"`
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name"`
	Base    string            `json:"base"`
	Colors  map[string]string `json:"colors"`
}

type EditorReadingState struct {
	Selections    []EditorSelection
	FindScope     []EditorSelection
	X             float32
	Y             float64
	AnchorLine    int
	AnchorOffset  float64
	Folds         [][2]int
	FindOpen      bool
	ReplaceOpen   bool
	CaseSensitive bool
	WholeWord     bool
	Regex         bool
	InSelection   bool
	Find          string
	Replace       string
	GoToOpen      bool
	GoToText      string
	GoToOrigin    *EditorReadingOrigin `json:",omitempty"`
}

type ViewstateNumberDraft struct {
	Valid       bool
	Draft       string
	Initialized bool
}

type ViewstateInputReading struct {
	Anchor  int
	Caret   int
	Focused bool
}

type DiagnosticConfig struct {
	Level      string
	Save       bool
	CaptureGit bool
	FileMiB    int
	Files      int
	Days       int
	OutputKiB  int
}

type AppUIStateToken struct {
	Run      string `json:"run"`
	Revision uint64 `json:"revision"`
}

type GitreadHistoryFilter struct {
	Path  string
	Since string
	Until string
}

type UiTableLayout struct {
	Order  []string
	Widths map[string]float32
}

type EditorDiffReadingState struct {
	Sides           [2]EditorReadingState
	Y               float64
	OldActive       bool
	Revealed        [][2]int
	Selected        EditorDiffLineRange
	HasSelection    bool
	ExpandUnchanged bool
}

type AppDefinitionInputDraft struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Options  string `json:"options"`
	Required bool   `json:"required"`
}

type AppDefinitionStepDraft struct {
	Raw       bool                        `json:"raw"`
	ID        string                      `json:"id"`
	Command   string                      `json:"command"`
	Version   string                      `json:"version"`
	Arguments string                      `json:"arguments"`
	Bindings  []AppDefinitionBindingDraft `json:"bindings"`
}

type EditorSelection struct {
	Anchor int
	Head   int
}

type EditorReadingOrigin struct {
	X float32
	Y float64
}

type EditorDiffLineRange struct {
	Side  EditorDiffSide
	Start int
	End   int
}

type AppDefinitionBindingDraft struct {
	ID       string `json:"id"`
	Argument string `json:"argument"`
	Source   string `json:"source"`
	Input    string `json:"input"`
	Step     string `json:"step"`
	Field    string `json:"field"`
}

type EditorDiffSide uint8

// Page-owned durable sidebar values, independent of task/SDK runtime objects.
type AppPageSidebar struct {
	Filter, Sort, Mode, Cursor string
	Collapsed, FilterCollapsed map[string]bool
	GroupSort                  map[string]AppSidebarOrder
	Position                   UiListPosition
}

type AppPageReadingOptions struct {
	SourceWrap           *bool `json:",omitempty"`
	Layout               int
	Wrap, ShowWhitespace bool
	Context              string
}
