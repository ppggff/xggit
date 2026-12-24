package updates

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
)

// Host is what updates need from the application.
type Host interface {
	feature.Host
	Updates() *Engine
	Environment() Environment
	// Answer writes to the receipt of a running command.
	Answer(*cmdexec.Execution) feature.Answer
	// Worker starts work of a command in one of the engine's slots.
	Worker(*cmdexec.Execution, *cmdexec.Slot) func(feature.Work)
	// Checkpoint saves the workspace and the window as they are now.
	Checkpoint() error
	// Snapshot is a copy of everything that an older version may need back.
	Snapshot() ([]selfupdate.StateFile, error)
	// Announce tells the user about a version once.
	Announce(version string)
	// Post runs a function on the goroutine that owns the application.
	Post(func())
	// Check runs updates.check for the application itself, and reports
	// whether it was accepted.
	Check() bool
}

// Environment is what the application is doing, as far as updates depend on it.
type Environment struct {
	Window    bool   // there is a window to show results in
	StateDir  string // of this run
	Workspace any    // identity of the open workspace, or nil when it cannot be saved
	Automatic bool   // the settings allow checks nobody asked for
	Hours     int    // between them, as the settings say
	Occupied  bool   // the application is starting or restarting
}

// facts lets a controller read the live state through the slot it was given.
type facts struct {
	h    Host
	slot *cmdexec.Slot
}

func (f facts) Closing() bool                       { return f.h.Closing() }
func (f facts) ProjectionToken() string             { return f.h.Updates().Token(f.h.Run()) }
func (f facts) Manager() *selfupdate.Manager        { return f.h.Updates().manager }
func (f facts) Transaction() selfupdate.Transaction { return f.h.Updates().State.transaction }
func (f facts) Job() (uint64, bool)                 { return f.slot.Seq, f.slot.Busy }
func (f facts) Backend() updatecontrol.Backend {
	// A nil *Backend must not become a non-nil interface.
	if b := f.h.Updates().backend; b != nil {
		return b
	}
	return nil
}
func (f facts) Workspace() (any, bool) {
	w := f.h.Environment().Workspace
	return w, w != nil
}

// outlet joins a controller's publications with the answer of its command. F is
// the value in receipts and R the data of the result.
type outlet[F, R any] struct {
	feature.Answer
	target func(F) cmdkernel.Target
}

func (o outlet[F, R]) Commit(kind string, before, after F, apply func()) error {
	return o.Answer.Commit([]cmdkernel.Effect{{Kind: kind, Before: o.target(before), After: o.target(after)}}, apply)
}
func (o outlet[F, R]) Report(result R) { o.Answer.Report(result) }

// Request is the arguments of the commands that take what the window showed.
type Request struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// admit refuses a command that cannot run now or was offered for another state.
func admit(h Host, command, token string) error {
	if reason := h.Updates().Unavailable(h, command); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if command != CancelCommand && !h.Environment().Window {
		return fmt.Errorf("此命令需要应用窗口")
	}
	if token != "" && token != h.Updates().Token(h.Run()) {
		return fmt.Errorf("更新状态已变化，请重新查询")
	}
	return nil
}

// Unavailable is why a command cannot run now, or "".
func (u *Engine) Unavailable(h Host, command string) string {
	t := h.Text
	if command == CancelCommand {
		root, ok := u.task.Root()
		switch {
		case !u.task.Busy || u.task.Cancel == nil:
			return t("当前没有可取消的更新任务")
		case u.control.CancelRequested():
			return t("已请求取消，请等待更新事务结算")
		case !ok:
			return t("缺少原更新执行及任务合同")
		case u.completing():
			return t("正在校验并安装，请稍候…")
		}
		if _, err := u.cancelable(h, root); err != nil {
			return t(err.Error())
		}
		return ""
	}
	if u.State.unavailable != "" {
		return t(u.State.unavailable)
	}
	if u.manager == nil {
		return t("更新存储暂不可用")
	}
	if command == RevealCommand {
		if u.reveal.Busy {
			return t("请等待恢复工具定位结束")
		}
		if !selfupdate.RecoveryAvailable(u.State.transaction) {
			return t("当前没有保留的恢复工具")
		}
		return ""
	}
	_, offered := u.control.Available()
	switch {
	case u.task.Busy:
		return t("请等待更新任务结束")
	case u.State.SwapArmed():
		return t("更新已准备，退出后安装")
	case u.State.Pending() && u.State.transaction.Phase == "installed":
		return t("请先重启并确认已安装的版本")
	case u.State.Pending():
		return t("上次更新尚未完成，请先退出应用并运行恢复工具")
	case !configured():
		return t("此构建尚未配置更新源")
	case command == InstallCommand && !offered:
		return t("请先检查可用更新")
	case command == InstallCommand && h.Environment().Workspace == nil:
		return t("会话状态存储不可用，当前窗口已保留")
	}
	return ""
}
