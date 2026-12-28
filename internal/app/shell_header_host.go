package app

// Native mount. Present the repository roster and consume header actions for the displayed
// window.

import (
	"fmt"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/theme"
	"xggit/internal/shellui"
	"xggit/internal/shellview"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type shellHeaderFrame struct {
	scene, token, locale string
	owner                *session
	model                shellview.Header
	requests             map[string]UICommandRequest
}

func (a *App) shellScene() string { return "shell:" + a.commandRun() }
func (a *App) shellRoster() string {
	rows := []any{}
	for _, s := range a.sessions.All() {
		rows = append(rows, []any{fmt.Sprintf("%p", s), s.commandEpoch, a.repositoryCommandKey(s), repoName(s)})
	}
	return cmdkernel.Key(rows)
}
func (a *App) shellHeaderToken(themes []theme.Listed) string {
	active := ""
	detailsAvailable, detailsHidden := false, false
	if s := a.current(); s != nil {
		active = fmt.Sprintf("%p:%d:%d", s, s.commandEpoch, s.pages.Selection())
		if p := s.current(); p != nil {
			detailsAvailable, detailsHidden = !s.unavailable.Present() && detailsPanelAvailable(p), p.info.Hidden()
		}
	}
	var catalogRevision uint64
	if a.catalog.Store() != nil {
		catalogRevision = a.catalog.Store().Revision()
	}
	return cmdkernel.Key([]any{a.shellScene(), a.shellRoster(), a.sessions.Selection(), active, detailsAvailable, detailsHidden, a.prefs.Sidebar, a.prefs.SidebarHidden, a.maximizedDetail() != nil, a.prefs.ToolbarSlots, a.prefs.ToolbarOrder, a.prefs.ToolbarUsage, a.workspacePanelOpen(), a.prefs.Theme, a.themes.State.Open(), a.prefs.Language, themes, fmt.Sprintf("%p", a.catalog.Store()), catalogRevision, a.catalogChangeDisabled()})
}
func (a *App) projectShellHeader(c *ui.Context, width float32) shellHeaderFrame {
	themes := a.themeList(c.Locale())
	f := shellHeaderFrame{scene: a.shellScene(), token: a.shellHeaderToken(themes), locale: c.Locale(), owner: a.current(), requests: map[string]UICommandRequest{}}
	paint := a.paint(c)
	control := func(label, icon, id string, args shellHeaderInput, disabled bool) shellview.Control {
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		key := id + ":" + argumentKey
		if !disabled {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
		}
		color := paint.Control(icon)
		return shellview.Control{Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon, Color: color, Disabled: disabled}
	}
	v := shellview.HeaderValues{Scene: f.scene, Token: f.token, Roster: a.shellRoster(), Width: width, Sidebar: a.prefs.Sidebar, SidebarHidden: a.sidebarHidden(), HasRepository: a.sessions.Len() > 0, Background: a.colors.Region(c.Theme(), "toolbar"), SidebarBackground: a.colors.Region(c.Theme(), "sidebar"), MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border")}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "chrome", "", 0)
	repos := []shellview.Repository{}
	repoLabels := repositoryLabels(a.sessions)
	for _, s := range a.sessions.All() {
		key := fmt.Sprintf("%p:%d", s, s.commandEpoch)
		label := "关闭当前仓库"
		if s != a.current() {
			label = "关闭仓库"
		}
		closing := control(label, "close", "repo.close", shellHeaderInput{Address: cmdexec.Address{Repository: a.repositoryCommandKey(s)}}, false)
		activate := control("", "", "repo.activate", shellHeaderInput{Address: cmdexec.Address{Repository: a.repositoryCommandKey(s)}}, false)
		repos = append(repos, shellview.Repository{Key: key, Title: repoLabels[s], Location: s.repo.Location(), Activate: activate.Key, Close: closing})
		if s == a.current() {
			v.Active = key
		}
	}
	if p := a.maximizedDetail(); p != nil {
		v.Toggle = control("还原布局", "restore-detail", "layout.detail", shellHeaderInput{Address: a.pageCommandArguments(f.owner, p), Expanded: cmdexec.Bool(false)}, false)
	} else {
		label := "收起侧栏"
		if a.prefs.SidebarHidden {
			label = "显示侧栏"
		}
		v.Toggle = control(label, "panel", "layout.panel", shellHeaderInput{Panel: "sidebar", Visible: cmdexec.Bool(a.prefs.SidebarHidden)}, false)
	}
	closeArgs := shellHeaderInput{}
	if f.owner != nil {
		closeArgs.Repository = a.repositoryCommandKey(f.owner)
	}
	v.Close = control("关闭当前仓库", "close", "repo.close", closeArgs, f.owner == nil)
	v.Open = control("打开", "plus", "repo.open", shellHeaderInput{}, false)
	v.Open.Tooltip = tr(c, "打开仓库 · ⌘O")
	newRepository := v.Open
	newRepository.Label = tr(c, "新增…")
	openMenu := []shellview.MenuItem{{Control: newRepository}}
	if a.catalog.Store() != nil {
		catalog := a.catalog.Store().Snapshot()
		entries := a.catalog.Home()
		names := make(map[string]int, len(entries))
		for _, entry := range entries {
			names[entry.Label()]++
		}
		disabled := a.catalogChangeDisabled() != ""
		for _, entry := range entries {
			item := control("", "", "catalog.activate", shellHeaderInput{Address: cmdexec.Address{Repository: entry.DefaultSourceID}}, disabled)
			item.Label = entry.Label()
			if names[item.Label] > 1 {
				item.Label += " · " + catalog.SourceDisplay(entry.Sources[entry.DefaultSourceID])
			}
			openMenu = append(openMenu, shellview.MenuItem{Control: item})
		}
	}
	v.Navigate = control("快速跳转", "search", "navigation.open", shellHeaderInput{}, false)
	v.Navigate.Tooltip = tr(c, "快速跳转 · ⌘K")
	detailLabel, detailArgs, detailEnabled := "收起详情", shellHeaderInput{Panel: "details"}, false
	if f.owner != nil && f.owner.current() != nil {
		p := f.owner.current()
		detailEnabled = !f.owner.unavailable.Present() && detailsPanelAvailable(p)
		detailArgs.Repository, detailArgs.Page = a.repositoryCommandKey(f.owner), p.ID()
		detailArgs.Visible = cmdexec.Bool(p.info.Hidden())
		if p.info.Hidden() {
			detailLabel = "显示详情"
		}
	}
	v.Details = control(detailLabel, "detail", "layout.panel", detailArgs, !detailEnabled)
	v.Menu = shellview.Control{Key: "app-menu", Label: tr(c, "应用菜单"), Tooltip: tr(c, "应用菜单"), Icon: "more", Color: paint.Control("more")}
	order := []shellview.Order{}
	for _, item := range settings.Fixed(a.prefs.Values) {
		order = append(order, shellview.Order{ID: item.ID, Recent: item.Recent})
	}
	toolbar := []shellview.Toolbar{}
	for _, item := range settings.Openers() {
		d, _ := findCommand(item.ID)
		disabled := a.commandDisabled(d)
		b := control("", item.Icon, item.ID, shellHeaderInput{}, disabled != "")
		b.Label = tr(c, "快捷入口") + " · " + tr(c, item.Title)
		b.Tooltip = tr(c, item.Title)
		if disabled != "" {
			b.Tooltip += "\n" + disabled
		}
		toolbar = append(toolbar, shellview.Toolbar{ID: item.ID, Control: b})
	}
	menu := []shellview.MenuItem{}
	themeMenu := tr(c, "主题")
	for _, theme := range themes {
		item := control("", "", "theme.select", shellHeaderInput{Target: theme.ID}, false)
		item.Label, item.Tooltip = theme.Name, theme.Name
		menu = append(menu, shellview.MenuItem{Control: item, Submenu: themeMenu, Checked: a.prefs.Theme == theme.ID})
	}
	if f.owner != nil && !f.owner.unavailable.Present() && f.owner.current() != nil && workspace.SupportsLayout(f.owner.current().Kind()) {
		args := shellHeaderInput{Address: a.pageCommandArguments(f.owner, f.owner.current())}
		menu = append(menu, shellview.MenuItem{Control: control("恢复此类标签的默认布局", "", "layout.reset", args, false)})
	}
	menu = append(menu, shellview.MenuItem{Separator: true})
	if recent := settings.Latest(a.prefs.Values); len(recent) > 0 {
		menu = append(menu, shellview.MenuItem{Control: shellview.Control{Label: tr(c, "最近使用"), Disabled: true}})
		for _, item := range recent {
			d, _ := findCommand(item.ID)
			menu = append(menu, shellview.MenuItem{Control: control(item.Title, "", item.ID, shellHeaderInput{}, a.commandDisabled(d) != "")})
		}
		menu = append(menu, shellview.MenuItem{Separator: true}, shellview.MenuItem{Control: shellview.Control{Label: tr(c, "全部功能"), Disabled: true}})
	}
	for _, entry := range []struct{ label, id string }{{"仓库 Todo 与讨论", "todo.open"}, {"仓库管理", "catalog.open"}, {"打开 SSH 仓库…", "repo.ssh.dialog"}, {"关闭当前仓库", "repo.close"}, {"", ""}, {"操作历史", "operations.open"}, {"诊断控制台", "diagnostics.open"}, {"命令与状态", "commands.open"}, {"命令库", "commands.library.open"}, {"", ""}, {"设置", "settings.open"}, {"版本与更新", "app.updates"}} {
		if entry.id == "" {
			menu = append(menu, shellview.MenuItem{Separator: true})
			continue
		}
		args := shellHeaderInput{}
		if entry.id == "todo.open" && f.owner != nil {
			args.Address = a.pageCommandArguments(f.owner, f.owner.current())
		}
		if entry.id == "repo.close" {
			args = closeArgs
		}
		menu = append(menu, shellview.MenuItem{Control: control(entry.label, "", entry.id, args, (entry.id == "repo.close" || entry.id == "todo.open") && f.owner == nil)})
	}
	icons := []shellview.Icon{}
	for _, name := range []string{"panel", "restore-detail", "close", "plus", "search", "more", "folder", "diagnostics", "gear", "recent", "toc", "remote", "export", "detail"} {
		icons = append(icons, shellview.Icon{Name: name, SVG: appIcons[name]})
	}
	labels := []shellview.Label{}
	for _, entry := range []struct{ key, text string }{{"title", "仓库与应用工具栏"}, {"seam", "侧栏标题分隔线"}, {"recent", "最近使用"}} {
		labels = append(labels, shellview.Label{Key: entry.key, Text: tr(c, entry.text)})
	}
	f.model = shellview.NewHeader(v, repos, order, toolbar, openMenu, menu, icons, labels)
	return f
}
func (a *App) consumeShellHeader(f shellHeaderFrame, report shellui.Report) error {
	if a.closing || a.current() != f.owner || f.scene != a.shellScene() || f.token != a.shellHeaderToken(a.themeList(f.locale)) || report.Scene != f.scene || report.Token != f.token {
		return fmt.Errorf("原仓库标题栏场景已变化")
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.Token != f.token || action.Source != "button" && action.Source != "menu" || a.current() != f.owner || f.token != a.shellHeaderToken(a.themeList(f.locale)) {
			return fmt.Errorf("原标题栏意图已失效")
		}
		request, ok := f.requests[action.Key]
		if !ok {
			return fmt.Errorf("标题栏控件缺少正式命令")
		}
		request.Source = action.Source
		if result := a.ExecuteUICommand(request); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
func (a *App) titleBarView(c *ui.Context, width float32) {
	if a.shellUI == nil {
		a.shellUI = shellui.New()
	}
	f := a.projectShellHeader(c, width)
	slots, report := a.shellUI.RenderHeader(c, f.model)
	slots.Activity.Children(func() { a.activityButton(c, slots.ActivityWidth, slots.KeepActivityName) })
	if len(report.Actions) > 0 {
		if err := a.consumeShellHeader(f, report); err != nil {
			a.reportError(err.Error())
		}
	}
}

type shellHeaderInput struct {
	cmdexec.Address
	Target   string `json:"target,omitempty"`
	Panel    string `json:"panel,omitempty"`
	Visible  *bool  `json:"visible,omitempty"`
	Expanded *bool  `json:"expanded,omitempty"`
}
