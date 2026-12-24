package app

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

const interfaceZoomSaved = "settings.interface.zoom.saved"

var interfaceZoomLevels = []int{75, 80, 90, 100, 110, 125, 150, 175, 200}

func interfaceZoom(percent int) int {
	if slices.Contains(interfaceZoomLevels, percent) {
		return percent
	}
	return 100
}

func (a *App) resolveInterfaceZoom(args cmdexec.Args) (*auxiliaryIntent, error) {
	before := interfaceZoom(a.prefs.InterfaceZoom)
	index := slices.Index(interfaceZoomLevels, before)
	var after int
	switch args.Direction {
	case "in":
		after = interfaceZoomLevels[min(index+1, len(interfaceZoomLevels)-1)]
	case "out":
		after = interfaceZoomLevels[max(index-1, 0)]
	case "reset":
		after = 100
	default:
		return nil, fmt.Errorf("无效的界面缩放操作")
	}
	intent := &auxiliaryIntent{kind: interfaceZoomSaved, changed: before != after}
	feature.PanelFact.Set(&intent.before, &feature.PanelSummary{Panel: "interface-zoom", Key: strconv.Itoa(before)})
	feature.PanelFact.Set(&intent.after, &feature.PanelSummary{Panel: "interface-zoom", Key: strconv.Itoa(after)})
	intent.validate = func() error {
		if a.closing || interfaceZoom(a.prefs.InterfaceZoom) != before {
			return fmt.Errorf("界面缩放已变化，请重试")
		}
		return nil
	}
	intent.persist = func() error {
		next := a.prefs
		next.InterfaceZoom = after
		return a.persistPrefs(next)
	}
	intent.swap = func() { a.prefs.InterfaceZoom = after }
	return intent, nil
}

func (a *App) applyInterfaceZoom(e *cmdexec.Execution) error {
	if err := e.Kernel.RequireEffects(interfaceZoomSaved); err != nil {
		return err
	}
	return a.publishAuxiliary(e, auxiliaryOf(e))
}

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
