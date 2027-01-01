package palette

import (
	"encoding/json"
	"strconv"
	"xggit/internal/feature"
)

func (p State) Arguments(parameters []feature.Parameter, visible func(string, map[string]string) bool, includeEmpty func(string) bool) json.RawMessage {
	values := map[string]any{}
	fields := p.Values()
	for _, param := range parameters {
		_, submit, required := fieldRole(param, fields, visible == nil || visible(param.Name, fields))
		if !submit {
			continue
		}
		value := p.values[param.Name]
		if param.Provided && value == "" {
			// A missing host address remains missing. Only an editable text
			// field can submit an intentional empty value.
			continue
		}
		if param.Type == "string[]" || param.Type == "object[]" || param.Type == "object" {
			if value != "" {
				values[param.Name] = json.RawMessage(value)
			}
			continue
		}
		if param.Type == "integer" {
			if value == "" {
				continue
			}
			v, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				values[param.Name] = value
			} else {
				values[param.Name] = v
			}
			continue
		}
		if param.Type == "boolean" {
			v, _ := strconv.ParseBool(value)
			values[param.Name] = v
		} else if value != "" || includeEmpty != nil && includeEmpty(param.Name) || param.Name == "query" || param.Name == "executable" || required {
			values[param.Name] = value
		}
	}
	data, _ := json.Marshal(values)
	return data
}
func UserDefaults(parameters []feature.Parameter) map[string]string {
	out := map[string]string{}
	for _, pdef := range parameters {
		if pdef.Type == "boolean" {
			out[pdef.Name] = "false"
		}
		if pdef.Type == "string[]" {
			out[pdef.Name] = "[]"
		}
		if pdef.Required && len(pdef.Enum) > 0 {
			out[pdef.Name] = pdef.Enum[0]
		}
	}
	return out
}
