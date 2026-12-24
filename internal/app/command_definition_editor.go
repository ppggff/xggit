package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
)

func definitionEditorKey(id string) string { return "definition/" + id + "/source" }

// Explicit editor actions prepare text/reading on a detached editor. Nothing
// reaches the live draft until the existing auxiliary commit accepts it.
func (a *App) resolveDefinitionEditor(d *definitionDraft, args cmdexec.Args) (*auxiliaryIntent, error) {
	r := &a.commands.definitions
	visible := a.commands.library.open && a.commands.library.selected == d.ID && r.editing == d.ID
	if (args.Mode == "find" || args.Mode == "reveal" || args.Mode == "focus") && !visible {
		return nil, fmt.Errorf("请先打开此定义的编辑器")
	}
	if visible {
		if err := a.captureCommandNativeReading("definition"); err != nil {
			return nil, err
		}
	}
	text := definitionSource(d)
	readingValue := commandReadingValue(d.Reading)
	reading := cloneCommandReading(&readingValue)
	after := readingValue
	index := readingcontrol.NewCodeText("definition.json", text)
	nextText := text
	focus := false
	switch args.Mode {
	case "format":
		var err error
		nextText, err = formatDefinitionSource(text)
		if err != nil {
			return nil, err
		}
	case "insert":
		_, issues := d.compile()
		if len(issues) > 0 {
			return nil, fmt.Errorf("请先修复 JSON 格式再插入模板")
		}
		var doc definitionSourceDocument
		if err := strictDefinitionJSON([]byte(text), &doc); err != nil {
			return nil, err
		}
		def, ok := findCommand(args.Source)
		if !ok {
			return nil, fmt.Errorf("模板命令不存在")
		}
		if len(doc.Steps) >= definitionSteps {
			return nil, fmt.Errorf("步骤超过 32 项")
		}
		params := map[string]any{}
		for _, p := range def.Parameters {
			if !p.Required {
				continue
			}
			var value any = ""
			if len(p.Enum) > 0 {
				value = p.Enum[0]
			} else {
				switch p.Type {
				case "boolean":
					value = false
				case "string[]", "object[]", "object":
					value = []any{}
				}
			}
			params[p.Name] = value
		}
		args, _ := json.Marshal(params)
		doc.Steps = append(doc.Steps, definitionSourceStep{Command: def.ID, Arguments: args})
		// Keep explicit step IDs only where the existing document uses them.
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return nil, err
		}
		nextText = string(b)
		focus = a.commands.library.open

	case "fold-all", "unfold-all", "toggle-fold", "reveal":
		line := 0
		if args.Mode == "toggle-fold" || args.Mode == "reveal" {
			var err error
			line, err = strconv.Atoi(args.Line)
			if err != nil {
				return nil, fmt.Errorf("行号超出定义范围")
			}
		}
		var err error
		after, err = index.PlanCode(after, args.Mode, line)
		if err != nil {
			return nil, err
		}
		focus = args.Mode == "reveal"
	case "find":
		mode := "find"
		if args.Query == nil {
			mode = "find.open"
		}
		var err error
		after, err = index.Plan(after, preparedReaderRequest(cmdexec.Args{Mode: mode, Query: args.Query}))
		if err != nil {
			return nil, err
		}
		focus = args.Query != nil
	case "focus":
		focus = true
	}
	if args.Mode != "format" && args.Mode != "insert" && nextText != text {
		return nil, fmt.Errorf("无效的编辑器操作")
	}
	next := cloneDefinitionDraft(d)
	if nextText != text {
		next.Source = &nextText
		var doc definitionSourceDocument
		if json.Unmarshal([]byte(nextText), &doc) == nil {
			next.Name, next.Kind = doc.Name, "preset"
			if len(doc.Steps) > 1 {
				next.Kind = "composite"
			}
		}
	}
	if nextText != text {
		after = readingcontrol.NewCodeText("definition.json", nextText).View(after).Reading
	}
	next.Reading = cloneCommandReading(&after)
	if !validDefinitionDraft(next) {
		return nil, fmt.Errorf("定义草稿超过预算，原内容已保留")
	}
	records := r.rawRecords()
	v := &auxiliaryIntent{kind: "definition.editor.applied", changed: nextText != text || !reflect.DeepEqual(reading, &after) || focus,
		before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(records, d, r.editing, a.commands.library.open, a.commands.library.panelSession))}},
		after:  cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(records, next, r.editing, a.commands.library.open, a.commands.library.panelSession))}}}
	v.swap = func() {
		next.epoch++
		next.readerEpoch++
		next.bodyReveal = args.Mode == "reveal" || args.Mode == "find"
		r.drafts[d.ID] = next
		a.definitionText(next)
		if args.Mode == "find" {
			if m, err := a.readerMount(cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source"}); err == nil {
				a.readerFocus = readerFocusRequest{Token: m.identity, Kind: "find", Serial: a.readerFocus.Serial + 1}
			}
		}
		if focus {
			next.bodyFocusSerial++
		}
		if args.Mode == "insert" {
			r.editing = d.ID
			a.commands.library.selected = d.ID
			a.commands.library.source, a.commands.library.kind, a.commands.library.query = "user", "all", ""
		}
	}
	return v, nil
}

func definitionDiagnosticOffset(text string, issue definitionIssue) int {
	if raw, ok := strings.CutPrefix(issue.Location, "source:"); ok {
		if offset, err := strconv.Atoi(raw); err == nil {
			return max(0, min(len(text), offset))
		}
	}
	positions, err := definitionJSONPositions(text)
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
