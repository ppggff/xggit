package app

// Cross-feature coordination. Restore the saved editor position and pending focus without
// replaying input.

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func encodeAppInputPosition(v inputPosition) workspacesnapshot.AppInputPosition {
	var out workspacesnapshot.AppInputPosition
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}

func decodeAppInputPosition(v workspacesnapshot.AppInputPosition) inputPosition {
	var out inputPosition
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}

func captureFocusedInputs(a *App, v *workspaceRecord) {
	v.Inputs, v.Focus, v.ResumeToken = a.resume.inputs, a.resume.focus, a.resume.resumeToken
}

func installFocusedInputs(a *App, v *workspaceRecord) {
	a.resume.installFocusRecord(v.Inputs, v.Focus, v.ResumeToken)
}

func encodeFocusedInputs(v *workspaceRecord, out *workspacesnapshot.State) {
	out.Inputs = workspacecodec.Map(v.Inputs, encodeAppInputPosition)
	out.Focus = v.Focus
	out.ResumeToken = v.ResumeToken
}

func decodeFocusedInputs(v *workspacesnapshot.State, out *workspaceRecord) {
	out.Inputs = workspacecodec.Map(v.Inputs, decodeAppInputPosition)
	out.Focus = v.Focus
	out.ResumeToken = v.ResumeToken
}

func captureUnconsumedFocus(a *App, v *workspaceRecord) {
	if a.resume.restoreFocus != "" {
		v.Focus = a.resume.restoreFocus
	}
}
