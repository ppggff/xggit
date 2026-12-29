package app

// Cross-feature coordination. Share lane spacing between the graph menu, history layout and
// saved workspace.

import (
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
	v := &auxiliaryIntent{kind: history.SpacingSaved, changed: change.NeedsWrite()}
	v.before, v.after = change.Targets()
	v.persist = func() error {
		return change.Persist(func(value int) error { next := a.prefs; next.GraphLaneSpacing = value; return a.persistPrefs(next) }, a.tr)
	}
	v.swap = func() {
		a.installGraphSpacing(spacing)
		if a.settings.State.Open() || a.themes.State.Returns() {
			a.rebaseSettingsSpacing(before, spacing)
		}
	}
	return a.publishAuxiliary(e, v)
}

func historyGraphSpacingMenu(f *historyFrame, current int) historyview.MenuItem {
	return history.SpacingMenu(current, f.tr, func(label string, spacing int, disabled, checked bool) navigationview.MenuItem {
		args := spacingInput{Value: strconv.Itoa(spacing)}
		if f.plan.menuPage().Needs("history.graph.spacing", "", "", "") {
			args.Page = f.plan.page.ID()
		}
		return recordMenuItem(f.plan, label, "history.graph.spacing", args, disabled, checked)
	})
}

type spacingInput struct {
	cmdexec.Empty
	Value string `json:"value,omitempty"`
	Page  string `json:"page,omitempty"`
}
