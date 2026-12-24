package app

import (
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/about"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"
)

type aboutState struct {
	menuItem *mygo.MenuItem
	renderer *updatesui.Runtime
	state    about.State
}

type UIAboutState struct {
	HasReleaseNotes bool   `json:"hasReleaseNotes"`
	Token           string `json:"token,omitempty"`
}

func (a *App) aboutToken() string {
	return a.about.state.Token(a.commandRun())
}

func (a *App) aboutUIState() UIAboutState {
	return UIAboutState{HasReleaseNotes: a.about.state.HasNotes(), Token: a.aboutToken()}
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
		Open: a.about.state.Open(), Scene: token, Token: token, Width: 550,
		Title: a.tr("关于 xggit"), NotesTitle: a.tr("本版本更新说明"),
		Version: "xggit " + buildinfo.Version, BuildLabel: a.buildLabel(), LinkText: dialogLinkColor(a.theme),
		Notes:    a.about.state.Notes(),
		Project:  updatesview.Link{Kind: updatesview.OpenProject, Key: "repository", Label: "github.com/ppggff/xggit"},
		Releases: updatesview.Link{Kind: updatesview.OpenReleases, Key: "releases", Label: a.tr("全部发布记录")},
	}
	var lines []updatesview.Line
	if !a.about.state.HasNotes() {
		lines = append(lines, updatesview.Line{Section: updatesview.Status, Text: a.tr("此构建未附带发布说明"), Muted: true, Small: true})
	}
	if failure := a.about.state.Failure(); failure != "" {
		lines = append(lines, updatesview.Line{Section: updatesview.Errors, Text: failure, Danger: true})
	}
	return updatesview.New(values, lines, map[string]string{"关闭": a.tr("关闭"), "更新说明": a.tr("更新说明")})
}

func (a *App) aboutView(c *ui.Context) {
	if !a.about.state.Open() {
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
		if a.closing || !a.about.state.Open() || v.Token != a.aboutToken() || action.Scene != v.Scene || action.Token != v.Token {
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
			request.Arguments, _ = json.Marshal(about.LinkRequest{Target: action.Key, Token: v.Token})
		default:
			return
		}
		result := a.ExecuteUICommand(request)
		failure := ""
		if result.Error != nil {
			failure = result.Error.Message
		}
		a.about.state = a.about.state.WithFailure(failure)
		return
	}
}

// aboutHost gives the About package what its Host asks for.
type aboutHost struct{ featureHost }

func (h aboutHost) About() about.State              { return h.a.about.state }
func (h aboutHost) Browser() func(url string) error { return h.a.openExternal }
