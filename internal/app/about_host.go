package app

// Native mount. Mount the About window and route its menu and button reports to the active
// session.

import (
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
	if len(actions) == 0 || a.closing || !a.about.state.Open() {
		return
	}
	action := actions[0]
	command, ok := a.about.state.ResolveAction(a.commandRun(), frame.Values(), action)
	if !ok {
		return
	}
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: command.ID, Arguments: command.Arguments, Source: action.Source})
	a.about.state = a.about.state.AfterAction(result)
}

// aboutHost gives the About package what its Host asks for.
type aboutHost struct{ featureHost }

func (h aboutHost) About() about.State              { return h.a.about.state }
func (h aboutHost) Browser() func(url string) error { return h.a.openExternal }

func (a *App) setAboutWindow(open bool, session uint64) {
	a.about.state = a.about.state.WithOpen(open, session)
}

func (a *App) loadAbout(notes string) {
	a.about.state = about.New(notes)
}
