package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"maps"
	"reflect"
	"slices"
	"xggit/internal/diagnostic"
	"xggit/internal/logconsole"
	"xggit/internal/repocatalog"
	"xggit/internal/selfupdate"
)

type commandFormField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (f *commandFormField) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if len(fields) != 2 || fields["name"] == nil || fields["value"] == nil {
		return fmt.Errorf("参数草稿需要 name 和 value")
	}
	for key, out := range map[string]*string{"name": &f.Name, "value": &f.Value} {
		v := fields[key]
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) || json.Unmarshal(v, out) != nil {
			return fmt.Errorf("参数草稿需要文字：%s", key)
		}
	}
	return nil
}

type UICommandFormState struct {
	ID     string `json:"id"`
	Token  string `json:"token"`
	Key    string `json:"key"`
	Fields int    `json:"fieldCount"`
	Bytes  int    `json:"bytes"`
}
type commandKernelAuxiliary struct {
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
type auxiliaryIntent struct {
	messageRead    *historyMetadataRequest
	aboutLink      *aboutLinkIntent
	restart        *restartIntent
	updateRecovery *updateRecoveryIntent
	updateInstall  *updateInstallIntent
	updateCheck    *updateCheckIntent
	titlebar       *titlebarSettingsIntent
	logMaintenance *diagnosticMaintenanceIntent
	logRead        *diagnosticReadIntent
	logConsole     *diagnosticConsoleIntent
	catalogClosure *catalogClosureIntent
	catalogPanel   *catalogPanelIntent
	versionFiles   *versionFilesStateIntent
	themeEdit      *themeEditIntent
	panelOpen      *panelOpenIntent
	before, after  commandKernelTarget
	kind           string
	changed        bool
	swap           func()
	validate       func() error
	afterApply     func()
	persist        func() error
}

func auxiliaryCommand(id string) bool {
	if id == "notification.history" || id == "ui.mark.set" || id == "ui.mark.clear" || id == "about.link" || id == "repo.ssh.help" {
		return true
	}
	return id == "app.restart" || id == "updates.recovery.reveal" || id == "updates.install" || updateReadCommand(id) || titlebarSettingsCommand(id) || id == "diagnostics.clean" || diagnosticReadCommand(id) || diagnosticConsoleCommand(id) || catalogClosureCommand(id) || catalogPanelCommand(id) || versionFilesStateCommand(id) || themeEditCommand(id) || panelOpenCommand(id) || id == "commands.output" || id == "automation.configure" || id == "automation.report" || id == "commands.sequence.cancel" || id == "message.open" || id == "commands.form" || id == "panel.close" || definitionCommand(id) || commandLibraryCommand(id) || navigatorInputCommand(id) || draftCommand(id) || operationControlCommand(id)
}
func formState(id string, values map[string]string) UICommandFormState {
	v := UICommandFormState{ID: id, Key: preferenceKey(values), Fields: len(values)}
	for k, s := range values {
		v.Bytes += len(k) + len(s)
	}
	return v
}
func (a *App) commandFormState() UICommandFormState {
	p := &a.commands.panel
	v := formState(p.id, p.values)
	v.Token = fmt.Sprintf("form:%s:%d:%s", a.commandRun(), p.formRevision, preferenceKey(struct{ ID, Key string }{v.ID, v.Key}))
	return v
}
func formAux(id string, values map[string]string, visible bool) *commandKernelAuxiliary {
	v := formState(id, values)
	return &commandKernelAuxiliary{Panel: "commands", Visible: visible, CommandID: v.ID, Key: v.Key, Fields: v.Fields, Bytes: v.Bytes}
}
func (a *App) panelAux(panel string) (*commandKernelAuxiliary, error) {
	v := &commandKernelAuxiliary{Panel: panel}
	switch panel {
	case "activity":
		v.Visible = a.activity.open
		v.Session = a.activity.panelRevision
	case "command-library":
		v = libraryAux(a.commands.library.snapshot())
		v.Session = a.commands.library.panelSession
	case "commands":
		v = formAux(a.commands.panel.id, a.commands.panel.values, a.commands.panel.open)
		v.Session = a.commands.panel.panelSession
	case "catalog":
		x := catalogPanelFact(a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch)
		v = &x
	case "diagnostics":
		v.Visible, v.DetailVisible = a.diagnostic.open, a.diagnostic.detailOpen
		v.Session = a.diagnostic.consoleEpoch
	case "settings":
		v.Visible = a.settings
		v.Mode = a.managementSection
		v.Key = a.settingsDraftKey(a.settingsDraft, a.numberDrafts)
		v.SettingsSession = a.settingsSession
		if a.git.mode == "settings" {
			v.ProbeGeneration = a.git.job.seq
			v.ProbeRunning = a.git.job.busy
		}
	case "ssh":
		v.Visible, v.Session = a.ssh.Open, a.sshDialogSession
		v.Key = preferenceKey(a.ssh)
	case "message":
		v.Visible, v.Session = a.messageOpen, a.messageSession
		v.Selected, v.Key = a.messageCommit.OID, a.commitMessageState().Key
	case "operations":
		v.Visible, v.Session = a.actionView.open, a.actionView.session
	case "updates":
		v.Visible, v.Session = a.updates.open, a.updates.panelSession
		v.Key = preferenceKey(a.updates.transaction)
	case "about":
		v.Visible, v.Session = a.about.open, a.about.session
	case "navigator":
		v.Visible = a.palette
	case "notification":
		active := a.notices.active(time.Now())
		v.Key, v.Visible = active.ID, active.ID != ""
	case "export-notice":
		v.Visible = a.exportNotice != ""
		v.Key = preferenceKey(a.exportNotice)
		v.Bytes = len(a.exportNotice)
	default:
		return nil, fmt.Errorf("辅助面板无效")
	}
	return v, nil
}
func (a *App) resolveAuxiliary(id string, args uiCommandArgs) (*auxiliaryIntent, error) {
	if id == "ui.mark.set" || id == "ui.mark.clear" {
		return a.resolveCLIMark(id, args)
	}
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if id == "about.link" {
		return a.resolveAboutLink(args)
	}
	if id == "repo.ssh.help" {
		return a.resolveSSHHelp()
	}
	if id == "app.restart" {
		return a.resolveRestart(args)
	}
	if id == "updates.recovery.reveal" {
		return a.resolveUpdateRecovery(args)
	}
	if updateReadCommand(id) {
		return a.resolveUpdateCheck(args)
	}
	if id == "updates.install" {
		return a.resolveUpdateInstall(args)
	}
	if titlebarSettingsCommand(id) {
		return a.resolveTitlebarSettings(id, args)
	}
	if id == "diagnostics.clean" {
		return a.resolveDiagnosticMaintenance(args)
	}
	if diagnosticReadCommand(id) {
		v, err := a.resolveDiagnosticRead(id, args, logconsole.OpenContext{})
		if err != nil {
			return nil, err
		}
		return diagnosticReadAuxiliary(v), nil
	}
	if diagnosticConsoleCommand(id) || id == "panel.close" && args.Panel == "diagnostics" {
		if id == "panel.close" {
			id = "diagnostics.close"
		}
		return a.resolveDiagnosticConsole(id, args)
	}
	if id == "panel.close" && args.Panel == "catalog" {
		return a.resolveCatalogPanel("catalog.open", uiCommandArgs{Visible: uiBool(false), ProjectionToken: args.ProjectionToken})
	}
	if catalogClosureCommand(id) {
		return a.resolveCatalogClosure(id, args)
	}
	if catalogPanelCommand(id) {
		return a.resolveCatalogPanel(id, args)
	}
	if versionFilesStateCommand(id) {
		return a.resolveVersionFilesState(id, args)
	}
	if themeEditCommand(id) {
		return a.resolveThemeEdit(id, args)
	}
	if panelOpenCommand(id) {
		return a.resolvePanelOpen(id, args)
	}
	if id == "commands.output" {
		return a.resolveCommandOutput(args)
	}
	if id == "automation.report" {
		return a.resolveCLIReport(args)
	}
	if id == "automation.configure" {
		return a.resolveAutomationConfigure(args)
	}
	if id == "commands.sequence.cancel" {
		r := a.commands.sequences.live[args.Target]
		if r == nil {
			if _, known := a.sequenceResult(args.Target); known {
				return &auxiliaryIntent{kind: "sequence.cancel.requested", changed: false, swap: func() {}}, nil
			}
			return nil, fmt.Errorf("组合已结束或运行摘要已不存在")
		}
		return &auxiliaryIntent{kind: "sequence.cancel.requested", changed: true, after: commandKernelTarget{Auxiliary: &commandKernelAuxiliary{Panel: "command-sequence", CommandID: args.Target}}, swap: func() {
			a.stopSequence(r, "canceled", &UICommandError{Code: "canceled", Message: a.tr("用户取消了组合")})
		}}, nil
	}
	if commandLibraryCommand(id) {
		return a.resolveCommandLibrary(id, args)
	}
	if definitionCommand(id) {
		v, err := a.resolveDefinition(id, args)
		if v != nil {
			swap := v.swap
			v.swap = func() { swap(); a.commands.definitions.revision++ }
		}
		return v, err
	}
	if id == "message.open" {
		return a.resolveMessageOpen(args)
	}
	if draftCommand(id) {
		return a.resolveDraft(id, args)
	}
	if operationControlCommand(id) {
		return a.resolveOperationControl(id, args)
	}
	if navigatorInputCommand(id) {
		return a.resolveNavigatorInput(id, args)
	}
	if id == "notification.history" {
		return a.resolveNoticeHistory(args)
	}
	v := &auxiliaryIntent{swap: func() {}}
	if id == "panel.close" {
		if args.Panel == "message" {
			a.captureMessageComponentPose()
		}
		before, err := a.panelAux(args.Panel)
		if err != nil {
			return nil, err
		}
		if args.Panel == "notification" && (!before.Visible || args.ProjectionToken == "" || args.ProjectionToken != before.Key) {
			return nil, fmt.Errorf("原通知已变化")
		}
		if args.Panel == "about" && args.ProjectionToken != "" && args.ProjectionToken != a.aboutToken() {
			return nil, fmt.Errorf("%s", a.tr("原关于面板已变化"))
		}
		if args.Panel == "export-notice" && args.ProjectionToken != "" {
			if active := a.notices.active(time.Now()); active.Kind != "exported" || active.ID != args.ProjectionToken {
				return nil, fmt.Errorf("原通知已变化")
			}
		}
		after := *before
		after.Visible = false
		if args.Panel == "notification" {
			after.Key = ""
		}
		if (args.Panel == "activity" || args.Panel == "operations" || args.Panel == "updates" || args.Panel == "about" || args.Panel == "commands" || args.Panel == "command-library" || args.Panel == "message") && before.Visible {
			after.Session++
		}
		if args.Panel == "export-notice" {
			after.Key = preferenceKey("")
			after.Bytes = 0
		}
		if args.Panel == "settings" && (before.Visible || before.ProbeRunning) {
			after.SettingsSession++
			if before.ProbeRunning {
				after.ProbeRunning = false
				after.ProbeGeneration++
			}
		}
		if args.Panel == "ssh" && before.Visible {
			after.Session++
			closed := a.ssh
			closed.Open = false
			after.Key = preferenceKey(closed)
		}
		v.before.Auxiliary, v.after.Auxiliary = before, &after
		v.kind, v.changed = "panel.closed", *before != after
		v.swap = func() {
			switch args.Panel {
			case "activity":
				a.activity.open = false
				a.activity.panelRevision = after.Session
			case "command-library":
				a.captureCommandLayout()
				a.commands.library.panelSession = after.Session
				a.commands.library.open = false
				a.commands.library.revision++
			case "commands":
				a.captureCommandLayout()
				a.commands.panel.panelSession = after.Session
				a.commands.panel.open = false
			case "ssh":
				a.stopSSHDialogJobs()
				a.ssh.Open = false
				a.sshDialogSession = after.Session
			case "settings":
				if a.git.mode == "settings" && a.git.job.busy {
					a.git.job.stop()
				}
				a.settings = false
				a.settingsSession = after.SettingsSession
			case "message":
				a.messageOpen = false
				a.messageSession = after.Session
			case "operations":
				a.actionView.open = false
				a.actionView.session = after.Session
			case "updates":
				a.updates.open = false
				a.updates.panelSession = after.Session
			case "about":
				a.about.open, a.about.session = false, after.Session
				a.about.actionError = ""
			case "navigator":
				a.palette = false
				a.navigator.context = nil
				a.navigator.revision++
			case "notification":
				a.notices.dismiss(before.Key)
			case "export-notice":
				if args.ProjectionToken != "" {
					a.notices.read(args.ProjectionToken)
				}
				a.exportNotice = ""
				a.notices.observeExport("", time.Now())
			}
		}
		return v, nil
	}
	if args.Mode != "select" && args.Mode != "edit" {
		return nil, fmt.Errorf("表单操作无效")
	}
	p := &a.commands.panel
	if args.ProjectionToken != "" && args.ProjectionToken != a.commandFormState().Token {
		return nil, fmt.Errorf("命令表单已变化，请重新查询")
	}
	target, values := p.id, maps.Clone(p.values)
	if args.Mode == "select" {
		target = args.Target
		if _, ok := a.formDefinition(target); !ok {
			return nil, fmt.Errorf("未知表单命令")
		}
		values = a.commandFormDefaults(target)
	} else if !p.open || args.Target != "" && args.Target != p.id {
		return nil, fmt.Errorf("目标命令表单已关闭或变化")
	}
	d, ok := a.formDefinition(target)
	if !ok {
		return nil, fmt.Errorf("请选择表单命令")
	}
	if values == nil {
		values = map[string]string{}
	}
	if args.Mode == "edit" && len(args.Fields) == 0 {
		return nil, fmt.Errorf("请提供参数草稿")
	}
	if len(args.Fields) > 128 {
		return nil, fmt.Errorf("参数草稿过多")
	}
	seen := map[string]bool{}
	for _, field := range args.Fields {
		if seen[field.Name] {
			return nil, fmt.Errorf("参数草稿重复：%s", field.Name)
		}
		seen[field.Name] = true
		index := slices.IndexFunc(d.Parameters, func(p UIParameter) bool { return p.Name == field.Name })
		if index < 0 {
			return nil, fmt.Errorf("未知草稿参数：%s", field.Name)
		}
		param := d.Parameters[index]
		if param.Type == "boolean" && (field.Value != "" || param.Required) {
			if field.Value != "true" && field.Value != "false" {
				return nil, fmt.Errorf("布尔草稿需要 true 或 false：%s", field.Name)
			}
		}
		if len(param.Enum) > 0 && field.Value != "" && !slices.Contains(param.Enum, field.Value) {
			return nil, fmt.Errorf("参数草稿选项无效：%s", field.Name)
		}
		values[field.Name] = field.Value
	}
	v.before.Auxiliary, v.after.Auxiliary = formAux(p.id, p.values, p.open), formAux(target, values, p.open)
	v.kind, v.changed = "command.form.applied", args.Mode == "select" || p.id != target || !reflect.DeepEqual(p.values, values)
	v.swap = func() {
		if args.Mode == "select" {
			p.inputSession++
		}
		p.id, p.values = target, values
		if args.Mode == "select" || seen["page"] || seen["repository"] {
			a.bindPanelPage()
		}
		p.formRevision++
	}
	return v, nil
}
func (a *App) newAuxiliaryExecution(result UICommandResult, v *auxiliaryIntent) (*uiCommandExecution, error) {
	k, err := startCommandKernel(context.Background(), commandKernelStart{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: v.after})
	if err != nil {
		return nil, err
	}
	e := &uiCommandExecution{result: result, kernel: k, auxiliary: v}
	k.onTerminal = func() {
		if p := v.restart; p != nil {
			a.releaseRestart(p)
			v.restart = nil
			e.result.AfterToken = a.uiStateToken()
		}
		v.swap = nil
		v.messageRead = nil
		v.validate = nil
		v.afterApply = nil
		v.persist = nil
		if p := v.updateCheck; p != nil {
			if a.updates.currentCheck == p {
				a.updates.currentCheck = nil
			}
			p.manager = nil
			p.backend = nil
			p.scope = selfupdate.Scope{}
		}
		v.updateCheck = nil
		if p := v.updateInstall; p != nil {
			u := &a.updates
			if u.currentInstall == p {
				u.currentInstall = nil
				if u.manager == p.manager {
					u.installing = false
				}
			}
			if u.installationProgress == p.progress {
				u.installationProgress = nil
			}
			p.manager = nil
			p.scope = selfupdate.Scope{}
			p.offer = nil
			p.workspace = nil
			p.store = nil
			p.progress = nil
			p.transaction = selfupdate.Transaction{}
		}
		v.updateInstall = nil
		if p := v.updateRecovery; p != nil {
			if a.updates.currentRecovery == p {
				a.updates.currentRecovery = nil
			}
			p.manager = nil
			p.scope = selfupdate.Scope{}
			p.backend = nil
		}
		v.updateRecovery = nil
		if t := v.titlebar; t != nil {
			t.next = prefs{}
			t.key = ""
		}
		v.titlebar = nil
		v.panelOpen = nil
		v.themeEdit = nil
		v.versionFiles = nil
		v.catalogPanel = nil
		if m := v.logMaintenance; m != nil {
			m.handoff.discard()
			m.scope, m.store, m.outcome = diagnostic.MaintenanceScope{}, nil, diagnostic.MaintenanceOutcome{}
		}
		v.logMaintenance = nil
		if v.logConsole != nil {
			v.logConsole.record = diagnostic.Entry{}
		}
		v.logConsole = nil
		if v.logRead != nil {
			v.logRead.store = nil
			v.logRead.operationStore = nil
		}
		v.logRead = nil
		if p := v.catalogClosure; p != nil {
			p.store = nil
			p.before = repocatalog.Catalog{}
			p.next = repocatalog.Catalog{}
			p.targets = nil
		}
		v.catalogClosure = nil
		// A target may point at a field inside a prepared plan. Clear both
		// descriptors too; interior pointers must not retain draft maps/closures.
		v.before, v.after = commandKernelTarget{}, commandKernelTarget{}
	}
	return e, nil
}
func (a *App) applyAuxiliary(e *uiCommandExecution) error {
	if e.result.CommandID == "app.restart" && (e.auxiliary == nil || e.auxiliary.restart == nil) {
		return fmt.Errorf("缺少正式重启合同")
	}
	if e.result.CommandID == "updates.recovery.reveal" && (e.auxiliary == nil || e.auxiliary.updateRecovery == nil) {
		return fmt.Errorf("缺少正式恢复定位合同")
	}
	if e.result.CommandID == "updates.install" && (e.auxiliary == nil || e.auxiliary.updateInstall == nil) {
		return fmt.Errorf("缺少正式更新安装合同")
	}
	if updateReadCommand(e.result.CommandID) && (e.auxiliary == nil || e.auxiliary.updateCheck == nil) {
		return fmt.Errorf("缺少正式更新检查合同")
	}
	if titlebarSettingsCommand(e.result.CommandID) && (e.auxiliary == nil || e.auxiliary.titlebar == nil) {
		return fmt.Errorf("缺少正式标题栏设置合同")
	}
	if e.result.CommandID == "diagnostics.clean" && (e.auxiliary == nil || e.auxiliary.logMaintenance == nil) {
		return fmt.Errorf("缺少正式日志清理合同")
	}
	if (diagnosticReadCommand(e.result.CommandID) || e.result.CommandID == "operations.diagnostics") && (e.auxiliary == nil || e.auxiliary.logRead == nil) {
		return fmt.Errorf("缺少正式日志读取合同")
	}
	if diagnosticConsoleCommand(e.result.CommandID) && (e.auxiliary == nil || e.auxiliary.logConsole == nil) {
		return fmt.Errorf("缺少正式日志控制台合同")
	}
	if catalogClosureCommand(e.result.CommandID) && (e.auxiliary == nil || e.auxiliary.catalogClosure == nil) {
		return fmt.Errorf("缺少正式目录关闭合同")
	}
	if catalogPanelCommand(e.result.CommandID) && (e.auxiliary == nil || e.auxiliary.catalogPanel == nil) {
		return fmt.Errorf("缺少正式目录面板合同")
	}
	if !e.kernel.running() {
		return fmt.Errorf("命令已结束")
	}
	if e.result.CommandID == "about.link" {
		return a.applyAboutLink(e, e.auxiliary.aboutLink)
	}
	if e.result.CommandID == "repo.ssh.help" {
		return a.applySSHHelp(e)
	}
	if v := e.auxiliary.restart; v != nil {
		return a.applyRestart(e, v)
	}
	if v := e.auxiliary.updateRecovery; v != nil {
		return a.applyUpdateRecovery(e, v)
	}
	if v := e.auxiliary.updateInstall; v != nil {
		return a.applyUpdateInstall(e, v)
	}
	if v := e.auxiliary.updateCheck; v != nil {
		return a.applyUpdateCheck(e, v)
	}
	if v := e.auxiliary.titlebar; v != nil {
		return a.applyTitlebarSettings(e, v)
	}
	if v := e.auxiliary.logMaintenance; v != nil {
		return a.applyDiagnosticMaintenance(e, v)
	}
	if v := e.auxiliary.logRead; v != nil {
		return a.applyDiagnosticRead(e, v)
	}
	if v := e.auxiliary.logConsole; v != nil {
		return a.applyDiagnosticConsole(e, v)
	}
	if v := e.auxiliary.catalogClosure; v != nil {
		return a.applyCatalogClosure(e, v)
	}
	if v := e.auxiliary.catalogPanel; v != nil {
		return a.applyCatalogPanel(e, v)
	}
	if v := e.auxiliary.versionFiles; v != nil {
		return a.applyVersionFilesState(e, v)
	}
	if v := e.auxiliary.themeEdit; v != nil {
		return a.applyThemeEdit(e, v)
	}
	if v := e.auxiliary.panelOpen; v != nil {
		return a.applyPanelOpen(e, v)
	}
	if e.result.CommandID == "operations.clear" {
		// The transient clear intent is included: clearing removes its own
		// descriptive record too. Finish() never recreates a removed record.
		_, n, _, failure := a.operationStore().Metadata()
		e.auxiliary.before.Auxiliary.Count = n
		e.auxiliary.changed = n > 0 || a.actionView.expanded != "" || failure != ""
	}
	if e.auxiliary.messageRead != nil {
		return a.loadMessageIntent(e, e.auxiliary)
	}
	if err := a.publishAuxiliary(e, e.auxiliary); err != nil {
		return err
	}
	closeCommands := e.result.CommandID == "activity.panel" && e.auxiliary.after.Auxiliary.Visible || e.result.CommandID == "navigation.open" || e.result.CommandID == "message.open" || e.result.CommandID == "commands.library.open" || e.result.CommandID == "commands.definition.new" || e.result.CommandID == "commands.definition.edit"
	if closeCommands {
		if err := a.coordinatePanelClose(e, "commands"); err != nil {
			return err
		}
	}
	if e.result.CommandID == "navigation.open" || e.result.CommandID == "message.open" {
		if err := a.coordinatePanelClose(e, "command-library"); err != nil {
			return err
		}
	}
	if start := e.auxiliary.afterApply; start != nil {
		start()
	}
	return nil
}

// Internal coordination contributes application effects to the existing
// execution, without creating another intent or replacing its operation ID.
func (a *App) publishAuxiliary(e *uiCommandExecution, v *auxiliaryIntent) error {
	if e == nil || e.kernel == nil || v == nil || a.closing || !e.kernel.running() || e.result.RequestID != e.kernel.result.ExecutionID || e.result.CommandID != e.kernel.result.CommandID {
		return fmt.Errorf("辅助状态发布缺少有效原执行")
	}
	if v.logConsole != nil {
		return a.applyDiagnosticConsole(e, v.logConsole)
	}
	if v.catalogPanel != nil {
		return a.applyCatalogPanel(e, v.catalogPanel)
	}
	if v.kind == "" || v.swap == nil {
		return fmt.Errorf("辅助状态发布缺少准备合同")
	}
	if v.validate != nil {
		if err := v.validate(); err != nil {
			return err
		}
	}
	if !v.changed {
		return nil
	}
	if v.persist != nil {
		if err := v.persist(); err != nil {
			return err
		}
	}
	return e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, []commandKernelEffect{{Kind: v.kind, Before: v.before, After: v.after}}, func() UIStateToken { v.swap(); return a.uiStateToken() })
}
func (a *App) coordinatePanelClose(e *uiCommandExecution, panel string) error {
	v, err := a.resolveAuxiliary("panel.close", uiCommandArgs{Panel: panel})
	if err == nil {
		err = a.publishAuxiliary(e, v)
	}
	if err != nil && e != nil {
		e.fail("coordination_failed", err.Error())
	}
	return err
}

func auxiliaryFormField(id, field string) bool {
	return id != "commands.form" || field != "projectionToken"
}

func featureDismissCommand(id string, args uiCommandArgs) bool {
	switch id {
	case "theme.cancel", "diagnostics.close", "diagnostics.detail.close", "navigation.files.close":
		return true
	case "catalog.open":
		return args.Visible != nil && !*args.Visible
	}
	return false
}
