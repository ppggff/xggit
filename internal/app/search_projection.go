package app

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pathlabel"
	"xggit/internal/preferences"
	"xggit/internal/searchview"

	"github.com/egoist/mygo/ui"
)

type searchFrame struct {
	owner                  *session
	page                   *page
	guard                  cmdkernel.Guard
	scene, document, token string
	locale                 string
	model                  searchview.Snapshot
	requests               map[string]UICommandRequest
}

func (a *App) searchScene(s *session, p *page) string {
	return a.pageMountScene("search", s, p)
}
func (a *App) searchFrameToken(s *session, p *page) string {
	return cmdkernel.Key([]any{a.searchScene(s, p), resultProjectionToken(p), resultSelectionToken(p), p.searchReadingVersion, a.tabLayouts[p.kind].revision, p.draft.Text(), p.draft.Regexp(), p.primaryJob.Seq, p.primaryJob.Busy, p.primaryJob.Err, p.failedQuery, p.searchRecords, a.exports.Slot().Seq, a.exports.Slot().Busy, p.fileJob.Seq, p.fileJob.Busy, p.fileJob.Err, a.prefs.Searches[recordKey(p.repo)], p.loadingSnapshot, a.prefs.SearchContextWrap})
}
func (a *App) searchFrameValid(f searchFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page)) && f.document == resultProjectionToken(f.page)
}
func (f *searchFrame) control(label, icon, id string, args cmdexec.Args, disabled, selected bool) searchview.Control {
	if definition, ok := findCommand(id); ok {
		for _, parameter := range definition.Parameters {
			if parameter.Name == "repository" && args.Repository == "" {
				args.Repository = f.owner.repo.Identity()
			}
			if parameter.Name == "page" && args.Page == "" {
				args.Page = f.page.id
			}
		}
	}
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "button"}
	key := id + ":" + cmdkernel.Key(request.Arguments)
	f.requests[key] = request
	return searchview.Control{Key: key, Label: label, Tooltip: label, Icon: icon, Disabled: disabled, Selected: selected}
}
func (f *searchFrame) item(label, id string, args cmdexec.Args, disabled bool) searchview.MenuItem {
	control := f.control(label, "", id, args, disabled, false)
	if disabled {
		delete(f.requests, control.Key)
	}
	return searchview.MenuItem{Key: control.Key, Label: label, Disabled: disabled}
}
func (a *App) searchResultMenu(f *searchFrame, text func(string) string) []searchview.MenuItem {
	p := f.page
	empty, selected := len(p.matches) == 0, p.matchSelected.Len() == 0
	scoped := func(label string) string {
		if n := p.matchSelected.Len(); n > 1 {
			return fmt.Sprintf("%s (%d)", label, n)
		}
		return label
	}
	items := []searchview.MenuItem{f.item(scoped(text("所选结果在新标签页打开")), "results.open", cmdexec.Args{}, selected || p.primaryJob.Busy), {Separator: true}}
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
			caption := text(label)
			if mode == "selected" {
				caption = scoped(caption)
			}
			items = append(items, f.item(caption, "results.export", cmdexec.Args{Mode: mode, Format: format}, disabled || p.primaryJob.Busy || a.exports.Slot().Busy))
		}
	}
	return items
}
func (a *App) projectSearch(c *ui.Context, s *session, p *page) searchFrame {
	document := resultProjectionToken(p)
	f := searchFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.searchScene(s, p), document: document, requests: map[string]UICommandRequest{}, locale: c.Locale()}
	f.token = a.searchFrameToken(s, p)
	if p.searchDocument.Values().ID != document {
		paths := make([]string, 0, len(p.searchReading.index))
		for path := range p.searchReading.index {
			paths = append(paths, path)
		}
		hints := pathlabel.Hints(paths)
		rows := make([]searchview.Row, len(p.matches))
		for i, hit := range p.matches {
			rows[i] = searchview.Row{Hint: hints[hit.Path], Path: hit.Path, Line: hit.Line, Text: hit.Text}
			for _, r := range hit.Ranges {
				rows[i].Ranges = append(rows[i].Ranges, searchview.TextRange{Start: r.Start, End: r.End})
			}
		}
		p.searchDocument = searchview.NewDocument(searchview.DocumentValues{ID: document, Revision: p.sourceRev, Query: p.searchReading.text, Regexp: p.searchReading.regexp, Subset: len(p.searchSubset) > 0}, rows)
	}
	text := func(key string) string { return tr(c, key) }
	displayed := displayedSearchContext(p)
	v := searchview.Values{NoRowHover: a.prefs.NoListHover("search"), NoRecordHover: a.prefs.NoListHover("search-records"), Scene: f.scene, Token: f.token, SelectionToken: resultSelectionToken(p), SelectedRow: p.matchRow, Files: p.searchReading.files, Disabled: p.loadingSnapshot || p.restoring(), Loading: p.primaryJob.Busy, Ready: p.searchReading.index != nil, Stale: p.draft.Text() != p.searchReading.text || p.draft.Regexp() != p.searchReading.regexp, RecordsOpen: p.searchRecords.open, Delivery: p.searchDelivery, Error: jobErrorFor(c, &p.primaryJob), ContextID: displayed.id, ContextReady: searchContextReady(p), ContextError: jobErrorFor(c, &p.searchReading.job), FileError: jobErrorFor(c, &p.fileJob)}
	v.DetailsHidden = p.detailsHidden
	key := pageFocusKey(p, "query")
	v.Query = searchview.Field{Key: key, Lifetime: a.textLifetime(key), Value: p.draft.Text(), Label: text("代码搜索输入")}
	key = pageFocusKey(p, "search-records")
	v.RecordFilter = searchview.Field{Key: key, Lifetime: a.textLifetime(key), Value: p.searchRecords.filter, Label: text("筛选搜索记录"), Placeholder: text("筛选搜索记录…")}
	v.Search = f.control(text("搜索"), "", "history.search", cmdexec.Args{Kind: "code", Query: cmdexec.Text(p.draft.Text()), Regexp: cmdexec.Bool(p.draft.Regexp())}, false, false)
	v.ClearQuery = f.control(text("清除代码搜索"), "close", "history.search", cmdexec.Args{Kind: "code", Query: cmdexec.Text(""), Regexp: cmdexec.Bool(p.draft.Regexp())}, false, false)
	v.RegexpControl = f.control(text("正则表达式"), "", "search.input", cmdexec.Args{Regexp: cmdexec.Bool(!p.draft.Regexp())}, false, p.draft.Regexp())
	v.RegexpControl.Caption = ".*"
	v.RegexpControl.Tooltip = text("正则表达式（POSIX ERE）；提交与身份忽略大小写，代码变更区分大小写，版本代码正则忽略大小写")
	v.Records = f.control(text("搜索记录与收藏"), "clock", "layout.panel", cmdexec.Args{Panel: "search-records", Visible: cmdexec.Bool(!p.searchRecords.open)}, false, p.searchRecords.open)
	v.Previous = f.control(text("上一个搜索结果"), "up", "search.navigate", cmdexec.Args{Direction: "previous"}, len(p.matches) == 0 || p.matchRow <= 0 || p.primaryJob.Busy, false)
	v.Next = f.control(text("下一个搜索结果"), "down", "search.navigate", cmdexec.Args{Direction: "next"}, len(p.matches) == 0 || p.matchRow >= len(p.matches)-1 || p.primaryJob.Busy, false)
	v.Previous.Tooltip = text("上一个搜索结果 · ⇧F3")
	v.Next.Tooltip = text("下一个搜索结果 · F3")
	v.OpenResults = f.control(text("所选结果在新标签页打开"), "new-tab", "results.open", cmdexec.Args{}, p.matchSelected.Len() == 0 || p.primaryJob.Busy, false)
	for _, control := range []*searchview.Control{&v.Previous, &v.Next, &v.OpenResults} {
		control.Scope = v.SelectionToken
	}
	v.ClearQuery.Scope = p.draft.Text()
	selected := selectedResultRows(p)
	if n := len(selected); n > 1 {
		files := v.Files
		if n < len(p.matches) {
			unique := make(map[string]bool)
			for _, i := range selected {
				unique[p.matches[i].Path] = true
			}
			files = len(unique)
		}
		v.Selection = fmt.Sprintf(text("已选 %d 行 · %d 个文件"), n, files)
		v.OpenResults.Tooltip += " · " + v.Selection
	}
	if v.Stale && p.searchReading.text != "" {
		v.Applied = fmt.Sprintf(text("当前结果来自「%s」"), p.searchReading.text)
	}
	if v.Ready && !v.Loading && v.Error == "" && len(p.matches) == 0 && p.searchReading.text != "" && len(p.searchSubset) == 0 {
		v.EmptyTitle = fmt.Sprintf(text("此版本中没有找到「%s」"), p.searchReading.text)
		v.EmptyFocusKey = f.control(text("修改搜索词"), "", "ui.focus", cmdexec.Args{Target: "search-input"}, v.Disabled, false).Key
	}
	if fquery := p.failedQuery; fquery != nil {
		label := "重试"
		if fquery.Query.Text != p.draft.Text() || fquery.Query.Regexp != p.draft.Regexp() {
			label = "重试原查询"
		}
		v.Retry = f.control(text(label), "", "page.query.retry", cmdexec.Args{}, retryQueryDisabled(p) != "", false)
		v.Retry.Tooltip = fmt.Sprintf(text("重新执行「%s」"), fquery.Query.Text)
		if v.Error != "" {
			v.ErrorDetail = v.Error
			if fquery.Query.Regexp && strings.Contains(v.Error, "brackets ([ ]) not balanced") {
				v.Error = fmt.Sprintf(text("正则表达式「%s」的方括号不匹配"), fquery.Query.Text)
			} else {
				v.Error = fmt.Sprintf(text("查询「%s」失败"), fquery.Query.Text) + " · " + v.ErrorDetail
			}
		}
	}
	context := []searchview.Row{}
	if displayed.id != "" {
		hit := displayed.hit
		v.ContextLine = hit.Line
		v.ContextPath = hit.Path
		v.ContextTitle = fmt.Sprintf("%s:%d", hit.Path, hit.Line)
		for i := max(0, hit.Line-4); i < min(len(displayed.lines), hit.Line+3); i++ {
			line := searchview.Row{Line: i + 1, Text: displayed.lines[i]}
			if match, ok := displayed.hits[i+1]; ok && match.Text == line.Text {
				for _, r := range match.Ranges {
					line.Ranges = append(line.Ranges, searchview.TextRange{Start: r.Start, End: r.End})
				}
			}
			context = append(context, line)
		}
	} else if row := p.matchRow; row >= 0 && row < len(p.matches) {
		hit := p.matches[row]
		v.ContextPath = hit.Path
		v.ContextTitle = fmt.Sprintf("%s:%d", hit.Path, hit.Line)
	}
	if row, ok := p.searchDocument.Row(p.matchRow); ok && row.Path == v.ContextPath {
		v.ContextHint = row.Hint
	}
	records := []searchview.Record{}
	recent := 0
	for _, starred := range []bool{true, false} {
		for _, record := range a.prefs.Searches[recordKey(p.repo)] {
			if !starred && !record.Starred {
				recent++
				v.CanClearRecords = true
			}
			if record.Starred != starred || !strings.Contains(strings.ToLower(text(gitread.SearchKindLabel(record.Query.Kind))+" "+record.Query.Kind+" "+record.Query.SearchLabel()+" "+record.Where(localeText([]string{c.Locale()}))), strings.ToLower(p.searchRecords.filter)) {
				continue
			}
			entry := searchview.Record{Key: record.ID, Title: text(gitread.SearchKindLabel(record.Query.Kind)) + " · " + record.Query.SearchLabel(), Detail: record.Where(localeText([]string{c.Locale()}))}
			entry.Replay = f.control(text("执行搜索：")+record.Query.SearchLabel(), "", "search.replay", cmdexec.Args{Target: record.ID}, false, false)
			mode, label := "star", "收藏搜索"
			if record.Starred {
				mode, label = "unstar", "取消收藏搜索"
			}
			entry.Star = f.control(text(label), "star", "search.record.manage", cmdexec.Args{Target: record.ID, Mode: mode}, false, record.Starred)
			entry.Delete = f.control(text("删除搜索记录"), "trash", "search.record.manage", cmdexec.Args{Target: record.ID, Mode: "delete"}, false, false)
			records = append(records, entry)
		}
	}
	v.ClearRecords = f.control(fmt.Sprintf("%s (%d)", text("清除未收藏记录"), recent), "", "search.record.manage", cmdexec.Args{Mode: "clear-recent"}, !v.CanClearRecords, false)
	v.ClearRecords.Scope = cmdkernel.Key(a.prefs.Searches[recordKey(p.repo)])
	background, foreground := a.colors.Match(c.Theme().Dark)
	paint := a.paint(c)
	style := searchview.Style{WrapContext: a.prefs.SearchContextWrap, HashLength: preferences.HashLength(a.prefs.HashLength), ContextFont: a.prefs.Font, ContextFontSize: a.prefs.FontSize, InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"), MatchBackground: background, MatchText: foreground}
	reading := searchview.Reading{Version: p.searchReadingVersion, LayoutVersion: a.tabLayouts[p.kind].revision, Position: p.searchPosition, ContextX: p.searchContextX, ContextY: p.searchContextY, Split: a.layoutSize("search-results", p)}
	if displayed.id != "" {
		reading.ContextX, reading.ContextY = displayed.x, displayed.y
	}
	columns := historyColumnValues(a.tabLayouts[p.kind].Primary)
	reading.Order = columns.Order
	for _, w := range columns.Widths {
		reading.Widths = append(reading.Widths, searchview.ColumnWidth{ID: w.ID, Width: w.Width})
	}
	labels := []searchview.Label{}
	for _, label := range []struct{ key, text string }{{"↑↓ 选择 · ↵ 执行搜索", "↑↓ 选择 · ↵ 执行搜索"}, {"确认清除本仓库全部未收藏记录", "确认清除本仓库全部未收藏记录"}, {"没有匹配的记录", "没有匹配的记录"}, {"edit-search", "修改搜索词"}, {"open-records", "搜索记录"}, {"empty-help", "检查拼写或正则选项，也可以换个版本。"}, {"revision", "代码内容 @ "}, {"context", "搜索上下文"}, {"file", "文件"}, {"line", "行"}, {"text", "内容"}, {"results", "代码搜索结果"}, {"counts", "%d 个文件 · %d 行匹配"}, {"records", "搜索记录与收藏"}, {"no-records", "没有搜索记录"}, {"clear-record-filter", "清除搜索记录过滤"}, {"actions", "结果操作"}} {
		labels = append(labels, searchview.Label{Key: label.key, Text: text(label.text)})
	}
	icons := []searchview.Icon{}
	for _, name := range []string{"close", "clock", "up", "down", "new-tab", "toc", "star", "trash"} {
		icons = append(icons, searchview.Icon{Name: name, SVG: appIcons[name]})
	}
	f.model = searchview.New(v, style, p.searchDocument, reading, selected, context, records, a.searchResultMenu(&f, text), labels, icons)
	return f
}
