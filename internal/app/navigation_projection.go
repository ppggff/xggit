package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationview"
	"xggit/internal/pathlabel"
	"xggit/internal/refname"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type navigationFrame struct {
	model               navigationview.Snapshot
	owner               *session
	page                *page
	epoch, pageInstance uint64
	run, scene, token   string
	navigator           bool
	sidebarRows         []sideRow
	candidates          map[string]navCandidate
	menus               map[string]*navigationMenuPlan
}

func (a *App) sidebarScene(owner *session) string {
	p := owner.current()
	if p == nil {
		return ""
	}
	return a.pageMountScene("sidebar", owner, p)
}
func (a *App) navigatorScene() string {
	focus := a.navigationFocus()
	return fmt.Sprintf("%s:navigator:%d:%d:%d", a.commandRun(), a.navigator.inputSession, focus.repository, focus.page)
}
func (a *App) navigationPresentation(c *ui.Context, frame *navigationFrame, values navigationview.Values) {
	paint := a.paint(c)
	values.Style = navigationview.Style{InputDecorated: paint.Decorated("input.border"), MenuDecorated: paint.Decorated("action.border"), InputBorder: paint.Widget("input.border"), MenuBorder: paint.Widget("action.border"), SidebarBackground: a.colors.Region(c.Theme(), "sidebar"), Highlight: a.colors.Own("search.navigation.text", c.Theme().Text), SelectedHighlight: a.colors.Own("search.navigation.text.selected", c.Theme().AccentText)}
	icons := make([]navigationview.Icon, 0, len(appIcons))
	for name, image := range appIcons {
		color := paint.Control(name)
		icons = append(icons, navigationview.Icon{Name: name, Image: image, Color: color})
	}
	keys := []string{"版本文件", "命令与状态", "关闭版本文件选择", "提交 / 分支 / tag", "版本草稿", "加载版本文件候选", "加载文件", "刷新", "↑↓ 选择 · ↵ 打开文件历史 · Esc 关闭", "↑↓ 选择 · ↵ 打开 Blame · Esc 关闭", "↵ 加载文件 · Esc 关闭", "Esc 关闭", "取消版本文件查询", "筛选文件路径…", "路径 fuzzy 查询", "清除路径查询", "文件跳转方式", "文件历史", "没有匹配的文件路径", "此版本没有文件", "版本文件候选", "仅显示前 50 项", "打开", "快速跳转", "快速跳转输入", "搜索或跳转…", "跳转类型", "恢复全部跳转类型", "/ 选择跳转类型", "筛选跳转类型", "输入类型名称…", "没有匹配的跳转类型", "没有匹配的目标 · 试试其他文字或类型", "跳转候选", "/ 类型 · ↑↓ 选择 · ↵ 打开 · Esc 关闭", "最近", "名称", "侧栏：", "过滤侧栏名称…", "侧边栏过滤", "清除侧栏过滤", "折叠侧栏分组", "展开侧栏分组", "折叠全部分组和目录", "展开全部分组和目录", "默认引用排序", "分支、远程和标签的默认排序；右键分组可单独设置", "侧栏显示", "全部条目／当前历史范围内的引用／手动隐藏的引用；不改变历史范围", "历史范围", "侧栏选项", "侧栏排序与显示；不改变历史范围", "独立分组排序", "此分组使用独立排序，右键修改", "当前工作区或其实际 HEAD 分支；与历史范围勾选无关", "侧栏列表"}
	labels := make(map[string]string, len(keys))
	for _, label := range keys {
		labels[label] = localize(c.Locale(), label)
	}
	frame.model = navigationview.New(values, icons, labels)
}
func (f *navigationFrame) includeMenu(plan *navigationMenuPlan) {
	if f.menus == nil {
		f.menus = map[string]*navigationMenuPlan{}
	}
	for key := range plan.requests {
		f.menus[key] = plan
	}
}

// Keep only the immutable rows already held by the current renderer.
// Commands, native input lifetimes and the rest of the frame are rebuilt.
type sidebarFrameKey struct {
	scene, input, locale, worktree, branch string
}
type sidebarFrameRows struct {
	key  sidebarFrameKey
	rows navigationview.SidebarRows
}

func (a *App) sidebarProjection(c *ui.Context, owner *session) navigationFrame {
	snapshot := a.cachedSidebarRows(owner, nil)
	rows, view := snapshot.rows, snapshot.view
	f := navigationFrame{owner: owner, page: owner.current(), epoch: owner.commandEpoch, run: a.commandRun(), scene: a.sidebarScene(owner), token: a.sidebarTokenForRows(owner, snapshot.key), sidebarRows: rows}
	if f.page != nil {
		f.pageInstance = f.page.commandInstance
	}
	scope, explanation := historyScope(owner, c.Locale())
	scopeLabel := localize(c.Locale(), "历史：") + scope
	if !f.page.dynamicReferences() {
		scopeLabel = localize(c.Locale(), "本页：") + scope
	}
	v := navigationview.Sidebar{NoRowHover: a.prefs.NoListHover("sidebar"), Scene: f.scene, Token: f.token, RepositoryLabel: filepath.Base(f.page.repo.Path) + " · " + refname.Label(f.page.repo.Branch), RepositoryTip: f.page.repo.Path + "\n" + f.page.repo.Head, Filter: owner.current().sidebar.Filter(), FilterKey: pageFocusKey(owner.current(), "sidebar"), Sort: f.page.sidebar.BaseOrder(), FoldersFirst: f.page.sidebar.FoldersFirst(), Mode: map[string]string{"全部": "all", "仅引用": "references", "选定引用": "selected", "隐藏的": "hidden"}[owner.current().sidebar.Scope()], ScopeLabel: scopeLabel, ScopeTip: scope + "\n" + explanation, Cursor: -1, AllClosed: sidebarAllCollapsed(rows, view), Reading: navigationview.Reading{Position: owner.current().sidePosition, Version: owner.current().sideReadingVersion}}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "sidebar", "", 0)
	v.FilterLifetime = a.textLifetime(v.FilterKey)
	v.RevealSerial, v.RevealIndex = owner.current().sideRevealSerial, owner.current().sideRevealIndex
	for _, j := range []*cmdexec.Slot{&owner.workJob, &owner.moduleJob, &owner.current().referenceJob} {
		if j.Err != "" {
			v.Errors = append(v.Errors, jobErrorFor(c, j))
		}
	}
	for _, sort := range []string{"名称", "最近提交"} {
		v.Sorts = append(v.Sorts, navigationview.Choice{ID: sidebar.OrderID(sort), Label: localize(c.Locale(), sort)})
	}
	for _, mode := range []struct{ id, label string }{{"all", "全部"}, {"references", "仅引用"}, {"selected", "选定引用"}, {"hidden", "隐藏的"}} {
		v.Modes = append(v.Modes, navigationview.Choice{ID: mode.id, Label: localize(c.Locale(), mode.label)})
	}
	v.Empty = localize(c.Locale(), "当前条件没有匹配的条目")
	if owner.current().sidebar.Scope() == "隐藏的" {
		v.Empty = localize(c.Locale(), "没有手动隐藏的引用")
	}
	// The keyboard follows the first matching key. As in the original
	// row loop, the visual outline follows the last one for duplicate keys.
	if requested := f.page.sidebar.Cursor(); requested != "" && len(rows) > 0 {
		v.Cursor, v.CursorIsFallback = 0, true
		for i := len(rows) - 1; i >= 0; i-- {
			if sidebarKeyMatches(rows[i], requested) {
				v.Cursor, v.CursorIsFallback = i, false
				break
			}
		}
	}
	// Cursor, reading and command token are fresh even when rows match.
	// The context marker also uses the owning repository, which can differ
	// from the page's repository when inspecting another worktree.
	key := sidebarFrameKey{scene: f.scene, input: snapshot.key, locale: c.Locale(), worktree: owner.repo.Path, branch: owner.repo.Branch}
	if cached := a.navigationSidebarRows; cached.key == key {
		a.navigationPresentation(c, &f, navigationview.Values{Sidebar: v})
		f.model = f.model.WithSidebarRows(cached.rows)
		return f
	}
	bookmarks := a.prefs.Stars[owner.repo.Identity()]
	favorites := make(map[bookmark.Key]bool, len(bookmarks))
	for _, bookmark := range bookmarks {
		favorites[bookmark.Key()] = true
	}
	v.Rows = slices.Grow(v.Rows, len(rows))
	for i, row := range rows {
		key := sidebarRowKey(row)
		label := sideDisplayLabel(row, c.Locale())
		tip := row.Target
		if row.Kind == "worktree" {
			tip = row.Path + "\n" + row.Target
		}
		if row.Header || row.Folder {
			tip = localize(c.Locale(), "展开/收起分组 · ") + row.Path
		}
		closed := view.closed(row.Target)
		value := navigationview.SidebarRow{Key: key, NativeKey: f.scene + ":" + key, Label: label, Tooltip: tip, Icon: sidebarIcon(row), Depth: row.Depth, Header: row.Header, Folder: row.Folder, Reference: refname.IsReference(row.Kind), Closed: closed}
		if value.Reference {
			value.LabelHead, value.LabelTail = pathlabel.Split(label)
			value.LabelFocus = snapshot.labelFocus[i]
		}
		if row.Header {
			if order, ok := owner.current().sidebar.Order(row.Target); ok {
				value.CustomOrder = slices.Contains(sidebar.Choices(row.Target), order.Order)
			}
		}
		value.ContextMarker = sidebarContextMarker(owner, row)
		if value.ContextMarker == "当前" {
			value.ContextMarker = ""
			value.Markers[navigationview.SidebarSelection] = navigationview.SidebarMarker{
				Text: "✓", Label: localize(c.Locale(), "当前工作区"), Tooltip: localize(c.Locale(), "当前打开的工作区；与历史范围勾选无关"),
			}
		} else if refname.IsReference(row.Kind) {
			if owner.current().included[row.Target] {
				value.Markers[navigationview.SidebarSelection] = navigationview.SidebarMarker{Text: "✓", Label: localize(c.Locale(), "历史范围标记")}
			}
			if owner.current().hidden[row.Target] {
				value.Markers[navigationview.SidebarVisibility] = navigationview.SidebarMarker{Text: "eye-off", Label: localize(c.Locale(), "已隐藏")}
			}
		}
		if favorites[bookmark.Key{Kind: row.Kind, Target: row.Target, Path: row.Path}] {
			value.Markers[navigationview.SidebarFavorite] = navigationview.SidebarMarker{Text: "★", Label: localize(c.Locale(), "已收藏")}
		}
		v.Rows = append(v.Rows, value)
	}
	a.navigationPresentation(c, &f, navigationview.Values{Sidebar: v})
	a.navigationSidebarRows = sidebarFrameRows{key: key, rows: f.model.SidebarRows()}
	return f
}
func (a *App) navigatorProjection(c *ui.Context) navigationFrame {
	n := &a.navigator
	f := navigationFrame{owner: n.context, run: a.commandRun(), scene: a.navigatorScene(), token: a.navigatorToken(), navigator: true, candidates: make(map[string]navCandidate, len(n.results))}
	if f.owner != nil {
		f.epoch = f.owner.commandEpoch
		f.page = f.owner.current()
		if f.page != nil {
			f.pageInstance = f.page.commandInstance
		}
	}
	v := navigationview.Navigator{NoRowHover: a.prefs.NoListHover("navigator"), Scene: f.scene, Token: f.token, Open: a.palette, Query: n.query, QueryLifetime: a.textLifetime("navigator"), Category: navigatorCategoryID(n.category), Selected: n.row, Error: n.err, Reading: navigationview.Reading{Position: n.position, Version: n.readingVersion}}
	if n.focus {
		v.FocusSerial = n.focusSerial
	}
	v.RevealSerial, v.RevealIndex = n.revealSerial, n.revealIndex
	v.Categories = slices.Grow(v.Categories, len(navCategories))
	for i, category := range navCategories {
		v.Categories = append(v.Categories, navigationview.Choice{ID: navigatorCategories[i], Label: localize(c.Locale(), category)})
	}
	v.Context = localize(c.Locale(), "尚未打开仓库")
	if n.context != nil {
		v.Context = repoName(n.context)
		v.ContextTip = n.context.repo.Path
	}
	if n.category == "仓库" || n.category == "页面" {
		v.Context = localize(c.Locale(), "所有已打开仓库 / 最近仓库")
	}
	if v.ContextTip == "" {
		v.ContextTip = v.Context
	}
	v.Rows = slices.Grow(v.Rows, len(n.results))
	for _, match := range n.results {
		candidate := match.Item
		row := navigationview.Candidate{ID: candidate.ID, Key: a.navigatorCandidateIdentity(candidate), Title: candidate.Title, Subtitle: a.navigatorSubtitle(candidate, n.context), KindLabel: localize(c.Locale(), navKinds[candidate.Kind]), Icon: navIcon(candidate.Kind), Disabled: candidate.Disabled != "", Recent: candidate.Recent && n.category != "最近", ShowKind: navShowsKind(n.category, n.query), Highlight: slices.Clone(match.Highlight)}
		// Keep the full candidate searchable and accessible. Only the fixed footer is compact.
		row.Summary = strings.ReplaceAll(candidate.Detail, "\n", " · ")
		if candidate.Kind == "commit" && len(candidate.Target) >= 40 {
			row.Summary = strings.Replace(row.Summary, " · "+candidate.Target+" · ", " · "+a.short(candidate.Target)+" · ", 1)
		}
		if short := a.short(candidate.Target); candidate.Kind == "commit" && strings.HasPrefix(candidate.Title, short+" ") {
			row.Lead = len(short)
		}
		row.ActionHint = navAction(candidate, c.Locale())
		row.Description = candidate.Detail + "\n" + row.ActionHint
		if candidate.Star {
			row.Mark += "★ "
		}
		if candidate.Current {
			row.Mark += localize(c.Locale(), "当前 ")
		}
		row.Mark = strings.TrimSpace(row.Mark)
		if candidate.Kind == "branch" || candidate.Kind == "remote" || candidate.Kind == "tag" {
			plan := a.newNavigationMenuPlan(candidate.Owner)
			if a.validateNav(candidate) == nil {
				row.Menu = a.navigationReferenceMenu(plan, sideRow{Kind: candidate.Kind, Target: candidate.Target, Label: candidate.Title})
				f.includeMenu(plan)
			}
		}
		v.Rows = append(v.Rows, row)
		f.candidates[candidate.ID] = candidate
	}
	v.Count = fmt.Sprintf(localize(c.Locale(), "%d 项"), n.total)
	if n.total > 50 {
		v.Count = fmt.Sprintf(localize(c.Locale(), "前 50 / 共 %d 项"), n.total)
	}
	a.navigationPresentation(c, &f, navigationview.Values{Navigator: v})
	return f
}

// Selection is intentionally excluded: hover may select a row before the
// same native gesture releases its activation. Target incarnations remain in.
func (a *App) navigatorCandidateIdentity(candidate navCandidate) string {
	source := func(owner *session) string {
		if owner == nil {
			return ""
		}
		pageKey := ""
		if p := owner.current(); p != nil {
			pageKey = fmt.Sprintf("%p:%d:%s:%d:%d:%d", p, p.commandInstance, p.currentPath, p.selected.Revision(), p.detailJob.Seq, p.fileJob.Seq)
		}
		return fmt.Sprintf("%p:%d:%s:%s:%s", owner, owner.commandEpoch, owner.repo.Identity(), owner.repo.Path, pageKey)
	}
	pageKey := ""
	if candidate.Page != nil {
		pageKey = fmt.Sprintf("%p:%d", candidate.Page, candidate.Page.commandInstance)
	}
	refs := ""
	if candidate.Owner != nil {
		refs = candidate.Owner.referencesToken()
	}
	operation := ""
	if id, _ := navigatorActivation(candidate); id == "history.undo" || id == "history.redo" {
		if owner := a.current(); owner != nil {
			operation = a.undoState(owner).Token
		}
	} else if id == "page.cancel" {
		if owner := a.current(); owner != nil && owner.current() != nil {
			p := owner.current()
			operation = fmt.Sprintf("%d:%d:%d:%d:%d", p.primaryJob.Seq, p.detailJob.Seq, p.fileJob.Seq, p.treeJob.Seq, p.searchReading.job.Seq)
		}
	}
	return cmdkernel.Key([]any{operation, a.commandRun(), a.navigator.query, a.navigator.category, source(a.current()), source(candidate.Owner), pageKey, refs, candidate.ID, candidate.Kind, candidate.Target, candidate.Path, candidate.Command, candidate.Disabled, a.commands.definitions.key})
}
