package feature

import (
	"fmt"
	"reflect"
	"strings"
)

// ValidateParameters checks the public schema against the concrete type
// decoded by this command. The caller owns the parameter copy. Record the
// concrete integer range here, including fields of nested arrays, so runtime
// input and literal checks need no type reflection.
func ValidateParameters(params []Parameter, model reflect.Type) error {
	return validateParameters(params, model, 0)
}

func validateParameters(params []Parameter, model reflect.Type, depth int) error {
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
	for i, p := range params {
		if p.Name == "" || strings.TrimSpace(p.Title) == "" || seen[p.Name] || p.AllowBlank && (!p.Required || p.Type != "string" || len(p.Enum) > 0) {
			return fmt.Errorf("missing or duplicate parameter: %s", p.Name)
		}
		seen[p.Name] = true
		if p.Provided && (p.Name != "page" || p.Type != "string" || !p.Required || p.Conditional()) {
			return fmt.Errorf("unavailable parameter provider: %s", p.Name)
		}
		if err := p.CheckCondition(params); err != nil {
			return err
		}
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
			params[i].NativeInt = t.Kind() == reflect.Int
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
			if err := validateParameters(p.Fields, t, depth+1); err != nil {
				return err
			}
		case "object[]":
			if t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.Struct || len(p.Enum) != 0 || len(p.Fields) == 0 {
				return fmt.Errorf("invalid object array parameter: %s", p.Name)
			}
			if err := validateParameters(p.Fields, t.Elem(), depth+1); err != nil {
				return err
			}
		default:
			return fmt.Errorf("missing parameter type contract: %s", p.Name)
		}
	}
	return nil
}
