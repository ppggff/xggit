package blame

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeBlameReading(v *Saved, out *workspacesnapshot.AppPageReading) {
	out.Blame = workspacecodec.EncodeListPosition(v.Blame)
}

func DecodeBlameReading(v *workspacesnapshot.AppPageReading, out *Saved) {
	out.Blame = workspacecodec.DecodeListPosition(v.Blame)
}

func EncodeBlameSelection(v *SavedSelection, out *workspacesnapshot.AppSavedPage) {
	out.BlameLine = v.BlameLine
	out.BlameRow = v.BlameRow
}

func DecodeBlameSelection(v *workspacesnapshot.AppSavedPage, out *SavedSelection) {
	out.BlameLine = v.BlameLine
	out.BlameRow = v.BlameRow
}
