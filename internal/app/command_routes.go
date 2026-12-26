package app

import (
	"fmt"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

// A route binds the existing typed domain preparation, kernel constructor and
// publication implementation. Only registration can select a route; none is a
// catch-all executor. Preparations live only until their original kernel starts.
type commandRoute struct {
	arguments reflect.Type // Concrete domain request; nil denotes the existing shared request schema.
	results   []feature.ResultID
	accepts   func(string) bool
	prepare   func(*App, UICommandRequest, cmdexec.Args) (*preparedCommand, error)
	query     func(*App, UIStateSnapshot, cmdexec.Args) (any, *cmdkernel.Error)
	candidate bool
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
func typedCommandRoute[T any](accepts func(string) bool, results []feature.ResultID, resolve func(*App, string, cmdexec.Args) (*T, error), start func(*App, cmdexec.Result, *T) (*cmdexec.Execution, error), apply func(*App, *cmdexec.Execution) error, describe func(*T, cmdexec.Args) commandInvocation) commandRoute {
	if len(results) == 0 || accepts == nil || resolve == nil || start == nil || apply == nil || describe == nil {
		return commandRoute{}
	}
	return commandRoute{accepts: accepts, results: results, prepare: func(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
		intent, err := resolve(a, req.ID, args)
		if err != nil {
			return nil, err
		}
		if intent == nil {
			return nil, fmt.Errorf("missing formal target: %s", req.ID)
		}
		return prepareTypedCommand(a, intent, start, apply, describe(intent, args))
	}}
}
func argumentCommandRoute[T any](accepts func(string) bool, results []feature.ResultID, resolve func(*App, cmdexec.Args) (*T, error), start func(*App, cmdexec.Result, *T) (*cmdexec.Execution, error), apply func(*App, *cmdexec.Execution) error, describe func(*T, cmdexec.Args) commandInvocation) commandRoute {
	if resolve == nil {
		return commandRoute{}
	}
	return typedCommandRoute(accepts, results, func(a *App, _ string, args cmdexec.Args) (*T, error) { return resolve(a, args) }, start, apply, describe)
}
func commandIDs(ids ...string) func(string) bool {
	return func(id string) bool {
		for _, candidate := range ids {
			if candidate == id {
				return true
			}
		}
		return false
	}
}
func candidateCommandRoute(route commandRoute) commandRoute { route.candidate = true; return route }
func applicationInvocation[T any](*T, cmdexec.Args) commandInvocation {
	return commandInvocation{applicationControl: true}
}

var formalCommandRoutes map[commandHandler]commandRoute

func buildFormalCommandRoutes() map[commandHandler]commandRoute {
	return map[commandHandler]commandRoute{
		handleCollaboration: collaborationRoute(),
		handleQueryTodoList: {arguments: reflect.TypeFor[collaboration.Request](), results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("todo.list"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("todo.list", args.DomainRaw)
		}},
		handleQueryTodoGet: {arguments: reflect.TypeFor[collaboration.Request](), results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("todo.get"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("todo.get", args.DomainRaw)
		}},
		handleQueryThreadList: {arguments: reflect.TypeFor[collaboration.Request](), results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("thread.list"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("thread.list", args.DomainRaw)
		}},
		handleQueryThreadGet: {arguments: reflect.TypeFor[collaboration.Request](), results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("thread.get"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("thread.get", args.DomainRaw)
		}},

		handleAuxiliary: typedCommandRoute(auxiliaryCommand, []feature.ResultID{feature.ResultAuxiliary, feature.ResultCatalog, feature.ResultTheme, feature.ResultDefinitions, feature.ResultUpdate, feature.ResultLog, feature.ResultReading, feature.ResultExternal}, (*App).resolveAuxiliary, (*App).newAuxiliaryExecution, (*App).applyAuxiliary, func(v *auxiliaryIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{applicationControl: v.catalogClosure != nil || v.step != nil}
		}),
		handleUndo: typedCommandRoute(commandIDs("history.undo", "history.redo"), []feature.ResultID{feature.ResultUndo}, (*App).resolveUndoReplay, (*App).newUndoReplayExecution, (*App).applyUndoReplay, func(v *undoReplayIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{owner: v.owner, applicationControl: true}
		}),
		handleExecutionConfiguration: {accepts: commandIDs("settings.apply"), results: []feature.ResultID{feature.ResultExecution}, prepare: prepareSettingsApply},
		handleClipboard:              {results: []feature.ResultID{feature.ResultExternal}, accepts: commandIDs("clipboard.copy"), prepare: prepareClipboardCommand},
		handleReadLifecycle:          {results: []feature.ResultID{feature.ResultReading, feature.ResultRepository, feature.ResultCatalog, feature.ResultSelection}, accepts: readLifecycleCommand, prepare: prepareLifecycleCommand, candidate: true},

		handleWorkspace: candidateCommandRoute(typedCommandRoute(workspaceCommand, []feature.ResultID{feature.ResultRepository}, (*App).resolveWorkspace, (*App).newWorkspaceExecution, (*App).applyWorkspace, func(v *workspaceIntent, _ cmdexec.Args) commandInvocation { return commandInvocation{owner: v.owner} })),
		handleCancel:    {results: []feature.ResultID{feature.ResultCancel}, accepts: commandIDs("task.cancel", "page.cancel"), prepare: prepareCancelCommand},

		handleSidebar:      {results: []feature.ResultID{feature.ResultRepository}, accepts: commandIDs("sidebar.navigate"), prepare: prepareSidebarCommand},
		handleTree:         {results: []feature.ResultID{feature.ResultReading}, accepts: commandIDs("tree.expand"), prepare: prepareTreeCommand},
		handleQueryUiState: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("ui.state"), query: func(_ *App, before UIStateSnapshot, _ cmdexec.Args) (any, *cmdkernel.Error) { return before, nil }},
		handleQueryUiCommands: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("ui.commands"), query: func(a *App, _ UIStateSnapshot, _ cmdexec.Args) (any, *cmdkernel.Error) {
			return a.UICommands(), nil
		}},
		handleQueryAutomationStatus: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("automation.status"), query: func(a *App, _ UIStateSnapshot, _ cmdexec.Args) (any, *cmdkernel.Error) {
			return a.automationState(), nil
		}},
		handleQueryAutomationContext: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("automation.context"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			v := a.commandAutomationContext(args)
			if v.Error != nil {
				return nil, &cmdkernel.Error{Code: v.Error.Code, Message: v.Error.Message}
			}
			return v, nil
		}},
		handleQueryUiResult: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("ui.result"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			if v, ok := a.UICommandResult(args.RequestID); ok {
				return v, nil
			}
			return nil, &cmdkernel.Error{Code: "unknown_request", Message: "命令结果已不存在"}
		}},
		handleQueryCommandsSequenceResult: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("commands.sequence.result"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			if v, ok := a.sequenceResult(args.Target); ok {
				return v, nil
			}
			return nil, &cmdkernel.Error{Code: "unknown_request", Message: "组合运行摘要已不存在"}
		}},
		handleQueryCommandsDefinitionValidate: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("commands.definition.validate"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			if v, ok := a.definitionValidation(args.Target); ok {
				return v, nil
			}
			return nil, &cmdkernel.Error{Code: "unknown_definition", Message: "用户定义不存在"}
		}},
	}

}

func prepareSettingsApply(a *App, _ UICommandRequest, _ cmdexec.Args) (*preparedCommand, error) {
	h := a.connectionsHost()
	intent, err := a.resolveSettingsApply(h)
	if err != nil {
		return nil, err
	}
	return prepareFeatureIntent(h, intent, commandInvocation{applicationControl: true}), nil
}

func prepareClipboardCommand(a *App, _ UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	v, err := a.resolveClipboard(args)
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newClipboardExecution, (*App).applyClipboard, commandInvocation{owner: v.owner})
}

func lifecycleInvocation(v *readLifecycleIntent, args cmdexec.Args) commandInvocation {
	x := commandInvocation{owner: v.owner, applicationControl: v.catalogSource != nil || v.catalogWrite != nil || v.catalogActivation != nil || v.fixedFile != nil || v.message != nil || featureDismissCommand(v.id, args)}
	if v.route == "identity.search" && v.args.Mode != "current" {
		x.action = "new-revision-tab"
	}
	if v.sideKey != "" {
		x.action = commandAction(v.route)
	}
	if v.message != nil {
		x.action = "open-message"
	}
	return x
}
func prepareLifecycleCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	v, err := a.resolveReadLifecycle(req.ID, args)
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newReadLifecycleExecution, (*App).applyReadLifecycle, lifecycleInvocation(v, args))
}

func prepareCancelCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	var v *taskCancelIntent
	var err error
	switch req.ID {
	case "page.cancel":
		v, err = a.resolvePageCancel(args)
	case "task.cancel":
		v, err = a.resolveTaskCancel(args)
	default:
		return nil, fmt.Errorf("missing cancellation contract: %s", req.ID)
	}
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newTaskCancelExecution, (*App).applyTaskCancel, commandInvocation{owner: v.ref.owner})
}
func prepareSidebarCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	if err := a.validateSidebarNavigation(args); err != nil {
		return nil, err
	}
	locate, err := a.resolveSidebarLocation(args)
	if err != nil {
		return nil, err
	}
	if locate != nil {
		return prepareTypedCommand(a, locate, (*App).newHistoryLocationExecution, (*App).applyHistoryLocation, commandInvocation{owner: locate.owner, action: "locate"})
	}
	from, opening, owner, err := a.resolveSidebarTag(args)
	if err != nil {
		return nil, err
	}
	if opening != nil {
		return prepareFeatureIntent(from, opening, commandInvocation{owner: owner, action: "open-tag"}), nil
	}
	lifecycle, err := a.resolveSidebarPageCreation(args)
	if err != nil {
		return nil, err
	}
	if lifecycle != nil {
		return prepareTypedCommand(a, lifecycle, (*App).newReadLifecycleExecution, (*App).applyReadLifecycle, lifecycleInvocation(lifecycle, args))
	}
	v, err := a.resolveSidebarInteraction(req.ID, args)
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newSidebarInteractionExecution, (*App).applySidebarInteraction, commandInvocation{owner: v.owner, applicationControl: true})
}
func prepareTreeCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	if args.Tree == "sidebar" {
		v, err := a.resolveSidebarInteraction(req.ID, args)
		if err != nil {
			return nil, err
		}
		return prepareTypedCommand(a, v, (*App).newSidebarInteractionExecution, (*App).applySidebarInteraction, commandInvocation{owner: v.owner, applicationControl: true})
	}
	if args.Tree == "files" {
		owner, h, intent, err := a.resolveFileFolders(args)
		if err != nil {
			return nil, err
		}
		return prepareFeatureIntent(h, intent, commandInvocation{owner: owner}), nil
	}
	return nil, fmt.Errorf("missing tree target contract")
}

func collaborationRoute() commandRoute {
	return requestCommandRoute(collaborationWriteCommand, []feature.ResultID{feature.ResultCollaboration}, (*App).resolveCollaboration, (*App).newCollaborationExecution, (*App).applyCollaboration, func(v *collaborationIntent, _ collaboration.Request) commandInvocation {
		return commandInvocation{owner: v.owner, applicationControl: true}
	})
}
