package app

// Cross-feature coordination. The workspace owns pending input and panel handoff, and
// progress of the paired checkpoint.

import (
	"maps"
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
func (w *workspaceRuntime) takePicker(epoch uint64, busy bool) (versions.Saved, bool) {
	if w == nil {
		return versions.Saved{}, false
	}
	next, saved, ready := w.versionFiles.Take(true, epoch, busy)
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
	for _, key := range keys {
		// A pose already accepted from a new component remains authoritative.
		if _, pending := w.restoreInputs[key]; pending {
			delete(w.restoreInputs, key)
			delete(w.inputs, key)
			if w.focus == key {
				w.focus = ""
			}
		}
		if w.restoreFocus == key {
			w.restoreFocus = ""
		}
	}
}
func (w *workspaceRuntime) installFocusRecord(inputs map[string]inputPosition, focus, token string) {
	w.inputs = inputs
	if w.inputs == nil {
		w.inputs = map[string]inputPosition{}
	}
	w.restoreInputs = maps.Clone(w.inputs)
	w.focus, w.restoreFocus = focus, focus
	w.resumeToken = token
}
func (w *workspaceRuntime) acceptFocus(restored bool, current string) {
	if restored {
		w.restoreFocus = ""
	}
	if current != "" {
		w.focus = current
	}
}
func (w *workspaceRuntime) replaceResumeToken(token string) string {
	previous := w.resumeToken
	w.resumeToken = token
	return previous
}
func (w *workspaceRuntime) confirmWorkspaceSave() { w.persisted = true }
func (w *workspaceRuntime) blockWorkspaceSave()   { w.blocked = true }

func (w *workspaceRuntime) restoreDefinitionFocus(key string) { w.restoreFocus = key }

// Capture the native poses from this frame. A pending selection survives
// until the corresponding input was actually installed.
func (w *workspaceRuntime) acceptInputReport(installed []string, poses []keyboardview.InputPose, current string, settled bool) {
	for _, key := range installed {
		delete(w.restoreInputs, key)
	}
	if settled {
		w.restoreFocus = ""
	}
	for _, pose := range poses {
		w.inputs[pose.Key] = inputPosition{Anchor: pose.Anchor, Caret: pose.Caret, Focused: pose.Focused}
	}
	w.focus = current
}

func (w *workspaceRuntime) renameInputKeys(renames []catalog.Rename) {
	for _, rename := range renames {
		renameInputs(rename, w.inputs)
		renameInputs(rename, w.restoreInputs)
		w.focus, w.restoreFocus = rename.Apply(w.focus), rename.Apply(w.restoreFocus)
	}
}

func renameInputs(rename catalog.Rename, positions map[string]inputPosition) {
	for key, position := range positions {
		if next := rename.Apply(key); next != key {
			positions[next] = position
			delete(positions, key)
		}
	}
}
