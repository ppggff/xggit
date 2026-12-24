package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/pagekind"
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
	colors := historyLanePalette{ui.Hex("#76b5c5"), ui.Hex("#c9a86a"), ui.Hex("#a899d4"), ui.Hex("#81b798"), ui.Hex("#cf8d9c")}
	if !c.Theme().Dark {
		colors = historyLanePalette{ui.Hex("#267288"), ui.Hex("#946a20"), ui.Hex("#6d51a2"), ui.Hex("#32794b"), ui.Hex("#a3475f")}
	}
	for i := range colors {
		colors[i] = a.themeColor(fmt.Sprint("graph.", i+1), colors[i])
	}
	return colors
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
	if p.historyFind.Enabled && !p.hasComparisonTable() {
		locate = p.historyLocate()
	}
	return cmdkernel.Key([]any{a.historyScene(s, p), menuToken, historyProjectionToken(p), historySelectionToken(p), captureInputs(p), p.failedQuery, p.primaryJob.Seq, p.historyFilter().editable, p.draft.Term(), p.termSelection.token(), locate.status, locate.failure, p.historyFindRevision, locate.generation, p.primaryJob.Busy, p.primaryJob.Err, a.exportJob.Seq, a.exportJob.Busy, a.prefs.HashLength, a.prefs.GraphLaneSpacing, a.prefs.Searches[recordKey(p.repo)], p.searchRecords, p.onlyFile, p.follow, p.historyReadingVersion, p.historyGraphReadingVersion, p.historyConditionReadingVersion, a.tabLayouts[p.kind].revision, p.Comparison, p.comparisonOnly, p.comparisonHistoryObservation()})
}
func historyMenuValues(items []navigationview.MenuItem) []historyview.MenuItem {
	out := make([]historyview.MenuItem, len(items))
	for i, item := range items {
		out[i] = historyview.MenuItem{Key: item.Key, Label: item.Label, Disabled: item.Disabled, Checked: item.Checked, Separator: item.Separator, Children: historyMenuValues(item.Children)}
	}
	return out
}
func (f *historyFrame) item(label, id string, args cmdexec.Args, disabled, checked bool) historyview.MenuItem {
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
			args.Page = f.page.id
		}
	}
	item := f.plan.item(label, id, args, disabled, checked)
	return historyview.MenuItem{Key: item.Key, Label: item.Label, Disabled: item.Disabled, Checked: item.Checked}
}
func (f *historyFrame) control(label, icon, id string, args cmdexec.Args, disabled, selected bool) historyview.Control {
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
	query := cmdexec.Text(identityQuery(name, email))
	if co.SummaryOnly {
		target, query = co.OID, nil
	}
	return []historyview.MenuItem{
		f.item(f.tr("在当前页筛选此身份"), "identity.search", cmdexec.Args{Kind: role, Target: target, Query: query, Name: name, Mode: "current"}, missing || !hasHistory(f.page), false),
		f.item(f.tr("在新标签页搜索此身份"), "identity.search", cmdexec.Args{Kind: role, Target: target, Query: query, Name: name, Mode: "new"}, missing, false),
		{Separator: true}, f.item(f.tr("复制姓名"), "clipboard.copy", cmdexec.Args{Kind: prefix + "-name", Target: co.OID}, !co.SummaryOnly && name == "", false), f.item(f.tr("复制邮箱"), "clipboard.copy", cmdexec.Args{Kind: prefix + "-email", Target: co.OID}, !co.SummaryOnly && email == "", false),
	}
}
func (a *App) historyResultMenu(f *historyFrame) []historyview.MenuItem {
	p := f.page
	empty, selected := len(p.commits) == 0, len(selectedHistory(p)) == 0
	busy := p.primaryJob.Busy
	items := []historyview.MenuItem{f.item(f.tr("所选结果在新标签页打开"), "results.open", cmdexec.Args{}, selected || busy, false), {Separator: true}}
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
			items = append(items, f.item(f.tr(label), "results.export", cmdexec.Args{Mode: mode, Format: format}, disabled || busy || a.exportJob.Busy, false))
		}
	}
	return items
}
func (a *App) historyRowMenus(f *historyFrame, co gitread.Commit, refs []refBadge) ([]historyview.MenuItem, []historyview.MenuItem) {
	items := []historyview.MenuItem{}
	for _, entry := range []struct{ label, kind string }{{"复制完整 message", "message"}, {"复制默认短 hash", "short-hash"}, {"复制完整 hash", "hash"}} {
		items = append(items, f.item(f.tr(entry.label), "clipboard.copy", cmdexec.Args{Kind: entry.kind, Target: co.OID}, false, false))
	}
	items = append(items, f.item(f.tr("在新标签页查看相关分支 / tag"), "history.related.open", cmdexec.Args{Target: co.OID}, !fixedFileRevision(co.OID), false))
	items = append(items, f.item(f.tr("完整提交信息"), "message.open", cmdexec.Args{Target: co.OID}, false, false))
	identity := []historyview.MenuItem{{Label: f.tr("搜索作者"), Children: a.historyIdentityMenu(f, co, "author")}, {Label: f.tr("搜索提交者"), Children: a.historyIdentityMenu(f, co, "committer")}}
	normal := append(slices.Clone(items), identity...)
	author := append(a.historyIdentityMenu(f, co, "author"), historyview.MenuItem{Separator: true})
	author = append(author, items...)
	referenceItems := []historyview.MenuItem{}
	for _, badge := range refs {
		referenceItems = append(referenceItems, historyview.MenuItem{Label: badgeLabel(badge), Children: historyMenuValues(a.badgeNavigationItems(f.plan, badge))})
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
			base = append(base, f.item(f.tr(label), "artifact.open", cmdexec.Args{Kind: kind, Target: co.OID}, disabled, false))
		}
		base = append(base, historyview.MenuItem{Separator: true})
		base = append(base, a.historyResultMenu(f)...)
		return base
	}
	return finish(normal), finish(author)
}
func historyColumnValues(layout ui.TableLayout) historyview.ColumnLayout {
	out := historyview.ColumnLayout{Order: slices.Clone(layout.Order)}
	keys := slices.Collect(maps.Keys(layout.Widths))
	slices.Sort(keys)
	for _, key := range keys {
		out.Widths = append(out.Widths, historyview.ColumnWidth{ID: key, Width: layout.Widths[key]})
	}
	return out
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
	v := historyview.Values{NoRowHover: a.prefs.noListHover("history"), NoRecordHover: a.prefs.noListHover("search-records"), ColumnsToken: a.historyColumnsState(p).Token, Scene: f.scene, Token: f.token, TargetKey: f.scene, Projection: projection, SelectionToken: selection, Kind: commandSearchKindID(p.draft.Kind()), Regexp: p.draft.Regexp(), OnlyFile: p.onlyFile, Follow: p.follow, FileHistory: p.kind == pagekind.File, FiltersOpen: p.filtersOpen, ConditionsHidden: p.conditionsHidden, RecordsOpen: p.searchRecords.open, Shallow: p.repo.Shallow, ShowRegexp: p.draft.Kind() != "提交 ID / 引用", Count: historyCount(p, c.Locale()), CountTooltip: historyCountDetail(p, c.Locale()), Scope: historySearchScope(s, p, c.Locale()), Lanes: p.graph.Lanes, GraphLaneSpacing: historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing), HashWidth: float32(min(180, max(80, hashLength(a.prefs.HashLength)*7))), FocusField: p.conditionFocus, FocusSerial: p.historyFocusSerial, HoverAllowed: viewui.HoverAllowed(c)}
	if v.FocusField == "text" {
		v.FocusField = "query"
	}
	v.Query = field("query", p.draft.Text(), "历史搜索", "输入搜索内容，按 / 选择类型…")
	display := p.displayedHistory()
	findState := *p.activeHistoryFind()
	v.LocateMode, v.LocalSearch = findState.Enabled, display.mode != ""
	filter := p.historyFilter()
	f.editBlocked = !v.LocalSearch && !filter.editable
	v.FindInputDisabled = f.editBlocked && v.LocateMode
	v.SearchMode = []historyview.MenuItem{
		f.item(f.tr("过滤"), "history.find", cmdexec.Args{Mode: "filter"}, false, !v.LocateMode),
		f.item(f.tr("定位"), "history.find", cmdexec.Args{Mode: "locate"}, false, v.LocateMode),
	}
	if p.draft.Kind() == "提交 ID / 引用" {
		v.Query.Placeholder = f.tr("提交 ID、分支或标签…")
	}
	if p.draft.Kind() == "版本代码" {
		v.Query.Placeholder = f.tr("搜索版本代码…")
		v.CodeRevision = a.short(codeSearchRevision(s, p))
	}
	v.Path = field("path", p.draft.Filter().Path, "文件路径", "文件路径（可留空）")
	v.Since = field("since", p.draft.Filter().Since, "起始日期", "起始日期")
	v.Until = field("until", p.draft.Filter().Until, "结束日期", "结束日期")
	v.RecordFilter = field("search-records", p.searchRecords.filter, "筛选搜索记录", "筛选搜索记录…")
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
		v.Kinds = append(v.Kinds, historyview.Choice{ID: commandSearchKindID(kind), Label: f.tr(label)})
	}
	v.Selected, v.Cursor = display.selected, display.cursor
	// No native widget or mutable business reference leaves Core.
	v.Reading = historyview.Reading{Rows: historyReadingRowsToken(p), Version: p.historyReadingVersion, ColumnsVersion: a.tabLayouts[p.kind].revision, GraphVersion: p.historyGraphReadingVersion, ConditionVersion: p.historyConditionReadingVersion, Position: p.historyPosition, Columns: historyColumnValues(a.tabLayouts[p.kind].Primary), GraphX: p.graphX, ConditionX: p.historyConditionX, ConditionY: p.historyConditionY, RevealSerial: p.historyRevealSerial, RevealIndex: p.historyRevealIndex, RevealAlign: uint8(p.historyRevealAlign)}
	v.Search = f.control(f.tr("搜索"), "search", "history.search", cmdexec.Args{}, false, false)
	clearID := "history.search"
	if p.draft.Kind() == "提交 ID / 引用" || p.draft.Kind() == "版本代码" {
		clearID = "search.input"
	}
	v.ClearQuery = f.control(f.tr("清除历史搜索"), "close", clearID, cmdexec.Args{Query: cmdexec.Text("")}, false, false)
	v.RegexpControl = f.control(f.tr("正则表达式"), "regex", "search.input", cmdexec.Args{Regexp: cmdexec.Bool(!p.draft.Regexp())}, false, p.draft.Regexp())
	v.Records = f.control(f.tr("搜索记录与收藏"), "clock", "layout.panel", cmdexec.Args{Panel: "search-records", Visible: cmdexec.Bool(!p.searchRecords.open)}, false, false)
	v.AddFilter = f.control(f.tr("添加筛选"), "", "history.filter.add", cmdexec.Args{Path: p.draft.Filter().Path, Since: p.draft.Filter().Since, Until: p.draft.Filter().Until}, p.draft.Filter() == (gitread.HistoryFilter{}), false)
	v.CloseFilters = f.control(f.tr("关闭筛选条"), "close", "layout.panel", cmdexec.Args{Panel: "filters", Visible: cmdexec.Bool(false)}, false, false)
	v.OnlyFileControl = f.control(f.tr("详情仅看此文件"), "", "file.history.configure", cmdexec.Args{OnlyFile: cmdexec.Bool(!p.onlyFile)}, false, p.onlyFile)
	v.FollowControl = f.control(f.tr("追溯改名前的历史"), "", "file.history.configure", cmdexec.Args{Follow: cmdexec.Bool(!p.follow)}, false, p.follow)
	v.More = []historyview.MenuItem{f.item(f.tr("日期优先（保持父子顺序）"), "history.order", cmdexec.Args{Sort: "date"}, false, p.query.Order != "topo"), f.item(f.tr("拓扑分组（连续展示支线）"), "history.order", cmdexec.Args{Sort: "topo"}, false, p.query.Order == "topo"), {Separator: true}, f.item(f.tr("路径与日期…"), "layout.panel", cmdexec.Args{Panel: "filters", Visible: cmdexec.Bool(!p.filtersOpen)}, false, p.filtersOpen), f.item(f.tr("清除历史条件"), "history.filters.clear", cmdexec.Args{}, false, false)}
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
		index, count = find.position(findState.Current)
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
					v.Reading.RevealIndex = find.hits[index-1].row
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
					if len(p.graph.Rows) < len(p.commits) {
						v.FindStatus = f.tr("可见提交中无匹配")
					} else if p.more || p.historyStart > 0 {
						v.FindStatus = fmt.Sprintf(f.tr("已加载 %d 条中无匹配"), len(p.commits))
					}
				}
			}
		}
		v.ClearQuery = f.control(f.tr("清除定位词"), "close", "history.find", cmdexec.Args{Query: cmdexec.Text("")}, false, false)
		canStep := count > 0
		if !v.LocalSearch {
			canStep = locate.canStep(count)
		}
		v.Search = f.control(f.tr("下一个命中"), "down", "history.find", cmdexec.Args{Direction: "next"}, !canStep, false)
		v.Navigation = []historyview.Control{f.control(f.tr("上一个命中"), "up", "history.find", cmdexec.Args{Direction: "previous"}, !canStep, false)}
	} else if p.query.Text != "" || len(p.query.Exact) > 0 {
		v.Navigation = []historyview.Control{f.control(f.tr("上一个搜索结果"), "up", "search.navigate", cmdexec.Args{Direction: "previous"}, len(p.graph.Rows) == 0 || p.row <= 0 || p.primaryJob.Busy, false), f.control(f.tr("下一个搜索结果"), "down", "search.navigate", cmdexec.Args{Direction: "next"}, len(p.graph.Rows) == 0 || p.row >= len(p.graph.Rows)-1 && !p.more || p.primaryJob.Busy, false)}
	}
	if p.more {
		v.LoadControls = append(v.LoadControls, f.control(f.tr("加载更多"), "", "history.load", cmdexec.Args{Mode: "next"}, p.primaryJob.Busy, false))
	}
	if p.more || p.historyStart > 0 {
		v.LoadControls = append(v.LoadControls, f.control(f.tr("加载全部"), "", "history.load", cmdexec.Args{Mode: "all"}, p.primaryJob.Busy, false))
	}
	if p.selected.Len() == 2 {
		v.Compare = f.control(f.tr("固定比较"), "", "comparison.pin", cmdexec.Args{}, false, false)
		if p.explicitCommitComparison() {
			v.LoadControls = append(v.LoadControls, f.control(f.tr("仅显示比较项"), "", "layout.panel", cmdexec.Args{Panel: "comparison-items", Visible: cmdexec.Bool(true)}, false, false))
		}
	} else if p.selected.Len() > 2 {
		v.SelectionWarning = fmt.Sprintf(f.tr("已选 %d 个提交 · 选 1 个查看详情，选 2 个比较"), p.selected.Len())
	}
	if len(p.commits) == 0 && !p.primaryJob.Busy && p.primaryJob.Err == "" {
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
			v.JobControls = append(v.JobControls, f.control(label, "refresh", "page.query.retry", cmdexec.Args{}, filter.action != "retry", false))
		}
	} else if p.primaryJob.Err != "" {
		v.JobError = jobErrorFor(c, &p.primaryJob)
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
	if v.ComparisonOpen && !v.LocateMode && find.query != "" {
		v.FilterCount = fmt.Sprintf(f.tr("显示 %d / %d"), len(display.layout.Rows), display.unfiltered)
	}
	comparing := v.ComparisonView != ""
	layout, shared := display.layout, display.shared
	if comparing {
		v.Reading.Rows = display.key
		v.Lanes = layout.Lanes
		if v.JobError == "" && v.Empty == "" && len(layout.Rows) == 0 && find.query != "" && !v.LocateMode {
			v.Empty = f.tr("无匹配")
		}
	}
	now := time.Now()
	rowKey := cmdkernel.Key([]any{v.Reading.Rows, s.repo.Location(), p.repo.Location(), s.repo.Head, p.query.Kind, p.query.Text, p.query.Regexp, s.navigationReferencesToken(), s.repo.Branch, a.prefs.HashLength, a.displayTheme(), c.Theme().Dark, c.Locale(), now.Format("2006-01-02 15:04")})
	owner := historyRowsOwner{epoch: f.epoch, instance: f.instance, comparison: comparing}
	cached := a.historyRows.slot(owner)
	rebuildRows := cached.key != rowKey || !p.primaryJob.Busy && cached.generation != p.primaryJob.Seq
	if rebuildRows {
		subject, author := p.historyFieldMatcher("subject"), p.historyFieldMatcher("author")
		var doc historyrow.Document
		if comparing {
			// Comparison filters can have their own order and row set.
			doc = historyrow.Freeze(layout, nil, nil, subject, author)
		} else {
			// History installations and folds replace the entire graph.
			// Share only the immutable rows and index of this generation.
			doc = historyrow.FromPublished(p.graph, historyProjection(p).index, p.canFold, p.folds, subject, author)
		}
		groups := visibleCommitBadges(s, doc)
		badges := make(map[string][]historyview.Badge, len(groups))
		for id, refs := range groups {
			badges[id] = a.historyBadgeValues(c, refs)
		}
		var sides []string
		if display.fixed && v.ComparisonOpen && p.comparisonHistoryObservation().Status == "ready" {
			sides = make([]string, doc.Count())
			labels := map[string]string{"old": f.tr("旧侧"), "new": f.tr("新侧"), "common": f.tr("共同")}
			for _, r := range p.comparisonHistory.history.Rows {
				if i, ok := doc.Index(r.Commit.OID); ok {
					sides[i] = labels[r.Side]
				}
			}
		}
		style := historyview.CommitStyle{Sides: sides, Projection: projection, Head: s.repo.Head, Short: hashLength(a.prefs.HashLength), Palette: palette, Text: historyTextFormat(c.Locale()), Now: now, Shared: shared}
		*cached = historyRowsProjection{owner: owner, key: rowKey, model: historyview.NewCommitRows(doc, style, badges), commits: &doc}
		if !comparing {
			cached.lineage = newHistoryLineage(p.commits, p.historyProjection.index, p.graph)
		}
		if !comparing && len(p.graph.Rows) > historyRowsCacheRows && len(p.commits) <= parkedHistoryCommits &&
			cached.lineage.parentCount <= parkedHistoryParents && len(s.refs) <= parkedHistoryRefs {
			cached.parkedProjection = p.historyProjection.projection
		}
	}
	if rebuildRows || cached.cursor != v.Cursor {
		flags := cached.lineage.related(v.Cursor)
		// Build preserves commit order and only drops rows hidden by folding.
		if !comparing && len(flags) > 0 && len(p.graph.Rows) != len(p.commits) {
			visible := make([]uint8, len(p.graph.Rows))
			for i := range p.graph.Rows {
				if pos, ok := cached.lineage.by.Lookup(p.graph.Rows[i].Commit.OID); ok {
					visible[i] = flags[pos]
				}
			}
			flags = visible
		}
		cached.hiddenOwner = ""
		if !comparing && v.Cursor != "" && p.row < 0 && len(p.folds) > 0 {
			index := graph.NewFoldIndex(p.commits)
			for i, row := range p.graph.Rows {
				if p.graph.HiddenCount(i) > 0 && index.Foldable(row.Commit.OID)[v.Cursor] {
					cached.hiddenOwner = row.Commit.OID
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
		if cached.hiddenOwner != "" && p.row < 0 && p.selected.Has(v.Cursor) {
			v.HiddenOwner = cached.hiddenOwner
			v.LoadControls = append([]historyview.Control{f.control(f.tr("当前选择已折叠 · 展开定位"), "", "history.fold", cmdexec.Args{Mode: "reveal", ProjectionToken: projection}, false, false)}, v.LoadControls...)
		}
		v.TableMenu = []historyview.MenuItem{f.item(f.tr("全部折叠（当前已加载区域）"), "history.fold", cmdexec.Args{Mode: "collapse-all", ProjectionToken: projection}, false, false), f.item(f.tr("全部展开"), "history.fold", cmdexec.Args{Mode: "expand-all", ProjectionToken: projection}, false, false)}
	}
	highlightBG, highlightFG := searchThemeColors(c.Theme().Dark)
	style := historyview.Style{Avatars: a.avatarProjection(c, p), GraphFocus: paletteIcon(c, "branch", a), GraphFocusText: c.Theme().AccentText, GraphFocusBackground: c.Theme().Accent, HighlightBackground: a.themeColor("search.match.background", highlightBG), GraphBackground: c.Theme().Background, Highlight: a.themeColor("search.match.text", highlightFG), InputDecorated: widgetDecorated(c, "input.border", a), InputBorder: paletteWidget(c, "input.border", a), MenuDecorated: widgetDecorated(c, "action.border", a), MenuBorder: paletteWidget(c, "action.border", a)}
	style.Font, style.FontSize = a.prefs.regionFont("history", "", 0)
	icons := []historyview.Icon{}
	for name, image := range appIcons {
		icons = append(icons, historyview.Icon{Name: name, Image: image, Color: paletteIcon(c, name, a)})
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
			terms = p.query.Terms()
			key = gitread.EncodeTerms(terms)
		}
		if len(terms) > 0 || len(p.enrich.blocks) > 0 {
			blocks := p.enrich.blocks
			if p.enrich.index != p.historyIndex {
				blocks = nil
			}
			patterns := p.cachedHistoryHighlights(key, terms)
			doc := cached.commits.WithSearch(blocks, patterns)
			if locating {
				if matches := locate.matches; matches != nil {
					doc = doc.WithLocate(matches.members, matches.excludeMembers, matches.previews)
					// Git may have matched an email, a mailmapped identity or
					// another field with no visible range in a summary row.
					v.LocateHint = f.tr("命中")
					if len(terms) == 1 && terms[0].Kind == "作者" && patterns["author"] != nil {
						v.LocateHint = f.tr("作者命中")
					} else if len(terms) == 1 && terms[0].Kind == "提交者" && patterns["committer"] != nil {
						v.LocateHint = f.tr("提交者命中")
					}
				} else if deferLocateHighlights(terms) {
					doc = doc.WithLocate(map[string]struct{}{}, false, nil)
				}
			}
			model = model.WithSearchDocument(doc)
			find.matcher = historyview.FindMatcher{}
		}
	}
	f.model = model.Reframe(v, style, icons, labels).WithFind(find.matcher)
	if rebuildRows {
		a.historyRows.trim()
	}
	return f
}
