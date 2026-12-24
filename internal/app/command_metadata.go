package app

import "xggit/internal/feature"

// Definition metadata describes a registered action, not its implementation
// granularity or an authorization to replay/undo a particular execution.
type UICommandDefinitionInfo struct {
	Contract UICommandContract     `json:"contract"`
	Shortcut string                `json:"shortcut,omitempty"`
	Version  int                   `json:"version"`
	Revision uint64                `json:"revision,omitempty"`
	Kind     string                `json:"kind"`
	Origin   string                `json:"origin"`
	Context  UICommandRequirements `json:"context"`
	Undo     UICommandUndoPolicy   `json:"undo"`
}
type UICommandRequirements struct {
	Repository bool   `json:"repository"`
	Page       bool   `json:"page"`
	Target     string `json:"target,omitempty"`
}
type UICommandUndoPolicy struct {
	Mode      string   `json:"mode"`
	Kinds     []string `json:"kinds,omitempty"`
	Condition string   `json:"condition,omitempty"`
}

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
