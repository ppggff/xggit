package app

// Cross-feature coordination. Keep request identity, task context, observation revision and
// command execution in the same window.

import (
	"encoding/json"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
)

const UICommandSchema = 1

type UICommandSpec = feature.CommandSpec

// Gestures and authenticated discussion requests may carry private context.
// Keep the common request small. The shell and every page build menus
// of these each frame.
// A captured observation is immutable and cannot be supplied through JSON.
type commandCapture struct {
	userIntent bool
	caller     *discussion.Caller
	candidate  *navCandidate
	report     reportTarget
}

type UICommandRequest struct {
	Version   int                   `json:"version"`
	ID        string                `json:"id"`
	Arguments json.RawMessage       `json:"arguments,omitempty"`
	Expected  *cmdkernel.StateToken `json:"expected,omitempty"`
	Source    string                `json:"source,omitempty"`
	capture   *commandCapture
	sequence  *sequenceInvocation
}

// A Source string is descriptive. Only an internal submission can ask
// for an identity, and the dispatcher creates one only upon execution.
func (r UICommandRequest) asUserIntent() UICommandRequest {
	capture := commandCapture{}
	if r.capture != nil {
		capture = *r.capture
	}
	capture.userIntent = true
	r.capture = &capture
	return r
}

func (r UICommandRequest) capturedReport() reportTarget {
	if r.sequence != nil && r.sequence.run != nil {
		return r.sequence.run.report
	}
	if r.capture != nil {
		return r.capture.report
	}
	return reportTarget{}
}

func (r UICommandRequest) withReport(report reportTarget) UICommandRequest {
	if report.bound {
		capture := &commandCapture{}
		if r.capture != nil {
			*capture = *r.capture
		}
		capture.report = report
		r.capture = capture
	}
	return r
}

type uiCommandRuntime struct {
	cmdexec.Executions
	run        string
	revision   cli.Revision
	active     *cmdexec.Execution
	activeTask *cmdexec.Task
}

func (a *App) invokeCommand(id, source string, args cmdexec.Payload) cmdexec.Result {
	return a.invokeRawCommand(id, source, cmdexec.EncodeArgs(args))
}
func (a *App) invokeRawCommand(id, source string, args json.RawMessage) cmdexec.Result {
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: source})
	if result.Error != nil {
		a.reportError(result.Error.Message)
	}
	return result
}

func (a *App) commandRun() string {
	if a.commands.run == "" {
		a.commands.run = operation.Token()
	}
	return a.commands.run
}

// Keep the revision with its command run. Only the masked observation,
// before display details are restored, advances it.
func (a *App) observeRevision(run string, observation *uiStateObservation) cmdkernel.StateToken {
	var token cmdkernel.StateToken
	a.commands.revision, token = a.commands.revision.Observe(run, observation, observation.State.Automation.ReportVersion)
	return token
}
