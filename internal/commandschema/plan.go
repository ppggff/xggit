package commandschema

import "fmt"

// Compiled holds only the definitions copied for this invocation. It contains
// no live permissions, form values, tasks or handles from the registry.
type Compiled struct {
	required    []requirement
	Definitions map[string]*Definition
	Leaves      int
}

type stepSchema struct {
	Spec
	allowed map[string]Parameter
	valid   bool
}

// An inspection is local to one immutable candidate catalog. It caches only
// declarations, never a dynamic decision about whether an action is available.
type inspection struct {
	Registry
	Compiled
	load    func(string) *Definition
	schemas map[string]stepSchema
	stack   [Depth]string
	nodes   int
}

// Validate and Freeze traverse the same graph. The editor already owns its
// candidate definitions; execution must take one copy of every referenced
// revision before the first command can change the catalog.
func (r Registry) Validate(d *Definition, catalog map[string]*Definition) []Issue {
	c := inspection{Registry: r, Compiled: Compiled{Definitions: catalog}}
	_, issues := c.visit(d, 0)
	return issues
}

func (r Registry) Freeze(id string, fetch func(string) *Definition) (Compiled, []Issue) {
	d := fetch(id)
	if d == nil || d.Archived || d.ID != id {
		return Compiled{}, []Issue{{"definition", "用户定义不可运行，请先校验已保存定义"}}
	}
	snapshot := Copy(d)
	c := inspection{Registry: r, Compiled: Compiled{Definitions: map[string]*Definition{id: snapshot}}, load: fetch}
	_, issues := c.visit(snapshot, 0)
	if len(issues) > 0 {
		return Compiled{}, issues
	}
	return c.Compiled, nil
}

// Return the first irreversible leaf to any enclosing group. Each expansion
// consumes budget even when it references the very same saved definition.
func (c *inspection) visit(d *Definition, depth int) (string, []Issue) {
	c.nodes++
	if c.nodes > 256 {
		return "", []Issue{{"dependencies", "展开后步骤超过预算"}}
	}
	for _, id := range c.stack[:depth] {
		if id == d.ID {
			return "", []Issue{{"dependencies", "定义引用存在循环"}}
		}
	}
	c.stack[depth] = d.ID
	start := c.Leaves
	var dependency []Issue
	var blocked string
	var blockedAt int
	for index, s := range d.Steps {
		if index >= Steps {
			break
		}
		if c.Exists(s.Command) {
			c.Leaves++
			if c.Leaves > expandedSteps {
				return "", []Issue{{"dependencies", "展开后步骤超过 64 项"}}
			}
			continue
		}
		child := c.Definitions[s.Command]
		if depth+1 >= Depth && (child != nil || c.load != nil) {
			return "", []Issue{{"dependencies", "引用深度超过 8 层"}}
		}
		if child == nil && c.load != nil {
			source := c.load(s.Command)
			if source == nil || source.Archived || source.ID != s.Command {
				return "", []Issue{{"dependencies", "引用定义不可用"}}
			}
			child = Copy(source)
			c.Definitions[s.Command] = child
		}
		if child == nil || child.Archived {
			continue
		} // local diagnostic names the step
		first, issues := c.visit(child, depth+1)
		if len(issues) != 0 {
			problem := issues[0]
			if problem.Location == "dependencies" && c.load != nil {
				return "", issues
			}
			if problem.Location != "dependencies" {
				problem.Location = fmt.Sprintf("steps[%d].%s.%s", index+1, child.ID, problem.Location)
			}
			if len(dependency) == 0 {
				dependency = []Issue{problem}
			}
			// Keep counting repeated invalid branches to enforce the same
			// global expansion limit. Do not revisit a spent budget.
			if c.nodes > 256 || c.Leaves > expandedSteps {
				dependency = issues
				break
			}
			continue
		}
		if blocked == "" && first != "" {
			blocked, blockedAt = first, index+1
		}
	}
	// A single ordinary leaf has no sibling to share its schema with.
	// Nested and grouped plans also consult sibling capabilities below.
	if c.schemas == nil && (depth > 0 || len(d.Steps) > 1 || d.Undo == "group") {
		c.schemas = make(map[string]stepSchema)
	}
	issues := c.validateSteps(d, c.Definitions, c.schemas)
	if len(issues) > 0 {
		return "", issues
	}
	if len(dependency) > 0 {
		return "", dependency
	}
	if depth == 0 && d.Undo != "group" {
		return "", nil
	}
	for index, s := range d.Steps {
		if blocked != "" && index+1 >= blockedAt {
			break
		}
		if c.Definitions[s.Command] == nil && !c.schemas[s.Command].Reversible {
			blocked, blockedAt = s.Command, index+1
			break
		}
	}
	if d.Undo == "group" {
		if c.GroupLimit > 0 && c.Leaves-start > c.GroupLimit {
			return "", []Issue{{"undo", fmt.Sprintf("可逆组合最多 %d 个步骤", c.GroupLimit)}}
		}
		if blocked != "" {
			return "", []Issue{{fmt.Sprintf("steps[%d]", blockedAt), "此步骤不支持组合撤销：" + blocked}}
		}
		if problems := c.checkSelectors(d, depth); len(problems) > 0 {
			return "", problems
		}
	}
	return blocked, nil
}
