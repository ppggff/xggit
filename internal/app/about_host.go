package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"
)

const aboutRepositoryURL = "https://github.com/ppggff/xggit"

type aboutState struct {
	menuItem    *mygo.MenuItem
	renderer    *updatesui.Runtime
	notes       string
	actionError string
	session     uint64
	open        bool
}

type UIAboutState struct {
	HasReleaseNotes bool   `json:"hasReleaseNotes"`
	Token           string `json:"token,omitempty"`
}

func (a *App) aboutToken() string {
	if !a.about.open {
		return ""
	}
	return fmt.Sprintf("about:%s:%d", a.commandRun(), a.about.session)
}

func (a *App) aboutUIState() UIAboutState {
	return UIAboutState{HasReleaseNotes: strings.TrimSpace(a.about.notes) != "", Token: a.aboutToken()}
}

func (a *App) aboutAppMenu() *mygo.MenuItem {
	a.about.menuItem = &mygo.MenuItem{Label: a.tr("关于 xggit"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
			a.win.Update(func() { a.invokeCommand("app.about", "menu", cmdexec.Args{}) })
		}
	}}
	return &mygo.MenuItem{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
		a.about.menuItem,
		mygo.Separator(),
		{Role: mygo.RoleServices},
		mygo.Separator(),
		{Role: mygo.RoleHide},
		{Role: mygo.RoleHideOthers},
		{Role: mygo.RoleUnhide},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	}}
}

func (a *App) buildLabel() string {
	channel := buildinfo.Channel
	switch channel {
	case "stable":
		channel = a.tr("稳定版")
	case "beta":
		channel = a.tr("测试版")
	case "test":
		channel = a.tr("验收版")
	case "development":
		channel = a.tr("开发版")
	}
	return fmt.Sprintf("%s %s · %s", a.tr("构建"), buildinfo.Build, channel)
}

func (a *App) aboutProjection() updatesview.Snapshot {
	token := a.aboutToken()
	values := updatesview.Values{
		Open: a.about.open, Scene: token, Token: token, Width: 550,
		Title: a.tr("关于 xggit"), NotesTitle: a.tr("本版本更新说明"),
		Version: "xggit " + buildinfo.Version, BuildLabel: a.buildLabel(), LinkText: dialogLinkColor(a.theme),
		Notes:    a.about.notes,
		Project:  updatesview.Link{Kind: updatesview.OpenProject, Key: "repository", Label: "github.com/ppggff/xggit"},
		Releases: updatesview.Link{Kind: updatesview.OpenReleases, Key: "releases", Label: a.tr("全部发布记录")},
	}
	var lines []updatesview.Line
	if strings.TrimSpace(values.Notes) == "" {
		lines = append(lines, updatesview.Line{Section: updatesview.Status, Text: a.tr("此构建未附带发布说明"), Muted: true, Small: true})
	}
	if a.about.actionError != "" {
		lines = append(lines, updatesview.Line{Section: updatesview.Errors, Text: a.about.actionError, Danger: true})
	}
	return updatesview.New(values, lines, map[string]string{"关闭": a.tr("关闭"), "更新说明": a.tr("更新说明")})
}

func (a *App) aboutView(c *ui.Context) {
	if !a.about.open {
		return
	}
	if a.about.renderer == nil {
		a.about.renderer = updatesui.New()
	}
	frame := a.aboutProjection()
	a.consumeAboutActions(frame, a.about.renderer.Render(c, frame))
}

func (a *App) consumeAboutActions(frame updatesview.Snapshot, actions []updatesui.Action) {
	v := frame.Values()
	for _, action := range actions {
		if a.closing || !a.about.open || v.Token != a.aboutToken() || action.Scene != v.Scene || action.Token != v.Token {
			return
		}
		request := UICommandRequest{Version: UICommandSchema, Source: action.Source}
		switch {
		case action.Kind == updatesview.Close && (action.Source == "button" || action.Source == "internal"):
			request.ID = "panel.close"
			request.Arguments = cmdexec.EncodeArgs(cmdexec.Args{Panel: "about", ProjectionToken: v.Token})
		case action.Source == "link" && ((action.Kind == v.Project.Kind && action.Key == v.Project.Key) ||
			(action.Kind == v.Releases.Kind && action.Key == v.Releases.Key)):
			request.ID = "about.link"
			request.Arguments = cmdexec.EncodeArgs(cmdexec.Args{Target: action.Key, ProjectionToken: v.Token})
		default:
			return
		}
		result := a.ExecuteUICommand(request)
		a.about.actionError = ""
		if result.Error != nil {
			a.about.actionError = result.Error.Message
		}
		return
	}
}

type aboutLinkIntent struct {
	token string
	url   string
}

func (a *App) resolveAboutLink(args cmdexec.Args) (*auxiliaryIntent, error) {
	token := a.aboutToken()
	if token == "" || (args.ProjectionToken != "" && args.ProjectionToken != token) {
		return nil, fmt.Errorf("%s", a.tr("原关于面板已变化"))
	}
	var url string
	switch args.Target {
	case "repository":
		url = aboutRepositoryURL
	case "releases":
		url = aboutRepositoryURL + "/releases"
	default:
		return nil, fmt.Errorf("%s", a.tr("未知的关于面板链接"))
	}
	panel := &auxiliarySummary{Panel: "about", Visible: true, Session: a.about.session, Selected: args.Target}
	target := cmdkernel.Target{Facts: cmdkernel.Facts{auxiliaryFact.Of(panel)}}
	return &auxiliaryIntent{after: target, aboutLink: &aboutLinkIntent{token: token, url: url}}, nil
}

func (a *App) applyAboutLink(e *cmdexec.Execution, v *aboutLinkIntent) error {
	if v == nil || a.closing || v.token != a.aboutToken() || !e.Kernel.CheckContext() {
		return fmt.Errorf("%s", a.tr("原关于面板已变化"))
	}
	const effect = "about.link.opened"
	if err := e.Kernel.RequireEffects(effect); err != nil {
		return err
	}
	if a.openExternal == nil {
		return fmt.Errorf("%s", a.tr("无法打开浏览器"))
	}
	if err := a.openExternal(v.url); err != nil {
		return fmt.Errorf("%s: %w", a.tr("无法打开浏览器"), err)
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: effect, After: auxiliaryOf(e).after}}, a.uiStateToken)
}
