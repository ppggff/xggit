package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"xggit/internal/appexec"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/operation"
	"xggit/internal/selfupdate"
	"xggit/internal/sessionstate"
)

type restartSummary struct {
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

var restartFact = cmdkernel.NewFact[restartSummary](40, "restart")

type restartHost interface {
	// Registering does not request quit. RequestQuit posts, without reentering
	// model publication; the native callback runs after windows and the loop close.
	OnQuit(func()) func()
	RequestQuit()
	RequestUpdateRelaunch(token, stateDir string)
}
type restartAuthority struct {
	service appexec.Service
	host    restartHost
}
type restartState struct {
	authority   *restartAuthority
	current     *restartIntent
	generation  uint64
	unavailable string
}
type restartIntent struct {
	updateManager           *selfupdate.Manager
	updateMetadata          selfupdate.Metadata
	updateTransaction       selfupdate.Transaction
	authority               *restartAuthority
	workspace               *workspaceRuntime
	store                   *sessionstate.Store
	plan                    appexec.Plan
	token, beforeKey, stage string
	generation              uint64
	root                    *cmdexec.Execution
	task                    *cmdexec.Task
	off                     func()
	timer                   *time.Timer
	finishTrace             func(string, int)
	fact                    restartSummary
}
type UIRestartState struct {
	Token       string `json:"token"`
	Pending     bool   `json:"pending"`
	RequestID   string `json:"requestId,omitempty"`
	Phase       string `json:"phase,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}

func (a *App) restartPending() bool { return a.restarts.current != nil }
func (a *App) restartProjectionToken() string {
	var store *sessionstate.Store
	blocked := false
	if a.resume != nil {
		store = a.resume.store
		blocked = a.resume.blocked
	}
	transactionKey := cmdkernel.Key(a.updates.transaction) + fmt.Sprintf("%p", a.updates.manager)
	return "restart:" + transactionKey + ":" + a.commandRun() + ":" + cmdkernel.Key(struct {
		Workspace, Store, Authority                string
		Generation                                 uint64
		Pending, Blocked, Closing, Health, Install bool
	}{fmt.Sprintf("%p", a.resume), fmt.Sprintf("%p", store), fmt.Sprintf("%p", a.restarts.authority), a.restarts.generation, a.restartPending(), blocked, a.closing, a.updateUIState().HealthChecking, a.updates.installing && a.updates.job.Busy})
}
func (a *App) restartUIState() UIRestartState {
	value := UIRestartState{Token: a.restartProjectionToken(), Pending: a.restartPending(), Unavailable: a.restarts.unavailable}
	if v := a.restarts.current; v != nil {
		value.Phase = v.stage
		if v.root != nil {
			value.RequestID = v.root.Result.RequestID
		}
	}
	return value
}
func (a *App) restartDisabled() string {
	if a.closing {
		return a.tr("应用正在关闭")
	}
	if a.restartPending() {
		return a.tr("重启请求正在处理")
	}
	if a.updates.transaction.AwaitingSwap() && !a.updates.swapArmed() && a.updates.transaction.Version != buildinfo.Version {
		return a.tr("上次更新尚未完成，请先退出应用并运行恢复工具")
	}
	if a.updateUIState().HealthChecking {
		return a.tr("请等待更新健康确认结束")
	}
	if a.updates.installing && a.updates.job.Busy {
		return a.tr("请等待安装结束，或先取消下载")
	}
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		return a.tr("会话状态存储不可用，当前窗口已保留")
	}
	if a.restarts.authority == nil || a.restarts.authority.service == nil || a.restarts.authority.host == nil {
		if a.restarts.unavailable != "" {
			return a.restarts.unavailable
		}
		return a.tr("缺少原应用重启执行器")
	}
	if a.win == nil && a.uiPost == nil {
		return a.tr("此命令需要应用窗口")
	}
	return ""
}
func (a *App) resolveRestart(args cmdexec.Args) (*auxiliaryIntent, error) {
	if reason := a.restartDisabled(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.restartProjectionToken() {
		return nil, fmt.Errorf("重启状态已变化，请重新查询")
	}
	token := operation.Token()
	plan, err := a.restarts.authority.service.Prepare(token)
	if err != nil {
		return nil, err
	}
	metadata := plan.Metadata()
	directory, pathErr := filepath.Abs(filepath.Dir(prefPath()))
	if pathErr != nil {
		return nil, pathErr
	}
	if metadata != a.restarts.authority.service.Metadata() || metadata.StateDir != filepath.Clean(directory) || metadata.Executable == "" || metadata.ParentPID <= 1 {
		return nil, fmt.Errorf("重启计划与原应用或现场不匹配")
	}
	v := &restartIntent{authority: a.restarts.authority, workspace: a.resume, store: a.resume.store, plan: plan, token: token, beforeKey: a.restartProjectionToken(), generation: a.restarts.generation + 1}
	v.updateManager = a.updates.manager
	v.updateTransaction = a.updates.transaction
	if v.updateManager != nil {
		v.updateMetadata = v.updateManager.Metadata()
		if !v.updateMetadata.Open || metadata.Bundle != "" && metadata.Bundle != v.updateMetadata.Target {
			return nil, fmt.Errorf("原更新目标已变化，拒绝重启")
		}
	}
	v.fact = restartSummary{Executable: metadata.Executable, Bundle: metadata.Bundle, StateDir: metadata.StateDir, ParentPID: metadata.ParentPID, Version: buildinfo.Version, ResumeFingerprint: plan.ResumeFingerprint(), Generation: v.generation}
	v.fact.TargetVersion = buildinfo.Version
	if v.updateTransaction.Phase == "installed" || a.updates.swapArmed() {
		v.fact.TargetVersion = v.updateTransaction.Version
		v.fact.UpdateTransactionID = v.updateTransaction.ID
	}
	return &auxiliaryIntent{restart: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{restartFact.Of(&v.fact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{restartFact.Of(&v.fact)}}}, nil
}
func (a *App) restartIntentCurrent(v *restartIntent) bool {
	directory, pathErr := filepath.Abs(filepath.Dir(prefPath()))
	if pathErr != nil || v == nil || v.authority == nil || a.restarts.authority != v.authority || a.resume != v.workspace || a.resume == nil || a.resume.blocked || a.resume.store != v.store || v.authority.service == nil || v.authority.service.Metadata() != v.plan.Metadata() || v.plan.Metadata().StateDir != filepath.Clean(directory) {
		return false
	}
	if a.updates.manager != v.updateManager || a.updates.transaction != v.updateTransaction {
		return false
	}
	if v.updateManager != nil {
		actual := v.updateManager.Metadata()
		expected := v.updateMetadata
		if actual != expected {
			expected.Open = false
			expected.Generation++
			if !a.closing || actual != expected {
				return false
			}
		}
	}
	if v.stage == "" {
		return !a.closing && !a.restartPending() && a.restarts.generation+1 == v.generation && a.restartProjectionToken() == v.beforeKey
	}
	return a.restarts.current == v && a.restarts.generation == v.generation && v.root != nil && v.root.Kernel.Running()
}
func (a *App) restartTaskGuard(v *restartIntent) cmdkernel.Guard {
	if !a.restartIntentCurrent(v) || v.task == nil {
		return invalidLifecycleGuard()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "restart:" + a.commandRun(), Generation: v.generation}}}
}
func (a *App) publishRestartFact(v *restartIntent, kind string, next restartSummary) error {
	if !a.restartIntentCurrent(v) || v.task == nil {
		return fmt.Errorf("原重启执行已失效")
	}
	before := v.fact
	return v.task.Kernel.Commit(a.restartTaskGuard(v), []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{restartFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{restartFact.Of(&next)}}}}, func() cmdkernel.StateToken { v.fact = next; v.root.Result.Data = next; return a.uiStateToken() })
}
func (a *App) applyRestart(e *cmdexec.Execution, v *restartIntent) error {
	if e == nil || e.Kernel == nil || !e.Kernel.CheckContext() || e.Result.CommandID != "app.restart" || a.commands.active != e || !a.restartIntentCurrent(v) || v.stage != "" {
		return fmt.Errorf("缺少有效的正式重启合同")
	}
	v.root = e
	v.stage = "preparing"
	a.restarts.generation = v.generation
	a.restarts.current = v
	guard := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "restart:" + a.commandRun(), Generation: v.generation}}}
	task, err := e.Kernel.BeginTask("restart", guard, true)
	if err != nil {
		return err
	}
	ctx, finish := diagnostic.Default.Begin(diagnostic.WithAction(e.Kernel.Ctx, e.Result.ActionID), "", "app", "restart")
	v.finishTrace = finish
	run, trace := diagnostic.Identity(ctx)
	index := len(e.Result.Tasks)
	e.Result.Tasks = append(e.Result.Tasks, cmdexec.TaskState{ExecutionID: e.Result.RequestID, ExecutionTaskID: task.State.ID, Kind: "restart", Location: v.fact.Executable, Run: run, ID: trace, Generation: v.generation, Status: "running"})
	v.task = &cmdexec.Task{Execution: e, Kernel: task, Index: index, Kind: "restart", Generation: v.generation}
	a.observeCommandTask(e, task.State.ID, "restart", run, trace)
	fail := func(err error) error { a.settleRestart(v, "restart_prepare_failed", err); return err }
	requests := 0
	for _, s := range a.sessions.All() {
		if s.undo.cancel != nil {
			s.undo.cancel()
			requests++
		}
	}
	if requests > 0 {
		next := v.fact
		next.UndoCancelRequests = requests
		if err := a.publishRestartFact(v, "app.restart.undo.cancel.requested", next); err != nil {
			return fail(err)
		}
	}
	previousToken := a.resume.resumeToken
	a.resume.resumeToken = v.token
	if err := a.checkpoint(true); err != nil {
		a.resume.resumeToken = previousToken
		return fail(err)
	}
	next := v.fact
	next.CheckpointSaved = true
	if err := a.publishRestartFact(v, "app.restart.checkpoint.saved", next); err != nil {
		return fail(err)
	}
	if err := a.persistPrefs(a.prefs); err != nil {
		return fail(err)
	}
	next = v.fact
	next.SettingsSaved = true
	if err := a.publishRestartFact(v, "app.restart.settings.saved", next); err != nil {
		return fail(err)
	}
	v.off = v.authority.host.OnQuit(func() { a.finishRestartAtQuit(v) })
	if v.off == nil {
		return fail(fmt.Errorf("缺少重启退出回调合同"))
	}
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	v.timer = time.AfterFunc(15*time.Second, func() {
		post(func() {
			if !a.closing && a.restarts.current == v {
				a.settleRestart(v, "restart_quit_not_completed", fmt.Errorf("退出未完成，当前窗口已保留"))
			}
		})
	})
	v.stage = "requested"
	next = v.fact
	if a.updates.swapArmed() {
		v.authority.host.RequestUpdateRelaunch(v.token, v.plan.Metadata().StateDir)
		next.UpdateRelaunchRequested = true
	} else {
		v.authority.host.RequestQuit()
	}
	next.QuitRequested = true
	if err := a.publishRestartFact(v, "app.restart.quit.requested", next); err != nil {
		return fail(err)
	}
	return nil
}
func (a *App) prepareApplicationClose() error {
	if len(a.collaboration.pending) > 0 {
		return fmt.Errorf("讨论草稿尚未保存，请重试或明确丢弃")
	}
	v := a.restarts.current
	if v != nil && (!a.restartIntentCurrent(v) || a.closing || v.stage != "requested" || a.resume.resumeToken != v.token) {
		err := fmt.Errorf("原重启现场已变化，当前窗口已保留")
		a.settleRestart(v, "restart_target_changed", err)
		return err
	}
	if a.resume == nil || a.resume.blocked {
		return nil
	}
	if err := a.checkpoint(true); err != nil {
		if v != nil {
			a.settleRestart(v, "restart_close_save_failed", err)
		}
		return err
	}
	if err := a.persistPrefs(a.prefs); err != nil {
		if v != nil {
			a.settleRestart(v, "restart_close_save_failed", err)
		}
		return err
	}
	if v != nil {
		next := v.fact
		next.CloseSaved = true
		if err := a.publishRestartFact(v, "app.restart.close.saved", next); err != nil {
			a.settleRestart(v, "restart_target_changed", err)
			return err
		}
	}
	return nil
}
func (a *App) beginRestartShutdown() {
	if v := a.restarts.current; v != nil {
		if a.restartIntentCurrent(v) && v.fact.QuitRequested && v.fact.CloseSaved {
			v.stage = "closing"
		} else {
			a.settleRestart(v, "restart_close_contract_missing", fmt.Errorf("缺少重启关闭保存合同"))
		}
	}
}
func (a *App) restartSurvivesShutdown(e *cmdexec.Execution) bool {
	v := a.restarts.current
	return a.closing && v != nil && v.root == e && a.restartIntentCurrent(v) && (v.stage == "closing" || v.stage == "closed") && v.fact.CloseSaved && v.fact.QuitRequested && v.task != nil && !v.task.Done
}
func (a *App) recordRestartWorkspaceRelease() {
	if v := a.restarts.current; v != nil {
		if !a.restartSurvivesShutdown(v.root) {
			a.settleRestart(v, "restart_target_changed", fmt.Errorf("原重启关闭现场已变化"))
			return
		}
		next := v.fact
		next.WorkspaceReleased = true
		if err := a.publishRestartFact(v, "app.restart.workspace.released", next); err != nil {
			a.settleRestart(v, "restart_target_changed", err)
			return
		}
		v.stage = "closed"
	}
}
func (a *App) finishRestartAtQuit(v *restartIntent) {
	if v == nil || a.restarts.current != v {
		return
	}
	if v.root == nil || !v.root.Kernel.CheckContext() {
		return
	}
	if !a.restartSurvivesShutdown(v.root) || v.stage != "closed" || !v.fact.WorkspaceReleased {
		a.settleRestart(v, "restart_close_contract_missing", fmt.Errorf("原应用尚未完成关闭，拒绝重开"))
		return
	}
	if v.fact.UpdateRelaunchRequested {
		// MyGo opens the replaced bundle after this PID exits. No successor
		// process exists yet, so there is no process-created fact to publish.
		a.settleRestart(v, "", nil)
		return
	}
	result, err := v.authority.service.Launch(v.root.Kernel.Ctx, v.plan)
	if result.Started && result.ProcessID > 1 {
		next := v.fact
		next.ProcessStarted = true
		next.ProcessID = result.ProcessID
		if publishErr := a.publishRestartFact(v, "app.restart.process.created", next); publishErr != nil {
			a.settleRestart(v, "restart_publication_failed", publishErr)
			return
		}
	} else if err == nil {
		err = fmt.Errorf("重启执行器未返回实际创建的进程")
	}
	a.settleRestart(v, "restart_launch_failed", err)
}
func (a *App) settleRestart(v *restartIntent, code string, err error) {
	if v == nil || v.root == nil || a.restarts.current != v {
		return
	}
	root, task, finish := v.root, v.task, v.finishTrace
	v.finishTrace = nil
	result, statusCode := "ok", 0
	if err != nil {
		if errors.Is(err, context.Canceled) {
			result, statusCode = "canceled", -1
		} else {
			root.Fail(code, err.Error())
			result, statusCode = "error", 1
		}
		if !a.closing {
			a.error = err.Error()
		}
	}
	if finish != nil {
		finish(result, statusCode)
	}
	if task != nil {
		task.Finish(result)
	} else {
		root.Kernel.FinishBody(err)
	}
}
func (a *App) releaseRestart(v *restartIntent) {
	if v == nil {
		return
	}
	if a.restarts.current == v {
		a.restarts.current = nil
	}
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	if v.off != nil {
		v.off()
		v.off = nil
	}
	if v.finishTrace != nil {
		finish := v.finishTrace
		v.finishTrace = nil
		finish("canceled", -1)
	}
	v.updateManager = nil
	v.updateMetadata = selfupdate.Metadata{}
	v.updateTransaction = selfupdate.Transaction{}
	v.authority = nil
	v.workspace = nil
	v.store = nil
	v.plan = appexec.Plan{}
	v.token = ""
	v.task = nil

	v.root = nil
}
