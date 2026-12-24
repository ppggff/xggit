package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/feature/keyboard"
)

func (a *App) definitionIssueText(message string) string {
	translated := a.tr(message)
	if translated != message {
		return translated
	}
	if prefix, rest, ok := strings.Cut(message, "："); ok {
		if prefix == "缺少参数" {
			return fmt.Sprintf(a.tr("缺少参数：%s"), rest)
		}
		if prefix == "此步骤不支持组合撤销" {
			return fmt.Sprintf(a.tr("此步骤不支持组合撤销：%s"), rest)
		}
		if prefix == "此命令暂不支持组合执行" {
			return fmt.Sprintf(a.tr("此命令暂不支持组合执行：%s"), rest)
		}
		if prefix == "未知参数" {
			return fmt.Sprintf(a.tr("未知参数：%s"), rest)
		}
		if tail := a.tr(rest); tail != rest {
			return prefix + ": " + tail
		}
	}
	return message
}
func (a *App) definitionIssueLocation(location string) string {
	if strings.HasPrefix(location, "steps[") {
		number := strings.TrimSuffix(strings.TrimPrefix(location, "steps["), "]")
		if n, e := strconv.Atoi(number); e == nil {
			return fmt.Sprintf(a.tr("步骤 %d"), n)
		}
	}
	key := map[string]string{"name": "名称", "kind": "类型", "parameters": "输入参数", "steps": "步骤", "dependencies": "引用", "definition": "定义", "revision": "版本"}[location]
	if key != "" {
		return a.tr(key)
	}
	return location
}
func (a *App) definitionIssues(issues []definitionIssue) []definitionIssue {
	out := slices.Clone(issues)
	for i := range out {
		out[i].Message = a.definitionIssueText(out[i].Message)
	}
	return out
}

func (a *App) definitionRunDisabled(d *definitionDraft) string {
	if current := a.commands.definitions.drafts[d.ID]; current != nil {
		d = current
	}
	if e := a.commands.definitions.entry(d.ID); e != nil && e.record != nil && e.record.Archived {
		return a.tr("定义已归档")
	}
	if a.commands.definitions.entry(d.ID) == nil || a.definitionDirty(d) {
		return a.tr("请先保存定义后再运行")
	}
	return a.sequenceDisabled(d.ID)
}
func (a *App) savedDefinitionShortcut(id string) string {
	e := a.commands.definitions.entry(id)
	if e == nil || e.record == nil || e.record.Archived || len(e.issues) > 0 {
		return ""
	}
	chord, _, err := keyboard.ParseChord(e.record.Shortcut)
	if err != nil || chord == "" {
		return ""
	}
	return "⌘⌥⇧" + strings.ToUpper(chord[len(chord)-1:])
}
