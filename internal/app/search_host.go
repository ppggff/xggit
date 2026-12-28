package app

// Native mount. Mount search results and address their actions against the displayed match
// frame.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/search"
	"xggit/internal/preferences"
	"xggit/internal/searchcommand"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

type searchFrame struct {
	owner   *session
	page    *page
	guard   cmdkernel.Guard
	token   string
	drawn   search.Frame
	model   searchview.Snapshot
	actions map[string]search.Action
}

func (a *App) searchScene(s *session, p *page) string { return a.pageMountScene("search", s, p) }

func (a *App) searchFrameToken(s *session, p *page) string {
	return cmdkernel.Key([]any{a.searchScene(s, p), resultProjectionToken(p), resultSelectionToken(p), p.search.Version(), a.tabLayouts[p.Kind()].Revision(), p.timeline.Draft().Text(), p.timeline.Draft().Regexp(), p.primaryJob.Seq, p.primaryJob.Busy, p.primaryJob.Err, p.queries.Failed(), p.searchPanel, a.exports.Slot().Seq, a.exports.Slot().Busy, p.fileJob.Seq, p.fileJob.Busy, p.fileJob.Err, a.prefs.Searches[recordKey(p.repo)], p.loadingSnapshot, a.prefs.SearchContextWrap})
}

func (a *App) searchFrameValid(f searchFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page)) && f.drawn.Document == resultProjectionToken(f.page)
}

func (a *App) projectSearch(c *ui.Context, s *session, p *page) searchFrame {
	// Initializing the existing result identity does not execute a user action.
	document := resultProjectionToken(p)
	f := searchFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), token: a.searchFrameToken(s, p)}
	field := func(name string) searchview.Field {
		key := pageFocusKey(p, name)
		return searchview.Field{Key: key, Lifetime: a.textLifetime(key)}
	}
	icons := []searchview.Icon{}
	for _, name := range []string{"close", "clock", "up", "down", "new-tab", "toc", "star", "trash"} {
		icons = append(icons, searchview.Icon{Name: name, SVG: appIcons[name]})
	}
	background, foreground := a.colors.Match(c.Theme().Dark)
	paint, layout := a.paint(c), a.tabLayouts[p.Kind()]
	f.drawn = search.Frame{
		Revision: p.SourceRevision(), Document: document, Typed: search.Query{Text: p.timeline.Draft().Text(), Regexp: p.timeline.Draft().Regexp()},
		Records: a.prefs.Searches[recordKey(p.repo)], Panel: p.searchPanel, NoRetry: retryQueryDisabled(p) != "", Saving: a.exports.Slot().Busy,
		Values: searchview.Values{
			NoRowHover: a.prefs.NoListHover("search"), NoRecordHover: a.prefs.NoListHover("search-records"), Scene: a.searchScene(s, p), Token: f.token, SelectionToken: resultSelectionToken(p),
			Disabled: p.loadingSnapshot || p.restoring(), Loading: p.primaryJob.Busy, DetailsHidden: p.info.Hidden(), Query: field("query"), RecordFilter: field("search-records"),
			Error: jobErrorFor(c, p.primaryReadSlot()), ContextError: jobErrorFor(c, &p.searchJob), FileError: jobErrorFor(c, p.fileReadSlot()),
		},
		Style: searchview.Style{WrapContext: a.prefs.SearchContextWrap, HashLength: preferences.HashLength(a.prefs.HashLength), ContextFont: a.prefs.Font, ContextFontSize: a.prefs.FontSize, InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"), MatchBackground: background, MatchText: foreground},
		Icons: icons, Columns: tablecolumns.Columns(layout.Primary), ColumnsVersion: layout.Revision(), Split: a.layoutSize("search-results", p),
		Text: func(text string) string { return tr(c, text) },
	}
	if failed := p.queries.Failed(); failed != nil {
		f.drawn.Failed = &search.Query{Text: failed.Query.Text, Regexp: failed.Query.Regexp}
	}
	f.model, f.actions = search.View(p.search, f.drawn)
	return f
}

// addressed names the page among the arguments of a command that takes one.
func addressed(id string, args search.ControlInput, s *session, p *page) search.ControlInput {
	d, _ := findCommand(id)
	for _, parameter := range d.Parameters {
		switch parameter.Name {
		case "repository":
			args.Repository = s.repo.Identity()
		case "page":
			args.Page = p.ID()
		}
	}
	return args
}

func (a *App) runSearchAction(f searchFrame, v search.Action, source string) cmdexec.Result {
	return a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: v.Command, Arguments: cmdexec.EncodeArgs(addressed(v.Command, v.Arguments, f.owner, f.page)), Source: source})
}

// Core owns both the original frame and the finite synchronous menu scope.
// Acknowledgements are consumed by native UI only; no report can assert success
// or advance this scope on Core's behalf.
type searchCommandPort struct {
	app      *App
	frame    searchFrame
	expected string
	menu     map[string]search.Action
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

// accept follows a change that an action of this frame has made itself.
func (p *searchCommandPort) accept() {
	p.expected = p.app.searchFrameToken(p.frame.owner, p.frame.page)
}

func (p *searchCommandPort) selectIntent(intent searchview.Selection) searchcommand.SelectionResult {
	if !p.valid() {
		return searchcommand.SelectionResult{Error: "搜索选择来源已变化"}
	}
	shown := p.frame.page
	action, after, err := search.Selected(searchHost{pageHost{featureHost{p.app}, p.frame.owner, shown}}.Page(), intent)
	if err != nil {
		return searchcommand.SelectionResult{Error: err.Error()}
	}
	shown.captureSearchComponentPose()
	executed := p.app.runSearchAction(p.frame, action, intent.Source)
	result := searchcommand.SelectionResult{Accepted: executed.Status != "rejected" && resultProjection(shown).value == after}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	if result.Accepted {
		p.accept()
	}
	return result
}

func (p *searchCommandPort) describeMenu() searchview.MenuSnapshot {
	if !p.valid() || p.consumed {
		return searchview.NewMenu("", nil, "原搜索菜单已失效")
	}
	items, actions := search.RowMenu(p.frame.page.search, p.frame.drawn)
	p.menu, p.scope = actions, p.expected
	return searchview.NewMenu(p.scope, items, "")
}

func (p *searchCommandPort) chooseMenu(choice searchcommand.MenuChoice) searchcommand.Result {
	if p.consumed || choice.Scope == "" || choice.Scope != p.scope || choice.Scope != p.expected || !p.valid() {
		return searchcommand.Result{Status: "rejected", Error: "原搜索菜单已失效"}
	}
	action, ok := p.menu[choice.Key]
	if !ok {
		return searchcommand.Result{Status: "rejected", Error: "搜索菜单缺少正式命令"}
	}
	// The original projected enabled state is still enforced by the actual formal
	// command's resolver. Only a known menu key from this scope can reach it.
	p.consumed = true
	p.frame.page.captureSearchComponentPose()
	executed := p.app.runSearchAction(p.frame, action, "menu")
	result := searchcommand.Result{RequestID: executed.RequestID, Status: executed.Status}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	return result
}

func (p *searchCommandPort) run(action search.Action, source string) error {
	if result := p.app.runSearchAction(p.frame, action, source); result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	p.accept()
	return nil
}

func (a *App) consumeSearchReport(port *searchCommandPort, report searchui.Report) error {
	f := port.frame
	scene, document := f.drawn.Values.Scene, f.drawn.Document
	if report.Scene != scene || report.DocumentID != document {
		return fmt.Errorf("搜索报告目标已变化")
	}
	if f.page.loadingSnapshot {
		return nil
	}
	if !port.valid() {
		return fmt.Errorf("搜索来源已变化")
	}
	for _, input := range report.Inputs {
		if input.Key != f.model.Values().Query.Key && input.Key != f.model.Values().RecordFilter.Key {
			return fmt.Errorf("未知搜索输入身份")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	f.page.captureSearchComponentPose()
	if report.HasColumns {
		current := tablecolumns.Columns(a.tabLayouts[f.page.Kind()].Primary)
		if err := port.run(search.Arranged(current, report), "button"); err != nil {
			return err
		}
	}
	if report.HasSplit {
		if err := port.run(search.Divided(report.Split), "button"); err != nil {
			return err
		}
	}
	for _, reported := range report.Actions {
		if reported.Scene != scene || reported.DocumentID != document || reported.Token != f.token || !port.valid() {
			return fmt.Errorf("搜索意图已失效")
		}
		action, err := search.Order(f.model, f.actions, reported)
		if err != nil {
			return err
		}
		if err := port.run(action, reported.Source); err != nil {
			return err
		}
	}
	if report.DeliveryConsumed != 0 && report.DeliveryConsumed == f.model.Values().Delivery.Version {
		f.page.search = f.page.search.WithDelivered(report.DeliveryConsumed)
	}
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	return nil
}

func (a *App) matchesView(c *ui.Context, s *session, p *page) {
	if s == nil || p == nil {
		return
	}
	a.bindClipboard(c)
	f := a.projectSearch(c, s, p)
	if a.searchUI == nil {
		a.searchUI = searchui.New()
	}
	scene := f.drawn.Values.Scene
	a.searchMount.show(p, scene, (*page).captureSearchComponentPose, a.searchUI.ReleaseScenes)
	p.searchSource = pageSource[searchui.Source]{native: a.searchUI.Source(scene), owner: p, scene: scene, document: f.drawn.Document}
	port, commands := a.bindSearchCommands(f)
	report := a.searchUI.Render(c, f.model, commands)
	if err := a.consumeSearchReport(port, report); err != nil {
		a.searchUI.Reject(scene)
		a.reportError(err.Error())
	}
}

func (a *App) beginSearchMount() { a.searchMount.rendered = false }

func (a *App) releaseHiddenSearch() {
	if a.searchUI != nil {
		a.searchMount.releaseHidden((*page).captureSearchComponentPose, a.searchUI.ReleaseScenes)
	}
}
