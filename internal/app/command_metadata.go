package app

// Registration. Expose the value contract without an executable route.

import "xggit/internal/feature"

type UICommandDefinitionInfo = feature.CommandDefinitionInfo
type UICommandRequirements = feature.CommandRequirements
type UICommandUndoPolicy = feature.CommandUndoPolicy

func commandDefinitionInfo(d commandDefinition) UICommandDefinitionInfo {
	v := UICommandDefinitionInfo{Contract: d.contract.info(), Version: 1, Kind: "action", Origin: "builtin", Context: UICommandRequirements{Repository: d.repository, Page: d.page, Target: string(d.admission)}, Undo: d.undo.info()}
	if d.handler.query() {
		v.Kind = "query"
	}

	return v
}

// The caller owns the deep copy returned by commandDefinitionAt or
// findCommand. Localize its fields in place, including nested object arrays.
func (a *App) localizeCommandParameters(params []feature.Parameter) {
	for i := range params {
		p := &params[i]
		p.Title = a.tr(p.Title)
		if len(p.Enum) == 0 {
			p.Enum = nil
		}
		a.localizeCommandParameters(p.Fields)
	}
}
