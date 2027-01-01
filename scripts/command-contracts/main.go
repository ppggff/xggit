// command-contracts renders the live registry's contracts without starting an app,
// installing a snapshot, reading user settings, or creating a user command root.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/app"
	"xggit/internal/commandaudit"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/feature/discussion"
)

func main() {
	root := flag.String("root", ".", "repository root")
	write := flag.Bool("write", false, "write the generated current contract document")
	flag.Parse()
	data, err := render(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	path := filepath.Join(*root, "docs/command-contracts.md")
	if *write {
		err = os.WriteFile(path, data, 0644)
	} else {
		var saved []byte
		saved, err = os.ReadFile(path)
		if err == nil && !bytes.Equal(saved, data) {
			err = fmt.Errorf("command contract documentation is stale; run ./scripts/go.sh run ./scripts/command-contracts -write")
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("registered command contracts and documentation agree")
}
func cell(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "|", "\\|"), "\n", "<br>")
}
func row(out *strings.Builder, values ...string) {
	out.WriteString("| ")
	for i, v := range values {
		if i > 0 {
			out.WriteString(" | ")
		}
		out.WriteString(cell(v))
	}
	out.WriteString(" |\n")
}
func render(root string) ([]byte, error) {
	report, err := commandaudit.Scan(root)
	if err != nil {
		return nil, err
	}
	if len(report.Violations) > 0 {
		return nil, fmt.Errorf("structural command contract violations: %s", strings.Join(report.Violations, "; "))
	}
	// The zero Core is used only for its read-only capability projection. It has
	// no native services, settings, repository, task, restore or execution setup.
	specs := (&app.App{}).UICommands()
	byID := map[string]app.UICommandSpec{}
	states := map[string]feature.StateContract{}
	type lifecycle struct{ Tasks, Notification string }
	results := map[string]lifecycle{}
	for _, spec := range specs {
		byID[spec.ID] = spec
		c := spec.Definition.Contract
		states[c.State.ID] = c.State
		description := lifecycle{c.Result.Tasks, c.Result.Notification}
		if prev, ok := results[c.Result.ID]; ok && prev != description {
			return nil, fmt.Errorf("conflicting result lifecycle: %s", c.Result.ID)
		}
		results[c.Result.ID] = description
		for _, s := range c.Ancillary {
			states[s.ID] = s
		}
	}
	if len(byID) != len(report.Commands) {
		return nil, fmt.Errorf("source/registry command count differs")
	}
	var out strings.Builder
	out.WriteString("# 当前命令注册合同（自动生成）\n\n清单对照各功能的声明与运行时登记生成。运行 `./scripts/go.sh run ./scripts/command-contracts -write` 更新，省略 `-write` 检查差异。新增交互时同步更新[功能状态约定](feature-state-contract.md)。\n\n")
	out.WriteString("查询只读取已有数据，不改变业务状态。操作沿原请求、目标和任务发布回执。合同说明允许的变更，实际结果以回执和结束状态为准。附带状态由该次执行协调。恢复时不重放操作。\n\n## 稳定声明与路线\n\n组合的成功步骤都提供 `requestId`、`commandId`、`status`。下表列出其余可能产生的值，是否存在取决于本次实际结果。`page`、`repository` 来自确认的目标或到达页，`commit` 只表示提交，`path` 是仓库内路径。子组合使用自己的执行身份和末步的业务输出。缺少显式引用的结果会在消费前停止。组合只运行允许参与的步骤。组撤销还要求同一仓库和有效的逆向条件，查询不产生逆向记录。\n\n")
	row(&out, "ID", "正式处理器", "目标准入", "逆向", "可用策略", "主要状态", "实际结果", "组合执行", "组合条件输出")
	row(&out, "---", "---", "---", "---", "---", "---", "---", "---", "---")
	for _, c := range report.Commands {
		spec, ok := byID[c.ID]
		if !ok {
			return nil, fmt.Errorf("missing live declaration: %s", c.ID)
		}
		v := spec.Definition.Contract
		if c.Availability != v.Availability || c.State != v.State.ID || c.Result != v.Result.ID {
			return nil, fmt.Errorf("source/live contract differs: %s", c.ID)
		}
		use := "普通步骤"
		switch {
		case spec.Definition.Kind == "query":
			use = "只读，可入组"
		case spec.Participation == feature.Standalone:
			use = "仅单独执行"
		case spec.Participation == feature.Grouped:
			use = "可按条件组撤销"
		}
		row(&out, c.ID, c.Handler, c.Admission, c.Undo, v.Availability, v.State.ID, v.Result.ID, use, strings.Join((spec.StepOutputs&^commandschema.Envelope).Names(), ", "))
	}
	writeDiscussion(&out, specs)
	out.WriteString("\n## 状态、默认与保存恢复\n\n")
	row(&out, "合同", "归属", "查询字段", "默认", "保存", "保存失败", "恢复")
	row(&out, "---", "---", "---", "---", "---", "---", "---")
	ids := make([]string, 0, len(states))
	for id := range states {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		s := states[id]
		row(&out, id, strings.Join(s.Owners, ", "), strings.Join(s.Fields, ", "), s.Default, s.Save, s.SaveFailure, s.Restore)
	}
	out.WriteString("\n## 实际效果、任务与通知\n\n按命令和完整名称核对发布权限。附带效果标出来源，带“提交后”的仅在主操作已有提交时允许。来自快速跳转的执行还可收起本次来源面板。只读查询没有业务回执或任务。`read` 可以丢弃取消后的读取结果，`transaction` 要等到验证或回滚完成。空的任务栏允许同步完成，不表示命令不需要窗口。\n\n")
	row(&out, "命令", "直接效果", "附带效果与来源", "允许任务策略")
	row(&out, "---", "---", "---", "---")
	for _, c := range report.Commands {
		r := byID[c.ID].Definition.Contract.Result
		var related []string
		for _, item := range r.Related() {
			timing := ""
			if item.AfterCommit {
				timing = "，提交后"
			}
			related = append(related, item.Effect+"（"+item.Source+timing+"）")
		}
		row(&out, c.ID, strings.Join(r.Effects, ", "), strings.Join(related, ", "), strings.Join(r.TaskPolicies, ", "))
	}
	out.WriteString("\n### 结果类型与生命周期\n\n")
	row(&out, "结果类型", "任务归属与取消", "结果通知")
	row(&out, "---", "---", "---")
	ids = ids[:0]
	for id := range results {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		r := results[id]
		row(&out, id, r.Tasks, r.Notification)
	}
	out.WriteString("\n用户预设和组合命令使用 `user-sequence-plan`、`command-definitions` 与 `compiled-sequence`。组合执行协调已经编译的计划，各步骤遵循自己的合同，保留实际完成的进度。源文本、已保存定义、运行计划和原生输入状态相互独立。恢复时不继续执行组合。\n")
	return []byte(out.String()), nil
}

func writeDiscussion(out *strings.Builder, specs []app.UICommandSpec) {
	out.WriteString("\n## 协作操作的请求与授权\n\n字段旁的星号表示无条件必填。带 † 的字段只在本机或已核验的 CLI 发布路径可用，外部协作端点拒绝这些字段。授权列列出外部协作需要的权限，实际执行仍检查角色、归属、版本和授权。发布通道还要核对命令与完整输入。标有「意图」的键可由控件或组合步骤在执行时提供，直接写入须显式给键；同一次重试沿用原值。条件按最终选项求值，尚未解析的绑定留到执行前检查。\n\n")
	row(out, "命令", "外部权限", "CLI 发布", "接受的参数", "条件")
	row(out, "---", "---", "---", "---", "---")
	for _, spec := range specs {
		access, publication, local := discussion.RequestAccess(spec.ID)
		if access == "" {
			continue
		}
		channel := ""
		if publication {
			channel = "是"
		}
		var fields, conditions []string
		for _, p := range spec.Parameters {
			field := "`" + p.Name + "`"
			if p.Required {
				field += "\\*"
			}
			if slices.Contains(local, p.Name) {
				field += "†"
			}
			if p.IntentKey {
				field += "（意图）"
			}
			fields = append(fields, field)
			if c, ok := p.Condition(); ok {
				switch {
				case len(c.Alternatives) > 0:
					conditions = append(conditions, p.Name+" 必填，除非已提供 "+strings.Join(c.Alternatives, " 或 "))
				case c.Present:
					constraint := "可用"
					if c.Mandatory {
						constraint = "必填"
					}
					conditions = append(conditions, "仅 "+c.Selector+" 有值时 "+p.Name+" "+constraint)
				default:
					if len(c.Allowed) > 0 {
						conditions = append(conditions, p.Name+" 仅用于 "+c.Selector+" ∈ "+strings.Join(c.Allowed, ", "))
					}
					if len(c.Required) > 0 {
						conditions = append(conditions, p.Name+" 必填于 "+c.Selector+" ∈ "+strings.Join(c.Required, ", "))
					}
				}
			}
		}
		row(out, spec.ID, access, channel, strings.Join(fields, ", "), strings.Join(conditions, "\n"))
	}
}
