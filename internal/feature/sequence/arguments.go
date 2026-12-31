package sequence

import (
	"bytes"
	"encoding/json"
	"fmt"
	"xggit/internal/commandschema"
)

func Inputs(d *commandschema.Definition, raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if len(raw) > 16<<10 {
		return nil, fmt.Errorf("命令参数超过上限")
	}
	if _, err := commandschema.JSONPositions(string(raw)); err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, fmt.Errorf("命令参数必须是对象")
	}
	allowed := map[string]commandschema.Parameter{}
	for _, p := range commandschema.Parameters(d.Parameters) {
		allowed[p.Name] = p
		if p.Required && values[p.Name] == nil {
			return nil, fmt.Errorf("缺少参数：%s", p.Name)
		}
	}
	for k, v := range values {
		p, ok := allowed[k]
		if !ok {
			return nil, fmt.Errorf("未知参数：%s", k)
		}
		if err := commandschema.LiteralValue(p, v); err != nil {
			return nil, fmt.Errorf("%s：%s", k, err)
		}
	}
	return values, nil
}

func Arguments(inputs map[string]json.RawMessage, results map[string]Step, step commandschema.Step) (json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if err := json.Unmarshal(step.Arguments, &values); err != nil {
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
