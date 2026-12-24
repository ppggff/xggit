package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/shellui"
	"xggit/internal/shellview"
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
func (a *App) shellHeaderToken(themes []themeSummary) string {
	active := ""
	detailsAvailable, detailsHidden := false, false
	if s := a.current(); s != nil {
		active = fmt.Sprintf("%p:%d:%d", s, s.commandEpoch, s.pages.Selection())
		if p := s.current(); p != nil {
			detailsAvailable, detailsHidden = s.unavailable == nil && detailsPanelAvailable(p), p.detailsHidden
		}
	}
	var catalogRevision uint64
	if a.catalog.store != nil {
		catalogRevision = a.catalog.store.Revision()
	}
	return cmdkernel.Key([]any{a.shellScene(), a.shellRoster(), a.sessions.Selection(), active, detailsAvailable, detailsHidden, a.prefs.Sidebar, a.prefs.SidebarHidden, a.maximizedDetail() != nil, a.prefs.ToolbarSlots, a.prefs.ToolbarOrder, a.prefs.ToolbarUsage, a.workspacePanelOpen(), a.prefs.Theme, a.themeEditor.Open, a.prefs.Language, themes, fmt.Sprintf("%p", a.catalog.store), catalogRevision, a.sharedProfileDisabled()})
}
func (a *App) projectShellHeader(c *ui.Context, width float32) shellHeaderFrame {
	themes := a.themeSummaries(c.Locale())
	f := shellHeaderFrame{scene: a.shellScene(), token: a.shellHeaderToken(themes), locale: c.Locale(), owner: a.current(), requests: map[string]UICommandRequest{}}
	control := func(label, icon, id string, args cmdexec.Args, disabled bool) shellview.Control {
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		key := id + ":" + argumentKey
		if !disabled {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
		}
		color := paletteIcon(c, icon, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		return shellview.Control{Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon, Color: color, Disabled: disabled}
	}
	v := shellview.HeaderValues{Scene: f.scene, Token: f.token, Roster: a.shellRoster(), Width: width, Sidebar: a.prefs.Sidebar, SidebarHidden: a.sidebarHidden(), HasRepository: a.sessions.Len() > 0, Background: a.customThemeRegion(c.Theme(), "toolbar"), SidebarBackground: a.customThemeRegion(c.Theme(), "sidebar"), MenuDecorated: widgetDecorated(c, "action.border", a), MenuBorder: paletteWidget(c, "action.border", a)}
	v.Font, v.FontSize = a.prefs.regionFont("chrome", "", 0)
	repos := []shellview.Repository{}
	repoLabels := repositoryLabels(a.sessions)
	for _, s := range a.sessions.All() {
		key := fmt.Sprintf("%p:%d", s, s.commandEpoch)
		label := "关闭当前仓库"
		if s != a.current() {
			label = "关闭仓库"
		}
		closing := control(label, "close", "repo.close", cmdexec.Args{Repository: a.repositoryCommandKey(s)}, false)
		activate := control("", "", "repo.activate", cmdexec.Args{Repository: a.repositoryCommandKey(s)}, false)
		repos = append(repos, shellview.Repository{Key: key, Title: repoLabels[s], Location: s.repo.Location(), Activate: activate.Key, Close: closing})
		if s == a.current() {
			v.Active = key
		}
	}
	if p := a.maximizedDetail(); p != nil {
		v.Toggle = control("还原布局", "restore-detail", "layout.detail", cmdexec.Args{Repository: a.repositoryCommandKey(f.owner), Page: p.id, Expanded: cmdexec.Bool(false)}, false)
	} else {
		label := "收起侧栏"
		if a.prefs.SidebarHidden {
			label = "显示侧栏"
		}
		v.Toggle = control(label, "panel", "layout.panel", cmdexec.Args{Panel: "sidebar", Visible: cmdexec.Bool(a.prefs.SidebarHidden)}, false)
	}
	closeArgs := cmdexec.Args{}
	if f.owner != nil {
		closeArgs.Repository = a.repositoryCommandKey(f.owner)
	}
	v.Close = control("关闭当前仓库", "close", "repo.close", closeArgs, f.owner == nil)
	v.Open = control("打开", "plus", "repo.open", cmdexec.Args{}, false)
	v.Open.Tooltip = tr(c, "打开仓库 · ⌘O")
	newRepository := v.Open
	newRepository.Label = tr(c, "新增…")
	openMenu := []shellview.MenuItem{{Control: newRepository}}
	if a.catalog.store != nil {
		catalog := a.catalog.store.Snapshot()
		entries := catalogEntriesFor(catalog, "", "normal")
		names := make(map[string]int, len(entries))
		for _, entry := range entries {
			names[catalogName(entry)]++
		}
		disabled := a.sharedProfileDisabled() != ""
		for _, entry := range entries {
			item := control("", "", "catalog.activate", cmdexec.Args{Repository: entry.DefaultSourceID}, disabled)
			item.Label = catalogName(entry)
			if names[item.Label] > 1 {
				item.Label += " · " + catalogSourceDisplay(catalog, entry.Sources[entry.DefaultSourceID])
			}
			openMenu = append(openMenu, shellview.MenuItem{Control: item})
		}
	}
	v.Navigate = control("快速跳转", "search", "navigation.open", cmdexec.Args{}, false)
	v.Navigate.Tooltip = tr(c, "快速跳转 · ⌘K")
	detailLabel, detailArgs, detailEnabled := "收起详情", cmdexec.Args{Panel: "details"}, false
	if f.owner != nil && f.owner.current() != nil {
		p := f.owner.current()
		detailEnabled = f.owner.unavailable == nil && detailsPanelAvailable(p)
		detailArgs.Repository, detailArgs.Page = a.repositoryCommandKey(f.owner), p.id
		detailArgs.Visible = cmdexec.Bool(p.detailsHidden)
		if p.detailsHidden {
			detailLabel = "显示详情"
		}
	}
	v.Details = control(detailLabel, "detail", "layout.panel", detailArgs, !detailEnabled)
	v.Menu = shellview.Control{Key: "app-menu", Label: tr(c, "应用菜单"), Tooltip: tr(c, "应用菜单"), Icon: "more", Color: paletteIcon(c, "more", a)}
	if widgetDecorated(c, "icon", a) {
		v.Menu.Color = paletteWidget(c, "icon", a)
	}
	order := []shellview.Order{}
	for _, item := range a.fixedToolbarActions() {
		order = append(order, shellview.Order{ID: item.ID, Recent: item.Recent})
	}
	toolbar := []shellview.Toolbar{}
	for _, item := range toolbarPool {
		d, _ := findCommand(item.ID)
		disabled := a.commandDisabled(d)
		b := control("", item.Icon, item.ID, cmdexec.Args{}, disabled != "")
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
		item := control("", "", "theme.select", cmdexec.Args{Target: theme.ID}, false)
		item.Label, item.Tooltip = theme.Name, theme.Name
		menu = append(menu, shellview.MenuItem{Control: item, Submenu: themeMenu, Checked: a.prefs.Theme == theme.ID})
	}
	if f.owner != nil && f.owner.unavailable == nil && supportsTabLayout(f.owner.current()) {
		args := a.pageCommandArguments(f.owner, f.owner.current())
		menu = append(menu, shellview.MenuItem{Control: control("恢复此类标签的默认布局", "", "layout.reset", args, false)})
	}
	menu = append(menu, shellview.MenuItem{Separator: true})
	if recent := a.recentToolbarActions(); len(recent) > 0 {
		menu = append(menu, shellview.MenuItem{Control: shellview.Control{Label: tr(c, "最近使用"), Disabled: true}})
		for _, item := range recent {
			d, _ := findCommand(item.ID)
			menu = append(menu, shellview.MenuItem{Control: control(item.Title, "", item.ID, cmdexec.Args{}, a.commandDisabled(d) != "")})
		}
		menu = append(menu, shellview.MenuItem{Separator: true}, shellview.MenuItem{Control: shellview.Control{Label: tr(c, "全部功能"), Disabled: true}})
	}
	for _, entry := range []struct{ label, id string }{{"仓库 Todo 与讨论", "todo.open"}, {"仓库管理", "catalog.open"}, {"打开 SSH 仓库…", "repo.ssh.dialog"}, {"关闭当前仓库", "repo.close"}, {"", ""}, {"操作历史", "operations.open"}, {"诊断控制台", "diagnostics.open"}, {"命令与状态", "commands.open"}, {"命令库", "commands.library.open"}, {"", ""}, {"设置", "settings.open"}, {"版本与更新", "app.updates"}} {
		if entry.id == "" {
			menu = append(menu, shellview.MenuItem{Separator: true})
			continue
		}
		args := cmdexec.Args{}
		if entry.id == "todo.open" && f.owner != nil {
			args = a.pageCommandArguments(f.owner, f.owner.current())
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
	if a.closing || a.current() != f.owner || f.scene != a.shellScene() || f.token != a.shellHeaderToken(a.themeSummaries(f.locale)) || report.Scene != f.scene || report.Token != f.token {
		return fmt.Errorf("原仓库标题栏场景已变化")
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.Token != f.token || action.Source != "button" && action.Source != "menu" || a.current() != f.owner || f.token != a.shellHeaderToken(a.themeSummaries(f.locale)) {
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
			a.error = err.Error()
		}
	}
}
