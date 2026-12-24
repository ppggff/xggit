package app

import (
	"encoding/json"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

type operationView struct {
	inverseNotice, inverseToken string
	open                        bool
	filter, expanded            string
	result                      string
	repoOnly                    bool
	position                    stdwidgets.ListPosition
	session, readingVersion     uint64
	readingScene                string
	entriesStore                *operation.Store
	entries                     []operation.Record
	revision                    uint64
}

var actionLabels = map[string]string{
	"command-sequence":   "组合命令",
	"command-definition": "用户命令定义",
	"command-library":    "命令库",
	"open-message":       "完整提交信息",
	"operations-control": "操作历史控制",
	"repository-draft":   "编辑打开仓库草稿", "theme-draft": "编辑主题草稿",
	"command-form": "编辑命令表单", "close-panel": "关闭辅助面板",
	"favorite-move": "调整收藏顺序", "search-record": "管理搜索记录", "sidebar-settings": "设置侧栏表现",
	"graph-fold":      "折叠或展开历史图",
	"retry-directory": "重试目录",
	"filter-files":    "过滤文件路径",
	"search-files":    "切换文件路径范围",
	"version-files":   "版本文件",
	"diagnostics":     "诊断操作",
	"cancel-update":   "取消更新任务", "reveal-recovery": "打开恢复工具位置",
	"cancel-read":  "取消读取",
	"settings":     "设置",
	"check-update": "检查更新", "install-update": "安装更新",
	"restart": "重启应用", "load-history": "加载历史",
	"undo": "撤销", "redo": "重做", "open-repository": "打开仓库", "close-repository": "关闭仓库", "switch-repository": "切换仓库", "switch-page": "切换页面", "switch-worktree": "切换工作区", "locate": "定位引用或提交", "select-commit": "选择提交", "compare-commits": "比较提交", "select-file": "查看文件", "search": "执行搜索", "filter": "调整筛选", "scope": "调整引用范围", "favorite": "收藏 / 取消收藏", "favorite-add": "添加收藏", "favorite-remove": "取消收藏", "close-page": "关闭页面", "open-file": "查看文件历史或 Blame", "open-working": "查看未提交", "open-stash": "查看 Stash", "open-tag": "查看标签", "open-submodule": "查看子模块", "export": "导出文件", "navigate-history": "前进 / 后退", "replay-search": "重放搜索", "new-search-tab": "打开搜索结果页", "new-revision-tab": "打开提交选集页", "refresh": "刷新页面",
	"navigate-branch": "定位分支", "navigate-remote": "定位远程分支", "navigate-tag": "定位标签", "navigate-commit": "定位提交", "navigate-repo": "切换仓库", "navigate-page": "切换页面", "navigate-file": "查看文件历史", "navigate-blame": "查看 Blame", "navigate-worktree": "切换工作区",
}

func actionLabel(kind, locale string) string {
	if text := actionLabels[kind]; text != "" {
		return localize(locale, text)
	}
	return kind
}
func actionStatus(status, locale string) string {
	labels := map[string]string{"running": "进行中", "succeeded": "已完成", "partial": "部分完成", "failed": "失败", "canceled": "已取消", "interrupted": "中断"}
	if label := labels[status]; label != "" {
		return localize(locale, label)
	}
	return status
}
func (a *App) visibleOperations() []operation.Record {
	var out []operation.Record
	needle := strings.ToLower(strings.TrimSpace(a.actionView.filter))
	repo := ""
	if s := a.current(); s != nil && s.repo != nil {
		repo = s.repo.Location()
	}
	for i := len(a.actionView.entries) - 1; i >= 0; i-- {
		r := a.actionView.entries[i]
		if result := a.actionView.result; result != "" && result != "全部结果" {
			if result == "仅异常" && r.Status != "failed" && r.Status != "partial" && r.Status != "interrupted" {
				continue
			}
			if result == "正在运行" && r.Status != "running" {
				continue
			}
			if result == "已取消" && r.Status != "canceled" {
				continue
			}
		}
		if a.actionView.repoOnly && r.RepositoryPath != repo {
			continue
		}
		if needle != "" && !strings.Contains(operationFilterText(r, a.prefs.Language), needle) {
			continue
		}
		out = append(out, r)
	}
	return out
}
func operationSummary(data json.RawMessage, locale string) string {
	if len(data) == 0 {
		return localize(locale, "没有状态快照")
	}
	var state operationState
	if json.Unmarshal(data, &state) != nil {
		return localize(locale, "状态快照不可读")
	}
	var lines []string
	if state.Worktree != "" && !state.RepositoryOpen {
		lines = append(lines, localize(locale, "仓库已关闭"))
	}
	if state.Worktree != "" {
		lines = append(lines, state.Worktree)
	}
	if state.Page != nil {
		v := state.Page
		title := localizedPageTitle(pagekind.Kind(v.Kind), v.Title, locale)
		kind := localize(locale, pagekind.Kind(v.Kind).Traits().Name)
		if title != kind {
			title = kind + " · " + title
		}
		lines = append(lines, title)
		if v.Comparison.New != "" && v.Comparison.Old != "" {
			lines = append(lines, gitread.Short(v.Comparison.Old)+" → "+gitread.Short(v.Comparison.New))
		} else if v.Commit != "" {
			lines = append(lines, gitread.Short(v.Commit))
		}
		if v.CurrentPath != "" {
			lines = append(lines, v.CurrentPath)
		}
		if v.Query.Text != "" {
			lines = append(lines, localize(locale, searchKindLabel(v.Query.Kind))+": "+recordedSearchLabel(v.Query))
		}
		for _, f := range v.Query.Filters {
			lines = append(lines, historyFilterLabel(f, locale))
		}
	}
	if len(state.Included) > 0 {
		lines = append(lines, localize(locale, "显示引用：")+strings.Join(state.Included, ", "))
	}
	if len(state.Hidden) > 0 {
		lines = append(lines, localize(locale, "隐藏引用：")+strings.Join(state.Hidden, ", "))
	}
	if !state.Complete {
		lines = append(lines, localize(locale, "此状态仅保存了部分参数"))
	}
	return strings.Join(lines, "\n")
}

// recordedSearchLabel marks a combined condition cut short when it was recorded.
func recordedSearchLabel(q gitread.Query) string {
	if label := q.SearchLabel(); label != "" || q.Text == "" {
		return label
	}
	return "…"
}
func actionTaskLabel(kind, locale string) string {
	if kind == "configure-files" {
		return localize(locale, "读取全部文件路径")
	}
	if kind == "load-version-files" {
		return localize(locale, "加载版本文件候选")
	}
	if kind == "open-fixed-file-page" {
		return localize(locale, "打开选中的版本文件")
	}
	labels := map[string]string{"probe-git": "探测 Git", "open-repository": "打开仓库", "locate-commit": "定位提交", "load-history": "加载提交历史", "load-commit": "读取提交详情", "load-file": "读取文件", "load-tree": "读取文件树", "load-directory": "读取目录", "load-blame": "读取 Blame", "load-submodules": "读取子模块", "load-ref-scope": "读取引用范围", "search-code": "搜索代码", "restore-page": "恢复页面", "export-file": "导出文件"}
	if text := labels[kind]; text != "" {
		return localize(locale, text)
	}
	return kind
}
func actionTaskResult(result, locale string) string {
	switch result {
	case "ok":
		return localize(locale, "已完成")
	case "canceled":
		return localize(locale, "已取消")
	case "timeout":
		return localize(locale, "读取超时")
	case "running":
		return localize(locale, "进行中")
	default:
		return result
	}
}

func operationRecordSummary(r operation.Record, before bool, locale string) string {
	data := r.After
	if before {
		data = r.Before
	}
	if r.Command != nil && r.Command.ID == "favorite.set" {
		var present *bool
		if r.Receipts != nil {
			for _, receipt := range r.Receipts.Items {
				for _, effect := range receipt.Effects {
					if effect.Kind != "favorite.applied" {
						continue
					}
					payload := effect.After
					if before {
						payload = effect.Before
					}
					var target struct {
						Favorite *favoriteSummary `json:"favorite"`
					}
					if json.Unmarshal(payload, &target) == nil && target.Favorite != nil && (present == nil || !before) {
						value := target.Favorite.Present
						present = &value
					}
				}
			}
		}
		if present != nil {
			if *present {
				return localize(locale, "已收藏")
			}
			return localize(locale, "未收藏")
		}
		return operationSummary(data, locale)
	}
	if r.Command == nil && strings.HasPrefix(r.Kind, "favorite") {
		var state operationState
		if json.Unmarshal(data, &state) == nil {
			for _, b := range state.Stars {
				if strings.TrimSpace(b.Target+" "+b.Path) == strings.TrimSpace(r.Target) {
					return localize(locale, "已收藏")
				}
			}
			if state.Complete {
				return localize(locale, "未收藏")
			}
			return localize(locale, "收藏状态未完整保留")
		}
	}
	return operationSummary(data, locale)
}
