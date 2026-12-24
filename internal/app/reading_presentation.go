package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

// Small scalar facts describe changes to reading controls, never document text
// or native views. Focus/heading facts describe requests, not rendered geometry.
type presentationSummary struct {
	Serial         uint64  `json:"requestSerial,omitempty"`
	OnlyFile       bool    `json:"onlyFile"`
	Follow         bool    `json:"follow"`
	Regexp         bool    `json:"regexp"`
	Kind           string  `json:"kind"`
	Field          string  `json:"field,omitempty"`
	Value          string  `json:"value,omitempty"`
	Path           string  `json:"path,omitempty"`
	Revision       string  `json:"revision,omitempty"`
	TextKey        string  `json:"textKey,omitempty"`
	Bytes          int     `json:"bytes,omitempty"`
	Visible        bool    `json:"visible"`
	DetailsVisible bool    `json:"detailsVisible"`
	FilesVisible   bool    `json:"filesVisible"`
	Focused        bool    `json:"focused"`
	Wrap           bool    `json:"wrap"`
	SourceWrap     bool    `json:"sourceWrap"`
	Whitespace     bool    `json:"whitespace"`
	Columns        int     `json:"columns,omitempty"`
	TabWidth       int     `json:"tabWidth,omitempty"`
	ImageFit       bool    `json:"imageFit,omitempty"`
	Zoom           float32 `json:"zoom,omitempty"`
	HeadingCount   int     `json:"headingCount,omitempty"`
	Target         int     `json:"target"`
	Size           float32 `json:"size,omitempty"`

	ComparisonHistory bool `json:"comparisonHistory,omitempty"`
	ComparisonCommon  bool `json:"comparisonCommon,omitempty"`
	ComparisonFile    bool `json:"comparisonFile,omitempty"`
}

var presentationFact = cmdkernel.NewFact[presentationSummary](290, "presentation")

func readingPresentationCommand(id string) bool {
	switch id {
	case "search.columns", "blame.columns", "files.columns", "history.columns", "ui.focus", "diff.context", "diff.expand", "markdown.diagram", "layout.resize", "layout.reset", "editor.configure", "layout.panel", "layout.detail", "file.view", "search.input", "history.background", "history.find", "page.top", "image.zoom", "markdown.toc", "diff.navigate":
		return true
	}
	return false
}
func globalReadingPresentation(id string, args cmdexec.Args) bool {
	return id == "layout.resize" && !sharedLayoutPanel(args.Panel) || id == "editor.configure" && args.Scope == "defaults" || id == "layout.panel" && args.Panel == "sidebar"
}
func textPresentation(kind, field, value string) presentationSummary {
	return presentationSummary{Kind: kind, Field: field, Bytes: len(value), TextKey: fmt.Sprintf("%x", sha256.Sum256([]byte(value)))}
}
func editorPresentation(p prefs) presentationSummary {
	columns := 2
	if p.Layout == 1 {
		columns = 1
	}
	return presentationSummary{Kind: "editor", Value: defaultDiffContext(p.DiffContext), Wrap: p.Wrap, SourceWrap: sourceWrapValue(p.Wrap, p.SourceWrap), Whitespace: p.ShowWhitespace, Columns: columns, TabWidth: p.TabSize}
}
func markdownPresentation(p *page) presentationSummary {
	v := textPresentation("markdown", "filter", p.toc.filter)
	v.Path, v.Revision = p.currentPath, p.sourceRev
	v.Visible, v.HeadingCount, v.Target = p.toc.open, len(p.toc.headings), p.toc.target
	return v
}

// Validation and planning are pure. The swap runs only inside kernel.commit;
// prefs are persisted outside that swap before publishing a successful change.
func (a *App) readingPresentationPlan(id string, args cmdexec.Args, p *page) (before, after presentationSummary, swap func(), stored *prefs, err error) {
	swap = func() {}
	fail := func(message string) (presentationSummary, presentationSummary, func(), *prefs, error) {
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
			candidate.SourceWrap = sourceWrapOverride(value.Wrap, value.SourceWrap)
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
			source := sourceWrapValue(candidate.Wrap, candidate.SourceWrap)
			if args.WrapEditor != "source" {
				candidate.Wrap = *args.Wrap
			}
			if args.WrapEditor != "diff" {
				source = *args.Wrap
			}
			candidate.SourceWrap = sourceWrapOverride(candidate.Wrap, source)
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
					p.diffContext = args.Context
					p.fullContext = args.Context == "full"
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
		before = presentationSummary{Kind: "tab-layout", Field: string(p.kind)}
		if layout := a.tabLayouts[p.kind]; !tabLayoutEmpty(layout) {
			before.Value = cmdkernel.Key(layout)
		}
		after = presentationSummary{Kind: "tab-layout", Field: string(p.kind)}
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
		before = presentationSummary{Kind: "layout-size", Field: args.Panel, Size: a.layoutSize(args.Panel, p)}
		after = before
		after.Size = value
		switch args.Panel {
		case "search-results":
			if p.listTarget() != nil {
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
		before = presentationSummary{Kind: "panel", Field: "sidebar", Visible: !a.prefs.SidebarHidden}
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
	case "search.columns":
		var layout ui.TableLayout
		layout, err = a.prepareSearchColumns(p, args)
		if err != nil {
			return
		}
		tab := a.tabLayouts[p.kind]
		before, after = searchColumnsPresentation(tab.Primary), searchColumnsPresentation(layout)
		tab.Primary = layout
		swap = func() { a.setTabLayout(p.kind, tab) }
	case "blame.columns":
		var layout ui.TableLayout
		layout, err = a.prepareBlameColumns(p, args)
		if err != nil {
			return
		}
		tab := a.tabLayouts[p.kind]
		before, after = blameColumnsPresentation(tab.Primary), blameColumnsPresentation(layout)
		tab.Primary = layout
		swap = func() { a.setTabLayout(p.kind, tab) }
	case "files.columns":
		var layout ui.TableLayout
		layout, err = a.prepareFilesColumns(p, args)
		if err != nil {
			return
		}
		tab := a.tabLayouts[p.kind]
		before, after = filesColumnsPresentation(tab.Files), filesColumnsPresentation(layout)
		tab.Files = layout
		swap = func() { a.setTabLayout(p.kind, tab) }
	case "history.columns":
		var layout ui.TableLayout
		layout, err = a.prepareHistoryColumns(p, args)
		if err != nil {
			return
		}
		tab := a.tabLayouts[p.kind]
		before, after = historyColumnsPresentation(tab.Primary), historyColumnsPresentation(layout)
		tab.Primary = layout
		swap = func() { a.setTabLayout(p.kind, tab) }
	case "markdown.diagram":
		if p.toc == nil || p.md == nil || p.preview != 2 {
			return fail("请先打开 Markdown 预览")
		}
		var diagram *UIMarkdownDiagram
		for _, item := range p.toc.diagrams {
			if strconv.Itoa(item.Index) == args.Target {
				copy := item
				diagram = &copy
				break
			}
		}
		if diagram == nil || args.Revision != "" && args.Revision != diagram.Key {
			return fail("图表内容已变化，请重新查询")
		}
		if args.Mode != "graph" && args.Mode != "source" {
			return fail("未知图表显示模式")
		}
		key := diagramModeKey(diagram.Index, diagram.Key)
		if args.Mode == "source" && p.diagramModes[key] != "source" && len(p.diagramModes) >= 128 {
			return fail("图表阅读状态已达到128项，请先将其他图表切回图形")
		}
		before = presentationSummary{Kind: "diagram-mode", Field: key, Value: diagramMode(p, diagram.Index, diagram.Key), Path: p.currentPath, Revision: p.sourceRev}
		after = before
		after.Value = args.Mode
		swap = func() {
			if p.diagramModes == nil {
				p.diagramModes = map[string]string{}
			}
			if args.Mode == "graph" {
				delete(p.diagramModes, key)
			} else {
				p.diagramModes[key] = "source"
			}
		}
	case "layout.panel":
		before = presentationSummary{Kind: "panel", Field: args.Panel, DetailsVisible: !p.detailsHidden, FilesVisible: !p.filesHidden, Focused: p.detailFocus}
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
			before.Visible = p.searchRecords.open
		case "commit-info":
			if !readingPage(p) || p.commit.OID == "" && !p.explicitCommitComparison() {
				return fail("请先选择提交")
			}
			before.Visible = p.infoOpen
		case "comparison-metadata":
			if !p.explicitCommitComparison() || !p.infoOpen || detailTargetPending(p) {
				return fail("请先展开比较信息")
			}
			before.Visible = p.comparisonMetadata
		case "comparison-compact":
			if _, _, ok := p.comparisonListPair(); p.kind != pagekind.Compare || !ok {
				return fail("当前页面没有可读取的比较历史")
			}
			before.Visible = p.comparisonCompact
		case "comparison-items":
			if p.comparisonInspection != nil {
				return fail("请先返回比较")
			}
			if !hasHistory(p) || *args.Visible && !p.explicitCommitComparison() {
				return fail("请选择恰好两个提交进行比较")
			}
			before.Visible = p.comparisonOnly
		case "comparison-history", "comparison-common", "comparison-file-history":
			_, _, paired := p.comparisonListPair()
			path, _ := p.comparisonListFile()
			if p.kind != pagekind.Compare || !paired || args.Panel == "comparison-file-history" && *args.Visible && path == "" {
				return fail("当前页面没有可读取的比较历史")
			}
			before.ComparisonHistory, before.ComparisonCommon, before.ComparisonFile = p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory
			before.Visible = map[string]bool{"comparison-history": p.comparisonHistoryOpen, "comparison-common": p.comparisonCommon, "comparison-file-history": p.comparisonFileHistory}[args.Panel]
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
		switch args.Panel {
		case "comparison-history":
			after.ComparisonHistory = *args.Visible
		case "comparison-common":
			after.ComparisonCommon = *args.Visible
		case "comparison-file-history":
			after.ComparisonFile = *args.Visible
			after.ComparisonHistory = true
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
				if *args.Visible || p.searchRecords.open != *args.Visible {
					p.searchRecords.inputSession++
				}
				if p.searchRecords.open != *args.Visible {
					p.searchRecords.revision++
				}
				p.searchRecords.open = *args.Visible
				if *args.Visible {
					p.searchRecords.filter = ""
				}
			case "commit-info":
				p.infoOpen = *args.Visible
			case "comparison-metadata":
				p.comparisonMetadata = *args.Visible
			case "comparison-compact":
				p.comparisonCompact = *args.Visible
			case "comparison-items":
				p.comparisonOnly = *args.Visible
			case "comparison-history", "comparison-common", "comparison-file-history":
				p.comparisonHistoryOpen, p.comparisonCommon, p.comparisonFileHistory = after.ComparisonHistory, after.ComparisonCommon, after.ComparisonFile
				if p.comparisonHistory != nil && p.comparisonHistory.err != "" {
					p.comparisonHistory = nil
				}
			}
		}
	case "layout.detail", "file.view":
		if reason := readingPageDisabled(p, id); reason != "" {
			return fail(reason)
		}
		before = presentationSummary{Kind: id, DetailsVisible: !p.detailsHidden, Focused: p.detailFocus, Value: []string{"diff", "source", "preview"}[min(max(p.preview, 0), 2)]}
		after = before
		after.DetailsVisible = true
		if id == "layout.detail" {
			after.Focused = *args.Expanded
			swap = func() { a.cancelKeyboardTransfer(); p.detailFocus = *args.Expanded; p.detailsHidden = false }
		} else {
			switch args.Mode {
			case "preview":
				if !renderedPreviewAvailable(p) {
					return fail("此文件没有可用的渲染预览")
				}
			case "source":
				if !p.hasSource() {
					return fail("此文件没有可用的文本源码")
				}
			case "diff":
				if !p.hasDiff() {
					return fail("此文件没有可用的文本 Diff")
				}
			}
			after.Value = args.Mode
			swap = func() {
				a.cancelKeyboardTransfer()
				next := map[string]int{"diff": 0, "source": 1, "preview": 2}[args.Mode]
				if p.preview != next {
					p.captureBodyComponentPose()
					p.bodyReadingVersion++
					p.bodyDelivery = filebodyview.Delivery{}
					p.pageState = p.withPreview(next)
				}
				p.detailsHidden = false
				rememberDetail(p)
			}
		}
	case "image.zoom":
		if !p.hasImage() || p.preview != 2 || p.fileJob.Busy || p.detailJob.Busy || p.primaryJob.Busy {
			return fail("请先打开图片预览")
		}
		before = presentationSummary{Kind: "image", Path: p.currentPath, Revision: p.sourceRev, Zoom: p.zoom, ImageFit: p.imageFit}
		after = before
		after.ImageFit = false
		// When leaving fit mode, step from the actual mounted image rather
		// than the last manual zoom, which may be much larger or smaller.
		scale := p.zoom
		if p.imageFit && (args.Direction == "in" || args.Direction == "out") {
			if pose, ok := p.fileBodyComponentPose(); ok && pose.FittedZoom > 0 && validHistoryCoordinate(float64(pose.FittedZoom)) {
				scale = pose.FittedZoom
			}
		}
		switch args.Direction {
		case "fit":
			after.ImageFit = true
		case "in":
			if scale >= 4 {
				after = before
			} else {
				after.Zoom = max(.25, min(4, scale*1.25))
			}
		case "out":
			if scale <= .25 {
				after = before
			} else {
				after.Zoom = min(4, max(.25, scale/1.25))
			}
		case "reset":
			after.Zoom = 1
		case "set":
			n, e := strconv.ParseFloat(args.Value, 32)
			if e != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < .25 || n > 4 {
				return fail("图片缩放须为 0.25 到 4")
			}
			after.Zoom = float32(n)
		}
		if args.Direction != "set" && args.Value != "" {
			return fail("仅设置缩放时接受数值")
		}
		swap = func() { p.zoom, p.imageFit = after.Zoom, after.ImageFit }
	case "markdown.toc":
		if p.preview != 2 || p.toc == nil || p.md == nil || !strings.EqualFold(filepath.Ext(p.currentPath), ".md") || p.fileJob.Busy || p.detailJob.Busy || p.primaryJob.Busy {
			return fail("请先打开 Markdown 预览")
		}
		if args.Visible == nil && args.Query == nil && args.Target == "" {
			return fail("请指定目录显示、过滤或标题")
		}
		before = markdownPresentation(p)
		after = before
		filter := p.toc.filter
		target := p.toc.target
		if args.Visible != nil {
			after.Visible = *args.Visible
		}
		if args.Query != nil {
			filter = *args.Query
			v := textPresentation("markdown", "filter", filter)
			after.TextKey, after.Bytes = v.TextKey, v.Bytes
		}
		if args.Target != "" {
			n, e := strconv.Atoi(args.Target)
			found := false
			for _, h := range p.toc.headings {
				found = found || h.start == n
			}
			if e != nil || !found {
				return fail("标题已变化，请重新查询")
			}
			if args.Visible != nil && *args.Visible {
				return fail("跳转标题时目录将关闭")
			}
			target = n
			after.Target = n
			after.Visible = false
		}
		swap = func() { p.toc.open = after.Visible; p.toc.filter = filter; p.toc.target = target }
	case "diff.navigate":
		if !p.hasDiff() || p.preview != 0 || p.fileJob.Busy || p.detailJob.Busy || p.primaryJob.Busy {
			return fail("请先打开文本 Diff")
		}
		pose := p.fileBodyReadingValue()
		current, _ := p.body.CurrentHunk(pose, a.fileBodyDiffOptions(p).Layout)
		next := current + 1
		if args.Direction == "previous" {
			next = max(0, current-1)
		}
		before = presentationSummary{Kind: "diff-navigation", Path: p.currentPath, Revision: p.sourceRev, Target: current}
		after = before
		after.Target = next
		nextReading, planErr := p.body.PlanHunk(next, pose)
		if planErr != nil {
			return fail(planErr.Error())
		}
		swap = func() {
			p.body.Install(nextReading)
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
	case "search.input":
		return a.searchInputPlan(p, args)
	case "page.top":
		before, after, swap, err = p.pageListTopPlan()
	}
	return
}
func (a *App) searchInputPlan(p *page, args cmdexec.Args) (before, after presentationSummary, swap func(), stored *prefs, err error) {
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
		i, e := termIndex(target, len(terms))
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
		before.Value = commandSearchKindID(p.draft.Kind())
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
			kind = commandSearchKind(args.Kind)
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
		before = textPresentation("search-record-filter", field, p.searchRecords.filter)
		after = textPresentation("search-record-filter", field, *args.Query)
		swap = func() {
			if p.searchRecords.filter != *args.Query {
				p.searchRecords.revision++
			}
			p.searchRecords.filter = *args.Query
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
	before = presentationSummary{Kind: "filter-focus", Field: p.conditionFocus, Visible: p.filtersOpen}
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
	if v.focusRequest != nil {
		return a.applyWorkspaceFocus(e, v)
	}
	if v.diff != nil {
		return a.applyDiffReading(v)
	}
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
		if v.id == "search.columns" || v.id == "blame.columns" || v.id == "history.columns" || v.id == "files.columns" {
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
	if v.id == "diff.navigate" || v.id == "markdown.toc" && v.args.Target != "" || v.id == "search.input" && after.Kind == "filter-focus" {
		kind = "reading.navigation.requested"
	}
	if !a.publishReadModel(e, kind, cmdkernel.Target{Facts: cmdkernel.Facts{presentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{presentationFact.Of(&after)}}, swap) {
		return fmt.Errorf("阅读操作已失效")
	}
	if v.id == "search.columns" || v.id == "blame.columns" || v.id == "history.columns" || v.id == "files.columns" {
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

type UIMarkdownHeading struct {
	Position int    `json:"position"`
	Level    int    `json:"level"`
	Title    string `json:"title"`
}
type UIMarkdownDiagram struct {
	Mode  string `json:"mode"`
	Index int    `json:"index"`
	Bytes int    `json:"bytes"`
	Key   string `json:"key"`
}
type UIMarkdownCodeBlock struct {
	Index    int    `json:"index"`
	Bytes    int    `json:"bytes"`
	Key      string `json:"key"`
	Language string `json:"language"`
	Open     bool   `json:"open"`
}
type UIMarkdownState struct {
	CodeBlocks        []UIMarkdownCodeBlock `json:"codeBlocks"`
	CodeBlockCount    int                   `json:"codeBlockCount"`
	CodeBlocksOmitted int                   `json:"codeBlocksOmitted"`
	Diagrams          []UIMarkdownDiagram   `json:"diagrams"`
	DiagramCount      int                   `json:"diagramCount"`
	DiagramsOmitted   int                   `json:"diagramsOmitted"`
	Open              bool                  `json:"open"`
	Filter            string                `json:"filter"`
	Count             int                   `json:"headingCount"`
	Omitted           int                   `json:"omitted"`
	PendingTarget     int                   `json:"pendingTarget"`
	Headings          []UIMarkdownHeading   `json:"headings"`
}

func markdownUIState(p *page) *UIMarkdownState {
	if p.toc == nil {
		return nil
	}
	v := &UIMarkdownState{Open: p.toc.open, Filter: p.toc.filter, Count: len(p.toc.headings), PendingTarget: p.toc.target, Headings: []UIMarkdownHeading{}}
	for _, h := range p.toc.headings[:min(128, len(p.toc.headings))] {
		r := []rune(h.title)
		if len(r) > 256 {
			r = r[:256]
		}
		v.Headings = append(v.Headings, UIMarkdownHeading{h.start, h.level, string(r)})
	}
	v.CodeBlockCount = len(p.toc.blocks)
	v.CodeBlocks = []UIMarkdownCodeBlock{}
	for _, b := range p.toc.blocks[:min(128, len(p.toc.blocks))] {
		v.CodeBlocks = append(v.CodeBlocks, UIMarkdownCodeBlock{b.Index, b.Bytes, b.Key, b.Language, b.Open})
	}
	v.CodeBlocksOmitted = v.CodeBlockCount - len(v.CodeBlocks)
	v.DiagramCount = len(p.toc.diagrams)
	v.Diagrams = append([]UIMarkdownDiagram{}, p.toc.diagrams[:min(128, len(p.toc.diagrams))]...)
	for i := range v.Diagrams {
		d := &v.Diagrams[i]
		d.Mode = diagramMode(p, d.Index, d.Key)
	}
	v.DiagramsOmitted = v.DiagramCount - len(v.Diagrams)
	v.Omitted = v.Count - len(v.Headings)
	return v
}
func (a *App) readingPresentationAvailability(id string, p *page) string {
	switch id {
	case "image.zoom":
		if !p.hasImage() || p.preview != 2 {
			return "请先打开图片预览"
		}
	case "markdown.toc":
		if p.toc == nil || p.md == nil || p.preview != 2 {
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
		if !p.largeFile || p.currentPath == "" || p.fileSize > 32<<20 {
			return "当前文件不支持继续加载"
		}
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
