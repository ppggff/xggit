package app

// Native mount. Prepare file tree rows and controls with their scene and frame identity.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/feature/pages"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"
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
	paint := a.paint(c)
	icons := []filetreeview.Icon{}
	for name, image := range appIcons {
		icons = append(icons, filetreeview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	style := filetreeview.Style{InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"), MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border"), SelectedIcon: a.colors.Own("icon.selected", c.Theme().AccentText)}
	style.Font, style.FontSize = typeface.Of(a.prefs.Typefaces, "files", "", 0)
	f.model, f.actions = a.fileTreeRows.Project(list, files.Display{
		Frame: files.Frame{
			Target: files.Target{Repository: p.repo.Identity(), Page: p.ID()},
			Values: filetreeview.Values{NoRowHover: a.prefs.NoListHover("files"), Scene: f.scene, Token: f.token, Loading: p.loadingSnapshot, PendingRestore: p.restoreUnfinished() || p.detail.PlacePending()},
			Input:  key, Lifetime: a.textLifetime(key), Read: p.treeJob.Err,
			Columns: tablecolumns.Columns(layout.Files), ColumnsVersion: layout.Revision(), Text: text,
		},
		Instance: p.commandInstance, Location: p.repo.Location(), Palette: cmdkernel.Key([]any{c.Locale(), c.Theme().Dark, a.colors.Key()}),
		Look: files.Look{Text: text, Icon: files.FileIcon, Status: paint.Status}, Style: style, Icons: icons,
	})
	return f
}

// Build only the requested row's menu, and use the same description when
// validating the choice against the original frame.
func (a *App) fileTreeRowMenu(f fileTreeFrame, target string) ([]filetreeview.MenuItem, files.Actions) {
	p := f.page
	return p.files.RowMenu(target, files.RowContext{
		Target: files.Target{Repository: p.repo.Identity(), Page: p.ID()}, Text: localeText([]string{f.locale}),
		Known:   func(path string) bool { return copyPathKnown(p, path) },
		Valid:   func() bool { return a.fileTreeFrameValid(f) },
		Loading: p.loadingSnapshot, Conflicts: p.Scope() == "conflicts", Module: p.fileBody.Module() != nil, Current: p.CurrentPath(),
		Copies: func(path string, add func(string, string, string, string)) {
			for _, v := range copyPathValues(p, path) {
				add(v.Kind, v.Target, v.Label, v.Text)
			}
		},
		Side: func() int { return p.FileNavigationSide(p.hasDiff()) },
		Destination: func(file gitread.File, side int, history bool) (string, string, bool) {
			rev, path := p.LocationFor(p.repo, file, side).Target(history)
			return rev, path, pages.ValidFile(p.repo.EmptyTree, rev, path)
		},
	})
}
