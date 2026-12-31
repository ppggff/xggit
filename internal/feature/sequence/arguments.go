package sequence

import (
	"bytes"
	"encoding/json"
	"fmt"
	"xggit/internal/commandjson"
	"xggit/internal/commandschema"
)

func Inputs(d *commandschema.Definition, raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	return commandschema.InputFields(raw, commandschema.Parameters(d.Parameters))
}

func Arguments(inputs map[string]json.RawMessage, results map[string]Step, step commandschema.Step) (json.RawMessage, error) {
	values, err := commandjson.Object(step.Arguments)
	if err != nil {
		return nil, err
	}
	commandschema.BindInputs(step, inputs, values)
	for _, binding := range step.Bindings {
		if binding.Source == "input" {
			continue
		}
		result, ok := results[binding.Step]
		if !ok || result.Status != "completed" {
			return nil, fmt.Errorf("前序步骤尚未成功")
		}
		value, present := result.Outputs[binding.Field]
		if !present || value == "" {
			return nil, fmt.Errorf("步骤 %s 未提供 %s，不能绑定到 %s", binding.Step, binding.Field, binding.Argument)
		}
		raw, _ := JSON(value)
		values[binding.Argument] = raw
	}
	return JSON(values)
}

func JSON(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}
