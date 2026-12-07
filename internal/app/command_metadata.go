package app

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

// Keep nested object[] fields detached and localized, just like top-level
// fields. Consumers may inspect metadata without modifying future queries.
func (a *App) commandParameters(src []UIParameter) []UIParameter {
	if src == nil {
		return nil
	}
	out := make([]UIParameter, len(src))
	for i, p := range src {
		p.Title = a.tr(p.Title)
		p.Enum = append([]string(nil), p.Enum...)
		p.Fields = a.commandParameters(p.Fields)
		out[i] = p
	}
	return out
}
