package app

// Cross-feature coordination. Consult the declaration with the actual target selectors.

import (
	"encoding/json"
	"errors"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/undo"
)

type commandInput = feature.CommandInput

// An explicit owner is captured at admission, before choosing any tab.
func commandNeedsPage(d commandDefinition, args commandInput) bool {
	return d.target.UsesPage(args)
}

func parseCommandArguments(d commandDefinition, raw json.RawMessage) (commandInput, error) {
	model, early, diagnostic := d.domainArguments()
	args, err := feature.ParseCommandInput(raw, d.Parameters, d.argumentLimit, model, early, d.target.ReadSelectors())
	if diagnostic != "" && err != nil && (err == commandschema.ErrFieldType || feature.QueryTypeMismatch(raw, model, d.argumentLimit)) {
		return args, errors.New(diagnostic)
	}
	return args, err
}

func (a *App) commandDisabled(d commandDefinition) string {
	return a.commandDisabledWith(d, commandInput{})
}

// commandDisabledWith asks about the foreground, with the arguments entered.
func (a *App) commandDisabledWith(d commandDefinition, args commandInput) string {
	return a.summaryDisabled(d.summary(), args)
}
func (a *App) summaryDisabled(d commandSummary, args commandInput) string {
	return a.foregroundAvailability(args).disabled(d)
}
func (a availabilityContext) disabled(d commandSummary) string {
	if a.restarts.Pending() && !commandBinding(d.handler).Query {
		return a.tr("重启请求正在处理")
	}
	if sequence.UserCommand(d.ID) {
		return a.sequenceDisabled(d.ID)
	}
	return a.reason(d)
}

// d owns an isolated copy of its parameters, obtained by index or ID.
func (a *App) builtinCommandSpec(d commandDefinition) UICommandSpec {
	return palette.BuiltinSpec(d.UICommandSpec, commandDefinitionInfo(d), a.commandDisabled(d), a.tr)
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
	if failure := args.Admit(d.target.NeedsAddress(args), d.admission, func(target cmdexec.Address) error {
		_, _, err := a.commandOwnerPage(target, func(p *page) bool { return p != nil })
		return err
	}, func() string { return a.commandDisabledWith(d, args) }); failure != nil {
		return commandInput{}, failure
	}
	if d.contract.result == feature.ResultUndo {
		if failure := undo.CheckProjection(args.DomainRaw, func() string {
			if s := a.current(); s != nil {
				return a.undoState(s).Token
			}
			return ""
		}); failure != nil {
			return commandInput{}, failure
		}
	}
	return args, nil
}
