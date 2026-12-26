package palette

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commanddefs"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/operation"
	"xggit/internal/readingcontrol"
)

func definitionAux(records []json.RawMessage, d *Draft, editing string, open bool, session uint64) *feature.PanelSummary {
	id := editing
	if d != nil {
		id = d.ID
	}
	return &feature.PanelSummary{Panel: "command-library", Session: session, CommandID: id, Visible: open, Selected: editing, Key: cmdkernel.Key(struct {
		Records []json.RawMessage
		Draft   *Draft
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

func newDefinitionStep() StepDraft {
	return StepDraft{ID: operation.Token(), Command: "ui.state", Version: "1", Arguments: "{}", Bindings: []BindingDraft{}}
}

func (w Window) prepareDefinition(h Host, op action, args Edit) (*Change, error) {
	r := &w.Book
	p := &w.Library
	beforeRecords := r.rawRecords()
	current := r.drafts[args.Target]
	if args.ProjectionToken != "" && (current == nil || args.ProjectionToken != w.DraftToken(current)) {
		return nil, fmt.Errorf("定义草稿已变化，请重新查询")
	}
	v := &Change{kind: "definition.draft.applied"}
	if (op == opInput || op == opStep || op == opBinding) && args.Mode != "edit" && len(args.Fields) > 0 {
		return nil, fmt.Errorf("此操作不接受编辑字段")
	}
	if op == opStep && args.Mode != "move" && args.Direction != "" {
		return nil, fmt.Errorf("移动方向仅适用于步骤移动")
	}
	if op == opNew || op == opEdit {
		var next *Draft
		if op == opNew {
			step := newDefinitionStep()
			next = &Draft{ID: "user." + operation.Token(), Name: w.Text("未命名命令"), Kind: args.Kind, Steps: []StepDraft{step}, Inputs: []InputDraft{}, SelectedStep: step.ID}
		} else {
			if existing := r.drafts[args.Target]; existing != nil {
				next = cloneDraft(existing)
			} else if e := r.entry(args.Target); e != nil {
				if e.Record == nil {
					return nil, fmt.Errorf("此定义格式不可编辑，原数据已保留")
				}
				if e.Record.Archived && args.Mode == "edit" {
					return nil, fmt.Errorf("请先恢复归档定义")
				}
				next = draftFromDefinition(e.Record)
			} else if d, ok := w.Registry.Lookup(args.Target); ok && args.Mode == "copy" {
				step := newDefinitionStep()
				step.Command = args.Target
				step.Version = strconv.Itoa(d.Version)
				if w.Panel.id == args.Target {
					if raw := h.Arguments(args.Target); len(raw) > 0 {
						var fields map[string]json.RawMessage
						if json.Unmarshal(raw, &fields) == nil {
							delete(fields, "projectionToken")
							delete(fields, "selectionToken")
							body, _ := json.Marshal(fields)
							step.Arguments = string(body)
						}
					}
				}
				next = &Draft{ID: "user." + operation.Token(), Name: w.Text(d.Title), Kind: "preset", Steps: []StepDraft{step}, Inputs: []InputDraft{}, SelectedStep: step.ID}
			} else {
				return nil, fmt.Errorf("定义不存在或内置命令不可编辑")
			}
			if args.Mode == "copy" {
				next.ID = "user." + operation.Token()
				next.Name += " · 副本"
				if next.Source != nil {
					var doc definitionSourceDocument
					_, syntaxErr := commandschema.JSONPositions(*next.Source)
					if syntaxErr == nil && commandschema.StrictJSON([]byte(*next.Source), &doc) == nil {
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
		if r.drafts[next.ID] == nil && len(r.drafts) >= draftLimit {
			return nil, fmt.Errorf("定义草稿超过 32 项")
		}
		if !validDraft(next) {
			return nil, fmt.Errorf("定义草稿超过保存预算")
		}
		feature.PanelFact.Set(&v.before, definitionAux(beforeRecords, r.drafts[r.editing], r.editing, p.open, p.panelSession))
		feature.PanelFact.Set(&v.after, definitionAux(beforeRecords, next, next.ID, true, p.panelSession))
		if !p.open {
			feature.PanelFact.In(v.after).Session++
		}
		v.changed = !p.open || r.editing != next.ID || !reflect.DeepEqual(r.drafts[next.ID], next)
		v.kind = "definition.draft.opened"
		v.edit = func(r *Book, p *Library, key string) {

			value := *next
			next := &value
			next.epoch++
			r.put(next)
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
	if op == opArchive {
		e := r.entry(args.Target)
		if e == nil || e.Record == nil {
			return nil, fmt.Errorf("用户定义不存在")
		}
		revision, err := strconv.ParseUint(args.Revision, 10, 64)
		if err != nil || revision != e.Record.Revision {
			return nil, fmt.Errorf("定义修订已变化，请重新查询")
		}
		archive := args.Mode == "archive"
		if archive && len(r.UsedBy(e.ID)) > 0 {
			return nil, fmt.Errorf("定义仍被其它命令引用，请先调整使用方")
		}
		next := commandschema.Clone(e.Record)
		next.Archived = archive
		if issues := commandschema.ValidateShortcut(next, definitionCatalog(r.entries)); len(issues) > 0 {
			return nil, fmt.Errorf("%s", issues[0].Message)
		}
		if archive == e.Record.Archived {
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
			if item.ID == e.ID {
				records[i] = raw
			}
		}
		return w.save(records, nil, "definition.archived", e.ID), nil
	}
	if current == nil {
		return nil, fmt.Errorf("定义草稿不存在")
	}
	if op == opEditor {
		return w.editSource(h, current, args)
	}
	next := cloneDraft(current)
	if op == opSave {
		if !w.Stored {
			return nil, fmt.Errorf("用户定义存储不可用，草稿已保留")
		}
		e := r.entry(current.ID)
		if e != nil && (e.Record == nil || current.BaseRevision != e.Record.Revision || current.BaseKey != cmdkernel.Key(e.Record)) || e == nil && current.BaseRevision != 0 {
			return nil, fmt.Errorf("已保存定义已变化，草稿未覆盖")
		}
		value, issues := w.Book.Check(next, w.Registry)
		if len(issues) > 0 {
			return nil, fmt.Errorf("定义校验失败：%s", issues[0].Message)
		}
		if e != nil && !w.Book.Dirty(next) {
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
			if item.ID == next.ID {
				records[i] = raw
				found = true
			}
		}
		if !found {
			records = append(records, raw)
		}
		next.BaseRevision = value.Revision
		next.BaseKey = cmdkernel.Key(value)
		return w.save(records, next, "definition.saved", next.ID), nil
	}
	if op == opDiscard {
		feature.PanelFact.Set(&v.before, definitionAux(beforeRecords, current, r.editing, p.open, p.panelSession))
		afterEditing := r.editing
		if afterEditing == current.ID {
			afterEditing = ""
		}
		feature.PanelFact.Set(&v.after, definitionAux(beforeRecords, nil, afterEditing, p.open, p.panelSession))
		feature.PanelFact.In(v.before).CommandID, feature.PanelFact.In(v.after).CommandID = current.ID, current.ID
		v.kind = "definition.draft.discarded"
		v.remove = current.ID
		v.changed = true
		v.edit = func(r *Book, p *Library, key string) {
			r.drafts = maps.Clone(r.drafts)
			delete(r.drafts, current.ID)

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
	switch op {
	case opDraft:
		handled, err := prepareSource(h, current, next, args)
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
	case opInput:
		if next.Source != nil {
			return nil, fmt.Errorf("请通过 source 编辑 JSON 草稿")
		}
		if args.Mode == "add" {
			next.Inputs = append(next.Inputs, InputDraft{ID: operation.Token(), Type: "string", Required: true})
		} else {
			i := slices.IndexFunc(next.Inputs, func(p InputDraft) bool { return p.ID == args.Input })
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
	case opStep, opBinding:
		if next.Source != nil {
			return nil, fmt.Errorf("请通过 source 编辑 JSON 草稿")
		}
		if op == opStep && args.Mode == "add" {
			step := newDefinitionStep()
			next.Steps = append(next.Steps, step)
			next.SelectedStep = step.ID
		} else {
			i := slices.IndexFunc(next.Steps, func(s StepDraft) bool { return s.ID == args.Step })
			if i < 0 {
				return nil, fmt.Errorf("步骤不存在")
			}
			s := &next.Steps[i]
			if op == opBinding {
				if args.Mode == "add" {
					s.Bindings = append(s.Bindings, BindingDraft{ID: operation.Token(), Source: "input"})
				} else {
					j := slices.IndexFunc(s.Bindings, func(b BindingDraft) bool { return b.ID == args.Binding })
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
	if !validDraft(next) {
		return nil, fmt.Errorf("定义草稿超过预算，原内容已保留")
	}
	textChanged := Source(next) != Source(current)
	if textChanged && !sourceEditReading {
		reading := readingcontrol.NewCodeText("definition.json", Source(next)).View(ReadingValue(next.Reading)).Reading
		next.Reading = CloneReading(&reading)
		if !validDraft(next) {
			return nil, fmt.Errorf("定义草稿超过预算，原内容已保留")
		}
	}
	feature.PanelFact.Set(&v.before, definitionAux(beforeRecords, current, r.editing, p.open, p.panelSession))
	feature.PanelFact.Set(&v.after, definitionAux(beforeRecords, next, r.editing, p.open, p.panelSession))
	v.changed = !reflect.DeepEqual(current, next)
	if sourceEditReading || textChanged {
		v.update = next.ID
	}
	v.edit = func(r *Book, p *Library, key string) {
		value := *next
		next := &value
		next.epoch++
		if sourceEditReading || textChanged {
			next.readerEpoch++
			next.bodyReveal = false
		}
		r.put(next)
	}
	return v, nil
}

func (w Window) save(records []json.RawMessage, next *Draft, kind, target string) *Change {
	r := &w.Book
	p := &w.Library
	old := r.rawRecords()
	entries := validateDefinitionCatalog(decodeDefinitionEntries(records), w.Registry)
	key := r.key
	afterDraft := next
	if afterDraft == nil {
		afterDraft = r.drafts[target]
	}
	v := &Change{kind: kind, changed: true, before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(old, r.drafts[target], r.editing, p.open, p.panelSession))}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(definitionAux(records, afterDraft, r.editing, p.open, p.panelSession))}}}
	feature.PanelFact.In(v.before).CommandID, feature.PanelFact.In(v.after).CommandID = target, target
	v.write = &replacement{key: key, records: records}
	v.edit = func(r *Book, p *Library, key string) {
		r.entries = entries
		r.key = key
		if next != nil {
			value := *next
			next := &value
			next.epoch++
			r.put(next)
		}
		p.revision++
	}
	return v
}

// put receives a prepared draft. Even when it equals a prior draft, an
// accepted replacement is a distinct target for native source callbacks.
func (b *Book) put(d *Draft) {
	b.drafts = maps.Clone(b.drafts)
	if b.drafts == nil {
		b.drafts = map[string]*Draft{}
	}
	next := *d
	next.stamp = new(byte)
	b.drafts[d.ID] = &next
}
