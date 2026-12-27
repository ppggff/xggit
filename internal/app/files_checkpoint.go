package app

// Cross-feature coordination. Keep tree position, visibility and list choices with the
// original file target.

import (
	"slices"
	"xggit/internal/feature/files"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureFileInputs(p *page, v *pageInputs) {
	v.FileFilter = p.files.Input().Save().FileFilter
}

func installFileInputs(p *page, v *pageInputs) {
	p.files = p.files.WithInput(files.RestoreInput(files.SavedInput{FileFilter: v.FileFilter}))
}

func encodeFileInputs(v *pageInputs, out *workspacesnapshot.AppPageInputs) {
	out.FileFilter = v.FileFilter
}

func decodeFileInputs(v *workspacesnapshot.AppPageInputs, out *pageInputs) {
	out.FileFilter = v.FileFilter
}

func captureFileTreeReading(p *page, v *pageReading) {
	v.Files, v.FilesAnchor = p.fileTreeViewport()
}

func installFileTreeReading(p *page, v *pageReading) {
	p.files = p.files.MovedTo(v.Files, v.FilesAnchor)
}

func encodeFileTreeReading(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.Files = workspacecodec.EncodeListPosition(v.Files)
	out.FilesAnchor = v.FilesAnchor
}

func decodeFileTreeReading(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.Files = workspacecodec.DecodeListPosition(v.Files)
	out.FilesAnchor = v.FilesAnchor
}

func captureFilesVisibility(p *page, v *savedPage) {
	v.FilesHidden = p.files.Hidden()
}

func installFilesVisibility(p *page, v *savedPage) {
	p.files = p.files.WithHidden(v.FilesHidden)
}

func encodeFilesVisibility(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.FilesHidden = v.FilesHidden
}

func decodeFilesVisibility(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.FilesHidden = v.FilesHidden
}

func capturePageFiles(p *page, v *savedPage) {
	list := p.files.Save()
	list.OtherFilesMode = p.files.Left(1-p.mode, p.Comparison)
	v.setSavedFiles(list)
}

func installPageFiles(p *page, v *savedPage) {
	list := v.savedFiles()
	if list.OtherFilesMode != nil && list.OtherFilesMode.Mode == p.mode {
		list.OtherFilesMode = nil
	}
	p.files = p.files.Restored(list, p.Comparison)
}

func encodePageFiles(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.OpenDirs = slices.Clone(v.OpenDirs)
	out.FileFilter = v.FileFilter
	out.AppFilesLayout = v.AppFilesLayout
	out.AppFilesOrder = v.AppFilesOrder
	out.TreeCollapsed = v.TreeCollapsed
	out.OtherFilesMode = workspacecodec.CloneFilesModeReading(v.OtherFilesMode)
}

func decodePageFiles(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.OpenDirs = slices.Clone(v.OpenDirs)
	out.FileFilter = v.FileFilter
	out.AppFilesLayout = v.AppFilesLayout
	out.AppFilesOrder = v.AppFilesOrder
	out.TreeCollapsed = v.TreeCollapsed
	out.OtherFilesMode = workspacecodec.CloneFilesModeReading(v.OtherFilesMode)
}

// The original flat record interleaves the file options with the reading
// target. Keep its field order when converting the feature's portion.
func (v *savedPage) savedFiles() files.Saved {
	return files.Saved{OpenDirs: v.OpenDirs, FileFilter: v.FileFilter, AppFilesLayout: v.AppFilesLayout,
		AppFilesOrder: v.AppFilesOrder, TreeCollapsed: v.TreeCollapsed, OtherFilesMode: v.OtherFilesMode}
}

func (v *savedPage) setSavedFiles(list files.Saved) {
	v.OpenDirs, v.FileFilter, v.AppFilesLayout = list.OpenDirs, list.FileFilter, list.AppFilesLayout
	v.AppFilesOrder, v.TreeCollapsed, v.OtherFilesMode = list.AppFilesOrder, list.TreeCollapsed, list.OtherFilesMode
}
