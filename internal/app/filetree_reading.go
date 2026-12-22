package app

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeui"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

type otherFilesModeReading struct {
	comparison gitread.Comparison
	value      workspacesnapshot.AppFilesModeReading
}

func cloneFilesModeReading(v *workspacesnapshot.AppFilesModeReading) *workspacesnapshot.AppFilesModeReading {
	if v == nil {
		return nil
	}
	next := *v
	next.OpenDirs = slices.Clone(v.OpenDirs)
	return &next
}

func (p *page) savedOtherFilesMode(mode int) *workspacesnapshot.AppFilesModeReading {
	if v := p.otherFilesMode; v != nil && v.value.Mode == mode && v.comparison == p.comparison {
		return cloneFilesModeReading(&v.value)
	}
	return nil
}

func (p *page) changeFilesMode(mode int) *workspacesnapshot.AppFilesModeReading {
	restore := p.savedOtherFilesMode(mode)
	position, anchor := p.fileTreeViewport()
	dirs := slices.Collect(p.openDirs.All())
	if p.filterTreeActive {
		dirs = slices.Clone(p.filterTreeOpen)
	}
	slices.Sort(dirs)
	p.otherFilesMode = &otherFilesModeReading{comparison: p.comparison, value: workspacesnapshot.AppFilesModeReading{
		Mode: p.mode, Path: p.currentPath, Anchor: anchor, Position: encodeUiListPosition(position), OpenDirs: dirs, Collapsed: p.treeCollapsed,
	}}
	p.openDirs.Clear()
	p.filterTreeOpen, p.filterTreeActive = nil, false
	p.treeCollapsed = false
	if restore != nil {
		for _, dir := range restore.OpenDirs {
			p.openDirs.Add(dir)
		}
		p.treeCollapsed = restore.Collapsed
	}
	p.resetFilesReading()
	return restore
}

func fileTreeRowsToken(p *page) string {
	var roots *string
	if len(p.roots) > 0 {
		roots = &p.roots[0]
	}
	return fmt.Sprintf("files:%d:%d:%d:%p:%d", p.commandInstance, p.treeProjection, p.openDirs.revision, roots, len(p.roots))
}
func (p *page) restoreFilesPosition(position stdwidgets.ListPosition, anchor string) {
	if !validHistoryCoordinate(position.Offset) {
		position.Offset = 0
	}
	position.Row = max(0, position.Row)
	p.filesPosition, p.filesAnchor = position, anchor
	p.filesPositionKnown = true
	p.filesReadingVersion++
	p.filesRevealSerial++
}
func (p *page) resetFilesReading() {
	p.restoreFilesPosition(stdwidgets.ListPosition{}, "")
	p.filesPositionKnown = false
}
func (p *page) filesComponentPose() (filetreeui.Report, bool) {
	if p == nil || p.filesSource.owner != p {
		return filetreeui.Report{}, false
	}
	report, ok := p.filesSource.native.Read()
	if !ok || report.Scene != p.filesSource.scene || report.Rows != fileTreeRowsToken(p) || len(p.roots) == 0 && (p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreReading != nil) || report.Reading.Version != p.filesReadingVersion || report.Reading.Position.Row < 0 || !validHistoryCoordinate(report.Reading.Position.Offset) {
		return filetreeui.Report{}, false
	}
	return report, true
}
func (p *page) fileTreeViewport() (stdwidgets.ListPosition, string) {
	if report, ok := p.filesComponentPose(); ok {
		return report.Reading.Position, report.Reading.Anchor
	}
	return p.filesPosition, p.filesAnchor
}
func (p *page) captureFilesComponentPose() {
	if p != nil {
		if _, ok := p.filesComponentPose(); ok {
			p.filesPositionKnown = true
		}
		p.filesPosition, p.filesAnchor = p.fileTreeViewport()
	}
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
		a.error = err.Error()
	}
	if report.HasColumns {
		a.fileTreeUI.ColumnsOutcome(frame.scene)
	}
}
