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
	"xggit/internal/cmdkernel"
	"xggit/internal/commandaudit"
	"xggit/internal/feature"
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
	results := map[string]cmdkernel.ResultContract{}
	for _, spec := range specs {
		byID[spec.ID] = spec
		c := spec.Definition.Contract
		states[c.State.ID] = c.State
		results[c.Result.ID] = c.Result
		for _, s := range c.Ancillary {
			states[s.ID] = s
		}
	}
	if len(byID) != len(report.Commands) {
		return nil, fmt.Errorf("source/registry command count differs")
	}
	var out strings.Builder
	out.WriteString("# 当前命令注册合同（自动生成）\n\n由实际集中声明、正式typed路线、可用策略和状态/结果合同生成；不要手工同步此清单。运行 `./scripts/go.sh run ./scripts/command-contracts -write` 更新，省略 `-write` 检查漂移。新增交互的状态归属、命令和恢复要求见[功能状态约定](feature-state-contract.md)。\n\n")
	out.WriteString("查询只观察已加载投影；操作只沿原正式根、原目标与任务发布实际收据。合同不是成功事实，结果以真实receipt/终态为准。共同附带状态只由受限原执行协调者消费；恢复不重放动作。\n\n## 稳定声明与路线\n\n")
	row(&out, "ID", "正式处理器", "目标准入", "逆向", "可用策略", "主要状态", "实际结果")
	row(&out, "---", "---", "---", "---", "---", "---", "---")
	for _, c := range report.Commands {
		spec, ok := byID[c.ID]
		if !ok {
			return nil, fmt.Errorf("missing live declaration: %s", c.ID)
		}
		v := spec.Definition.Contract
		if c.Availability != v.Availability || c.State != v.State.ID || c.Result != v.Result.ID {
			return nil, fmt.Errorf("source/live contract differs: %s", c.ID)
		}
		row(&out, c.ID, c.Handler, c.Admission, c.Undo, v.Availability, v.State.ID, v.Result.ID)
	}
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
	out.WriteString("\n## 实际效果、任务与通知\n\n命名空间以 `.*` 限定领域，核心在交换模型前校验；保存前的明确预检不发布事实。`read`使用原读取取消合同；`transaction`等实际验证/回滚结算。共同附带效果列在每个操作合同中，不能用于建立新用户根。\n\n")
	row(&out, "合同", "实际效果", "允许任务策略", "任务归属与取消", "结果通知")
	row(&out, "---", "---", "---", "---", "---")
	ids = ids[:0]
	for id := range results {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		r := results[id]
		row(&out, id, strings.Join(r.Effects, ", "), strings.Join(r.TaskPolicies, ", "), r.Tasks, r.Notification)
	}
	out.WriteString("\n用户preset/composite根关联user-sequence-plan、command-definitions与compiled-sequence；只拥有原编译计划sequence屏障，子步骤继续各自注册合同和实际完成前缀。源文本、已保存定义、运行计划及原生输入状态相互独立，恢复不会继续组合。\n")
	return []byte(out.String()), nil
}
