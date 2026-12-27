package app

// Native mount. Mount the About window and route its menu and button reports to the active
// session.

import (
	"encoding/json"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/feature/about"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type aboutState struct {
	menuItem *mygo.MenuItem
	renderer *updatesui.Runtime
	state    about.State
}

func (a *App) aboutToken() string {
	return a.about.state.Token(a.commandRun())
}

func (a *App) aboutAppMenu() *mygo.MenuItem {
	a.about.menuItem = &mygo.MenuItem{Label: a.tr("关于 xggit"), Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
			a.win.Update(func() { a.invokeCommand("app.about", "menu", cmdexec.Empty{}) })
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

func (a *App) aboutProjection() updatesview.Snapshot {
	return a.about.state.View(a.commandRun(), colors.Link(a.colors.Theme()), a.tr)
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
			request.Arguments = cmdexec.EncodeArgs(aboutCloseInput{Panel: "about", ProjectionToken: v.Token})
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

type aboutCloseInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Panel           string `json:"panel,omitempty"`
}

func (a *App) setAboutWindow(open bool, session uint64) {
	a.about.state = a.about.state.WithOpen(open, session)
}

func (a *App) loadAbout(notes string) {
	a.about.state = about.New(notes)
}
