package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"xggit/internal/durablefile"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
	"xggit/internal/sessionstate"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewstate"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const workspaceVersion = 2

type pageInputs struct {
	EditingTerm                                string                        `json:",omitempty"`
	Find                                       workspacesnapshot.AppListFind `json:",omitzero"`
	ComparisonFind                             workspacesnapshot.AppListFind `json:",omitzero"`
	Text, Kind, Path, Since, Until, FileFilter string
	Regexp, Follow                             bool
	Filters                                    []gitread.HistoryFilter
	FilterDraft                                gitread.HistoryFilter
	FiltersOpen                                bool
	ConditionsHidden                           bool `json:",omitempty"`
	CompareA, CompareB                         string
	SearchRecordsOpen                          bool
	SearchRecordsFilter                        string
}
type pageReading struct {
	SourceDigest                                         string             `json:",omitempty"`
	DiffDigest                                           string             `json:",omitempty"`
	DiffSplitPercent                                     float32            `json:",omitempty"`
	TagX, TagY                                           float32            `json:",omitempty"`
	MatchesAnchor                                        *searchread.Target `json:",omitempty"`
	MatchesColumnVersion                                 int                `json:",omitempty"`
	BlameColumnVersion                                   int                `json:",omitempty"`
	FilesColumnVersion                                   int                `json:",omitempty"`
	FilesAnchor                                          string             `json:",omitempty"`
	HistoryColumnVersion                                 int                `json:",omitempty"`
	ImageX, ImageY, InfoX, InfoY, ConditionX, ConditionY float32
	History, Files, Blame, Matches                       stdwidgets.ListPosition
	Columns                                              ui.TableLayout `json:",omitzero"`
	FilesColumns, BlameColumns, MatchesColumns           ui.TableLayout `json:",omitzero"`
	GraphX                                               float32
	HistoryCursor                                        string `json:",omitempty"`
	Code                                                 *stdreader.ReadingState
	Diff                                                 *stdreader.DiffReadingState
	MarkdownX, MarkdownY                                 float32
	TOCOpen                                              bool
	TOCFilter                                            string
	DiagramModes                                         map[string]string `json:",omitempty"`
	SearchX, SearchY                                     float32
	SearchSplit                                          float32 `json:",omitempty"`
	MatchSelected                                        []int
	MatchRow                                             int
	MatchTarget                                          *searchread.Target
	MatchSelectedTargets                                 []searchread.Target
	Zoom                                                 float32
	ImageFit                                             bool `json:",omitempty"`
}
type inputPosition struct {
	Anchor, Caret int
	Focused       bool
}
type savedPanels struct {
	CommandDefinitions                                                                                              savedDefinitionDrafts `json:",omitempty"`
	CommandSequences                                                                                                []UISequenceRun       `json:",omitempty"`
	CommandLibrary                                                                                                  savedCommandLibrary   `json:",omitempty"`
	Activity                                                                                                        bool
	VersionFiles                                                                                                    savedVersionFiles
	Catalog                                                                                                         catalogPanelState
	ThemeEditor                                                                                                     themeEditorState
	ThemeEditorX, ThemeEditorY                                                                                      float32
	SSH                                                                                                             sshOpenState
	Commands                                                                                                        savedCommandPanel
	Logs                                                                                                            savedLogView
	Updates                                                                                                         bool
	Numbers                                                                                                         map[string]*viewstate.NumberInput
	SettingsCategory                                                                                                string `json:",omitempty"`
	SettingsX, SettingsY, MessageX, MessageY, DiagnosticX, DiagnosticY                                              float32
	ActionsList                                                                                                     stdwidgets.ListPosition
	PathInput, NavigatorQuery, NavigatorCategory, NavigatorSelection                                                string
	Palette, Settings, Operations, Diagnostics, Message                                                             bool
	SettingsDraft                                                                                                   readingPrefs
	AutoLimitText                                                                                                   string
	ActionResult                                                                                                    string
	ActionFilter, ActionExpanded                                                                                    string
	ActionRepoOnly                                                                                                  bool
	DiagnosticFilter, DiagnosticSource, DiagnosticRepository, DiagnosticKind, DiagnosticOperation, DiagnosticAction string
	MessageCommit                                                                                                   gitread.Commit
}
type workspaceState struct {
	TabLayouts     map[pagekind.Kind]tabLayout `json:",omitzero"`
	Notifications  []notificationRecord        `json:",omitempty"`
	SourceReadings map[string]savedSession     `json:",omitempty"`
	Version        int
	Sessions       []savedSession
	ActiveRepo     string
	Panels         savedPanels
	Inputs         map[string]inputPosition
	Focus          string
	ResumeToken    string
}
type pendingVersionFilesRestore struct {
	saved savedVersionFiles
	epoch uint64
}

type workspaceRuntime struct {
	navigatorSession    *uint64
	versionFiles        *pendingVersionFilesRestore
	legacySchema        []byte
	persisted           bool
	store               *sessionstate.Store
	checkpointTimer     *time.Timer
	snapshotBytes       int
	inputs              map[string]inputPosition
	restoreInputs       map[string]inputPosition
	focus, restoreFocus string
	panels              *savedPanels
	resumeToken         string
	blocked             bool
}

func workspacePath() string { return filepath.Join(filepath.Dir(prefPath()), "workspace") }
func (a *App) loadWorkspace() {
	st, data, err := sessionstate.Open(workspacePath())
	a.resume = &workspaceRuntime{store: st, inputs: map[string]inputPosition{}}
	if err != nil {
		a.resume.blocked = true
		a.error = a.tr("会话状态无法保存：") + err.Error()
		return
	}
	settings, readErr := os.ReadFile(prefPath())
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		a.resume.blocked = true
		a.error = "配对快照设置无法读取：" + readErr.Error()
		return
	}
	if st.HasPairedSnapshot() {
		if err = durablefile.SyncDir(filepath.Dir(prefPath())); err != nil {
			a.resume.blocked = true
			a.error = "配对快照设置无法确认落盘：" + err.Error()
			return
		}
	}
	recovered, pending, recoveryErr := st.RecoverPairedSnapshot(data, settings)
	if recoveryErr != nil {
		a.resume.blocked = true
		a.error = "配对快照无法安装：" + recoveryErr.Error()
		return
	}
	data = recovered
	if len(data) == 0 {
		a.restoreTabLayouts(nil, a.prefs.ActiveRepo, a.prefs.OpenSessions, nil)
		return
	}
	var v workspaceState
	if err = v.UnmarshalJSON(data); err != nil || v.Version != workspaceVersion && v.Version != 1 {
		a.resume.blocked = true
		a.error = a.tr("会话状态版本不支持或文件损坏，原文件已保留")
		return
	}
	if pending {
		if saveErr := st.Save(data); saveErr != nil {
			a.error = "配对快照已恢复，保存仍失败：" + saveErr.Error()
		} else if clearErr := st.ClearPairedSnapshot(); clearErr != nil {
			a.error = "配对快照清理失败：" + clearErr.Error()
		}
	}
	if v.Version == 1 {
		a.resume.legacySchema = append([]byte(nil), data...)
	} else {
		// A validated v2 checkpoint is also a size hint for the first
		// streamed save after restart. Do not retain the original buffer.
		a.resume.snapshotBytes = len(data)
	}
	a.catalog.readings = v.SourceReadings
	a.notices.installHistory(v.Notifications)
	a.prefs.OpenSessions = v.Sessions
	a.prefs.ActiveRepo = v.ActiveRepo
	a.restoreTabLayouts(v.TabLayouts, v.ActiveRepo, v.Sessions, v.SourceReadings)
	a.resume.persisted = true
	a.resume.inputs = v.Inputs
	if a.resume.inputs == nil {
		a.resume.inputs = map[string]inputPosition{}
	}
	a.resume.restoreInputs = map[string]inputPosition{}
	for key, value := range a.resume.inputs {
		a.resume.restoreInputs[key] = value
	}
	a.resume.focus = v.Focus
	a.resume.restoreFocus = v.Focus
	a.resume.panels = &v.Panels
	a.resume.resumeToken = v.ResumeToken
}
func (a *App) workspaceSnapshot() ([]byte, error) {
	a.discardReplacedPickerRestore()
	a.captureCommandLayout()
	sessions, active := a.captureSessionState()
	n, d := a.navigator, a.diagnostic
	v := workspaceState{Version: workspaceVersion, Sessions: sessions, ActiveRepo: active, Inputs: a.resume.inputs, Focus: a.resume.focus, ResumeToken: a.resume.resumeToken, TabLayouts: a.tabLayouts}
	v.SourceReadings = a.catalog.readings
	v.omitLegacyPageLayouts()
	v.Notifications = a.notices.history
	v.Panels = savedPanels{Activity: a.activity.open, VersionFiles: a.snapshotVersionFiles(), ThemeEditor: a.themeEditor, ThemeEditorX: a.themeReadingValue().X, ThemeEditorY: a.themeReadingValue().Y, SSH: a.ssh, Commands: a.snapshotCommandPanel(), ActionResult: a.actionView.result, Logs: a.snapshotLogView(), Updates: a.updates.open, Numbers: cloneNumberDrafts(a.numberDrafts), SettingsCategory: a.settingsCategory, SettingsX: a.settingsReadingValue().X, SettingsY: a.settingsReadingValue().Y, MessageX: a.messageReadingValue().X, MessageY: a.messageReadingValue().Y, DiagnosticX: d.scroll.X, DiagnosticY: d.scroll.Y, ActionsList: a.operationsReadingValue().Position, PathInput: a.pathInput, NavigatorQuery: n.query, NavigatorCategory: n.category, NavigatorSelection: n.selectedID, Palette: a.palette, Settings: a.settings, Operations: a.actionView.open, Diagnostics: d.open, Message: a.messageOpen, SettingsDraft: a.settingsDraft, AutoLimitText: a.settingsDraft.autoLimitText, ActionFilter: a.actionView.filter, ActionExpanded: a.actionView.expanded, ActionRepoOnly: a.actionView.repoOnly, DiagnosticFilter: d.filter, DiagnosticSource: d.source, DiagnosticRepository: d.repository, DiagnosticKind: d.kind, DiagnosticOperation: d.operation, DiagnosticAction: d.actionID, MessageCommit: a.messageCommit}
	if a.resume.restoreFocus != "" {
		v.Focus = a.resume.restoreFocus
	}
	v.Panels.CommandLibrary = a.commands.library.snapshot()
	v.Panels.CommandDefinitions = a.commands.definitions.snapshotDrafts()
	v.Panels.CommandSequences = a.snapshotSequences()
	if a.resume.panels != nil {
		v.Panels = *a.resume.panels
	}
	if pending := a.resume.versionFiles; pending != nil && pending.epoch == a.versionFiles.epoch {
		v.Panels.VersionFiles = pending.saved
	}
	if a.resume.panels == nil {
		v.Panels.Catalog = a.catalogPanelSnapshot()
	}
	if a.restoreActive != "" {
		v.ActiveRepo = a.restoreActive
	}
	data, err := v.marshalSnapshot(a.resume.snapshotBytes)
	if err == nil {
		a.resume.snapshotBytes = len(data)
	}
	return data, err
}
func (a *App) checkpoint(sync bool) error {
	w := a.resume
	if w == nil {
		return nil
	}
	if w.blocked || w.store == nil {
		return fmt.Errorf("会话状态存储不可用，当前窗口已保留")
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		return err
	}
	if sync {
		if err := a.backupWorkspaceSchema(); err != nil {
			return err
		}
		err = w.store.Save(data)
		if err == nil {
			w.persisted = true
			err = w.store.ClearPairedSnapshot()
		}
		if err == nil && a.notices.workspaceError != "" {
			a.reportWorkspaceSaveResult(nil)
		}
		return err
	}
	if err := a.backupWorkspaceSchema(); err != nil {
		return err
	}
	notifyRecovery := a.notices.workspaceError != ""
	return w.store.SubmitOwned(data, func(err error) {
		if err == nil && !notifyRecovery {
			return
		}
		// Close waits for the store worker. Dispatch without waiting for the main thread.
		go mygo.RunOnMain(func() {
			if a.closing || a.resume != w {
				return
			}
			latest := w.store.Error()
			if err == nil && latest == nil || err != nil && latest != nil && latest.Error() == err.Error() {
				a.reportWorkspaceSaveResult(latest)
			}
		})
	})
}
func (a *App) queueWorkspaceStartup(paths []string) {
	a.startupNavigated = false
	a.openQueue = append([]string(nil), paths...)
	if len(paths) == 0 {
		a.restore = append([]savedSession(nil), a.prefs.OpenSessions...)
		a.restoreActive = a.prefs.ActiveRepo
		a.pendingRestores = map[string]savedSession{}
		for _, saved := range a.restore {
			a.openQueue = append(a.openQueue, saved.Path)
			a.pendingRestores[saved.Path] = saved
		}
	}
}

func (a *App) restorePanels() {
	w := a.resume
	if w == nil {
		return
	}
	defer a.restorePendingVersionFiles()
	defer a.restoreNavigatorContext()
	if w.panels == nil {
		return
	}
	v := *w.panels
	a.activity.open = v.Activity
	a.commands.library.restore(v.CommandLibrary)
	a.commands.definitions.restoreDrafts(v.CommandDefinitions)
	a.restoreSequences(v.CommandSequences)
	if old := a.resume.restoreFocus; strings.HasPrefix(old, "definition/") {
		parts := strings.Split(old, "/")
		if len(parts) >= 3 && a.commands.definitions.drafts[parts[1]] != nil {
			// Former per-field form positions cannot map into the generated JSON;
			// transfer focus, while the new editor restores its own ReadingState.
			a.resume.restoreFocus = definitionEditorKey(parts[1])
		}
	}
	a.updates.open = v.Updates
	a.updates.panelSession++
	w.panels = nil
	a.numberDrafts = nil
	a.settingsCategory = v.SettingsCategory
	a.settingsScroll.X, a.settingsScroll.Y = v.SettingsX, v.SettingsY
	if _, prior, ok := a.settingsUI.Reading(); ok {
		a.settingsScroll.Version = max(a.settingsScroll.Version, prior.Version)
	}
	a.settingsScroll.Version++
	a.messageX, a.messageY = v.MessageX, v.MessageY
	a.messageSession++
	a.diagnostic.scroll.X, a.diagnostic.scroll.Y = v.DiagnosticX, v.DiagnosticY
	a.actionView.position = v.ActionsList
	a.actionView.readingVersion++
	a.actionView.session++
	a.pathInput = v.PathInput
	a.navigator.inputSession++
	a.navigator.focusSerial++
	a.navigator.readingVersion++
	a.navigator.focus = false // snapshot installation never issues a focus request
	a.navigator.query = v.NavigatorQuery
	a.navigator.category = v.NavigatorCategory
	if a.navigator.category == "" {
		a.navigator.category = "全部"
	}
	a.navigator.selectedID = v.NavigatorSelection
	a.navigator.lastQuery, a.navigator.lastCategory = a.navigator.query, a.navigator.category
	a.navigator.revision++
	a.navigator.context = nil
	a.navigator.dirty = true
	a.palette = v.Palette
	if v.Palette {
		a.navigator.context = a.current()
		session := a.navigator.inputSession
		w.navigatorSession = &session
	}
	a.ssh = v.SSH
	a.installCatalogPanelSnapshot(v.Catalog)
	a.themeInputSession++
	a.themeEditor = v.ThemeEditor
	a.themeEditor.Draft = completeThemeColors(a.themeEditor.Draft)
	a.themeEditorScroll.X, a.themeEditorScroll.Y = v.ThemeEditorX, v.ThemeEditorY
	a.themeEditorScroll.Version++
	a.themeFocusHex = 0
	a.themeNotice = ""
	a.refreshTheme()
	a.settingsDraft = v.SettingsDraft
	if v.Settings || v.ThemeEditor.ReturnSettings {
		position := a.settingsDraft.DiffMarkerPosition
		if position == "" {
			position = a.prefs.DiffMarkerPosition
		}
		a.settingsDraft.DiffMarkerPosition = normalizedDiffMarkerPosition(position)
		if a.settingsDraft.ListHoverDisabled == nil {
			a.settingsDraft.ListHoverDisabled = append([]string{}, a.prefs.ListHoverDisabled...)
		}
		spacing := a.settingsDraft.GraphLaneSpacing
		if spacing == 0 {
			spacing = a.prefs.GraphLaneSpacing
		}
		a.settingsDraft.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(spacing)
		if a.settingsDraft.Typefaces == nil {
			a.settingsDraft.Typefaces = normalizeInterfaceFonts(a.prefs.Typefaces)
		} else {
			a.settingsDraft.Typefaces = normalizeInterfaceFonts(a.settingsDraft.Typefaces)
		}
	}
	a.settingsDraft.autoLimitText = v.AutoLimitText
	if v.Settings || v.Numbers != nil {
		a.numberDrafts = a.prepareSettingsNumbers(a.settingsDraft, v.Numbers, true)
	}
	a.settings = v.Settings
	a.actionView.result = v.ActionResult
	a.actionView.filter = v.ActionFilter
	a.actionView.expanded = v.ActionExpanded
	if _, ok := a.retainedOperation(a.actionView.expanded); !ok {
		a.actionView.expanded = ""
	}
	a.actionView.repoOnly = v.ActionRepoOnly
	a.actionView.open = v.Operations
	if v.Operations {
		a.refreshOperationEntries()
	}
	a.diagnostic.filter = v.DiagnosticFilter
	a.diagnostic.source = v.DiagnosticSource
	a.diagnostic.repository = v.DiagnosticRepository
	a.diagnostic.kind = v.DiagnosticKind
	a.diagnostic.operation = v.DiagnosticOperation
	a.diagnostic.actionID = v.DiagnosticAction
	a.releaseDiagnosticLifetime()
	a.diagnostic.job.Stop()
	a.diagnostic.liveJob.Stop()
	a.restoreLogView(v.Logs)
	a.diagnostic.open = v.Diagnostics
	if v.Diagnostics {
		a.startDiagnosticSceneRead()
	}
	a.messageCommit = v.MessageCommit
	a.messageOpen = v.Message
	w.versionFiles = &pendingVersionFilesRestore{saved: v.VersionFiles, epoch: a.versionFiles.epoch}
	a.restoreCommandPanel(v.Commands)
}

// Only the picker needs a restored repository owner. All application drafts
// are installed before input admission; this delayed installation cannot replace
// a picker that has accepted an intervening interaction (its existing epoch).
func (a *App) restorePendingVersionFiles() {
	a.discardReplacedPickerRestore()
	w := a.resume
	if w == nil || w.versionFiles == nil {
		return
	}
	pending := w.versionFiles
	if a.openJob.Busy || len(a.openQueue) > 0 {
		return
	}
	w.versionFiles = nil
	a.restoreVersionFiles(pending.saved)
}

func (a *App) restoreNavigatorContext() {
	w := a.resume
	if w == nil || w.navigatorSession == nil {
		return
	}
	if !a.palette || a.navigator.inputSession != *w.navigatorSession {
		w.navigatorSession = nil
		return
	}
	if a.openJob.Busy || len(a.openQueue) > 0 {
		return
	}
	w.navigatorSession = nil
	a.navigator.context = a.current()
	a.navigator.source, a.navigator.commits, a.navigator.results, a.navigator.sourceHead = nil, nil, nil, nil
	a.navigator.sourceIncludesCommits = false
	a.navigator.dirty = true
	a.navigator.revision++
}

func (a *App) discardReplacedPickerRestore() {
	w := a.resume
	if w == nil || w.versionFiles == nil || w.versionFiles.epoch == a.versionFiles.epoch {
		return
	}
	w.versionFiles = nil
	for _, key := range []string{"version-files/revision", "version-files/query"} {
		// Only unconsumed recovery poses belong to the discarded picker. A pose
		// already accepted from the new component remains authoritative.
		if _, pending := w.restoreInputs[key]; pending {
			delete(w.restoreInputs, key)
			delete(w.inputs, key)
			if w.focus == key {
				w.focus = ""
			}
		}
		if w.restoreFocus == key {
			w.restoreFocus = ""
		}
	}
}

func (a *App) beginWorkspaceFrame() {
	a.collaborationInputRendered = false
	a.historyMount.rendered = false
	a.fileTreeMount.rendered = false
	a.markdownRendered = false
	a.fileBodyMount.rendered = false
	a.blameMount.rendered = false
	a.searchMount.rendered = false
	a.tagMount.rendered = false
	a.detailMount.rendered = false
	a.beginKeyboardInputs()
	a.restorePanels()
	a.maintainCommandPanelResult(time.Now())
	a.releaseAbsentNavigationComponents()
	a.maintainSidebarReferenceReads()
	a.maintainDirectoryReads()
	a.maintainComparisonHistoryRead()
	a.maintainPageRestores()
	if a.win != nil {
		a.maintainExternalReads()
	}
	a.releaseClosedCommandComponents()
}
func (a *App) endWorkspaceFrame(c *ui.Context) {
	if !a.markdownRendered && a.visibleMarkdown != nil {
		a.visibleMarkdown.ReleaseDiagrams()
		a.visibleMarkdown = nil
	}
	if !a.collaborationInputRendered {
		a.collaborationUI.Clear()
		a.collaborationInputMount = collaborationMount{}
	}
	if a.detailUI != nil {
		a.detailMount.releaseHidden((*page).captureInfoComponentPose, a.detailUI.Release)
	}
	if a.pageUI != nil {
		a.tagMount.releaseHidden((*page).captureTagComponentPose, a.pageUI.ReleaseTags)
	}
	if a.fileBodyUI != nil && a.fileBodyMount.releaseHidden((*page).captureBodyComponentPose, a.fileBodyUI.ReleaseScenes) {
		a.inlineCommentMounts = nil
	}
	if a.searchUI != nil {
		a.searchMount.releaseHidden((*page).captureSearchComponentPose, a.searchUI.ReleaseScenes)
	}
	if a.blameUI != nil {
		a.blameMount.releaseHidden((*page).captureBlameComponentPose, a.blameUI.ReleaseScenes)
	}
	if a.fileTreeUI != nil && a.fileTreeMount.releaseHidden((*page).captureFilesComponentPose, a.fileTreeUI.ReleaseScenes) {
		a.fileTreeRows = fileTreeRowsProjection{}
	}
	if a.historyUI != nil {
		a.historyMount.releaseHidden((*page).captureHistoryComponentPose, a.historyUI.ReleaseScenes)
	}
	a.pruneHistoryRows()
	defer a.updateKeyboardFocus(c)
	w := a.resume
	if w == nil {
		return
	}
	a.installWorkspaceInputReading()
	a.scheduleWorkspaceCheckpoint()
}

// Coalesce real frames. The timer returns to the main thread to read the
// latest native pose and model without scheduling a frame of its own.
func (a *App) scheduleWorkspaceCheckpoint() {
	w := a.resume
	if a.win == nil || a.closing || w == nil || w.blocked || w.store == nil || w.checkpointTimer != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if a.closing || a.resume != w || w.checkpointTimer != timer {
				return
			}
			w.checkpointTimer = nil
			if err := a.checkpoint(false); err != nil {
				a.reportWorkspaceSaveResult(err)
			}
		})
	})
	w.checkpointTimer = timer
}

func (a *App) reportWorkspaceSaveResult(err error) {
	message := ""
	if err != nil {
		message = a.tr("保存会话失败：") + err.Error()
	}
	if message != a.notices.workspaceError {
		a.notices.workspaceError = message
		if a.win != nil {
			a.win.Invalidate()
		}
	}
}

func (w *workspaceRuntime) stopCheckpoint() {
	if w != nil && w.checkpointTimer != nil {
		w.checkpointTimer.Stop()
		w.checkpointTimer = nil
	}
}

// Path, Since, Until and Filters repeat the applied query so that older
// versions can open the workspace. They are not inputs here.
func captureInputs(p *page) *pageInputs {
	d, path := p.draft, p.query.Path
	if p.kind == pagekind.Blame {
		path = p.currentPath
	}
	return &pageInputs{EditingTerm: d.Term(), Find: p.historyFind, ComparisonFind: p.comparisonFind, FileFilter: p.fileOptions.Filter(), Text: d.Text(), Kind: d.Kind(), Path: path, Since: p.query.Since, Until: p.query.Until, Regexp: d.Regexp(), Follow: p.follow, Filters: slices.Clone(p.query.Filters), FilterDraft: d.Filter(), FiltersOpen: p.filtersOpen, ConditionsHidden: p.conditionsHidden, CompareA: p.compareA, CompareB: p.compareB, SearchRecordsOpen: p.searchRecords.open, SearchRecordsFilter: p.searchRecords.filter}
}
func applyInputs(p *page, v *pageInputs) {
	if v == nil {
		return
	}
	p.draft = historyread.RestoreDraft(v.Text, v.Kind, v.Regexp, v.EditingTerm, v.FilterDraft)
	p.fileOptions = p.fileOptions.WithFilter(v.FileFilter)
	p.historyFind, p.comparisonFind = v.Find, v.ComparisonFind
	p.follow = v.Follow
	p.filtersOpen = v.FiltersOpen
	p.conditionsHidden = v.ConditionsHidden
	p.compareA, p.compareB = v.CompareA, v.CompareB
	revision, inputSession := p.searchRecords.revision, p.searchRecords.inputSession
	if p.searchRecords.open != v.SearchRecordsOpen || p.searchRecords.filter != v.SearchRecordsFilter {
		revision++
		inputSession++
	}
	p.searchRecords = searchRecordPanel{open: v.SearchRecordsOpen, filter: v.SearchRecordsFilter, revision: revision, inputSession: inputSession}
}
func captureReading(p *page) *pageReading {
	p.captureTagComponentPose()
	p.captureInfoComponentPose()
	p.captureSearchComponentPose()
	v := &pageReading{TagX: p.tagX, TagY: p.tagY, ImageX: p.imageX, ImageY: p.imageY, InfoX: p.infoX, InfoY: p.infoY, ConditionX: p.historyConditionX, ConditionY: p.historyConditionY, History: p.historyPosition, Files: p.filesPosition, FilesAnchor: p.filesAnchor, Blame: p.blameViewport(), Matches: p.searchViewport(), GraphX: p.graphX, SearchX: p.searchContextX, SearchY: p.searchContextY, MatchRow: p.matchRow, Zoom: p.zoom, ImageFit: p.imageFit}
	if p.kind == pagekind.Search && v.Matches.Row >= 0 && v.Matches.Row < len(p.matches) {
		hit := p.matches[v.Matches.Row]
		v.MatchesAnchor = &searchread.Target{Path: hit.Path, Line: hit.Line}
	}
	if p.kind == pagekind.Search && p.searchReading.row != p.matchRow {
		v.SearchX, v.SearchY = 0, 0
	}
	v.Files, v.FilesAnchor = p.fileTreeViewport()
	v.ImageX, v.ImageY = p.fileBodyImagePosition()
	if hasHistory(p) {
		v.HistoryCursor = historyGraphCursor(p)
	}
	if p.kind == pagekind.Search && p.searchReading.index != nil {
		v.MatchSelectedTargets = []searchread.Target{}
	}
	for i := range p.matchSelected.All() {
		v.MatchSelected = append(v.MatchSelected, i)
		if i >= 0 && i < len(p.matches) {
			v.MatchSelectedTargets = append(v.MatchSelectedTargets, searchread.Target{Path: p.matches[i].Path, Line: p.matches[i].Line})
		}
	}
	if p.matchRow >= 0 && p.matchRow < len(p.matches) {
		v.MatchTarget = &searchread.Target{Path: p.matches[p.matchRow].Path, Line: p.matches[p.matchRow].Line}
	}
	if target := p.listTarget(); p.kind == pagekind.Search && target != nil && target.Reading != nil && v.MatchTarget == nil {
		saved := target.Reading
		v.MatchRow = saved.MatchRow
		v.MatchSelected = slices.Clone(saved.MatchSelected)
		v.MatchSelectedTargets = slices.Clone(saved.MatchSelectedTargets)
		if saved.MatchesAnchor != nil {
			anchor := *saved.MatchesAnchor
			v.MatchesAnchor = &anchor
		}
		if saved.MatchTarget != nil {
			target := *saved.MatchTarget
			v.MatchTarget = &target
		}
	}

	if pending := p.detail.next.reading; pending != nil && pending.Reading != nil && pending.Comparison == p.Comparison && pending.CurrentPath == p.currentPath && pending.Mode == p.mode && pending.Side == p.Side && pending.Scope == p.Scope && (p.sourceRev == "" || pending.SourceRev == "" || pending.SourceRev == p.sourceRev) {
		// The file payload has not installed its readers yet. Preserve reading
		// from the same installed snapshot; this is data, never a pending action.
		saved := pending.readingWithPageContext(p)
		v.SourceDigest, v.DiffDigest = saved.SourceDigest, saved.DiffDigest
		v.Code = cloneCommandReading(saved.Code)
		if saved.Diff != nil {
			diff := *saved.Diff
			for i := range diff.Sides {
				diff.Sides[i] = *cloneCommandReading(&saved.Diff.Sides[i])
			}
			diff.Revealed = slices.Clone(saved.Diff.Revealed)
			v.Diff = &diff
		}
		v.DiagramModes = maps.Clone(saved.DiagramModes)
		v.MarkdownX, v.MarkdownY, v.TOCOpen, v.TOCFilter = saved.MarkdownX, saved.MarkdownY, saved.TOCOpen, saved.TOCFilter
	}
	if native, ok := p.historyComponentPose(); ok {
		if native.Reading.Version == p.historyReadingVersion {
			v.History = native.Reading.Position
		}
		if native.Reading.GraphVersion == p.historyGraphReadingVersion {
			v.GraphX = native.Reading.GraphX
		}
		if native.Reading.ConditionVersion == p.historyConditionReadingVersion {
			v.ConditionX, v.ConditionY = native.Reading.ConditionX, native.Reading.ConditionY
		}
	}
	if p.hasSource() {
		v.SourceDigest, _ = p.body.Document().ReadingDigests()
		state := p.fileBodyReadingValue().Code
		v.Code = &state
	}
	if p.hasDiff() {
		_, v.DiffDigest = p.body.Document().ReadingDigests()
		state := p.fileBodyReadingValue().Diff
		v.Diff = &state
	}
	if p.toc != nil {
		v.DiagramModes = maps.Clone(p.diagramModes)
		v.MarkdownX, v.MarkdownY = p.toc.scroll.X, p.toc.scroll.Y
		if body, reading, ok := p.md.SnapshotReading(); ok && body == strconv.FormatUint(p.markdownInstance, 10) && reading.Version == p.toc.restoreVersion {
			v.MarkdownX, v.MarkdownY = reading.X, reading.Y
		}
		v.TOCOpen, v.TOCFilter = p.toc.open, p.toc.filter
	}
	return v
}
func restorePageReading(p *page, v *pageReading) {
	if v == nil {
		return
	}
	p.tagReadingVersion++
	p.tagX, p.tagY = v.TagX, v.TagY
	p.imageX, p.imageY = v.ImageX, v.ImageY
	p.infoReadingVersion++
	p.infoX, p.infoY = v.InfoX, v.InfoY
	if h := p.historyState(); h != nil {
		h.historyConditionX, h.historyConditionY = v.ConditionX, v.ConditionY
		h.historyConditionReadingVersion++
		h.restoreHistoryPosition(v.History)
		h.graphX = v.GraphX
		h.historyGraphReadingVersion++
		if v.HistoryCursor != "" {
			remapHistoryGraphCursor(p, v.HistoryCursor)
		}
	}
	p.restoreFilesPosition(v.Files, v.FilesAnchor)
	p.blame.MoveTo(v.Blame)
	p.restoreSearchPosition(v.Matches)
	p.searchContextX, p.searchContextY = v.SearchX, v.SearchY
	p.zoom, p.imageFit = v.Zoom, v.ImageFit
}

// Window geometry uses the same per-instance state directory, including QA.
type workspaceWindowStore struct{ path string }

func (s workspaceWindowStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	err = json.Unmarshal(data, &states)
	return states, err
}
func (s workspaceWindowStore) SaveWindowStates(states map[string]mygo.WindowState) error {
	data, err := json.Marshal(states)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".window-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err == nil {
		err = os.Rename(name, s.path)
	}
	return err
}
