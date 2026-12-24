package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commanddefs"
	"xggit/internal/feature"
	"xggit/internal/operation"
	"xggit/internal/readingcontrol"
)

func definitionCommandDefinitions() []commandDefinition {
	str := func(n, t string, required bool) feature.Parameter {
		return feature.Parameter{Name: n, Title: t, Type: "string", Required: required}
	}
	choice := func(n, t string, values ...string) feature.Parameter {
		return feature.Parameter{Name: n, Title: t, Type: "string", Required: true, Enum: values}
	}
	fields := feature.Parameter{Name: "fields", Title: "编辑字段", Type: "object[]", Fields: []feature.Parameter{str("name", "字段", true), str("value", "草稿值", true)}}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, args ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: "commands.definition." + id, Title: title, Parameters: args}, action: "command-definition"}
	}
	target := str("target", "用户定义 ID", true)
	token := str("projectionToken", "定义草稿版本", false)
	return []commandDefinition{
		def("new", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "新建用户命令", choice("kind", "定义类型", "preset", "composite")),
		def("edit", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "编辑或复制命令", str("target", "命令 ID", true), choice("mode", "编辑方式", "edit", "copy")),
		def("draft", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "编辑定义草稿", target, fields, token),
		def("editor", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "操作定义编辑器", target, choice("mode", "编辑器操作", "format", "fold-all", "unfold-all", "toggle-fold", "insert", "find", "focus", "reveal"), str("source", "模板命令 ID", false), str("line", "行号", false), str("query", "查找文本", false), token),
		def("input", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "编辑命令输入", target, choice("mode", "输入操作", "add", "remove", "edit"), str("input", "输入 ID", false), fields, token),
		def("step", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "编辑命令步骤", target, choice("mode", "步骤操作", "add", "remove", "move", "select", "edit"), str("step", "步骤 ID", false), str("direction", "移动方向", false), fields, token),
		def("binding", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "编辑参数绑定", target, choice("mode", "绑定操作", "add", "remove", "edit"), str("step", "步骤 ID", true), str("binding", "绑定 ID", false), fields, token),
		def("validate", handleQueryCommandsDefinitionValidate, feature.AdmitForeground, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "校验用户命令", str("target", "用户定义 ID", false)),
		def("save", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "保存用户命令", target, token),
		def("discard", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "丢弃定义草稿", target, token),
		def("archive", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateDefinitions, feature.ResultDefinitions), "归档或恢复定义", target, choice("mode", "定义操作", "archive", "restore"), str("revision", "定义修订", true)),
	}
}
func definitionCommand(id string) bool {
	switch id {
	case "commands.definition.archive", "commands.definition.binding", "commands.definition.discard", "commands.definition.draft", "commands.definition.edit", "commands.definition.editor", "commands.definition.input", "commands.definition.new", "commands.definition.save", "commands.definition.step":
		return true
	}
	return false
}
func (r *definitionRuntime) rawRecords() []json.RawMessage {
	out := make([]json.RawMessage, len(r.entries))
	for i, e := range r.entries {
		out[i] = slices.Clone(e.raw)
	}
	return out
}
func definitionAux(records []json.RawMessage, d *definitionDraft, editing string, open bool, session uint64) *feature.PanelSummary {
	id := editing
	if d != nil {
		id = d.ID
	}
	return &feature.PanelSummary{Panel: "command-library", Session: session, CommandID: id, Visible: open, Selected: editing, Key: cmdkernel.Key(struct {
		Records []json.RawMessage
		Draft   *definitionDraft
	}{records, d}), Count: len(records)}
}
func editDefinitionFields(fields []cmdexec.FormField, allowed map[string]*string) error {
	if len(fields) == 0 {
		return fmt.Errorf("请提供编辑字段")
	}
	seen := map[string]bool{}
	for _, f := range fields {
		p := allowed[f.Name]
		if p == nil || seen[f.Name] {
			return fmt.Errorf("未知或重复的定义字段：%s", f.Name)
		}
		seen[f.Name] = true
		*p = f.Value
	}
	return nil
}
func newDefinitionStep() definitionStepDraft {
	return definitionStepDraft{ID: operation.Token(), Command: "ui.state", Version: "1", Arguments: "{}", Bindings: []definitionBindingDraft{}}
}
func (a *App) resolveDefinition(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	r := &a.commands.definitions
	p := &a.commands.library
	beforeRecords := r.rawRecords()
	current := r.drafts[args.Target]
	if args.ProjectionToken != "" && (current == nil || args.ProjectionToken != a.definitionDraftToken(current)) {
		return nil, fmt.Errorf("定义草稿已变化，请重新查询")
	}
	v := &auxiliaryIntent{kind: "definition.draft.applied", swap: func() {}}
	if (id == "commands.definition.input" || id == "commands.definition.step" || id == "commands.definition.binding") && args.Mode != "edit" && len(args.Fields) > 0 {
		return nil, fmt.Errorf("此操作不接受编辑字段")
	}
	if id == "commands.definition.step" && args.Mode != "move" && args.Direction != "" {
		return nil, fmt.Errorf("移动方向仅适用于步骤移动")
	}
	if id == "commands.definition.new" || id == "commands.definition.edit" {
		var next *definitionDraft
		if id == "commands.definition.new" {
			step := newDefinitionStep()
			next = &definitionDraft{ID: "user." + operation.Token(), Name: a.tr("未命名命令"), Kind: args.Kind, Steps: []definitionStepDraft{step}, Inputs: []definitionInputDraft{}, SelectedStep: step.ID}
		} else {
			if existing := r.drafts[args.Target]; existing != nil {
				next = cloneDefinitionDraft(existing)
			} else if e := r.entry(args.Target); e != nil {
				if e.record == nil {
					return nil, fmt.Errorf("此定义格式不可编辑，原数据已保留")
				}
				if e.record.Archived && args.Mode == "edit" {
					return nil, fmt.Errorf("请先恢复归档定义")
				}
				next = draftFromDefinition(e.record)
			} else if d, ok := findCommand(args.Target); ok && args.Mode == "copy" {
				step := newDefinitionStep()
				step.Command = d.ID
				step.Version = strconv.Itoa(commandDefinitionInfo(d).Version)
				if a.commands.panel.id == d.ID {
					if raw := a.panelCommandArguments(d.UICommandSpec); len(raw) > 0 {
						var fields map[string]json.RawMessage
						if json.Unmarshal(raw, &fields) == nil {
							delete(fields, "projectionToken")
							delete(fields, "selectionToken")
							body, _ := json.Marshal(fields)
							step.Arguments = string(body)
						}
					}
				}
				next = &definitionDraft{ID: "user." + operation.Token(), Name: a.tr(d.Title), Kind: "preset", Steps: []definitionStepDraft{step}, Inputs: []definitionInputDraft{}, SelectedStep: step.ID}
			} else {
				return nil, fmt.Errorf("定义不存在或内置命令不可编辑")
			}
			if args.Mode == "copy" {
				next.ID = "user." + operation.Token()
				next.Name += " · 副本"
				if next.Source != nil {
					var doc definitionSourceDocument
					_, syntaxErr := definitionJSONPositions(*next.Source)
					if syntaxErr == nil && strictDefinitionJSON([]byte(*next.Source), &doc) == nil {
						doc.Name = next.Name
						doc.Shortcut = ""
						if raw, err := json.MarshalIndent(doc, "", "  "); err == nil {
							source := string(raw)
							next.Source = &source
						}
					}
				}
				next.BaseRevision = 0
				next.BaseKey = ""
				next.epoch = 0
			}
		}
		if r.drafts[next.ID] == nil && len(r.drafts) >= definitionDraftLimit {
			return nil, fmt.Errorf("定义草稿超过 32 项")
		}
		if !validDefinitionDraft(next) {
			return nil, fmt.Errorf("定义草稿超过保存预算")
		}
		feature.PanelFact.Set(&v.before, definitionAux(beforeRecords, r.drafts[r.editing], r.editing, p.open, p.panelSession))
		feature.PanelFact.Set(&v.after, definitionAux(beforeRecords, next, next.ID, true, p.panelSession))
		if !p.open {
			feature.PanelFact.In(v.after).Session++
		}
		v.changed = !p.open || r.editing != next.ID || !reflect.DeepEqual(r.drafts[next.ID], next)
		v.kind = "definition.draft.opened"
		v.swap = func() {
			if r.drafts == nil {
				r.drafts = map[string]*definitionDraft{}
			}
			next.epoch++
			r.drafts[next.ID] = next
			r.editing = next.ID
			p.panelSession = feature.PanelFact.In(v.after).Session
			p.listVersion++
			p.detailsVersion++
			p.open = true
			p.selected = next.ID
			p.query, p.kind, p.source = "", "all", "user"
			p.revision++
		}
		return v, nil
	}
	if id == "commands.definition.archive" {
		e := r.entry(args.Target)
		if e == nil || e.record == nil {
			return nil, fmt.Errorf("用户定义不存在")
		}
		revision, err := strconv.ParseUint(args.Revision, 10, 64)
		if err != nil || revision != e.record.Revision {
			return nil, fmt.Errorf("定义修订已变化，请重新查询")
		}
		archive := args.Mode == "archive"
		if archive && len(r.usedBy(e.id)) > 0 {
			return nil, fmt.Errorf("定义仍被其它命令引用，请先调整使用方")
		}
		next := cloneUserDefinition(e.record)
		next.Archived = archive
		if issues := validateDefinitionShortcut(next, definitionCatalog(r.entries)); len(issues) > 0 {
			return nil, fmt.Errorf("%s", issues[0].Message)
		}
		if archive == e.record.Archived {
			v.changed = false
			return v, nil
		}
		next.Revision++
		raw, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		records := beforeRecords
		for i, item := range r.entries {
			if item.id == e.id {
				records[i] = raw
			}
		}
		return a.definitionSaveIntent(records, nil, "definition.archived", e.id), nil
	}
	if current == nil {
		return nil, fmt.Errorf("定义草稿不存在")
	}
	if id == "commands.definition.editor" {
		return a.resolveDefinitionEditor(current, args)
	}
	next := cloneDefinitionDraft(current)
	if id == "commands.definition.save" {
		if r.store == nil {
			return nil, fmt.Errorf("用户定义存储不可用，草稿已保留")
		}
		e := r.entry(current.ID)
		if e != nil && (e.record == nil || current.BaseRevision != e.record.Revision || current.BaseKey != cmdkernel.Key(e.record)) || e == nil && current.BaseRevision != 0 {
			return nil, fmt.Errorf("已保存定义已变化，草稿未覆盖")
		}
		value, issues := a.checkDefinitionDraft(next)
		if len(issues) > 0 {
			return nil, fmt.Errorf("定义校验失败：%s", issues[0].Message)
		}
		if e != nil && !a.definitionDirty(next) {
			v.changed = false
			return v, nil
		}
		value.Revision = next.BaseRevision + 1
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		if len(raw) > commanddefs.MaxRecordBytes {
			return nil, fmt.Errorf("定义超过 64 KiB")
		}
		records := beforeRecords
		found := false
		for i, item := range r.entries {
			if item.id == next.ID {
				records[i] = raw
				found = true
			}
		}
		if !found {
			records = append(records, raw)
		}
		next.BaseRevision = value.Revision
		next.BaseKey = cmdkernel.Key(value)
		return a.definitionSaveIntent(records, next, "definition.saved", next.ID), nil
	}
	if id == "commands.definition.discard" {
		feature.PanelFact.Set(&v.before, definitionAux(beforeRecords, current, r.editing, p.open, p.panelSession))
		afterEditing := r.editing
		if afterEditing == current.ID {
			afterEditing = ""
		}
		feature.PanelFact.Set(&v.after, definitionAux(beforeRecords, nil, afterEditing, p.open, p.panelSession))
		feature.PanelFact.In(v.before).CommandID, feature.PanelFact.In(v.after).CommandID = current.ID, current.ID
		v.kind = "definition.draft.discarded"
		v.changed = true
		v.swap = func() {
			delete(r.drafts, current.ID)
			delete(r.texts, current.ID)
			if r.editing == current.ID {
				r.editing = ""
			}
			if r.entry(current.ID) == nil && p.selected == current.ID {
				p.selected = "ui.state"
			}
			p.revision++
		}
		return v, nil
	}
	sourceEditReading := false
	switch id {
	case "commands.definition.draft":
		handled, err := a.prepareDefinitionSourceFields(current, next, args)
		if err != nil {
			return nil, err
		}
		if handled {
			sourceEditReading = len(args.Fields) == 2
			source := *next.Source
			var doc definitionSourceDocument
			if json.Unmarshal([]byte(source), &doc) == nil {
				next.Name, next.Kind = doc.Name, "preset"
				if len(doc.Steps) > 1 {
					next.Kind = "composite"
				}
			}
			break
		}
		if next.Source != nil {
			return nil, fmt.Errorf("请通过 source 编辑 JSON 草稿")
		}
		if err := editDefinitionFields(args.Fields, map[string]*string{"name": &next.Name, "kind": &next.Kind}); err != nil {
			return nil, err
		}
		if next.Kind != "preset" && next.Kind != "composite" {
			return nil, fmt.Errorf("请选择预设或组合")
		}
	case "commands.definition.input":
		if next.Source != nil {
			return nil, fmt.Errorf("请通过 source 编辑 JSON 草稿")
		}
		if args.Mode == "add" {
			next.Inputs = append(next.Inputs, definitionInputDraft{ID: operation.Token(), Type: "string", Required: true})
		} else {
			i := slices.IndexFunc(next.Inputs, func(p definitionInputDraft) bool { return p.ID == args.Input })
			if i < 0 {
				return nil, fmt.Errorf("输入参数不存在")
			}
			if args.Mode == "remove" {
				next.Inputs = slices.Delete(next.Inputs, i, i+1)
			} else if args.Mode == "edit" {
				p := &next.Inputs[i]
				fields := []cmdexec.FormField{}
				seenRequired := false
				for _, f := range args.Fields {
					if f.Name == "required" {
						if seenRequired {
							return nil, fmt.Errorf("重复的定义字段")
						}
						seenRequired = true
						b, e := strconv.ParseBool(f.Value)
						if e != nil {
							return nil, fmt.Errorf("必填需要布尔值")
						}
						p.Required = b
					} else {
						fields = append(fields, f)
					}
				}
				if len(fields) > 0 {
					if err := editDefinitionFields(fields, map[string]*string{"name": &p.Name, "type": &p.Type, "options": &p.Options}); err != nil {
						return nil, err
					}
				}
				if len(args.Fields) == 0 {
					return nil, fmt.Errorf("请提供编辑字段")
				}
			}
		}
	case "commands.definition.step", "commands.definition.binding":
		if next.Source != nil {
			return nil, fmt.Errorf("请通过 source 编辑 JSON 草稿")
		}
		if id == "commands.definition.step" && args.Mode == "add" {
			step := newDefinitionStep()
			next.Steps = append(next.Steps, step)
			next.SelectedStep = step.ID
		} else {
			i := slices.IndexFunc(next.Steps, func(s definitionStepDraft) bool { return s.ID == args.Step })
			if i < 0 {
				return nil, fmt.Errorf("步骤不存在")
			}
			s := &next.Steps[i]
			if id == "commands.definition.binding" {
				if args.Mode == "add" {
					s.Bindings = append(s.Bindings, definitionBindingDraft{ID: operation.Token(), Source: "input"})
				} else {
					j := slices.IndexFunc(s.Bindings, func(b definitionBindingDraft) bool { return b.ID == args.Binding })
					if j < 0 {
						return nil, fmt.Errorf("绑定不存在")
					}
					if args.Mode == "remove" {
						s.Bindings = slices.Delete(s.Bindings, j, j+1)
					} else {
						b := &s.Bindings[j]
						if err := editDefinitionFields(args.Fields, map[string]*string{"argument": &b.Argument, "source": &b.Source, "input": &b.Input, "step": &b.Step, "field": &b.Field}); err != nil {
							return nil, err
						}
					}
				}
			} else {
				switch args.Mode {
				case "remove":
					next.Steps = slices.Delete(next.Steps, i, i+1)
					if next.SelectedStep == args.Step {
						next.SelectedStep = ""
						if len(next.Steps) > 0 {
							next.SelectedStep = next.Steps[min(i, len(next.Steps)-1)].ID
						}
					}
				case "select":
					next.SelectedStep = s.ID
				case "move":
					delta := 0
					if args.Direction == "previous" {
						delta = -1
					}
					if args.Direction == "next" {
						delta = 1
					}
					if delta == 0 {
						return nil, fmt.Errorf("请选择上移或下移")
					}
					j := i + delta
					if j >= 0 && j < len(next.Steps) {
						next.Steps[i], next.Steps[j] = next.Steps[j], next.Steps[i]
					}
				case "edit":
					fields := []cmdexec.FormField{}
					seenRaw := false
					for _, f := range args.Fields {
						if f.Name == "raw" {
							if seenRaw {
								return nil, fmt.Errorf("重复的定义字段")
							}
							seenRaw = true
							b, err := strconv.ParseBool(f.Value)
							if err != nil {
								return nil, fmt.Errorf("显示方式需要布尔值")
							}
							s.Raw = b
						} else {
							fields = append(fields, f)
						}
					}
					if len(args.Fields) == 0 {
						return nil, fmt.Errorf("请提供编辑字段")
					}
					if len(fields) > 0 {
						if err := editDefinitionFields(fields, map[string]*string{"command": &s.Command, "version": &s.Version, "arguments": &s.Arguments}); err != nil {
							return nil, err
						}
					}
				}
			}
		}
	}
	if !validDefinitionDraft(next) {
		return nil, fmt.Errorf("定义草稿超过预算，原内容已保留")
	}
	textChanged := definitionSource(next) != definitionSource(current)
	if textChanged && !sourceEditReading {
		reading := readingcontrol.NewCodeText("definition.json", definitionSource(next)).View(commandReadingValue(next.Reading)).Reading
		next.Reading = cloneCommandReading(&reading)
		if !validDefinitionDraft(next) {
			return nil, fmt.Errorf("定义草稿超过预算，原内容已保留")
		}
	}
	feature.PanelFact.Set(&v.before, definitionAux(beforeRecords, current, r.editing, p.open, p.panelSession))
	feature.PanelFact.Set(&v.after, definitionAux(beforeRecords, next, r.editing, p.open, p.panelSession))
	v.changed = !reflect.DeepEqual(current, next)
	v.swap = func() {
		next.epoch++
		r.drafts[next.ID] = next
		if sourceEditReading || textChanged {
			next.readerEpoch++
			next.bodyReveal = false
			a.definitionText(next)
		}
	}
	return v, nil
}
func (a *App) definitionSaveIntent(records []json.RawMessage, next *definitionDraft, kind, target string) *auxiliaryIntent {
	r := &a.commands.definitions
	p := &a.commands.library
	old := r.rawRecords()
	entries := validateDefinitionCatalog(decodeDefinitionEntries(records))
	key := r.key
	afterDraft := next
	if afterDraft == nil {
		afterDraft = r.drafts[target]
	}
	v := &auxiliaryIntent{kind: kind, changed: true, before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(old, r.drafts[target], r.editing, p.open, p.panelSession))}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(records, afterDraft, r.editing, p.open, p.panelSession))}}}
	feature.PanelFact.In(v.before).CommandID, feature.PanelFact.In(v.after).CommandID = target, target
	v.persist = func() error {
		if r.store == nil {
			return fmt.Errorf("用户定义存储不可用，草稿已保留")
		}
		return r.store.Replace(key, records)
	}
	v.swap = func() {
		r.entries = entries
		_, r.key = r.store.Snapshot()
		if next != nil {
			next.epoch++
			r.drafts[next.ID] = next
		}
		p.revision++
	}
	return v
}
