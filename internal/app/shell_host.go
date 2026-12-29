package app

// Native mount. Mount status and layout surfaces and validate their reports against the
// current workspace.

import (
	"fmt"
	"strconv"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/panels"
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
	v := shellview.Status{Scene: f.scene, Token: f.token, CloseIcon: appIcons["close"]}
	task, wake := a.shellProgress(now)
	f.progress, f.wake = task.Ref, wake
	if task.Ref.job != nil {
		v.ProgressLabel = tr(c, task.Label)
		if request := a.taskCancelRequest(task.Ref); request != nil {
			key := a.jobIdentity(task.Ref)
			f.requests[key] = *request
			v.Cancel = shellview.Control{Key: key, Label: tr(c, "取消"), Tooltip: tr(c, "取消") + " · " + v.ProgressLabel}
		}
	}
	if s := a.current(); s != nil && s.repo != nil && s.current() != nil && v.ProgressLabel == "" {
		p := s.current()
		enrichment := p.enrich.state
		if !enrichment.Hidden() && enrichment.Current(p.historyIndex) && !p.historyFilter().Reading {
			if label, action, mode := p.backgroundStatus(s, now, c.Locale()); label != "" {
				var show bool
				f.wake, show = activity.WaitForProgress(now, enrichment.Progress().Started, f.wake)
				if show {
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
	a.notices.Status(&v, now, panels.StatusControls{
		Text: func(key string) string { return tr(c, key) }, Icon: a.paint(c).Icon,
		Token: a.noticeHistoryToken,
		Bind: func(key, id string, args []byte) {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: "button"}
		},
	})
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
	if s := f.owner; s != nil && s.unavailable.ShowUnavailable(&v, s.repo, a.openJob.Busy, func(k string) string { return tr(c, k) }) {
		f.requests[v.Retry.Key] = UICommandRequest{Version: UICommandSchema, ID: "repo.open", Arguments: cmdexec.EncodeArgs(shellInput{Path: s.repo.Location()}), Source: "button"}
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
	Value string `json:"value,omitempty"`
	Path  string `json:"path,omitempty"`
	Panel string `json:"panel,omitempty"`
}
