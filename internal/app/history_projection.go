package app

// Native mount. Assemble native history rows, theme, input fields and frame identity.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/refname"
	"xggit/internal/searchterm"
	"xggit/internal/tablecolumns"
	"xggit/internal/typeface"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

// Only Core retains original writable owners and executable requests. The
// renderer receives the detached model plus opaque keys and finite intentions.
type historyFrame struct {
	editBlocked       bool
	ownerKey          string
	locale            string
	model             historyview.Snapshot
	owner             *session
	page              *page
	epoch, instance   uint64
	run, scene, token string
	plan              *navigationMenuPlan
	rows              *historyrow.Document
}

func (f *historyFrame) tr(key string) string { return localeText([]string{f.locale})(key) }

type historyLanePalette [5]ui.Color

func (a *App) historyLaneColors(c *ui.Context) historyLanePalette {
	return a.colors.Graph(c.Theme().Dark)
}
func (colors historyLanePalette) color(key string) ui.Color {
	return (historyview.CommitStyle{Palette: colors}).Color(key)
}

func (a *App) historyScene(s *session, p *page) string {
	return a.pageMountScene("history", s, p)
}
func (a *App) historyFrameToken(s *session, p *page) string {
	return a.historyFrameTokenForMenu(s, p, a.navigationMenuToken(s))
}
func (a *App) historyFrameTokenForMenu(s *session, p *page, menuToken string) string {
	var locate historyLocateState
	if p.timeline.Find().Enabled && !p.hasComparisonTable() {
		locate = p.historyLocate()
	}
	return cmdkernel.Key([]any{a.historyScene(s, p), menuToken, historyProjectionToken(p), historySelectionToken(p), captureInputs(p), p.queries.Failed(), p.primaryJob.Seq, p.historyFilter().editable, p.timeline.Draft().Term(), p.timeline.TermSelection().Token(), locate.status, locate.failure, p.historyFindRevision, locate.generation, p.primaryJob.Busy, p.primaryJob.Err, a.exports.Slot().Seq, a.exports.Slot().Busy, a.prefs.HashLength, a.prefs.GraphLaneSpacing, a.prefs.Searches[recordKey(p.repo)], p.searchPanel, p.OnlyFile(), p.timeline.Follow(), p.historyReadingVersion, p.historyGraphReadingVersion, p.historyConditionReadingVersion, a.tabLayouts[p.Kind()].Revision(), p.Comparison(), p.compare.Only(), p.comparison().Observe()})
}
func historyMenuValues(items []navigationview.MenuItem) []historyview.MenuItem {
	out := make([]historyview.MenuItem, len(items))
	for i, item := range items {
		out[i] = historyview.MenuItem{Key: item.Key, Label: item.Label, Disabled: item.Disabled, Checked: item.Checked, Separator: item.Separator, Children: historyMenuValues(item.Children)}
	}
	return out
}
func (f *historyFrame) item(label, id string, args historyMenuInput, disabled, checked bool) historyview.MenuItem {
	if f.editBlocked {
		switch id {
		case "history.find", "history.search", "history.filter.add", "history.filters.clear":
			disabled = true
		}
	}
	if args.Repository == "" {
		args.Repository = f.ownerKey
	}
	if args.Page == "" {
		if definition, ok := findCommand(id); ok && (definition.page || slices.ContainsFunc(definition.Parameters, func(parameter feature.Parameter) bool { return parameter.Name == "page" })) {
			args.Page = f.page.ID()
		}
	}
	if f.plan.needsMenuPage(id, args.Page, commandInput{Kind: args.Kind, Panel: args.Panel}) {
		args.Page = f.plan.page.ID()
	}
	item := recordMenuItem(f.plan, label, id, args, disabled, checked)
	return historyview.MenuItem{Key: item.Key, Label: item.Label, Disabled: item.Disabled, Checked: item.Checked}
}
func (f *historyFrame) control(label, icon, id string, args historyMenuInput, disabled, selected bool) historyview.Control {
	item := f.item(label, id, args, disabled, selected)
	return historyview.Control{Key: item.Key, Label: label, Tooltip: label, Icon: icon, Disabled: item.Disabled, Selected: selected}
}
func (a *App) historyIdentityMenu(f *historyFrame, co gitread.Commit, role string) []historyview.MenuItem {
	id := co.Identity()
	name, email, prefix := co.Author, id.Email, "author"
	if role == "committer" {
		name, email, prefix = id.Committer, id.CommitterEmail, "committer"
	}
	missing := !co.SummaryOnly && strings.TrimSpace(name+email) == ""
	target := ""
	query := cmdexec.Text(searchterm.Identity(name, email))
	if co.SummaryOnly {
		target, query = co.OID, nil
	}
	return []historyview.MenuItem{
		f.item(f.tr("在当前页筛选此身份"), "identity.search", historyMenuInput{Kind: role, Target: target, Query: query, Name: name, Mode: "current"}, missing || !hasHistory(f.page), false),
		f.item(f.tr("在新标签页搜索此身份"), "identity.search", historyMenuInput{Kind: role, Target: target, Query: query, Name: name, Mode: "new"}, missing, false),
		{Separator: true}, f.item(f.tr("复制姓名"), "clipboard.copy", historyMenuInput{Kind: prefix + "-name", Target: co.OID}, !co.SummaryOnly && name == "", false), f.item(f.tr("复制邮箱"), "clipboard.copy", historyMenuInput{Kind: prefix + "-email", Target: co.OID}, !co.SummaryOnly && email == "", false),
	}
}
func (a *App) historyResultMenu(f *historyFrame) []historyview.MenuItem {
	p := f.page
	empty, selected := p.timeline.Len() == 0, len(selectedHistory(p)) == 0
	busy := p.primaryJob.Busy
	items := []historyview.MenuItem{f.item(f.tr("所选结果在新标签页打开"), "results.open", historyMenuInput{}, selected || busy, false), {Separator: true}}
	for _, format := range []string{"csv", "json"} {
		for _, mode := range []string{"all", "selected"} {
			label := "导出全部结果 · CSV…"
			if mode == "selected" {
				label = "导出所选结果 · CSV…"
			}
			if format == "json" {
				label = strings.Replace(label, "CSV", "JSON", 1)
			}
			disabled := empty
			if mode == "selected" {
				disabled = selected
			}
			items = append(items, f.item(f.tr(label), "results.export", historyMenuInput{Mode: mode, Format: format}, disabled || busy || a.exports.Slot().Busy, false))
		}
	}
	return items
}
func (a *App) historyRowMenus(f *historyFrame, co gitread.Commit, refs []refname.Badge) ([]historyview.MenuItem, []historyview.MenuItem) {
	items := []historyview.MenuItem{}
	for _, entry := range []struct{ label, kind string }{{"复制完整 message", "message"}, {"复制默认短 hash", "short-hash"}, {"复制完整 hash", "hash"}} {
		items = append(items, f.item(f.tr(entry.label), "clipboard.copy", historyMenuInput{Kind: entry.kind, Target: co.OID}, false, false))
	}
	items = append(items, f.item(f.tr("在新标签页查看相关分支 / tag"), "history.related.open", historyMenuInput{Target: co.OID}, !historyread.FixedRevision(co.OID), false))
	items = append(items, f.item(f.tr("完整提交信息"), "message.open", historyMenuInput{Target: co.OID}, false, false))
	identity := []historyview.MenuItem{{Label: f.tr("搜索作者"), Children: a.historyIdentityMenu(f, co, "author")}, {Label: f.tr("搜索提交者"), Children: a.historyIdentityMenu(f, co, "committer")}}
	normal := append(slices.Clone(items), identity...)
	author := append(a.historyIdentityMenu(f, co, "author"), historyview.MenuItem{Separator: true})
	author = append(author, items...)
	referenceItems := []historyview.MenuItem{}
	for _, badge := range refs {
		referenceItems = append(referenceItems, historyview.MenuItem{Label: badge.Text(), Children: historyMenuValues(a.badgeNavigationItems(f.plan, badge))})
	}
	finish := func(base []historyview.MenuItem) []historyview.MenuItem {
		if len(referenceItems) > 0 {
			base = append(base, historyview.MenuItem{Separator: true})
			base = append(base, referenceItems...)
		}
		base = append(base, historyview.MenuItem{Separator: true})
		disabled := co.Shallow && len(co.Parents) == 0
		for _, kind := range []string{"diff", "patch"} {
			label := "生成 Diff…"
			if kind == "patch" {
				label = "生成 Patch…"
			}
			base = append(base, f.item(f.tr(label), "artifact.open", historyMenuInput{Kind: kind, Target: co.OID}, disabled, false))
		}
		base = append(base, historyview.MenuItem{Separator: true})
		base = append(base, a.historyResultMenu(f)...)
		return base
	}
	return finish(normal), finish(author)
}
func (a *App) projectHistory(c *ui.Context, s *session, p *page) historyFrame {
	a.historyOwnerGuard(s, p)
	projection, selection := historyProjectionToken(p), historySelectionToken(p)
	f := historyFrame{ownerKey: a.repositoryCommandKey(s), locale: c.Locale(), owner: s, page: p, epoch: s.commandEpoch, instance: p.commandInstance, run: a.commandRun(), scene: a.historyScene(s, p), plan: a.newNavigationMenuPlan(s)}
	f.token = a.historyFrameTokenForMenu(s, p, f.plan.token)
	field := func(name, value, label, placeholder string) historyview.Field {
		key := pageFocusKey(p, name)
		return historyview.Field{Key: key, Lifetime: a.textLifetime(key), Value: value, Label: f.tr(label), Placeholder: f.tr(placeholder)}
	}
	v := historyview.Values{NoRowHover: a.prefs.NoListHover("history"), NoRecordHover: a.prefs.NoListHover("search-records"), ColumnsToken: a.historyColumnsState(p).Token, Scene: f.scene, Token: f.token, TargetKey: f.scene, Projection: projection, SelectionToken: selection, Kind: searchterm.KindID(p.timeline.Draft().Kind()), Regexp: p.timeline.Draft().Regexp(), OnlyFile: p.OnlyFile(), Follow: p.timeline.Follow(), FileHistory: p.Kind() == pagekind.File, FiltersOpen: p.timeline.FiltersOpen(), ConditionsHidden: p.timeline.ConditionsHidden(), RecordsOpen: p.searchPanel.Open(), Shallow: p.repo.Shallow, ShowRegexp: p.timeline.Draft().Kind() != "提交 ID / 引用", Count: historyCount(p, c.Locale()), CountTooltip: historyCountDetail(p, c.Locale()), Scope: historySearchScope(s, p, c.Locale()), Lanes: p.timeline.Lanes(), GraphLaneSpacing: historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing), HashWidth: float32(min(180, max(80, preferences.HashLength(a.prefs.HashLength)*7))), FocusField: p.timeline.ConditionFocus(), FocusSerial: p.historyFocusSerial, HoverAllowed: viewui.HoverAllowed(c)}
	if v.FocusField == "text" {
		v.FocusField = "query"
	}
	v.Query = field("query", p.timeline.Draft().Text(), "历史搜索", "输入搜索内容，按 / 选择类型…")
	display := p.displayedHistory()
	findState := p.activeHistoryFind()
	v.LocateMode, v.LocalSearch = findState.Enabled, display.mode != ""
	filter := p.historyFilter()
	f.editBlocked = !v.LocalSearch && !filter.editable
	v.FindInputDisabled = f.editBlocked && v.LocateMode
	v.SearchMode = []historyview.MenuItem{
		f.item(f.tr("过滤"), "history.find", historyMenuInput{Mode: "filter"}, false, !v.LocateMode),
		f.item(f.tr("定位"), "history.find", historyMenuInput{Mode: "locate"}, false, v.LocateMode),
	}
	if p.timeline.Draft().Kind() == "提交 ID / 引用" {
		v.Query.Placeholder = f.tr("提交 ID、分支或标签…")
	}
	if p.timeline.Draft().Kind() == "版本代码" {
		v.Query.Placeholder = f.tr("搜索版本代码…")
		v.CodeRevision = a.short(codeSearchRevision(s, p))
	}
	v.Path = field("path", p.timeline.Draft().Filter().Path, "文件路径", "文件路径（可留空）")
	v.Since = field("since", p.timeline.Draft().Filter().Since, "起始日期", "起始日期")
	v.Until = field("until", p.timeline.Draft().Filter().Until, "结束日期", "结束日期")
	v.RecordFilter = field("search-records", p.searchPanel.Filter(), "筛选搜索记录", "筛选搜索记录…")
	for _, kind := range []string{"提交", "提交信息", "作者", "提交者", "提交 ID", "分支或标签", "文件路径", "日期范围", "代码变更", "提交 ID / 引用", "版本代码"} {
		if v.LocateMode && (kind == "提交 ID / 引用" || kind == "版本代码") {
			continue
		}
		label := kind
		if kind == "提交" {
			label = "综合"
		} else if kind == "提交 ID / 引用" {
			label = "跳转"
		}
		v.Kinds = append(v.Kinds, historyview.Choice{ID: searchterm.KindID(kind), Label: f.tr(label)})
	}
	v.Selected, v.Cursor = display.selected, display.cursor
	// No native widget or mutable business reference leaves Core.
	v.Reading = historyview.Reading{Rows: historyReadingRowsToken(p), Version: p.historyReadingVersion, ColumnsVersion: a.tabLayouts[p.Kind()].Revision(), GraphVersion: p.historyGraphReadingVersion, ConditionVersion: p.historyConditionReadingVersion, Position: p.timeline.Position(), Columns: tablecolumns.Of(tablecolumns.Columns(a.tabLayouts[p.Kind()].Primary)), GraphX: p.timeline.GraphX(), ConditionX: p.timeline.ConditionX(), ConditionY: p.timeline.ConditionY(), RevealSerial: p.historyRevealSerial, RevealIndex: p.historyRevealIndex, RevealAlign: uint8(p.historyRevealAlign)}
	v.Search = f.control(f.tr("搜索"), "search", "history.search", historyMenuInput{}, false, false)
	clearID := "history.search"
	if p.timeline.Draft().Kind() == "提交 ID / 引用" || p.timeline.Draft().Kind() == "版本代码" {
		clearID = "search.input"
	}
	v.ClearQuery = f.control(f.tr("清除历史搜索"), "close", clearID, historyMenuInput{Query: cmdexec.Text("")}, false, false)
	v.RegexpControl = f.control(f.tr("正则表达式"), "regex", "search.input", historyMenuInput{Regexp: cmdexec.Bool(!p.timeline.Draft().Regexp())}, false, p.timeline.Draft().Regexp())
	v.Records = f.control(f.tr("搜索记录与收藏"), "clock", "layout.panel", historyMenuInput{Panel: "search-records", Visible: cmdexec.Bool(!p.searchPanel.Open())}, false, false)
	v.AddFilter = f.control(f.tr("添加筛选"), "", "history.filter.add", historyMenuInput{Path: p.timeline.Draft().Filter().Path, Since: p.timeline.Draft().Filter().Since, Until: p.timeline.Draft().Filter().Until}, p.timeline.Draft().Filter() == (gitread.HistoryFilter{}), false)
	v.CloseFilters = f.control(f.tr("关闭筛选条"), "close", "layout.panel", historyMenuInput{Panel: "filters", Visible: cmdexec.Bool(false)}, false, false)
	v.OnlyFileControl = f.control(f.tr("详情仅看此文件"), "", "file.history.configure", historyMenuInput{OnlyFile: cmdexec.Bool(!p.OnlyFile())}, false, p.OnlyFile())
	v.FollowControl = f.control(f.tr("追溯改名前的历史"), "", "file.history.configure", historyMenuInput{Follow: cmdexec.Bool(!p.timeline.Follow())}, false, p.timeline.Follow())
	v.More = []historyview.MenuItem{f.item(f.tr("日期优先（保持父子顺序）"), "history.order", historyMenuInput{Sort: "date"}, false, p.timeline.Criteria().Order != "topo"), f.item(f.tr("拓扑分组（连续展示支线）"), "history.order", historyMenuInput{Sort: "topo"}, false, p.timeline.Criteria().Order == "topo"), {Separator: true}, f.item(f.tr("路径与日期…"), "layout.panel", historyMenuInput{Panel: "filters", Visible: cmdexec.Bool(!p.timeline.FiltersOpen())}, false, p.timeline.FiltersOpen()), f.item(f.tr("清除历史条件"), "history.filters.clear", historyMenuInput{}, false, false)}
	v.ResultMenu = a.historyResultMenu(&f)
	if a.sidebarHidden() && s.current() == p {
		scope, explanation := historyScope(s, c.Locale())
		v.ScopeLabel, v.ScopeTip = scope, f.tr("历史：")+scope+"\n"+explanation
	}
	find := display.find
	var locate historyLocateState
	if !v.LocalSearch {
		find = p.findInHistoryList(display.historyListProjection, findState)
		if v.LocateMode {
			locate = p.historyLocate()
		}
	}
	var count int
	if v.LocateMode || v.LocalSearch {
		v.FindScope = f.tr("在当前筛选范围内定位，含折叠和未显示的提交")
		v.Query = field("query", findState.Query, "定位历史匹配项", "输入定位词，按 / 选择类型…")
		v.Query.Lifetime += "/locate"
		if v.LocalSearch {
			v.FindScope = f.tr("搜索当前比较列表")
			v.Query = field("query", findState.Query, "搜索当前比较列表", "搜索当前列表中的提交、作者或 ID…")
			v.Query.Lifetime += "/comparison-list"
		}
		var index int
		index, count = find.Position(findState.Current)
		if index > 0 {
			v.FindTarget = findState.Current
		}
		if p.historyFindReveal != 0 && p.historyFindReveal == p.historyRevealSerial {
			v.Reading.RevealIndex = -1
			if index > 0 {
				switch {
				case v.LocalSearch && !v.LocateMode:
					v.Reading.RevealIndex = index - 1
				case v.LocalSearch:
					v.Reading.RevealIndex = find.Hit(index - 1).Row
				default:
					if current, ok := historyProjection(p).index.Lookup(findState.Current); ok {
						v.Reading.RevealIndex = current
					}
				}
			}
		}
		if strings.TrimSpace(findState.Query) != "" || findState.Pinned != "" {
			v.FindStatus = fmt.Sprintf("%d / %d", index, count)
			if index == 0 {
				v.FindStatus = fmt.Sprintf(f.tr("%d 处"), count)
			}
			if count == 0 {
				v.FindStatus = f.tr("无匹配")
				if !v.LocalSearch && p.historyIndex == nil {
					if p.timeline.Visible() < p.timeline.Len() {
						v.FindStatus = f.tr("可见提交中无匹配")
					} else if p.timeline.More() || p.timeline.Start() > 0 {
						v.FindStatus = fmt.Sprintf(f.tr("已加载 %d 条中无匹配"), p.timeline.Len())
					}
				}
			}
		}
		v.ClearQuery = f.control(f.tr("清除定位词"), "close", "history.find", historyMenuInput{Query: cmdexec.Text("")}, false, false)
		canStep := count > 0
		if !v.LocalSearch {
			canStep = locate.canStep(count)
		}
		v.Search = f.control(f.tr("下一个命中"), "down", "history.find", historyMenuInput{Direction: "next"}, !canStep, false)
		v.Navigation = []historyview.Control{f.control(f.tr("上一个命中"), "up", "history.find", historyMenuInput{Direction: "previous"}, !canStep, false)}
	} else if p.timeline.Criteria().Text != "" || p.timeline.ExactCount() > 0 {
		v.Navigation = []historyview.Control{f.control(f.tr("上一个搜索结果"), "up", "search.navigate", historyMenuInput{Direction: "previous"}, p.timeline.Visible() == 0 || p.timeline.Row() <= 0 || p.primaryJob.Busy, false), f.control(f.tr("下一个搜索结果"), "down", "search.navigate", historyMenuInput{Direction: "next"}, p.timeline.Visible() == 0 || p.timeline.Row() >= p.timeline.Visible()-1 && !p.timeline.More() || p.primaryJob.Busy, false)}
	}
	if p.timeline.More() {
		v.LoadControls = append(v.LoadControls, f.control(f.tr("加载更多"), "", "history.load", historyMenuInput{Mode: "next"}, p.primaryJob.Busy, false))
	}
	if p.timeline.More() || p.timeline.Start() > 0 {
		v.LoadControls = append(v.LoadControls, f.control(f.tr("加载全部"), "", "history.load", historyMenuInput{Mode: "all"}, p.primaryJob.Busy, false))
	}
	if p.timeline.Selected().Len() == 2 {
		v.Compare = f.control(f.tr("固定比较"), "", "comparison.pin", historyMenuInput{}, false, false)
		if p.comparison().Explicit() {
			v.LoadControls = append(v.LoadControls, f.control(f.tr("仅显示比较项"), "", "layout.panel", historyMenuInput{Panel: "comparison-items", Visible: cmdexec.Bool(true)}, false, false))
		}
	} else if p.timeline.Selected().Len() > 2 {
		v.SelectionWarning = fmt.Sprintf(f.tr("已选 %d 个提交 · 选 1 个查看详情，选 2 个比较"), p.timeline.Selected().Len())
	}
	if p.timeline.Len() == 0 && !p.primaryJob.Busy && p.primaryJob.Err == "" {
		v.Empty = f.tr("没有匹配的提交 · 调整搜索或筛选条件")
	}
	// The active filter already owns a status and retry action in its input.
	if failed := filter.failure; failed != nil {
		if !filter.inline {
			label := f.tr("重试失败查询")
			if filter.status == "canceled" {
				v.JobError, label = f.tr("已取消"), f.tr("重试")
			} else {
				v.JobError = f.tr("查询失败：") + failed.Query.SearchLabel() + " · " + jobErrorLabel(c, failed.Error)
			}
			v.JobControls = append(v.JobControls, f.control(label, "refresh", "page.query.retry", historyMenuInput{}, filter.action != "retry", false))
		}
	} else if p.primaryJob.Err != "" {
		v.JobError = jobErrorFor(c, p.primaryReadSlot())
	}
	palette := a.historyLaneColors(c)
	a.historyDetails(&f, c, &v, palette)
	a.historySearchBar(&f, &v, locate, count)
	if v.Progress != "" {
		progress := p.filterProgress
		busy := p.primaryJob.Busy
		if v.LocateMode {
			progress = locate.progress
			busy = progress != nil
		}
		if n, total := progress.Counts(); busy && total > 0 {
			v.Progress += fmt.Sprintf(" %d/%d", n, total)
			c.After(120 * time.Millisecond)
		}
	}
	comparisonHistoryControls(&f, &v, display.historyListProjection)
	if v.ComparisonOpen && !v.LocateMode && find.Query() != "" {
		v.FilterCount = fmt.Sprintf(f.tr("显示 %d / %d"), display.layout.Len(), display.unfiltered)
	}
	comparing := v.ComparisonView != ""
	layout, shared := display.layout, display.shared
	if comparing {
		v.Reading.Rows = display.key
		v.Lanes = layout.Lanes()
		if v.JobError == "" && v.Empty == "" && layout.Len() == 0 && find.Query() != "" && !v.LocateMode {
			v.Empty = f.tr("无匹配")
		}
	}
	now := time.Now()
	rowKey := cmdkernel.Key([]any{v.Reading.Rows, s.repo.Location(), p.repo.Location(), s.repo.Head, p.timeline.Criteria().Kind, p.timeline.Criteria().Text, p.timeline.Criteria().Regexp, s.referencesToken(), s.repo.Branch, a.prefs.HashLength, a.colors.Key(), c.Theme().Dark, c.Locale(), now.Format("2006-01-02 15:04")})
	owner := historyRowsOwner{epoch: f.epoch, instance: f.instance, comparison: comparing}
	cached := a.historyRows.slot(owner)
	rebuildRows := cached.key != rowKey || !p.primaryJob.Busy && cached.generation != p.primaryJob.Seq
	if rebuildRows {
		subject, author := p.historyFieldMatcher("subject"), p.historyFieldMatcher("author")
		var doc historyrow.Document
		if comparing {
			// Comparison filters can have their own order and row set.
			doc = layout.Document(subject, author)
		} else {
			// History installations and folds replace the entire graph.
			// Share only the immutable rows and index of this generation.
			doc = p.timeline.Document(historyProjection(p).index, subject, author)
		}
		groups := visibleCommitBadges(s, doc)
		badges := make(map[string][]historyview.Badge, len(groups))
		for id, refs := range groups {
			badges[id] = a.historyBadgeValues(c, refs)
		}
		var sides []string
		if display.fixed && v.ComparisonOpen && p.comparison().Observe().Status == "ready" {
			sides = make([]string, doc.Count())
			labels := map[string]string{"old": f.tr("旧侧"), "new": f.tr("新侧"), "common": f.tr("共同")}
			for oid, side := range p.compare.Timeline().Sides() {
				if i, ok := doc.Index(oid); ok {
					sides[i] = labels[side]
				}
			}
		}
		style := historyview.CommitStyle{Sides: sides, Projection: projection, Head: s.repo.Head, Short: preferences.HashLength(a.prefs.HashLength), Palette: palette, Text: historyTextFormat(c.Locale()), Now: now, Shared: shared}
		*cached = historyRowsProjection{owner: owner, key: rowKey, model: historyview.NewCommitRows(doc, style, badges), commits: &doc}
		if !comparing {
			cached.lineage = p.timeline.Lineage(p.historyProjection.index)
		}
		if !comparing && p.timeline.Visible() > historyRowsCacheRows && p.timeline.Len() <= parkedHistoryCommits &&
			cached.lineage.ParentCount() <= parkedHistoryParents && len(s.refs) <= parkedHistoryRefs {
			cached.parkedProjection = p.historyProjection.projection
		}
	}
	if rebuildRows || cached.cursor != v.Cursor {
		flags := cached.lineage.Related(v.Cursor)
		// Build preserves commit order and only drops rows hidden by folding.
		if !comparing && len(flags) > 0 && p.timeline.Visible() != p.timeline.Len() {
			visible := make([]uint8, p.timeline.Visible())
			for i := range p.timeline.Visible() {
				if pos, ok := cached.lineage.Lookup(p.timeline.VisibleID(i)); ok {
					visible[i] = flags[pos]
				}
			}
			flags = visible
		}
		cached.hiddenOwner = ""
		if !comparing && v.Cursor != "" && p.timeline.Row() < 0 && len(p.timeline.Folds()) > 0 {
			index := p.timeline.FoldIndex()
			for i, visibleID := range p.timeline.VisibleIDs() {
				if p.timeline.HiddenCount(i) > 0 && index.Foldable(visibleID)[v.Cursor] {
					cached.hiddenOwner = visibleID
					break
				}
			}
		}
		cached.cursor = v.Cursor
		cached.focused = cached.model.WithCommitFocus(flags)
	}
	cached.generation = p.primaryJob.Seq
	f.rows = cached.commits
	if !comparing {
		if cached.hiddenOwner != "" && p.timeline.Row() < 0 && p.timeline.Selected().Has(v.Cursor) {
			v.HiddenOwner = cached.hiddenOwner
			v.LoadControls = append([]historyview.Control{f.control(f.tr("当前选择已折叠 · 展开定位"), "", "history.fold", historyMenuInput{Mode: "reveal", ProjectionToken: projection}, false, false)}, v.LoadControls...)
		}
		v.TableMenu = []historyview.MenuItem{f.item(f.tr("全部折叠（当前已加载区域）"), "history.fold", historyMenuInput{Mode: "collapse-all", ProjectionToken: projection}, false, false), f.item(f.tr("全部展开"), "history.fold", historyMenuInput{Mode: "expand-all", ProjectionToken: projection}, false, false)}
	}
	background, highlight := a.colors.Match(c.Theme().Dark)
	paint := a.paint(c)
	style := historyview.Style{Avatars: a.avatarProjection(c, p), GraphFocus: paint.Icon("branch"), GraphFocusText: c.Theme().AccentText, GraphFocusBackground: c.Theme().Accent, HighlightBackground: background, GraphBackground: c.Theme().Background, Highlight: highlight, InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"), MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border")}
	style.Font, style.FontSize = typeface.Of(a.prefs.Typefaces, "history", "", 0)
	icons := []historyview.Icon{}
	for name, image := range appIcons {
		icons = append(icons, historyview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	labels := map[string]string{}
	for _, label := range []string{"↑↓ 选择 · ↵ 执行搜索", "确认清除本仓库全部未收藏记录", "没有匹配的记录", "含当前选择", "范围", "当前文件", "共同提交", "返回", "收起", "正文命中", "过滤", "定位", "过滤：只显示匹配项", "定位：列表不变，跳到匹配项", "搜索模式", "分支图", "调整「%s」列宽", "自定义间距", "间距（点）", "请输入 16–48 点的整数", "取消", "应用"} {
		labels[label] = f.tr(label)
	}
	for _, label := range []string{"恢复综合搜索", "移除类型，保留搜索草稿", "综合", "提交者", "选择分组，右键编辑", "选择搜索类型", "/ 选择类型；默认综合搜索", "筛选搜索类型", "输入类型名称…", "综合：提交、作者、日期、ID、分支", "没有匹配的搜索类型", "调整列布局", "提交", "作者", "日期", "历史列表", "分支图横向滚动", "横向滚动查看分支图", "调整分支图列宽", "点击折叠支线", "已折叠 %d 条 · 点击展开", "仅此文件", "跟随重命名", "浅克隆", "仅显示本地已有历史；更早提交未包含在此克隆中", "结果", "结果操作", "更多", "没有搜索记录", "搜索记录与收藏", "当前筛选条件", "起", "止", "复制提交号", "复制提交信息", "或", "完整提交信息", "提交信息浮层", "提交信息正文", "复制完整 hash", "复制完整 message", "查看此提交的全部引用", "引用详情浮层", "此提交的引用", "引用列表", "⇄ 本地分支与上游指向同一提交，已合并显示", "正文", "作者", "查看正文命中", "提交正文 · 命中 %d 处", "关闭", "正文命中内容"} {
		labels[label] = f.tr(label)
	}
	model := cached.focused
	if !comparing {
		var terms []gitread.HistoryTerm
		var key string
		if v.LocateMode {
			terms, key = locate.terms, locate.key
		}
		locating := len(terms) > 0
		if !locating {
			terms = p.timeline.Terms()
			key = gitread.EncodeTerms(terms)
		}
		if len(terms) > 0 || p.enrich.state.Blocks().Len() > 0 {
			blocks := p.enrich.state.Blocks()
			if !p.enrich.state.Current(p.historyIndex) {
				blocks = history.Messages{}
			}
			patterns := p.cachedHistoryHighlights(key, terms)
			doc := blocks.Document(*cached.commits, patterns)
			if locating {
				if matches := locate.matches; matches != nil {
					doc = matches.Highlight(doc)
					// Git may have matched an email, a mailmapped identity or
					// another field with no visible range in a summary row.
					v.LocateHint = f.tr("命中")
					if len(terms) == 1 && terms[0].Kind == "作者" && patterns["author"] != nil {
						v.LocateHint = f.tr("作者命中")
					} else if len(terms) == 1 && terms[0].Kind == "提交者" && patterns["committer"] != nil {
						v.LocateHint = f.tr("提交者命中")
					}
				} else if history.DeferHighlights(terms) {
					doc = doc.WithLocate(map[string]struct{}{}, false, nil)
				}
			}
			model = model.WithSearchDocument(doc)
			find = historyFindCache{}
		}
	}
	f.model = model.Reframe(v, style, icons, labels).WithFind(find.Matcher())
	if rebuildRows {
		a.historyRows.trim()
	}
	return f
}

type historyMenuInput struct {
	cmdexec.Empty
	Format          string  `json:"format,omitempty"`
	OnlyFile        *bool   `json:"onlyFile,omitempty"`
	Follow          *bool   `json:"follow,omitempty"`
	Job             string  `json:"job,omitempty"`
	Generation      string  `json:"generation,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Name            string  `json:"name,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
	Since           string  `json:"since,omitempty"`
	Until           string  `json:"until,omitempty"`
}
