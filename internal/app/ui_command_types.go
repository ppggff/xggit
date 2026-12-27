package app

// Cross-feature coordination. Keep request identity, task context, observation revision and
// command execution in the same window.

import (
	"encoding/json"
	"xggit/internal/feature/cli"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
)

const UICommandSchema = 1

type UICommandSpec = feature.CommandSpec
type UICommandRequest struct {
	Version   int                   `json:"version"`
	ID        string                `json:"id"`
	Arguments json.RawMessage       `json:"arguments,omitempty"`
	Expected  *cmdkernel.StateToken `json:"expected,omitempty"`
	Source    string                `json:"source,omitempty"`
	candidate *navCandidate
	sequence  *sequenceInvocation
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
func newCommandRequestID() string { return operation.Token() }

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
	a.commands.revision, token = a.commands.revision.Observe(run, observation)
	return token
}
