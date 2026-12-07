// Package searchcommand exposes the three finite semantics needed by a native
// result table while it constructs a menu. It grants no state or executor API.
package searchcommand

import "xggit/internal/searchview"

type SelectionResult struct {
	Accepted bool
	Error    string
}
type MenuChoice struct{ Scope, Key string }
type Result struct{ RequestID, Status, Error string }
type Client struct {
	selectIntent func(searchview.Selection) SelectionResult
	describeMenu func() searchview.MenuSnapshot
	chooseMenu   func(MenuChoice) Result
}

// Bind is restricted to Core assembly by the source boundary check. Renderer
// imports may use Client/value messages only and cannot bind arbitrary callbacks.
func Bind(selectIntent func(searchview.Selection) SelectionResult, describeMenu func() searchview.MenuSnapshot, chooseMenu func(MenuChoice) Result) Client {
	return Client{selectIntent, describeMenu, chooseMenu}
}
func (c Client) Select(intent searchview.Selection) SelectionResult {
	if c.selectIntent == nil {
		return SelectionResult{Error: "missing Search selection contract"}
	}
	return c.selectIntent(intent)
}
func (c Client) Menu() searchview.MenuSnapshot {
	if c.describeMenu == nil {
		return searchview.NewMenu("", nil, "missing Search menu contract")
	}
	return c.describeMenu()
}
func (c Client) Choose(choice MenuChoice) Result {
	if c.chooseMenu == nil {
		return Result{Status: "rejected", Error: "missing Search menu contract"}
	}
	return c.chooseMenu(choice)
}
