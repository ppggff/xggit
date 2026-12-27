package app

// Cross-feature coordination. Recover a command form from a recorded operation and the
// current command definition.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
)

// A recorded command is inspected as a form, never executed or reconstructed
// from display text. Resolution freezes its exact retained argument values.
func (a *App) recordedCommandForm(operationID string) (string, []cmdexec.FormField, error) {
	r, ok := a.operations.Retained(a.operationsHost(), operationID)
	if !ok || r.Command == nil {
		return "", nil, fmt.Errorf("操作记录或原命令已不再保留")
	}
	d, ok := a.formDefinition(r.Command.ID)
	if !ok {
		return "", nil, fmt.Errorf("原命令定义已不可用")
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(r.Command.Arguments, &values); err != nil {
		return "", nil, fmt.Errorf("原命令参数不可读：%w", err)
	}
	fields := []cmdexec.FormField{}
	for _, parameter := range d.Parameters {
		if raw, ok := values[parameter.Name]; ok {
			value := string(raw)
			if parameter.Type == "string" {
				if err := json.Unmarshal(raw, &value); err != nil {
					return "", nil, fmt.Errorf("原命令字段 %s 不是字符串", parameter.Name)
				}
			}
			fields = append(fields, cmdexec.FormField{Name: parameter.Name, Value: value})
		}
	}
	return d.ID, fields, nil
}
