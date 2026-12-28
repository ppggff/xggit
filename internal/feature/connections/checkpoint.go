package connections

import (
	"xggit/internal/workspacesnapshot"
)

func EncodeConnectionWindow(v *SavedWindow, out *workspacesnapshot.AppSavedPanels) {
	out.SSH = encodeSSHForm(v.SSH)
}

func DecodeConnectionWindow(v *workspacesnapshot.AppSavedPanels, out *SavedWindow) {
	out.SSH = decodeSSHForm(v.SSH)
}

func encodeSSHForm(v Form) workspacesnapshot.AppSshOpenState {
	var out workspacesnapshot.AppSshOpenState
	out.Open = v.Open
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Path = v.Path
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	return out
}

func decodeSSHForm(v workspacesnapshot.AppSshOpenState) Form {
	var out Form
	out.Open = v.Open
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Path = v.Path
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	return out
}
