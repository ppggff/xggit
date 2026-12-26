package commandschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

func StrictJSON(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return fmt.Errorf("多余的 JSON 内容")
	}
	return nil
}

// JSON token positions serve both duplicate-key validation and inline errors.
// Paths use the existing validator's one-based step indices. A duplicate key
// is rejected rather than allowing the decoder's last value to win silently.
func JSONPositions(text string) (map[string]int, error) {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	positions := map[string]int{}
	var walk func(string, int) error
	walk = func(path string, depth int) error {
		if depth > 64 {
			return fmt.Errorf("JSON 嵌套过深")
		}
		offset := int(d.InputOffset())
		for offset < len(text) && strings.ContainsRune(" \r\n\t:,", rune(text[offset])) {
			offset++
		}
		positions[path] = offset
		token, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			if delim == '{' {
				seen := map[string]bool{}
				for d.More() {
					key, err := d.Token()
					if err != nil {
						return err
					}
					name, ok := key.(string)
					if !ok {
						return fmt.Errorf("JSON 对象字段需要字符串")
					}
					next := name
					if path != "" {
						next = path + "." + name
					}
					if seen[name] {
						return fmt.Errorf("重复的 JSON 字段：%s", next)
					}
					seen[name] = true
					if err := walk(next, depth+1); err != nil {
						return err
					}
				}
			} else if delim == '[' {
				for i := 1; d.More(); i++ {
					if err := walk(fmt.Sprintf("%s[%d]", path, i), depth+1); err != nil {
						return err
					}
				}
			}
			_, err = d.Token()
			return err
		}
		if path == "" {
			return fmt.Errorf("定义需要 JSON 对象")
		}
		return nil
	}
	if err := walk("", 0); err != nil {
		positions["source"] = int(d.InputOffset())
		return positions, err
	}
	if _, err := d.Token(); err != io.EOF {
		return positions, fmt.Errorf("多余的 JSON 内容")
	}
	if !strings.HasPrefix(strings.TrimSpace(text), "{") {
		return positions, fmt.Errorf("定义需要 JSON 对象")
	}
	return positions, nil
}

func LiteralValue(p Parameter, raw json.RawMessage) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("参数不能为 null")
	}
	switch p.Type {
	case "string":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return fmt.Errorf("需要文字")
		}
		if p.Required && strings.TrimSpace(s) == "" {
			return fmt.Errorf("必填文字为空")
		}
		if len(p.Enum) > 0 && !slices.Contains(p.Enum, s) {
			return fmt.Errorf("不在允许的选项中")
		}
	case "integer":
		var v uint64
		if json.Unmarshal(raw, &v) != nil {
			return fmt.Errorf("需要非负整数")
		}
	case "boolean":
		var v bool
		if json.Unmarshal(raw, &v) != nil {
			return fmt.Errorf("需要布尔值")
		}
	case "string[]":
		var v []json.RawMessage
		if json.Unmarshal(raw, &v) != nil || v == nil {
			return fmt.Errorf("需要文字数组")
		}
		for _, item := range v {
			var value string
			if bytes.Equal(bytes.TrimSpace(item), []byte("null")) || json.Unmarshal(item, &value) != nil {
				return fmt.Errorf("文字数组项不能为 null 或其它类型")
			}
		}
	case "object":
		var row map[string]json.RawMessage
		if json.Unmarshal(raw, &row) != nil || row == nil {
			return fmt.Errorf("需要对象")
		}
		return LiteralArguments(p.Fields, row)
	case "object[]":
		var rows []map[string]json.RawMessage
		if json.Unmarshal(raw, &rows) != nil || rows == nil {
			return fmt.Errorf("需要对象数组")
		}
		for _, row := range rows {
			if row == nil {
				return fmt.Errorf("数组项不能为 null")
			}
			if e := LiteralArguments(p.Fields, row); e != nil {
				return e
			}
		}
	default:
		return fmt.Errorf("不支持的参数类型")
	}
	return nil
}

func LiteralArguments(parameters []Parameter, fields map[string]json.RawMessage) error {
	allowed := map[string]Parameter{}
	for _, p := range parameters {
		allowed[p.Name] = p
		if p.Required && fields[p.Name] == nil {
			return fmt.Errorf("缺少参数：%s", p.Name)
		}
	}
	for k, v := range fields {
		p, ok := allowed[k]
		if !ok {
			return fmt.Errorf("未知参数：%s", k)
		}
		if e := LiteralValue(p, v); e != nil {
			return fmt.Errorf("%s：%w", k, e)
		}
	}
	return nil
}
