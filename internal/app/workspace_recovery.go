package app

// Cross-feature coordination. The workspace owns pending input and panel handoff, and
// progress of the paired checkpoint.

import (
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/versions"
	"xggit/internal/feature/workspace"
	"xggit/internal/keyboardview"
)

// Consuming one record cannot discard a newer request from the component.
func (w *workspaceRuntime) awaitNavigator(session uint64) {
	w.navigatorSession = workspace.Await(true, session)
}
func (w *workspaceRuntime) takeNavigator(open bool, session uint64, busy bool) bool {
	if w == nil {
		return false
	}
	next, _, ready := w.navigatorSession.Take(open, session, busy)
	w.navigatorSession = next
	return ready
}
func (w *workspaceRuntime) awaitPicker(saved versions.Saved, epoch uint64) {
	w.versionFiles = workspace.Await(saved, epoch)
}
func (w *workspaceRuntime) takePicker(epoch uint64, opening bool, queued int) (versions.Saved, bool) {
	if w == nil {
		return versions.Saved{}, false
	}
	next, saved, ready := w.versionFiles.TakeForRepository(epoch, opening, queued)
	w.versionFiles = next
	return saved, ready
}
func (w *workspaceRuntime) replacedPicker(epoch uint64) bool {
	if w == nil {
		return false
	}
	next, replaced := w.versionFiles.Discard(epoch)
	w.versionFiles = next
	return replaced
}
func (w *workspaceRuntime) discardPendingPose(keys ...string) {
	w.input = w.input.Discard(keys...)
}
func (w *workspaceRuntime) installFocusRecord(inputs map[string]inputPosition, focus, token string) {
	w.input = workspace.RestoreInputs(inputs, focus)
	w.resumeToken = token
}
func (w *workspaceRuntime) acceptFocus(restored bool, current string) {
	w.input = w.input.Accepted(restored, current)
}
func (w *workspaceRuntime) replaceResumeToken(token string) string {
	previous := w.resumeToken
	w.resumeToken = token
	return previous
}
func (w *workspaceRuntime) confirmWorkspaceSave() { w.persisted = true }
func (w *workspaceRuntime) blockWorkspaceSave()   { w.blocked = true }

func (w *workspaceRuntime) restoreDefinitionFocus(key string) {
	w.input = w.input.WithRestoring(key)
}

// Capture the native poses from this frame. A pending selection survives
// until the corresponding input was actually installed.
func (w *workspaceRuntime) acceptInputReport(installed []string, poses []keyboardview.InputPose, current string, settled bool) {
	w.input = w.input.Reported(installed, poses, current, settled)
}

func (w *workspaceRuntime) renameInputKeys(renames []catalog.Rename) {
	w.input = workspace.Renamed(w.input, renames)
}
