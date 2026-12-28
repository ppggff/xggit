package app

// Cross-feature coordination. Consult the declaration with the actual target selectors.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/undo"
)

// commandInput is the admission envelope. Parameters are decoded only by
// the registered feature. Explicit page policies can consult three selectors
// without inheriting unrelated arguments from the transport.
type commandInput struct {
	Repository, Page   string
	Panel, Scope, Kind string
	Present            map[string]bool
	DomainRaw          json.RawMessage
}

func (v commandInput) address() cmdexec.Address {
	return cmdexec.Address{Repository: v.Repository, Page: v.Page}
}

// An explicit owner is captured at admission, before choosing any tab.
func commandNeedsPage(d commandDefinition, args commandInput) bool {
	if d.form.page != nil {
		return d.form.page(args.Panel, args.Scope, args.Kind)
	}
	return d.page
}

func parseCommandArguments(d commandDefinition, raw json.RawMessage) (commandInput, error) {
	var args commandInput
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	fields, err := commandschema.SubmittedFields(raw, d.Parameters, d.argumentLimit)
	if err != nil {
		return args, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	model, early := d.domainArguments()
	if model == nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	args.DomainRaw = raw
	if early && commandschema.StrictJSON(raw, reflect.New(model).Interface()) != nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	for _, p := range d.Parameters {
		var value bool
		if v := fields[p.Name]; p.Type == "boolean" && v != nil && json.Unmarshal(v, &value) != nil {
			return args, fmt.Errorf("命令参数类型无效")
		}
	}
	// Only commands with an explicit target policy consult these selectors
	// at admission. Other parameters belong to the registered decoder.
	if d.form.explicitContext {
		if v := fields["scope"]; v != nil {
			_ = json.Unmarshal(v, &args.Scope)
		}
		if v := fields["kind"]; v != nil {
			_ = json.Unmarshal(v, &args.Kind)
		}
		if v := fields["panel"]; v != nil {
			_ = json.Unmarshal(v, &args.Panel)
		}
	}
	var target cmdexec.Address
	if err := dec.Decode(&target); err != nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return args, fmt.Errorf("命令参数包含多余内容")
	}
	args.Repository, args.Page = target.Repository, target.Page
	args.Present = map[string]bool{}
	for key := range fields {
		args.Present[key] = true
	}
	return args, nil
}

func (a *App) commandDisabled(d commandDefinition) string {
	return a.commandDisabledWith(d, commandInput{})
}

// commandDisabledWith asks about the foreground, with the arguments entered.
func (a *App) commandDisabledWith(d commandDefinition, args commandInput) string {
	if a.restarts.Pending() && !d.handler.query() {
		return a.tr("重启请求正在处理")
	}
	if sequence.UserCommand(d.ID) {
		return a.sequenceDisabled(d.ID)
	}
	return a.registeredCommandAvailability(d, args)
}

// d owns an isolated copy of its parameters, obtained by index or ID.
func (a *App) builtinCommandSpec(d commandDefinition) UICommandSpec {
	spec := d.UICommandSpec
	spec.Definition = commandDefinitionInfo(d)
	spec.Definition.Undo.Condition = a.tr(spec.Definition.Undo.Condition)
	spec.Undoable = spec.Definition.Undo.Mode == "state"
	spec.Title = a.tr(spec.Title)
	spec.Disabled = a.commandDisabled(d)
	palette.LocalizeParameters(spec.Parameters, a.tr)
	return spec
}

func (a *App) UICommands() []UICommandSpec {
	n := commandObservationCount()
	out := make([]UICommandSpec, 0, n+a.commandBook.EntryCount())
	for i := range n {
		out = append(out, a.builtinCommandSpec(commandDefinitionAt(i)))
	}
	return append(out, a.commandWindow().UserSpecs(userCommandContract, a.sequenceDisabled)...)
}

// Validate a submitted request against its declared target before preparing
// a query, a single command, or a group undo. No task is created on rejection.
func (a *App) admitCommandInput(d commandDefinition, raw json.RawMessage) (commandInput, *cmdkernel.Error) {
	args, err := parseCommandArguments(d, raw)
	if err != nil {
		return commandInput{}, &cmdkernel.Error{Code: "invalid_arguments", Message: err.Error()}
	}
	if commandNeedsPage(d, args) {
		if args.Page == "" {
			return commandInput{}, &cmdkernel.Error{Code: "invalid_arguments", Message: "请明确指定页面 ID"}
		}
		if _, _, err := a.commandOwnerPage(args.address(), func(p *page) bool { return p != nil }); err != nil {
			return commandInput{}, &cmdkernel.Error{Code: "invalid_target", Message: err.Error()}
		}
	}
	// Explicit owners are checked by the pure resolvers, independently
	// from a potentially unavailable foreground repository/page.
	if d.admission.Foreground(args.Repository != "" || args.Page != "") {
		if reason := a.commandDisabledWith(d, args); reason != "" {
			return commandInput{}, &cmdkernel.Error{Code: "unavailable", Message: reason}
		}
	}
	if d.contract.result == feature.ResultUndo {
		token := undo.Projection(args.DomainRaw)
		if s := a.current(); token != "" && (s == nil || token != a.undoState(s).Token) {
			return commandInput{}, &cmdkernel.Error{Code: "invalid_target", Message: "逆向栈已变化，请重新查询"}
		}
	}
	return args, nil
}
