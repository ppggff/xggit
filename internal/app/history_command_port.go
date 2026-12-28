package app

// Native mount. Translate native history events into requests on the original frame and
// verify their receipts.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/historycommand"
	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/operation"
)

// Native command acknowledgements are sealed value notifications, not a
// pending action queue. Verification never publishes business state or replays.
func (a *App) historyResultProof(frame historyFrame, kind string, value any) string {
	if a.historyReportKey == "" {
		a.historyReportKey = operation.Token()
	}
	source := fmt.Sprintf("%s:%p:%d:%p:%d:%s", frame.run, frame.owner, frame.epoch, frame.page, frame.instance, frame.scene)
	raw, _ := json.Marshal(struct {
		Source, Kind string
		Value        any
	}{source, kind, value})
	mac := hmac.New(sha256.New, []byte(a.historyReportKey))
	mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}
func (b *historyCommandBridge) menuResult(result historycommand.Result) historycommand.Result {
	result.Proof = ""
	result.Proof = b.app.historyResultProof(b.frame, "menu", result)
	return result
}
func (a *App) verifyHistoryMenuResult(frame historyFrame, result historycommand.Result) bool {
	proof := result.Proof
	if a.historyReportKey == "" {
		return false
	}
	result.Proof = ""
	return proof != "" && hmac.Equal([]byte(proof), []byte(a.historyResultProof(frame, "menu", result)))
}
func (b *historyCommandBridge) finishSelection(intent historyview.Selection, result historycommand.SelectionResult) historycommand.SelectionResult {
	result.Proposal = cmdkernel.Key(intent)
	result.Proof = ""
	result.Proof = b.app.historyResultProof(b.frame, "selection", result)
	if intent.Sequence != 0 {
		b.selections[intent.Sequence] = result
	}
	return result
}

type historyMenuScope struct {
	token, selection string
	keys             map[string]bool
}
type historyCommandBridge struct {
	app        *App
	frame      historyFrame
	expected   string
	selections map[uint64]historycommand.SelectionResult
	scopes     map[string]historyMenuScope
}

func (a *App) historyFrameValid(frame historyFrame) bool {
	return !a.closing && a.current() == frame.owner && frame.owner != nil && frame.owner.commandEpoch == frame.epoch && frame.owner.current() == frame.page && frame.page != nil && frame.page.commandInstance == frame.instance && a.commandRun() == frame.run && a.historyScene(frame.owner, frame.page) == frame.scene
}
func (a *App) bindHistoryCommands(frame historyFrame) (*historyCommandBridge, historycommand.Client) {
	bridge := &historyCommandBridge{app: a, frame: frame, expected: frame.token, selections: map[uint64]historycommand.SelectionResult{}, scopes: map[string]historyMenuScope{}}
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
	args := historyChoiceInput{Repository: b.frame.ownerKey, Page: b.frame.page.ID(), ProjectionToken: intent.Projection, SelectionToken: intent.Base, Mode: intent.Mode, Target: intent.Target, Cursor: intent.Cursor}
	if intent.Mode == "replace" {
		args.Commits = []string{intent.Target}
		args.Target = ""
	}
	for _, span := range intent.Ranges {
		args.Ranges = append(args.Ranges, cmdexec.SelectionRange{First: span.First, Last: span.Last, Operation: span.Operation})
	}
	executed := b.app.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "history.select", Arguments: cmdexec.EncodeArgs(args), Source: intent.Source})
	result.RequestID = executed.RequestID
	for _, receipt := range executed.Receipts {
		for _, effect := range receipt.Effects {
			if effect.Kind == "history.selection.applied" && effect.After.SelectionKey == historySelectionToken(b.frame.page) && b.app.historyFrameValid(b.frame) {
				result.Accepted = true
			}
		}
	}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	if result.Accepted {
		b.expected = b.app.historyFrameToken(b.frame.owner, b.frame.page)
		result.Token = b.expected
		result.SelectionToken = historySelectionToken(b.frame.page)
	}
	b.selections[intent.Sequence] = result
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
	if request.Column != "reference" && request.Reference != "" {
		return historyview.NewMenu("", nil, "未知引用菜单目标")
	}
	if request.Column != "reference" && request.Column != "graph" && request.Column != "subject" && request.Column != "author" && request.Column != "date" && request.Column != "id" {
		return historyview.NewMenu("", nil, "未知历史列")
	}
	badges := commitRowBadges(b.frame.owner, co.OID)
	var items []historyview.MenuItem
	if request.Column == "reference" {
		items = nil
		for _, badge := range badges {
			if request.Reference == "" || request.Reference == badge.Key() {
				children := historyMenuValues(b.app.badgeNavigationItems(b.frame.plan, badge))
				if request.Reference != "" {
					items = children
					break
				}
				items = append(items, historyview.MenuItem{Label: badge.Text(), Children: children})
			}
		}
		if len(items) == 0 {
			return historyview.NewMenu("", nil, "原引用目标已变化")
		}
	} else {
		normal, author := b.app.historyRowMenus(&b.frame, co, badges)
		items = normal
		if request.Column == "author" {
			items = author
		}
		if request.Column == "graph" {
			spacing := historyGraphSpacingMenu(&b.frame, b.frame.model.Values().GraphLaneSpacing)
			columns := historyview.MenuItem{Key: historyview.HistoryColumnsMenuKey, Label: b.frame.tr("拖动调整列宽")}
			items = append([]historyview.MenuItem{spacing, columns, {Separator: true}}, items...)
		}
		items = append(items, b.frame.model.Values().TableMenu...)
	}
	keys := map[string]bool{}
	var collect func([]historyview.MenuItem)
	collect = func(items []historyview.MenuItem) {
		for _, item := range items {
			if !item.Disabled && item.Key != "" && item.Key != historyview.HistoryColumnsMenuKey {
				keys[item.Key] = item.InputValue != ""
			}
			collect(item.Children)
		}
	}
	collect(items)
	scope := operation.Token()
	b.scopes[scope] = historyMenuScope{token: b.expected, selection: historySelectionToken(b.frame.page), keys: keys}
	return historyview.NewMenu(scope, items, "")
}
func (b *historyCommandBridge) chooseMenu(choice historycommand.MenuChoice) historycommand.Result {
	scope, ok := b.scopes[choice.Scope]
	input, permitted := scope.keys[choice.Key]
	if !ok || !permitted || !b.valid() || scope.token != b.expected || scope.selection != historySelectionToken(b.frame.page) || !b.app.navigationMenuValid(b.frame.plan) {
		return b.menuResult(historycommand.Result{Status: "rejected", Error: "原历史菜单已失效"})
	}
	request, ok := b.frame.plan.requests[choice.Key]
	if input && choice.Key == historyview.GraphSpacingInputKey {
		spacing, err := b.app.graphSpacingValue(choice.Value)
		if err != nil {
			return b.menuResult(historycommand.Result{Status: "rejected", Error: err.Error(), Scope: choice.Scope})
		}
		request = UICommandRequest{Version: UICommandSchema, ID: "history.graph.spacing", Arguments: cmdexec.EncodeArgs(spacingInput{Value: strconv.Itoa(spacing)})}
		ok = true
	} else if choice.Value != "" {
		ok = false
	}
	if !ok {
		return b.menuResult(historycommand.Result{Status: "rejected", Error: "历史菜单缺少正式命令"})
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
func (b *historyCommandBridge) selectionAcknowledged(intent historyview.Selection, result historycommand.SelectionResult) error {
	proof := result.Proof
	if b.app.historyReportKey == "" {
		return fmt.Errorf("历史原生选择缺少原执行确认")
	}
	plain := result
	plain.Proof = ""
	if result.Sequence != intent.Sequence || result.Proposal != cmdkernel.Key(intent) || proof == "" || !hmac.Equal([]byte(proof), []byte(b.app.historyResultProof(b.frame, "selection", plain))) {
		return fmt.Errorf("历史原生选择确认不属于原执行")
	}
	return nil
}

type historyChoiceInput struct {
	cmdexec.Empty
	Commits         []string                 `json:"commits,omitempty"`
	Ranges          []cmdexec.SelectionRange `json:"ranges,omitempty"`
	Cursor          string                   `json:"cursor,omitempty"`
	ProjectionToken string                   `json:"projectionToken,omitempty"`
	SelectionToken  string                   `json:"selectionToken,omitempty"`
	Mode            string                   `json:"mode,omitempty"`
	Repository      string                   `json:"repository,omitempty"`
	Page            string                   `json:"page,omitempty"`
	Target          string                   `json:"target,omitempty"`
}
