package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/body"
	"xggit/internal/feature/compare"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/searchterm"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

func readingPresentationCommand(id string) bool {
	switch id {
	case "history.columns", "layout.resize", "layout.reset", "editor.configure", "layout.panel", "layout.detail", "search.input", "history.background", "history.find", "page.top":
		return true
	}
	return false
}
func globalReadingPresentation(id string, args cmdexec.Args) bool {
	return id == "layout.resize" && !sharedLayoutPanel(args.Panel) || id == "editor.configure" && args.Scope == "defaults" || id == "layout.panel" && args.Panel == "sidebar"
}
func textPresentation(kind, field, value string) feature.PresentationSummary {
	return feature.PresentationSummary{Kind: kind, Field: field, Bytes: len(value), TextKey: fmt.Sprintf("%x", sha256.Sum256([]byte(value)))}
}
func editorPresentation(p prefs) feature.PresentationSummary {
	columns := 2
	if p.Layout == 1 {
		columns = 1
	}
	return feature.PresentationSummary{Kind: "editor", Value: preferences.DiffContext(p.DiffContext), Wrap: p.Wrap, SourceWrap: preferences.SourceWraps(p.Wrap, p.SourceWrap), Whitespace: p.ShowWhitespace, Columns: columns, TabWidth: p.TabSize}
}

// Validation and planning are pure. The swap runs only inside kernel.commit;
// prefs are persisted outside that swap before publishing a successful change.
func (a *App) readingPresentationPlan(id string, args cmdexec.Args, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	swap = func() {}
	fail := func(message string) (feature.PresentationSummary, feature.PresentationSummary, func(), *prefs, error) {
		return before, after, swap, nil, fmt.Errorf("%s", message)
	}
	if id == "editor.configure" {
		if args.WrapEditor != "" && args.Wrap == nil {
			return fail("请选择是否自动换行")
		}
		if args.Context == "" && args.TabWidth == "" && args.Whitespace == nil && args.Wrap == nil && args.Columns == "" {
			return fail("至少提供一个显示设置")
		}
		if args.Scope != "page" && args.Scope != "defaults" {
			return fail("请选择本页或新页默认值")
		}
		if args.Scope == "page" && (p == nil || p.restorePending()) {
			return fail("目标页面不可用或正在恢复")
		}
		if args.Scope == "page" && args.TabWidth != "" {
			return fail("Tab 宽度属于应用设置，请使用 defaults")
		}
		candidate := a.prefs
		if args.Scope == "page" {
			value := a.effectiveReadingOptions(p)
			candidate.Layout, candidate.Wrap, candidate.ShowWhitespace, candidate.DiffContext = value.Layout, value.Wrap, value.ShowWhitespace, a.pageDiffContext(p)
			candidate.SourceWrap = preferences.SourceWrap(value.Wrap, value.SourceWrap)
		}
		before = editorPresentation(candidate)
		if args.Context != "" {
			candidate.DiffContext = args.Context
		}
		if args.TabWidth != "" {
			candidate.TabSize, _ = strconv.Atoi(args.TabWidth)
		}
		if args.Whitespace != nil {
			candidate.ShowWhitespace = *args.Whitespace
		}
		if args.Wrap != nil {
			source := preferences.SourceWraps(candidate.Wrap, candidate.SourceWrap)
			if args.WrapEditor != "source" {
				candidate.Wrap = *args.Wrap
			}
			if args.WrapEditor != "diff" {
				source = *args.Wrap
			}
			candidate.SourceWrap = preferences.SourceWrap(candidate.Wrap, source)
		}
		if args.Columns != "" {
			candidate.Layout = 0
			if args.Columns == "1" {
				candidate.Layout = 1
			}
		}
		after = editorPresentation(candidate)
		if args.Scope == "defaults" {
			stored = &candidate
			swap = func() {
				// Install any initial current-state snapshots before changing defaults.
				for _, s := range a.sessions.All() {
					a.initializeSessionReadingOptions(s)
				}
				a.prefs = candidate
			}
		} else {
			value := readingOptionsFromPrefs(candidate)
			swap = func() {
				p.readingOptions = &value
				if args.Context != "" {
					p.fileBody = p.fileBody.WithContext(args.Context, args.Context == "full")
				}
				a.configurePageDiff(p)
			}
		}
		return
	}
	if id == "layout.reset" {
		if !supportsTabLayout(p) {
			return fail("当前页面没有可恢复的标签布局")
		}
		before = feature.PresentationSummary{Kind: "tab-layout", Field: string(p.kind)}
		if layout := a.tabLayouts[p.kind]; !tabLayoutEmpty(layout) {
			before.Value = cmdkernel.Key(layout)
		}
		after = feature.PresentationSummary{Kind: "tab-layout", Field: string(p.kind)}
		swap = func() { a.setTabLayout(p.kind, tabLayout{}) }
		return
	}
	if id == "layout.resize" {
		value, e := layoutResizeValue(args)
		if e != nil {
			return fail(e.Error())
		}
		if args.Panel == "search-results" && (p == nil || p.kind != pagekind.Search || p.restoreParked()) {
			return fail("当前页面没有搜索结果分隔区")
		}
		if args.Panel == "diff-sides" && (!contentAvailable(p) || p.preview != 0 || a.effectiveReadingOptions(p).Layout != 0) {
			return fail("当前页面没有可用的双栏 Diff")
		}
		if args.Panel == "commit-info" && (!readingPage(p) || !p.infoOpen || p.commit.OID == "" || p.detailsHidden || detailTargetPending(p) || p.restoreUnfinished()) {
			return fail("请先打开已载入的完整提交信息")
		}
		before = feature.PresentationSummary{Kind: "layout-size", Field: args.Panel, Size: a.layoutSize(args.Panel, p)}
		after = before
		after.Size = value
		switch args.Panel {
		case "search-results":
			if p.searchWaiting() {
				return fail("请等待搜索恢复完成")
			}
			layout := a.tabLayouts[p.kind]
			layout.PaneSplit = value
			swap = func() { a.setTabLayout(p.kind, layout) }
		case "diff-sides":
			layout := a.tabLayouts[p.kind]
			layout.DiffSplit = value
			swap = func() { a.setTabLayout(p.kind, layout) }
		case "commit-info":
			layout := a.tabLayouts[p.kind]
			layout.CommitInfoHeight = value
			swap = func() { a.setTabLayout(p.kind, layout) }
		default:
			candidate := a.prefs
			switch args.Panel {
			case "sidebar":
				candidate.Sidebar = value
			case "history":
				candidate.History = value
			case "files":
				candidate.Files = value
			default:
				return fail("未知布局区域")
			}
			stored = &candidate
			swap = func() { a.prefs = candidate }
		}
		return
	}
	if id == "layout.panel" && args.Panel == "sidebar" {
		before = feature.PresentationSummary{Kind: "panel", Field: "sidebar", Visible: !a.prefs.SidebarHidden}
		after = before
		after.Visible = *args.Visible
		candidate := a.prefs
		candidate.SidebarHidden = !*args.Visible
		stored = &candidate
		swap = func() { a.prefs = candidate }
		return
	}
	// History actions have their own readiness and error contract, including
	// the metadata and identity stages of a restore.
	if p != nil && id == "history.find" {
		return p.historyFindPlan(args, a.navigationFocus())
	}
	if p != nil && id == "history.background" {
		return p.backgroundPlan(a.sessionForPage(p), args)
	}
	if p == nil || p.restoreUnfinished() {
		return fail("请等待页面恢复完成")
	}
	switch id {
	case "history.columns":
		var layout ui.TableLayout
		layout, err = a.prepareHistoryColumns(p, args)
		if err != nil {
			return
		}
		tab := a.tabLayouts[p.kind]
		before, after = feature.ColumnsPresentation("history-columns", tablecolumns.Columns(tab.Primary)), feature.ColumnsPresentation("history-columns", tablecolumns.Columns(layout))
		tab.Primary = layout
		swap = func() { a.setTabLayout(p.kind, tab) }
	case "layout.panel":
		before = feature.PresentationSummary{Kind: "panel", Field: args.Panel, DetailsVisible: !p.detailsHidden, FilesVisible: !p.filesHidden, Focused: p.detailFocus}
		var shown compare.State
		listed := args.Panel == compare.Between || args.Panel == compare.Shared || args.Panel == compare.OfFile
		switch args.Panel {
		case "details":
			if !detailsPanelAvailable(p) {
				return fail("当前页面没有可切换的列表和详情")
			}
			before.Visible = !p.detailsHidden
		case "files":
			before.Visible = !p.filesHidden
		case "conditions":
			if !hasHistory(p) {
				return fail("当前页面不支持历史筛选")
			}
			before.Visible = !p.conditionsHidden
		case "filters":
			if !hasHistory(p) {
				return fail("当前页面不支持历史筛选")
			}
			before.Visible = p.filtersOpen
		case "search-records":
			if !hasHistory(p) && p.kind != pagekind.Search {
				return fail("当前页面没有搜索输入")
			}
			before.Visible = p.searchPanel.Open()
		case "commit-info":
			if !readingPage(p) || p.commit.OID == "" && !p.comparison().Explicit() {
				return fail("请先选择提交")
			}
			before.Visible = p.infoOpen
		case compare.Metadata, compare.Compact, compare.Items, compare.Between, compare.Shared, compare.OfFile:
			next, err := p.comparisonReading().Showing(args.Panel, *args.Visible)
			if err != nil {
				return fail(err.Error())
			}
			shown = next
			before.Visible = p.compare.Shows(args.Panel)
			if listed {
				before = p.compare.Describe(before)
			}
		default:
			return fail("当前页面不支持此面板")
		}
		after = before
		after.Visible = *args.Visible
		if args.Panel == "details" {
			after.DetailsVisible = *args.Visible
			after.Focused = false
		}
		if args.Panel == "files" {
			after.FilesVisible = *args.Visible
		}
		if listed {
			after = shown.Describe(after)
		}
		swap = func() {
			switch args.Panel {
			case "details":
				p.detailsHidden = !*args.Visible
				p.detailFocus = false
			case "files":
				p.filesHidden = !*args.Visible
				rememberDetail(p)
			case "conditions":
				p.conditionsHidden = !*args.Visible
			case "filters":
				p.filtersOpen = *args.Visible
				if !*args.Visible {
					p.conditionFocus = ""
				}
			case "search-records":
				p.searchPanel = p.searchPanel.Showing(*args.Visible)
			case "commit-info":
				p.infoOpen = *args.Visible
			case compare.Metadata, compare.Compact, compare.Items, compare.Between, compare.Shared, compare.OfFile:
				p.compare = shown
			}
		}
	case "layout.detail":
		if reason := readingPageDisabled(p, id); reason != "" {
			return fail(reason)
		}
		before = feature.PresentationSummary{Kind: id, DetailsVisible: !p.detailsHidden, Focused: p.detailFocus, Value: []string{"diff", "source", "preview"}[min(max(p.preview, 0), 2)]}
		after = before
		after.DetailsVisible = true
		after.Focused = *args.Expanded
		swap = func() { a.cancelKeyboardTransfer(); p.detailFocus = *args.Expanded; p.detailsHidden = false }
	case "search.input":
		return a.searchInputPlan(p, args)
	case "page.top":
		before, after, swap, err = p.pageListTopPlan()
	}
	return
}
func (a *App) searchInputPlan(p *page, args cmdexec.Args) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	swap = func() {}
	if !hasHistory(p) && p.kind != pagekind.Search {
		err = fmt.Errorf("当前页面没有搜索输入")
		return
	}
	field := args.Target
	if hasHistory(p) && (strings.HasPrefix(field, "mark:") || strings.HasPrefix(field, "pair:")) {
		selection, e := p.selectTerms(field)
		if e != nil {
			err = e
			return
		}
		before = textPresentation("history-term-selection", "range", p.termSelection.token())
		after = textPresentation("history-term-selection", "range", selection.token())
		swap = func() { p.termSelection = selection }
		return
	}
	if strings.HasPrefix(field, "term:") && hasHistory(p) {
		terms := p.query.Terms()
		target := strings.TrimPrefix(field, "term:")
		i, e := searchterm.Index(target, len(terms))
		if e != nil {
			err = e
			return
		}
		term := terms[i]
		before = textPresentation("search-input", "text", p.draft.Text())
		after = textPresentation("search-input", "text", term.Text)
		after.Serial = p.historyFocusSerial + 1
		swap = func() {
			p.draft = p.draft.EditTerm(target, term)
			p.conditionFocus = "text"
			p.historyFocusSerial++
		}
		return
	}
	if field == "" {
		field = "text"
	}
	if args.Kind != "" && p.kind == pagekind.Search {
		err = fmt.Errorf("代码结果页不切换搜索类型")
		return
	}
	if field != "text" && (args.Kind != "" || args.Regexp != nil) {
		err = fmt.Errorf("筛选字段不接受搜索类型或正则设置")
		return
	}
	if args.Query == nil && args.Kind == "" && args.Regexp == nil && args.Target == "" {
		err = fmt.Errorf("请指定输入内容")
		return
	}
	if field == "text" && args.Query != nil || args.Kind != "" || args.Regexp != nil {
		before = textPresentation("search-input", "text", p.draft.Text())
		before.Value = searchterm.KindID(p.draft.Kind())
		before.Regexp = p.draft.Regexp()
		after = before
		text := p.draft.Text()
		kind := p.draft.Kind()
		regexp := p.draft.Regexp()
		if kind == gitread.ExpressionKind {
			text, kind, regexp = "", "提交", false
			after = textPresentation("search-input", "text", "")
			after.Value = "commit"
		}
		if args.Query != nil {
			text = *args.Query
			v := textPresentation("search-input", "text", text)
			after.Bytes, after.TextKey = v.Bytes, v.TextKey
		}
		if args.Kind != "" {
			kind = searchterm.Kind(args.Kind)
			if args.Kind == "date" || args.Kind == "path" {
				regexp = false
				after.Regexp = false
			}
			after.Value = args.Kind
		}
		if args.Regexp != nil {
			regexp = *args.Regexp
			after.Regexp = regexp
		}
		swap = func() {
			p.draft = p.draft.WithText(text).WithKind(kind).WithRegexp(regexp)
			if args.Query != nil && text == "" {
				p.draft = p.draft.StopTermEdit()
			}
		}
		return
	}
	if field == "search-records" && args.Query != nil {
		before = textPresentation("search-record-filter", field, p.searchPanel.Filter())
		after = textPresentation("search-record-filter", field, *args.Query)
		swap = func() {
			p.searchPanel = p.searchPanel.Filtered(*args.Query)
		}
		return
	}
	if !hasHistory(p) {
		err = fmt.Errorf("当前页面不支持历史筛选")
		return
	}
	if args.Query != nil {
		old := ""
		switch field {
		case "path":
			old = p.draft.Filter().Path
		case "since":
			old = p.draft.Filter().Since
		case "until":
			old = p.draft.Filter().Until
		default:
			err = fmt.Errorf("未知筛选输入字段")
			return
		}
		before = textPresentation("filter-input", field, old)
		after = textPresentation("filter-input", field, *args.Query)
		swap = func() {
			filter := p.draft.Filter()
			switch field {
			case "path":
				filter.Path = *args.Query
			case "since":
				filter.Since = *args.Query
			case "until":
				filter.Until = *args.Query
			}
			p.draft = p.draft.WithFilter(filter)
		}
		return
	}
	// Condition chips open/focus their existing applied value, without executing
	// a query or submitting the unrelated search/path/date input drafts.
	draft := p.draft.Filter()
	focus := field
	if field != "text" && field != "path" && field != "since" && field != "until" {
		found := false
		for _, c := range historyConditions(a.sessionForPage(p), p) {
			if c.key == field && conditionReference(c) == "" {
				found = true
				if strings.HasPrefix(field, "filter:") {
					_ = json.Unmarshal([]byte(strings.TrimPrefix(field, "filter:")), &draft)
				} else {
					draft = appliedFilterDraft(p)
				}
				focus = "path"
			}
		}
		if !found {
			err = fmt.Errorf("筛选条件已变化，请重新选择")
			return
		}
	} else if field != "text" {
		draft = appliedFilterDraft(p)
	}
	before = feature.PresentationSummary{Kind: "filter-focus", Field: p.conditionFocus, Visible: p.filtersOpen}
	after = before
	after.Field = focus
	if focus != "text" {
		after.Visible = true
	}
	after.Target = 1
	swap = func() {
		p.draft = p.draft.WithFilter(draft)
		p.conditionFocus = focus
		if focus != "" {
			p.historyFocusSerial++
		}
		p.filtersOpen = after.Visible
	}
	return
}
func (a *App) applyReadingPresentation(e *cmdexec.Execution, v *readLifecycleIntent) error {
	if a.closing || !v.application && !v.guard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	before, after, swap, stored, err := a.readingPresentationPlan(v.id, v.args, v.origin)
	if err != nil {
		return err
	}
	if v.presentation.Path != "" && (after.Path != v.presentation.Path || after.Revision != v.presentation.Revision) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	// Clearing a reference draft also revokes the pending locate it initiated.
	// Other pages may own the repository's newer locate and remain untouched.
	if v.id == "search.input" && v.origin != nil && v.origin.draft.Kind() == "提交 ID / 引用" && v.args.Query != nil && *v.args.Query == "" && (v.args.Target == "" || v.args.Target == "text") {
		for _, old := range a.commands.executions {
			if locateOf(old) != nil && old.Kernel.Running() && locateOf(old).source == v.origin {
				a.cancelLocationExecution(old, "superseded", "Reference input cleared")
			}
		}
	}
	if before == after {
		if v.id == "history.columns" {
			return a.saveReadingColumns(e, after)
		}
		if v.id == "layout.reset" || v.id == "layout.resize" && sharedLayoutPanel(v.args.Panel) {
			return a.checkpoint(true)
		}
		return nil
	}
	if stored != nil {
		if err = a.persistPrefs(*stored); err != nil {
			return fmt.Errorf("保存设置失败：%w", err)
		}
	}
	kind := "reading.presentation.applied"
	if v.id == "search.input" && after.Kind == "filter-focus" {
		kind = "reading.navigation.requested"
	}
	if !a.publishReadModel(e, kind, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, swap) {
		return fmt.Errorf("阅读操作已失效")
	}
	if v.id == "history.columns" {
		return a.saveReadingColumns(e, after)
	}
	if v.id == "layout.reset" || v.id == "layout.resize" && sharedLayoutPanel(v.args.Panel) {
		return a.checkpoint(true)
	}
	return nil
}

func appliedFilterDraft(p *page) gitread.HistoryFilter {
	return gitread.HistoryFilter{Path: p.query.Path, Since: p.query.Since, Until: p.query.Until}
}

func (a *App) invokeReadingPresentation(p *page, id, source string, args cmdexec.Args) cmdexec.Result {
	args.Page = p.id
	if s := a.sessionForPage(p); s != nil {
		args.Repository = a.repositoryCommandKey(s)
	}
	return a.invokeCommand(id, source, args)
}

type UIMarkdownState = body.UIMarkdownState

func markdownUIState(p *page) *UIMarkdownState { return p.fileBody.Markdown() }

func (a *App) readingPresentationAvailability(id string, p *page) string {
	switch id {
	case "image.zoom":
		if !p.hasImage() || p.preview != 2 {
			return "请先打开图片预览"
		}
	case "markdown.toc":
		if p.fileBody.Outline() == nil || p.md == nil || p.preview != 2 {
			return "请先打开 Markdown 预览"
		}
	case "search.input":
		if !hasHistory(p) && p.kind != pagekind.Search {
			return "当前页面没有搜索输入"
		}
	case "page.top":
		return p.pageListTopDisabled()
	case "history.background", "history.find":
		if !p.hasCommitTable() {
			return "当前页面没有历史列表"
		}
		filter := p.historyFilter()
		if id == "history.background" && filter.reading || id == "history.find" && !filter.editable {
			return historyReadingReason
		}
	case "file.history.configure":
		if p.kind != pagekind.File {
			return "请先打开文件历史"
		}
	case "file.load":
		return p.fileBody.LoadDisabled(p.currentPath)

	}
	return ""
}
func (a *App) readingPresentationFormField(id, field string) bool {
	v := a.commands.panel.values
	if id == "history.search" || id == "history.find" {
		fields := fieldsForTermEdit(v["mode"])
		edit := fields != (termEditFields{})
		effective := v["scope"] == "effective"
		switch field {
		case "scope":
			return edit
		case "join":
			return fields.join && (effective || v["mode"] == "join")
		}
		if edit {
			switch field {
			case "target":
				return fields.target
			case "query":
				return fields.expression
			case "kind", "regexp":
				return fields.expression && !effective && id == "history.search"
			case "direction":
				return false
			}
		}
	}
	if id == "editor.configure" && field == "tabWidth" {
		return v["scope"] == "defaults"
	}
	if id == "image.zoom" && field == "value" {
		return v["direction"] == "set"
	}
	if id == "search.input" {
		if field == "kind" && a.panelOwnerContext() != nil && a.panelOwnerContext().current().kind == pagekind.Search {
			return false
		}
		if field == "kind" || field == "regexp" {
			return v["target"] == "" || v["target"] == "text"
		}
	}
	return true
}
