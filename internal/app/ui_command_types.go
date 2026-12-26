package app

import (
	"encoding/json"
	"xggit/internal/feature/cli"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
)

const UICommandSchema = 1

type UICommandSpec struct {
	Definition UICommandDefinitionInfo `json:"definition"`
	ID         string                  `json:"id"`
	Title      string                  `json:"title"`
	Parameters []feature.Parameter     `json:"parameters,omitempty"`
	Disabled   string                  `json:"disabledReason,omitempty"`
	Undoable   bool                    `json:"undoable"`
}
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
	admission   uint64 // Current run only; orders actual execution admission, never restored.
	sequences   sequenceRuntime
	definitions definitionRuntime
	library     commandLibraryPanel
	run         string
	revision    cli.Revision
	active      *cmdexec.Execution
	activeTask  *cmdexec.Task
	executions  map[string]*cmdexec.Execution
	order       []string
	panel       uiCommandPanel
}

func (a *App) invokeCommand(id, source string, args cmdexec.Args) cmdexec.Result {
	return a.invokeRawCommand(id, source, cmdexec.EncodeArgs(args))
}
func (a *App) invokeRawCommand(id, source string, args json.RawMessage) cmdexec.Result {
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: source})
	if result.Error != nil {
		a.error = result.Error.Message
	}
	return result
}
func commandSource(s string) string {
	switch s {
	case "button", "link", "menu", "shortcut", "palette", "console", "test", "composite":
		return s
	}
	return "internal"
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
