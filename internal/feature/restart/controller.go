// Package restart saves the workspace, lets the application quit and starts it
// again, as one command that ends only when the new process has been created.
package restart

import (
	"fmt"

	"xggit/internal/appexec"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdkernel"
)

// Runtime is the event loop that the application runs in. OnQuit registers a
// function for after the windows and the loop have closed, and returns one that
// takes it back. The requests return before anything closes.
type Runtime interface {
	OnQuit(func()) func()
	RequestQuit()
	RequestUpdateRelaunch(token, stateDir string)
}

// Authority is what may quit and start this application.
type Authority struct {
	service appexec.Service
	runtime Runtime
}

func NewAuthority(service appexec.Service, runtime Runtime) *Authority {
	return &Authority{service, runtime}
}

// Controller owns the one restart that can be going on. It belongs to the
// goroutine that owns the application.
type Controller struct {
	authority   *Authority
	unavailable string
	current     *restart
	generation  uint64
}

// Allow gives the controller its authority.
func (c *Controller) Allow(authority *Authority) { c.authority = authority }

// Refuse records why there is none.
func (c *Controller) Refuse(reason string) { c.unavailable = reason }

func (c *Controller) Pending() bool { return c.current != nil }

// Token names the state that a restart offered now was offered for.
func (c *Controller) Token(h Host) string {
	now := h.Environment()
	u := now.Update
	return "restart:" + cmdkernel.Key(u.Transaction) + fmt.Sprintf("%p", u.Manager) + ":" + h.Run() + ":" + cmdkernel.Key(struct {
		Workspace, Authority              string
		Generation                        uint64
		Pending, Closing, Health, Install bool
	}{fmt.Sprint(now.Workspace), fmt.Sprintf("%p", c.authority), c.generation, c.Pending(), h.Closing(), u.Confirming, u.Installing})
}

// Status is the answer of ui.state about restarting.
type Status struct {
	Token       string `json:"token"`
	Pending     bool   `json:"pending"`
	RequestID   string `json:"requestId,omitempty"`
	Phase       string `json:"phase,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}

func (c *Controller) Status(h Host) Status {
	s := Status{Token: c.Token(h), Pending: c.Pending(), Unavailable: c.unavailable}
	if v := c.current; v != nil {
		s.Phase, s.RequestID = string(v.stage), v.task.Request()
	}
	return s
}

// Unavailable is why the application cannot restart now, or "".
func (c *Controller) Unavailable(h Host) string {
	now, t := h.Environment(), h.Text
	u := now.Update
	switch {
	case h.Closing():
		return t("应用正在关闭")
	case c.Pending():
		return t("重启请求正在处理")
	case u.Transaction.AwaitingSwap() && !u.Armed && u.Transaction.Version != buildinfo.Version:
		return t("上次更新尚未完成，请先退出应用并运行恢复工具")
	case u.Confirming:
		return t("请等待更新健康确认结束")
	case u.Installing:
		return t("请等待安装结束，或先取消下载")
	case now.Workspace == nil:
		return t("会话状态存储不可用，当前窗口已保留")
	case c.authority == nil || c.authority.service == nil || c.authority.runtime == nil:
		if c.unavailable != "" {
			return c.unavailable
		}
		return t("缺少原应用重启执行器")
	case !now.Window:
		return t("此命令需要应用窗口")
	}
	return ""
}
