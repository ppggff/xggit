package app

// Cross-feature coordination. Keep tree position, visibility and list choices with the
// original file target.

import (
	"xggit/internal/feature/files"
)

func captureFileInputs(p *page, v *pageInputs) {
	v.savedFileInput = p.files.Input().Save()
}

func installFileInputs(p *page, v *pageInputs) {
	p.files = p.files.WithInput(files.RestoreInput(v.savedFileInput))
}

func captureFileTreeReading(p *page, v *pageReading) {
	v.Files, v.FilesAnchor = p.fileTreeViewport()
}

func installFileTreeReading(p *page, v *pageReading) {
	p.files = p.files.MovedTo(v.Files, v.FilesAnchor)
}

func captureFilesVisibility(p *page, v *savedPage) {
	v.FilesHidden = p.files.Hidden()
}

func installFilesVisibility(p *page, v *savedPage) {
	p.files = p.files.WithHidden(v.FilesHidden)
}

func capturePageFiles(p *page, v *savedPage) {
	writePageFilesFields(v, p.files.SaveForPage(p.Mode(), p.Comparison()))
}

func installPageFiles(p *page, v *savedPage) {
	p.files = p.files.RestoredForPage(readPageFilesFields(v), p.Mode(), p.Comparison())
}

func readPageFilesFields(v *savedPage) files.Saved {
	return files.Saved{
		OpenDirs: v.OpenDirs, FileFilter: v.FileFilter, AppFilesLayout: v.AppFilesLayout,
		AppFilesOrder: v.AppFilesOrder, TreeCollapsed: v.TreeCollapsed, OtherFilesMode: v.OtherFilesMode,
	}
}

func writePageFilesFields(v *savedPage, s files.Saved) {
	v.OpenDirs, v.FileFilter, v.AppFilesLayout = s.OpenDirs, s.FileFilter, s.AppFilesLayout
	v.AppFilesOrder, v.TreeCollapsed, v.OtherFilesMode = s.AppFilesOrder, s.TreeCollapsed, s.OtherFilesMode
}

func readFileTreeReadingFields(v *pageReading) files.TreePosition {
	return files.TreePosition{
		Files: v.Files, FilesAnchor: v.FilesAnchor,
	}
}

func writeFileTreeReadingFields(v *pageReading, s files.TreePosition) {
	v.Files, v.FilesAnchor = s.Files, s.FilesAnchor
}
