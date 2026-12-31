package commandschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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
