package app

// Native mount. Mount the page header with the current selection, refresh status and frame
// token.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/pageui"
	"xggit/internal/pageview"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type pageHeaderFrame struct {
	owner        *session
	page         *page
	guard        cmdkernel.Guard
	scene, token string
	model        pageview.Header
	requests     map[string]UICommandRequest
}

func (a *App) pageHeaderScene(s *session) string {
	return a.pageMountScene("pages", s, s.current())
}

func pageHeaderRefreshBusy(s *session, p *page) bool {
	return p.sourceJob.Busy || p.locationJob.Busy || s.locateJob.Busy || s.workJob.Busy ||
		s.recentJob.Busy && jobBelongsToPage(s.recentReadSlot(), p) || p.detailJob.Busy || p.fileJob.Busy
}

func (a *App) pageHeaderToken(s *session, p *page) string {
	token, _, _ := a.headerSnapshot(s, p)
	return token
}
func (a *App) headerSnapshot(s *session, p *page) (string, []cli.MarkGroup, []collaboration.Todo) {
	tabs := make([]any, 0, s.pages.Len())
	for _, tab := range s.pages.All() {
		identity := []any{tab.ID(), tab.commandInstance, tab.Title(), tab.Scope(), tab.Notice(), tab.Comparison().Old, tab.Comparison().New}
		if name, revision := tabFileTarget(tab); name != "" {
			identity = append(identity, name, revision)
		}
		tabs = append(tabs, identity)
	}
	trail := make([]any, 0, s.navigation.Len())
	for _, visit := range s.navigation.All() {
		id := ""
		if visit.page != nil {
			id = visit.page.ID()
		}
		trail = append(trail, []any{id, visit.commit.OID, visit.Comparison, []any{visit.query.Text, visit.query.Kind, visit.query.Path, visit.query.Since, visit.query.Until, visit.query.Order, visit.query.Regexp, len(visit.query.Tips), len(visit.query.Exact), len(visit.query.Filters)}, len(visit.selected), visit.cursor, visit.start, visit.historyGeneration, visit.selectionRevision})
	}
	focus := a.navigationFocus()
	marks := a.activeCLIMarks(s, p)
	var choices []collaboration.Todo
	if len(marks) != 0 {
		space := a.collaborationSpace(s)
		state := a.collaboration.store.Published(map[string]bool{space: true})
		choices = cli.MarkTodoChoices(state, space)
	}
	return cmdkernel.Key([]any{a.pageHeaderScene(s), focus.repository, focus.page, p.ID(), p.commandInstance, p.info.Hidden(), tabs, trail, s.navigation.Index(), pageHeaderRefreshBusy(s, p), p.locationJob.Err, s.recentJob.Err, marks, choices}), marks, choices
}
func (a *App) projectPageHeader(c *ui.Context, s *session) pageHeaderFrame {
	p := s.current()
	f := pageHeaderFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.pageHeaderScene(s), requests: map[string]UICommandRequest{}}
	token, groups, choices := a.headerSnapshot(s, p)
	f.token = token
	paint := a.paint(c)
	bind := func(key, id string, data json.RawMessage) {
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
	}
	repository, pageID := s.repo.Identity(), p.ID()
	control := func(label, icon, id string, args pages.HeaderInput, disabled bool) pageview.Control {
		definition, _ := findCommand(id)
		args = args.Addressed(definition.Parameters, repository, pageID)
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		key := id + ":" + argumentKey + ":" + f.token
		if !disabled {
			bind(key, id, data)
		}
		color := paint.Control(icon)
		return pageview.Control{IconColor: color, Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon, Disabled: disabled}
	}
	// Keep the common short strip on the stack.
	items := make([]pages.HeaderTab, 0, 4)
	if n := s.pages.Len(); n > cap(items) {
		items = make([]pages.HeaderTab, 0, n)
	}
	for _, tab := range s.pages.All() {
		name, revision := tabFileTarget(tab)
		items = append(items, pages.HeaderTab{Incarnation: tab.commandInstance, ID: tab.ID(), Title: a.pageTitle(tab), Notice: tr(c, tab.Notice()),
			Kind: tab.Kind(), Scope: tab.Scope(), Name: name, Revision: revision, Index: s.pages.IndexOf(tab), Top: tab.pageListTopDisabled() == ""})
	}
	format := pages.TabFormat{Short: a.short, ScopeLabel: func(scope string) string { return tr(c, discussion.ScopeLabel(scope)) }, CloseReason: workspace.CloseReason,
		Compared: func(i int) (gitread.Comparison, bool) {
			pair, _, paired := s.pages.At(i).comparison().Compared()
			return pair, paired
		}}
	tabs := format.Tabs(items, control, bind)
	identities := make([]any, 0, len(tabs))
	for _, tab := range tabs {
		identities = append(identities, []any{tab.ID, tab.Title, tab.Incarnation})
	}
	v := pageview.HeaderValues{MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border"), Scene: f.scene, Token: f.token, TabsIdentity: cmdkernel.Key(identities), TabsScene: fmt.Sprintf("%s:tabs:%p:%d:%d", a.commandRun(), s, s.commandEpoch, a.sessions.Selection()), ActiveID: p.ID(), Notice: tr(c, p.Notice()), LocateError: jobErrorFor(c, p.locationReadSlot()), RecentError: jobErrorFor(c, s.recentReadSlot())}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "chrome", "", 0)
	v = pages.HeaderNavigation(v, s.pages.Index(), s.navigation.Can(-1), s.navigation.Can(1), pageHeaderRefreshBusy(s, p), func(label string) string { return tr(c, label) }, control)
	icons := []pageview.Icon{}
	for _, name := range []string{"back", "forward", "close", "refresh"} {
		icons = append(icons, pageview.Icon{Name: name, SVG: appIcons[name]})
	}
	marks := []pageview.MarkMenu{}
	if len(groups) != 0 {
		mark := cli.MarkMenuContext{Repository: a.repositoryCommandKey(s), Page: p.ID(), View: a.cliViewToken(s, p), Token: f.token}
		marks = mark.Menus(groups, choices, func(label, target, revision string) pageview.Control {
			return control(label, "", "ui.mark.clear", pages.HeaderInput{Target: target, Revision: revision, ProjectionToken: mark.View}, false)
		}, func(key string, request collaboration.Request) {
			raw, _ := json.Marshal(request)
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: "todo.update", Arguments: raw, Source: "menu"}
		})
	}
	v.MarksLabel = fmt.Sprintf(tr(c, "标记（%d）"), cli.MarkItemCount(groups))
	f.model = pageview.NewHeader(v, tabs, icons).WithMarkMenu(marks)
	return f
}

func (a *App) consumePageHeaderReport(frame pageHeaderFrame, report pageui.Report) error {
	if a.closing || a.current() != frame.owner || frame.owner.current() != frame.page || !frame.guard.Matches(a.liveOpenPageGuard(frame.owner, frame.page)) || frame.token != a.pageHeaderToken(frame.owner, frame.page) || report.Scene != frame.scene || report.Token != frame.token {
		return fmt.Errorf("页面工具条场景已变化")
	}
	for _, action := range report.Actions {
		if action.Scene != frame.scene || action.Token != frame.token || action.Source != "button" && action.Source != "menu" || a.current() != frame.owner || frame.owner.current() != frame.page || frame.token != a.pageHeaderToken(frame.owner, frame.page) {
			return fmt.Errorf("原页面工具条意图已失效")
		}
		request, ok := frame.requests[action.Key]
		if !ok {
			return fmt.Errorf("页面控件缺少正式命令")
		}
		request.Source = action.Source
		result := a.ExecuteUICommand(request)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}

// Rendering returns semantic reports; the workspace consumes them after its
// body so tab activation cannot mix two pages in one frame.
func (a *App) renderPageHeader(c *ui.Context, s *session) (pageHeaderFrame, pageui.Report) {
	a.bindClipboard(c)
	a.ensurePageUI()
	frame := a.projectPageHeader(c, s)
	return frame, a.pageUI.RenderHeader(c, frame.model)
}
func (a *App) pageHeaderView(c *ui.Context, s *session) {
	if s == nil || s.current() == nil {
		return
	}
	frame, report := a.renderPageHeader(c, s)
	if err := a.consumePageHeaderReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

func tabFileTarget(p *page) (string, string) {
	return p.TabFile(func() (string, string) {
		id := pageIdentityFor(p)
		return id.path, id.key
	})
}

func (a *App) ensurePageUI() {
	if a.pageUI == nil {
		a.pageUI = pageui.New()
	}
}
