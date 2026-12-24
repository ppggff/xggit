package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/filetreeview"
)

// Executable requests and writable owners never cross the filetreeview boundary.
type fileTreeFrame struct {
	owner        *session
	page         *page
	guard        cmdkernel.Guard
	scene, token string
	locale       string
	model        filetreeview.Snapshot
	requests     map[string]UICommandRequest
}

type fileTreeRowsKey struct {
	instance             uint64
	generation, stats    uint64
	count                int
	palette              string
	decorated, showStats bool
}

type fileTreeRowsProjection struct {
	fileTreeRowsKey
	widest [2]string
	model  filetreeview.Snapshot
}

func (a *App) fileTreeScene(s *session, p *page) string {
	return a.pageMountScene("files", s, detailMountPage(p))
}
func (a *App) fileTreeFrameToken(s *session, p *page) string {
	return cmdkernel.Key([]any{a.fileTreeScene(s, p), a.navigationMenuToken(s), fileTreeToken(p), p.comparison, p.mode, p.side, p.scope, p.currentPath, p.fileOptions, p.loadingSnapshot, p.detailJob.Seq, p.detailJob.Busy, p.fileJob.Seq, p.fileJob.Busy, p.treeJob.Seq, p.treeJob.Busy, p.treeJob.Err, p.directoryLoading, p.directoryReadPaused, a.tabLayouts[p.kind].revision, p.filesReadingVersion})
}
func (a *App) fileTreeFrameValid(f fileTreeFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.Matches(a.historyOwnerGuard(f.owner, f.page)) && f.token == a.fileTreeFrameToken(f.owner, f.page)
}
func (f *fileTreeFrame) item(label, id string, args cmdexec.Args, disabled, checked bool) filetreeview.MenuItem {
	args.Repository, args.Page = f.page.repo.Identity(), f.page.id
	return f.rawItem(label, id, cmdexec.EncodeArgs(args), disabled, checked)
}

// filesItem submits one of the files.* requests, which carry their own target.
func (f *fileTreeFrame) filesItem(label, id string, args any, disabled, checked bool) filetreeview.MenuItem {
	raw, _ := json.Marshal(args)
	return f.rawItem(label, id, raw, disabled, checked)
}
func (f *fileTreeFrame) rawItem(label, id string, args json.RawMessage, disabled, checked bool) filetreeview.MenuItem {
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: "menu"}
	key := id + ":" + cmdkernel.Key(request.Arguments)
	if !disabled {
		f.requests[key] = request
	}
	return filetreeview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
}
func (f *fileTreeFrame) control(label, tip, icon, id string, args cmdexec.Args, disabled, selected bool) filetreeview.Control {
	return itemControl(f.item(label, id, args, disabled, selected), tip, icon)
}
func itemControl(v filetreeview.MenuItem, tip, icon string) filetreeview.Control {
	return filetreeview.Control{Key: v.Key, Label: v.Label, Tooltip: tip, Icon: icon, Disabled: v.Disabled, Selected: v.Checked}
}
func (a *App) projectFileTree(c *ui.Context, s *session, p *page) fileTreeFrame {
	guard := a.historyOwnerGuard(s, p)
	f := fileTreeFrame{owner: s, page: p, guard: guard, scene: a.fileTreeScene(s, p), locale: c.Locale(), requests: map[string]UICommandRequest{}}
	f.token = a.fileTreeFrameToken(s, p)
	text := func(key string) string { return tr(c, key) }
	list := a.displayedFiles(s, p)
	path := p.fileRowKey(list.selected)
	v := filetreeview.Values{NoRowHover: a.prefs.noListHover("files"), Scene: f.scene, Token: f.token, TargetKey: cmdkernel.Key([]any{f.scene, p.repo.Location(), p.comparison, p.mode, p.side, p.scope, p.fileOptions.Order()}), SelectionToken: path, CurrentPath: path, Loading: p.loadingSnapshot, Directory: p.directory != nil, TreeMode: p.mode == 1, Whole: p.fileOptions.Whole(), Flat: p.fileOptions.Flat(), Collapsed: p.treeCollapsed, PendingRestore: p.restoreUnfinished() || p.placePending(), Expanded: slices.Collect(p.openDirs.All())}
	slices.Sort(v.Expanded)
	placeholder := fmt.Sprintf(text("过滤 %d 个文件"), len(p.files))
	if p.fileListPartial {
		placeholder = text("过滤已加载路径")
	} else if p.directory != nil {
		placeholder = text("过滤已加载路径 · 回车搜索全部")
		if p.fileOptions.Whole() {
			placeholder = text("过滤全部路径")
		}
	}
	key := pageFocusKey(p, "file-filter")
	v.Input = filetreeview.Field{Key: key, Lifetime: a.textLifetime(key), Value: p.fileOptions.Filter(), Label: text("文件过滤"), Placeholder: placeholder, Short: fmt.Sprintf(text("过滤 %d"), len(p.files)), Minimal: text("过滤"), Tooltip: text("输入只过滤当前路径范围；回车或搜索图标查找整个提交的文件路径，不搜索代码内容")}
	if p.directory != nil || p.fileListPartial {
		v.Input.Short = v.Input.Minimal
	}
	if p.fileListPartial && p.statsJob.Busy {
		v.StatisticsHint = text("正在读取完整改动文件清单…")
	} else if p.fileListPartial && !p.loadingSnapshot {
		v.Error = text("改动文件清单不完整，请刷新详情")
		if p.fileStatisticsError != "" {
			v.Error += " · " + p.fileStatisticsError
		}
	} else if p.statsJob.Busy {
		v.StatisticsHint = text("正在计算改动行数…")
	} else if p.mode == 0 && len(p.files) > 0 && p.fileStatisticsError != "" {
		v.Error = text("未能取得改动行数") + " · " + p.fileStatisticsError
	}
	target := filesTarget{Repository: p.repo.Identity(), Page: p.id}
	v.Clear = itemControl(f.filesItem(text("清除文件过滤"), "files.filter", filesFilterRequest{filesTarget: target, Query: cmdexec.Text("")}, false, false), text("清除文件过滤"), "close")
	scope, label, tip := "all", text("查找整个提交"), text("搜索整个提交的文件路径 · 回车；不会搜索代码内容")
	if p.fileOptions.Whole() {
		scope, label = "loaded", text("返回目录浏览")
		tip = label
	}
	v.Scope = itemControl(f.filesItem(label, "files.scope", filesScopeRequest{filesTarget: target, Scope: scope}, p.treeJob.Busy, p.fileOptions.Whole()), tip, "search")
	expand := fileTreeAllCollapsed(p) && !p.expandAllPending
	label, tip, icon := text("折叠文件目录"), text("折叠全部目录"), "collapse"
	if expand {
		label, tip, icon = text("展开文件目录"), text("展开全部目录"), "expand"
	}
	v.Toggle = f.control(label, tip, icon, "tree.expand", cmdexec.Args{Tree: "files", Expanded: cmdexec.Bool(expand)}, !fileTreeHasFolders(p), false)
	order := p.fileOptions.Order()
	v.Arrange = []filetreeview.MenuItem{
		f.item(text("折叠全部目录"), "tree.expand", cmdexec.Args{Tree: "files", Expanded: cmdexec.Bool(false)}, false, false),
		f.item(text("展开全部目录"), "tree.expand", cmdexec.Args{Tree: "files", Expanded: cmdexec.Bool(true)}, false, false),
		f.item(text("展开已加载目录"), "tree.expand", cmdexec.Args{Tree: "files", Expanded: cmdexec.Bool(true), Mode: "loaded"}, false, false),
		f.item(text("收起文件栏"), "layout.panel", cmdexec.Args{Panel: "files", Visible: cmdexec.Bool(false)}, false, false), {Separator: true},
		f.filesItem(text("目录树"), "files.layout", filesLayoutRequest{filesTarget: target, Mode: "tree"}, false, !p.fileOptions.Flat()),
		f.filesItem(text("路径列表"), "files.layout", filesLayoutRequest{filesTarget: target, Mode: "list"}, false, p.fileOptions.Flat()), {Separator: true},
		f.filesItem(text("默认顺序"), "files.sort", filesSortRequest{filesTarget: target, Sort: "default"}, false, order.Sort == filelist.SortDefault),
		f.filesItem(text("名称升序"), "files.sort", filesSortRequest{filesTarget: target, Sort: "name"}, false, order.Sort == filelist.SortName),
		f.filesItem(text("名称降序"), "files.sort", filesSortRequest{filesTarget: target, Sort: "name-desc"}, false, order.Sort == filelist.SortNameDescending),
		{Separator: true}, f.filesItem(text("文件夹优先"), "files.sort", filesSortRequest{filesTarget: target, FoldersFirst: cmdexec.Bool(!order.FoldersFirst)}, p.fileOptions.Flat(), order.FoldersFirst)}
	if p.mode == 1 && p.directory != nil {
		v.Error = p.treeJob.Err
		if len(p.directory.failed) > 0 {
			v.Retry = f.control(text("重试目录"), text("重试目录"), "", "tree.retry", cmdexec.Args{}, false, false)
		}
	}
	v.Reading = filetreeview.Reading{Rows: fileTreeRowsToken(p), Installed: p.filesPositionKnown, Version: p.filesReadingVersion, ColumnsVersion: a.tabLayouts[p.kind].revision, RevealSerial: p.filesRevealSerial, Position: p.filesPosition, Anchor: p.filesAnchor, ColumnOrder: slices.Clone(a.tabLayouts[p.kind].Files.Order)}
	for id, width := range a.tabLayouts[p.kind].Files.Widths {
		v.Reading.ColumnWidths = append(v.Reading.ColumnWidths, filetreeview.ColumnWidth{ID: id, Width: width})
	}
	slices.SortFunc(v.Reading.ColumnWidths, func(a, b filetreeview.ColumnWidth) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	// A comparison can change before its new tree arrives. Invalidate
	// decorations immediately, even when the loaded paths did not change.
	rowsKey := fileTreeRowsKey{
		instance: p.commandInstance, generation: p.treeProjection, stats: p.fileStatsProjection,
		count: len(p.roots), palette: cmdkernel.Key([]any{c.Locale(), c.Theme().Dark, a.displayTheme()}),
		decorated: list.changes != nil, showStats: list.showStats,
	}
	cached := a.fileTreeRows
	if cached.fileTreeRowsKey != rowsKey {
		model, widest := a.projectFileTreeRows(c, list)
		cached = fileTreeRowsProjection{fileTreeRowsKey: rowsKey, widest: widest, model: model}
		a.fileTreeRows = cached
	}
	v.AddedWidest, v.DeletedWidest = cached.widest[0], cached.widest[1]
	icons := []filetreeview.Icon{}
	for name, image := range appIcons {
		icons = append(icons, filetreeview.Icon{Name: name, Image: image, Color: paletteIcon(c, name, a)})
	}
	labels := map[string]string{}
	for _, key := range []string{"调整列布局", "拖动调整列宽", "调整文件名列宽", "排列", "状态", "行数", "文件列表", "二进制", "二进制文件不统计文本行数", "未读取行数；选择文件后更新，无明确比较的文件不统计", "文件行数 · 按当前比较与忽略空白设置统计；与单栏/双栏和上下文展开无关", "新增 %d 行", "删除 %d 行"} {
		labels[key] = text(key)
	}
	style := filetreeview.Style{InputDecorated: widgetDecorated(c, "input.border", a), InputBorder: paletteWidget(c, "input.border", a), MenuDecorated: widgetDecorated(c, "action.border", a), MenuBorder: paletteWidget(c, "action.border", a), SelectedIcon: a.themeColor("icon.selected", c.Theme().AccentText)}
	style.Font, style.FontSize = a.prefs.regionFont("files", "", 0)
	f.model = cached.model.Reframe(v, style, icons, labels)
	return f
}

func (a *App) projectFileTreeRows(c *ui.Context, list fileList) (filetreeview.Snapshot, [2]string) {
	p := list.page
	var widest [2]string
	nodes := make([]filetreeview.Node, 0, len(p.fileMap)+len(p.children))
	for _, key := range fileTreeNodeKeys(p) {
		path := fileRowPath(key)
		children, folder := p.children[key]
		node := filetreeview.Node{Key: key, Label: p.treeLabels[key], Tooltip: path, Folder: folder, Children: children, Icon: "folder"}
		if file, ok := p.fileMap[path]; ok && !folder {
			node.PathHint = p.pathHints[path]
			file = list.row(file)
			node.ShowStats = list.showStats
			node.Icon = fileIconName(path)
			status := file.Status
			if file.Mode == "160000" {
				node.Icon = "worktree"
				status = "submodule"
			}
			symbol, meaning, _ := statusStyle(status, c.Theme().Dark)
			node.Status, node.StatusTooltip = symbol, tr(c, meaning)+" · "+file.Status
			node.StatusColor, node.SelectedStatusColor = fileStatusForeground(c, status, false, a), fileStatusForeground(c, status, true, a)
			node.AddedColor, node.SelectedAddedColor = fileStatusForeground(c, "A", false, a), fileStatusForeground(c, "A", true, a)
			node.DeletedColor, node.SelectedDeletedColor = fileStatusForeground(c, "D", false, a), fileStatusForeground(c, "D", true, a)
			if stats := file.Stats; stats != nil {
				node.Stats = filetreeview.Stats{Known: true, Binary: stats.Binary, Added: stats.Added, Deleted: stats.Deleted}
				for i, count := range []int{stats.Added, stats.Deleted} {
					if n := fmt.Sprintf([]string{"+%d", "−%d"}[i], count); count != 0 && len(n) > len(widest[i]) {
						widest[i] = n
					}
				}
			}
		}
		nodes = append(nodes, node)
	}
	return filetreeview.New(filetreeview.Values{}, p.roots, nodes, filetreeview.Style{}, nil, nil), widest
}

// Build only the requested row's menu, and use the same description when
// validating the choice against the original frame.
func (a *App) fileTreeRowMenu(f fileTreeFrame, target string) ([]filetreeview.MenuItem, map[string]UICommandRequest) {
	p := f.page
	_, folder := p.children[target]
	target = fileRowPath(target)
	file, ok := p.fileMap[target]
	if !copyPathKnown(p, target) || p.loadingSnapshot || !a.fileTreeFrameValid(f) {
		return nil, nil
	}
	text := localeText([]string{f.locale})
	f.requests = map[string]UICommandRequest{}
	actions := func(side int) []filetreeview.MenuItem {
		historyRev, historyPath := historyFileSource(p.repo, p.comparison, file, p.scope, side)
		blameRev, blamePath := fileSource(p.repo, p.comparison, file, p.scope, side)
		return []filetreeview.MenuItem{
			f.item(text("文件历史"), "file.history", cmdexec.Args{Path: historyPath, Revision: historyRev}, !fileNavigationTarget(p.repo, historyRev, historyPath), false),
			f.item("Blame", "file.blame", cmdexec.Args{Path: blamePath, Revision: blameRev}, !fileNavigationTarget(p.repo, blameRev, blamePath) || file.Mode == "160000" || file.Status == "submodule" || p.module != nil && file.Path == p.currentPath, false),
		}
	}
	var items []filetreeview.MenuItem
	for _, value := range copyPathValues(p, target) {
		if folder && value.kind == "file-old-path" {
			continue
		}
		items = append(items, f.item(text(value.label), "clipboard.copy", cmdexec.Args{Kind: value.kind, Target: value.target, Revision: clipboardKey(value.text)}, false, false))
	}
	if folder || !ok {
		return items, f.requests
	}
	items = append(items, filetreeview.MenuItem{Separator: true})
	items = append(items, actions(fileNavigationSide(p))...)
	if p.scope != "conflicts" {
		items = append(items, filetreeview.MenuItem{Label: text("新版本"), Children: actions(0)}, filetreeview.MenuItem{Label: text("旧版本"), Children: actions(1)})
	}
	return items, f.requests
}
func fileTreeNodeKeys(p *page) []string {
	seen := map[string]bool{}
	for key, children := range p.children {
		seen[key] = true
		for _, child := range children {
			seen[child] = true
		}
	}
	for _, key := range p.roots {
		seen[key] = true
	}
	out := []string{}
	for key := range seen {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}
