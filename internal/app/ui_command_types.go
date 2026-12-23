package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"

	"xggit/internal/gitread"
	"xggit/internal/operation"
)

const UICommandSchema = 1

type UIStateToken struct {
	Run      string `json:"run"`
	Revision uint64 `json:"revision"`
}
type UIParameter struct {
	Fields   []UIParameter `json:"fields,omitempty"`
	Name     string        `json:"name"`
	Title    string        `json:"title"`
	Type     string        `json:"type"`
	Required bool          `json:"required,omitempty"`
	Enum     []string      `json:"enum,omitempty"`
}
type UICommandSpec struct {
	Definition UICommandDefinitionInfo `json:"definition"`
	ID         string                  `json:"id"`
	Title      string                  `json:"title"`
	Parameters []UIParameter           `json:"parameters,omitempty"`
	Disabled   string                  `json:"disabledReason,omitempty"`
	Undoable   bool                    `json:"undoable"`
}
type UICommandRequest struct {
	Version   int             `json:"version"`
	ID        string          `json:"id"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Expected  *UIStateToken   `json:"expected,omitempty"`
	Source    string          `json:"source,omitempty"`
	candidate *navCandidate
	sequence  *sequenceInvocation

	automaticUpdate bool
}
type UICommandError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type UICommandResult struct {
	ParentRequestID string                 `json:"parentRequestId,omitempty"`
	RootRequestID   string                 `json:"rootRequestId,omitempty"`
	StepID          string                 `json:"stepId,omitempty"`
	Target          *commandKernelTarget   `json:"target,omitempty"`
	Receipts        []commandKernelReceipt `json:"receipts,omitempty"`
	CommittedToken  *UIStateToken          `json:"committedToken,omitempty"`
	OriginContext   UICommandContext       `json:"originContext"`
	OmittedTasks    int                    `json:"omittedTasks,omitempty"`
	Version         int                    `json:"version"`
	RequestID       string                 `json:"requestId"`
	CommandID       string                 `json:"commandId"`
	Status          string                 `json:"status"`
	BeforeToken     UIStateToken           `json:"before"`
	AfterToken      UIStateToken           `json:"after"`
	ActionID        string                 `json:"actionId,omitempty"`
	Tasks           []UICommandTaskState   `json:"tasks,omitempty"`
	Error           *UICommandError        `json:"error,omitempty"`
	Data            any                    `json:"data,omitempty"`
}

// OriginContext describes the UI at admission, not a normalized command target.
// Actual read locations/bindings are captured independently per task.
type UICommandContext struct {
	SourceID   string `json:"sourceId,omitempty"`
	Repository string `json:"repository,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	PageID     string `json:"pageId,omitempty"`
}
type UICommandTaskState struct {
	ReusedExecutionID string               `json:"reusedExecutionId,omitempty"`
	ExecutionID       string               `json:"executionId,omitempty"`
	ExecutionTaskID   uint64               `json:"executionTaskId,omitempty"`
	SourceID          string               `json:"sourceId,omitempty"`
	Location          string               `json:"location,omitempty"`
	Binding           *gitread.BindingInfo `json:"executionBinding,omitempty"`
	Run               string               `json:"run,omitempty"`
	ID                uint64               `json:"id,omitempty"`
	Kind              string               `json:"kind"`
	Generation        uint64               `json:"generation"`
	Status            string               `json:"status"`
}

type uiCommandExecution struct {
	// intent is the prepared target of a command without a field of its own.
	// Pages reach this type through their jobs, so it must not name App.
	intent any
	// A non-nil queue delivers this command's reads on its calling goroutine
	// when neither a window nor an owner-thread dispatcher is present.
	localReadCompletions []func()
	collaboration        *collaborationIntent
	domainOwner          *session       // Original prepared owner; released with the formal execution.
	operationKind        string         // Semantic purpose of this formal invocation; independent of recording.
	filterReferences     *filterState   // Detached original reference scope for actual history inverses.
	recordObserver       *commandRecord // Observer only; cannot execute or settle business work.
	observation          bool           // A sequence query result can be inspected but owns no business task.
	admission            uint64
	sharedProfile        *sharedProfileIntent
	configuration        *executionConfigurationIntent
	themeImport          *themeImportIntent
	dismissNavigator     bool
	panels               *panelCoordination
	reader               *readerIntent
	sequenceOwner        *commandSequenceRun
	sequence             *commandSequenceRun
	undoProjection       *undoProjection
	undo                 *undoReplayIntent
	sidebar              *sidebarInteractionIntent
	navigation           *navigationProjection
	applicationControl   bool // Panel dismissal cannot cancel workspace Undo/read work.
	auxiliary            *auxiliaryIntent
	export               *fileExportIntent
	clipboard            *clipboardIntent
	preferences          *repositoryPreferenceIntent
	lifecycle            *readLifecycleIntent
	workspace            *workspaceIntent
	cancel               *taskCancelIntent
	tag                  *tagOpenIntent
	directory            *treeDirectoryIntent
	file                 *fileSelectionIntent
	locate               *historyLocationIntent
	selection            *historySelectionIntent
	result               UICommandResult
	kernel               *commandKernelExecution
}

func (e *uiCommandExecution) typed() bool {
	return e.intent != nil || e.collaboration != nil || e.sidebar != nil || e.undo != nil || e.sharedProfile != nil || e.configuration != nil || e.themeImport != nil || e.sequence != nil || e.reader != nil || e.auxiliary != nil || e.export != nil || e.clipboard != nil || e.preferences != nil || e.lifecycle != nil || e.workspace != nil || e.cancel != nil || e.tag != nil || e.directory != nil || e.file != nil || e.selection != nil || e.locate != nil
}

type uiCommandTask struct {
	slot       *job
	generation uint64
	kernel     *commandKernelTask
	override   string
	kind       string
	execution  *uiCommandExecution
	index      int
	done       bool
}
type uiCommandRuntime struct {
	admission   uint64 // Current run only; orders actual execution admission, never restored.
	sequences   sequenceRuntime
	definitions definitionRuntime
	library     commandLibraryPanel
	run         string
	revision    uint64
	fingerprint [32]byte
	initialized bool
	active      *uiCommandExecution
	activeTask  *uiCommandTask
	executions  map[string]*uiCommandExecution
	order       []string
	panel       uiCommandPanel
}
type uiCommandArgs struct {
	domainRaw       json.RawMessage
	automaticUpdate bool
	TreeChanges     []directoryChange       `json:"treeChanges,omitempty"`
	ColumnOrder     []string                `json:"columnOrder,omitempty"`
	ColumnWidths    []historyColumnWidth    `json:"columnWidths,omitempty"`
	Folds           string                  `json:"folds,omitempty"`
	TaskToken       string                  `json:"taskToken,omitempty"`
	Run             string                  `json:"run,omitempty"`
	ContentRead     *bool                   `json:"contentRead,omitempty"`
	Input           string                  `json:"input,omitempty"`
	Step            string                  `json:"step,omitempty"`
	Binding         string                  `json:"binding,omitempty"`
	Fields          []commandFormField      `json:"fields,omitempty"`
	Format          string                  `json:"format,omitempty"`
	FoldersFirst    *bool                   `json:"foldersFirst,omitempty"`
	StarredFirst    *bool                   `json:"starredFirst,omitempty"`
	Reset           *bool                   `json:"reset,omitempty"`
	Columns         string                  `json:"columns,omitempty"`
	WrapEditor      string                  `json:"wrapEditor,omitempty"`
	Wrap            *bool                   `json:"wrap,omitempty"`
	Value           string                  `json:"value,omitempty"`
	OnlyFile        *bool                   `json:"onlyFile,omitempty"`
	Follow          *bool                   `json:"follow,omitempty"`
	Reveal          *bool                   `json:"reveal,omitempty"`
	Side            string                  `json:"side,omitempty"`
	Part            string                  `json:"part,omitempty"`
	Parent          string                  `json:"parent,omitempty"`
	IgnoreSpace     *bool                   `json:"ignoreSpace,omitempty"`
	Job             string                  `json:"job,omitempty"`
	Generation      string                  `json:"generation,omitempty"`
	Recursive       *bool                   `json:"recursive,omitempty"`
	Worktree        string                  `json:"worktree,omitempty"`
	Commits         []string                `json:"commits,omitempty"`
	Ranges          []historySelectionRange `json:"ranges,omitempty"`
	First           string                  `json:"first,omitempty"`
	Last            string                  `json:"last,omitempty"`
	Cursor          string                  `json:"cursor,omitempty"`
	ProjectionToken string                  `json:"projectionToken,omitempty"`
	SelectionToken  string                  `json:"selectionToken,omitempty"`
	Count           string                  `json:"count,omitempty"`
	Source          string                  `json:"source,omitempty"`
	Result          string                  `json:"result,omitempty"`
	Level           string                  `json:"level,omitempty"`
	Operation       string                  `json:"operation,omitempty"`
	Task            string                  `json:"task,omitempty"`
	Action          string                  `json:"action,omitempty"`
	Section         string                  `json:"section,omitempty"`
	Scope           string                  `json:"scope,omitempty"`
	Enabled         *bool                   `json:"enabled,omitempty"`
	CaseSensitive   *bool                   `json:"caseSensitive,omitempty"`
	WholeWord       *bool                   `json:"wholeWord,omitempty"`
	InSelection     *bool                   `json:"inSelection,omitempty"`
	Connection      string                  `json:"connection,omitempty"`
	Execution       string                  `json:"execution,omitempty"`
	Favorite        *bool                   `json:"favorite,omitempty"`
	Open            *bool                   `json:"open,omitempty"`
	Sort            string                  `json:"sort,omitempty"`
	present         map[string]bool
	Line            string  `json:"line,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	ModifiedOnly    *bool   `json:"modifiedOnly,omitempty"`
	Group           string  `json:"group,omitempty"`
	Name            string  `json:"name,omitempty"`
	Role            string  `json:"role,omitempty"`
	Color           string  `json:"color,omitempty"`
	Host            string  `json:"host,omitempty"`
	User            string  `json:"user,omitempty"`
	Port            string  `json:"port,omitempty"`
	Git             string  `json:"git,omitempty"`
	Python          string  `json:"python,omitempty"`
	Adapter         string  `json:"adapter,omitempty"`
	Executable      *string `json:"executable,omitempty"`
	Context         string  `json:"context,omitempty"`
	Category        string  `json:"category,omitempty"`
	Region          string  `json:"region,omitempty"`
	Edge            string  `json:"edge,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	TabWidth        string  `json:"tabWidth,omitempty"`
	Whitespace      *bool   `json:"whitespace,omitempty"`
	RequestID       string  `json:"requestId,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Join            string  `json:"join,omitempty"`
	Path            string  `json:"path,omitempty"`
	Revision        string  `json:"revision,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Tree            string  `json:"tree,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
	Expanded        *bool   `json:"expanded,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
	Since           string  `json:"since,omitempty"`
	Until           string  `json:"until,omitempty"`
}

func uiBool(v bool) *bool     { return &v }
func uiText(v string) *string { return &v }

// Only the struct storage is pooled. Callers own the encoded JSON.
type commandArgumentBuffer struct {
	uiCommandArgs
	Line string `json:"line"`
}

var argumentBuffers = sync.Pool{New: func() any { return new(commandArgumentBuffer) }}

func commandArguments(v uiCommandArgs) json.RawMessage {
	data, _ := encodeCommandArguments(v, false)
	return data
}

func controlArguments(v uiCommandArgs) (json.RawMessage, string) {
	return encodeCommandArguments(v, true)
}

func encodeCommandArguments(v uiCommandArgs, control bool) (json.RawMessage, string) {
	buf := argumentBuffers.Get().(*commandArgumentBuffer)
	buf.uiCommandArgs = v
	var data []byte
	var key string
	if v.Line == "" && v.present["line"] {
		// Clearing the mounted Go To field sends an explicit empty line.
		// Control keys still hash the ordinary encoding with line omitted.
		data, _ = json.Marshal(buf)
		if control {
			key = preferenceKey(&buf.uiCommandArgs)
		}
	} else {
		data, _ = json.Marshal(&buf.uiCommandArgs)
		if control {
			sum := sha256.Sum256(data)
			key = hex.EncodeToString(sum[:])
		}
	}
	// Do not retain a page, draft, selection, or connection argument between calls.
	*buf = commandArgumentBuffer{}
	argumentBuffers.Put(buf)
	return data, key
}

func (a *App) invokeCommand(id, source string, args uiCommandArgs) UICommandResult {
	return a.invokeRawCommand(id, source, commandArguments(args))
}
func (a *App) invokeRawCommand(id, source string, args json.RawMessage) UICommandResult {
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: source})
	if result.Error != nil {
		a.error = result.Error.Message
	}
	return result
}
func commandSource(s string) string {
	switch s {
	case "button", "link", "menu", "shortcut", "palette", "console", "test", "composite":
		return s
	}
	return "internal"
}
func newCommandRequestID() string { return operation.Token() }

func (a *App) commandRun() string {
	if a.commands.run == "" {
		a.commands.run = operation.Token()
	}
	return a.commands.run
}
