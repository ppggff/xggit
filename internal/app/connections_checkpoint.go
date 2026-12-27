package app

// Cross-feature coordination. Convert saved Git and SSH window values without running a
// connection check.

import (
	"xggit/internal/feature/connections"
	"xggit/internal/workspacesnapshot"
)

func captureConnectionWindow(a *App, v *savedPanels) {
	v.SavedWindow = a.connections.State.Save()
}

func installConnectionWindow(a *App, v *savedPanels) {
	a.connections.Restore(v.SavedWindow)
}

func encodeConnectionWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.SSH = encodeAppSshOpenState(v.SSH)
}

func decodeConnectionWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.SSH = decodeAppSshOpenState(v.SSH)
}

func encodeAppSshOpenState(v connections.Form) workspacesnapshot.AppSshOpenState {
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

func decodeAppSshOpenState(v workspacesnapshot.AppSshOpenState) connections.Form {
	var out connections.Form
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
