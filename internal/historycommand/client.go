// Package historycommand exposes the finite semantic command port needed while
// a native table constructs a context menu. It exposes no state or executor.
package historycommand

import "xggit/internal/historyview"

type SelectionResult struct {
	Sequence                                                 uint64
	Accepted                                                 bool
	RequestID, SelectionToken, Token, Error, Proposal, Proof string
}
type MenuRequest struct{ Row, Column, Reference string }
type MenuChoice struct {
	Scope, Key, Value string
	Reading           historyview.Reading
	GraphViewport     float32
}
type Result struct{ RequestID, Status, Error, Scope, Proof string }
type Client struct {
	selectIntent func(historyview.Selection) SelectionResult
	describeMenu func(MenuRequest) historyview.MenuSnapshot
	chooseMenu   func(MenuChoice) Result
}

// Bind is used only by the Core assembly. Renderer imports are restricted to
// Client and value messages, so they cannot inject arbitrary business callbacks.
func Bind(selectIntent func(historyview.Selection) SelectionResult, describeMenu func(MenuRequest) historyview.MenuSnapshot, chooseMenu func(MenuChoice) Result) Client {
	return Client{selectIntent, describeMenu, chooseMenu}
}
func (c Client) Select(intent historyview.Selection) SelectionResult {
	if c.selectIntent == nil {
		return SelectionResult{Sequence: intent.Sequence, Error: "missing history selection command contract"}
	}
	return c.selectIntent(intent)
}
func (c Client) Menu(request MenuRequest) historyview.MenuSnapshot {
	if c.describeMenu == nil {
		return historyview.NewMenu("", nil, "missing history menu projection contract")
	}
	return c.describeMenu(request)
}
func (c Client) Choose(choice MenuChoice) Result {
	if c.chooseMenu == nil {
		return Result{Status: "rejected", Error: "missing history menu command contract"}
	}
	return c.chooseMenu(choice)
}
