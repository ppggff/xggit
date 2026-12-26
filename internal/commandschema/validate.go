package commandschema

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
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
}

// Registry looks up only the schemas actually referenced by a definition.
// Walking a transitive dependency needs membership alone.
type Registry struct {
	Lookup func(string) (Spec, bool)
	Exists func(string) bool
}

// IsResultField admits only stable envelope fields for step bindings.
// Domain data and receipt paths require a separate producer contract.
func IsResultField(name string) bool {
	return slices.Contains([]string{"requestId", "commandId", "status", "actionId", "repository", "page", "commit", "path"}, name)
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

func (r Registry) schema(id string, catalog map[string]*Definition) ([]Parameter, int, bool, bool) {
	if d, ok := r.Lookup(id); ok {
		return d.Parameters, d.Version, true, d.ImplicitPage
	}
	if d := catalog[id]; d != nil && !d.Archived {
		return Parameters(d.Parameters), d.Version, true, false
	}
	return nil, 0, false, false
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

func (r Registry) Validate(d *Definition, catalog map[string]*Definition) []Issue {
	// Inspect only the schemas referenced by this definition. Transitive
	// dependency checks below only need registry membership.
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
	// Share a detached schema only within this validation. Each step has
	// its own arguments, bindings, and required-field checks.
	type stepSchema struct {
		params              []Parameter
		allowed             map[string]Parameter
		version             int
		valid, implicitPage bool
	}
	schemas := map[string]stepSchema{}
	seen := map[string]bool{}
	for i, s := range d.Steps {
		where := fmt.Sprintf("steps[%d]", i+1)
		if !Identity(s.ID, 80) || seen[s.ID] {
			add(where, "步骤身份无效或重复")
		}
		schema, known := schemas[s.Command]
		if !known {
			schema.params, schema.version, schema.valid, schema.implicitPage = r.schema(s.Command, catalog)
			if len(schema.params) > 0 {
				schema.allowed = make(map[string]Parameter, len(schema.params))
				for _, p := range schema.params {
					schema.allowed[p.Name] = p
				}
			}
			if len(d.Steps) > 1 && len(schemas) < Steps {
				schemas[s.Command] = schema
			}
		}
		if !schema.valid {
			add(where, "引用命令不存在、已归档或不可用")
		} else if s.Version != schema.version {
			add(where, "引用命令版本不兼容")
		}
		var literals map[string]json.RawMessage
		if len(s.Arguments) > LiteralBytes || json.Unmarshal(s.Arguments, &literals) != nil || literals == nil {
			add(where, "参数需要不超过 4096 字节的 JSON 对象")
			literals = map[string]json.RawMessage{}
		}
		supplied := map[string]bool{}
		for k, v := range literals {
			p, exists := schema.allowed[k]
			if !exists {
				add(where, "未知参数："+k)
			} else if e := LiteralValue(p, v); e != nil {
				add(where, k+"："+e.Error())
			}
			supplied[k] = true
		}
		if len(s.Bindings) > Bindings {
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
				if !seen[b.Step] || b.Input != "" || !IsResultField(b.Field) {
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
			if p.Required && !supplied[p.Name] && !(p.Name == "page" && schema.implicitPage) {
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
	var walk func(*Definition, int)
	walk = func(v *Definition, depth int) {
		nodes++
		if nodes > 256 || leaves > expandedSteps {
			add("dependencies", "展开后步骤超过预算")
			return
		}
		if depth > Depth {
			add("dependencies", "引用深度超过 8 层")
			return
		}
		if visiting[v.ID] {
			add("dependencies", "定义引用存在循环")
			return
		}
		visiting[v.ID] = true
		for _, s := range v.Steps {
			if nodes > 256 || leaves > expandedSteps {
				break
			}
			if child := catalog[s.Command]; child != nil && !child.Archived {
				if !visiting[child.ID] {
					childIssues := validateShape(child)
					if childIssues != "" {
						add("dependencies", childIssues)
					}
				}
				walk(child, depth+1)
			} else if r.Exists(s.Command) {
				leaves++
				if leaves > expandedSteps {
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
func validateShape(d *Definition) string {
	if d.Version != Version || d.Kind != "preset" && d.Kind != "composite" || len(d.Steps) == 0 || len(d.Steps) > Steps {
		return "引用定义的格式无效"
	}
	return ""
}
