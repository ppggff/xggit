package versions

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeVersionsWindow(v *Saved, out *workspacesnapshot.AppSavedPanels) {
	out.VersionFiles = encodeVersionFiles(*v)
}

func DecodeVersionsWindow(v *workspacesnapshot.AppSavedPanels, out *Saved) {
	*out = decodeVersionFiles(v.VersionFiles)
}

func encodeVersionFiles(v Saved) workspacesnapshot.AppSavedVersionFiles {
	var out workspacesnapshot.AppSavedVersionFiles
	out.Present = v.Present
	out.Open = v.Open
	out.Position = workspacecodec.EncodeListPosition(v.Position)
	out.Common = v.Common
	out.Worktree = v.Worktree
	out.Source = v.Source
	out.RevisionDraft = v.RevisionDraft
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Revision = v.Revision
	return out
}

func decodeVersionFiles(v workspacesnapshot.AppSavedVersionFiles) Saved {
	var out Saved
	out.Present = v.Present
	out.Open = v.Open
	out.Position = workspacecodec.DecodeListPosition(v.Position)
	out.Common = v.Common
	out.Worktree = v.Worktree
	out.Source = v.Source
	out.RevisionDraft = v.RevisionDraft
	out.Query = v.Query
	out.Kind = v.Kind
	out.Selected = v.Selected
	out.Revision = v.Revision
	return out
}
