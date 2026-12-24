package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
)

const graphSpacingSaved = "settings.graph.spacing.saved"

func (a *App) resolveGraphSpacing(args cmdexec.Args) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	spacing, err := a.graphSpacingValue(args.Value)
	if err != nil {
		return nil, err
	}
	before := historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing)
	v := &auxiliaryIntent{kind: graphSpacingSaved, changed: before != spacing}
	feature.PanelFact.Set(&v.before, &feature.PanelSummary{Panel: "history-graph", Key: strconv.Itoa(before)})
	feature.PanelFact.Set(&v.after, &feature.PanelSummary{Panel: "history-graph", Key: strconv.Itoa(spacing)})
	v.validate = func() error {
		if historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing) != before {
			return fmt.Errorf("%s", a.tr("分支图间距已变化，请重新选择"))
		}
		return nil
	}
	v.persist = func() error {
		next := a.prefs
		next.GraphLaneSpacing = spacing
		if err := a.persistPrefs(next); err != nil {
			return fmt.Errorf("%s: %w", a.tr("保存分支图间距失败"), err)
		}
		return nil
	}
	v.swap = func() {
		a.prefs.GraphLaneSpacing = spacing
		a.rebaseGraphSpacingDraft(before, spacing)
	}
	return v, nil
}

func (a *App) graphSpacingValue(value string) (int, error) {
	spacing, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || spacing < historyview.MinGraphLaneSpacing || spacing > historyview.MaxGraphLaneSpacing {
		return 0, fmt.Errorf(a.tr("分支图间距必须是 %d–%d 点之间的整数"), historyview.MinGraphLaneSpacing, historyview.MaxGraphLaneSpacing)
	}
	return spacing, nil
}

func (a *App) applyGraphSpacing(e *cmdexec.Execution) error {
	if err := e.Kernel.RequireEffects(graphSpacingSaved); err != nil {
		return err
	}
	return a.publishAuxiliary(e, auxiliaryOf(e))
}

func (a *App) rebaseGraphSpacingDraft(before, spacing int) {
	if !a.settings && !(a.themeEditor.Open && a.themeEditor.ReturnSettings) {
		return
	}
	if a.settingsDraft.GraphLaneSpacing != before {
		return
	}
	key, _, lo, hi, _ := a.settingsNumberSpec("graphLaneSpacing", a.settingsDraft)
	number := a.numberDrafts[key]
	if number != nil && number.Initialized && (!number.Valid || number.Draft != strconv.Itoa(before)) {
		return
	}
	a.settingsDraft.GraphLaneSpacing = spacing
	if number != nil {
		number.NumberDraft = settingsNumberDefault(float64(spacing), lo, hi).NumberDraft
	}
}

func historyGraphSpacingMenu(f *historyFrame, current int) historyview.MenuItem {
	spacings := []int{historyview.MinGraphLaneSpacing, historyview.DefaultGraphLaneSpacing, 32, 40, historyview.MaxGraphLaneSpacing}
	if !slices.Contains(spacings, current) {
		spacings = append(spacings, current)
		slices.Sort(spacings)
	}
	item := func(label string, spacing int, disabled, checked bool) navigationview.MenuItem {
		return f.plan.item(label, "history.graph.spacing", cmdexec.Args{Value: strconv.Itoa(spacing)}, disabled, checked)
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
