// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/versions"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureVersionsWindow(a *App, v *savedPanels) {
	v.VersionFiles = a.versions.Save(a.versionsHost())
}

func installVersionsWindow(a *App, v *savedPanels) {
	a.resume.awaitPicker(v.VersionFiles, a.versions.State.Epoch())
}

func encodeVersionsWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.VersionFiles = encodeAppSavedVersionFiles(v.VersionFiles)
}

func decodeVersionsWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.VersionFiles = decodeAppSavedVersionFiles(v.VersionFiles)
}

func encodeAppSavedVersionFiles(v versions.Saved) workspacesnapshot.AppSavedVersionFiles {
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

func decodeAppSavedVersionFiles(v workspacesnapshot.AppSavedVersionFiles) versions.Saved {
	var out versions.Saved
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

func capturePendingPickerCleanup(a *App, v *workspaceRecord) {
	a.discardReplacedPickerRestore()
}

func captureUnconsumedPicker(a *App, v *workspaceRecord) {
	if pending, ok := a.resume.versionFiles.Current(a.versions.State.Epoch()); ok {
		v.Panels.VersionFiles = pending
	}
}

func installPendingVersionFiles(a *App, _ *savedPanels) { a.restorePendingVersionFiles() }

// Only the picker needs a restored repository owner. All application drafts
// are installed before input admission; this delayed installation cannot replace
// a picker that has accepted an intervening interaction (its existing epoch).
func (a *App) restorePendingVersionFiles() {
	a.discardReplacedPickerRestore()
	if pending, ok := a.resume.takePicker(a.versions.State.Epoch(), a.openJob.Busy || len(a.openQueue) > 0); ok {
		a.restoreVersions(pending)
	}
}

func (a *App) discardReplacedPickerRestore() {
	if a.resume.replacedPicker(a.versions.State.Epoch()) {
		a.resume.discardPendingPose("version-files/revision", "version-files/query")
	}
}
