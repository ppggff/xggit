package commandschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"xggit/internal/commandjson"
)

type fieldTypeError string

func (e fieldTypeError) Error() string { return string(e) }

// ErrFieldType allows a route to retain its original decoder diagnostic
// when the shared schema catches a type mismatch before decoding.
const ErrFieldType fieldTypeError = "命令参数类型无效"

type inputFormat uint8

const (
	literal inputFormat = iota
	submitted
	envelope
)

// SubmittedFields and InputFields have distinct size limits and public error
// wording. They share the same value types, order and required-field checks.
func SubmittedFields(raw json.RawMessage, parameters []Parameter, limit int) (map[string]json.RawMessage, error) {
	return submitted.fields(raw, parameters, limit)
}

// EnvelopeFields checks supplied fields before resolving a client's
// repository and grant. Its result cannot authorize a command. Admission
// still requires every mandatory argument on the actual invocation.
func EnvelopeFields(raw json.RawMessage, parameters []Parameter, limit int) (map[string]json.RawMessage, error) {
	return envelope.fields(raw, parameters, limit)
}
func InputFields(raw json.RawMessage, parameters []Parameter) (map[string]json.RawMessage, error) {
	return literal.fields(raw, parameters, 0)
}
func (format inputFormat) fields(raw json.RawMessage, parameters []Parameter, limit int) (map[string]json.RawMessage, error) {
	if limit <= 0 {
		limit = 16 << 10
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("命令参数超过上限")
	}
	fields, err := commandjson.Object(raw)
	if err != nil {
		// The definition editor reports JSON paths and syntax diagnostics.
		// Reconstruct them only on malformed input, never for a valid run.
		if format == literal {
			if _, issue := JSONPositions(string(raw)); issue != nil {
				return nil, issue
			}
		}
		return nil, err
	}
	if err := format.check(parameters, fields); err != nil {
		return nil, err
	}
	return fields, nil
}

// Unknown field diagnostics are ordered independently of JSON encoding and
// map iteration. Known fields and missing requirements follow declaration order.
func unknownField(params []Parameter, fields map[string]json.RawMessage) (string, bool) {
	var first string
	found := false
	for name := range fields {
		if !slices.ContainsFunc(params, func(p Parameter) bool { return p.Name == name }) && (!found || name < first) {
			first, found = name, true
		}
	}
	return first, found
}

func (format inputFormat) check(params []Parameter, fields map[string]json.RawMessage) error {
	context := choices{raw: fields}
	for _, p := range params {
		if p.when != nil {
			if !p.resolve(&context) && fields[p.Name] != nil {
				return fmt.Errorf("此选项不接受参数：%s", p.Name)
			}
		}
		if format != envelope && p.Required && fields[p.Name] == nil {
			return fmt.Errorf("缺少参数：%s", p.Name)
		}
	}
	if k, ok := unknownField(params, fields); ok {
		return fmt.Errorf("未知参数：%s", k)
	}
	for _, p := range params {
		if v := fields[p.Name]; v != nil {
			if p.when != nil {
				p.resolve(&context)
			}
			if err := format.value(p, v); err != nil {
				if format != literal {
					return err
				}
				return fmt.Errorf("%s：%w", p.Name, err)
			}
		}
	}
	return nil
}

func LiteralValue(p Parameter, raw json.RawMessage) error { return literal.value(p, raw) }
func LiteralArguments(params []Parameter, fields map[string]json.RawMessage) error {
	return literal.check(params, fields)
}

func (format inputFormat) value(p Parameter, raw json.RawMessage) error {
	invalid := func(edit, wire string) error {
		if format == literal {
			return fmt.Errorf("%s", edit)
		}
		if wire == "" {
			return ErrFieldType
		}
		return fmt.Errorf("%s：%s", wire, p.Name)
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return invalid("参数不能为 null", "参数不能为 null")
	}
	switch p.Type {
	case "string":
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return invalid("需要文字", "参数需要文字")
		}
		if p.Required && !p.AllowBlank && strings.TrimSpace(value) == "" {
			return invalid("必填文字为空", "参数不能为空")
		}
		if len(p.Enum) > 0 && !slices.Contains(p.Enum, value) {
			return invalid("不在允许的选项中", "参数值无效")
		}
	case "boolean":
		var v bool
		if json.Unmarshal(raw, &v) != nil {
			return invalid("需要布尔值", "")
		}
	case "integer":
		var v uint64
		if json.Unmarshal(raw, &v) != nil || p.NativeInt && v > uint64(^uint(0)>>1) {
			return invalid("需要非负整数", "")
		}
	case "object":
		row, err := commandjson.Object(raw)
		if err != nil {
			return invalid("需要对象", "参数需要对象")
		}
		return LiteralArguments(p.Fields, row)
	case "string[]", "object[]":
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) != nil || rows == nil {
			if p.Type == "string[]" {
				return invalid("需要文字数组", "参数需要 JSON 数组")
			}
			return invalid("需要对象数组", "参数需要 JSON 数组")
		}
		for i, item := range rows {
			if bytes.Equal(bytes.TrimSpace(item), []byte("null")) {
				return invalid("数组项不能为 null", "数组项不能为 null")
			}
			if p.Type == "string[]" {
				var value string
				if json.Unmarshal(item, &value) != nil {
					return invalid("文字数组项不能为 null 或其它类型", "数组项需要文字")
				}
				continue
			}
			row, err := commandjson.Object(item)
			if err != nil {
				return invalid("数组项需要对象", "数组项需要对象")
			}
			if err := LiteralArguments(p.Fields, row); err != nil {
				// Keep the established wire error before lookup of a stale page.
				if format != literal {
					return ErrFieldType
				}
				return fmt.Errorf("[%d]：%w", i+1, err)
			}
		}
	default:
		return invalid("不支持的参数类型", "")
	}
	return nil
}
