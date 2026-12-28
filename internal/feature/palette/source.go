package palette

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"xggit/internal/commandschema"
	"xggit/internal/readingcontrol"
)

// The editable document excludes storage identity and revision metadata. Keep
// the richer optional fields lossless when opening an older structured draft.
type definitionSourceDocument struct {
	Name       string                 `json:"name"`
	Undo       string                 `json:"undo,omitempty"`
	Shortcut   string                 `json:"shortcut,omitempty"`
	Parameters []commandschema.Input  `json:"parameters,omitempty"`
	Steps      []definitionSourceStep `json:"steps"`
}

type definitionSourceStep struct {
	ID        string                  `json:"id,omitempty"`
	Command   string                  `json:"command"`
	Version   json.RawMessage         `json:"version,omitempty"`
	Arguments json.RawMessage         `json:"arguments,omitempty"`
	Bindings  []commandschema.Binding `json:"bindings,omitempty"`
}

const SourceBytes = 64 << 10

func Source(d *Draft) string {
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

func encodeDefinitionSource(value *commandschema.Definition) string {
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

func compileDefinitionSource(d *Draft) (*commandschema.Definition, []commandschema.Issue) {
	text := *d.Source
	out := &commandschema.Definition{Version: 1, ID: d.ID, Revision: d.BaseRevision + 1, Kind: "preset", Steps: []commandschema.Step{}}
	positions, err := commandschema.JSONPositions(text)
	if err != nil {
		return out, []commandschema.Issue{definitionSourceIssue(text, positions, err)}
	}
	var doc definitionSourceDocument
	if err := commandschema.StrictJSON([]byte(text), &doc); err != nil {
		return out, []commandschema.Issue{definitionSourceIssue(text, positions, err)}
	}
	out.Name, out.Parameters = doc.Name, doc.Parameters
	out.Undo = doc.Undo
	out.Shortcut = doc.Shortcut
	if chord, _, err := commandschema.ParseChord(doc.Shortcut); err == nil {
		out.Shortcut = chord
	}
	if len(doc.Steps) > 1 {
		out.Kind = "composite"
	}
	issues := []commandschema.Issue{}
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
				issues = append(issues, commandschema.Issue{Location: fmt.Sprintf("steps[%d].version", i+1), Message: "命令版本需要整数"})
			}
		}
		args := step.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		out.Steps = append(out.Steps, commandschema.Step{ID: id, Command: step.Command, Version: version, Arguments: args, Bindings: step.Bindings})
	}
	return out, issues
}

func definitionSourceIssue(text string, positions map[string]int, err error) commandschema.Issue {
	message := err.Error()
	offset := positions["source"]
	switch e := err.(type) {
	case *json.SyntaxError:
		offset = int(e.Offset) - 1
	case *json.UnmarshalTypeError:
		offset = int(e.Offset) - 1
		message = sourceTypeMessage(e)
	default:
		if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			if i := strings.Index(text, field); i >= 0 {
				offset = i
			}
		}
	}
	return commandschema.Issue{Location: fmt.Sprintf("source:%d", max(0, min(len(text), offset))), Message: message}
}

func formatDefinitionSource(text string) (string, error) {
	if _, err := commandschema.JSONPositions(text); err != nil {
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

func DiagnosticOffset(text string, issue commandschema.Issue) int {
	if raw, ok := strings.CutPrefix(issue.Location, "source:"); ok {
		if offset, err := strconv.Atoi(raw); err == nil {
			return max(0, min(len(text), offset))
		}
	}
	positions, err := commandschema.JSONPositions(text)
	if issue.Location == "source" && err != nil {
		var syntax *json.SyntaxError
		if e, ok := err.(*json.SyntaxError); ok {
			syntax = e
		}
		if syntax != nil {
			return max(0, min(len(text), int(syntax.Offset)-1))
		}
		return max(0, len(text)-1)
	}
	path := issue.Location
	if n, ok := strings.CutPrefix(issue.Message, "缺少参数："); ok {
		path += ".arguments." + n
	}
	for path != "" {
		if offset, ok := positions[path]; ok {
			return offset
		}
		last := strings.LastIndexAny(path, ".[")
		if last < 0 {
			break
		}
		path = path[:last]
	}
	return 0
}

func EditorKey(id string) string { return "definition/" + id + "/source" }

// Malformed source has historically exposed these type suffixes in its
// diagnostics. Keep them stable without rewriting user-provided field names.
func sourceTypeMessage(e *json.UnmarshalTypeError) string {
	typ := e.Type
	prefix := ""
	if typ.Kind() == reflect.Slice {
		typ = typ.Elem()
		prefix = "[]"
	}
	var name string
	switch typ {
	case reflect.TypeFor[commandschema.Input]():
		name = "app.definitionParameter"
	case reflect.TypeFor[commandschema.Binding]():
		name = "app.definitionBinding"
	case reflect.TypeFor[definitionSourceStep]():
		name = "app.definitionSourceStep"
	default:
		return e.Error()
	}
	message := e.Error()
	if head, ok := strings.CutSuffix(message, " of type "+e.Type.String()); ok {
		return head + " of type " + prefix + name
	}
	return message
}

// DefinitionIndex preserves the existing text lifetime for an equivalent
// source, including line ending normalization by the native editor.
func DefinitionIndex(d *Draft, current *readingcontrol.Text) *readingcontrol.Text {
	text := Source(d)
	if current != nil && current.String() == strings.ReplaceAll(text, "\r\n", "\n") {
		return current
	}
	return readingcontrol.NewCodeText("definition.json", text)
}
