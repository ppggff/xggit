package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"xggit/internal/feature/keyboard"
)

// The editable document excludes storage identity and revision metadata. Keep
// the richer optional fields lossless when opening an older structured draft.
type definitionSourceDocument struct {
	Name       string                 `json:"name"`
	Undo       string                 `json:"undo,omitempty"`
	Shortcut   string                 `json:"shortcut,omitempty"`
	Parameters []definitionParameter  `json:"parameters,omitempty"`
	Steps      []definitionSourceStep `json:"steps"`
}
type definitionSourceStep struct {
	ID        string              `json:"id,omitempty"`
	Command   string              `json:"command"`
	Version   json.RawMessage     `json:"version,omitempty"`
	Arguments json.RawMessage     `json:"arguments,omitempty"`
	Bindings  []definitionBinding `json:"bindings,omitempty"`
}

const definitionSourceBytes = 64 << 10

func definitionSource(d *definitionDraft) string {
	if d.Source != nil {
		return *d.Source
	}
	value, issues := d.compileStructured()
	if len(issues) != 0 {
		// Old unfinished form fields cannot be represented as valid typed JSON.
		// Keep their original draft intact; the migration encodes their raw text
		// as JSON strings so it remains visible and repairable in the editor.
		steps := []map[string]any{}
		for _, s := range d.Steps {
			args := any(s.Arguments)
			var raw any
			if json.Unmarshal([]byte(s.Arguments), &raw) == nil {
				args = raw
			}
			steps = append(steps, map[string]any{"id": s.ID, "command": s.Command, "version": definitionLegacyVersion(s.Version), "arguments": args, "bindings": value.Steps[len(steps)].Bindings})
		}
		b, _ := json.MarshalIndent(map[string]any{"name": d.Name, "parameters": value.Parameters, "steps": steps}, "", "  ")
		return string(b)
	}
	return encodeDefinitionSource(value)
}
func encodeDefinitionSource(value *userCommandDefinition) string {
	doc := definitionSourceDocument{Name: value.Name, Shortcut: value.Shortcut, Undo: value.Undo, Parameters: value.Parameters, Steps: []definitionSourceStep{}}
	keepIDs := false
	for _, s := range value.Steps {
		keepIDs = keepIDs || len(s.Bindings) != 0
	}
	for _, s := range value.Steps {
		step := definitionSourceStep{Command: s.Command, Arguments: s.Arguments, Bindings: s.Bindings}
		if keepIDs {
			step.ID = s.ID
		}
		// All current contracts are v1. Preserve explicit non-default versions
		// rather than silently correcting an incompatible stored definition.
		if s.Version != 1 {
			step.Version = json.RawMessage(strconv.Itoa(s.Version))
		}
		doc.Steps = append(doc.Steps, step)
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		steps := []map[string]any{}
		for _, s := range value.Steps {
			var args any
			if json.Unmarshal(s.Arguments, &args) != nil {
				args = string(s.Arguments)
			}
			steps = append(steps, map[string]any{"id": s.ID, "command": s.Command, "version": s.Version, "arguments": args, "bindings": s.Bindings})
		}
		b, _ = json.MarshalIndent(map[string]any{"name": value.Name, "parameters": value.Parameters, "steps": steps}, "", "  ")
	}
	return string(b)
}
func compileDefinitionSource(d *definitionDraft) (*userCommandDefinition, []definitionIssue) {
	text := *d.Source
	out := &userCommandDefinition{Version: 1, ID: d.ID, Revision: d.BaseRevision + 1, Kind: "preset", Steps: []definitionStep{}}
	positions, err := definitionJSONPositions(text)
	if err != nil {
		return out, []definitionIssue{definitionSourceIssue(text, positions, err)}
	}
	var doc definitionSourceDocument
	if err := strictDefinitionJSON([]byte(text), &doc); err != nil {
		return out, []definitionIssue{definitionSourceIssue(text, positions, err)}
	}
	out.Name, out.Parameters = doc.Name, doc.Parameters
	out.Undo = doc.Undo
	out.Shortcut = doc.Shortcut
	if chord, _, err := keyboard.ParseChord(doc.Shortcut); err == nil {
		out.Shortcut = chord
	}
	if len(doc.Steps) > 1 {
		out.Kind = "composite"
	}
	issues := []definitionIssue{}
	for i, step := range doc.Steps {
		id := step.ID
		if id == "" {
			id = fmt.Sprintf("step-%d", i+1)
			if i < len(d.Steps) && d.Steps[i].Command == step.Command {
				id = d.Steps[i].ID
			}
		}
		version := 1
		if len(step.Version) > 0 {
			if string(step.Version) == "null" || json.Unmarshal(step.Version, &version) != nil {
				issues = append(issues, definitionIssue{fmt.Sprintf("steps[%d].version", i+1), "命令版本需要整数"})
			}
		}
		args := step.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		out.Steps = append(out.Steps, definitionStep{ID: id, Command: step.Command, Version: version, Arguments: args, Bindings: step.Bindings})
	}
	return out, issues
}

// JSON token positions serve both duplicate-key validation and inline errors.
// Paths use the existing validator's one-based step indices. A duplicate key
// is rejected rather than allowing the decoder's last value to win silently.
func definitionJSONPositions(text string) (map[string]int, error) {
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

func definitionSourceIssue(text string, positions map[string]int, err error) definitionIssue {
	offset := positions["source"]
	switch e := err.(type) {
	case *json.SyntaxError:
		offset = int(e.Offset) - 1
	case *json.UnmarshalTypeError:
		offset = int(e.Offset) - 1
	default:
		if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			if i := strings.Index(text, field); i >= 0 {
				offset = i
			}
		}
	}
	return definitionIssue{fmt.Sprintf("source:%d", max(0, min(len(text), offset))), err.Error()}
}

func formatDefinitionSource(text string) (string, error) {
	if _, err := definitionJSONPositions(text); err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := json.Indent(&b, []byte(text), "", "  "); err != nil {
		return "", err
	}
	return b.String(), nil
}

func definitionLegacyVersion(raw string) any {
	if n, err := strconv.Atoi(raw); err == nil {
		return n
	}
	return raw
}
