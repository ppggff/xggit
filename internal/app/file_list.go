package app

import (
	"iter"

	"xggit/internal/gitread"
)

// A short-lived view on the owner thread. Borrow the page's ordered tree
// without materializing another list for a frame or a single CLI page.
type fileList struct {
	page      *page
	selected  string
	changes   map[string]gitread.File
	showStats bool
}

func (p *page) fileList() fileList {
	list := fileList{page: p, selected: p.currentPath}
	if p.mode == 1 {
		if p.directory == nil {
			list.showStats = p.fileStatisticsError != ""
		} else if p.directory.comparison == p.comparison {
			list.changes = p.directory.changes
			list.showStats = p.directory.statisticsError != ""
		}
	}
	return list
}

// A file click moves the highlight immediately. Only successful publication
// changes currentPath, the installed body and the workspace checkpoint.
func (a *App) displayedFiles(s *session, p *page) fileList {
	list := p.fileList()
	if detailTargetPending(p) {
		list.selected = ""
	} else if p.fileJob.Busy {
		if request := a.fileRequestState(s, p); request != nil && request.Status == "accepted" {
			list.selected = request.Path
		} else if p.detail.next.path != "" {
			list.selected = p.detail.next.path
		}
	}
	return list
}

// Decorate a copy. Tree entries retain their own path, mode and object ID
// for file reads and navigation, even when the change was a rename.
func (list fileList) row(file gitread.File) gitread.File {
	if change, ok := list.changes[file.Path]; ok {
		file.Status, file.Stats = change.Status, change.Stats
	}
	return file
}

func (list fileList) count() int {
	if list.page.fileMap != nil {
		return len(list.page.fileMap)
	}
	return len(list.page.files)
}

// A change identifies the whole patch. A version tree identifies a source
// object. The preview and active diff side belong to displayedReading only.
func (list fileList) target(file gitread.File) displayedTarget {
	p := list.page
	if p.mode == 1 {
		rev, path := p.comparison.New, file.Path
		if p.directory == nil && p.singlePath != "" {
			rev, path = fileSource(p.repo, p.comparison, file, p.scope, p.side)
		}
		return displayedTarget{kind: "source", version: rev, path: path}
	}
	return displayedTarget{kind: "file", old: p.comparison.Old, new: p.comparison.New, listPath: file.Path}
}

// A filter can hide the selected path without changing the selection.
func (list fileList) selection() iter.Seq[gitread.File] {
	return func(yield func(gitread.File) bool) {
		if list.selected == "" {
			return
		}
		if file, ok := list.page.fileMap[list.selected]; ok {
			yield(file)
		} else if file, ok := loadedReadingFile(list.page, list.selected); ok {
			yield(file)
		}
	}
}
