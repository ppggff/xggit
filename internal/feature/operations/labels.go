package operations

// Text translates a message key.
type Text = func(key string) string

var kinds = map[string]string{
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

// Kind names an operation for the user.
func Kind(kind string, text Text) string { return named(kinds, kind, text) }

func named(names map[string]string, id string, text Text) string {
	if name := names[id]; name != "" {
		return text(name)
	}
	return id
}

var statuses = map[string]string{"running": "进行中", "succeeded": "已完成", "partial": "部分完成", "failed": "失败", "canceled": "已取消", "interrupted": "中断"}

// Status names what became of an operation.
func Status(status string, text Text) string { return named(statuses, status, text) }

var tasks = map[string]string{
	"configure-files": "读取全部文件路径", "load-version-files": "加载版本文件候选", "open-fixed-file-page": "打开选中的版本文件",
	"probe-git": "探测 Git", "open-repository": "打开仓库", "locate-commit": "定位提交", "load-history": "加载提交历史", "load-commit": "读取提交详情", "load-file": "读取文件", "load-tree": "读取文件树", "load-directory": "读取目录", "load-blame": "读取 Blame", "load-submodules": "读取子模块", "load-ref-scope": "读取引用范围", "search-code": "搜索代码", "restore-page": "恢复页面", "export-file": "导出文件",
}

// Task names the work of an operation, or of a record in the logs.
func Task(kind string, text Text) string { return named(tasks, kind, text) }

var outcomes = map[string]string{"ok": "已完成", "canceled": "已取消", "timeout": "读取超时", "running": "进行中"}

// Outcome names how the work ended.
func Outcome(result string, text Text) string { return named(outcomes, result, text) }
