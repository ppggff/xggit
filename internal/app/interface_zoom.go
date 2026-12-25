package app

import (
	"xggit/internal/cmdexec"

	"github.com/egoist/mygo"
)

func (a *App) interfaceViewMenu() *mygo.MenuItem {
	item := func(label, direction string, role mygo.MenuRole) *mygo.MenuItem {
		return &mygo.MenuItem{Label: a.tr(label), Role: role, Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if a.win != nil {
				a.win.Update(func() { a.invokeCommand("interface.zoom", "menu", cmdexec.Args{Direction: direction}) })
			}
		}}
	}
	return &mygo.MenuItem{Label: a.tr("视图"), Submenu: []*mygo.MenuItem{
		item("放大界面", "in", mygo.RoleZoomIn),
		item("缩小界面", "out", mygo.RoleZoomOut),
		item("恢复 100% 缩放", "reset", mygo.RoleResetZoom),
	}}
}
