package app

// Native mount. Mount the page header with the current selection, refresh status and frame
// token.

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
	"xggit/internal/pageui"
	"xggit/internal/pageview"
	"xggit/internal/pathlabel"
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
	tabs := []any{}
	for _, tab := range s.pages.All() {
		identity := []any{tab.id, tab.commandInstance, tab.title, tab.Scope, tab.notice, tab.Comparison.Old, tab.Comparison.New}
		if name, revision := tabFileTarget(tab); name != "" {
			identity = append(identity, name, revision)
		}
		tabs = append(tabs, identity)
	}
	trail := []any{}
	for _, visit := range s.navigation.All() {
		id := ""
		if visit.page != nil {
			id = visit.page.id
		}
		trail = append(trail, []any{id, visit.commit.OID, visit.Comparison, []any{visit.query.Text, visit.query.Kind, visit.query.Path, visit.query.Since, visit.query.Until, visit.query.Order, visit.query.Regexp, len(visit.query.Tips), len(visit.query.Exact), len(visit.query.Filters)}, len(visit.selected), visit.cursor, visit.start, visit.historyGeneration, visit.selectionRevision})
	}
	focus := a.navigationFocus()
	marks := a.activeCLIMarks(s, p)
	var choices []collaboration.Todo
	if len(marks) != 0 {
		choices = a.markTodoChoices(s)
	}
	return cmdkernel.Key([]any{a.pageHeaderScene(s), focus.repository, focus.page, p.id, p.commandInstance, p.info.Hidden(), tabs, trail, s.navigation.Index(), pageHeaderRefreshBusy(s, p), p.locationJob.Err, s.recentJob.Err, marks, choices})
}
func (a *App) projectPageHeader(c *ui.Context, s *session) pageHeaderFrame {
	p := s.current()
	f := pageHeaderFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.pageHeaderScene(s), requests: map[string]UICommandRequest{}}
	f.token = a.pageHeaderToken(s, p)
	paint := a.paint(c)
	control := func(label, icon, id string, args pageHeaderInput, disabled, selected bool) pageview.Control {
		definition, _ := findCommand(id)
		for _, parameter := range definition.Parameters {
			if parameter.Name == "repository" && args.Repository == "" {
				args.Repository = s.repo.Identity()
			}
			if parameter.Name == "page" && args.Page == "" {
				args.Page = p.id
			}
		}
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		key := id + ":" + argumentKey + ":" + f.token
		if !disabled {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
		}
		color := paint.Control(icon)
		return pageview.Control{IconColor: color, Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon, Disabled: disabled, Selected: selected}
	}
	tabs := []pageview.Tab{}
	counts := map[string]int{}
	type fileKey struct {
		kind pagekind.Kind
		path string
	}
	files := map[fileKey]int{}
	paths := map[pagekind.Kind][]string{}
	for _, tab := range s.pages.All() {
		if name, _ := tabFileTarget(tab); name != "" {
			key := fileKey{tab.kind, name}
			if files[key] == 0 {
				paths[tab.kind] = append(paths[tab.kind], name)
			}
			files[key]++
		}
		if tab.kind == pagekind.Working {
			counts[a.pageTitle(tab)]++
		}
	}
	hints := map[pagekind.Kind]map[string]string{}
	for kind, names := range paths {
		hints[kind] = pathlabel.Hints(names)
	}
	occurrence := map[string]int{}
	for _, tab := range s.pages.All() {
		key := "activate:" + tab.id
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: "page.activate", Arguments: cmdexec.EncodeArgs(pageHeaderInput{Page: tab.id}), Source: "button"}
		item := pageview.Tab{Incarnation: tab.commandInstance, ID: tab.id, Title: a.pageTitle(tab), Notice: tr(c, tab.notice), ActivateKey: key}
		if name, revision := tabFileTarget(tab); name != "" {
			item.Tooltip = name
			if revision != "" {
				item.Tooltip += " @ " + revision
			}
			if hint := hints[tab.kind][name]; hint != "" {
				if prefix, _, ok := strings.Cut(item.Title, " · "); ok {
					item.Title = prefix + " · " + shortPathHint(hint)
				}
			}
			if files[fileKey{tab.kind, name}] > 1 && revision != "" {
				item.Title += " @ " + a.short(revision)
			}
		} else if tab.kind == pagekind.Compare {
			if pair, _, paired := tab.comparison().Compared(); paired {
				item.Tooltip = pair.Old + " → " + pair.New
			}
		}
		if tab.kind == pagekind.Working && counts[item.Title] > 1 {
			item.Title += " · " + tr(c, discussion.ScopeLabel(tab.Scope))
		}
		occurrence[item.Title]++
		if n := occurrence[item.Title]; n > 1 {
			item.Title += fmt.Sprintf(" (%d)", n)
		}
		for i, entry := range [...]struct{ label, mode string }{
			{"关闭其他标签", "others"}, {"关闭右侧所有标签", "right"}, {"关闭左侧所有标签", "left"},
		} {
			item.CloseMenu[i] = control(entry.label, "", "page.close", pageHeaderInput{Page: tab.id, Mode: entry.mode}, len(closingPageTargets(s, tab, entry.mode)) == 0, false)
		}
		if tab.pageListTopDisabled() == "" {
			item.TopKey = "top:" + tab.id
			f.requests[item.TopKey] = UICommandRequest{Version: UICommandSchema, ID: "page.top", Arguments: cmdexec.EncodeArgs(pageHeaderInput{Page: tab.id}), Source: "button"}
		}
		tabs = append(tabs, item)
	}
	identities := []any{}
	for _, tab := range tabs {
		identities = append(identities, []any{tab.ID, tab.Title, tab.Incarnation})
	}
	v := pageview.HeaderValues{MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border"), Scene: f.scene, Token: f.token, TabsIdentity: cmdkernel.Key(identities), TabsScene: fmt.Sprintf("%s:tabs:%p:%d:%d", a.commandRun(), s, s.commandEpoch, a.sessions.Selection()), ActiveID: p.id, Notice: tr(c, p.notice), LocateError: jobErrorFor(c, p.locationReadSlot()), RecentError: jobErrorFor(c, s.recentReadSlot())}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "chrome", "", 0)
	v.Back = control("后退", "back", "navigation.back", pageHeaderInput{}, !s.navigation.Can(-1), false)
	v.Back.Tooltip = tr(c, "后退：页面与提交")
	v.Forward = control("前进", "forward", "navigation.forward", pageHeaderInput{}, !s.navigation.Can(1), false)
	v.Forward.Tooltip = tr(c, "前进：页面与提交")
	v.Close = control("关闭当前页面", "close", "page.close", pageHeaderInput{Page: p.id}, s.pages.Index() <= 0, false)
	v.Task = control("刷新", "refresh", "page.refresh", pageHeaderInput{}, pageHeaderRefreshBusy(s, p), false)
	icons := []pageview.Icon{}
	for _, name := range []string{"back", "forward", "close", "refresh"} {
		icons = append(icons, pageview.Icon{Name: name, SVG: appIcons[name]})
	}
	marks := []pageview.MarkMenu{}
	groups := a.activeCLIMarks(s, p)
	var choices []collaboration.Todo
	if len(groups) != 0 {
		choices = a.markTodoChoices(s)
	}
	for _, g := range groups {
		clear := control(fmt.Sprintf("清除 %s 的标记 #%d", g.Actor.Name, g.Number), "", "ui.mark.clear",
			pageHeaderInput{Target: fmt.Sprint(g.Number), Revision: fmt.Sprint(g.Revision), ProjectionToken: a.cliViewToken(s, p)}, false, false)
		mark := pageview.MarkMenu{Clear: clear}
		for _, item := range g.Items {
			title := fmt.Sprintf("#%d · %s", item.Number, g.Actor.Name)
			if item.Label != "" {
				title += " · " + item.Label
			}
			mark.Descriptions = append(mark.Descriptions, title)
			if saves := a.projectMarkTodoChoices(f, choices, item.Number); len(saves.Choices) != 0 {
				mark.Saves = append(mark.Saves, saves)
			}
		}
		marks = append(marks, mark)
	}
	v.MarksLabel = fmt.Sprintf(tr(c, "标记（%d）"), cli.MarkItemCount(groups))
	f.model = pageview.NewHeader(v, tabs, icons).WithMarkMenu(marks)
	return f
}

func (a *App) markTodoChoices(s *session) []collaboration.Todo {
	space := a.collaborationSpace(s)
	state := a.collaboration.store.Published(map[string]bool{space: true})
	var choices []collaboration.Todo
	for _, entry := range collaboration.Entries(state, space) {
		t := state.Todos[entry.ID]
		if t.ID != "" && t.PublicNumber != 0 && !t.Archived && len(t.Items) < collaboration.MaxTodoItems {
			choices = append(choices, collaboration.Todo{ID: t.ID, Title: t.Title, Revision: t.Revision, PublicNumber: t.PublicNumber})
			if len(choices) == 20 {
				break
			}
		}
	}
	return choices
}

func (a *App) projectMarkTodoChoices(f pageHeaderFrame, choices []collaboration.Todo, number uint64) pageview.MarkSaveMenu {
	menu := pageview.MarkSaveMenu{Label: fmt.Sprintf("将 #%d 加入 Todo", number)}
	view := a.cliViewToken(f.owner, f.page)
	for _, todo := range choices {
		key := fmt.Sprintf("save-mark:%d:%s:%d", number, todo.ID, todo.Revision)
		request := collaboration.Request{Repository: a.repositoryCommandKey(f.owner), Page: f.page.id, Target: todo.ID,
			ExpectedRevision: todo.Revision, MarkNumber: number, ViewToken: view, RequestID: collaboration.Hash(f.token + key)}
		raw, _ := json.Marshal(request)
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: "todo.update", Arguments: raw, Source: "menu"}
		menu.Choices = append(menu.Choices, pageview.Control{Key: key, Label: fmt.Sprintf("#%d · %s", todo.PublicNumber, todo.Title)})
	}
	return menu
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

// Keep the original query path and tip when a selected commit predates a rename.
func tabFileTarget(p *page) (string, string) {
	if p.kind.Traits().ByPath {
		id := pageIdentityFor(p)
		if id.path == "" {
			id.path = p.currentPath
		}
		return id.path, id.key
	}
	if p.kind == pagekind.Compare && (p.Comparison.Old == "" || p.Comparison.Old == p.Comparison.New) {
		return p.currentPath, p.Comparison.New
	}
	return "", ""
}

// Preserve the first distinguishing directory and the actual basename.
func shortPathHint(hint string) string {
	dir, rest, ok := strings.Cut(hint, "/")
	if ok && strings.Contains(rest, "/") {
		return dir + "/…/" + path.Base(hint)
	}
	return hint
}

type pageHeaderInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Revision        string `json:"revision,omitempty"`
}

func (a *App) ensurePageUI() {
	if a.pageUI == nil {
		a.pageUI = pageui.New()
	}
}
