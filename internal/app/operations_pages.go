package app

// Cross-feature coordination. Bind operation history to the active repository and its linked
// diagnostic records.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"
)

// operationsHost serves the history of what the user has done.
type operationsHost struct{ featureHost }

func (a *App) operationsHost() operations.Host { return operationsHost{featureHost{a}} }

func (h operationsHost) History() *operations.Engine { return &h.a.operations }
func (h operationsHost) Store() *operation.Store     { return h.a.operationStore() }
func (h operationsHost) Windowed() bool              { return h.a.win != nil || h.a.uiPost != nil }

func (h operationsHost) Repository() string {
	if s := h.a.current(); s != nil && s.repo != nil {
		return s.repo.Location()
	}
	return ""
}

func (h operationsHost) Diagnostics(operation, task string) (*feature.Step, error) {
	console := h.a.logsHost()
	opening, err := logs.OpenLinked(console, operation, task)
	if err != nil {
		return nil, err
	}
	return feature.NewStep(console, opening)
}

func (a *App) setOperationsWindow(open bool, session uint64) {
	a.operations.State = a.operations.State.WithOpen(open, session)
}

// A recorded command is inspected as a form, never executed or reconstructed
// from display text. Resolution freezes its exact retained argument values.
func (a *App) recordedCommandForm(operationID string) (string, []cmdexec.FormField, error) {
	r, ok := a.operations.Retained(a.operationsHost(), operationID)
	if !ok || r.Command == nil {
		return "", nil, fmt.Errorf("操作记录或原命令已不再保留")
	}
	d, ok := a.formDefinition(r.Command.ID)
	if !ok {
		return "", nil, fmt.Errorf("原命令定义已不可用")
	}
	return operations.Form(d, r.Command.Arguments)
}
