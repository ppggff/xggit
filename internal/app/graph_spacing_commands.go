package app

// Cross-feature coordination. Share lane spacing between the graph menu, history layout and
// saved workspace.

import (
	"fmt"
	"slices"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
)

// Application coordination. Persist the feature's change and rebase
// the settings editor only after that write has succeeded.
func (h *historyHost) LaneSpacing() int { return h.a.prefs.GraphLaneSpacing }
func (h *historyHost) SetSpacing(e *cmdexec.Execution, change history.Spacing) error {
	a := h.a
	before, spacing := change.Before(), change.After()
	v := &auxiliaryIntent{kind: history.SpacingSaved, changed: before != spacing}
	v.before, v.after = change.Targets()
	v.persist = func() error {
		next := a.prefs
		next.GraphLaneSpacing = spacing
		if err := a.persistPrefs(next); err != nil {
			return fmt.Errorf("%s: %w", a.tr("保存分支图间距失败"), err)
		}
		return nil
	}
	v.swap = func() {
		a.installGraphSpacing(spacing)
		if a.settings.State.Open() || a.themes.State.Returns() {
			a.rebaseSettingsSpacing(before, spacing)
		}
	}
	return a.publishAuxiliary(e, v)
}
func (a *App) graphSpacingValue(value string) (int, error) {
	return history.GraphSpacing(value, func(key string) string { return a.tr(key) })
}

func historyGraphSpacingMenu(f *historyFrame, current int) historyview.MenuItem {
	spacings := []int{historyview.MinGraphLaneSpacing, historyview.DefaultGraphLaneSpacing, 32, 40, historyview.MaxGraphLaneSpacing}
	if !slices.Contains(spacings, current) {
		spacings = append(spacings, current)
		slices.Sort(spacings)
	}
	item := func(label string, spacing int, disabled, checked bool) navigationview.MenuItem {
		args := spacingInput{Value: strconv.Itoa(spacing)}
		if f.plan.needsMenuPage("history.graph.spacing", "", commandInput{}) {
			args.Page = f.plan.page.ID()
		}
		return recordMenuItem(f.plan, label, "history.graph.spacing", args, disabled, checked)
	}
	var children []navigationview.MenuItem
	for _, spacing := range spacings {
		label := f.tr("%d 点")
		if spacing == historyview.DefaultGraphLaneSpacing {
			label = f.tr("%d 点（默认）")
		}
		children = append(children, item(fmt.Sprintf(label, spacing), spacing, false, spacing == current))
	}
	children = append(children, navigationview.MenuItem{Separator: true},
		item(f.tr("缩小 1 点"), current-1, current <= historyview.MinGraphLaneSpacing, false),
		item(f.tr("增大 1 点"), current+1, current >= historyview.MaxGraphLaneSpacing, false))
	items := historyMenuValues(children)
	items = append(items, historyview.MenuItem{Separator: true}, historyview.MenuItem{
		Key: historyview.GraphSpacingInputKey, Label: f.tr("自定义间距…"), InputValue: strconv.Itoa(current),
	})
	return historyview.MenuItem{Label: f.tr("分支图间距"), Children: items}
}

type spacingInput struct {
	cmdexec.Empty
	Value string `json:"value,omitempty"`
	Page  string `json:"page,omitempty"`
}
