package app

// Native mount. Prepare file tree rows and controls with their scene and frame identity.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/feature/pages"
	"xggit/internal/filetreeview"
	"xggit/internal/tablecolumns"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

// Executable requests and writable owners never cross the filetreeview boundary.
type fileTreeFrame struct {
	owner        *session
	page         *page
	guard        cmdkernel.Guard
	scene, token string
	locale       string
	model        filetreeview.Snapshot
	actions      files.Actions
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
	return cmdkernel.Key([]any{a.fileTreeScene(s, p), a.navigationMenuToken(s), fileTreeToken(p), p.Comparison(), p.Mode(), p.Side(), p.Scope(), p.CurrentPath(), p.files.Options(), p.loadingSnapshot, p.detailJob.Seq, p.detailJob.Busy, p.fileJob.Seq, p.fileJob.Busy, p.treeJob.Seq, p.treeJob.Busy, p.treeJob.Err, p.files.Reading().Folder, p.files.Reading().Paused, a.tabLayouts[p.Kind()].Revision(), p.files.Place().Version})
}
func (a *App) fileTreeFrameValid(f fileTreeFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.Matches(a.historyOwnerGuard(f.owner, f.page)) && f.token == a.fileTreeFrameToken(f.owner, f.page)
}
func (a *App) projectFileTree(c *ui.Context, s *session, p *page) fileTreeFrame {
	f := fileTreeFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.fileTreeScene(s, p), locale: c.Locale()}
	f.token = a.fileTreeFrameToken(s, p)
	text := func(key string) string { return tr(c, key) }
	list, layout := a.displayedFiles(s, p), a.tabLayouts[p.Kind()]
	key := pageFocusKey(p, "file-filter")
	values, actions := files.View(list, files.Frame{
		Target: files.Target{Repository: p.repo.Identity(), Page: p.ID()},
		Values: filetreeview.Values{NoRowHover: a.prefs.NoListHover("files"), Scene: f.scene, Token: f.token, Loading: p.loadingSnapshot, PendingRestore: p.restoreUnfinished() || p.detail.PlacePending(),
			TargetKey: cmdkernel.Key([]any{f.scene, p.repo.Location(), p.Comparison(), p.Mode(), p.Side(), p.Scope(), p.files.Options().Order()}),
			Reading:   filetreeview.Reading{Rows: fileTreeRowsToken(p)}},
		Input: key, Lifetime: a.textLifetime(key), Read: p.treeJob.Err,
		Columns: tablecolumns.Columns(layout.Files), ColumnsVersion: layout.Revision(), Text: text,
	})
	f.actions = actions
	// A comparison can change before its new tree arrives. Invalidate
	// decorations immediately, even when the loaded paths did not change.
	rowsKey := fileTreeRowsKey{
		instance: p.commandInstance, generation: p.files.Generation(), stats: p.files.Counts(),
		count: p.files.Tree().RootCount(), palette: cmdkernel.Key([]any{c.Locale(), c.Theme().Dark, a.colors.Key()}),
		decorated: list.HasChanges(), showStats: list.Numbered(),
	}
	cached, paint := a.fileTreeRows, a.paint(c)
	if cached.fileTreeRowsKey != rowsKey {
		model, widest := files.Rows(list, files.Look{Text: text, Icon: files.FileIcon, Status: paint.Status})
		cached = fileTreeRowsProjection{fileTreeRowsKey: rowsKey, widest: widest, model: model}
		a.fileTreeRows = cached
	}
	values.AddedWidest, values.DeletedWidest = cached.widest[0], cached.widest[1]
	icons := []filetreeview.Icon{}
	for name, image := range appIcons {
		icons = append(icons, filetreeview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	labels := map[string]string{}
	for _, key := range []string{"调整列布局", "拖动调整列宽", "调整文件名列宽", "排列", "状态", "行数", "文件列表", "二进制", "二进制文件不统计文本行数", "未读取行数；选择文件后更新，无明确比较的文件不统计", "文件行数 · 按当前比较与忽略空白设置统计；与单栏/双栏和上下文展开无关", "新增 %d 行", "删除 %d 行"} {
		labels[key] = text(key)
	}
	style := filetreeview.Style{InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"), MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border"), SelectedIcon: a.colors.Own("icon.selected", c.Theme().AccentText)}
	style.Font, style.FontSize = typeface.Of(a.prefs.Typefaces, "files", "", 0)
	f.model = cached.model.Reframe(values, style, icons, labels)
	return f
}

// Build only the requested row's menu, and use the same description when
// validating the choice against the original frame.
func (a *App) fileTreeRowMenu(f fileTreeFrame, target string) ([]filetreeview.MenuItem, files.Actions) {
	p := f.page
	folder := p.files.Tree().IsFolder(target)
	target = files.Path(target)
	file, ok := p.files.Listed(target)
	if !copyPathKnown(p, target) || p.loadingSnapshot || !a.fileTreeFrameValid(f) {
		return nil, nil
	}
	text := localeText([]string{f.locale})
	menu := files.Actions{}
	item := func(label, id string, args fileMenuInput, disabled bool) filetreeview.MenuItem {
		args.Repository, args.Page = p.repo.Identity(), p.ID()
		return menu.Item(label, id, args, disabled, false)
	}
	actions := func(side int) []filetreeview.MenuItem {
		location := p.LocationFor(p.repo, file, side)
		historyRev, historyPath := location.Target(true)
		blameRev, blamePath := location.Target(false)
		return []filetreeview.MenuItem{
			item(text("文件历史"), "file.history", fileMenuInput{Path: historyPath, Revision: historyRev}, !pages.ValidFile(p.repo.EmptyTree, historyRev, historyPath)),
			item("Blame", "file.blame", fileMenuInput{Path: blamePath, Revision: blameRev}, !pages.ValidFile(p.repo.EmptyTree, blameRev, blamePath) || file.Mode == "160000" || file.Status == "submodule" || p.fileBody.Module() != nil && file.Path == p.CurrentPath()),
		}
	}
	var items []filetreeview.MenuItem
	for _, value := range copyPathValues(p, target) {
		if folder && value.Kind == "file-old-path" {
			continue
		}
		items = append(items, item(text(value.Label), "clipboard.copy", fileMenuInput{Kind: value.Kind, Target: value.Target, Revision: cmdkernel.Key(value.Text)}, false))
	}
	if folder || !ok {
		return items, menu
	}
	items = append(items, filetreeview.MenuItem{Separator: true})
	items = append(items, actions(p.FileNavigationSide(p.hasDiff()))...)
	if p.Scope() != "conflicts" {
		items = append(items, filetreeview.MenuItem{Label: text("新版本"), Children: actions(0)}, filetreeview.MenuItem{Label: text("旧版本"), Children: actions(1)})
	}
	return items, menu
}

type fileMenuInput struct {
	cmdexec.Empty
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Path       string `json:"path,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Kind       string `json:"kind,omitempty"`
}
