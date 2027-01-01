package app

// Native mount. Present the repository roster and consume header actions for the displayed
// window.

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/presentation"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/workspace"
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
	return a.shellHeaderIdentity(themes, a.shellRoster())
}
func (a *App) shellHeaderIdentity(themes []theme.Listed, roster string) string {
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
	return cmdkernel.Key([]any{a.shellScene(), roster, a.sessions.Selection(), active, detailsAvailable, detailsHidden, a.prefs.Sidebar, a.prefs.SidebarHidden, a.maximizedDetail() != nil, a.prefs.ToolbarSlots, a.prefs.ToolbarOrder, a.prefs.ToolbarUsage, a.workspacePanelOpen(), a.prefs.Theme, a.themes.State.Open(), a.prefs.Language, themes, fmt.Sprintf("%p", a.catalog.Store()), catalogRevision, a.catalogChangeDisabled()})
}
func (a *App) projectShellHeader(c *ui.Context, width float32) shellHeaderFrame {
	themes, roster := a.themeList(c.Locale()), a.shellRoster()
	f := shellHeaderFrame{scene: a.shellScene(), token: a.shellHeaderIdentity(themes, roster), locale: c.Locale(), owner: a.current(), requests: map[string]UICommandRequest{}}
	paint := a.paint(c)
	v := shellview.HeaderValues{Scene: f.scene, Token: f.token, Roster: roster, Width: width, Sidebar: a.prefs.Sidebar, SidebarHidden: a.sidebarHidden(), HasRepository: a.sessions.Len() > 0, Background: a.colors.Region(c.Theme(), "toolbar"), SidebarBackground: a.colors.Region(c.Theme(), "sidebar"), MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border")}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "chrome", "", 0)

	header := presentation.Header{
		Values: v, HasOwner: f.owner != nil, SidebarCollapsed: a.prefs.SidebarHidden, Maximized: a.maximizedDetail() != nil,
		Text: func(key string) string { return tr(c, key) }, Color: paint.Control, SVG: func(name string) *ui.SVG { return appIcons[name] },
		Bind: func(key, id string, args []byte) {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: "button"}
		},
	}
	if s := f.owner; s != nil {
		header.Current.Repository = a.repositoryCommandKey(s)
		if p := s.current(); p != nil {
			header.Current.Page = p.ID()
			header.HasPage, header.DetailsHidden = true, p.info.Hidden()
			header.CanReset = !s.unavailable.Present() && workspace.SupportsLayout(p.Kind())
			header.CanToggleDetails = !s.unavailable.Present() && detailsPanelAvailable(p)
		}
	}
	labels := repositoryLabels(a.sessions)
	for _, s := range a.sessions.All() {
		header.Repository(fmt.Sprintf("%p:%d", s, s.commandEpoch), labels[s], s.repo.Location(), a.repositoryCommandKey(s), s == f.owner)
	}
	if a.catalog.Store() != nil {
		disabled := a.catalogChangeDisabled() != ""
		a.catalog.OpenChoices(func(source, label string) { header.Source(source, label, disabled) })
	}
	values := a.prefs.Values()
	for _, item := range settings.Fixed(values) {
		header.Position(item.ID, item.Recent)
	}
	for _, item := range settings.Openers() {
		d := commandSummaryFor(item.ID)
		header.ToolbarButton(item.ID, item.Icon, item.Title, a.summaryDisabled(d, commandInput{}))
	}
	for _, item := range themes {
		header.Theme(item.ID, item.Name, a.prefs.Theme == item.ID)
	}
	for _, item := range settings.Latest(values) {
		d := commandSummaryFor(item.ID)
		header.Recent(item.ID, item.Title, a.summaryDisabled(d, commandInput{}) != "")
	}
	f.model = header.Build()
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
