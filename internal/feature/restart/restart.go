package restart

import (
	"fmt"
	"time"

	"xggit/internal/appexec"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
	"xggit/internal/selfupdate"
)

// quitTimeout ends a restart when something kept the application from quitting.
const quitTimeout = 15 * time.Second

// Summary is what a restart has done so far. It is the receipt and the result.
type Summary struct {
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

var RestartFact = cmdkernel.NewFact[Summary](40, "restart")

func target(s Summary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{RestartFact.Of(&s)}}
}

// plan is what a restart was admitted for. It never changes.
type plan struct {
	authority      *Authority
	launch         appexec.Plan
	token, before  string // for the next process, and of the state before
	workspace      any
	generation     uint64
	manager        *selfupdate.Manager
	managerDetails selfupdate.Metadata
	transaction    selfupdate.Transaction
}

type stage string

const (
	preparing stage = "preparing"
	requested stage = "requested" // the application was asked to quit
	closing   stage = "closing"   // its windows are gone
	closed    stage = "closed"    // the workspace is free for another process
)

// restart is one command that restarts the application.
type restart struct {
	h     Host
	plan  plan
	stage stage // "" until it is applied
	done  Summary
	task  Task
	off   func()
	timer *time.Timer
}

// Request is the arguments of app.restart.
type Request struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
}

func prepare(h Host, args Request) (feature.Intent[Host], error) {
	c, now := h.Restarts(), h.Environment()
	if reason := c.Unavailable(h); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	before := c.Token(h)
	if args.ProjectionToken != "" && args.ProjectionToken != before {
		return nil, fmt.Errorf("重启状态已变化，请重新查询")
	}
	token := operation.Token()
	launch, err := c.authority.service.Prepare(token)
	if err != nil {
		return nil, err
	}
	m := launch.Metadata()
	if m != c.authority.service.Metadata() || m.StateDir != now.StateDir || m.Executable == "" || m.ParentPID <= 1 {
		return nil, fmt.Errorf("重启计划与原应用或现场不匹配")
	}
	v := &restart{h: h, plan: plan{authority: c.authority, launch: launch, token: token, before: before, workspace: now.Workspace, generation: c.generation + 1, manager: now.Update.Manager, transaction: now.Update.Transaction}}
	if manager := v.plan.manager; manager != nil {
		v.plan.managerDetails = manager.Metadata()
		if !v.plan.managerDetails.Open || m.Bundle != "" && m.Bundle != v.plan.managerDetails.Target {
			return nil, fmt.Errorf("原更新目标已变化，拒绝重启")
		}
	}
	v.done = Summary{Executable: m.Executable, Bundle: m.Bundle, StateDir: m.StateDir, ParentPID: m.ParentPID, Version: buildinfo.Version, TargetVersion: buildinfo.Version, ResumeFingerprint: launch.ResumeFingerprint(), Generation: v.plan.generation}
	if t := v.plan.transaction; t.Phase == "installed" || now.Update.Armed {
		v.done.TargetVersion, v.done.UpdateTransactionID = t.Version, t.ID
	}
	return v, nil
}

func (v *restart) Start(h Host) (feature.Start, error) {
	return feature.Start{Target: target(v.done), Release: v.release}, nil
}

// current reports whether the application is still the one that v was admitted
// for, and v its restart.
func (v *restart) current() bool {
	c, now, p := v.h.Restarts(), v.h.Environment(), v.plan
	if p.authority == nil || c.authority != p.authority || p.authority.service == nil || p.authority.service.Metadata() != p.launch.Metadata() || p.launch.Metadata().StateDir != now.StateDir ||
		now.Workspace == nil || now.Workspace != p.workspace || now.Update.Manager != p.manager || now.Update.Transaction != p.transaction {
		return false
	}
	if p.manager != nil {
		if actual, expected := p.manager.Metadata(), p.managerDetails; actual != expected {
			// Quitting closes the manager.
			expected.Open = false
			expected.Generation++
			if !v.h.Closing() || actual != expected {
				return false
			}
		}
	}
	if v.stage == "" {
		return !v.h.Closing() && !c.Pending() && c.generation+1 == p.generation && c.Token(v.h) == p.before
	}
	return c.current == v && c.generation == p.generation && v.task.Running()
}

func (v *restart) TaskGuard(uint64) cmdkernel.Guard {
	if v.task == nil || !v.current() {
		return feature.Gone()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: lane(v.h.Run()), Generation: v.plan.generation}}}
}

// record publishes what has just been done.
func (v *restart) record(kind string, done Summary) error {
	if v.task == nil || !v.current() {
		return fmt.Errorf("原重启执行已失效")
	}
	return v.task.Commit([]cmdkernel.Effect{{Kind: kind, Before: target(v.done), After: target(done)}}, func() {
		v.done = done
		v.task.Report(done)
	})
}

func restartStages() feature.EffectPlan {
	return feature.Publishes("app.restart.checkpoint.saved", "app.restart.close.saved", "app.restart.process.created", "app.restart.quit.requested", "app.restart.settings.saved", "app.restart.workspace.released", "app.restart.undo.cancel.requested").Transaction()
}

func (v *restart) Apply(h Host, e *cmdexec.Execution) error {
	if err := restartStages().BeforeWrite(e); err != nil {
		return err
	}
	if v.stage != "" || !v.current() {
		return fmt.Errorf("缺少有效的正式重启合同")
	}
	c := h.Restarts()
	v.task, v.stage = h.Task(e), preparing
	c.generation, c.current = v.plan.generation, v
	if err := v.task.Begin(lane(h.Run()), v.plan.generation, v.done.Executable); err != nil {
		return err
	}
	if err := v.request(); err != nil {
		v.finish("restart_prepare_failed", err)
		return err
	}
	return nil
}

// request saves everything and then asks the application to quit.
func (v *restart) request() error {
	h := v.h
	next := v.done
	if next.UndoCancelRequests = h.EndUndos(); next.UndoCancelRequests > 0 {
		if err := v.record("app.restart.undo.cancel.requested", next); err != nil {
			return err
		}
	}
	if err := h.Checkpoint(v.plan.token); err != nil {
		return err
	}
	next.CheckpointSaved = true
	if err := v.record("app.restart.checkpoint.saved", next); err != nil {
		return err
	}
	if err := h.SaveSettings(); err != nil {
		return err
	}
	next.SettingsSaved = true
	if err := v.record("app.restart.settings.saved", next); err != nil {
		return err
	}
	runtime := v.plan.authority.runtime
	if v.off = runtime.OnQuit(v.quit); v.off == nil {
		return fmt.Errorf("缺少重启退出回调合同")
	}
	v.timer = time.AfterFunc(quitTimeout, func() { h.Post(v.expire) })
	v.stage = requested
	if h.Environment().Update.Armed {
		runtime.RequestUpdateRelaunch(v.plan.token, v.done.StateDir)
		next.UpdateRelaunchRequested = true
	} else {
		runtime.RequestQuit()
	}
	next.QuitRequested = true
	return v.record("app.restart.quit.requested", next)
}

// expire gives the window back when quitting was refused. An application that
// is closing may take longer.
func (v *restart) expire() {
	if !v.h.Closing() {
		v.finish("restart_quit_not_completed", fmt.Errorf("退出未完成，当前窗口已保留"))
	}
}

// quit starts the new process, after the application has closed.
func (v *restart) quit() {
	if v.h.Restarts().current != v || !v.task.Live() {
		return
	}
	if !v.survives() || v.stage != closed || !v.done.WorkspaceReleased {
		v.finish("restart_close_contract_missing", fmt.Errorf("原应用尚未完成关闭，拒绝重开"))
		return
	}
	if v.done.UpdateRelaunchRequested {
		// The runtime opens the replaced bundle once this process has ended.
		// There is no new process yet that could be recorded.
		v.finish("", nil)
		return
	}
	result, err := v.plan.authority.service.Launch(v.task.Context(), v.plan.launch)
	if result.Started && result.ProcessID > 1 {
		next := v.done
		next.ProcessStarted, next.ProcessID = true, result.ProcessID
		if failed := v.record("app.restart.process.created", next); failed != nil {
			v.finish("restart_publication_failed", failed)
			return
		}
	} else if err == nil {
		err = fmt.Errorf("重启执行器未返回实际创建的进程")
	}
	v.finish("restart_launch_failed", err)
}

func (v *restart) finish(code string, err error) {
	if v.h.Restarts().current == v {
		v.task.Finish(code, err)
	}
}

// survives reports a restart that goes on although the application is closing.
func (v *restart) survives() bool {
	return v.h.Closing() && v.current() && (v.stage == closing || v.stage == closed) && v.done.CloseSaved && v.done.QuitRequested
}

func (v *restart) release() {
	if c := v.h.Restarts(); c.current == v {
		c.current = nil
	}
	if v.timer != nil {
		v.timer.Stop()
	}
	if v.off != nil {
		v.off()
	}
	if v.task != nil {
		v.task.Close()
	}
	v.plan, v.task, v.off, v.timer = plan{}, nil, nil, nil
}
