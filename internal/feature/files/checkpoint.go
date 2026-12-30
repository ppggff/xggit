package files

import (
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeFileInputs(v *SavedInput, out *workspacesnapshot.AppPageInputs) {
	out.FileFilter = v.FileFilter
}

func DecodeFileInputs(v *workspacesnapshot.AppPageInputs, out *SavedInput) {
	out.FileFilter = v.FileFilter
}

func EncodeFilesVisibility(v *bool, out *workspacesnapshot.AppSavedPage) {
	out.FilesHidden = *v
}

func DecodeFilesVisibility(v *workspacesnapshot.AppSavedPage, out *bool) {
	*out = v.FilesHidden
}

type TreePosition struct {
	Files       stdwidgets.ListPosition
	FilesAnchor string
}

func EncodePageFiles(v Saved, out *workspacesnapshot.AppSavedPage) {
	out.OpenDirs = slices.Clone(v.OpenDirs)
	out.FileFilter = v.FileFilter
	out.AppFilesLayout = v.AppFilesLayout
	out.AppFilesOrder = v.AppFilesOrder
	out.TreeCollapsed = v.TreeCollapsed
	out.OtherFilesMode = workspacecodec.CloneFilesModeReading(v.OtherFilesMode)
}

func DecodePageFiles(v *workspacesnapshot.AppSavedPage) (out Saved) {
	out.OpenDirs = slices.Clone(v.OpenDirs)
	out.FileFilter = v.FileFilter
	out.AppFilesLayout = v.AppFilesLayout
	out.AppFilesOrder = v.AppFilesOrder
	out.TreeCollapsed = v.TreeCollapsed
	out.OtherFilesMode = workspacecodec.CloneFilesModeReading(v.OtherFilesMode)
	return out
}

func EncodeFileTreeReading(v TreePosition, out *workspacesnapshot.AppPageReading) {
	out.Files = workspacecodec.EncodeListPosition(v.Files)
	out.FilesAnchor = v.FilesAnchor
}

func DecodeFileTreeReading(v *workspacesnapshot.AppPageReading) (out TreePosition) {
	out.Files = workspacecodec.DecodeListPosition(v.Files)
	out.FilesAnchor = v.FilesAnchor
	return out
}

// SaveForPage attaches only the other list for this comparison.
func (s State) SaveForPage(mode int, c gitread.Comparison) Saved {
	list := s.Save()
	list.OtherFilesMode = s.Left(1-mode, c)
	return list
}

func (s State) RestoredForPage(list Saved, mode int, c gitread.Comparison) State {
	s.options = list.options()
	return s.RebindTree(list.Visit(), mode, c)
}

// RebindTree attaches folders to the verified comparison. Replacing the
// provisional tree retires its open-row tokens, even if its paths look
// identical. The page may have accepted new options in the meantime.
func (s State) RebindTree(place Visit, mode int, c gitread.Comparison) State {
	if place.other != nil && place.other.Mode == mode {
		place.other = nil
	}
	return s.restoreTree(place, c)
}

func (v TreePosition) WithoutFile() TreePosition {
	v.Files, v.FilesAnchor = stdwidgets.ListPosition{}, ""
	return v
}
