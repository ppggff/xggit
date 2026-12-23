package app

import (
	"path"
	"slices"
)

func sidebarClosed(s *session, key string) bool {
	if s.current().sideFilter != "" {
		return s.current().filterCollapsed[key]
	}
	return s.current().collapsed[key]
}
func collapseFileTree(p *page) {
	p.captureFilesComponentPose()
	p.filesReadingVersion++
	p.filesRevealSerial++
	p.openDirs.Clear()
	p.treeCollapsed = true
	if p.filterTreeActive {
		p.filterTreeOpen = nil
	}
	if p.treeJob.busy && (!p.directoryReadFull || p.expandAllPending) {
		p.treeJob.stop()
		p.directoryLoading = ""
	}
	p.expandAllPending = false
	rememberDetail(p)
}
func expandLoadedFileTree(p *page) {
	p.captureFilesComponentPose()
	p.filesReadingVersion++
	p.filesRevealSerial++
	p.treeCollapsed = false
	for dir := range p.children {
		if p.directory != nil && !p.fileOptions.Whole() {
			if _, known := p.directory.dirs[dir]; !known {
				continue
			}
		}
		p.openDirs.Add(dir)
	}
	if p.filterTreeActive {
		p.filterTreeOpen = slices.Collect(p.openDirs.All())
	}
	rememberDetail(p)
}
func (p *page) beginTreeFilter() {
	if p.fileOptions.Filter() != "" && !p.filterTreeActive {
		p.filterTreeOpen = slices.Collect(p.openDirs.All())
		p.filterTreeActive = true
	} else if p.fileOptions.Filter() == "" && p.filterTreeActive {
		p.openDirs.Clear()
		for _, dir := range p.filterTreeOpen {
			p.openDirs.Add(dir)
		}
		p.filterTreeOpen = nil
		p.filterTreeActive = false
	}
}
func (p *page) revealTreeFilter() {
	if p.fileOptions.Filter() == "" || p.fileOptions.Flat() || p.treeCollapsed {
		return
	}
	// Reveal only matching files' known parents; do not open unloaded folders
	// merely because they are kept visible for further browsing.
	for file := range p.fileMap {
		for dir := path.Dir(file); dir != "." && dir != ""; dir = path.Dir(dir) {
			if _, known := p.children[dir]; known {
				p.openDirs.Add(dir)
			}
		}
	}
}

func sidebarAllCollapsed(rows []sideRow, view sidebarRowsView) bool {
	found := false
	for _, r := range rows {
		if r.Header || r.Folder {
			found = true
			if !view.closed(r.Target) {
				return false
			}
		}
	}
	return found
}
func fileTreeHasFolders(p *page) bool {
	for _, root := range p.roots {
		if p.children[root] != nil {
			return true
		}
	}
	return false
}
func fileTreeAllCollapsed(p *page) bool {
	for _, root := range p.roots {
		if p.children[root] != nil && p.openDirs.Has(root) {
			return false
		}
	}
	return true
}
