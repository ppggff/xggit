package app

// These detached labels are only used when drawing the Todo surface.
var englishTodoLabels = func() map[string]string {
	labels := map[string]string{}
	for _, key := range []string{
		"选择 Todo 或评论", "最新正文", "筛选",
		"类型标签", "完成状态", "分支 / Tag",
		"全部引用", "新建 Todo", "Todo 管理",
		"新建组合 Todo", "草稿", "AI 授权",
		"编辑 Todo", "归档 Todo", "恢复 Todo",
		"Todo 列表", "Todo 标题", "事项标题",
		"Todo 正文", "填写事项说明…", "引用说明",
		"填写引用说明…", "讨论草稿", "输入内容…",
		"提及 AI 作者", "%d 条", "完成：%s",
		"类型：%s", "状态：%s", "清除分支筛选：%s",
		"过滤", "搜索 Todo 与评论", "搜索编号、标题、内容、提交…",
		"定位", "定位 Todo 与评论", "在当前列表中定位…",
		"搜索模式 · ", "清除搜索", "%d 处",
		"无匹配", "在当前状态、类型和分支范围内定位", "上一个命中",
		"下一个命中", "搜索", "全部类型",
		"所有 Todo", "组合 Todo", "所有评论",
		"Todo 评论", "提交评论", "比较评论",
		"工作区评论", "Diff 行评论", "仓库评论",
		"未完成", "已完成 / 已解决", "全部状态",
		"已归档", "普通 Todo", "收起",
		"收起并保留草稿 · Esc", "保存", "保存 Todo · ⌘↵",
		"创建 Todo", "创建 Todo · ⌘↵", "最新标题与正文",
		"编辑引用说明", "收起（保留草稿）", "收起（保留草稿） · Esc",
		"发布评论或保存 Todo", "发布评论或保存 Todo · ⌘↵", "保留我的正文，使用最新版本重试",
		"重试保存草稿", "展开评论组件", "收起评论组件",
		"评论", "%s · %d 个话题", "暂无评论", "新建话题", "正在检查分支归属…",
	} {
		labels[key] = localize("en", key)
	}
	return labels
}()
