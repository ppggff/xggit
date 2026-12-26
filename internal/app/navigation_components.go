package app

import (
	"xggit/internal/navigationview"

	"github.com/egoist/mygo/ui"
)

// navigationModel adds the colors, icons and labels that the three components share.
func (a *App) navigationModel(c *ui.Context, values navigationview.Values) navigationview.Snapshot {
	paint := a.paint(c)
	values.Style = navigationview.Style{InputDecorated: paint.Decorated("input.border"), MenuDecorated: paint.Decorated("action.border"), InputBorder: paint.Widget("input.border"), MenuBorder: paint.Widget("action.border"), SidebarBackground: a.colors.Region(c.Theme(), "sidebar"), Highlight: a.colors.Own("search.navigation.text", c.Theme().Text), SelectedHighlight: a.colors.Own("search.navigation.text.selected", c.Theme().AccentText)}
	icons := make([]navigationview.Icon, 0, len(appIcons))
	for name, image := range appIcons {
		color := paint.Control(name)
		icons = append(icons, navigationview.Icon{Name: name, Image: image, Color: color})
	}
	keys := []string{"版本文件", "命令与状态", "关闭版本文件选择", "提交 / 分支 / tag", "版本草稿", "加载版本文件候选", "加载文件", "刷新", "↑↓ 选择 · ↵ 打开文件历史 · Esc 关闭", "↑↓ 选择 · ↵ 打开 Blame · Esc 关闭", "↵ 加载文件 · Esc 关闭", "Esc 关闭", "取消版本文件查询", "筛选文件路径…", "路径 fuzzy 查询", "清除路径查询", "文件跳转方式", "文件历史", "没有匹配的文件路径", "此版本没有文件", "版本文件候选", "仅显示前 50 项", "打开", "快速跳转", "快速跳转输入", "搜索或跳转…", "跳转类型", "恢复全部跳转类型", "/ 选择跳转类型", "筛选跳转类型", "输入类型名称…", "没有匹配的跳转类型", "没有匹配的目标 · 试试其他文字或类型", "跳转候选", "/ 类型 · ↑↓ 选择 · ↵ 打开 · Esc 关闭", "最近", "名称", "侧栏：", "过滤侧栏名称…", "侧边栏过滤", "清除侧栏过滤", "折叠侧栏分组", "展开侧栏分组", "折叠全部分组和目录", "展开全部分组和目录", "默认引用排序", "分支、远程和标签的默认排序；右键分组可单独设置", "侧栏显示", "全部条目／当前历史范围内的引用／手动隐藏的引用；不改变历史范围", "历史范围", "侧栏选项", "侧栏排序与显示；不改变历史范围", "独立分组排序", "此分组使用独立排序，右键修改", "当前工作区或其实际 HEAD 分支；与历史范围勾选无关", "侧栏列表"}
	labels := make(map[string]string, len(keys))
	for _, label := range keys {
		labels[label] = localize(c.Locale(), label)
	}
	return navigationview.New(values, icons, labels)
}

// Embedded native lists can only be released in a frame where their original
// scene is absent, never after building a list that still awaits layout.
func (a *App) releaseAbsentNavigationComponents() {
	if a.navigationUI == nil {
		a.navigationSidebarRows = sidebarFrameRows{}
		return
	}
	owner := a.current()
	if owner == nil || owner.unavailable.Present() || a.sidebarHidden() || a.sidebarScene(owner) != a.navigationSidebarScene {
		for _, prior := range a.sessions.All() {
			a.captureSidebarComponentReading(prior)
		}
		a.navigationUI.Release(a.navigationSidebarScene)
		a.navigationSidebarScene = ""
		a.navigationSidebarRows = sidebarFrameRows{}
	}
	a.releaseVersions()
	if !a.navigator.Open() {
		a.navigationUI.Release(a.navigationNavigatorScene)
		a.navigationNavigatorScene = ""
	}
}
