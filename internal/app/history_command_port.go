package app

// Native mount. Translate native history events into requests on the original frame and
// verify their receipts.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/historycommand"
	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/operation"
	"xggit/internal/refname"
)

// Only the host sees the original live repository and page pointers.
func (frame historyFrame) proofSource() string {
	return fmt.Sprintf("%s:%p:%d:%p:%d:%s", frame.run, frame.owner, frame.epoch, frame.page, frame.instance, frame.scene)
}
func (b *historyCommandBridge) menuResult(result historycommand.Result) historycommand.Result {
	return b.app.historyProofs.SignMenu(b.frame.proofSource(), result)
}
func (b *historyCommandBridge) finishSelection(intent historyview.Selection, result historycommand.SelectionResult) historycommand.SelectionResult {
	result = b.app.historyProofs.Selection(b.frame.proofSource(), intent, result)
	if intent.Sequence != 0 {
		b.selections[intent.Sequence] = result
	}
	return result
}

type historyCommandBridge struct {
	app        *App
	frame      historyFrame
	expected   string
	selections map[uint64]historycommand.SelectionResult
	scopes     map[string]history.MenuScope
}

func (a *App) historyFrameValid(frame historyFrame) bool {
	return !a.closing && a.current() == frame.owner && frame.owner != nil && frame.owner.commandEpoch == frame.epoch && frame.owner.current() == frame.page && frame.page != nil && frame.page.commandInstance == frame.instance && a.commandRun() == frame.run && a.historyScene(frame.owner, frame.page) == frame.scene
}
func (a *App) bindHistoryCommands(frame historyFrame) (*historyCommandBridge, historycommand.Client) {
	bridge := &historyCommandBridge{app: a, frame: frame, expected: frame.token, selections: map[uint64]historycommand.SelectionResult{}, scopes: map[string]history.MenuScope{}}
	return bridge, historycommand.Bind(bridge.selectIntent, bridge.describeMenu, bridge.chooseMenu)
}
func (b *historyCommandBridge) valid() bool {
	return b.app.historyFrameValid(b.frame) && b.app.historyFrameToken(b.frame.owner, b.frame.page) == b.expected
}
func (b *historyCommandBridge) selectIntent(intent historyview.Selection) historycommand.SelectionResult {
	result := historycommand.SelectionResult{Sequence: intent.Sequence}
	if intent.Source != "button" && intent.Source != "menu" || !b.valid() || intent.Sequence == 0 || intent.Projection != historyProjectionToken(b.frame.page) || intent.Base != historySelectionToken(b.frame.page) {
		result.Error = "历史选择候选已失效"
		return b.finishSelection(intent, result)
	}
	if _, duplicate := b.selections[intent.Sequence]; duplicate {
		result.Error = "历史选择候选已结算"
		return b.finishSelection(intent, result)
	}
	if err := b.app.installHistoryComponentReading(b.frame, historyui.Report{Scene: b.frame.scene, Reading: intent.Reading, GraphViewport: intent.GraphViewport}); err != nil {
		result.Error = err.Error()
		return b.finishSelection(intent, result)
	}
	args := history.SelectionArgs(intent)
	args.Repository, args.Page = b.frame.ownerKey, b.frame.page.ID()
	executed := b.app.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "history.select", Arguments: cmdexec.EncodeArgs(args), Source: intent.Source})
	result = history.SelectionReceipt(intent.Sequence, executed, func() string { return historySelectionToken(b.frame.page) }, func() bool { return b.app.historyFrameValid(b.frame) })
	if result.Accepted {
		b.expected = b.app.historyFrameToken(b.frame.owner, b.frame.page)
		result.Token = b.expected
		result.SelectionToken = historySelectionToken(b.frame.page)
	}
	return b.finishSelection(intent, result)
}
func (b *historyCommandBridge) describeMenu(request historycommand.MenuRequest) historyview.MenuSnapshot {
	if !b.valid() {
		return historyview.NewMenu("", []historyview.MenuItem{{Label: b.app.tr("所选命令已不可用"), Disabled: true}}, "原历史菜单目标已失效")
	}
	index, ok := b.frame.rows.Index(request.Row)
	if !ok {
		return historyview.NewMenu("", nil, "原历史提交已变化")
	}
	co := b.frame.rows.Commit(index)
	items, failure := history.ColumnItems(request, b.frame.model, b.frame.tr,
		func() []refname.Badge { return commitRowBadges(b.frame.owner, co.OID) },
		func(badge refname.Badge) []navigationview.MenuItem {
			return b.app.badgeNavigationItems(b.frame.plan, badge)
		},
		func(badges []refname.Badge) ([]historyview.MenuItem, []historyview.MenuItem) {
			return b.frame.controls().RowMenus(b.app.historyMenuStatus(b.frame.page), co, badges, func(badge refname.Badge) []navigationview.MenuItem {
				return b.app.badgeNavigationItems(b.frame.plan, badge)
			})
		},
		func(spacing int) historyview.MenuItem { return historyGraphSpacingMenu(&b.frame, spacing) })
	if failure != "" {
		return historyview.NewMenu("", nil, failure)
	}
	scope := operation.Token()
	b.scopes[scope] = history.OfferMenu(b.expected, historySelectionToken(b.frame.page), items)
	return historyview.NewMenu(scope, items, "")
}
func (b *historyCommandBridge) chooseMenu(choice historycommand.MenuChoice) historycommand.Result {
	scope, ok := b.scopes[choice.Scope]
	input, permitted := scope.Entry(choice.Key)
	if !ok || !permitted || !b.valid() || !scope.Matches(b.expected, func() string { return historySelectionToken(b.frame.page) }) || !b.app.navigationMenuValid(b.frame.plan) {
		return b.menuResult(historycommand.Result{Status: "rejected", Error: "原历史菜单已失效"})
	}
	request, ok := b.frame.plan.requests[choice.Key]
	spacing, failure := history.ResolveChoice(choice, input, ok, b.app.tr)
	if failure.Error != "" {
		return b.menuResult(failure)
	}
	if spacing != "" {
		request = UICommandRequest{Version: UICommandSchema, ID: "history.graph.spacing", Arguments: cmdexec.EncodeArgs(spacingInput{Value: spacing})}
	}
	if err := b.app.installHistoryComponentReading(b.frame, historyui.Report{Scene: b.frame.scene, Reading: choice.Reading, GraphViewport: choice.GraphViewport}); err != nil {
		return b.menuResult(historycommand.Result{Status: "rejected", Error: err.Error(), Scope: choice.Scope})
	}
	delete(b.scopes, choice.Scope)
	request.Source = "menu"
	executed := b.app.ExecuteUICommand(request)
	result := historycommand.Result{RequestID: executed.RequestID, Status: executed.Status, Scope: choice.Scope}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	return b.menuResult(result)
}

type historyChoiceInput = history.SelectionInput
