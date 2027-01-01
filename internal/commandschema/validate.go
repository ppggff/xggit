package commandschema

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
	"xggit/internal/commandjson"
)

// Spec is an owned description of an installed command. It carries no execution
// route, receiver, native object or reference to live application state.
type Spec struct {
	Title        string
	Parameters   []Parameter
	Version      int
	ImplicitPage bool
	Standalone   bool
	Reversible   bool
	Group        GroupCondition
	Outputs      Outputs
	Refine       BindingRule `json:"-"`
}

// Registry exposes only immutable declarations and the configured group limit.
// No dynamic target, permissions or task status become part of the plan.
type Registry struct {
	Lookup     func(string) (Spec, bool)
	Exists     func(string) bool
	GroupLimit int
}

func validName(s string) bool {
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

func (r Registry) schema(id string, catalog map[string]*Definition) (Spec, bool) {
	if d, ok := r.Lookup(id); ok {
		return d, true
	}
	if d := catalog[id]; d != nil && !d.Archived {
		return Spec{Parameters: Parameters(d.Parameters), Version: d.Version, Outputs: r.finalOutputs(d, catalog)}, true
	}
	return Spec{}, false
}

func ValidateShortcut(d *Definition, catalog map[string]*Definition) []Issue {
	chord, _, err := ParseChord(d.Shortcut)
	if err != nil {
		return []Issue{{"shortcut", err.Error()}}
	}
	if chord == "" || d.Archived {
		return nil
	}
	for id, other := range catalog {
		if id == d.ID || other.Archived {
			continue
		}
		existing, _, err := ParseChord(other.Shortcut)
		if err == nil && existing == chord {
			return []Issue{{"shortcut", "快捷键已被其它定义使用"}}
		}
	}
	return nil
}

func (r Registry) validateSteps(d *Definition, catalog map[string]*Definition, schemas map[string]stepSchema) []Issue {
	// The same call-local schema cache is shared by all dependencies.
	issues := ValidateShortcut(d, catalog)
	if d.Undo != "" && d.Undo != "group" {
		issues = append(issues, Issue{"undo", "撤销方式只能为空或 group"})
	}
	add := func(where, msg string) {
		if len(issues) < 24 {
			issues = append(issues, Issue{where, msg})
		}
	}
	if d.Version != Version || !UserID(d.ID) {
		add("definition", "定义版本或身份无效")
	}
	if strings.TrimSpace(d.Name) == "" || len(d.Name) > 128 || !utf8.ValidString(d.Name) {
		add("name", "名称不能为空或超过 128 字节")
	}
	if d.Kind != "preset" && d.Kind != "composite" {
		add("kind", "请选择预设或组合")
	}
	if len(d.Steps) == 0 || len(d.Steps) > Steps || d.Kind == "preset" && len(d.Steps) != 1 {
		add("steps", "预设需要一个步骤，组合需要 1 至 32 个步骤")
	}
	inputs := map[string]Input{}
	if len(d.Parameters) > Inputs {
		add("parameters", "输入参数超过 16 项")
	}
	for _, p := range d.Parameters {
		if !validName(p.Name) || inputs[p.Name].Name != "" {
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
	// Steps share parameter declarations but never argument values.
	seen := map[string]Outputs{}
	for i, s := range d.Steps {
		if i >= Steps || len(issues) >= 24 {
			break
		}
		where := fmt.Sprintf("steps[%d]", i+1)
		if !Identity(s.ID, 80) || seen[s.ID] != 0 {
			add(where, "步骤身份无效或重复")
		}
		schema, known := schemas[s.Command]
		if !known {
			schema.Spec, schema.valid = r.schema(s.Command, catalog)
		}
		if len(s.Bindings) > 0 && len(schema.Parameters) > 0 && schema.allowed == nil {
			schema.allowed = make(map[string]Parameter, len(schema.Parameters))
			for _, p := range schema.Parameters {
				schema.allowed[p.Name] = p
			}
			known = false
		}
		if !known && schemas != nil {
			schemas[s.Command] = schema
		}
		if !schema.valid {
			add(where, "引用命令不存在、已归档或不可用")
		} else if s.Version != schema.Version {
			add(where, "引用命令版本不兼容")
		}
		if schema.Standalone {
			add(where, "此命令暂不支持组合执行："+s.Command)
		}
		var literals map[string]json.RawMessage
		if len(s.Arguments) > LiteralBytes {
			add(where, "参数需要不超过 4096 字节的 JSON 对象")
		} else if len(s.Arguments) != 2 || s.Arguments[0] != '{' || s.Arguments[1] != '}' {
			var err error
			literals, err = commandjson.Object(s.Arguments)
			if err != nil {
				add(where, err.Error())
			}
		}
		if k, ok := unknownField(schema.Parameters, literals); ok {
			add(where, "未知参数："+k)
		}
		var bound map[string]bool
		if len(s.Bindings) > 0 && slices.ContainsFunc(schema.Parameters, func(p Parameter) bool { return p.when != nil }) {
			bound = make(map[string]bool, len(s.Bindings))
			for _, b := range s.Bindings {
				bound[b.Argument] = true
			}
		}
		context := choices{raw: literals, bound: bound}
		for _, p := range schema.Parameters {
			if literals[p.Name] == nil && !bound[p.Name] {
				continue
			}
			if p.when != nil {
				if !p.resolve(&context) {
					add(where, "此选项不接受参数："+p.Name)
					continue
				}
			}
			if v := literals[p.Name]; v != nil {
				if e := LiteralValue(p, v); e != nil {
					add(where, p.Name+"："+e.Error())
				}
			}
		}
		supplied := map[string]bool{}
		if len(s.Bindings) > Bindings {
			add(where, "每步绑定超过 16 项")
		}
		for _, b := range s.Bindings {
			target, exists := schema.allowed[b.Argument]
			if target.when != nil {
				target.resolve(&context)
			}
			if !exists || literals[b.Argument] != nil || supplied[b.Argument] {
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
				field := Output(b.Field)
				if seen[b.Step] == 0 || b.Input != "" || field == 0 {
					add(where, "只能绑定前序步骤的稳定结果字段")
				} else if seen[b.Step]&field == 0 {
					add(where, fmt.Sprintf("步骤 %s 不提供 %s，不能绑定到 %s", b.Step, b.Field, b.Argument))
				} else {
					allowed := schema.Sources(target, literals)
					if child := catalog[s.Command]; child != nil && target.Type == "string" && len(target.Enum) == 0 {
						budget := 256
						allowed = r.inputSources(child, b.Argument, catalog, &budget, 1)
					}
					if field&allowed == 0 {
						add(where, fmt.Sprintf("步骤 %s 的 %s 与参数 %s 类型不兼容", b.Step, b.Field, b.Argument))
					}
				}
			default:
				add(where, "请选择输入参数或前序步骤输出")
			}
		}
		for _, p := range schema.Parameters {
			if p.when != nil {
				p.resolve(&context)
			}
			if p.Required && literals[p.Name] == nil && !supplied[p.Name] && !(p.Name == "page" && schema.ImplicitPage) {
				add(where, "缺少参数："+p.Name)
			}
		}
		seen[s.ID] = schema.Outputs | Envelope
	}
	return issues
}
