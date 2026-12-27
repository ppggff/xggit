package app

// Native mount. Mount status and layout surfaces and validate their reports against the
// current workspace.

import (
	"fmt"
	"strconv"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationui"
	"xggit/internal/shellui"
	"xggit/internal/shellview"
	viewstate "xggit/internal/viewstate"

	"github.com/egoist/mygo/ui"
)

type shellStatusFrame struct {
	scene, token string
	model        shellview.Status
	requests     map[string]UICommandRequest
	progress     commandJobRef
	wake         time.Duration
}

func (a *App) shellStatusToken() string {
	return cmdkernel.Key([]any{a.shellScene(), a.notices.Active(time.Now()).ID, a.notices.Revision()})
}
func (a *App) projectShellStatus(c *ui.Context) shellStatusFrame {
	f := shellStatusFrame{scene: a.shellScene(), token: a.shellStatusToken(), requests: map[string]UICommandRequest{}}
	now := c.Now()
	active := a.notices.Active(now)
	v := shellview.Status{Scene: f.scene, Token: f.token, CloseIcon: appIcons["close"]}
	task, wake := a.shellProgress(now)
	f.progress, f.wake = task.ref, wake
	if task.ref.job != nil {
		v.ProgressLabel = tr(c, task.label)
		if request := a.taskCancelRequest(task.ref); request != nil {
			key := a.jobIdentity(task.ref)
			f.requests[key] = *request
			v.Cancel = shellview.Control{Key: key, Label: tr(c, "取消"), Tooltip: tr(c, "取消") + " · " + v.ProgressLabel}
		}
	}
	if s := a.current(); s != nil && s.repo != nil && s.current() != nil && v.ProgressLabel == "" {
		p := s.current()
		enrichment := p.enrich.state
		if !enrichment.Hidden() && enrichment.Current(p.historyIndex) && !p.historyFilter().reading {
			if label, action, mode := p.backgroundStatus(s, now, c.Locale()); label != "" {
				if d := shellProgressDelay - now.Sub(enrichment.Progress().Started); d > 0 {
					if f.wake == 0 || f.wake > d {
						f.wake = d
					}
				} else {
					v.ProgressLabel = label
					v.Background = shellview.Control{Key: "enrichment", Label: action, Tooltip: enrichment.Progress().Failure}
					v.HideProgress = shellview.Control{Key: "hide-enrichment", Label: "×", Tooltip: tr(c, "隐藏进度，保留后台任务")}
					f.requests[v.Background.Key] = a.backgroundRequest(s, p, mode)
					f.requests[v.HideProgress.Key] = a.backgroundRequest(s, p, "hide")
				}
			}
		}
	}
	v.BellIcon = appIcons["bell"]
	v.CopyIcon = appIcons["copy"]
	v.DetailsClosedIcon, v.DetailsOpenIcon = appIcons["forward"], appIcons["down"]
	v.DetailsText = tr(c, "原始详情")
	unread, unreadError := a.notices.Unread()
	v.UnreadError = unreadError
	v.HistoryLabel, v.EmptyLabel = tr(c, "历史记录"), tr(c, "暂无通知记录")
	v.DetailsLabel, v.HideDetailsLabel = tr(c, "查看原始详情"), tr(c, "收起原始详情")
	v.Title = tr(c, "通知记录")
	v.Summary = tr(c, "通知记录")
	if v.UnreadError {
		v.Summary = tr(c, "通知：有未读错误")
	}
	v.Collapse = tr(c, "收起通知")
	historyAction := func(key, mode, label string) shellview.Control {
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: "notification.history", Arguments: cmdexec.EncodeArgs(shellInput{Mode: mode, ProjectionToken: a.noticeHistoryToken()}), Source: "button"}
		return shellview.Control{Key: key, Label: label}
	}
	if unread > 0 {
		v.ReadHistory = historyAction("read-history", "read", "")
	}
	if unread < a.notices.Count() {
		v.ClearRead = historyAction("clear-read", "clear-read", tr(c, "清除已读"))
	}
	paint := a.paint(c)
	copyNotice := func(entry notificationRecord, key string) shellview.Control {
		label := tr(c, "复制通知内容")
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: "clipboard.copy", Arguments: cmdexec.EncodeArgs(shellInput{Kind: "notification", Target: entry.ID}), Source: "button"}
		return shellview.Control{Key: key, Label: label, Tooltip: label, Color: paint.Icon("copy")}
	}
	updateAction := func(entry notificationRecord) shellview.Control {
		if entry.Kind != updateNoticeKind {
			return shellview.Control{}
		}
		key, label := "update:"+entry.ID, tr(c, "查看更新")
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: "app.updates", Source: "button"}
		return shellview.Control{Key: key, Label: label}
	}
	for i := range a.notices.Count() {
		entry := a.notices.At(i)
		if entry.Unread && entry.Kind == updateNoticeKind {
			v.Unread = true
			if !v.UnreadError {
				v.Summary = tr(c, "通知：有未读消息")
			}
		}
		summary := ""
		if entry.Message == "无效历史组件阅读位置" || entry.Message == "无效侧栏阅读位置" {
			summary = tr(c, "阅读位置校验提示")
		}
		v.History = append(v.History, shellview.Notice{ID: entry.ID, Message: noticeMessage(entry, c.Locale()), Summary: summary, Date: entry.At.Local().Format("01-02 15:04"), Copy: copyNotice(entry, "copy:"+entry.ID), Action: updateAction(entry)})
	}
	if active.ID != "" {
		failure := active.IsError()
		v.Active = shellview.Notice{ID: active.ID, Message: noticeMessage(active, c.Locale()), Failure: failure, Action: updateAction(active)}
		if active.Kind != "copied" {
			v.Active.Copy = copyNotice(active, "copy-active")
		}
		if !failure {
			v.Seconds = float32(active.At.Add(noticeDuration).Sub(now).Seconds())
		}
		label, panel := tr(c, "关闭通知"), "notification"
		if active.Kind == "exported" {
			label, panel = tr(c, "关闭导出提示"), "export-notice"
		}
		v.Close = shellview.Control{Key: "close-notice", Label: label, Tooltip: label, Color: paint.Icon("close")}
		f.requests[v.Close.Key] = UICommandRequest{Version: UICommandSchema, ID: "panel.close", Arguments: cmdexec.EncodeArgs(shellInput{Panel: panel, ProjectionToken: active.ID}), Source: "button"}
	}
	f.model = v
	return f
}
func (a *App) consumeShellStatus(f shellStatusFrame, report shellui.Report) error {
	if a.closing || f.scene != a.shellScene() || f.token != a.shellStatusToken() || report.Scene != f.scene || report.Token != f.token {
		return fmt.Errorf("原状态提示已变化")
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.Token != f.token || action.Source != "button" || f.token != a.shellStatusToken() {
			return fmt.Errorf("原状态提示意图已失效")
		}
		request, ok := f.requests[action.Key]
		if !ok {
			return fmt.Errorf("状态提示缺少正式命令")
		}
		if action.Key == f.model.Cancel.Key && !a.shellProgressCurrent(f.progress, action.Key) {
			continue
		}
		request.Source = action.Source
		if result := a.ExecuteUICommand(request); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}

type shellLayoutFrame struct {
	owner        *session
	scene, token string
	model        shellview.Layout
	requests     map[string]UICommandRequest
}

// Maximizing a detail is a page-local override, never a sidebar preference.
func (a *App) maximizedDetail() *page {
	if s := a.current(); s != nil && !s.unavailable.Present() {
		if p := s.current(); p != nil && p.info.Focused() && !p.info.Hidden() && readingPage(p) {
			return p
		}
	}
	return nil
}

func (a *App) sidebarHidden() bool {
	return a.prefs.SidebarHidden || a.maximizedDetail() != nil
}

func (a *App) shellLayoutToken() string {
	owner := ""
	if s := a.current(); s != nil {
		owner = fmt.Sprintf("%p:%d:%t:%s", s, s.commandEpoch, s.unavailable.Present(), s.unavailable.Reason())
	}
	return cmdkernel.Key([]any{a.shellScene(), owner, a.prefs.Sidebar, a.sidebarHidden(), a.openJob.Seq, a.openJob.Busy})
}
func (a *App) projectShellLayout(c *ui.Context) shellLayoutFrame {
	f := shellLayoutFrame{owner: a.current(), scene: a.shellScene(), token: a.shellLayoutToken(), requests: map[string]UICommandRequest{}}
	v := shellview.Layout{Scene: f.scene, Token: f.token, HasRepository: f.owner != nil, Sidebar: a.prefs.Sidebar, SidebarHidden: a.sidebarHidden()}
	if s := f.owner; s != nil && s.unavailable.Present() {
		v.Unavailable = true
		v.UnavailableTitle = tr(c, "仓库暂不可用")
		v.Hint = tr(c, "检查仓库是否仍在原位置，以及当前连接是否可用。")
		v.Path = s.repo.Path
		v.Error = s.unavailable.Reason()
		v.Retry = shellview.Control{Key: "retry", Label: tr(c, "重试"), Disabled: a.openJob.Busy}
		if !v.Retry.Disabled {
			f.requests["retry"] = UICommandRequest{Version: UICommandSchema, ID: "repo.open", Arguments: cmdexec.EncodeArgs(shellInput{Path: s.repo.Location()}), Source: "button"}
		}
	}
	f.model = v
	return f
}
func (a *App) consumeShellLayout(f shellLayoutFrame, report shellui.Report) error {
	if a.closing || f.owner != a.current() || f.token != a.shellLayoutToken() || f.scene != a.shellScene() || report.Scene != f.scene || report.Token != f.token {
		return fmt.Errorf("原应用布局已变化")
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.Token != f.token || action.Source != "button" || f.token != a.shellLayoutToken() {
			return fmt.Errorf("原应用布局意图已失效")
		}
		var request UICommandRequest
		if action.Key == "resize" {
			if !viewstate.ValidCoordinate(float64(action.Size)) || action.Size < 100 || action.Size > 10000 || f.owner == nil || f.model.Unavailable || f.model.SidebarHidden {
				return fmt.Errorf("无效侧栏布局候选")
			}
			request = UICommandRequest{Version: UICommandSchema, ID: "layout.resize", Arguments: cmdexec.EncodeArgs(shellInput{Panel: "sidebar", Value: strconv.FormatFloat(float64(action.Size), 'f', -1, 32)}), Source: "button"}
		} else {
			var ok bool
			request, ok = f.requests[action.Key]
			if !ok {
				return fmt.Errorf("应用布局缺少正式命令")
			}
		}
		if result := a.ExecuteUICommand(request); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
func (a *App) unavailableView(c *ui.Context, s *session) {
	if s != a.current() {
		return
	}
	if a.shellUI == nil {
		a.shellUI = shellui.New()
	}
	f := a.projectShellLayout(c)
	_, report := a.shellUI.RenderLayout(c, f.model)
	if len(report.Actions) > 0 {
		if err := a.consumeShellLayout(f, report); err != nil {
			a.reportError(err.Error())
		}
	}
}
func (a *App) shellView(c *ui.Context) {
	if a.shellUI == nil {
		a.shellUI = shellui.New()
	}
	slots := shellui.Begin(c)
	layout := a.projectShellLayout(c)
	slots.Content.Children(func() {
		body, report := a.shellUI.RenderLayout(c, layout.model)
		var sidebar sidebarFrame
		var sidebarReport navigationui.Report
		body.Sidebar.Children(func() {
			sidebar, sidebarReport = a.renderSidebar(c, layout.owner)
			reading := navigationui.Report{Inputs: sidebarReport.Inputs, Scene: sidebarReport.Scene, Reading: sidebarReport.Reading, FocusConsumed: sidebarReport.FocusConsumed, Focused: sidebarReport.Focused, FocusWithin: sidebarReport.FocusWithin}
			if err := a.consumeSidebarReport(sidebar, reading); err != nil {
				a.reportError(err.Error())
			}
		})
		body.Workspace.Children(func() {
			if layout.owner == nil {
				a.welcome(c)
			} else {
				a.workspace(c, layout.owner)
			}
		})
		// Install semantic sidebar actions only after the old page's whole
		// workspace has been drawn. The original frame guard remains mandatory.
		if len(sidebarReport.Actions) > 0 {
			if err := a.consumeSidebarReport(sidebar, sidebarReport); err != nil {
				a.reportError(err.Error())
			}
		}
		if len(report.Actions) > 0 {
			if err := a.consumeShellLayout(layout, report); err != nil {
				a.reportError(err.Error())
			}
		}
	})
	// Assemble the header after the split so both use this frame's UI-only preview.
	slots.Header.Children(func() { a.titleBarView(c, slots.Width) })
	a.observeShellNotices(c.Now())
	status := a.projectShellStatus(c)
	if status.wake > 0 {
		c.After(status.wake)
	}
	slots.Status.Children(func() {
		report := shellui.RenderStatus(c, status.model)
		if len(report.Actions) > 0 {
			if err := a.consumeShellStatus(status, report); err != nil && status.token == a.shellStatusToken() {
				a.reportError(err.Error())
			}
		}
	})
}

type shellInput struct {
	cmdexec.Empty
	Value           string `json:"value,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Kind            string `json:"kind,omitempty"`
	Panel           string `json:"panel,omitempty"`
}
