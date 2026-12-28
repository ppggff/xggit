package app

// Cross-feature coordination. Restore the saved editor position and pending focus without
// replaying input.

import (
	"xggit/internal/feature/workspace"
)

func captureFocusedInputs(a *App, v *workspaceRecord) {
	v.Inputs, v.Focus, v.ResumeToken = a.resume.input.Positions(), a.resume.input.Focus(), a.resume.resumeToken
}

func installFocusedInputs(a *App, v *workspaceRecord) {
	a.resume.installFocusRecord(v.Inputs, v.Focus, v.ResumeToken)
}

func captureUnconsumedFocus(a *App, v *workspaceRecord) {
	if a.resume.input.Restoring() != "" {
		v.Focus = a.resume.input.Restoring()
	}
}

func readFocusedInputsFields(v *workspaceRecord) workspace.FocusRecord {
	return workspace.FocusRecord{
		Inputs: v.Inputs, Focus: v.Focus, ResumeToken: v.ResumeToken,
	}
}

func writeFocusedInputsFields(v *workspaceRecord, s workspace.FocusRecord) {
	v.Inputs, v.Focus, v.ResumeToken = s.Inputs, s.Focus, s.ResumeToken
}
