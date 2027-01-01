package commandschema

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Condition uses the same selector to display, submit and validate a field.
// A nil Allowed set permits all choices. Required lists the choices that
// need this field even though the type's zero value is otherwise optional.
// An input or step binding is deferred until that value is available.
type Condition struct {
	Selector string
	Allowed  []string
	Required []string
	// Present limits a field to requests with a nonempty selector.
	Present bool
	// Mandatory applies to the active branch only, not the public top level.
	Mandatory bool
	// Alternatives makes an otherwise required field optional when any
	// named input selects another supported way to perform the action.
	Alternatives []string
}

// WithCondition owns all the selector lists. Installed descriptors and
// detached copies may then share this immutable rule, including across frames.
func (p Parameter) WithCondition(c Condition) Parameter {
	if p.Required {
		c.Mandatory = true
		p.Required = false
	}
	c.Allowed = slices.Clone(c.Allowed)
	c.Required = slices.Clone(c.Required)
	c.Alternatives = slices.Clone(c.Alternatives)
	p.when = &c
	return p
}

func (p Parameter) Conditional() bool { return p.when != nil }

// Condition returns an independent description for documentation and tools.
func (p Parameter) Condition() (Condition, bool) {
	if p.when == nil {
		return Condition{}, false
	}
	return *p.WithCondition(*p.when).when, true
}

type choices struct {
	raw        map[string]json.RawMessage
	bound      map[string]bool
	draft      map[string]string
	key, value string
	known      bool
}

// Many fields of one command can share one selector. Keep the last decoded
// value for this request only. Bindings are resolved at execution time.
func (v *choices) lookup(name string) (string, bool) {
	if v.draft != nil {
		return v.draft[name], true
	}
	if name != v.key {
		v.key, v.value, v.known = name, "", !v.bound[name]
		if b := v.raw[name]; len(b) > 0 && v.known {
			if b[0] == '"' {
				v.value, v.known = choiceText(b)
			} else if b[0] >= '0' && b[0] <= '9' || b[0] == '[' {
				v.value = string(b)
			} else {
				v.known = false
			}
		}
	}
	return v.value, v.known
}
func choiceText(raw json.RawMessage) (string, bool) {
	var text string
	err := json.Unmarshal(raw, &text)
	return text, err == nil
}

func present(value string) bool {
	value = strings.TrimSpace(value)
	switch value {
	case "", "0", "null":
		return false
	}
	// An indented empty changes array cannot stand in for new content.
	return len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' || strings.TrimSpace(value[1:len(value)-1]) != ""
}

func (c *Condition) role(values *choices, required bool) (bool, bool) {
	if len(c.Alternatives) > 0 {
		for _, k := range c.Alternatives {
			if value, known := values.lookup(k); !known || present(value) {
				return true, false
			}
		}
		return true, true
	}
	choice, known := values.lookup(c.Selector)
	if !known {
		return true, false
	}
	enabled := len(c.Allowed) == 0 || slices.Contains(c.Allowed, choice)
	if c.Present {
		enabled = present(choice)
	}
	return enabled, enabled && (required || c.Mandatory || slices.Contains(c.Required, choice))
}

func (p Parameter) DraftRole(values map[string]string) (active, required bool) {
	if p.when == nil {
		return true, p.Required
	}
	return p.when.role(&choices{draft: values}, p.Required)
}

func (p *Parameter) resolve(values *choices) bool {
	if p.when == nil {
		return true
	}
	active, required := p.when.role(values, p.Required)
	p.Required = required
	return active
}

func (p Parameter) CheckCondition(parameters []Parameter) error {
	if p.when == nil {
		return nil
	}
	c := p.when
	if len(c.Alternatives) > 0 {
		if c.Selector != "" || c.Present || len(c.Allowed)+len(c.Required) != 0 || p.Required || c.Mandatory {
			return fmt.Errorf("incompatible alternate field: %s", p.Name)
		}
		for i, key := range c.Alternatives {
			if key == p.Name || slices.Contains(c.Alternatives[:i], key) || !slices.ContainsFunc(parameters, func(k Parameter) bool { return k.Name == key }) {
				return fmt.Errorf("invalid alternate field: %s", key)
			}
		}
		return nil
	}
	for _, selector := range parameters {
		if selector.Name != c.Selector || selector.Type != "string" && !(c.Present && selector.Type == "integer") || selector.when != nil || p.Name == c.Selector {
			continue
		}
		if c.Present && len(c.Allowed)+len(c.Required) == 0 {
			return nil
		}
		if c.Present {
			break
		}
		valid := func(values []string) bool {
			for i, choice := range values {
				if slices.Contains(values[:i], choice) || len(selector.Enum) != 0 && !slices.Contains(selector.Enum, choice) {
					return false
				}
			}
			return true
		}
		if !valid(c.Allowed) || !valid(c.Required) || len(c.Allowed)+len(c.Required) == 0 {
			break
		}
		for _, choice := range c.Required {
			if len(c.Allowed) > 0 && !slices.Contains(c.Allowed, choice) {
				return fmt.Errorf("required field outside active choices: %s", p.Name)
			}
		}
		return nil
	}
	return fmt.Errorf("invalid field condition: %s", p.Name)
}
