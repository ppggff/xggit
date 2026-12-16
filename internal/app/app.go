package app

import "xggit/internal/stdwidgets"

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"xggit/assets"
	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/buildinfo"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/commandui"
	"xggit/internal/detailui"
	"xggit/internal/diagnostic"
	"xggit/internal/durablefile"
	"xggit/internal/filebodyui"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/filetreeui"
	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/keyboardui"
	"xggit/internal/navigationui"
	"xggit/internal/operation"
	"xggit/internal/operationsui"
	"xggit/internal/pageui"
	"xggit/internal/searchread"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/shellui"
	"xggit/internal/titlebar"
	"xggit/internal/updatesui"
	"xggit/internal/workspacenav"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/connectionui"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/logui"
	"xggit/internal/markdownui"
	"xggit/internal/previewexec"
	"xggit/internal/previewrender"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"
	"xggit/internal/themeui"
	"xggit/internal/viewstate"
)

type job struct {
	// onResult is consumed on the UI thread at completion or cancellation.
	onResult  func(error)
	sourceID  string
	operation string
	location  string
	binding   *gitread.Binding
	executor  gitread.Executor
	command   *uiCommandTask
	completed bool
	result    string
	seq       uint64
	started   time.Time
	cancel    context.CancelFunc
	busy      bool
	err       string
}

func (j *job) stop() {
	if done := j.onResult; done != nil {
		j.onResult = nil
		done(context.Canceled)
	}
	if j.busy {
		j.result = "canceled"
	}
	if j.command != nil {
		j.command.finish("canceled")
		j.command = nil
	}
	j.seq++
	if j.cancel != nil {
		j.cancel()
	}
	j.busy = false
}

type Bookmark struct{ Kind, Target, Label, Path string }
type prefs struct {
	AutomationEnabled        bool `json:"localCLIEnabled"`
	CLIFeedback              bool `json:"cliFeedback,omitempty"`
	CLIUsageRecording        bool `json:"cliUsageRecording,omitempty"`
	AutomationContentRead    bool
	ActivityMotionDisabled   bool
	ToolbarOrder             []string `json:",omitempty"`
	ToolbarSlots             int
	ToolbarUsage             map[string]toolbarUse
	SSHProfiles              map[string]gitread.SSHConfig
	GitExecutable            string
	OperationsDisabled       bool
	Diagnostics              *diagnostic.Config
	Searches                 map[string][]searchRecord
	OpenSessions             []savedSession
	ActiveRepo               string
	Font                     string
	CustomThemes             map[string]customTheme
	Theme                    string
	SidebarHidden            bool
	HoverModifier            string
	Language                 string
	FontSize                 float32
	TabSize                  int
	ShowWhitespace           bool
	DiffMarkerPosition       string
	ListHoverDisabled        []string `json:",omitempty"`
	DiffContext              string
	HashLength               int
	GraphLaneSpacing         int `json:",omitempty"`
	HistoryBatch             int
	AutoHistoryLimit         int
	Wrap                     bool
	SourceWrap               *bool `json:",omitempty"`
	BlameWrap                bool  `json:",omitempty"`
	SearchContextWrap        bool  `json:",omitempty"`
	MarkdownCodeWrap         bool  `json:",omitempty"`
	CommandOutputWrap        bool  `json:",omitempty"`
	Layout                   int
	Sidebar, History, Files  float32
	RecentRepos              []string
	RepositoryBrowserHistory []repositoryBrowserVisit `json:",omitempty"`
	NavigatorRecent          []navVisit
	Stars                    map[string][]Bookmark
	Recent                   map[string][]Bookmark

	AutoUpdateChecksDisabled     bool `json:",omitempty"`
	AutoUpdateCheckIntervalHours int  `json:",omitempty"`
	InterfaceZoom                int  `json:",omitempty"`

	Typefaces map[string]workspacesnapshot.AppTypeface `json:",omitempty"`
}
type App struct {
	historyWake                                      *historyScanWake
	branchBudget                                     *historyread.BranchBudget
	comparisonHistoryRead                            comparisonHistoryRun
	tabLayouts                                       map[string]tabLayout
	visibleMarkdown                                  *markdownui.Runtime
	diagramBudget                                    markdownui.DiagramBudget
	markdownRendered                                 bool
	collaboration                                    collaborationRuntime
	collaborationUI                                  collaborationui.InputRuntime
	collaborationMountSerial                         uint64
	todoFindSerial                                   uint64
	collaborationInputMount                          collaborationMount
	inlineCommentMounts                              map[string]collaborationMount
	collaborationInputRendered                       bool
	searchUI                                         *searchui.Runtime
	searchMounted                                    *page
	searchRendered                                   bool
	blameUI                                          *blameui.Runtime
	blameMounted                                     *page
	blameRendered                                    bool
	fileBodyUI                                       *filebodyui.Runtime
	fileBodyMounted                                  *page
	fileBodyRendered                                 bool
	fileTreeUI                                       *filetreeui.Runtime
	fileTreeMounted                                  *page
	fileTreeRendered                                 bool
	historyReportKey                                 string
	navigationFilePickerScene                        string
	navigationSidebarRows                            sidebarFrameRows
	navigationUI                                     *navigationui.Runtime
	historyUI                                        *historyui.Runtime
	historyRows                                      historyRowsCache
	fileTreeRows                                     fileTreeRowsProjection
	historyMounted                                   *page
	historyRendered                                  bool
	navigationSidebarScene, navigationNavigatorScene string
	commandUI                                        *commandui.Runtime
	operationsUI                                     *operationsui.Runtime
	updatesUI                                        *updatesui.Runtime
	about                                            aboutState
	openExternal                                     func(string) error
	logUI                                            *logui.Runtime
	connectionUI                                     *connectionui.Runtime
	repoBrowserUI                                    *connectionui.Runtime
	automation                                       automationRuntime
	activity                                         activityRuntime
	shellUI                                          *shellui.Runtime
	keyboardUI                                       *keyboardui.Runtime
	versionFiles                                     versionFileState
	exportSave                                       func(mygo.SaveDialogOptions) (string, error)   // Optional isolated save-panel seam.
	themeOpen                                        func(mygo.OpenDialogOptions) ([]string, error) // Optional isolated open-panel seam.
	fileCache                                        filePayloadCache
	bindingFactory                                   *gitread.BindingFactory
	taskBinding                                      *gitread.Binding
	taskSourceID                                     string
	catalog                                          catalogRuntime
	keyboard                                         keyboardRuntime
	sshTransport                                     *gitread.SSHTransport
	sshDialogJob                                     uint64
	sshDialogSession                                 uint64
	sshProbeFromDialog                               bool
	sshProbe                                         job
	sshProbeInfo                                     *gitread.Capabilities
	sshProbeFor                                      gitread.SSHConfig
	ssh                                              sshOpenState
	git                                              gitExecutionState
	taskExecutor                                     *gitread.Executor
	uiPost                                           func(func()) // Optional UI-thread queue for isolated command integration tests.
	commands                                         uiCommandRuntime
	updates                                          updateState
	restarts                                         restartState
	settingsCategory                                 string
	settingsScroll                                   settingsview.Reading
	settingsNavigation                               settingsNavigation
	managementDraftSpace, managementClientID         string
	managementDraftSpaceSet                          bool
	managementRestore                                *managementDraftRestore
	managementSection, managementError               string
	settingsUI                                       *settingsui.Runtime
	settingsReadingScene                             string
	messageX, messageY                               float32
	clipboardGeneration                              uint64
	messageSession                                   uint64
	pageUI                                           *pageui.Runtime
	tagMounted                                       *page
	tagRendered                                      bool
	detailUI                                         *detailui.Runtime
	detailMounted                                    *page
	detailRendered                                   bool
	numberDrafts                                     map[string]*viewstate.NumberInput
	resume                                           *workspaceRuntime
	actions                                          *operation.Store
	actionView                                       operationView
	diagnostic                                       diagnosticState
	openQueue                                        []string
	restore                                          []savedSession
	pendingRestores                                  map[string]savedSession
	restoreActive                                    string
	startupNavigated                                 bool
	heap                                             desktopHeap
	externalMonitor                                  *externalMonitor
	externalOwner                                    *session
	observedDisplay                                  externalDisplay
	externalPath                                     string
	win                                              *mygo.Window
	sessions                                         workspacenav.Tabs[*session]
	readerFocus                                      readerFocusRequest
	openJob                                          job
	chooseJob                                        job
	repoBrowser                                      repositoryBrowser
	exportJob                                        job
	exportNotice                                     string
	notices                                          notificationRuntime
	renderer                                         *previewrender.Renderer
	previewResources                                 map[*previewexec.Lifetime]struct{}
	prefs                                            prefs
	settingsDraft                                    readingPrefs
	settings, palette                                bool
	settingsSession                                  uint64
	navigator                                        navigatorState
	navPending                                       *navCandidate
	messageOpen                                      bool
	messageCommit                                    gitread.Commit
	pathInput                                        string
	error                                            string
	saveMu                                           sync.Mutex
	themeEditor                                      themeEditorState
	themeImportEpoch                                 uint64
	themeInputSession                                uint64
	themeRoleInputSession                            uint64
	themeImportJob                                   uint64
	themeEditorScroll                                struct {
		X, Y    float32
		Version uint64
	}
	themeUI           *themeui.Runtime
	themeReadingScene string
	themeFocusHex     uint64
	themeNotice       string
	themeNoticeToken  string
	systemDark        bool
	themeBase         *ui.Theme
	theme             *ui.Theme
	closing           bool
}
type session struct {
	enrichmentPaused        bool
	branchWindows           *historyread.BranchWindows
	mergeChanges            *gitread.MergeChanges
	external                *externalRepository
	commandEpoch            uint64
	versionFilesJob         job
	displayName             string
	undo                    undoHistory
	unavailable             *savedSession
	unavailableError        string
	locateJob               job
	recentJob               job
	workJob                 job
	navigation              navigation
	collaborationProjection *collaborationProjection
	moduleJob               job
	modules                 []gitread.File
	repo                    *gitread.Repo
	refs, stashes           []gitread.Ref
	worktrees               []gitread.Worktree
	pages                   workspacenav.Tabs[*page]
	navigationReferences    navigationReferences
	workPages               map[string]*page
	temporary               string
}
type sideRow struct {
	Label, Target, Kind, Path string
	Group                     string
	Header                    bool
	Folder                    bool
	Depth                     int
}
type page struct {
	pageQueryState
	historyPageState

	collaborationRows       collaborationRowsCache
	collaborationList       collaborationListCache
	todoFindCache           todoFindCache
	collaborationIndexEpoch uint64
	workingCommentLocations workingCommentLocations
	collaborationIndex      collaborationIndex
	pageCollaborationState
	locationJob                          job
	refreshPending                       bool
	relatedOrigin                        string
	sourceJob                            job
	requestedQuery                       *QueryFailure
	readingOptions                       *pageReadingOptions
	collapsed                            map[string]bool
	sideFilter, sideSort                 string
	groupSort                            map[string]sidebarOrder
	sideMode                             string
	referenceJob                         job
	referenceKey                         string
	scopeRefs                            map[string]bool
	sidePosition                         stdwidgets.ListPosition
	sideReadingVersion, sideRevealSerial uint64
	sideRevealIndex                      int
	sideCursor                           int
	sideCursorKey                        string
	sidebarRows                          []sideRow
	sidebarRefOrder                      *sidebarRefOrder
	sidebarRowsProjection                sidebarRowsProjection
	filterCollapsed                      map[string]bool

	singlePath                               string // Empty for an unrestricted comparison or tree.
	fileListPartial                          bool
	fileStatisticsError                      string // optional only-file tree metadata; runtime only
	externalDirty                            bool
	observation                              pageObservationCache
	bodyImageData                            string
	body                                     *filereading.Model
	bodyDocumentVersion                      uint64
	bodyReadingVersion                       uint64
	bodyDelivery                             filebodyview.Delivery
	bodySource                               filebodyui.Source
	bodyRepoLifetime, bodyPageLifetime       workspacenav.Lifetime
	bodySourceOwner                          *page
	bodySourceModel                          *filereading.Model
	bodySourceScene, bodySourceDocument      string
	filesSource                              filetreeui.ReadingSource
	filesSourceOwner                         *page
	filesSourceScene                         string
	filesPosition                            stdwidgets.ListPosition
	filesAnchor                              string
	filesPositionKnown                       bool
	otherFilesMode                           *otherFilesModeReading
	comparisonEndpoints                      [2]gitread.Commit
	detailDisplayOwner                       *page
	comparisonOnly                           bool
	comparisonInspection                     *comparisonInspection
	comparisonCompact                        bool
	comparisonMetadata                       bool
	comparisonHistoryOpen                    bool
	comparisonCommon                         bool
	comparisonFileHistory                    bool
	comparisonHistory                        *comparisonHistoryResult
	filesReadingVersion, filesRevealSerial   uint64
	historySource                            historyui.ReadingSource
	historySourceOwner                       *page
	historySourceScene                       string
	primaryReady                             bool // Actual primary history/blame data, including a valid empty result; runtime only.
	filesViewVersion                         uint64
	openDirs                                 directoryExpansion
	treeProjection                           uint64
	fileStatsProjection                      uint64
	commandInstance                          uint64
	selectionPending                         bool
	recordReadingVisit                       bool // explicit file/history/blame entry, runtime only
	failedQuery, retryHistory                *QueryFailure
	diffHeaders                              *diffHeaderMetadata
	imageX, imageY                           float32
	infoX, infoY                             float32
	infoReadingVersion                       uint64
	infoSource                               detailui.Source
	infoSourceOwner                          *page
	infoSourceScene, infoSourceDocument      string
	restoreSearch                            *savedPage
	inputsRestored                           bool
	id                                       string
	directory                                *directoryTree
	directoryCache                           map[string]*directoryTree
	directoryOrder                           []string
	directoryLoading                         string
	directoryRead                            *directoryDerivedRead
	directoryReadPaused                      bool // Runtime demand cancellation; never saved or replayed.
	directoryReadFull                        bool // A real directory named "*" is not a full-tree request.
	treeJob                                  job
	wholeTree                                bool
	expandAllPending                         bool
	detailSnapshot                           *page
	loadingSnapshot                          bool
	pendingDetailMode                        *int
	pendingFileSide                          *int
	notice                                   string
	detailFocus                              bool
	filesHidden, flatFiles                   bool
	fileSort                                 string
	filesFoldersFirst                        bool
	detailsHidden, treeCollapsed             bool
	filterTreeActive                         bool
	filterTreeOpen                           []string
	treeLabels                               map[string]string
	pathHints                                map[string]string
	workingCounts                            map[string]int
	restoreIdentity                          *savedPage
	restore, restoreDetail                   *savedPage
	restoreFile                              string
	restoreReading                           *savedPage
	stashParts                               []gitread.Comparison
	stashPart                                int
	onlyFile                                 bool
	sourcePath                               string
	fullContext                              bool
	diffContext                              string
	infoOpen                                 bool
	zoom                                     float32
	imageFit                                 bool
	repo                                     *gitread.Repo
	title, kind                              string
	historyJob, detailJob, statsJob, fileJob job
	metadataJob                              job
	commit                                   gitread.Commit
	comparison                               gitread.Comparison
	parent                                   int
	files                                    []gitread.File
	roots                                    []string
	children                                 map[string][]string
	fileMap                                  map[string]gitread.File
	fileFilter                               string
	file                                     gitread.File
	mode, preview, side                      int
	currentPath                              string
	scope                                    string

	raw                                     []byte
	module                                  *gitread.SubmoduleInfo
	tag                                     *gitread.TagInfo
	tagX, tagY                              float32
	tagReadingVersion                       uint64
	tagSource                               pageui.Source
	tagSourceOwner                          *page
	tagSourceScene, tagSourceDocument       string
	largeFile                               bool
	fileSize                                int64
	diffSize                                int64
	markdownInstance                        uint64
	md                                      *markdownui.Runtime
	previewResources                        *previewexec.Lifetime
	previewResourceError                    string
	toc                                     *markdownTOC
	diagramModes                            map[string]string
	sourceRev                               string
	message                                 string
	blameTokens                             [][]editor.Token
	blame                                   []gitread.BlameLine
	blameDocument                           blameview.Document
	blamePosition                           stdwidgets.ListPosition
	blameReadingVersion                     uint64
	blameDelivery                           blameview.Delivery
	blameSource                             blameui.Source
	blameSourceOwner                        *page
	blameSourceScene, blameSourceDocument   string
	blameRow                                int
	resultIdentity                          resultProjectionIdentity
	searchDocument                          searchview.Document
	searchPosition                          stdwidgets.ListPosition
	searchContextX, searchContextY          float32
	searchReadingVersion                    uint64
	searchDelivery                          searchview.Delivery
	searchSource                            searchui.Source
	searchSourceOwner                       *page
	searchSourceScene, searchSourceDocument string
	searchReading                           searchReading
	matches                                 []gitread.Match
	matchRow                                int
	matchSelected                           resultSelected
	searchSubset                            []searchread.Target
	searchAdvance                           bool
	recordSearch                            bool
	recordHistoryVisit                      bool // explicit new revision-page read; never persisted
	searchRecords                           searchRecordPanel
	artifactKind                            string
	artifactName                            string
	compareA, compareB                      string
	pendingComment                          *collaboration.Anchor
	pendingLine                             int
}

func newPage(r *gitread.Repo, title, kind string) *page {
	p := &page{
		id: operation.Token(), commandInstance: historyCommandIdentity.Add(1), repo: r, title: title, kind: kind,
		onlyFile: true, zoom: 1, blameRow: -1, matchRow: -1,
		pageQueryState: pageQueryState{queryKind: "提交"}, historyPageState: historyPageState{row: -1},
	}
	if h := p.historyState(); h != nil {
		h.included, h.hidden = map[string]bool{}, map[string]bool{}
		h.folds, h.canFold = map[string]bool{}, map[string]bool{}
	}
	if kind == "todo" {
		p.todo = &todoPageState{}
	}
	if kind == "history" {
		p.referenceMode = "all"
	}
	return p
}
func defaults() prefs {
	cfg := diagnostic.Defaults()
	return prefs{DiffMarkerPosition: diffMarkerFixed, ToolbarOrder: toolbarCommandIDs(), ToolbarSlots: 3, Diagnostics: &cfg, HoverModifier: "shift", Font: "monospace", FontSize: 13, TabSize: 4, HashLength: 9, GraphLaneSpacing: historyview.DefaultGraphLaneSpacing, HistoryBatch: 200, AutoHistoryLimit: 100000, Sidebar: 235, History: 290, Files: 270, Stars: map[string][]Bookmark{}, Recent: map[string][]Bookmark{}}
}
func prefPath() string {
	if d := buildinfo.FixedStateDirectory; d != "" {
		return filepath.Join(d, "settings.json")
	}
	if d := os.Getenv("XGGIT_STATE_DIR"); d != "" {
		return filepath.Join(d, "settings.json")
	}
	if d := buildinfo.StateDirectory; d != "" {
		return filepath.Join(d, "settings.json")
	}
	d, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(d, "xggit", "settings.json")
}
func (a *App) load() {
	a.prefs = defaults()
	// Missing order is migrated in memory; the next normal settings save persists it.
	a.prefs.ToolbarOrder = nil
	b, e := os.ReadFile(prefPath())
	if e == nil {
		if e = json.Unmarshal(b, &a.prefs); e != nil {
			a.prefs = defaults()
			a.error = "设置文件无法解析，使用默认值：" + e.Error()
		}
	}
	if a.prefs.Diagnostics == nil {
		cfg := diagnostic.Defaults()
		a.prefs.Diagnostics = &cfg
	} else {
		cfg := diagnostic.Normalize(*a.prefs.Diagnostics)
		a.prefs.Diagnostics = &cfg
	}
	if a.prefs.Stars == nil {
		a.prefs.Stars = map[string][]Bookmark{}
	}
	if a.prefs.Recent == nil {
		a.prefs.Recent = map[string][]Bookmark{}
	}
	if a.prefs.Theme == "dark" {
		a.prefs.Theme = ""
	}
	if a.prefs.Theme != "system" && !builtinTheme(a.prefs.Theme) {
		if _, ok := a.savedTheme(a.prefs.Theme); !ok {
			a.prefs.Theme = ""
			a.error = a.tr("主题不可用，已回退到默认主题")
		}
	}
	a.prefs.FontSize = max(9, min(30, a.prefs.FontSize))
	a.prefs.Typefaces = normalizeInterfaceFonts(a.prefs.Typefaces)
	a.prefs.TabSize = max(1, min(16, a.prefs.TabSize))
	a.prefs.ToolbarSlots = titlebar.SlotCount(a.prefs.ToolbarSlots)
	a.prefs.ToolbarUsage = titlebar.Normalize(toolbarCommandIDs(), a.prefs.ToolbarUsage)
	a.prefs.ToolbarOrder = titlebar.FixedOrder(toolbarCommandIDs(), a.prefs.ToolbarOrder, a.prefs.ToolbarUsage, a.prefs.ToolbarSlots)
	a.prefs.DiffMarkerPosition = normalizedDiffMarkerPosition(a.prefs.DiffMarkerPosition)
	a.prefs.HoverModifier = normalizeHoverModifier(a.prefs.HoverModifier)
	a.prefs.HashLength = hashLength(a.prefs.HashLength)
	a.prefs.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing)
	a.prefs.HistoryBatch = historyBatch(a.prefs.HistoryBatch)
	a.prefs.AutoHistoryLimit = autoHistoryLimit(a.prefs.AutoHistoryLimit)
	if a.prefs.Sidebar < 100 {
		a.prefs.Sidebar = 235
	}
	if a.prefs.History < 100 {
		a.prefs.History = 290
	}
	if a.prefs.Files < 100 {
		a.prefs.Files = 270
	}
}
func (a *App) save() {
	if err := a.persistPrefs(a.prefs); err != nil {
		a.error = "保存设置失败：" + err.Error()
	}
}
func (a *App) preferenceData(stored prefs) ([]byte, error) {
	if a.resume != nil && !a.resume.blocked && (a.resume.persisted || a.resume.store != nil && a.resume.store.Persisted()) {
		stored.OpenSessions = nil
		stored.ActiveRepo = ""
	}
	return json.MarshalIndent(stored, "", "  ")
}

func (a *App) persistPrefs(stored prefs) error {
	if a.resume != nil && a.resume.store != nil && a.resume.store.HasPairedSnapshot() {
		if err := a.checkpoint(true); err != nil {
			return fmt.Errorf("pending paired workspace snapshot: %w", err)
		}
	}
	data, err := a.preferenceData(stored)
	if err != nil {
		return err
	}
	return a.writePreferenceData(data)
}

func (a *App) writePreferenceData(b []byte) error {
	path := prefPath()
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if path == "" {
		return fmt.Errorf("设置文件路径不可用")
	}
	if err := durablefile.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	return durablefile.Write(path, path+".tmp", b)
}

func (a *App) task(j *job, work func(context.Context) (func(), error)) { a.taskNamed(j, "", "", work) }
func (a *App) taskNamed(j *job, path, operation string, work func(context.Context) (func(), error)) {
	a.taskWithExecutor(j, path, operation, nil, work)
}
func (a *App) taskRepo(j *job, r *gitread.Repo, operation string, work func(context.Context) (func(), error)) {
	e, parent := a.commands.active, a.commands.activeTask
	a.runTask(e, parent, j, r.Location(), operation, a.repositoryTaskResources(e, j, r), discardCanceledRead, work)
}
func (a *App) repositoryTaskResources(e *uiCommandExecution, j *job, r *gitread.Repo) taskResources {
	executor := a.executionForLocation(r.Location())
	_, catalogConfigured := a.catalogExecutor(r.Location())
	if !catalogConfigured && r.Endpoint.Host != "" && (a.taskExecutor == nil || a.taskExecutor.SSH.ID() != r.Endpoint.ID()) {
		if _, ok := a.prefs.SSHProfiles[r.Endpoint.ID()]; !ok {
			executor.SSH = r.Endpoint
		}
	}
	return a.gitTaskResources(e, j, r.Location(), &executor)
}
func (a *App) taskWithExecutor(j *job, path, operation string, explicit *gitread.Executor, work func(context.Context) (func(), error)) {
	a.taskWithOptions(j, path, operation, explicit, discardCanceledRead, work)
}

// Cancellation is a task contract, independent of command routing. Reads drop
// canceled results; a transaction must publish its actual verification/rollback
// outcome before the original task and execution settle.
type taskCancellationPolicy uint8

const (
	discardCanceledRead taskCancellationPolicy = iota + 1
	settleCanceledTransaction
)

type taskResources struct {
	executor gitread.Executor
	binding  *gitread.Binding
	sourceID string
	err      error
}

func (a *App) gitTaskResources(e *uiCommandExecution, j *job, path string, explicit *gitread.Executor) taskResources {
	r := taskResources{executor: a.executionForLocation(path)}
	if ref, ok := a.catalogLookup(path); ok {
		r.sourceID = ref.SourceID
	} else if path == "" {
		r.sourceID = a.taskSourceID
	}
	if explicit != nil {
		r.executor = *explicit
	}
	if e != nil && e.undo != nil && e.undo.binding != nil {
		r.binding, r.sourceID = e.undo.binding, e.undo.guard.Owner.SourceID
	} else if e != nil && e.selection != nil && e.kernel.binding != nil {
		r.binding, r.sourceID = e.kernel.binding, e.kernel.guard.Owner.SourceID
	} else if e != nil && e.lifecycle != nil && e.lifecycle.binding != nil && j != &a.chooseJob {
		// Catalog registration must not redirect an admitted continuation.
		r.binding = e.lifecycle.binding
	} else if e != nil && e.export != nil && e.export.binding != nil {
		r.binding = e.export.binding
	} else {
		r.binding, r.err = a.bindingForTask(r.executor)
	}
	if r.err == nil {
		r.executor = r.binding.Executor()
		if e != nil && e.lifecycle != nil && j != &a.chooseJob {
			e.lifecycle.binding = r.binding
		}
	}
	return r
}

func (a *App) taskWithOptions(j *job, path, operation string, explicit *gitread.Executor, policy taskCancellationPolicy, work func(context.Context) (func(), error)) {
	execution, parent := a.commands.active, a.commands.activeTask
	a.runTask(execution, parent, j, path, operation, a.gitTaskResources(execution, j, path, explicit), policy, work)
}

// File dialogs and local theme IO require no Git executable, source, or SSH
// binding. Scheduling, task registration, cancellation and publication still
// use the same runTask/completeTask lifecycle as repository reads.
func (a *App) fileTask(j *job, operation string, work func(context.Context) (func(), error)) {
	a.runTask(a.commands.active, a.commands.activeTask, j, "", operation, taskResources{}, discardCanceledRead, work)
}

func (a *App) runTask(execution *uiCommandExecution, parentTask *uiCommandTask, j *job, path, operation string, resources taskResources, policy taskCancellationPolicy, work func(context.Context) (func(), error)) {
	if policy != discardCanceledRead && policy != settleCanceledTransaction {
		if execution != nil && execution.kernel != nil {
			execution.fail("missing_task_contract", "missing task cancellation contract")
		} else {
			a.error = "missing task cancellation contract"
		}
		return
	}
	if !a.taskOwnerAllowed(execution, parentTask) {
		return
	}
	if execution != nil && execution.kernel != nil && execution.kernel.effectContract != nil && !execution.kernel.effectContract.allowsTask(policy) {
		execution.fail("missing_task_contract", "task policy is absent from registered command contract")
		return
	}
	j.stop()
	j.location, j.operation, j.err = path, operation, ""
	j.started = time.Now()
	j.busy, j.completed, j.result = true, false, "running"
	id := j.seq
	parent := context.Background()
	if execution != nil {
		parent = execution.kernel.ctx
	}
	ctx, cancel := context.WithCancel(parent)
	j.executor, j.binding, j.sourceID = resources.executor, resources.binding, resources.sourceID
	bindErr := resources.err
	if j.binding != nil {
		ctx = gitread.WithBinding(ctx, j.binding)
	}
	ctx = context.WithValue(ctx, payloadSourceKey{}, j.sourceID)
	j.cancel = cancel
	if execution != nil && execution.result.ActionID != "" {
		ctx = diagnostic.WithAction(ctx, execution.result.ActionID)
	}
	finish := func(string, int) {}
	if operation != "" {
		ctx, finish = diagnostic.Default.Begin(ctx, path, "app", operation)
	}
	run, traceID := diagnostic.Identity(ctx)
	if !a.trackUICommandTask(execution, parentTask, j, operation, run, traceID, id) {
		finish("canceled", -1)
		j.stop()
		return
	}
	read := func() func() {
		var apply func()
		err := bindErr
		if err == nil {
			apply, err = work(ctx)
		}
		traceErr := err
		if canceled := ctx.Err(); canceled != nil {
			// A settling transaction's returned outcome is authoritative. A
			// canceled work context cannot relabel an installed application.
			if policy == discardCanceledRead {
				traceErr = canceled
				if err == nil {
					apply = nil // A worker that ignored cancellation is not a failure cleanup.
				}
				err = canceled
			}
		}
		result, code := gitread.ClassifyDiagnosticError(traceErr)
		finish(result, code)
		cancel()
		return func() { a.completeTask(j, id, apply, err, policy) }
	}
	if execution != nil && execution.localReadCompletions != nil {
		delivery := read()
		execution.localReadCompletions = append(execution.localReadCompletions, delivery)
		return
	}
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	go func() { post(read()) }()
}

func (a *App) completeTask(j *job, id uint64, apply func(), err error, policy taskCancellationPolicy) {
	if policy != discardCanceledRead && policy != settleCanceledTransaction {
		apply = nil
		err = fmt.Errorf("missing task cancellation contract")
	}
	if a.closing || id != j.seq || !j.busy {
		return
	}
	if command := j.command; command != nil {
		if command.kernel.done || !command.execution.kernel.checkContext() {
			j.stop()
			return
		}
		if e := command.execution; !command.kernel.guard.matches(a.typedTaskGuard(e, j, j.seq)) {
			j.stop()
			return
		}
	}
	// Resume an independent locate only after restoring the original command
	// and repository binding, including on filter failure or a pending jump.
	defer a.reconcileHistoryScan()
	priorExecutor, priorBinding, priorSource := a.taskExecutor, a.taskBinding, a.taskSourceID
	// File/native dialog work has no repository execution authority. Its
	// continuation resolves the selected location before capturing a Binding.
	a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	if j.binding != nil {
		executor := j.executor
		a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, j.binding, j.sourceID
	}
	defer func() { a.taskExecutor, a.taskBinding, a.taskSourceID = priorExecutor, priorBinding, priorSource }()
	j.busy = false
	j.result, _ = gitread.ClassifyDiagnosticError(err)
	j.completed = err == nil
	command := j.command
	j.command = nil
	prior, priorTask := a.commands.active, a.commands.activeTask
	// Every accepted completion installs its own origin. An independent read
	// has no user execution, even when delivered inside an unrelated callback.
	a.commands.active, a.commands.activeTask = nil, nil
	if command != nil {
		a.commands.active, a.commands.activeTask = command.execution, command
	}
	defer func() {
		if command != nil {
			command.finish(appliedTaskResult(j, id, err))
		}
		a.commands.active, a.commands.activeTask = prior, priorTask
	}()
	if j == &a.openJob {
		defer a.nextOpen()
	}
	resultCallback := j.onResult
	j.onResult = nil
	if resultCallback != nil {
		resultCallback(err)
	}
	applyTaskResult(j, apply, err, policy)
	if command != nil && command.execution.lifecycle != nil && command.execution.lifecycle.catalogReload != nil {
		a.settleCatalogReloads(command.execution)
	}
	a.startPreviewResources()
}

// UI apply may fail to persist a successfully probed configuration.
// A chained replacement of the same job must not relabel its parent task.
func appliedTaskResult(j *job, id uint64, err error) string {
	if j.seq == id && j.result != "" && j.result != "running" {
		return j.result
	}
	result, _ := gitread.ClassifyDiagnosticError(err)
	return result
}

// Failure results may carry a UI cleanup, guarded by the same task generation
// as successes. Cancellation must never apply that cleanup to a newer view.
func applyTaskResult(j *job, apply func(), err error, policy taskCancellationPolicy) {
	if errors.Is(err, context.Canceled) && policy != settleCanceledTransaction {
		return
	}
	if err != nil {
		j.err = err.Error()
	}
	if apply != nil {
		apply()
	}
}
func Run(paths []string) error {
	if err := awaitRestartStartup(); err != nil {
		return err
	}
	a := &App{commands: uiCommandRuntime{run: operation.Token()}}
	a.about.notes = buildinfo.BundledReleaseNotes()
	a.openExternal = mygo.Shell.OpenExternal
	a.load()
	a.loadWorkspace()
	a.loadCatalog()
	a.loadCollaboration()
	defer a.collaboration.store.Close()
	a.loadCommandDefinitions()
	if a.commands.definitions.store != nil {
		defer a.commands.definitions.store.Close()
	}
	if a.catalog.store != nil {
		defer a.catalog.store.Close()
	}
	a.initUpdates()
	a.initRestart()
	if a.updates.manager != nil {
		defer a.updates.manager.Close()
	}
	if a.resume.store != nil {
		defer a.resume.store.Close()
	}
	if token := os.Getenv("XGGIT_RESUME_TOKEN"); token != "" && token == a.resume.resumeToken {
		paths = nil
		os.Unsetenv("XGGIT_RESUME_TOKEN")
	}
	if path := prefPath(); path != "" {
		a.actions = operation.Open(filepath.Join(filepath.Dir(path), "operations"))
	} else {
		a.actions = operation.New()
	}
	a.actions.SetEnabled(!a.prefs.OperationsDisabled)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		a.actions.Close(ctx)
	}()
	diagnostic.Default.Configure(*a.prefs.Diagnostics)
	if path := prefPath(); path != "" {
		diagnostic.Default.StartDisk(filepath.Join(filepath.Dir(path), "logs"))
	}
	_, started := diagnostic.Default.Begin(context.Background(), "", "app", "session-start")
	started("ok", 0)
	defer func() {
		_, ended := diagnostic.Default.Begin(context.Background(), "", "app", "session-end")
		ended("ok", 0)
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		diagnostic.Default.Close(ctx)
	}()
	a.refreshTheme()
	mygo.App.SetLanguages("zh-Hans", "en")
	mygo.App.SetLocale(language(a.prefs.Language))
	mygo.App.SetName("xggit")
	mygo.App.SetVersion(buildinfo.Version)
	mygo.App.WhenReady(func() {
		a.systemDark = mygo.Theme.IsDark()
		a.refreshTheme()
		a.queueWorkspaceStartup(paths)
		if runtime.GOOS == "darwin" && !bundledLayeredIcon() {
			if err := mygo.App.Dock.SetIcon(assets.IconPNG); err != nil {
				a.error = "应用图标加载失败：" + err.Error()
			}
		}
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{a.aboutAppMenu(), {Label: a.tr("文件"), Submenu: []*mygo.MenuItem{{Label: a.tr("打开 SSH 仓库…"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("repo.ssh.dialog", "menu", uiCommandArgs{}) })
		}}, {Label: a.tr("命令与状态"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("commands.open", "menu", uiCommandArgs{}) })
		}}, {Label: a.tr("命令库"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("commands.library.open", "menu", uiCommandArgs{}) })
		}}, {Label: a.tr("版本与更新"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("app.updates", "menu", uiCommandArgs{}) })
		}}, {Label: a.tr("重启应用"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("app.restart", "menu", uiCommandArgs{}) })
		}}}}, {Role: mygo.RoleEditMenu}, a.interfaceViewMenu(), {Role: mygo.RoleWindowMenu}}))
		if !a.resume.blocked {
			mygo.App.SetWindowStateStore(workspaceWindowStore{filepath.Join(workspacePath(), "window.json")})
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: a.tr("xggit — 只读 Git 浏览器"), Width: 1380, Height: 920, StateKey: "main", TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 38, BackgroundColor: themeHex(a.customThemeRegion(a.theme, "toolbar")), Content: ui.View(a.view)})
		a.startExternalMonitor()
		offAppearance := mygo.Theme.OnUpdated(func() {
			a.win.Update(func() {
				if a.closing {
					return
				}
				a.systemDark = mygo.Theme.IsDark()
				if a.prefs.Theme == "system" {
					a.refreshTheme()
				}
			})
		})
		a.win.OnClosed(offAppearance)
		a.renderer = previewrender.New(a.win)
		a.restorePanels() // Install application state before exposing automation or accepting input.
		a.reconcileAutomation()
		a.startAutomaticUpdateChecks()
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if len(a.collaboration.pending) > 0 {
				a.error = "讨论草稿尚未保存，请重试保存或明确丢弃后再关闭"
				e.PreventDefault()
				a.win.Update(func() {})
				return
			}
			if a.updates.installing && a.updates.job.busy {
				e.PreventDefault()
				a.updates.open = true
				a.updates.job.err = a.tr("请等待安装结束，或先取消下载")
				a.win.Update(func() {})
				return
			}
			if a.resume.blocked && !a.restartPending() {
				return
			}
			if err := a.prepareApplicationClose(); err != nil {
				a.error = a.tr("关闭前保存失败：") + err.Error()
				e.PreventDefault()
				a.win.Update(func() {})
			}
		})
		a.win.OnClosed(func() {
			a.renderer.Close()
			a.closing = true
			a.stopHistoryWake()
			a.resume.stopCheckpoint()
			a.stopAllPreviewResources()
			a.beginRestartShutdown()
			a.reconcileAutomation()
			a.cancelUICommands()
			a.fileCache.close()
			a.openJob.stop()
			a.chooseJob.stop()
			a.exportJob.stop()
			a.comparisonHistoryRead.job.stop()
			a.diagnostic.job.stop()
			a.diagnostic.liveJob.stop()
			a.updates.job.stop()
			a.updates.revealJob.stop()
			a.stopUpdateHealth()
			a.stopAutomaticUpdateChecks()
			a.git.job.stop()
			a.sshProbe.stop()
			a.catalog.job.stop()
			for _, s := range a.sessions.All() {
				s.stop()
				for _, p := range s.pages.All() {
					p.historyJob.stop()
					p.detailJob.stop()
					p.statsJob.stop()
					p.fileJob.stop()
					p.treeJob.stop()
					p.searchReading.job.stop()
				}
			}
			if a.bindingFactory != nil {
				a.bindingFactory.Close()
			} else {
				a.sshTransport.Close()
			}
			if a.catalog.store != nil {
				a.catalog.store.Close()
			}
			if a.commands.definitions.store != nil {
				a.commands.definitions.store.Close()
			}
			if a.resume.store != nil {
				a.resume.store.Close()
			}
			a.collaboration.store.Close()
			a.recordRestartWorkspaceRelease()
			if a.updates.manager != nil {
				a.updates.manager.Close()
			}
			mygo.App.Quit()
		})

		a.verifyStartupGit()
		a.nextOpen()

	})
	return mygo.App.Run()
}
func (a *App) current() *session {
	return a.sessions.Current()
}
func (s *session) current() *page {
	return s.pages.Current()
}
func (a *App) choose(e *uiCommandExecution) {
	if e == nil || e.kernel == nil || e.lifecycle == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.error = "选择仓库缺少原执行合同"
		if e != nil && e.kernel != nil {
			e.fail("missing_open_contract", a.error)
		}
		return
	}
	if a.repoBrowser.open || a.chooseJob.busy || a.exportJob.busy || a.closing {
		return
	}
	next := repositoryBrowser{open: true, session: a.repoBrowser.session + 1, source: "local"}
	start := ""
	if s := a.current(); s != nil && s.repo.Endpoint.Host == "" {
		start = filepath.Dir(s.repo.Path)
	}
	if err := a.publishRepositoryBrowser(e, "repository.browse.opened", next); err != nil {
		e.fail("repository_browser_publication", err.Error())
		return
	}
	a.loadRepositoryBrowser(e, start)
}

func (a *App) openConfigured(e *uiCommandExecution, path string, endpoint *gitread.SSHConfig) {
	if e == nil || e.kernel == nil || e.lifecycle == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.error = "打开仓库缺少原执行合同"
		if e != nil && e.kernel != nil {
			e.fail("missing_open_contract", a.error)
		}
		return
	}
	expectedIdentity := ""
	archived := false
	if ref, ok := a.catalogLookup(path); ok {
		c := a.catalog.store.Snapshot()
		expectedIdentity = c.Entries[ref.EntryID].Sources[ref.SourceID].CanonicalIdentity
		archived = c.Entries[ref.EntryID].Archived
	}
	dialogOpen := a.ssh.Open && endpoint != nil
	dialogSession := a.sshDialogSession
	foreground := a.current()
	var foregroundPage *page
	if foreground != nil {
		foregroundPage = foreground.current()
	}
	_, restoring := a.pendingRestores[path]
	// Startup recovery reconstructs the saved workspace, not a new visit. Keep
	// its recent-repository order and catalog timestamps unchanged; an explicit
	// reopen (including retrying an unavailable repository) still records a visit.
	automaticRestore := restoring
	if !restoring {
		if ref, ok := a.catalogLookup(path); ok {
			if saved, found := a.catalogReading(ref); found {
				a.upsertCatalogRestore(saved)
			}
		}
	}
	var saved *savedSession
	for _, snapshot := range a.restore {
		if snapshot.Path == path {
			copy := snapshot
			saved = &copy
			break
		}
	}
	for _, s := range a.sessions.All() {
		if s.unavailable != nil && s.repo.Location() == path {
			copy := *s.unavailable
			saved = &copy
			restoring = true
			break
		}
	}
	installFailure := func(err error) {
		// A failed discovery retains its unavailable snapshot without stealing
		// focus from an existing editor (including a newer foreground).
		unavailable := a.addUnavailable(*saved, err, a.current() == nil)
		if a.current() == unavailable {
			a.openJob.err = ""
		} else {
			a.openJob.err = err.Error()
		}
	}
	failure := func(err error) (func(), error) {
		if dialogOpen {
			return func() {
				if a.sshResultCanceled(dialogOpen, dialogSession) {
					return
				}
				if saved != nil {
					installFailure(err)
				}
			}, err
		}
		if saved == nil {
			return nil, err
		}
		return func() { installFailure(err) }, err
	}
	executor := a.executionForLocation(path)
	if endpoint != nil {
		executor.SSH = *endpoint
	}
	completion := a.prepareSSHOpenCompletion(e, path, executor.SSH, dialogOpen, dialogSession)
	a.taskWithExecutor(&a.openJob, path, "open-repository", &executor, func(ctx context.Context) (func(), error) {
		if archived {
			return nil, fmt.Errorf("请先恢复已归档条目")
		}
		prepared, err := historyread.Discover(ctx, path, expectedIdentity)
		if err != nil {
			return failure(err)
		}
		r, refs, ws, st := prepared.Repo, prepared.Refs, prepared.Worktrees, prepared.Stashes
		return func() {
			if a.sshResultCanceled(dialogOpen, dialogSession) {
				return
			}
			if ref, ok := a.catalogLookup(path); ok {
				entry := a.catalog.store.Snapshot().Entries[ref.EntryID]
				if entry.Archived || expectedIdentity != "" && entry.Sources[ref.SourceID].CanonicalIdentity != expectedIdentity {
					a.openJob.result, a.openJob.err = "canceled", "仓库来源已变化，请重新选择"
					return
				}
			}
			activate := a.navigationFocus() == e.lifecycle.startFocus && a.current() == foreground && (foreground == nil || foreground.current() == foregroundPage)
			refreshPlaceholder := e.lifecycle.id == "page.refresh"
			if refreshPlaceholder {
				// A page-addressed retry restores its placeholder even from another repo.
				activate = a.foregroundPage(e.lifecycle.owner, e.lifecycle.origin) && a.navigationReadVisible(e)
			}
			// Discovery may finish after more native input. A same-repository
			// metadata refresh keeps the editor; actual activation/replacement does not.
			keepsForeground := !restoring && foreground != nil && foreground.unavailable == nil && foreground.repo.Identity() == r.Identity() && foreground.repo.Path == r.Path
			if activate && !keepsForeground && !a.allowCommentPublication(foreground, foregroundPage) {
				return
			}
			previous := a.current()
			if restoring && !activate && previous != nil && previous.unavailable == nil && previous.repo.Identity() == r.Identity() && !a.allowCommentPublication(previous, previous.current()) {
				return
			}
			if completion != nil {
				completion.repository = r.Identity()
				completion.location = r.Location()
				completion.cfg = cleanSSHConnection(r.Endpoint)
			}

			a.syncCatalog(r, path)
			if endpoint != nil && a.catalog.store != nil {
				if err := a.recordCatalogSSH(r); err != nil {
					a.openJob.err = err.Error()
					a.openJob.completed = false
					a.openJob.result = "error"
					if task := a.commands.activeTask; task != nil {
						task.override = "error"
					}
					return
				}
			}
			for _, s := range a.sessions.All() {
				if !restoring && s.unavailable == nil && s.repo.Identity() == r.Identity() {
					before := a.lifecycleValue(s, s.current(), s.repo, "open")
					after := a.lifecycleValue(s, s.current(), r, "activated")
					after.References, after.Worktrees, after.Stashes = len(refs), len(ws), len(st)
					if s.repo.Path == r.Path {
						// Keep the source-open receipt and its recorded repository even for
						// background discovery. Only the original focus may project a visit.
						if !a.publishReadLifecycle(a.commands.active, "repository.activated", before, after, func() {
							if activate {
								a.selectRepository(s)
								e.lifecycle.startFocus = a.navigationFocus()
							}
							s.updateWorktreeRepository(r)
							s.refs, s.worktrees, s.stashes = refs, ws, st
						}) {
							return
						}
					} else {
						if !activate && s.current() == s.pages.At(0) && (foreground == s || a.current() == s) {
							a.openJob.result, a.openJob.completed = "canceled", false
							return
						}
						if activate {
							after = a.lifecycleValue(s, s.current(), s.repo, "activated")
							if !a.publishReadLifecycle(e, "repository.activated", before, after, func() {
								a.selectRepository(s)
								e.lifecycle.startFocus = a.navigationFocus()
							}) {
								return
							}
						}
						a.switchWorktree(s, r.Path, activate)
					}
					a.bindCommandRepository(s)
					return
				}
			}
			s := newRepositorySession(prepared)
			// An unavailable placeholder owns its retained session even when it
			// no longer appears in the startup/catalog restore collection.
			if saved != nil {
				a.restoreSession(s, *saved)
			} else {
				a.restoreSession(s)
			}
			a.retireMergedSessionJobs(s, restoring)
			before := a.lifecycleValue(nil, nil, nil, "closed")
			after := a.lifecycleValue(s, s.current(), r, "installed")
			var mergedFocus *session
			if restoring && !activate && previous != nil && previous.unavailable == nil && previous.repo.Identity() == r.Identity() {
				mergedFocus = previous
				after = a.lifecycleValue(s, previous.current(), previous.repo, "installed")
			}
			if !a.publishReadLifecycle(a.commands.active, "repository.installed", before, after, func() {
				a.installSessionState(s, path, restoring, activate)
				if activate {
					// Carry this request’s foreground eligibility into its installed session.
					e.lifecycle.startFocus = a.navigationFocus()
				}
				if mergedFocus != nil {
					preserveMergedReading(s, mergedFocus)
				}
			}) {
				return
			}
			a.forgetClosedCatalogReading(r.Location())
			a.syncCatalogNames()
			a.bindCommandRepository(s)
			if !automaticRestore {
				a.rememberRepo(r.Location())
			}
			a.loadModules(s)
			if mergedFocus == nil && s.pages.At(0).restore == nil {
				a.history(s, s.pages.At(0), false)
			}
		}, nil
	})
	if completion != nil {
		completion.generation = a.openJob.seq
	}
	if dialogOpen {
		a.sshDialogJob = a.openJob.seq
	}
}
func (a *App) rememberRepo(path string) {
	if e := a.commands.active; e != nil && e.navigation != nil {
		return
	}
	a.installRecentRepo(path)
}
func (a *App) installRecentRepo(path string) {
	a.touchCatalog(path)
	xs := []string{path}
	for _, p := range a.prefs.RecentRepos {
		if p != path && len(xs) < 20 {
			xs = append(xs, p)
		}
	}
	a.prefs.RecentRepos = xs
	a.save()
}
func (a *App) recent(s *session, b Bookmark) {
	if e := a.commands.active; e != nil && e.navigation != nil {
		return
	}
	a.installRecent(s, b)
}
func (a *App) installRecent(s *session, b Bookmark) {
	key := s.repo.Identity()
	xs := []Bookmark{b}
	for _, v := range a.prefs.Recent[key] {
		if (v.Kind != b.Kind || v.Target != b.Target || v.Path != b.Path) && len(xs) < 30 {
			xs = append(xs, v)
		}
	}
	a.prefs.Recent[key] = xs
	a.save()
}

func (s *session) tips(p *page) []string {
	if p == nil {
		return nil
	}
	return s.referenceTips(p.repo, p.referenceMode, p.included, p.hidden)
}

func (s *session) referenceTips(repo *gitread.Repo, mode string, included, hidden map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, r := range s.refs {
		if !r.IsCommit() || hidden[r.Name] || mode == "selected" && !included[r.Name] {
			continue
		}
		add(r.OID)
	}
	if mode != "selected" {
		for _, w := range s.worktrees {
			add(w.Head)
		}
		add(repo.Head)
	}
	return out
}
func (a *App) switchWorktree(s *session, path string, activation ...bool) {
	activate := len(activation) == 0 || activation[0]
	foreground, focus := a.current(), s.current()
	lifetime := a.navigationFocus()
	identity := s.repo.Identity()
	var selection uint64
	match := 0
	if focus != nil {
		selection, match = focus.selected.revision, focus.matchRow
	}
	if path == s.repo.Path {
		s.workJob.stop()
		return
	}
	s.locateJob.stop()
	s.locateJob.err = ""
	a.taskNamed(&s.workJob, s.repo.At(path), "switch-worktree", func(ctx context.Context) (func(), error) {
		r, e := gitread.Open(ctx, path)
		if e != nil {
			return nil, e
		}
		if r.Identity() != identity || r.Path != path {
			return nil, fmt.Errorf("工作树已不属于原仓库")
		}
		return func() {
			activate = activate && lifetime == a.navigationFocus() && foreground == s && a.current() == foreground && s.current() == focus && (focus == nil || focus.selected.revision == selection && focus.matchRow == match)
			if !activate && s.current() == s.pages.At(0) && (foreground == s || a.current() == s) {
				// Replacing a selected first slot is itself a focus change.
				s.workJob.result, s.workJob.completed = "canceled", false
				return
			}
			p := a.worktreeMain(s, r)
			if (activate || s.pages.Len() > 0 && s.current() == s.pages.At(0)) && !a.allowCommentPublication(s, s.current()) {
				return
			}
			before := a.lifecycleValue(s, s.current(), s.repo, "open")
			after := a.lifecycleValue(s, p, r, "worktree-applied")
			if !a.publishReadLifecycle(a.commands.active, "repository.worktree.applied", before, after, func() {
				s.installWorktreeMain(r, p, activate)
				if activate {
					a.commands.active.lifecycle.startFocus = a.navigationFocus()
				}
			}) {
				return
			}
			a.syncCatalog(r, r.At(path))
			a.bindCommandRepository(s)
			a.navigatorArrived(s, "worktree", path)
			a.loadModules(s)
			if p.restore != nil && activate {
				a.restoreCommandPage(a.commands.active, a.commands.activeTask, s, p)
			} else if len(p.commits) == 0 && p.restore == nil {
				a.history(s, p, false)
			}
		}, nil
	})
}
func (a *App) canActivateDestination(v *readLifecycleIntent) bool {
	s := v.owner
	return v.activate && a.current() == s && s.current() == v.focus && v.focus.selected.revision == v.focusSelection && v.focus.matchRow == v.focusMatchRow && s.locateJob.seq == v.focusLocate && s.workJob.seq == v.focusWork && s.recentJob.seq == v.focusRecent
}

func (a *App) addPage(s *session, p *page) bool {
	activate := true
	var origin *page
	if e := a.commands.active; e != nil && e.lifecycle != nil {
		v := e.lifecycle
		if v.owner != s || !v.originGuard.matches(a.liveOpenPageGuard(s, v.origin)) {
			e.fail("invalid_target", a.tr("目标仓库或页面已关闭，请重新选择"))
			return false
		}
		origin = v.origin
		activate = a.canActivateDestination(v)
	}
	plan, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: p, create: true, activate: activate})
	if err != nil {
		if e := a.commands.active; e != nil && e.kernel != nil && e.kernel.result.Error == nil {
			e.fail("invalid_target", err.Error())
		}
		return false
	}
	if activate {
		cancelResultOpen(s)
		s.workJob.stop()
		s.locateJob.stop()
	}
	before := a.lifecycleValue(s, s.current(), s.repo, "open")
	after := a.lifecycleValue(s, p, p.repo, "created")
	return a.publishReadLifecycle(a.commands.active, "page.created", before, after, plan.install)
}
func (a *App) working(s *session, source *page) {
	if err := source.repo.Require(gitread.CapWorkingTree); err != nil {
		a.error = a.tr(err.Error())
		return
	}

	if v := a.commands.active.lifecycle; a.canActivateDestination(v) {
		if source.kind == "working" {
			a.activateLifecyclePage(s, source)
			return
		}
		for _, existing := range s.pages.All() {
			if existing.kind == "working" && existing.repo.Location() == source.repo.Location() {
				a.activateLifecyclePage(s, existing)
				return
			}
		}
	}
	p := newPage(source.repo, "未提交 · "+filepath.Base(source.repo.Path), "working")
	p.scope = "unstaged"
	p.comparison.Scope = p.scope
	if !a.addPage(s, p) {
		return
	}
	a.readCommandDetail(a.commands.active, p)
}
func (p *page) buildTree() { p.rebuildFileTree(true) }
func (p *page) rebuildFileTree(revealMatches bool) {
	p.captureFilesComponentPose()
	p.filesReadingVersion++
	p.filesRevealSerial++
	p.treeProjection++
	p.beginTreeFilter()
	p.pathHints = nil
	if p.mode == 0 || p.flatFiles {
		p.pathHints = distinguishingPaths(p.files)
	}
	if p.mode == 1 && p.directory != nil && !p.wholeTree && !p.flatFiles {
		p.buildDirectoryTree()
		p.sortFileTree()
		if revealMatches {
			p.revealTreeFilter()
		}
		return
	}
	p.children = map[string][]string{}
	p.fileMap = map[string]gitread.File{}
	seen := map[string]bool{}
	p.roots = nil
	for _, f := range p.files {
		if p.fileFilter != "" && !strings.Contains(strings.ToLower(f.Path), strings.ToLower(p.fileFilter)) {
			continue
		}
		p.fileMap[f.Path] = f
		// Discover every visible parent before assigning row identities. Either
		// side of a file/directory transition can appear first in Git's order.
		for i := 0; i < len(f.Path); i++ {
			if f.Path[i] == '/' {
				p.children[f.Path[:i]] = []string{}
			}
		}
	}
	for _, f := range p.files {
		if _, visible := p.fileMap[f.Path]; !visible {
			continue
		}
		parent := ""
		for i := 0; i <= len(f.Path); i++ {
			if i < len(f.Path) && f.Path[i] != '/' {
				continue
			}
			key := f.Path[:i]
			if i == len(f.Path) {
				key = p.fileRowKey(key)
			}
			if !seen[key] {
				seen[key] = true
				if parent == "" {
					p.roots = append(p.roots, key)
				} else {
					p.children[parent] = append(p.children[parent], key)
				}
			}
			parent = key
		}
	}
	p.compactTree()
	p.sortFileTree()
	if revealMatches {
		p.revealTreeFilter()
	}
}

func (a *App) loadFile(p *page, f gitread.File) { a.loadFileLimit(p, f, gitread.MaxBlob) }
func (a *App) loadFileLimit(p *page, f gitread.File, limit int) {
	a.readCommandFileBody(p, "file", f, limit)
}

// Clear the version identity together with its content; empty results must not
// retain an old comparison or file in the toolbar or saved page descriptor.
func (p *page) clearCommitDetails(message string) {
	p.detailJob.stop()
	p.statsJob.stop()
	p.fileJob.stop()
	p.treeJob.stop()
	p.clearCommitDetailsState(message)
}
func (p *page) clearCommitDetailsState(message string) {
	stopPreviewResources(p)
	p.md, p.toc = nil, nil
	p.previewResourceError = ""
	p.pendingDetailMode = nil
	p.selectionPending = false
	p.detailSnapshot = nil
	p.commit = gitread.Commit{}
	p.comparison = gitread.Comparison{}
	p.currentPath = ""
	p.file = gitread.File{}
	p.directory = nil
	p.directoryLoading = ""
	p.files, p.roots = nil, nil
	p.children, p.fileMap = nil, nil
	p.body, p.raw = nil, nil
	p.bodyImageData = ""
	p.bodyDelivery = filebodyview.Delivery{}
	p.bodyDocumentVersion++
	p.module = nil
	p.largeFile = false
	p.fileSize = 0
	p.diffSize = 0
	p.message = message
}

func missingShallowParent(p *page) bool {
	return requestedDetailMode(p) == 0 && p.scope == "" && p.commit.Shallow && p.comparison.Old == ""
}
