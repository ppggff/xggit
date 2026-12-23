package cmdkernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"slices"
	"strings"

	"xggit/internal/gitread"
)

// Cancellation is a task contract, independent of command routing. Reads drop
// canceled results; a transaction must publish its actual verification/rollback
// outcome before the original task and execution settle.
type TaskCancellationPolicy uint8

const (
	DiscardCanceledRead TaskCancellationPolicy = iota + 1
	SettleCanceledTransaction
)

type Auxiliary struct {
	ProfileSelected           string `json:"profileSelected,omitempty"`
	Mode                      string `json:"mode,omitempty"`
	TaskGeneration            uint64 `json:"taskGeneration,omitempty"`
	TaskCancellationRequested bool   `json:"taskCancellationRequested,omitempty"`
	DetailVisible             bool   `json:"detailVisible,omitempty"`
	OutputExpanded            bool   `json:"outputExpanded,omitempty"`
	OutputBytes               int    `json:"outputBytes,omitempty"`
	Panel                     string `json:"panel"`
	Visible                   bool   `json:"visible"`
	CommandID                 string `json:"commandId,omitempty"`
	Key                       string `json:"key,omitempty"`
	Fields                    int    `json:"fieldCount,omitempty"`
	Bytes                     int    `json:"bytes,omitempty"`
	SettingsSession           uint64 `json:"settingsSession,omitempty"`
	Session                   uint64 `json:"session,omitempty"`
	ProbeGeneration           uint64 `json:"probeGeneration,omitempty"`
	ProbeRunning              bool   `json:"probeRunning,omitempty"`
	Category                  string `json:"category,omitempty"`
	Selected                  string `json:"selected,omitempty"`
	Count                     int    `json:"count,omitempty"`
	FocusRequested            bool   `json:"focusRequested,omitempty"`
}

// Metadata only: the result cache and operation history never retain copied text.
type Clipboard struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Bytes  int    `json:"bytes"`
	Key    string `json:"key"`
}

type ResultContract struct {
	ID           string   `json:"id"`
	Effects      []string `json:"effects"`
	TaskPolicies []string `json:"taskPolicies"`
	Tasks        string   `json:"tasks"`
	Notification string   `json:"notification"`
}

func (r ResultContract) allowsEffect(kind string) bool {

	for _, rule := range r.Effects {
		if rule == kind || strings.HasSuffix(rule, ".*") && strings.HasPrefix(kind, strings.TrimSuffix(rule, "*")) {
			return true
		}
	}
	return false
}
func (r ResultContract) AllowsTask(policy TaskCancellationPolicy) bool {
	mode := "read"
	if policy == SettleCanceledTransaction {
		mode = "transaction"
	}
	return slices.Contains(r.TaskPolicies, mode)
}

type ExecutionConfiguration struct {
	Configured      string `json:"configuredExecutable"`
	Candidate       string `json:"candidateExecutable"`
	Path            string `json:"verifiedPath,omitempty"`
	Version         string `json:"verifiedVersion,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	AppliedKey      string `json:"appliedSettingsKey,omitempty"`
	DraftKey        string `json:"draftKey,omitempty"`
	SettingsSession uint64 `json:"settingsSession"`
	DialogSession   uint64 `json:"dialogSession"`
	SettingsVisible bool   `json:"settingsVisible"`
}

type Catalog struct {
	EntryName          string `json:"entryName,omitempty"`
	EntryGroup         string `json:"entryGroup,omitempty"`
	EntryFavorite      bool   `json:"entryFavorite,omitempty"`
	ExecutionProfileID string `json:"executionProfileId,omitempty"`
	EntryID            string `json:"entryId,omitempty"`
	SourceID           string `json:"sourceId,omitempty"`
	Archived           bool   `json:"archived,omitempty"`
	Key                string `json:"key"`
	Revision           uint64 `json:"revision"`
	ApplicationGit     string `json:"applicationGit"`
	Sort               string `json:"sort"`
}

type Export struct {
	StoreRun     string `json:"storeRun,omitempty"`
	CutID        uint64 `json:"cutId,omitempty"`
	Captured     string `json:"captured,omitempty"`
	Kind         string `json:"kind"`
	Mode         string `json:"mode"`
	Format       string `json:"format"`
	Source       Owner  `json:"source"`
	QueryKey     string `json:"queryKey,omitempty"`
	SelectionKey string `json:"selectionKey,omitempty"`
	Revision     string `json:"revision,omitempty"`
	CountPending bool   `json:"countPending,omitempty"`
	Count        int    `json:"count"`
	Destination  string `json:"destination,omitempty"`
	Bytes        int64  `json:"bytes"`
	Key          string `json:"key,omitempty"`
}

// Detached counts and identity, never the fold map, graph or an Undo payload.
type UIHistoryGraphSummary struct {
	CollapsedCount int    `json:"collapsedCount"`
	VisibleCount   int    `json:"visibleCount"`
	HiddenCount    int    `json:"hiddenCount"`
	FoldsKey       string `json:"foldsKey"`
	Cursor         string `json:"cursor,omitempty"`
	CursorVisible  bool   `json:"cursorVisible"`
}

// A bounded fact identifies the exact accepted inputs, never a successful read.
type HistoryInputs struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Filters int    `json:"filterCount"`
	Regexp  bool   `json:"regexp"`
}

// A detached description of the displayed window, not its commits or index.
type UIHistoryWindow struct {
	Start      int  `json:"start"`
	Loaded     int  `json:"loaded"`
	Total      int  `json:"total"`
	TotalKnown bool `json:"totalKnown"`
	HasMore    bool `json:"hasMore"`
}

type LogMaintenance struct {
	StoreRun      string `json:"storeRun"`
	Mode          string `json:"mode"`
	Version       uint64 `json:"version"`
	Epoch         uint64 `json:"epoch"`
	Generation    uint64 `json:"generation"`
	Cut           uint64 `json:"cutId"`
	Disk          bool   `json:"disk"`
	MemoryRecords int    `json:"memoryRecords"`
	File          string `json:"file,omitempty"`
	BeforeBytes   int64  `json:"beforeBytes"`
	AfterBytes    int64  `json:"afterBytes"`
	Phase         string `json:"phase"`
	Complete      bool   `json:"complete"`
}

type LogSnapshot struct {
	StoreRun string `json:"storeRun"`
	Version  uint64 `json:"version"`
	Records  int    `json:"records"`
	Complete bool   `json:"complete"`
	Captured string `json:"captured"`
	Phase    string `json:"phase"`
}

// A bounded publication summary, never a payload, saved command or Undo state.
type ReadLifecycle struct {
	Operation  string `json:"operation"`
	Phase      string `json:"phase"`
	Location   string `json:"location,omitempty"`
	SourceID   string `json:"sourceId,omitempty"`
	Repository string `json:"repository,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	PageID     string `json:"pageId,omitempty"`
	PageKind   string `json:"pageKind,omitempty"`
	Head       string `json:"head,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Path       string `json:"path,omitempty"`
	References int    `json:"referenceCount"`
	Worktrees  int    `json:"worktreeCount"`
	Stashes    int    `json:"stashCount"`
}

// Reader targets are mounted presentations, never a pointer supplied by a
// caller. The ephemeral token changes when its document or editor is replaced.
type Reader struct {
	Scope, Source, Side, Identity, Mode, StateKey string
	FindOpen, GoToOpen                            bool
	LineCount                                     int
}

type ReadingConfiguration struct {
	Comparison gitread.Comparison `json:"comparison"`
	Scope      string             `json:"scope,omitempty"`
	Part       int                `json:"stashPart"`
	Parent     int                `json:"parent"`
	Order      string             `json:"order,omitempty"`
}

// Small scalar facts describe changes to reading controls, never document text
// or native views. Focus/heading facts describe requests, not rendered geometry.
type Presentation struct {
	Serial         uint64  `json:"requestSerial,omitempty"`
	OnlyFile       bool    `json:"onlyFile"`
	Follow         bool    `json:"follow"`
	Regexp         bool    `json:"regexp"`
	Kind           string  `json:"kind"`
	Field          string  `json:"field,omitempty"`
	Value          string  `json:"value,omitempty"`
	Path           string  `json:"path,omitempty"`
	Revision       string  `json:"revision,omitempty"`
	TextKey        string  `json:"textKey,omitempty"`
	Bytes          int     `json:"bytes,omitempty"`
	Visible        bool    `json:"visible"`
	DetailsVisible bool    `json:"detailsVisible"`
	FilesVisible   bool    `json:"filesVisible"`
	Focused        bool    `json:"focused"`
	Wrap           bool    `json:"wrap"`
	SourceWrap     bool    `json:"sourceWrap"`
	Whitespace     bool    `json:"whitespace"`
	Columns        int     `json:"columns,omitempty"`
	TabWidth       int     `json:"tabWidth,omitempty"`
	ImageFit       bool    `json:"imageFit,omitempty"`
	Zoom           float32 `json:"zoom,omitempty"`
	HeadingCount   int     `json:"headingCount,omitempty"`
	Target         int     `json:"target"`
	Size           float32 `json:"size,omitempty"`

	ComparisonHistory bool `json:"comparisonHistory,omitempty"`
	ComparisonCommon  bool `json:"comparisonCommon,omitempty"`
	ComparisonFile    bool `json:"comparisonFile,omitempty"`
}

// Page-owned reading state. Requests are transient; only a successful swap is
// saved. These bounded scalar facts never contain file bodies or native views.
type Reading struct {
	Mode           string `json:"mode"`
	Side           string `json:"side"`
	Path           string `json:"path,omitempty"`
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	PendingMode    string `json:"pendingMode,omitempty"`
	PendingSide    string `json:"pendingSide,omitempty"`
}

type ReferenceScope struct {
	Mode            string   `json:"mode"`
	Included        []string `json:"included"`
	Hidden          []string `json:"hidden"`
	IncludedCount   int      `json:"includedCount"`
	HiddenCount     int      `json:"hiddenCount"`
	IncludedOmitted int      `json:"includedOmitted"`
	HiddenOmitted   int      `json:"hiddenOmitted"`
	Key             string   `json:"key"`
}

func (v ReferenceScope) clone() ReferenceScope {
	v.Included, v.Hidden = slices.Clone(v.Included), slices.Clone(v.Hidden)
	return v
}
func (v ReferenceScope) equal(other ReferenceScope) bool {
	return v.Mode == other.Mode && v.Key == other.Key && v.IncludedCount == other.IncludedCount && v.HiddenCount == other.HiddenCount &&
		v.IncludedOmitted == other.IncludedOmitted && v.HiddenOmitted == other.HiddenOmitted &&
		slices.Equal(v.Included, other.Included) && slices.Equal(v.Hidden, other.Hidden)
}

// Scalar facts describe applied preferences, never full search queries, lists,
// session snapshots or executable Undo data.
type Favorite struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Path    string `json:"path,omitempty"`
	Present bool   `json:"present"`
	Index   int    `json:"index"`
	Count   int    `json:"count"`
	Key     string `json:"key"`
}
type SearchRecord struct {
	ID      string `json:"id,omitempty"`
	Present bool   `json:"present"`
	Starred bool   `json:"starred"`
	Count   int    `json:"count"`
	Key     string `json:"key"`
}
type Sidebar struct {
	Sort         string `json:"sort"`
	Mode         string `json:"mode"`
	FilterKey    string `json:"filterKey"`
	FilterBytes  int    `json:"filterBytes"`
	Group        string `json:"group,omitempty"`
	Order        string `json:"order,omitempty"`
	Override     bool   `json:"override"`
	FoldersFirst bool   `json:"foldersFirst"`
	StarredFirst bool   `json:"starredFirst"`
	Key          string `json:"key"`
}

func Key(v any) string {
	sum := StateFingerprint(v)
	return hex.EncodeToString(sum[:])
}

type Restart struct {
	Executable              string `json:"executable"`
	Bundle                  string `json:"bundle,omitempty"`
	StateDir                string `json:"stateDirectory"`
	Version                 string `json:"currentVersion"`
	TargetVersion           string `json:"targetVersion"`
	UpdateTransactionID     string `json:"updateTransactionId,omitempty"`
	ResumeFingerprint       string `json:"resumeFingerprint"`
	ParentPID               int    `json:"parentPid"`
	Generation              uint64 `json:"generation"`
	CheckpointSaved         bool   `json:"checkpointSaved"`
	SettingsSaved           bool   `json:"settingsSaved"`
	UpdateRelaunchRequested bool   `json:"updateRelaunchRequested,omitempty"`
	QuitRequested           bool   `json:"quitRequested"`
	CloseSaved              bool   `json:"closeSaved"`
	WorkspaceReleased       bool   `json:"workspaceReleased"`
	ProcessStarted          bool   `json:"processStarted"`
	ProcessID               int    `json:"processId,omitempty"`
	UndoCancelRequests      int    `json:"undoCancelRequests"`
}

type ResultSelection struct {
	Kind          string `json:"kind"`
	Revision      string `json:"revision,omitempty"`
	Path          string `json:"path,omitempty"`
	Line          int    `json:"line"`
	Commit        string `json:"commit,omitempty"`
	Index         int    `json:"index"`
	Count         int    `json:"count"`
	SelectedCount int    `json:"selectedCount"`
	SelectionKey  string `json:"selectionKey,omitempty"`
}

type Profile struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Key          string `json:"key"`
	AppliedKey   string `json:"appliedKey,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	ConnectionID string `json:"connectionId,omitempty"`
	Version      string `json:"verifiedVersion,omitempty"`
	Exists       bool   `json:"exists"`
	Completed    int    `json:"completed"`
	Total        int    `json:"total"`
}

type SidebarInteraction struct {
	Cursor       string `json:"cursor"`
	Filtered     bool   `json:"filtered"`
	VisibleRows  int    `json:"visibleRows"`
	ClosedCount  int    `json:"closedCount"`
	ExpansionKey string `json:"expansionKey"`
}

type SSHConnection struct {
	Endpoint string `json:"endpoint"`
	Key      string `json:"key"`
	Exists   bool   `json:"exists"`
}

type Theme struct {
	FilePath        string  `json:"filePath,omitempty"`
	FileBytes       int     `json:"fileBytes,omitempty"`
	FileKey         string  `json:"fileKey,omitempty"`
	EditorKey       string  `json:"editorKey"`
	CatalogKey      string  `json:"catalogKey"`
	Applied         string  `json:"applied"`
	DraftID         string  `json:"draftId"`
	Role            string  `json:"role"`
	Color           string  `json:"color"`
	SettingsKey     string  `json:"settingsKey"`
	Open            bool    `json:"open"`
	Preview         bool    `json:"preview"`
	SettingsVisible bool    `json:"settingsVisible"`
	Revision        uint64  `json:"revision"`
	SettingsSession uint64  `json:"settingsSession"`
	Themes          int     `json:"themeCount"`
	Colors          int     `json:"colorCount"`
	ScrollX         float32 `json:"scrollX"`
	ScrollY         float32 `json:"scrollY"`
}

type ToolbarUse struct {
	CommandID string `json:"commandId"`
	Count     uint32 `json:"count"`
	Last      uint64 `json:"last"`
	Key       string `json:"key"`
}

type StateToken struct {
	Run      string `json:"run"`
	Revision uint64 `json:"revision"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Hash the same deterministic JSON as json.Marshal without materializing a
// second copy of every page and command. Discard partial output on errors.
func StateFingerprint(v any) [sha256.Size]byte {
	h := sha256.New()
	if err := jsonv2.MarshalWrite(h, v, json.DefaultOptionsV1()); err != nil {
		return sha256.Sum256(nil)
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

// Provenance, never inverse instructions or authorization to replay an Effect.
// Each reference binds an observed receipt to the separately stored payload.
type UndoReceiptReference struct {
	Version     int        `json:"version"`
	OperationID string     `json:"operationId,omitempty"`
	ExecutionID string     `json:"executionId"`
	CommandID   string     `json:"commandId"`
	Sequence    uint64     `json:"sequence"`
	Effect      string     `json:"effect"`
	Token       StateToken `json:"committedToken"`
	PayloadKey  string     `json:"payloadKey"`
}

func CloneUndoReference(v *UndoReceiptReference) *UndoReceiptReference {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}

// Scalar association and actual stack transition only; the inverse remains in
// savedUndo and is never reconstructed from this public target.
type Undo struct {
	EntryID    string                `json:"entryId"`
	Kind       string                `json:"kind"`
	Repository string                `json:"repository"`
	Position   string                `json:"position"`
	Past       int                   `json:"pastCount"`
	Future     int                   `json:"futureCount"`
	PayloadKey string                `json:"payloadKey"`
	StateKey   string                `json:"stateKey"`
	Origin     *UndoReceiptReference `json:"origin,omitempty"`
}

func (v Undo) clone() Undo {
	v.Origin = CloneUndoReference(v.Origin)
	return v
}

type VersionFiles struct {
	Common        string `json:"repository"`
	Worktree      string `json:"worktree"`
	Source        string `json:"sourceId"`
	RevisionDraft string `json:"revisionDraft"`
	Query         string `json:"query"`
	Kind          string `json:"kind"`
	Selected      string `json:"selectedPath"`
	Revision      string `json:"revision"`
	Snapshot      string `json:"snapshot"`
	Open          bool   `json:"open"`
	Loaded        bool   `json:"loaded"`
	Restoring     bool   `json:"restoring"`
	Count         int    `json:"pathCount"`
	Matched       int    `json:"matchedCount"`
	Row           int    `json:"row"`
	Epoch         uint64 `json:"epoch"`
	ReadEpoch     uint64 `json:"readEpoch"`
}
