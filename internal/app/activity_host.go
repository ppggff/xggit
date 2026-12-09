package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"xggit/internal/activityui"
	"xggit/internal/activityview"
	"xggit/internal/buildinfo"
)

// The frame's executable targets stay in the host. Its component model contains
// display values and opaque row identifiers only, never these requests/owners.
type activityFrame struct {
	model      activityview.Snapshot
	run        string
	panel      uint64
	open       bool
	source     *session
	epoch      uint64
	sourceKey  string
	jobs       map[string]UICommandRequest
	recents    map[string]activityRecent
	updateID   string
	updateArgs uiCommandArgs
}

func (a *App) activityUpdateProjection(locale string) (activityview.Update, string, uiCommandArgs) {
	t := func(key string) string { return localize(locale, key) }
	u := a.updateUIState()
	text := t("当前版本") + " · " + buildinfo.Version
	id, label := "app.updates", "版本与更新"
	if u.Checking {
		text = t("正在检查更新…")
		id, label = "updates.cancel", "取消"
	} else if u.Installing {
		text = t("正在备份与下载更新…")
		id, label = "updates.cancel", "取消下载"
		if u.Total > 0 {
			text = fmt.Sprintf(t("已下载 %.1f / %.1f MiB"), float64(u.Downloaded)/(1<<20), float64(u.Total)/(1<<20))
		}
		if u.Total > 0 && u.Downloaded >= u.Total {
			text = t("正在校验并安装，请稍候…")
		}
	} else if u.SwapOnExit {
		text = t("更新已准备，退出后安装") + " · " + u.Version
		id, label = "app.restart", "重启并使用新版本"
	} else if u.Phase == "installed" && u.Version != buildinfo.Version {
		text = t("更新已安装，重启后使用") + " · " + u.Version
		id, label = "app.restart", "重启并使用新版本"
	} else if a.activityHasUpdate() {
		text = u.AvailableVersion + " · " + t("可用版本")
		if u.Candidate != "" {
			id, label = "updates.install", "下载并安装"
		} else {
			label = "查看更新"
		}
	}
	if u.CancelRequested {
		text = t("已请求取消，请等待更新事务结算")
	}
	d, _ := findCommand(id)
	v := activityview.Update{Text: text, Label: t(label), Disabled: a.commandDisabled(d), Error: u.Error, Busy: a.updates.job.busy, ShowProgress: u.Installing && u.Total > 0, RestartReady: id == "app.restart"}
	if v.ShowProgress {
		v.Progress = min(1, float64(u.Downloaded)/float64(u.Total))
	}
	args := uiCommandArgs{}
	switch id {
	case "updates.cancel":
		args.TaskToken, args.ProjectionToken = u.CancelToken, u.Token
	case "updates.install":
		args.ProjectionToken = u.Token
	case "app.restart":
		args.ProjectionToken = a.restartProjectionToken()
	}
	v.Key = id + ":" + preferenceKey(args)
	return v, id, args
}
func (a *App) activityProjection(c *ui.Context, jobs []UIActivityJob) activityFrame {
	f := activityFrame{run: a.commandRun(), panel: a.activity.panelRevision, open: a.activity.open, source: a.current(), jobs: map[string]UICommandRequest{}, recents: map[string]activityRecent{}}
	if f.source != nil {
		f.epoch = f.source.commandEpoch
		f.sourceKey = a.repositoryCommandKey(f.source)
	}
	identity := f.run + ":" + preferenceKey(struct {
		Panel  uint64
		Open   bool
		Source string
		Epoch  uint64
	}{f.panel, f.open, f.sourceKey, f.epoch})
	v := activityview.Values{NoRecentHover: a.prefs.noListHover("recent"), Identity: identity, Open: a.activity.open, Active: len(jobs) > 0 || a.updates.job.busy, HasUpdate: a.activityHasUpdate(), Motion: !a.prefs.ActivityMotionDisabled}
	v.Update, f.updateID, f.updateArgs = a.activityUpdateProjection(c.Locale())
	rows := []activityview.Job{}
	recentRows := []activityview.Recent{}
	icons := []activityview.Icon{}
	names := map[string]bool{"code": true, "close": true, "check": true, "recent": true, "stop": true, "update": true, "update-arrow": true, "refresh": true}
	for _, j := range jobs {
		key := j.Identity
		rows = append(rows, activityview.Job{Key: key, Icon: j.Icon, Title: j.Title, Context: j.Context, Cancel: j.Cancel != nil})
		names[j.Icon] = true
		if j.Cancel != nil {
			request := *j.Cancel
			request.Arguments = slices.Clone(request.Arguments)
			f.jobs[key] = request
		}
	}
	for _, recent := range a.activityRecents() {
		recentRows = append(recentRows, activityview.Recent{ID: recent.ID, Icon: recent.Icon, PageKind: recent.PageKind, Summary: recent.Summary, Title: recent.Title, Detail: recent.Detail, Disabled: recent.Disabled})
		f.recents[recent.ID] = recent
		names[recent.Icon] = true
	}
	for name := range names {
		image := appIcons[name]
		if image == nil {
			image = appIcons["file"]
		}
		color := paletteIcon(c, name, a)
		icons = append(icons, activityview.Icon{Name: name, Image: image, Color: color})
		buttonColor := color
		if widgetDecorated(c, "icon", a) {
			buttonColor = paletteWidget(c, "icon", a)
		}
		icons = append(icons, activityview.Icon{Name: "button:" + name, Image: image, Color: buttonColor})
	}
	labels := map[string]string{}
	for _, key := range []string{"后台空闲", "后台任务", "有可用更新", "待重启", "活动与最近浏览", "当前事项", "诊断控制台", "关闭活动面板", "关闭", "另有 %d 项任务", "任务图标", "取消", "最近浏览", "暂无最近浏览", "浏览类型图标", "应用更新"} {
		labels[key] = localize(c.Locale(), key)
	}
	f.model = activityview.New(v, rows, recentRows, icons, labels)
	return f
}
func (a *App) activityFrameCurrent(f activityFrame) bool {
	if a.closing || a.commandRun() != f.run || a.activity.panelRevision != f.panel || a.activity.open != f.open || a.current() != f.source {
		return false
	}
	return f.source == nil || f.source.commandEpoch == f.epoch && a.repositoryCommandKey(f.source) == f.sourceKey
}
func (a *App) consumeActivityActions(f activityFrame, actions []activityui.Action) error {
	for _, action := range actions {
		if !a.activityFrameCurrent(f) {
			return fmt.Errorf("活动面板目标已变化，请重新选择")
		}
		switch action.Kind {
		case activityui.PanelVisibility:
			a.submitActivityPanel("button", activityPanelRequest{Visible: uiBool(action.Visible)})
		case activityui.OpenDiagnostics:
			a.invokeCommand("diagnostics.open", "button", uiCommandArgs{})
		case activityui.CancelJob:
			request, ok := f.jobs[action.Key]
			if !ok {
				return fmt.Errorf("活动任务已变化")
			}
			current := false
			for _, job := range a.activityJobs() {
				if job.Identity == action.Key {
					current = true
					break
				}
			}
			if !current {
				return fmt.Errorf("活动任务已变化")
			}
			a.cancelTaskFromUI(&request)
		case activityui.OpenRecent:
			recent, ok := f.recents[action.Key]
			if !ok || recent.Disabled != "" {
				return fmt.Errorf("最近浏览目标已变化")
			}
			candidate := recent.candidate
			result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: recent.Command, Arguments: commandArguments(recent.Arguments), Source: "button", candidate: &candidate})
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
		case activityui.ActivateUpdate:
			a.invokeCommand(f.updateID, "button", f.updateArgs)
		default:
			return fmt.Errorf("未知活动面板语义事件")
		}
	}
	return nil
}
func (a *App) activityButton(c *ui.Context, width float32, keepName bool) {
	if a.activity.view == nil {
		a.activity.view = activityui.New()
	}
	frame := a.activityProjection(c, a.activityJobs())
	actions := a.activity.view.Button(c, frame.model, width, keepName)
	if err := a.consumeActivityActions(frame, actions); err != nil {
		a.error = err.Error()
	}
}
func (a *App) activityPanel(c *ui.Context, jobs []UIActivityJob) {
	if a.activity.view == nil {
		a.activity.view = activityui.New()
	}
	frame := a.activityProjection(c, jobs)
	actions := a.activity.view.Panel(c, frame.model)
	if err := a.consumeActivityActions(frame, actions); err != nil {
		a.error = err.Error()
	}
}

// Opaque native component identity includes the actual runtime owner, not just
// a saved page ID or a list row. It is never persisted or given back as authority.
func (a *App) activityJobIdentity(ref commandJobRef) string {
	if ref.job == nil {
		return ""
	}
	epoch, instance := uint64(0), uint64(0)
	if ref.owner != nil {
		epoch = ref.owner.commandEpoch
	}
	if ref.page != nil {
		instance = ref.page.commandInstance
	}
	execution := ""
	if ref.job.command != nil && ref.job.command.execution != nil {
		execution = ref.job.command.execution.result.RequestID
	}
	return a.commandRun() + ":" + preferenceKey(struct {
		Slot, Name, Execution   string
		Epoch, Page, Generation uint64
	}{fmt.Sprintf("%p", ref.job), ref.name, execution, epoch, instance, ref.job.seq})
}
