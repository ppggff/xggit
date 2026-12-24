package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
)

// Each declaration selects a concrete formal preparation branch or query.
// Zero never supplies a default execution path.
type commandHandler string

// Admission describes which owner supplies availability. Resolvers always
// validate their prepared target; foreground checks must not reject a valid
// explicit background owner merely because the current page is unavailable.
type commandAdmission string

const (
	admitForeground    commandAdmission = "foreground"
	admitResolved      commandAdmission = "resolved-target"
	admitExplicitOwner commandAdmission = "explicit-or-foreground"
)

func (p commandAdmission) valid() bool {
	return p == admitForeground || p == admitResolved || p == admitExplicitOwner
}
func (p commandAdmission) foreground(explicitOwner bool) bool {
	return p == admitForeground || p == admitExplicitOwner && !explicitOwner
}

type commandUndo string

const (
	undoNone      commandUndo = "none"
	undoFavorite  commandUndo = "favorite"
	undoFilter    commandUndo = "filter"
	undoCondition commandUndo = "condition"
	undoScope     commandUndo = "scope"
	undoClosePage commandUndo = "close-page"
)

func (p commandUndo) valid() bool {
	return p == undoNone || p == undoFavorite || p == undoFilter || p == undoCondition || p == undoScope || p == undoClosePage
}
func (p commandUndo) info() UICommandUndoPolicy {
	switch p {
	case undoNone:
		return UICommandUndoPolicy{Mode: "none"}
	case undoFavorite:
		return UICommandUndoPolicy{"state", []string{"favorite"}, "收藏成员实际变化后；移动顺序不产生此撤销项"}
	case undoFilter:
		return UICommandUndoPolicy{"state", []string{"filter"}, "当前历史条件实际变化且主历史读取成功后；新建结果页不产生此撤销项"}
	case undoCondition:
		return UICommandUndoPolicy{"state", []string{"filter", "scope"}, "仅移除引用条件时撤销引用范围；其它条件变化撤销筛选，均等待主历史读取成功"}
	case undoScope:
		return UICommandUndoPolicy{"state", []string{"filter", "scope"}, "引用范围实际变化且主历史读取成功后；同时应用了被取代的筛选时撤销筛选"}
	case undoClosePage:
		return UICommandUndoPolicy{"state", []string{"close-page"}, "可恢复的非主历史页面实际关闭后"}
	}
	return UICommandUndoPolicy{}
}

const (
	handleQueryTodoList                   commandHandler = "query:todo.list"
	handleQueryTodoGet                    commandHandler = "query:todo.get"
	handleQueryThreadList                 commandHandler = "query:thread.list"
	handleQueryThreadGet                  commandHandler = "query:thread.get"
	handleCollaboration                   commandHandler = "collaboration"
	handleMissing                         commandHandler = ""
	handleAuxiliary                       commandHandler = "auxiliary"
	handleSettingsDraft                   commandHandler = "settings-draft"
	handleGraphSpacing                    commandHandler = "graph-spacing"
	handleInterfaceZoom                   commandHandler = "interface-zoom"
	handleActivityPanel                   commandHandler = "activity-panel"
	handleRepositoryBrowse                commandHandler = "repository-browse"
	handleCancel                          commandHandler = "cancel"
	handleClipboard                       commandHandler = "clipboard"
	handleExecutionConfiguration          commandHandler = "execution-configuration"
	handleExport                          commandHandler = "export"
	handleFileSelection                   commandHandler = "file-selection"
	handleFilesFilter                     commandHandler = "files-filter"
	handleFilesScope                      commandHandler = "files-scope"
	handleFilesSort                       commandHandler = "files-sort"
	handleFilesLayout                     commandHandler = "files-layout"
	handleHistorySearch                   commandHandler = "history-search"
	handleHistorySelection                commandHandler = "history-selection"
	handleLocation                        commandHandler = "location"
	handleProfile                         commandHandler = "profile"
	handleReadLifecycle                   commandHandler = "read-lifecycle"
	handleReader                          commandHandler = "reader"
	handleRepositoryPreferences           commandHandler = "repository-preferences"
	handleSidebar                         commandHandler = "sidebar"
	handleTag                             commandHandler = "tag"
	handleThemeImport                     commandHandler = "theme-import"
	handleTree                            commandHandler = "tree"
	handleUndo                            commandHandler = "undo"
	handleWorkspace                       commandHandler = "workspace"
	handleQueryAutomationContext          commandHandler = "query:automation.context"
	handleQueryAutomationStatus           commandHandler = "query:automation.status"
	handleQueryCommandsDefinitionValidate commandHandler = "query:commands.definition.validate"
	handleQueryCommandsSequenceResult     commandHandler = "query:commands.sequence.result"
	handleQueryOperationsReceipts         commandHandler = "query:operations.receipts"
	handleQueryUiCommands                 commandHandler = "query:ui.commands"
	handleQueryUiResult                   commandHandler = "query:ui.result"
	handleQueryUiState                    commandHandler = "query:ui.state"
)

func (h commandHandler) valid() bool {
	route, ok := formalCommandRoutes[h]
	return ok && len(route.results) > 0 && route.accepts != nil && (route.prepare != nil) != (route.query != nil)
}
func (h commandHandler) query() bool {
	return formalCommandRoutes[h].query != nil
}

type commandRegistry struct {
	definitions []commandDefinition
	byID        map[string]int
}

var builtinCommandRegistry commandRegistry

// Explicit bootstrap avoids self-referential global initializer dependencies:
// query implementations observe this completed registry only after init.
func init() {
	formalCommandRoutes = buildFormalCommandRoutes()
	commandAvailabilityProfiles = buildCommandAvailabilityProfiles()
	builtinCommandRegistry = mustRegisterCommands(buildCommandDefinitions())
}

func mustRegisterCommands(definitions []commandDefinition) commandRegistry {
	registry, err := registerCommands(definitions)
	if err != nil {
		panic(err)
	}
	return registry
}
func registerCommands(definitions []commandDefinition) (commandRegistry, error) {
	if len(definitions) == 0 {
		return commandRegistry{}, fmt.Errorf("empty command registry")
	}
	r := commandRegistry{byID: make(map[string]int, len(definitions))}
	for _, d := range definitions {
		if !stableBuiltinCommandID(d.ID) || strings.TrimSpace(d.Title) == "" {
			return commandRegistry{}, fmt.Errorf("invalid command identity/title: %q", d.ID)
		}
		if _, exists := r.byID[d.ID]; exists {
			return commandRegistry{}, fmt.Errorf("duplicate command: %s", d.ID)
		}
		if !d.handler.valid() {
			return commandRegistry{}, fmt.Errorf("missing formal command handler: %s", d.ID)
		}
		if !d.admission.valid() || !d.undo.valid() {
			return commandRegistry{}, fmt.Errorf("missing target/undo contract: %s", d.ID)
		}
		if d.handler.query() && d.undo != undoNone {
			return commandRegistry{}, fmt.Errorf("query cannot declare business undo: %s", d.ID)
		}
		if !d.handler.query() && d.action == "" {
			return commandRegistry{}, fmt.Errorf("missing command operation: %s", d.ID)
		}
		if d.page && !d.repository {
			return commandRegistry{}, fmt.Errorf("page command requires repository: %s", d.ID)
		}
		if d.handler.query() && d.async {
			return commandRegistry{}, fmt.Errorf("query cannot own async business work: %s", d.ID)
		}
		argumentType := formalCommandRoutes[d.handler].arguments
		if argumentType == nil {
			argumentType = reflect.TypeFor[cmdexec.Args]()
		}
		if err := validateRegisteredParameters(d.Parameters, argumentType, 0); err != nil {
			return commandRegistry{}, fmt.Errorf("%s: %w", d.ID, err)
		}
		if err := d.contract.validate(d.handler.query()); err != nil {
			return commandRegistry{}, fmt.Errorf("%s: %w", d.ID, err)
		}
		if !formalCommandRoutes[d.handler].accepts(d.ID) {
			return commandRegistry{}, fmt.Errorf("formal handler does not implement ID: %s", d.ID)
		}
		if !slices.Contains(formalCommandRoutes[d.handler].results, d.contract.result) {
			return commandRegistry{}, fmt.Errorf("result contract does not belong to formal handler: %s", d.ID)
		}
		if d.async && !d.contract.allowsAsync() {
			return commandRegistry{}, fmt.Errorf("async command lacks task capability: %s", d.ID)
		}
		d.formalRoute = formalCommandRoutes[d.handler]
		d = cloneCommandDefinition(d)
		d.Undoable = commandDefinitionInfo(d).Undo.Mode == "state"
		r.byID[d.ID] = len(r.definitions)
		r.definitions = append(r.definitions, d)
	}
	return r, nil
}
func stableBuiltinCommandID(id string) bool {
	if id == "" {
		return false
	}
	for _, part := range strings.Split(id, ".") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	return true
}
func validateRegisteredParameters(params []UIParameter, model reflect.Type, depth int) error {
	if depth > 8 {
		return fmt.Errorf("parameter schema nesting limit")
	}
	fields := map[string]reflect.Type{}
	for _, f := range reflect.VisibleFields(model) {
		if f.IsExported() {
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name != "" && name != "-" {
				fields[name] = f.Type
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range params {
		if p.Name == "" || strings.TrimSpace(p.Title) == "" || seen[p.Name] {
			return fmt.Errorf("missing or duplicate parameter: %s", p.Name)
		}
		seen[p.Name] = true
		t, found := fields[p.Name]
		if !found {
			return fmt.Errorf("parameter has no decoder: %s", p.Name)
		}
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		enums := map[string]bool{}
		for _, value := range p.Enum {
			if value == "" || enums[value] {
				return fmt.Errorf("invalid parameter enum: %s", p.Name)
			}
			enums[value] = true
		}
		switch p.Type {
		case "string":
			if t.Kind() != reflect.String || len(p.Fields) != 0 {
				return fmt.Errorf("invalid string parameter: %s", p.Name)
			}
		case "integer":
			if (t.Kind() != reflect.Uint64 && t.Kind() != reflect.Int) || len(p.Enum) != 0 || len(p.Fields) != 0 {
				return fmt.Errorf("invalid integer parameter: %s", p.Name)
			}
		case "boolean":
			if t.Kind() != reflect.Bool || len(p.Enum) != 0 || len(p.Fields) != 0 {
				return fmt.Errorf("invalid boolean parameter: %s", p.Name)
			}
		case "string[]":
			if t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.String || len(p.Enum) != 0 || len(p.Fields) != 0 {
				return fmt.Errorf("invalid string array parameter: %s", p.Name)
			}
		case "object":
			if t.Kind() != reflect.Struct || len(p.Fields) == 0 {
				return fmt.Errorf("invalid object parameter: %s", p.Name)
			}
			if err := validateRegisteredParameters(p.Fields, t, depth+1); err != nil {
				return err
			}
		case "object[]":
			if t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.Struct || len(p.Enum) != 0 || len(p.Fields) == 0 {
				return fmt.Errorf("invalid object array parameter: %s", p.Name)
			}
			if err := validateRegisteredParameters(p.Fields, t.Elem(), depth+1); err != nil {
				return err
			}
		default:
			return fmt.Errorf("missing parameter type contract: %s", p.Name)
		}
	}
	return nil
}
func cloneRegisteredParameters(src []UIParameter) []UIParameter {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Enum = slices.Clone(out[i].Enum)
		out[i].Fields = cloneRegisteredParameters(out[i].Fields)
	}
	return out
}
func cloneCommandDefinition(d commandDefinition) commandDefinition {
	d.Parameters = cloneRegisteredParameters(d.Parameters)
	d.Definition.Undo.Kinds = slices.Clone(d.Definition.Undo.Kinds)
	d.Definition.Contract = d.Definition.Contract.clone()
	return d
}

// Expose one detached definition or a membership bit, never the registry
// map or the parameter slices owned by the registered command.
func commandDefinitionAt(i int) commandDefinition {
	return cloneCommandDefinition(builtinCommandRegistry.definitions[i])
}
func builtinCommandExists(id string) bool {
	_, ok := builtinCommandRegistry.byID[id]
	return ok
}
func commandDefinitions() []commandDefinition {
	out := make([]commandDefinition, len(builtinCommandRegistry.definitions))
	for i := range out {
		out[i] = commandDefinitionAt(i)
	}
	return out
}
func findCommand(id string) (commandDefinition, bool) {
	if index, ok := builtinCommandRegistry.byID[id]; ok {
		return commandDefinitionAt(index), true
	}
	return commandDefinition{}, false
}

func (d commandDefinition) usesDomainArguments() bool { return d.formalRoute.arguments != nil }

// Dynamic observation needs scalar contracts and availability only. No route,
// mutable parameter schema or writable registry object leaves this owner.
func commandObservationCount() int { return len(builtinCommandRegistry.definitions) }

func commandObservationDefinition(i int) commandDefinition {
	d := &builtinCommandRegistry.definitions[i]
	return commandDefinition{handler: d.handler, contract: d.contract, admission: d.admission, undo: d.undo, UICommandSpec: UICommandSpec{ID: d.ID, Title: d.Title}, repository: d.repository, page: d.page, async: d.async, action: d.action}
}
