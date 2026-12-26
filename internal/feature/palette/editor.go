package palette

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
)

// Explicit editor actions prepare text/reading on a detached editor. Nothing
// reaches the live draft until the existing auxiliary commit accepts it.
func (w Window) editSource(h Host, d *Draft, args Edit) (*Change, error) {
	r := &w.Book
	visible := w.Library.open && w.Library.selected == d.ID && r.editing == d.ID
	if (args.Mode == "find" || args.Mode == "reveal" || args.Mode == "focus") && !visible {
		return nil, fmt.Errorf("请先打开此定义的编辑器")
	}
	if visible {
		if err := h.Capture("definition"); err != nil {
			return nil, err
		}
		w.Book = h.Window().Book
		r = &w.Book
		d = r.drafts[d.ID]
	}
	text := Source(d)
	readingValue := ReadingValue(d.Reading)
	reading := CloneReading(&readingValue)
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
		if err := commandschema.StrictJSON([]byte(text), &doc); err != nil {
			return nil, err
		}
		def, ok := w.Registry.Lookup(args.Source)
		if !ok {
			return nil, fmt.Errorf("模板命令不存在")
		}
		if len(doc.Steps) >= commandschema.Steps {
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
		raw, _ := json.Marshal(params)
		doc.Steps = append(doc.Steps, definitionSourceStep{Command: args.Source, Arguments: raw})
		// Keep explicit step IDs only where the existing document uses them.
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return nil, err
		}
		nextText = string(b)
		focus = w.Library.open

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
		after, err = index.Plan(after, readingcontrol.Request{Mode: mode, Query: args.Query})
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
	next := cloneDraft(d)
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
	next.Reading = CloneReading(&after)
	if !validDraft(next) {
		return nil, fmt.Errorf("定义草稿超过预算，原内容已保留")
	}
	records := r.rawRecords()
	v := &Change{kind: "definition.editor.applied", changed: nextText != text || !reflect.DeepEqual(reading, &after) || focus,
		before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(records, d, r.editing, w.Library.open, w.Library.panelSession))}},
		after:  cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(records, next, r.editing, w.Library.open, w.Library.panelSession))}}}
	v.update = d.ID
	v.find = args.Mode == "find"
	v.edit = func(r *Book, p *Library, key string) {
		value := *next
		next := &value
		next.epoch++
		next.readerEpoch++
		next.bodyReveal = args.Mode == "reveal" || args.Mode == "find"
		if focus {
			next.bodyFocusSerial++
		}
		r.put(next)
		if args.Mode == "insert" {
			r.editing = d.ID
			p.selected = d.ID
			p.source, p.kind, p.query = "user", "all", ""
		}
	}
	return v, nil
}
