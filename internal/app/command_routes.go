package app

import (
	"fmt"
	"reflect"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
)

// A route binds the existing typed domain preparation, kernel constructor and
// publication implementation. Only registration can select a route; none is a
// catch-all executor. Preparations live only until their original kernel starts.
type commandRoute struct {
	arguments reflect.Type // Concrete domain request; nil denotes the existing shared request schema.
	results   []commandResultContract
	accepts   func(string) bool
	prepare   func(*App, UICommandRequest, uiCommandArgs) (*preparedCommand, error)
	query     func(*App, UIStateSnapshot, uiCommandArgs) (any, *cmdkernel.Error)
	candidate bool
}
type commandInvocation struct {
	owner              *session
	action             string
	applicationControl bool
	dismissNavigator   bool
}
type preparedCommand struct {
	start      func(UICommandResult) (*uiCommandExecution, error)
	apply      func(*App, *uiCommandExecution) error
	invocation commandInvocation
}

func prepareTypedCommand[T any](a *App, intent *T, start func(*App, UICommandResult, *T) (*uiCommandExecution, error), apply func(*App, *uiCommandExecution) error, invocation commandInvocation) (*preparedCommand, error) {
	if intent == nil || start == nil || apply == nil {
		return nil, fmt.Errorf("missing concrete formal command preparation")
	}
	return &preparedCommand{start: func(result UICommandResult) (*uiCommandExecution, error) { return start(a, result, intent) }, apply: apply, invocation: invocation}, nil
}
func typedCommandRoute[T any](accepts func(string) bool, results []commandResultContract, resolve func(*App, string, uiCommandArgs) (*T, error), start func(*App, UICommandResult, *T) (*uiCommandExecution, error), apply func(*App, *uiCommandExecution) error, describe func(*T, uiCommandArgs) commandInvocation) commandRoute {
	if len(results) == 0 || accepts == nil || resolve == nil || start == nil || apply == nil || describe == nil {
		return commandRoute{}
	}
	return commandRoute{accepts: accepts, results: results, prepare: func(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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
func argumentCommandRoute[T any](accepts func(string) bool, results []commandResultContract, resolve func(*App, uiCommandArgs) (*T, error), start func(*App, UICommandResult, *T) (*uiCommandExecution, error), apply func(*App, *uiCommandExecution) error, describe func(*T, uiCommandArgs) commandInvocation) commandRoute {
	if resolve == nil {
		return commandRoute{}
	}
	return typedCommandRoute(accepts, results, func(a *App, _ string, args uiCommandArgs) (*T, error) { return resolve(a, args) }, start, apply, describe)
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
func applicationInvocation[T any](*T, uiCommandArgs) commandInvocation {
	return commandInvocation{applicationControl: true}
}

var formalCommandRoutes map[commandHandler]commandRoute

func buildFormalCommandRoutes() map[commandHandler]commandRoute {
	return map[commandHandler]commandRoute{
		handleCollaboration: collaborationRoute(),
		handleQueryTodoList: {arguments: reflect.TypeFor[collaboration.Request](), results: []commandResultContract{resultObservation}, accepts: commandIDs("todo.list"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("todo.list", args.domainRaw)
		}},
		handleQueryTodoGet: {arguments: reflect.TypeFor[collaboration.Request](), results: []commandResultContract{resultObservation}, accepts: commandIDs("todo.get"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("todo.get", args.domainRaw)
		}},
		handleQueryThreadList: {arguments: reflect.TypeFor[collaboration.Request](), results: []commandResultContract{resultObservation}, accepts: commandIDs("thread.list"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("thread.list", args.domainRaw)
		}},
		handleQueryThreadGet: {arguments: reflect.TypeFor[collaboration.Request](), results: []commandResultContract{resultObservation}, accepts: commandIDs("thread.get"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			return a.queryCollaborationCommand("thread.get", args.domainRaw)
		}},
		handleSettingsDraft: settingsDraftRoute(),
		handleGraphSpacing:  argumentCommandRoute(commandIDs("history.graph.spacing"), []commandResultContract{resultAuxiliary}, (*App).resolveGraphSpacing, (*App).newAuxiliaryExecution, (*App).applyGraphSpacing, applicationInvocation[auxiliaryIntent]),
		handleInterfaceZoom: argumentCommandRoute(commandIDs("interface.zoom"), []commandResultContract{resultAuxiliary}, (*App).resolveInterfaceZoom, (*App).newAuxiliaryExecution, (*App).applyInterfaceZoom, applicationInvocation[auxiliaryIntent]),
		handleActivityPanel: activityPanelRoute(),
		handleRepositoryBrowse: requestCommandRoute(commandIDs("repo.browse"), []commandResultContract{resultAuxiliary},
			(*App).resolveRepositoryBrowse, (*App).newAuxiliaryExecution, (*App).applyAuxiliary,
			func(*auxiliaryIntent, repositoryBrowseRequest) commandInvocation { return commandInvocation{} }),
		handleAuxiliary: typedCommandRoute(auxiliaryCommand, []commandResultContract{resultAuxiliary, resultCatalog, resultTheme, resultDefinitions, resultUpdate, resultLog, resultReading, resultExternal}, (*App).resolveAuxiliary, (*App).newAuxiliaryExecution, (*App).applyAuxiliary, func(v *auxiliaryIntent, _ uiCommandArgs) commandInvocation {
			return commandInvocation{applicationControl: v.restart != nil || v.catalogClosure != nil || v.logConsole != nil || v.logRead != nil || v.aboutLink != nil}
		}),
		handleUndo: typedCommandRoute(commandIDs("history.undo", "history.redo"), []commandResultContract{resultUndo}, (*App).resolveUndoReplay, (*App).newUndoReplayExecution, (*App).applyUndoReplay, func(v *undoReplayIntent, _ uiCommandArgs) commandInvocation {
			return commandInvocation{owner: v.owner, applicationControl: true}
		}),
		handleProfile:                typedCommandRoute(sharedProfileCommand, []commandResultContract{resultCatalog}, (*App).resolveSharedProfile, (*App).newSharedProfileExecution, (*App).applySharedProfile, applicationInvocation[sharedProfileIntent]),
		handleExecutionConfiguration: typedCommandRoute(executionConfigurationCommand, []commandResultContract{resultExecution}, (*App).resolveExecutionConfiguration, (*App).newExecutionConfigurationExecution, (*App).applyExecutionConfiguration, applicationInvocation[executionConfigurationIntent]),
		handleReader: typedCommandRoute(readerCommand, []commandResultContract{resultReader}, (*App).resolveReader, (*App).newReaderExecution, (*App).applyReader, func(v *readerIntent, _ uiCommandArgs) commandInvocation {
			return commandInvocation{owner: v.owner, applicationControl: true}
		}),
		handleExport: typedCommandRoute(fileExportCommand, []commandResultContract{resultExternal}, (*App).resolveFileExport, (*App).newFileExportExecution, (*App).applyFileExport, func(v *fileExportIntent, _ uiCommandArgs) commandInvocation {
			return commandInvocation{owner: v.owner, dismissNavigator: true}
		}),
		handleThemeImport: argumentCommandRoute(commandIDs("theme.import"), []commandResultContract{resultTheme}, (*App).resolveThemeImport, (*App).newThemeImportExecution, (*App).applyThemeImport, func(*themeImportIntent, uiCommandArgs) commandInvocation {
			return commandInvocation{applicationControl: true, dismissNavigator: true}
		}),
		handleClipboard: {results: []commandResultContract{resultExternal}, accepts: clipboardCommand, prepare: prepareClipboardCommand},
		handleRepositoryPreferences: typedCommandRoute(repositoryPreferenceCommand, []commandResultContract{resultPreferences}, (*App).resolveRepositoryPreference, (*App).newRepositoryPreferenceExecution, (*App).applyRepositoryPreference, func(v *repositoryPreferenceIntent, args uiCommandArgs) commandInvocation {
			x := commandInvocation{owner: v.owner}
			if v.id == "favorite.set" {
				x.action = "favorite-remove"
				if args.Enabled != nil && *args.Enabled {
					x.action = "favorite-add"
				}
			}
			return x
		}),
		handleReadLifecycle: {results: []commandResultContract{resultReading, resultRepository, resultCatalog, resultSelection}, accepts: readLifecycleCommand, prepare: prepareLifecycleCommand, candidate: true},
		handleWorkspace:     candidateCommandRoute(typedCommandRoute(workspaceCommand, []commandResultContract{resultRepository}, (*App).resolveWorkspace, (*App).newWorkspaceExecution, (*App).applyWorkspace, func(v *workspaceIntent, _ uiCommandArgs) commandInvocation { return commandInvocation{owner: v.owner} })),
		handleCancel:        {results: []commandResultContract{resultCancel}, accepts: commandIDs("task.cancel", "page.cancel", "diagnostics.cancel", "updates.cancel"), prepare: prepareCancelCommand},
		handleTag:           argumentCommandRoute(commandIDs("tag.open"), []commandResultContract{resultRepository}, (*App).resolveTagIntent, (*App).newTagExecution, (*App).applyTagOpen, func(v *tagOpenIntent, _ uiCommandArgs) commandInvocation { return commandInvocation{owner: v.owner} }),
		handleFilesFilter: requestCommandRoute(commandIDs("files.filter"), []commandResultContract{resultReading},
			(*App).resolveFilesFilter, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesFilterRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFilesScope: requestCommandRoute(commandIDs("files.scope"), []commandResultContract{resultReading},
			(*App).resolveFilesScope, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesScopeRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFilesSort: requestCommandRoute(commandIDs("files.sort"), []commandResultContract{resultReading},
			(*App).resolveFilesSort, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesSortRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFilesLayout: requestCommandRoute(commandIDs("files.layout"), []commandResultContract{resultReading},
			(*App).resolveFilesLayout, (*App).newFilesViewExecution, (*App).applyFilesView,
			func(v *filesViewIntent, _ filesLayoutRequest) commandInvocation {
				return commandInvocation{owner: v.owner}
			}),
		handleFileSelection: argumentCommandRoute(commandIDs("file.select"), []commandResultContract{resultSelection}, (*App).resolveFileSelection, (*App).newFileSelectionExecution, (*App).applyFileSelection, func(v *fileSelectionIntent, _ uiCommandArgs) commandInvocation {
			return commandInvocation{owner: v.owner}
		}),
		handleHistorySelection: {results: []commandResultContract{resultSelection}, accepts: commandIDs("history.select"), prepare: prepareHistorySelectionCommand},
		handleLocation:         {results: []commandResultContract{resultSelection}, accepts: commandIDs("history.locate", "history.latest", "blame.open"), prepare: prepareLocationCommand, candidate: true},
		handleHistorySearch:    {results: []commandResultContract{resultSelection}, accepts: commandIDs("history.search"), prepare: prepareHistorySearchCommand},
		handleSidebar:          {results: []commandResultContract{resultRepository}, accepts: commandIDs("sidebar.navigate"), prepare: prepareSidebarCommand},
		handleTree:             {results: []commandResultContract{resultReading}, accepts: commandIDs("tree.expand", "tree.retry"), prepare: prepareTreeCommand},
		handleQueryUiState:     {results: []commandResultContract{resultObservation}, accepts: commandIDs("ui.state"), query: func(_ *App, before UIStateSnapshot, _ uiCommandArgs) (any, *cmdkernel.Error) { return before, nil }},
		handleQueryUiCommands: {results: []commandResultContract{resultObservation}, accepts: commandIDs("ui.commands"), query: func(a *App, _ UIStateSnapshot, _ uiCommandArgs) (any, *cmdkernel.Error) {
			return a.UICommands(), nil
		}},
		handleQueryAutomationStatus: {results: []commandResultContract{resultObservation}, accepts: commandIDs("automation.status"), query: func(a *App, _ UIStateSnapshot, _ uiCommandArgs) (any, *cmdkernel.Error) {
			return a.automationState(), nil
		}},
		handleQueryAutomationContext: {results: []commandResultContract{resultObservation}, accepts: commandIDs("automation.context"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			v := a.commandAutomationContext(args)
			if v.Error != nil {
				return nil, &cmdkernel.Error{Code: v.Error.Code, Message: v.Error.Message}
			}
			return v, nil
		}},
		handleQueryUiResult: {results: []commandResultContract{resultObservation}, accepts: commandIDs("ui.result"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			if v, ok := a.UICommandResult(args.RequestID); ok {
				return v, nil
			}
			return nil, &cmdkernel.Error{Code: "unknown_request", Message: "命令结果已不存在"}
		}},
		handleQueryOperationsReceipts: {results: []commandResultContract{resultObservation}, accepts: commandIDs("operations.receipts"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			if a.actions != nil {
				if v, ok := a.actions.ReceiptSnapshot(args.Target); ok {
					return UIOperationReceipts{OperationID: args.Target, Summary: v.Summary(), History: v}, nil
				}
			}
			return nil, &cmdkernel.Error{Code: "unknown_operation", Message: "操作记录已不再保留"}
		}},
		handleQueryCommandsSequenceResult: {results: []commandResultContract{resultObservation}, accepts: commandIDs("commands.sequence.result"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			if v, ok := a.sequenceResult(args.Target); ok {
				return v, nil
			}
			return nil, &cmdkernel.Error{Code: "unknown_request", Message: "组合运行摘要已不存在"}
		}},
		handleQueryCommandsDefinitionValidate: {results: []commandResultContract{resultObservation}, accepts: commandIDs("commands.definition.validate"), query: func(a *App, _ UIStateSnapshot, args uiCommandArgs) (any, *cmdkernel.Error) {
			if v, ok := a.definitionValidation(args.Target); ok {
				return v, nil
			}
			return nil, &cmdkernel.Error{Code: "unknown_definition", Message: "用户定义不存在"}
		}},
	}

}

func prepareClipboardCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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

func lifecycleInvocation(v *readLifecycleIntent, args uiCommandArgs) commandInvocation {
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
func prepareLifecycleCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
	v, err := a.resolveReadLifecycle(req.ID, args)
	if err != nil {
		return nil, err
	}
	return prepareTypedCommand(a, v, (*App).newReadLifecycleExecution, (*App).applyReadLifecycle, lifecycleInvocation(v, args))
}
func prepareCancelCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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
func prepareHistorySelectionCommand(a *App, _ UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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
	return prepareTypedCommand(a, v, (*App).newHistorySelectionExecution, func(a *App, e *uiCommandExecution) error { return a.applyHistorySelection(e, selectionOf(e)) }, x)
}
func prepareLocationCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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
			if !v.activate || main == nil || main.kind != "history" || main.repo.Location() != v.source.repo.Location() || main.historyJob.busy {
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
func prepareHistorySearchCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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
func prepareSidebarCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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
func prepareTreeCommand(a *App, req UICommandRequest, args uiCommandArgs) (*preparedCommand, error) {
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

type commandPreparationError struct{ code, message string }

func (e *commandPreparationError) Error() string { return e.message }

func collaborationRoute() commandRoute {
	return requestCommandRoute(collaborationWriteCommand, []commandResultContract{resultCollaboration}, (*App).resolveCollaboration, (*App).newCollaborationExecution, (*App).applyCollaboration, func(v *collaborationIntent, _ collaboration.Request) commandInvocation {
		return commandInvocation{owner: v.owner, applicationControl: true}
	})
}
