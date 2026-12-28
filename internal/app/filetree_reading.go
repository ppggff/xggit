package app

// Native mount. Reconcile native tree positions with the rows belonging to the current list.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/files"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeui"
	"xggit/internal/filetreeview"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
	viewstate "xggit/internal/viewstate"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

func (p *page) filesComponentPose() (filetreeui.Report, bool) {
	if p == nil || p.filesSource.owner != p {
		return filetreeui.Report{}, false
	}
	report, ok := p.filesSource.native.Read()
	if !ok || report.Scene != p.filesSource.scene || report.Rows != fileTreeRowsToken(p) || !hasFileRoots(p) && (p.restoreUnfinished() || p.detail.PlacePending()) || report.Reading.Version != p.files.Place().Version || report.Reading.Position.Row < 0 || !viewstate.ValidCoordinate(report.Reading.Position.Offset) {
		return filetreeui.Report{}, false
	}
	return report, true
}

func fileTreeRowsToken(p *page) string { return p.files.Rows(p.commandInstance) }

func (p *page) fileTreeViewport() (stdwidgets.ListPosition, string) {
	place := p.listedFiles().Place()
	return place.Position, place.Anchor
}

// listedFiles is the list with the place that is on screen. Whatever changes the
// list begins with it, because the change can move the rows.
func (p *page) listedFiles() files.State {
	if report, ok := p.filesComponentPose(); ok {
		return p.files.At(report.Reading.Position, report.Reading.Anchor, true)
	}
	return p.files
}

func (p *page) captureFilesComponentPose() {
	if p != nil {
		p.files = p.listedFiles()
	}
}

// shownFiles is the list for the details that stay on screen during a read.
func (p *page) shownFiles() files.State {
	place := p.files.Place()
	place.Position, place.Anchor = p.fileTreeViewport()
	return p.files.Shown(place)
}

// leaveFilesMode changes between the changed files and those of the revision.
func (p *page) leaveFilesMode(mode int) *workspacesnapshot.AppFilesModeReading {
	list, saved := p.listedFiles().Leaving(p.Mode(), mode, p.Comparison(), p.CurrentPath())
	p.files = list
	return saved
}

func (a *App) filesColumnsState(p *page) *feature.ColumnsState {
	if !readingPage(p) {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.Kind()].Files))
}

func (a *App) folderReadState(p *page) *files.FolderRead {
	kind := "rebuild"
	if c := p.treeJob.Command; c != nil {
		kind = c.Kind
	}
	return a.filesPage(p).FolderRead(kind)
}

func (a *App) filesView(c *ui.Context, p *page) {
	s := a.sessionForPage(p)
	if s == nil && p.loadingSnapshot {
		s = a.current()
	}
	if s == nil {
		return
	}
	if a.fileTreeUI == nil {
		a.fileTreeUI = filetreeui.New()
	}
	frame := a.projectFileTree(c, s, p)
	// The same page can move to another scene, which also releases its old one.
	if a.fileTreeMount.page == p && p.filesSource.scene != frame.scene {
		p.captureFilesComponentPose()
	}
	a.fileTreeMount.show(p, frame.scene, (*page).captureFilesComponentPose, a.fileTreeUI.ReleaseScenes)
	p.filesSource = pageSource[filetreeui.ReadingSource]{native: a.fileTreeUI.Source(frame.scene), owner: p, scene: frame.scene}
	menus := filetreecommand.NewMenuReader(func(path string) []filetreeview.MenuItem {
		items, _ := a.fileTreeRowMenu(frame, path)
		return items
	})
	report := a.fileTreeUI.Render(c, frame.model, menus)
	if err := a.consumeFileTreeReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
	if report.HasColumns {
		a.fileTreeUI.ColumnsOutcome(frame.scene)
	}
}
