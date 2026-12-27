package presentation

import (
	"xggit/internal/cmdexec"
)

type EditorRequest struct {
	Columns    string `json:"columns,omitempty"`
	WrapEditor string `json:"wrapEditor,omitempty"`
	Wrap       *bool  `json:"wrap,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Context    string `json:"context,omitempty"`
	TabWidth   string `json:"tabWidth,omitempty"`
	Whitespace *bool  `json:"whitespace,omitempty"`
	cmdexec.Address
}
type ResizeRequest struct {
	Value string `json:"value,omitempty"`
	cmdexec.Address
	Panel string `json:"panel,omitempty"`
}
type InputRequest struct {
	cmdexec.Address
	Target string  `json:"target,omitempty"`
	Kind   string  `json:"kind,omitempty"`
	Query  *string `json:"query,omitempty"`
	Regexp *bool   `json:"regexp,omitempty"`
}
type PanelRequest struct {
	cmdexec.Address
	Panel   string `json:"panel,omitempty"`
	Visible *bool  `json:"visible,omitempty"`
}

func (r InputRequest) ClearsReference() bool {
	return r.Query != nil && *r.Query == "" && (r.Target == "" || r.Target == "text")
}
