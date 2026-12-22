package app

import (
	"fmt"
	"slices"
	"xggit/internal/logconsole"
	"xggit/internal/titlebar"
	"xggit/internal/updatecontrol"
)

// These values belong to the application-command kernel. Migrated commands
// expose detached targets/receipts through v1 results; none are persisted in
// the workspace schema.
type commandKernelOwner struct {
	SourceID     string `json:"sourceId,omitempty"`
	RepoIdentity string `json:"repository,omitempty"`
	Worktree     string `json:"worktree,omitempty"`
	PageID       string `json:"pageId,omitempty"`
}

type commandKernelTarget struct {
	SSHConnection          *commandKernelSSHConnection          `json:"sshConnection,omitempty"`
	HistoryInputs          *commandKernelHistoryInputs          `json:"historyInputs,omitempty"`
	SidebarInteraction     *commandKernelSidebarInteraction     `json:"sidebarInteraction,omitempty"`
	Restart                *commandKernelRestart                `json:"restart,omitempty"`
	Recovery               *commandKernelRecovery               `json:"recovery,omitempty"`
	Installation           *commandKernelInstallation           `json:"installation,omitempty"`
	Update                 *updatecontrol.Fact                  `json:"update,omitempty"`
	Titlebar               *titlebar.Configuration              `json:"titlebar,omitempty"`
	ToolbarUse             *commandKernelToolbarUse             `json:"toolbarUse,omitempty"`
	LogMaintenance         *commandKernelLogMaintenance         `json:"logMaintenance,omitempty"`
	Jobs                   []commandKernelJob                   `json:"jobs,omitempty"`
	LogSnapshot            *commandKernelLogSnapshot            `json:"logSnapshot,omitempty"`
	LogConsole             *logconsole.State                    `json:"logConsole,omitempty"`
	Profile                *commandKernelProfile                `json:"profile,omitempty"`
	Catalog                *commandKernelCatalog                `json:"catalog,omitempty"`
	ExecutionConfiguration *commandKernelExecutionConfiguration `json:"executionConfiguration,omitempty"`
	VersionFiles           *commandKernelVersionFiles           `json:"versionFiles,omitempty"`
	Theme                  *commandKernelTheme                  `json:"theme,omitempty"`
	Reader                 *commandKernelReader                 `json:"reader,omitempty"`
	Undo                   *commandKernelUndo                   `json:"undo,omitempty"`
	Auxiliary              *commandKernelAuxiliary              `json:"auxiliary,omitempty"`
	Export                 *commandKernelExport                 `json:"export,omitempty"`
	Clipboard              *commandKernelClipboard              `json:"clipboard,omitempty"`
	Favorite               *commandKernelFavorite               `json:"favorite,omitempty"`
	SearchRecord           *commandKernelSearchRecord           `json:"searchRecord,omitempty"`
	Sidebar                *commandKernelSidebar                `json:"sidebar,omitempty"`
	Graph                  *UIHistoryGraphSummary               `json:"graph,omitempty"`
	HistoryWindow          *UIHistoryWindow                     `json:"historyWindow,omitempty"`
	Presentation           *commandKernelPresentation           `json:"presentation,omitempty"`
	ResultSelection        *commandKernelResultSelection        `json:"resultSelection,omitempty"`
	Reading                *commandKernelReading                `json:"reading,omitempty"`
	ReferenceScope         *commandKernelReferenceScope         `json:"referenceScope,omitempty"`
	Configuration          *commandKernelReadingConfiguration   `json:"configuration,omitempty"`
	Body                   *commandKernelBody                   `json:"body,omitempty"`
	Lifecycle              *commandKernelReadLifecycle          `json:"lifecycle,omitempty"`
	Workspace              *commandKernelWorkspace              `json:"workspace,omitempty"`
	Task                   *commandKernelJob                    `json:"task,omitempty"`
	Object                 *commandKernelObject                 `json:"object,omitempty"`
	Directory              *commandKernelDirectory              `json:"directory,omitempty"`
	FileTree               *commandKernelFileTree               `json:"fileTree,omitempty"`
	Reference              string                               `json:"reference,omitempty"`
	SelectionCount         int                                  `json:"selectionCount"`
	SelectionKey           string                               `json:"selectionKey,omitempty"`
	CursorOID              string                               `json:"cursor,omitempty"`
	Line                   int                                  `json:"line,omitempty"`
	Revision               string                               `json:"revision,omitempty"`
	DestinationPageID      string                               `json:"destinationPageId,omitempty"`
	Owner                  commandKernelOwner                   `json:"owner"`
	ObjectIDs              []string                             `json:"commits,omitempty"`
	Path                   string                               `json:"path,omitempty"`
	Side                   string                               `json:"side,omitempty"`
}

// Applied content identity/counts only. Never retain code, matches or errors in
// the result cache, nor treat a ready model as a persistence/Undo payload.
type commandKernelBody struct {
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	Revision       string `json:"revision,omitempty"`
	Path           string `json:"path,omitempty"`
	Count          int    `json:"count,omitempty"`
	Bytes          int    `json:"bytes,omitempty"`
}

type commandKernelWorkspace struct {
	ActiveRepository string `json:"activeRepository"`
	ActiveSourceID   string `json:"activeSourceId,omitempty"`
	ActivePage       string `json:"activePage"`
	RepositoryOpen   bool   `json:"repositoryOpen"`
	PageOpen         bool   `json:"pageOpen"`
}

type commandKernelJob struct {
	Name        string `json:"name"`
	Owner       string `json:"owner,omitempty"`
	Generation  uint64 `json:"generation"`
	ExecutionID string `json:"executionId,omitempty"`
	Requested   bool   `json:"cancelRequested"`
}

// Bounded object identity, never an annotation/body or an Undo payload.
type commandKernelObject struct {
	OID        string `json:"oid"`
	Type       string `json:"type"`
	Target     string `json:"target"`
	TargetType string `json:"targetType"`
	Annotated  bool   `json:"annotated"`
}

// Directory facts describe applied expansion/metadata, not an in-flight read.
// Counts keep bulk results bounded; Path on the target identifies a single dir.
type commandKernelDirectory struct {
	Expanded    bool   `json:"expanded"`
	Loaded      bool   `json:"loaded"`
	LoadedCount int    `json:"loadedCount"`
	FullLoaded  bool   `json:"fullLoaded"`
	Error       string `json:"error,omitempty"`
}

type commandKernelFileTree struct {
	Sort         string `json:"sort"`
	FoldersFirst bool   `json:"foldersFirst"`
	Filter       string `json:"filter"`
	Scope        string `json:"scope"`
	Layout       string `json:"layout"`
}

func (t commandKernelTarget) clone() commandKernelTarget {
	if t.SSHConnection != nil {
		v := *t.SSHConnection
		t.SSHConnection = &v
	}
	if t.HistoryInputs != nil {
		value := *t.HistoryInputs
		t.HistoryInputs = &value
	}
	if t.Restart != nil {
		v := *t.Restart
		t.Restart = &v
	}
	if t.Recovery != nil {
		v := *t.Recovery
		t.Recovery = &v
	}
	if t.Installation != nil {
		v := *t.Installation
		t.Installation = &v
	}
	if t.Update != nil {
		v := *t.Update
		t.Update = &v
	}
	if t.Titlebar != nil {
		v := *t.Titlebar
		t.Titlebar = &v
	}
	if t.ToolbarUse != nil {
		v := *t.ToolbarUse
		t.ToolbarUse = &v
	}
	if t.LogMaintenance != nil {
		v := *t.LogMaintenance
		t.LogMaintenance = &v
	}
	t.Jobs = slices.Clone(t.Jobs)
	if t.LogSnapshot != nil {
		v := *t.LogSnapshot
		t.LogSnapshot = &v
	}
	if t.LogConsole != nil {
		v := *t.LogConsole
		t.LogConsole = &v
	}
	if t.Profile != nil {
		v := *t.Profile
		t.Profile = &v
	}
	if t.Catalog != nil {
		x := *t.Catalog
		t.Catalog = &x
	}
	if t.ExecutionConfiguration != nil {
		x := *t.ExecutionConfiguration
		t.ExecutionConfiguration = &x
	}
	if t.VersionFiles != nil {
		v := *t.VersionFiles
		t.VersionFiles = &v
	}
	if t.Theme != nil {
		v := *t.Theme
		t.Theme = &v
	}
	if t.Reader != nil {
		v := *t.Reader
		t.Reader = &v
	}
	if t.Undo != nil {
		v := t.Undo.clone()
		t.Undo = &v
	}
	if t.Auxiliary != nil {
		v := *t.Auxiliary
		t.Auxiliary = &v
	}
	if t.Export != nil {
		v := *t.Export
		t.Export = &v
	}
	if t.Clipboard != nil {
		v := *t.Clipboard
		t.Clipboard = &v
	}
	if t.Favorite != nil {
		value := *t.Favorite
		t.Favorite = &value
	}
	if t.SearchRecord != nil {
		value := *t.SearchRecord
		t.SearchRecord = &value
	}
	if t.SidebarInteraction != nil {
		value := *t.SidebarInteraction
		t.SidebarInteraction = &value
	}
	if t.Sidebar != nil {
		value := *t.Sidebar
		t.Sidebar = &value
	}
	t.ObjectIDs = slices.Clone(t.ObjectIDs)
	if t.Graph != nil {
		value := *t.Graph
		t.Graph = &value
	}
	if t.HistoryWindow != nil {
		value := *t.HistoryWindow
		t.HistoryWindow = &value
	}
	if t.Presentation != nil {
		value := *t.Presentation
		t.Presentation = &value
	}
	if t.ResultSelection != nil {
		v := *t.ResultSelection
		t.ResultSelection = &v
	}
	if t.Reading != nil {
		value := *t.Reading
		t.Reading = &value
	}
	if t.ReferenceScope != nil {
		value := t.ReferenceScope.clone()
		t.ReferenceScope = &value
	}
	if t.Configuration != nil {
		value := *t.Configuration
		t.Configuration = &value
	}
	if t.Body != nil {
		value := *t.Body
		t.Body = &value
	}
	if t.Lifecycle != nil {
		value := *t.Lifecycle
		t.Lifecycle = &value
	}
	if t.Workspace != nil {
		value := *t.Workspace
		t.Workspace = &value
	}
	if t.Task != nil {
		value := *t.Task
		t.Task = &value
	}
	if t.Object != nil {
		value := *t.Object
		t.Object = &value
	}
	if t.Directory != nil {
		value := *t.Directory
		t.Directory = &value
	}
	if t.FileTree != nil {
		value := *t.FileTree
		t.FileTree = &value
	}
	return t
}

func (t commandKernelTarget) equal(other commandKernelTarget) bool {
	if (t.SSHConnection == nil) != (other.SSHConnection == nil) || t.SSHConnection != nil && *t.SSHConnection != *other.SSHConnection {
		return false
	}
	if (t.HistoryInputs == nil) != (other.HistoryInputs == nil) || t.HistoryInputs != nil && *t.HistoryInputs != *other.HistoryInputs {
		return false
	}
	if (t.Restart == nil) != (other.Restart == nil) || t.Restart != nil && *t.Restart != *other.Restart {
		return false
	}
	if (t.Recovery == nil) != (other.Recovery == nil) || t.Recovery != nil && *t.Recovery != *other.Recovery {
		return false
	}
	if (t.Installation == nil) != (other.Installation == nil) || t.Installation != nil && *t.Installation != *other.Installation {
		return false
	}
	if (t.Update == nil) != (other.Update == nil) || t.Update != nil && *t.Update != *other.Update {
		return false
	}
	if (t.Titlebar == nil) != (other.Titlebar == nil) || t.Titlebar != nil && *t.Titlebar != *other.Titlebar {
		return false
	}
	if (t.ToolbarUse == nil) != (other.ToolbarUse == nil) || t.ToolbarUse != nil && *t.ToolbarUse != *other.ToolbarUse {
		return false
	}
	if (t.LogMaintenance == nil) != (other.LogMaintenance == nil) || t.LogMaintenance != nil && *t.LogMaintenance != *other.LogMaintenance {
		return false
	}
	if !slices.Equal(t.Jobs, other.Jobs) {
		return false
	}
	if (t.LogSnapshot == nil) != (other.LogSnapshot == nil) || t.LogSnapshot != nil && *t.LogSnapshot != *other.LogSnapshot {
		return false
	}
	if (t.LogConsole == nil) != (other.LogConsole == nil) || t.LogConsole != nil && *t.LogConsole != *other.LogConsole {
		return false
	}
	if (t.Profile == nil) != (other.Profile == nil) || t.Profile != nil && *t.Profile != *other.Profile {
		return false
	}
	if (t.Catalog == nil) != (other.Catalog == nil) || t.Catalog != nil && *t.Catalog != *other.Catalog {
		return false
	}
	if (t.ExecutionConfiguration == nil) != (other.ExecutionConfiguration == nil) || t.ExecutionConfiguration != nil && *t.ExecutionConfiguration != *other.ExecutionConfiguration {
		return false
	}
	if (t.VersionFiles == nil) != (other.VersionFiles == nil) || t.VersionFiles != nil && *t.VersionFiles != *other.VersionFiles {
		return false
	}
	if (t.Theme == nil) != (other.Theme == nil) || t.Theme != nil && *t.Theme != *other.Theme {
		return false
	}
	if (t.Undo == nil) != (other.Undo == nil) || t.Undo != nil && preferenceKey(t.Undo) != preferenceKey(other.Undo) {
		return false
	}
	if (t.Auxiliary == nil) != (other.Auxiliary == nil) || t.Auxiliary != nil && *t.Auxiliary != *other.Auxiliary {
		return false
	}
	if (t.Export == nil) != (other.Export == nil) || t.Export != nil && *t.Export != *other.Export {
		return false
	}
	if (t.Clipboard == nil) != (other.Clipboard == nil) || t.Clipboard != nil && *t.Clipboard != *other.Clipboard {
		return false
	}
	if (t.Favorite == nil) != (other.Favorite == nil) || t.Favorite != nil && *t.Favorite != *other.Favorite {
		return false
	}
	if (t.SearchRecord == nil) != (other.SearchRecord == nil) || t.SearchRecord != nil && *t.SearchRecord != *other.SearchRecord {
		return false
	}
	if (t.SidebarInteraction == nil) != (other.SidebarInteraction == nil) || t.SidebarInteraction != nil && *t.SidebarInteraction != *other.SidebarInteraction {
		return false
	}
	if (t.Sidebar == nil) != (other.Sidebar == nil) || t.Sidebar != nil && *t.Sidebar != *other.Sidebar {
		return false
	}
	if (t.Graph == nil) != (other.Graph == nil) || t.Graph != nil && *t.Graph != *other.Graph {
		return false
	}
	if (t.HistoryWindow == nil) != (other.HistoryWindow == nil) || t.HistoryWindow != nil && *t.HistoryWindow != *other.HistoryWindow {
		return false
	}
	if (t.Presentation == nil) != (other.Presentation == nil) || t.Presentation != nil && *t.Presentation != *other.Presentation {
		return false
	}
	if (t.ResultSelection == nil) != (other.ResultSelection == nil) || t.ResultSelection != nil && *t.ResultSelection != *other.ResultSelection {
		return false
	}
	if (t.Reading == nil) != (other.Reading == nil) || t.Reading != nil && *t.Reading != *other.Reading {
		return false
	}
	if (t.ReferenceScope == nil) != (other.ReferenceScope == nil) || t.ReferenceScope != nil && !t.ReferenceScope.equal(*other.ReferenceScope) {
		return false
	}
	if (t.Configuration == nil) != (other.Configuration == nil) || t.Configuration != nil && *t.Configuration != *other.Configuration {
		return false
	}
	if (t.Body == nil) != (other.Body == nil) || t.Body != nil && *t.Body != *other.Body {
		return false
	}
	if (t.Lifecycle == nil) != (other.Lifecycle == nil) || t.Lifecycle != nil && *t.Lifecycle != *other.Lifecycle {
		return false
	}
	if (t.Workspace == nil) != (other.Workspace == nil) || t.Workspace != nil && *t.Workspace != *other.Workspace {
		return false
	}
	if (t.Task == nil) != (other.Task == nil) || t.Task != nil && *t.Task != *other.Task {
		return false
	}
	if (t.Object == nil) != (other.Object == nil) || t.Object != nil && *t.Object != *other.Object {
		return false
	}
	if (t.Directory == nil) != (other.Directory == nil) || t.Directory != nil && *t.Directory != *other.Directory {
		return false
	}
	if (t.FileTree == nil) != (other.FileTree == nil) || t.FileTree != nil && *t.FileTree != *other.FileTree {
		return false
	}
	return t.Owner == other.Owner && t.Reference == other.Reference && t.Path == other.Path && t.Side == other.Side && t.Line == other.Line && t.Revision == other.Revision && t.DestinationPageID == other.DestinationPageID && t.SelectionCount == other.SelectionCount && t.SelectionKey == other.SelectionKey && t.CursorOID == other.CursorOID && slices.Equal(t.ObjectIDs, other.ObjectIDs)
}

type commandKernelRequestFence struct {
	Lane       string
	Generation uint64
}

// A guard is captured after a request claims its lanes. Configuration versions
// and global UI revisions deliberately do not participate in this guard.
type commandKernelGuard struct {
	Owner           commandKernelOwner
	SourceEpoch     uint64
	PageIncarnation uint64
	Requests        []commandKernelRequestFence
}

func (g commandKernelGuard) clone() commandKernelGuard {
	g.Requests = slices.Clone(g.Requests)
	return g
}

func (g commandKernelGuard) validate() error {
	if (g.Owner.SourceID != "" || g.Owner.RepoIdentity != "" || g.Owner.Worktree != "") && g.SourceEpoch == 0 {
		return fmt.Errorf("missing source identity epoch")
	}
	if g.Owner.PageID != "" && g.PageIncarnation == 0 {
		return fmt.Errorf("missing page incarnation")
	}
	seen := make(map[string]bool, len(g.Requests))
	for _, request := range g.Requests {
		if request.Lane == "" || seen[request.Lane] {
			return fmt.Errorf("empty or duplicate request lane")
		}
		seen[request.Lane] = true
	}
	return nil
}

// The caller supplies a live snapshot on the state-owner thread. Missing lanes
// fail closed; extra, unrelated lanes do not invalidate this publication.
func (g commandKernelGuard) matches(live commandKernelGuard) bool {
	if g.Owner != live.Owner || g.SourceEpoch != live.SourceEpoch || g.PageIncarnation != live.PageIncarnation || live.validate() != nil {
		return false
	}
	for _, expected := range g.Requests {
		if !slices.Contains(live.Requests, expected) {
			return false
		}
	}
	return true
}

type commandKernelEffect struct {
	Kind   string              `json:"kind"`
	Before commandKernelTarget `json:"before"`
	After  commandKernelTarget `json:"after"`
}

func (e commandKernelEffect) clone() commandKernelEffect {
	e.Before, e.After = e.Before.clone(), e.After.clone()
	return e
}

type commandKernelReceipt struct {
	ExecutionID    string                `json:"executionId"`
	Sequence       uint64                `json:"sequence"`
	CommittedToken UIStateToken          `json:"committedToken"`
	Effects        []commandKernelEffect `json:"effects"`
}

func (r commandKernelReceipt) clone() commandKernelReceipt {
	r.Effects = slices.Clone(r.Effects)
	for i := range r.Effects {
		r.Effects[i] = r.Effects[i].clone()
	}
	return r
}

type commandKernelTaskState struct {
	ID                uint64
	Kind, Status      string
	Required          bool
	ReusedExecutionID string
}

type commandKernelResult struct {
	ExecutionID, CommandID, Status string
	Target                         commandKernelTarget
	Error                          *UICommandError
	Receipts                       []commandKernelReceipt
	Tasks                          []commandKernelTaskState
	OmittedTasks                   int
}

func cloneKernelError(err *UICommandError) *UICommandError {
	if err == nil {
		return nil
	}
	value := *err
	return &value
}
