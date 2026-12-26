// Package commandschema describes command inputs and validates user definitions.
package commandschema

type Parameter struct {
	Fields   []Parameter `json:"fields,omitempty"`
	Name     string      `json:"name"`
	Title    string      `json:"title"`
	Type     string      `json:"type"`
	Required bool        `json:"required,omitempty"`
	Enum     []string    `json:"enum,omitempty"`
}
