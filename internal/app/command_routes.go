package app

// Cross-feature coordination. Attach typed preparations to the initiating command and its
// navigation context.

import (
	"fmt"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// A route binds the existing typed domain preparation, kernel constructor and
// publication implementation. Only registration can select a route; none is a
// catch-all executor. Preparations live only until their original kernel starts.
type commandRoute struct {
	arguments  reflect.Type // Concrete request type from the owning feature.
	id         string
	result     feature.ResultID
	prepare    func(*App, UICommandRequest, commandInput) (*preparedCommand, error)
	query      func(*App, UIStateSnapshot, commandInput) (any, *cmdkernel.Error)
	candidate  bool
	checkTypes bool
}
type commandInvocation struct {
	owner              *session
	action             string
	applicationControl bool
	dismissNavigator   bool
}
type preparedCommand struct {
	start      func(cmdexec.Result) (*cmdexec.Execution, error)
	apply      func(*App, *cmdexec.Execution) error
	invocation commandInvocation
}

func prepareTypedCommand[T any](a *App, intent *T, start func(*App, cmdexec.Result, *T) (*cmdexec.Execution, error), apply func(*App, *cmdexec.Execution) error, invocation commandInvocation) (*preparedCommand, error) {
	if intent == nil || start == nil || apply == nil {
		return nil, fmt.Errorf("missing concrete formal command preparation")
	}
	return &preparedCommand{start: func(result cmdexec.Result) (*cmdexec.Execution, error) { return start(a, result, intent) }, apply: apply, invocation: invocation}, nil
}

var formalCommandRoutes map[commandHandler]commandRoute

func lifecycleInvocation(v *readLifecycleIntent) commandInvocation {
	x := commandInvocation{owner: v.owner, applicationControl: v.catalogSource != nil || v.catalogWrite != nil || v.catalogActivation != nil || v.fixedFile != nil || v.message != nil}
	x.action = v.historyPlan.OpeningAction()
	if v.sideKey != "" {
		x.action = commandAction(v.route)
	}
	if v.message != nil {
		x.action = "open-message"
	}
	return x
}
