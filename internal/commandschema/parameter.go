// Package commandschema describes command inputs and validates user definitions.
package commandschema

type Parameter struct {
	Fields     []Parameter `json:"fields,omitempty"`
	Name       string      `json:"name"`
	Title      string      `json:"title"`
	Type       string      `json:"type"`
	Required   bool        `json:"required,omitempty"`
	AllowBlank bool        `json:"-"` // require presence while allowing an explicitly cleared draft
	NativeInt  bool        `json:"-"` // installed from the decoder once, int instead of uint64
	From       Outputs     `json:"-"` // semantic kinds accepted from a previous step
	Enum       []string    `json:"enum,omitempty"`
}
