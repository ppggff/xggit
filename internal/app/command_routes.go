package app

import (
	"fmt"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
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
		handleSettingsDraft: settingsDraftRoute(),
		handleGraphSpacing:  argumentCommandRoute(commandIDs("history.graph.spacing"), []feature.ResultID{feature.ResultAuxiliary}, (*App).resolveGraphSpacing, (*App).newAuxiliaryExecution, (*App).applyGraphSpacing, applicationInvocation[auxiliaryIntent]),
		handleInterfaceZoom: argumentCommandRoute(commandIDs("interface.zoom"), []feature.ResultID{feature.ResultAuxiliary}, (*App).resolveInterfaceZoom, (*App).newAuxiliaryExecution, (*App).applyInterfaceZoom, applicationInvocation[auxiliaryIntent]),
		handleActivityPanel: activityPanelRoute(),
		handleRepositoryBrowse: requestCommandRoute(commandIDs("repo.browse"), []feature.ResultID{feature.ResultAuxiliary},
			(*App).resolveRepositoryBrowse, (*App).newAuxiliaryExecution, (*App).applyAuxiliary,
			func(*auxiliaryIntent, repositoryBrowseRequest) commandInvocation { return commandInvocation{} }),
		handleAuxiliary: typedCommandRoute(auxiliaryCommand, []feature.ResultID{feature.ResultAuxiliary, feature.ResultCatalog, feature.ResultTheme, feature.ResultDefinitions, feature.ResultUpdate, feature.ResultLog, feature.ResultReading, feature.ResultExternal}, (*App).resolveAuxiliary, (*App).newAuxiliaryExecution, (*App).applyAuxiliary, func(v *auxiliaryIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{applicationControl: v.restart != nil || v.catalogClosure != nil || v.logConsole != nil || v.logRead != nil}
		}),
		handleUndo: typedCommandRoute(commandIDs("history.undo", "history.redo"), []feature.ResultID{feature.ResultUndo}, (*App).resolveUndoReplay, (*App).newUndoReplayExecution, (*App).applyUndoReplay, func(v *undoReplayIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{owner: v.owner, applicationControl: true}
		}),
		handleProfile:                typedCommandRoute(sharedProfileCommand, []feature.ResultID{feature.ResultCatalog}, (*App).resolveSharedProfile, (*App).newSharedProfileExecution, (*App).applySharedProfile, applicationInvocation[sharedProfileIntent]),
		handleExecutionConfiguration: typedCommandRoute(executionConfigurationCommand, []feature.ResultID{feature.ResultExecution}, (*App).resolveExecutionConfiguration, (*App).newExecutionConfigurationExecution, (*App).applyExecutionConfiguration, applicationInvocation[executionConfigurationIntent]),
		handleReader: typedCommandRoute(readerCommand, []feature.ResultID{feature.ResultReader}, (*App).resolveReader, (*App).newReaderExecution, (*App).applyReader, func(v *readerIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{owner: v.owner, applicationControl: true}
		}),
		handleExport: typedCommandRoute(fileExportCommand, []feature.ResultID{feature.ResultExternal}, (*App).resolveFileExport, (*App).newFileExportExecution, (*App).applyFileExport, func(v *fileExportIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{owner: v.owner, dismissNavigator: true}
		}),
		handleThemeImport: argumentCommandRoute(commandIDs("theme.import"), []feature.ResultID{feature.ResultTheme}, (*App).resolveThemeImport, (*App).newThemeImportExecution, (*App).applyThemeImport, func(*themeImportIntent, cmdexec.Args) commandInvocation {
			return commandInvocation{applicationControl: true, dismissNavigator: true}
		}),
		handleClipboard: {results: []feature.ResultID{feature.ResultExternal}, accepts: clipboardCommand, prepare: prepareClipboardCommand},
		handleRepositoryPreferences: typedCommandRoute(repositoryPreferenceCommand, []feature.ResultID{feature.ResultPreferences}, (*App).resolveRepositoryPreference, (*App).newRepositoryPreferenceExecution, (*App).applyRepositoryPreference, func(v *repositoryPreferenceIntent, args cmdexec.Args) commandInvocation {
			x := commandInvocation{owner: v.owner}
			if v.id == "favorite.set" {
				x.action = "favorite-remove"
				if args.Enabled != nil && *args.Enabled {
					x.action = "favorite-add"
				}
			}
			return x
		}),
		handleReadLifecycle: {results: []feature.ResultID{feature.ResultReading, feature.ResultRepository, feature.ResultCatalog, feature.ResultSelection}, accepts: readLifecycleCommand, prepare: prepareLifecycleCommand, candidate: true},
		handleWorkspace:     candidateCommandRoute(typedCommandRoute(workspaceCommand, []feature.ResultID{feature.ResultRepository}, (*App).resolveWorkspace, (*App).newWorkspaceExecution, (*App).applyWorkspace, func(v *workspaceIntent, _ cmdexec.Args) commandInvocation { return commandInvocation{owner: v.owner} })),
		handleCancel:        {results: []feature.ResultID{feature.ResultCancel}, accepts: commandIDs("task.cancel", "page.cancel", "diagnostics.cancel", "updates.cancel"), prepare: prepareCancelCommand},
		handleTag:           argumentCommandRoute(commandIDs("tag.open"), []feature.ResultID{feature.ResultRepository}, (*App).resolveTagIntent, (*App).newTagExecution, (*App).applyTagOpen, func(v *tagOpenIntent, _ cmdexec.Args) commandInvocation { return commandInvocation{owner: v.owner} }),
		handleFilesFilter: requestCommandRoute(commandIDs("files.filter"), []feature.ResultID{feature.ResultReading},
			(*App).resolveFilesFilter, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesFilterRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFilesScope: requestCommandRoute(commandIDs("files.scope"), []feature.ResultID{feature.ResultReading},
			(*App).resolveFilesScope, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesScopeRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFilesSort: requestCommandRoute(commandIDs("files.sort"), []feature.ResultID{feature.ResultReading},
			(*App).resolveFilesSort, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesSortRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFilesLayout: requestCommandRoute(commandIDs("files.layout"), []feature.ResultID{feature.ResultReading},
			(*App).resolveFilesLayout, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesLayoutRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFileSelection: argumentCommandRoute(commandIDs("file.select"), []feature.ResultID{feature.ResultSelection}, (*App).resolveFileSelection, (*App).newFileSelectionExecution, (*App).applyFileSelection, func(v *fileSelectionIntent, _ cmdexec.Args) commandInvocation {
			return commandInvocation{owner: v.owner}
		}),
		handleHistorySelection: {results: []feature.ResultID{feature.ResultSelection}, accepts: commandIDs("history.select"), prepare: prepareHistorySelectionCommand},
		handleLocation:         {results: []feature.ResultID{feature.ResultSelection}, accepts: commandIDs("history.locate", "history.latest", "blame.open"), prepare: prepareLocationCommand, candidate: true},
		handleHistorySearch:    {results: []feature.ResultID{feature.ResultSelection}, accepts: commandIDs("history.search"), prepare: prepareHistorySearchCommand},
		handleSidebar:          {results: []feature.ResultID{feature.ResultRepository}, accepts: commandIDs("sidebar.navigate"), prepare: prepareSidebarCommand},
		handleTree:             {results: []feature.ResultID{feature.ResultReading}, accepts: commandIDs("tree.expand", "tree.retry"), prepare: prepareTreeCommand},
		handleQueryUiState:     {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("ui.state"), query: func(_ *App, before UIStateSnapshot, _ cmdexec.Args) (any, *cmdkernel.Error) { return before, nil }},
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
		handleQueryOperationsReceipts: {results: []feature.ResultID{feature.ResultObservation}, accepts: commandIDs("operations.receipts"), query: func(a *App, _ UIStateSnapshot, args cmdexec.Args) (any, *cmdkernel.Error) {
			if a.actions != nil {
				if v, ok := a.actions.ReceiptSnapshot(args.Target); ok {
					return UIOperationReceipts{OperationID: args.Target, Summary: v.Summary(), History: v}, nil
				}
			}
			return nil, &cmdkernel.Error{Code: "unknown_operation", Message: "操作记录已不再保留"}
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

func prepareClipboardCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	var v *clipboardIntent
	var err error
	if req.ID == "diagnostics.copy" {
		v, err = a.resolveDiagnosticClipboard(args)
	} else if req.ID == "clipboard.copy" {
		v, err = a.resolveClipboard(args)
	} else {
		return nil, fmt.Errorf("missing clipboard contract: %s", req.ID)
	}
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newClipboardExecution, (*App).applyClipboard, commandInvocation{owner: v.owner})
}

func lifecycleInvocation(v *readLifecycleIntent, args cmdexec.Args) commandInvocation {
	x := commandInvocation{owner: v.owner, applicationControl: v.catalogSource != nil || v.catalogWrite != nil || v.catalogActivation != nil || v.versionFilesLoad != nil || v.fixedFile != nil || v.id == "ui.focus" || v.message != nil || featureDismissCommand(v.id, args)}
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
	case "updates.cancel":
		v, err = a.resolveUpdateCancel(args)
	case "diagnostics.cancel":
		v, err = a.resolveDiagnosticCancel(args)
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
	return prepareTypedCommand(a, v, (*App).newTaskCancelExecution, (*App).applyTaskCancel, commandInvocation{owner: v.ref.owner, applicationControl: v.logScope != ""})
}
func prepareHistorySelectionCommand(a *App, _ UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	v, err := a.resolveHistorySelection(args)
	if err != nil {
		return nil, err
	}
	if !sameHistoryIDs(&v.page.selected, v.ids) || !v.ready && v.reuse == nil {
		if err := a.handoffCollaborationInput(v.owner, v.page); err != nil {
			return nil, err
		}
	}
	x := commandInvocation{owner: v.owner}
	if len(v.chosen) == 2 {
		x.action = "compare-commits"
	}
	return prepareTypedCommand(a, v, (*App).newHistorySelectionExecution, func(a *App, e *cmdexec.Execution) error { return a.applyHistorySelection(e, selectionOf(e)) }, x)
}
func prepareLocationCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	var v *historyLocationIntent
	var err error
	if req.ID == "blame.open" {
		v, err = a.resolveBlameOpen(args)
	} else if req.ID == "history.latest" || req.ID == "history.locate" {
		latest := req.ID == "history.latest"
		if latest {
			args.Target = "HEAD"
		}
		v, err = a.resolveHistoryLocation(args)
		if err == nil && (latest || req.Source == "automation") {
			main := v.owner.pages.At(0)
			if !v.activate || main == nil || main.kind != pagekind.History || main.repo.Location() != v.source.repo.Location() || main.primaryJob.Busy {
				return nil, fmt.Errorf("主历史尚未就绪")
			}
			// A dormant tab already owns its saved query. Let the location
			// read rebuild it once, without activating the old selection first.
			if saved := main.parkedReading(); saved != nil {
				if !main.inputsRestored || saved.Kind != main.kind || saved.Path != main.repo.Location() {
					return nil, fmt.Errorf("主历史尚未就绪")
				}
				v.dormant = saved
			}
			if !latest && args.Target == "HEAD" {
				v.oid = ""
			}
			v.refreshScope = true
			v.history = main
			v.historyGuard = a.historyOwnerGuard(v.owner, main)
			if latest {
				v.latest = true
				v.target, v.reference, v.oid = "latest", "", ""
			}
		}
	} else {
		return nil, fmt.Errorf("missing location contract: %s", req.ID)
	}
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newHistoryLocationExecution, (*App).applyHistoryLocation, commandInvocation{owner: v.owner})
}
func prepareHistorySearchCommand(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
	if err := validateHistoryTermEdit(args); err != nil {
		return nil, err
	}
	v, err := a.resolveSearchLocation(args)
	if err != nil {
		return nil, err
	}
	if v != nil {
		return prepareTypedCommand(a, v, (*App).newHistoryLocationExecution, (*App).applyHistoryLocation, commandInvocation{owner: v.owner})
	}
	if err := a.validateHistorySearchTarget(args); err != nil {
		return nil, err
	}
	return prepareLifecycleCommand(a, req, args)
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
	tag, err := a.resolveSidebarTag(args)
	if err != nil {
		return nil, err
	}
	if tag != nil {
		return prepareTypedCommand(a, tag, (*App).newTagExecution, (*App).applyTagOpen, commandInvocation{owner: tag.owner, action: "open-tag"})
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
	if req.ID == "tree.retry" || args.Tree == "files" {
		v, err := a.resolveDirectoryRead(req.ID, args)
		if err != nil {
			return nil, err
		}
		return prepareTypedCommand(a, v, (*App).newDirectoryExecution, (*App).applyDirectoryCommand, commandInvocation{owner: v.owner})
	}
	return nil, fmt.Errorf("missing tree target contract")
}

func collaborationRoute() commandRoute {
	return requestCommandRoute(collaborationWriteCommand, []feature.ResultID{feature.ResultCollaboration}, (*App).resolveCollaboration, (*App).newCollaborationExecution, (*App).applyCollaboration, func(v *collaborationIntent, _ collaboration.Request) commandInvocation {
		return commandInvocation{owner: v.owner, applicationControl: true}
	})
}
