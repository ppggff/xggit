package app

// Cross-feature coordination. Own window and session lifetimes and connect their preferences,
// Git tasks and page reads.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"xggit/assets"
	"xggit/internal/activityui"
	"xggit/internal/avatar"
	"xggit/internal/blameui"
	"xggit/internal/bookmark"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaborationui"
	"xggit/internal/colors"
	"xggit/internal/commandui"
	"xggit/internal/connectionui"
	"xggit/internal/desktopheap"
	"xggit/internal/detailui"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/avatars"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/body"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/export"
	"xggit/internal/feature/external"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/keyboard"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/restart"
	"xggit/internal/feature/search"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/filebodyui"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/filetreeui"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyui"
	"xggit/internal/keyboardui"
	"xggit/internal/logui"
	"xggit/internal/markdownui"
	"xggit/internal/navigationui"
	"xggit/internal/operation"
	"xggit/internal/operationsui"
	"xggit/internal/pagekind"
	"xggit/internal/pageui"
	"xggit/internal/preferencefile"
	"xggit/internal/preferences"
	"xggit/internal/previewexec"
	"xggit/internal/previewrender"
	"xggit/internal/searchui"
	"xggit/internal/sessionstate"
	"xggit/internal/settingsui"
	"xggit/internal/shellui"
	"xggit/internal/themeui"
	"xggit/internal/updatesui"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type prefs = preferencefile.File[search.Record, savedSession, browse.Visit, navRecents]

type App struct {
	historyWake                                      *historyScanWake
	avatars                                          *avatar.Loader
	branchBudget                                     *historyread.BranchBudget
	comparisonHistoryRead                            comparisonRead
	tabLayouts                                       map[pagekind.Kind]tabLayout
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
	searchMount                                      readingMount
	blameUI                                          *blameui.Runtime
	blameMount                                       readingMount
	fileBodyUI                                       *filebodyui.Runtime
	fileBodyMount                                    readingMount
	fileTreeUI                                       *filetreeui.Runtime
	fileTreeMount                                    readingMount
	historyProofs                                    history.Acknowledgements
	navigationFilePickerScene                        string
	navigationSidebarRows                            sidebar.FrameRows
	navigationUI                                     *navigationui.Runtime
	historyUI                                        *historyui.Runtime
	historyRows                                      historyRowsCache
	fileTreeRows                                     files.RowProjection
	historyMount                                     readingMount
	navigationSidebarScene, navigationNavigatorScene string
	commandUI                                        *commandui.Runtime
	operationsUI                                     *operationsui.Runtime
	updatesUI                                        *updatesui.Runtime
	about                                            aboutState
	openExternal                                     func(string) error
	logsUI                                           *logui.Runtime
	connectionUI                                     *connectionui.Runtime
	browseUI                                         *connectionui.Runtime
	automation                                       automationRuntime
	activity                                         activity.Engine
	activityUI                                       *activityui.Runtime
	shellUI                                          *shellui.Runtime
	keyboardUI                                       *keyboardui.Runtime
	versions                                         versions.Engine
	exportSave                                       func(mygo.SaveDialogOptions) (string, error)   // Optional isolated save-panel seam.
	themeOpen                                        func(mygo.OpenDialogOptions) ([]string, error) // Optional isolated open-panel seam.
	fileCache                                        filecontent.Cache
	bindingFactory                                   *gitread.BindingFactory
	taskBinding                                      *gitread.Binding
	taskSourceID                                     string
	catalog                                          catalog.Engine
	sourceReadings                                   catalog.Readings[savedSession]
	keyboard                                         keyboard.State
	sshTransport                                     *gitread.SSHTransport
	connections                                      connections.Engine
	taskExecutor                                     *gitread.Executor
	uiPost                                           func(func()) // Optional UI-thread queue for isolated command integration tests.
	commands                                         uiCommandRuntime
	commandPanel                                     uiCommandPanel
	commandBook                                      definitionRuntime
	commandLibrary                                   commandLibraryPanel
	sequences                                        sequenceRuntime
	updates                                          updates.Engine
	restarts                                         restart.Controller
	noteManager                                      discussion.Management
	management                                       panels.Management
	settingsUI                                       *settingsui.Runtime
	settingsReadingScene                             string
	messagePanel                                     detail.Panel
	clipboardGeneration                              uint64
	pageUI                                           *pageui.Runtime
	tagMount                                         readingMount
	detailUI                                         *detailui.Runtime
	detailMount                                      readingMount
	resume                                           *workspaceRuntime
	actions                                          *operation.Store
	operations                                       operations.Engine
	logs                                             logs.Engine
	clipboard                                        clipboardService
	openQueue                                        []string
	startup                                          startupState

	heap             desktopheap.Policy
	externalWindow   external.Window
	externalWatch    externalWatch
	win              *mygo.Window
	sessions         workspacenav.Tabs[*session]
	readerFocus      readerFocusRequest
	openJob          cmdexec.Slot
	chooseJob        cmdexec.Slot
	browse           browse.Engine
	exports          export.Engine
	notices          panels.State
	renderer         *previewrender.Renderer
	previewResources map[*previewexec.Lifetime]struct{}
	prefs            prefs
	settings         settings.Engine

	navigator         navigatorState
	navPending        navPending
	error             string
	saveMu            sync.Mutex
	themes            theme.Engine
	themeUI           *themeui.Runtime
	themeReadingScene string
	systemDark        bool
	colors            colors.Palette // of the theme in use, made by refreshTheme
	closing           bool
}
type session struct {
	suspension      history.Suspension
	branchWindows   *historyread.BranchWindows
	mergeChanges    *gitread.MergeChanges
	external        external.Repository
	externalJob     cmdexec.Slot
	commandEpoch    uint64
	versionFilesJob cmdexec.Slot
	displayName     string
	undo            undoHistory
	undoRun         undoRuntime
	unavailable     unavailableSession

	locateJob               cmdexec.Slot
	recentJob               cmdexec.Slot
	workJob                 cmdexec.Slot
	navigation              navigation
	collaborationProjection *collaborationProjection
	moduleJob               cmdexec.Slot
	modules                 []gitread.File
	repo                    *gitread.Repo
	refs, stashes           []gitread.Ref
	worktrees               []gitread.Worktree
	pages                   workspacenav.Tabs[*page]
	references              sidebar.ReferenceCache
	workPages               map[string]*page
	temporary               string
}
type sideRow = sidebar.Row
type page struct {
	pageState
	compare  compare.State
	compared *savedPage // what the page showed before a commit of its comparison
	historyPageState
	avatars   avatars.Authors
	avatarJob cmdexec.Slot

	collaborationRows       collaborationRowsCache
	collaborationList       collaborationListCache
	todoFindCache           todoFindCache
	collaborationIndexEpoch uint64
	workingCommentLocations workingCommentLocations
	collaborationIndex      collaborationIndex
	notes                   discussion.State
	locationJob             cmdexec.Slot
	refreshPending          bool
	relatedOrigin           string
	sourceJob               cmdexec.Slot
	queries                 history.Queries
	readingOptions          *pageReadingOptions
	sidebar                 sidebar.State
	referenceJob            cmdexec.Slot
	membership              sidebar.Membership
	sideReading             sidebar.Reading

	sidebarRows           sidebar.RowList
	sidebarRefOrder       sidebarRefOrder
	sidebarRowsProjection sidebar.Projection

	externalDirty bool
	observation   pageObservationCache

	fileBody body.State

	bodyDocumentVersion                uint64
	bodyViewport                       body.Viewport
	bodySource                         pageSource[filebodyui.Source]
	bodyRepoLifetime, bodyPageLifetime workspacenav.Lifetime
	bodySourceModel                    *filereading.Model
	filesSource                        pageSource[filetreeui.ReadingSource]
	detailDisplayOwner                 *page
	historySource                      pageSource[historyui.ReadingSource]
	primaryReady                       bool // Actual primary history data, including a valid empty result; runtime only.
	commandInstance                    uint64
	recordReadingVisit                 bool // explicit file/history/blame entry, runtime only

	info               detail.State
	infoReadingVersion uint64
	infoSource         pageSource[detailui.Source]
	inputsRestored     bool
	directoryRead      *directoryDerivedRead
	treeJob            cmdexec.Slot
	loadingSnapshot    bool
	primary            pages.Primary[primaryTarget] // runs on primaryJob
	detail             detailSlot                   // runs on detailJob

	primaryJob, detailJob, statsJob, fileJob cmdexec.Slot
	metadataJob                              cmdexec.Slot
	files                                    files.State

	tag        tag.State
	tagContent tag.Content
	tagSource  pageSource[pageui.Source]

	markdownInstance     uint64
	md                   *markdownui.Runtime
	previewResources     *previewexec.Lifetime
	previewResourceError string

	blame          blame.State
	blameSource    pageSource[blameui.Source]
	resultIdentity pages.ResultCache
	search         search.State
	searchPanel    search.Panel
	searchJob      cmdexec.Slot // reads the file around a match
	searchSource   pageSource[searchui.Source]
}

func newPage(r *gitread.Repo, title string, kind pagekind.Kind) *page {
	p := newPageShell(r, title, kind)
	p.installBodyState(body.New())
	p.installBlameState(blame.New())
	p.installSearchState(search.New())
	p.installTimeline(history.State{}.WithDraft(historyread.NewDraft()).WithRow(-1))
	if h := p.historyState(); h != nil {
		p.installTimeline(h.timeline.WithIncluded(map[string]bool{}).WithHidden(map[string]bool{}))
		p.installTimeline(h.timeline.WithFolds(map[string]bool{}).WithCanFold(map[string]bool{}))
	}
	if kind == pagekind.Todo {
		p.installDiscussionState(discussion.Todo())
	}
	if kind == pagekind.History {
		p.installTimeline(p.timeline.WithReferenceMode("all"))
	}
	return p
}
func defaults() prefs {
	return preferencefile.Defaults[search.Record, savedSession, browse.Visit, navRecents](settings.OpenerIDs())
}
func prefPath() string {
	return preferencefile.Path(buildinfo.FixedStateDirectory, buildinfo.StateDirectory)
}
func (a *App) load() {
	loaded, err := preferencefile.Read(prefPath(), defaults)
	a.prefs = loaded
	if err != nil {
		a.reportError("设置文件无法解析，使用默认值：" + err.Error())
	}
	name, valid := theme.RestoredName(a.prefs.Theme, a.prefs.CustomThemes)
	a.prefs.Theme = name
	if !valid {
		a.reportError(a.tr("主题不可用，已回退到默认主题"))
	}
}
func (a *App) save() {
	if err := a.persistPrefs(a.prefs); err != nil {
		a.reportError("保存设置失败：" + err.Error())
	}
}
func (a *App) preferenceData(stored prefs) ([]byte, error) {
	r := a.resume
	separate := r != nil && workspace.OwnsSessions(r.blocked, r.persisted, func() bool { return r.store != nil && r.store.Persisted() })
	return stored.Encode(separate)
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

func (a *App) task(j *cmdexec.Slot, work func(context.Context) (func(), error)) {
	a.taskNamed(j, "", "", work)
}
func (a *App) taskNamed(j *cmdexec.Slot, path, operation string, work func(context.Context) (func(), error)) {
	a.taskWithExecutor(j, path, operation, nil, work)
}
func (a *App) taskRepo(j *cmdexec.Slot, r *gitread.Repo, operation string, work func(context.Context) (func(), error)) {
	e, parent := a.commands.active, a.commands.activeTask
	a.runTask(e, parent, j, r.Location(), operation, a.repositoryTaskResources(e, j, r), cmdkernel.DiscardCanceledRead, work)
}
func (a *App) repositoryTaskResources(e *cmdexec.Execution, j *cmdexec.Slot, r *gitread.Repo) taskResources {
	executor := a.executionForLocation(r.Location())
	_, catalogConfigured := a.catalogExecutor(r.Location())
	if !catalogConfigured && r.Endpoint.Host != "" && (a.taskExecutor == nil || a.taskExecutor.SSH.ID() != r.Endpoint.ID()) {
		if _, ok := a.prefs.SSHProfiles[r.Endpoint.ID()]; !ok {
			executor.SSH = r.Endpoint
		}
	}
	return a.gitTaskResources(e, j, r.Location(), &executor)
}
func (a *App) taskWithExecutor(j *cmdexec.Slot, path, operation string, explicit *gitread.Executor, work func(context.Context) (func(), error)) {
	a.taskWithOptions(j, path, operation, explicit, cmdkernel.DiscardCanceledRead, work)
}

type taskResources struct {
	executor gitread.Executor
	binding  *gitread.Binding
	sourceID string
	err      error
}

func (a *App) gitTaskResources(e *cmdexec.Execution, j *cmdexec.Slot, path string, explicit *gitread.Executor) taskResources {
	r := taskResources{executor: a.executionForLocation(path)}
	if ref, ok := a.catalogLookup(path); ok {
		r.sourceID = ref.SourceID
	} else if path == "" {
		r.sourceID = a.taskSourceID
	}
	var choices cmdexec.TaskBindings
	var reading *readLifecycleIntent
	if e != nil {
		if v := undoOf(e); v != nil {
			choices.Replay, choices.ReplaySource = v.binding, v.guard.Owner.SourceID
		}
		if selectionOf(e) != nil && e.Kernel != nil {
			choices.Selection, choices.SelectionSource = e.Kernel.Binding, e.Kernel.Guard.Owner.SourceID
		}
		if j != &a.chooseJob {
			reading = lifecycleOf(e)
			if reading != nil {
				choices.Reading = reading.binding
			}
		}
	}
	r.executor, r.binding, r.sourceID, r.err = choices.Resolve(r.executor, explicit, r.sourceID, a.bindingForTask)
	if r.err == nil && reading != nil {
		reading.binding = r.binding
	}
	return r
}

func (a *App) taskWithOptions(j *cmdexec.Slot, path, operation string, explicit *gitread.Executor, policy cmdkernel.TaskCancellationPolicy, work func(context.Context) (func(), error)) {
	execution, parent := a.commands.active, a.commands.activeTask
	a.runTask(execution, parent, j, path, operation, a.gitTaskResources(execution, j, path, explicit), policy, work)
}

// File dialogs, local IO and waiting for existing reads require no Git source or SSH
// binding. Scheduling, task registration, cancellation and publication still
// use the same runTask/completeTask lifecycle as repository reads.
func (a *App) localTask(j *cmdexec.Slot, operation string, work func(context.Context) (func(), error)) {
	a.runTask(a.commands.active, a.commands.activeTask, j, "", operation, taskResources{}, cmdkernel.DiscardCanceledRead, work)
}

func (a *App) runTask(execution *cmdexec.Execution, parentTask *cmdexec.Task, j *cmdexec.Slot, path, operation string, resources taskResources, policy cmdkernel.TaskCancellationPolicy, work func(context.Context) (func(), error)) {
	if message := cmdexec.TaskPolicyRejection(policy); message != "" {
		if execution != nil && execution.Kernel != nil {
			execution.Fail("missing_task_contract", message)
		} else {
			a.reportError(message)
		}
		return
	}
	if !a.taskOwnerAllowed(execution, parentTask) {
		return
	}
	if execution != nil && execution.Kernel != nil && execution.Kernel.EffectContract != nil && !execution.Kernel.EffectContract.AllowsTask(policy) {
		execution.Fail("missing_task_contract", "task policy is absent from registered command contract")
		return
	}
	id := j.Start(path, operation)
	parent := context.Background()
	if execution != nil {
		parent = execution.Kernel.Ctx
	}
	ctx, cancel := context.WithCancel(parent)
	j.BindRead(resources.executor, resources.binding, resources.sourceID, cancel)
	bindErr := resources.err
	if j.Binding != nil {
		ctx = gitread.WithBinding(ctx, j.Binding)
	}
	ctx = filecontent.WithSource(ctx, j.SourceID)
	if execution != nil && execution.Result.ActionID != "" {
		ctx = diagnostic.WithAction(ctx, execution.Result.ActionID)
	}
	finish := func(string, int) {}
	if operation != "" {
		ctx, finish = diagnostic.Default.Begin(ctx, path, "app", operation)
	}
	run, traceID := diagnostic.Identity(ctx)
	if !a.trackUICommandTask(execution, parentTask, j, operation, run, traceID, id) {
		finish("canceled", -1)
		j.Stop()
		return
	}
	read := func() func() {
		apply, err := cmdexec.RunRead(ctx, bindErr, policy, work, finish, cancel)
		return func() { a.completeTask(j, id, apply, err, policy) }
	}
	if execution != nil && execution.LocalReadCompletions != nil {
		delivery := read()
		execution.LocalReadCompletions = append(execution.LocalReadCompletions, delivery)
		return
	}
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	go func() { post(read()) }()
}

func (a *App) openingRepository(j *cmdexec.Slot) bool { return j == &a.openJob }

func Run(paths []string) error {
	if err := awaitRestartStartup(); err != nil {
		return err
	}
	crashes := openCrashReports(prefPath())
	a := &App{}
	a.commandRun()
	a.loadAbout(buildinfo.BundledReleaseNotes())
	a.openExternal = mygo.Shell.OpenExternal
	a.load()
	a.loadWorkspace()
	a.loadCatalog()
	a.loadCollaboration()
	defer a.collaboration.store.Close()
	a.loadCommandDefinitions()
	if a.commandBook.store != nil {
		defer a.commandBook.store.Close()
	}
	if a.catalog.Store() != nil {
		defer a.catalog.Store().Close()
	}
	a.initUpdates()
	a.initRestart()
	if a.updates.Manager() != nil {
		defer a.updates.Manager().Close()
	}
	if a.resume.store != nil {
		defer a.resume.store.Close()
	}
	if token := os.Getenv("XGGIT_RESUME_TOKEN"); token != "" && token == a.resume.resumeToken {
		paths = nil
		os.Unsetenv("XGGIT_RESUME_TOKEN")
	}
	a.startOperationStore(prefPath())
	defer a.closeOperationStore()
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
	mygo.App.SetLocale(preferences.Language(a.prefs.Language))
	mygo.App.SetName("xggit")
	mygo.App.SetVersion(buildinfo.Version)
	mygo.App.WhenReady(func() {
		// App.Run directs the report to a log that every build shares.
		_ = crashes.log.Arm()
		a.systemDark = mygo.Theme.IsDark()
		a.refreshTheme()
		a.queueWorkspaceStartup(paths)
		if runtime.GOOS == "darwin" && !bundledLayeredIcon() {
			if err := mygo.App.Dock.SetIcon(assets.IconPNG); err != nil {
				a.reportError("应用图标加载失败：" + err.Error())
			}
		}
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{a.aboutAppMenu(), {Label: a.tr("文件"), Submenu: []*mygo.MenuItem{{Label: a.tr("打开 SSH 仓库…"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("repo.ssh.dialog", "menu", cmdexec.Empty{}) })
		}}, {Label: a.tr("命令与状态"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("commands.open", "menu", cmdexec.Empty{}) })
		}}, {Label: a.tr("命令库"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("commands.library.open", "menu", cmdexec.Empty{}) })
		}}, {Label: a.tr("版本与更新"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("app.updates", "menu", cmdexec.Empty{}) })
		}}, {Label: a.tr("重启应用"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.win.Update(func() { a.invokeCommand("app.restart", "menu", cmdexec.Empty{}) })
		}}}}, {Role: mygo.RoleEditMenu}, a.interfaceViewMenu(), {Role: mygo.RoleWindowMenu}}))
		if !a.resume.blocked {
			mygo.App.SetWindowStateStore(sessionstate.Window[mygo.WindowState](workspace.Directory(prefPath())))
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: a.tr("xggit — 只读 Git 浏览器"), Width: 1380, Height: 920, StateKey: "main", TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 38, BackgroundColor: a.windowBackground(), Content: ui.View(a.view)})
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
		a.announceCrashReports(crashes)
		a.reconcileAutomation()
		a.updates.StartChecking(a.updatesHost())
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.collaboration.local.Count() > 0 {
				a.reportError("讨论草稿尚未保存，请重试保存或明确丢弃后再关闭")
				e.PreventDefault()
				a.win.Update(func() {})
				return
			}
			if a.updates.InstallRunning() {
				e.PreventDefault()
				a.setUpdateWindow(true, a.updates.State.Session())
				a.updates.Task().ReportError(a.tr("请等待安装结束，或先取消下载"))
				a.win.Update(func() {})
				return
			}
			if a.resume.blocked && !a.restarts.Pending() {
				return
			}
			if err := a.prepareApplicationClose(); err != nil {
				a.reportError(a.tr("关闭前保存失败：") + err.Error())
				e.PreventDefault()
				a.win.Update(func() {})
			}
		})
		a.win.OnClosed(func() {
			a.renderer.Close()
			a.closing = true
			a.stopHistoryWake()
			a.stopAvatars()
			a.resume.stopCheckpoint()
			a.stopAllPreviewResources()
			a.restarts.Shutdown()
			a.reconcileAutomation()
			a.cancelUICommands()
			a.closeFileCache()
			a.openJob.Stop()
			a.chooseJob.Stop()
			a.exports.Slot().Stop()
			a.stopComparisonHistory()
			a.logs.Stop()
			a.updates.Stop()
			a.connections.Stop()
			a.catalog.Slot().Stop()
			for _, s := range a.sessions.All() {
				s.stop()
				for _, p := range s.pages.All() {
					p.stopPrimaryRead()
					p.stopDetailRead()
					p.stopStatsRead()
					p.stopFileRead()
					p.stopTreeRead()
					p.stopSearchRead()
				}
			}
			a.closeExecutionBindings()
			if a.catalog.Store() != nil {
				a.catalog.Store().Close()
			}
			if a.commandBook.store != nil {
				a.commandBook.store.Close()
			}
			if a.resume.store != nil {
				a.resume.store.Close()
			}
			a.collaboration.store.Close()
			a.restarts.HandedOver()
			if a.updates.Manager() != nil {
				a.updates.Manager().Close()
			}
			mygo.App.Quit()
		})

		a.connections.VerifyStartup(a.connectionsHost())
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
func (a *App) choose(e *cmdexec.Execution) {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.reportError("选择仓库缺少原执行合同")
		if e != nil && e.Kernel != nil {
			e.Fail("missing_open_contract", a.error)
		}
		return
	}
	start, ok := browse.InitialFolder(a.browse.State.Open(), a.chooseJob.Busy, a.exports.Slot().Busy, a.closing, func() (string, bool) {
		if s := a.current(); s != nil {
			return s.repo.Path, s.repo.Endpoint.Host == ""
		}
		return "", false
	})
	if !ok {
		return
	}
	a.browse.Open(a.browseHost(), e, start)
}

func (a *App) openConfigured(e *cmdexec.Execution, path string, endpoint *gitread.SSHConfig) {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.reportError("打开仓库缺少原执行合同")
		if e != nil && e.Kernel != nil {
			e.Fail("missing_open_contract", a.error)
		}
		return
	}
	source := catalog.CaptureOpening(a.catalog.Store(), path, a.catalogLookup)
	dialogOpen := a.connections.State.Open() && endpoint != nil
	dialogSession := a.connections.State.Session()
	foreground := a.current()
	var foregroundPage *page
	if foreground != nil {
		foregroundPage = foreground.current()
	}
	if ref, ok := source.ClosedReading(a.startup.Pending(path)); ok {
		if saved, found := a.catalogReading(ref); found {
			a.upsertCatalogRestore(saved)
		}
	}
	reading := workspace.RequestedReading(a.startup, path, a.sessions.All(), func(s *session) (*gitread.Repo, unavailableSession) { return s.repo, s.unavailable })
	gone := func() bool { return a.sshWindowGone(dialogOpen, dialogSession) }
	installFailure := func(saved savedSession, err error) {
		// Preserve a newer foreground editor when discovery failed.
		unavailable := a.addUnavailable(saved, err, a.current() == nil)
		if a.current() == unavailable {
			a.openJob.ReportError("")
		} else {
			a.openJob.ReportError(err.Error())
		}
	}
	executor := a.executionForLocation(path)
	if endpoint != nil {
		executor.SSH = *endpoint
	}
	completion := a.beginSSHOpening(e, path, executor.SSH, dialogOpen, dialogSession)
	a.taskWithExecutor(&a.openJob, path, "open-repository", &executor, func(ctx context.Context) (func(), error) {
		expected, err := source.ExpectedIdentity()
		if err != nil {
			return nil, err
		}
		prepared, err := historyread.Discover(ctx, path, expected)
		if err != nil {
			return reading.Failure(err, dialogOpen, gone, installFailure)
		}
		r := prepared.Repo
		return func() {
			if gone() {
				return
			}
			if err := source.Check(a.catalog.Store(), a.catalogLookup); err != nil {
				a.openJob.SetOutcome("canceled", a.openJob.Completed, err.Error())
				return
			}
			previous := a.current()
			discovery := workspace.Discovery[*session]{Repo: r, Restoring: reading.Restoring, Foreground: foreground, Describe: func(s *session) (*gitread.Repo, bool) { return s.repo, s.unavailable.Present() }}
			request := lifecycleOf(e)
			samePage := foreground == nil || foreground.current() == foregroundPage
			activate, handoff := discovery.CommandFocus(request.id, previous, a.navigationFocus() == request.startFocus, samePage, func() bool {
				return a.foregroundPage(request.owner, request.origin) && a.navigationReadVisible(e)
			})
			if handoff && !a.allowCommentPublication(foreground, foregroundPage) {
				return
			}
			previous = a.current()
			mergedFocus := discovery.MergedFocus(activate, previous)
			if mergedFocus != nil && !a.allowCommentPublication(mergedFocus, mergedFocus.current()) {
				return
			}
			if completion != nil {
				completion.repository = r.Identity()
				completion.location = r.Location()
				completion.config = connections.Plain(r.Endpoint)
			}

			a.syncCatalog(r, path)
			if endpoint != nil && a.catalog.Store() != nil {
				if err := a.recordCatalogSSH(r); err != nil {
					a.openJob.SetOutcome("error", false, err.Error())
					if task := a.commands.activeTask; task != nil {
						task.Override = "error"
					}
					return
				}
			}
			previous = a.current()
			plan := discovery.ArrivalFor(activate, previous, a.sessions.All(), func(s *session) bool { return s.current() == s.pages.At(0) })
			if plan.Blocked {
				a.openJob.Invalidate("canceled")
				return
			}
			if s := plan.Existing; s != nil {
				// A checkout change has its own read transaction. Only publish its
				// activation here if the original request still controls the foreground.
				if plan.Activation != nil {
					before := a.lifecycleValue(s, s.current(), s.repo, "open")
					execution := a.commands.active
					if plan.SwitchWorktree {
						execution = e
					}
					after := a.lifecycleValue(s, s.current(), plan.Activation, "activated")
					if !plan.SwitchWorktree {
						after.References, after.Worktrees, after.Stashes = len(prepared.Refs), len(prepared.Worktrees), len(prepared.Stashes)
					}
					if !a.publishReadLifecycle(execution, "repository.activated", before, after, func() {
						if activate {
							a.selectRepository(s)
							lifecycleOf(e).startFocus = a.navigationFocus()
						}
						if !plan.SwitchWorktree {
							s.updateWorktreeRepository(r)
							s.refs, s.worktrees, s.stashes = prepared.Refs, prepared.Worktrees, prepared.Stashes
						}
					}) {
						return
					}
				}
				if plan.SwitchWorktree {
					a.switchWorktree(s, r.Path, activate)
				}
				a.bindCommandRepository(s)
				return
			}
			s := newRepositorySession(prepared)
			a.restoreSession(s, reading.Snapshots...)
			a.retireMergedSessionJobs(s, reading.Restoring)
			before := a.lifecycleValue(nil, nil, nil, "closed")
			after := a.lifecycleValue(s, s.current(), r, "installed")
			if mergedFocus != nil {
				after = a.lifecycleValue(s, mergedFocus.current(), mergedFocus.repo, "installed")
			}
			if !a.publishReadLifecycle(a.commands.active, "repository.installed", before, after, func() {
				a.installSessionState(s, path, reading.Restoring, activate)
				if activate {
					// Carry this request’s foreground eligibility into its installed session.
					lifecycleOf(e).startFocus = a.navigationFocus()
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
			if reading.Remember {
				a.rememberRepo(r.Location())
			}
			a.loadModules(s)
			if mergedFocus == nil && !s.pages.At(0).restorePending() {
				a.history(s, s.pages.At(0), false)
			}
		}, nil
	})
	if completion != nil {
		completion.generation = a.openJob.Seq
	}
	if dialogOpen {
		a.noteSSHOpening()
	}
}
func (a *App) rememberRepo(path string) {
	if e := a.commands.active; e != nil && navigationOf(e) != nil {
		return
	}
	a.installRecentRepo(path)
}
func (a *App) installRecentRepo(path string) {
	a.touchCatalog(path)
	a.prefs.RecentRepos = catalog.RecentRepositories(a.prefs.RecentRepos, path)
	a.save()
}
func (a *App) recent(s *session, b bookmark.Bookmark) {
	if e := a.commands.active; e != nil && navigationOf(e) != nil {
		return
	}
	a.installRecent(s, b)
}
func (a *App) installRecent(s *session, b bookmark.Bookmark) {
	key := s.repo.Identity()
	a.prefs.Recent[key] = bookmark.Visit(a.prefs.Recent[key], b)
	a.save()
}

func (s *session) tips(p *page) []string {
	if p == nil {
		return nil
	}
	return p.timeline.ReferenceTips(p.repo, s.refs, s.worktrees)
}

func (a *App) switchWorktree(s *session, path string, activation ...bool) {
	foreground, focus := a.current(), s.current()
	lifetime := a.navigationFocus()
	identity := s.repo.Identity()
	var selection uint64
	match := 0
	if focus != nil {
		selection, match = focus.timeline.Selected().Revision(), focus.search.Row()
	}
	start := workspace.SwitchFocus(activation, selection, match)
	if path == s.repo.Path {
		s.stopWorktreeRead()
		return
	}
	s.stopLocateRead()
	s.reportLocateReadError("")
	a.taskNamed(s.worktreeReadSlot(), s.repo.At(path), "switch-worktree", func(ctx context.Context) (func(), error) {
		r, err := historyread.OpenWorktree(ctx, path, identity)
		if err != nil {
			return nil, err
		}
		return func() {
			arrival := start.Arrival(lifetime == a.navigationFocus(), foreground == s, a.current() == s, s.current() == focus, s.pages.Len() > 0 && s.current() == s.pages.At(0), func() (uint64, int) {
				if focus == nil {
					return 0, 0
				}
				return focus.timeline.Selected().Revision(), focus.search.Row()
			})
			if arrival.Blocked {
				s.invalidateWorktreeRead("canceled")
				return
			}
			p := a.worktreeMain(s, r)
			if arrival.Handoff && !a.allowCommentPublication(s, s.current()) {
				return
			}
			before := a.lifecycleValue(s, s.current(), s.repo, "open")
			after := a.lifecycleValue(s, p, r, "worktree-applied")
			if !a.publishReadLifecycle(a.commands.active, "repository.worktree.applied", before, after, func() {
				s.installWorktreeMain(r, p, arrival.Activate)
				if arrival.Activate {
					lifecycleOf(a.commands.active).startFocus = a.navigationFocus()
				}
			}) {
				return
			}
			a.syncCatalog(r, r.At(path))
			a.bindCommandRepository(s)
			a.navigatorArrived(s, "worktree", path)
			a.loadModules(s)
			restore, load := arrival.Reads(p.restorePending(), p.timeline.Len() == 0)
			if restore {
				a.restoreCommandPage(a.commands.active, a.commands.activeTask, s, p)
			} else if load {
				a.history(s, p, false)
			}
		}, nil
	})
}
func (a *App) addPage(s *session, p *page) bool {
	activate := true
	var origin *page
	if e := a.commands.active; e != nil && lifecycleOf(e) != nil {
		v := lifecycleOf(e)
		var err error
		activate, err = pages.AdmitNewPage(v.owner == s, v.originGuard, func() cmdkernel.Guard { return a.liveOpenPageGuard(s, v.origin) }, func() bool { return a.canActivateDestination(v) })
		if err != nil {
			e.Fail("invalid_target", a.tr(err.Error()))
			return false
		}
		origin = v.origin
	}
	plan, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: p, create: true, activate: activate})
	if err != nil {
		if e := a.commands.active; e != nil && e.Kernel != nil && e.Kernel.Result.Error == nil {
			e.Fail("invalid_target", err.Error())
		}
		return false
	}
	if activate {
		cancelResultOpen(s)
		s.stopWorktreeRead()
		s.stopLocateRead()
	}
	before := a.lifecycleValue(s, s.current(), s.repo, "open")
	after := a.lifecycleValue(s, p, p.repo, "created")
	return a.publishReadLifecycle(a.commands.active, "page.created", before, after, plan.install)
}
func (a *App) working(s *session, source *page) {
	choice, err := pages.OpenWorking(source.repo, source, func() bool { return a.canActivateDestination(lifecycleOf(a.commands.active)) }, s.pages.All(), func(p *page) (pagekind.Kind, *gitread.Repo) { return p.Kind(), p.repo })
	if err != nil {
		a.reportError(a.tr(err.Error()))
		return
	}
	if choice.Existing != nil {
		a.activateLifecyclePage(s, choice.Existing)
		return
	}
	p := newPage(source.repo, choice.Title, pagekind.Working)
	p.installPageState(p.WithWorkingScope(choice.Scope))
	if a.addPage(s, p) {
		a.readCommandDetail(a.commands.active, p)
	}
}
func (a *App) loadFile(p *page, f gitread.File) { a.loadFileLimit(p, f, gitread.MaxBlob) }
func (a *App) loadFileLimit(p *page, f gitread.File, limit int) {
	a.readCommandFileBody(p, "file", f, limit)
}

// Clear the version identity together with its content; empty results must not
// retain an old comparison or file in the toolbar or saved page descriptor.
func (p *page) clearCommitDetails(message string) {
	p.stopDetailRead()
	p.stopStatsRead()
	p.stopFileRead()
	p.stopTreeRead()
	p.clearCommitDetailsState(message)
}
func (p *page) clearCommitDetailsState(message string) {
	stopPreviewResources(p)
	p.dropMarkdownView()
	p.forgetDisplayedDetail()
	p.installPendingDetail(p.detail.Retarget(false))
	p.installPageState(p.WithCommit(gitread.Commit{}).WithComparison(gitread.Comparison{}).WithPath("").WithFile(gitread.File{}))
	p.installFilesState(p.files.WithoutRead().WithoutDirectory().Emptied())
	p.clearBodyDocument()
	p.installDetailState(p.info.WithNotice(message))
}
