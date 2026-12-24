package app

import (
	"fmt"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/searchcommand"
	"xggit/internal/searchview"
)

// Core owns both the original frame and the finite synchronous menu scope.
// Acknowledgements are consumed by native UI only; no report can assert success
// or advance this scope on Core's behalf.
type searchCommandPort struct {
	app      *App
	frame    searchFrame
	expected string
	menu     searchFrame
	scope    string
	consumed bool
}

func (a *App) bindSearchCommands(frame searchFrame) (*searchCommandPort, searchcommand.Client) {
	p := &searchCommandPort{app: a, frame: frame, expected: frame.token}
	return p, searchcommand.Bind(p.selectIntent, p.describeMenu, p.chooseMenu)
}
func (p *searchCommandPort) valid() bool {
	return p.app.searchFrameValid(p.frame) && p.expected == p.app.searchFrameToken(p.frame.owner, p.frame.page)
}
func (p *searchCommandPort) selectIntent(intent searchview.Selection) searchcommand.SelectionResult {
	if !p.valid() || intent.Projection != p.frame.document || intent.Base != resultSelectionToken(p.frame.page) || intent.Source != "button" && intent.Source != "menu" {
		return searchcommand.SelectionResult{Error: "搜索选择来源已变化"}
	}
	args := cmdexec.Args{Repository: p.frame.owner.repo.Identity(), Page: p.frame.page.id, ProjectionToken: intent.Projection, SelectionToken: intent.Base, Mode: intent.Mode, Path: intent.Path, Reveal: cmdexec.Bool(false)}
	if intent.Line > 0 {
		args.Line = strconv.Itoa(intent.Line)
	}
	if intent.Cursor > 0 {
		args.Cursor = strconv.Itoa(intent.Cursor)
	}
	for _, span := range intent.Ranges {
		args.Ranges = append(args.Ranges, cmdexec.SelectionRange{First: strconv.Itoa(span.First), Last: strconv.Itoa(span.Last), Operation: span.Operation})
	}
	plan, err := prepareResultSelection("search.select", args, p.frame.owner, p.frame.page)
	if err != nil {
		return searchcommand.SelectionResult{Error: err.Error()}
	}
	p.frame.page.captureSearchComponentPose()
	executed := p.app.invokeCommand("search.select", intent.Source, args)
	result := searchcommand.SelectionResult{Accepted: executed.Status != "rejected" && resultProjection(p.frame.page).value == plan.after}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	if result.Accepted {
		p.expected = p.app.searchFrameToken(p.frame.owner, p.frame.page)
	}
	return result
}
func (p *searchCommandPort) describeMenu() searchview.MenuSnapshot {
	if !p.valid() || p.consumed {
		return searchview.NewMenu("", nil, "原搜索菜单已失效")
	}
	frame := p.frame
	frame.requests = map[string]UICommandRequest{}
	items := p.app.searchResultMenu(&frame, localeText([]string{frame.locale}))
	p.menu, p.scope = frame, p.expected
	return searchview.NewMenu(p.scope, items, "")
}
func (p *searchCommandPort) chooseMenu(choice searchcommand.MenuChoice) searchcommand.Result {
	if p.consumed || choice.Scope == "" || choice.Scope != p.scope || choice.Scope != p.expected || !p.valid() {
		return searchcommand.Result{Status: "rejected", Error: "原搜索菜单已失效"}
	}
	request, ok := p.menu.requests[choice.Key]
	if !ok {
		return searchcommand.Result{Status: "rejected", Error: "搜索菜单缺少正式命令"}
	}
	// The original projected enabled state is still enforced by the actual formal
	// command's resolver. Only a known menu key from this scope can reach it.
	p.consumed = true
	p.frame.page.captureSearchComponentPose()
	request.Source = "menu"
	executed := p.app.ExecuteUICommand(request)
	result := searchcommand.Result{RequestID: executed.RequestID, Status: executed.Status}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	return result
}
func (p *searchCommandPort) check() error {
	if !p.valid() {
		return fmt.Errorf("搜索来源已变化")
	}
	return nil
}
