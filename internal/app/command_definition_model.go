package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

const definitionVersion = 1
const definitionSteps = 32
const definitionInputs = 16
const definitionBindings = 16
const definitionDepth = 8
const definitionExpandedSteps = 64
const definitionLiteralBytes = 4096

// Version is the definition contract; Revision changes on each explicit save.
// References follow the current compatible contract. Executions will freeze
// revisions/dependencies in K4-C, rather than retain pointers to this library.
type userCommandDefinition struct {
	Version    int                   `json:"version"`
	ID         string                `json:"id"`
	Revision   uint64                `json:"revision"`
	Name       string                `json:"name"`
	Kind       string                `json:"kind"`
	Undo       string                `json:"undo,omitempty"`
	Shortcut   string                `json:"shortcut,omitempty"`
	Archived   bool                  `json:"archived,omitempty"`
	Parameters []definitionParameter `json:"parameters,omitempty"`
	Steps      []definitionStep      `json:"steps"`
}
type definitionParameter struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Required bool     `json:"required,omitempty"`
	Enum     []string `json:"enum,omitempty"`
}
type definitionStep struct {
	ID        string              `json:"id"`
	Command   string              `json:"command"`
	Version   int                 `json:"version"`
	Arguments json.RawMessage     `json:"arguments"`
	Bindings  []definitionBinding `json:"bindings,omitempty"`
}
type definitionBinding struct {
	Argument string `json:"argument"`
	Source   string `json:"source"` // input or step; never interpolation/eval/JSONPath.
	Input    string `json:"input,omitempty"`
	Step     string `json:"step,omitempty"`
	Field    string `json:"field,omitempty"`
}
type definitionIssue struct {
	Location string `json:"location"`
	Message  string `json:"message"`
}
type definitionEntry struct {
	id, name, kind string
	record         *userCommandDefinition
	raw            json.RawMessage
	issues         []definitionIssue
}

func strictDefinitionJSON(raw []byte, out any) error {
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
func definitionName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i, r := range s {
		if !(r == '_' || unicode.IsLetter(r) || i > 0 && unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}
func userDefinitionID(s string) bool { return strings.HasPrefix(s, "user.") && undoIdentity(s, 80) }
func decodeDefinitionEntries(raw []json.RawMessage) []definitionEntry {
	out := make([]definitionEntry, 0, len(raw))
	counts := map[string]int{}
	for _, r := range raw {
		var h struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(r, &h)
		counts[h.ID]++
	}
	for i, r := range raw {
		var d userCommandDefinition
		e := definitionEntry{id: fmt.Sprintf("unavailable.%d", i), name: "不可用定义", kind: "preset", raw: bytes.Clone(r)}
		var header struct{ ID, Name, Kind string }
		_ = json.Unmarshal(r, &header)
		if userDefinitionID(header.ID) && counts[header.ID] == 1 {
			e.id = header.ID
		}
		if utf8.ValidString(header.Name) && len(header.Name) <= 128 && strings.TrimSpace(header.Name) != "" {
			e.name = header.Name
		}
		if header.Kind == "composite" {
			e.kind = header.Kind
		}
		if err := strictDefinitionJSON(r, &d); err != nil || d.Version != definitionVersion || d.Revision == 0 || !userDefinitionID(d.ID) || counts[d.ID] != 1 {
			e.issues = []definitionIssue{{"definition", "定义格式、版本或身份不可用；原数据已保留"}}
		} else {
			e.record = &d
			e.name, e.kind = d.Name, d.Kind
		}
		out = append(out, e)
	}
	return out
}
func definitionParameters(parameters []definitionParameter) []feature.Parameter {
	out := make([]feature.Parameter, len(parameters))
	for i, p := range parameters {
		out[i] = feature.Parameter{Name: p.Name, Title: p.Name, Type: p.Type, Required: p.Required, Enum: slices.Clone(p.Enum)}
	}
	return out
}
func definitionCatalog(entries []definitionEntry) map[string]*userCommandDefinition {
	out := map[string]*userCommandDefinition{}
	for _, e := range entries {
		if e.record != nil {
			out[e.id] = e.record
		}
	}
	return out
}
func definitionCommandSchema(id string, catalog map[string]*userCommandDefinition) ([]feature.Parameter, int, bool) {
	if d, ok := findCommand(id); ok {
		return d.Parameters, commandDefinitionInfo(d).Version, true
	}
	if d := catalog[id]; d != nil && !d.Archived {
		return definitionParameters(d.Parameters), d.Version, true
	}
	return nil, 0, false
}
func literalValue(p feature.Parameter, raw json.RawMessage) error {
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
		return literalArguments(p.Fields, row)
	case "object[]":
		var rows []map[string]json.RawMessage
		if json.Unmarshal(raw, &rows) != nil || rows == nil {
			return fmt.Errorf("需要对象数组")
		}
		for _, row := range rows {
			if row == nil {
				return fmt.Errorf("数组项不能为 null")
			}
			if e := literalArguments(p.Fields, row); e != nil {
				return e
			}
		}
	default:
		return fmt.Errorf("不支持的参数类型")
	}
	return nil
}
func literalArguments(parameters []feature.Parameter, fields map[string]json.RawMessage) error {
	allowed := map[string]feature.Parameter{}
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
		if e := literalValue(p, v); e != nil {
			return fmt.Errorf("%s：%w", k, e)
		}
	}
	return nil
}

// Stable result-envelope strings only. Domain outputs require a separate
// producer contract in K4-C; arbitrary result.data or receipt paths are refused.
var definitionResultFields = []string{"requestId", "commandId", "status", "actionId", "repository", "page", "commit", "path"}

func validateDefinition(d *userCommandDefinition, catalog map[string]*userCommandDefinition) []definitionIssue {
	// Inspect only the schemas referenced by this definition. Transitive
	// dependency checks below only need registry membership.
	issues := validateDefinitionShortcut(d, catalog)
	if d.Undo != "" && d.Undo != "group" {
		issues = append(issues, definitionIssue{"undo", "撤销方式只能为空或 group"})
	}
	add := func(where, msg string) {
		if len(issues) < 24 {
			issues = append(issues, definitionIssue{where, msg})
		}
	}
	if d.Version != definitionVersion || !userDefinitionID(d.ID) {
		add("definition", "定义版本或身份无效")
	}
	if strings.TrimSpace(d.Name) == "" || len(d.Name) > 128 || !utf8.ValidString(d.Name) {
		add("name", "名称不能为空或超过 128 字节")
	}
	if d.Kind != "preset" && d.Kind != "composite" {
		add("kind", "请选择预设或组合")
	}
	if len(d.Steps) == 0 || len(d.Steps) > definitionSteps || d.Kind == "preset" && len(d.Steps) != 1 {
		add("steps", "预设需要一个步骤，组合需要 1 至 32 个步骤")
	}
	inputs := map[string]definitionParameter{}
	if len(d.Parameters) > definitionInputs {
		add("parameters", "输入参数超过 16 项")
	}
	for _, p := range d.Parameters {
		if !definitionName(p.Name) || inputs[p.Name].Name != "" {
			add("parameters", "输入参数名称无效或重复")
		}
		if !slices.Contains([]string{"string", "boolean", "string[]"}, p.Type) || len(p.Enum) > 32 || len(p.Enum) > 0 && p.Type != "string" {
			add("parameters", "输入参数类型或选项无效")
		}
		for _, v := range p.Enum {
			if len(v) > 128 || !utf8.ValidString(v) || p.Required && strings.TrimSpace(v) == "" {
				add("parameters", "输入选项过长或无效")
			}
		}
		inputs[p.Name] = p
	}
	// Share a detached schema only within this validation. Each step has
	// its own arguments, bindings, and required-field checks.
	type stepSchema struct {
		params  []feature.Parameter
		allowed map[string]feature.Parameter
		version int
		valid   bool
	}
	schemas := map[string]stepSchema{}
	seen := map[string]bool{}
	for i, s := range d.Steps {
		where := fmt.Sprintf("steps[%d]", i+1)
		if !undoIdentity(s.ID, 80) || seen[s.ID] {
			add(where, "步骤身份无效或重复")
		}
		schema, known := schemas[s.Command]
		if !known {
			schema.params, schema.version, schema.valid = definitionCommandSchema(s.Command, catalog)
			if len(schema.params) > 0 {
				schema.allowed = make(map[string]feature.Parameter, len(schema.params))
				for _, p := range schema.params {
					schema.allowed[p.Name] = p
				}
			}
			if len(d.Steps) > 1 && len(schemas) < definitionSteps {
				schemas[s.Command] = schema
			}
		}
		if !schema.valid {
			add(where, "引用命令不存在、已归档或不可用")
		} else if s.Version != schema.version {
			add(where, "引用命令版本不兼容")
		}
		var literals map[string]json.RawMessage
		if len(s.Arguments) > definitionLiteralBytes || json.Unmarshal(s.Arguments, &literals) != nil || literals == nil {
			add(where, "参数需要不超过 4096 字节的 JSON 对象")
			literals = map[string]json.RawMessage{}
		}
		supplied := map[string]bool{}
		for k, v := range literals {
			p, exists := schema.allowed[k]
			if !exists {
				add(where, "未知参数："+k)
			} else if e := literalValue(p, v); e != nil {
				add(where, k+"："+e.Error())
			}
			supplied[k] = true
		}
		if len(s.Bindings) > definitionBindings {
			add(where, "每步绑定超过 16 项")
		}
		for _, b := range s.Bindings {
			target, exists := schema.allowed[b.Argument]
			if !exists || supplied[b.Argument] {
				add(where, "绑定参数不存在或与固定值/其它绑定重复")
			}
			supplied[b.Argument] = true
			switch b.Source {
			case "input":
				input, found := inputs[b.Input]
				if !found || b.Step != "" || b.Field != "" {
					add(where, "输入绑定无效")
					break
				}
				if input.Type != target.Type || target.Required && !input.Required {
					add(where, "输入绑定类型或必填约束不兼容")
				}
				if len(target.Enum) > 0 {
					if len(input.Enum) == 0 {
						add(where, "输入绑定需要限定允许的选项")
					}
					for _, v := range input.Enum {
						if !slices.Contains(target.Enum, v) {
							add(where, "输入选项与目标参数不兼容")
						}
					}
				}
			case "step":
				if !seen[b.Step] || b.Input != "" || !slices.Contains(definitionResultFields, b.Field) {
					add(where, "只能绑定前序步骤的稳定结果字段")
				}
				if target.Type != "string" || len(target.Enum) > 0 {
					add(where, "步骤结果绑定需要无枚举的文字参数")
				}
			default:
				add(where, "请选择输入参数或前序步骤输出")
			}
		}
		for _, p := range schema.params {
			if p.Required && !supplied[p.Name] && !sequenceContextParameter(s.Command, p.Name) {
				add(where, "缺少参数："+p.Name)
			}
		}
		seen[s.ID] = true
	}
	// Validate dependencies in the same immutable candidate catalog. Expanded
	// leaves/depth are bounded even when many references point to the same item.
	visiting := map[string]bool{}
	leaves := 0
	nodes := 0
	var walk func(*userCommandDefinition, int)
	walk = func(v *userCommandDefinition, depth int) {
		nodes++
		if nodes > 256 || leaves > definitionExpandedSteps {
			add("dependencies", "展开后步骤超过预算")
			return
		}
		if depth > definitionDepth {
			add("dependencies", "引用深度超过 8 层")
			return
		}
		if visiting[v.ID] {
			add("dependencies", "定义引用存在循环")
			return
		}
		visiting[v.ID] = true
		for _, s := range v.Steps {
			if nodes > 256 || leaves > definitionExpandedSteps {
				break
			}
			if child := catalog[s.Command]; child != nil && !child.Archived {
				if !visiting[child.ID] {
					childIssues := validateDefinitionShape(child)
					if childIssues != "" {
						add("dependencies", childIssues)
					}
				}
				walk(child, depth+1)
			} else if builtinCommandExists(s.Command) {
				leaves++
				if leaves > definitionExpandedSteps {
					add("dependencies", "展开后步骤超过 64 项")
					break
				}
			}
		}
		delete(visiting, v.ID)
	}
	walk(d, 1)
	return issues
}

// Shape check is deliberately nonrecursive; the catalog validator below checks
// each dependency's arguments separately and propagates invalid dependencies.
func validateDefinitionShape(d *userCommandDefinition) string {
	if d.Version != definitionVersion || d.Kind != "preset" && d.Kind != "composite" || len(d.Steps) == 0 || len(d.Steps) > definitionSteps {
		return "引用定义的格式无效"
	}
	return ""
}
func validateDefinitionCatalog(entries []definitionEntry) []definitionEntry {
	catalog := definitionCatalog(entries)
	for i := range entries {
		if entries[i].record != nil {
			entries[i].issues = validateDefinition(entries[i].record, catalog)
		}
	}
	for pass := 0; pass < len(entries); pass++ {
		invalid := map[string]bool{}
		for _, e := range entries {
			invalid[e.id] = len(e.issues) > 0 || e.record == nil || e.record.Archived
		}
		changed := false
		for i := range entries {
			if entries[i].record == nil || len(entries[i].issues) > 0 {
				continue
			}
			for _, s := range entries[i].record.Steps {
				if invalid[s.Command] {
					entries[i].issues = []definitionIssue{{"dependencies", "引用定义不可用，请先修正依赖"}}
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	return entries
}

// Sequence adapters bind omitted page arguments to their frozen execution
// context before formal admission; arbitrary user input parameters stay required.
func sequenceContextParameter(id, name string) bool {
	d, ok := findCommand(id)
	return ok && name == "page" && commandNeedsPage(d, cmdexec.Args{})
}
