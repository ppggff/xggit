package commandschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// BuiltinID is stricter than user-defined input and shortcut names.
func BuiltinID(id string) bool {
	for part := range strings.SplitSeq(id, ".") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	return true
}

// CloneParameters detaches nested definitions and enumeration values.
func CloneParameters(src []Parameter) []Parameter {
	out := slices.Clone(src)
	for i := range out {
		out[i].Enum = slices.Clone(out[i].Enum)
		out[i].Fields = CloneParameters(out[i].Fields)
	}
	return out
}

// SubmittedFields validates an incoming built-in command before resolving
// its target. Error precedence and messages are part of the public protocol.
// Sequence literals have their own, stricter contract in LiteralArguments.
func SubmittedFields(raw json.RawMessage, parameters []Parameter, maxBytes int) (map[string]json.RawMessage, error) {
	limit := 16 << 10
	if maxBytes > 0 {
		limit = maxBytes
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("命令参数超过上限")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("命令参数必须是对象")
	}
	allowed := map[string]Parameter{}
	for _, p := range parameters {
		allowed[p.Name] = p
		if p.Required && fields[p.Name] == nil {
			return nil, fmt.Errorf("缺少参数：%s", p.Name)
		}
	}
	for key, v := range fields {
		p, ok := allowed[key]
		if !ok {
			return nil, fmt.Errorf("未知参数：%s", key)
		}
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return nil, fmt.Errorf("参数不能为 null：%s", key)
		}
		if err := submittedField(p, v); err != nil {
			return nil, err
		}
	}
	return fields, nil
}

// Admission checks an object's fields here. For an array of objects only
// its outer shape is required at this point. The command decoder checks
// its rows, in the same order as its other typed arguments.
func submittedField(p Parameter, v json.RawMessage) error {
	key := p.Name
	switch p.Type {
	case "object":
		var row map[string]json.RawMessage
		if json.Unmarshal(v, &row) != nil {
			return fmt.Errorf("参数需要对象：%s", key)
		}
		return LiteralArguments(p.Fields, row)
	case "string[]", "object[]":
		var entries []json.RawMessage
		if json.Unmarshal(v, &entries) != nil {
			return fmt.Errorf("参数需要 JSON 数组：%s", key)
		}
		for _, entry := range entries {
			if bytes.Equal(bytes.TrimSpace(entry), []byte("null")) {
				return fmt.Errorf("数组项不能为 null：%s", key)
			}
			if p.Type == "string[]" {
				var value string
				if json.Unmarshal(entry, &value) != nil {
					return fmt.Errorf("数组项需要文字：%s", key)
				}
			} else {
				var value map[string]json.RawMessage
				if json.Unmarshal(entry, &value) != nil {
					return fmt.Errorf("数组项需要对象：%s", key)
				}
			}
		}
	case "string":
		var value string
		if json.Unmarshal(v, &value) != nil {
			return fmt.Errorf("参数需要文字：%s", key)
		}
		if p.Required && strings.TrimSpace(value) == "" {
			return fmt.Errorf("参数不能为空：%s", key)
		}
		if len(p.Enum) > 0 && !slices.Contains(p.Enum, value) {
			return fmt.Errorf("参数值无效：%s", key)
		}
	}
	return nil
}
