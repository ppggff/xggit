package app

// Cross-feature coordination. Attach typed preparations to the initiating command and its
// navigation context.

import (
	"fmt"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/pages"
)

// A route binds the existing typed domain preparation, kernel constructor and
// publication implementation. Only registration can select a route; none is a
// catch-all executor. A preparation can start and apply its own execution once.
type commandRoute struct {
	arguments     reflect.Type // Concrete request type from the owning feature.
	id            string
	result        feature.ResultID
	prepare       func(*App, UICommandRequest, commandInput) (*preparedCommand, error)
	argumentError string
	query         func(*App, UIStateSnapshot, commandInput, *commandCapture) (any, *cmdkernel.Error)
	candidate     bool
	checkTypes    bool
}
type commandInvocation struct {
	owner              *session
	action             string
	applicationControl bool
	dismissNavigator   bool
}

// A preparation belongs to one registered command. Its private callbacks
// must not run for another command or a different execution of the same one.
type preparedCommand struct {
	invocation commandInvocation
	*preparedAction
}

// Copies share the callbacks and the execution they are allowed to submit.
// Only the UI thread can start or submit an action.
type preparedAction struct {
	id      string
	begin   func(cmdexec.Result) (*cmdexec.Execution, error)
	run     func(*App, *cmdexec.Execution) error
	started *cmdexec.Execution
}

func (p *preparedCommand) readyFor(id string) bool {
	return p != nil && p.preparedAction != nil && p.id != "" && p.id == id && p.begin != nil && p.run != nil
}

func (p *preparedCommand) start(result cmdexec.Result) (*cmdexec.Execution, error) {
	if !p.readyFor(result.CommandID) {
		return nil, fmt.Errorf("命令缺少正式执行合同")
	}
	// Start may call back into the host. Reserve the action before doing so.
	begin := p.begin
	p.begin = nil
	e, err := begin(result)
	if err != nil {
		p.begin = begin
		return nil, err
	}
	p.started = e
	return e, nil
}

func (p *preparedCommand) apply(a *App, e *cmdexec.Execution) error {
	if p == nil || p.preparedAction == nil || e == nil || p.started != e || e.Kernel == nil || e.Observation || !e.Typed() || e.IdentityMismatch(e.Result.RequestID, p.id) {
		return fmt.Errorf("命令缺少正式执行合同")
	}
	run := p.run
	p.started, p.run = nil, nil
	return run(a, e)
}

func prepareTypedCommand[T any](id string, a *App, intent *T, start func(*App, cmdexec.Result, *T) (*cmdexec.Execution, error), apply func(*App, *cmdexec.Execution) error, invocation commandInvocation) (*preparedCommand, error) {
	if intent == nil || start == nil || apply == nil {
		return nil, fmt.Errorf("missing concrete formal command preparation")
	}
	action := &preparedAction{
		id:    id,
		begin: func(result cmdexec.Result) (*cmdexec.Execution, error) { return start(a, result, intent) },
		run:   apply,
	}
	return &preparedCommand{invocation: invocation, preparedAction: action}, nil
}

var formalCommandRoutes map[commandHandler]commandRoute

func lifecycleInvocation(v *readLifecycleIntent) commandInvocation {
	opening := pages.Opening{Catalog: v.catalogSource != nil || v.catalogWrite != nil || v.catalogActivation != nil, File: v.fixedFile != nil, Message: v.message != nil, Side: v.sideKey != ""}
	action, control := opening.Invocation(v.historyPlan.OpeningAction(), func() string { return commandAction(v.route) })
	return commandInvocation{owner: v.owner, action: action, applicationControl: control}
}
