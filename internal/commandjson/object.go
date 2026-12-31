// Package commandjson indexes unambiguous JSON objects. It has no access
// to command definitions, execution, application state or persistence.
package commandjson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// Object validates the whole JSON document with encoding/json. It then
// indexes the top-level members of one owned buffer. A value cannot replace
// an earlier value with the same decoded name, even via an escaped spelling.
// Nested objects are inspected by the same routine when visiting their schema.
func Object(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 2 && raw[0] == '{' && raw[1] == '}' {
		return map[string]json.RawMessage{}, nil
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("命令参数必须是对象")
	}
	raw = bytes.TrimSpace(raw)
	if raw[0] != '{' {
		return nil, fmt.Errorf("命令参数必须是对象")
	}
	fields := map[string]json.RawMessage{}
	data := bytes.Clone(raw)
	for i := 1; i < len(data)-1; {
		// Validation guarantees that the next non-space is a key or '}'.
		if data[i] != '"' {
			i++
			continue
		}
		end := quotedEnd(data, i)
		token := data[i:end]
		var name string
		if bytes.IndexByte(token, '\\') >= 0 || !utf8.Valid(token) {
			_ = json.Unmarshal(token, &name)
		} else {
			name = string(token[1 : len(token)-1])
		}
		if _, exists := fields[name]; exists {
			return nil, fmt.Errorf("重复的 JSON 字段：%s", name)
		}
		start := end + bytes.IndexByte(data[end:], ':') + 1
		stop := memberEnd(data, start)
		v := bytes.TrimSpace(data[start:stop])
		fields[name] = v[:len(v):len(v)]
		i = stop + 1
	}
	return fields, nil
}

// Both scanners are called only on syntactically valid input. They locate
// spans, leaving string decoding, numbers, escapes and grammar to encoding/json.
func quotedEnd(data []byte, start int) int {
	for i := start + 1; ; i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
}
func memberEnd(data []byte, start int) int {
	depth := 0
	for i := start; i < len(data)-1; i++ {
		switch data[i] {
		case '"':
			i = quotedEnd(data, i) - 1
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}
	return len(data) - 1
}
