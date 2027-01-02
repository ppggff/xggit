# 讨论、Todo 与诊断

[功能状态约定](../feature-state-contract.md)的分页，写法和共同规则见该页。结构变化时直接改写对应段落。

## 讨论、Todo 与管理面板

| 归属 | 保留与恢复 | 命令与查询 |
| --- | --- | --- |
| 各页的讨论面板 | 初始收起。编辑标识、展开折叠、话题、面板滚动和阅读锚点随原页面保存。切文件按内容锚点选择讨论，工作区历史确认、临时定位和输入法组合不落盘。 | `collaboration.view`、`comment.locate`、`thread.create`、`thread.delete`，查页面 `collaboration` 和 `workingComments` |
| 各 Todo 页的列表 | 各页单独保留选择、筛选、标签、分支、查找和列表位置。新页无选中项，查找默认关闭。分隔位置沿用页种布局。找回位置不重放打开、选中或滚动操作。 | `todo.open`、`todo.item.open`、`collaboration.view`，查页面 `collaboration` 与查找令牌 |
| 目录仓库的事项、评论和草稿 | 由原协作存储按修订保存，窗口重启读取记录。保存失败时本机暂留输入并保留原页。其他仓库来源仍在编辑时禁止迁移同一草稿。 | `todo.list`、`todo.get`、`thread.list`、`thread.get`、`todo.update`、`comment.reply`、`collaboration.draft`、`collaboration.draft.discard`，查顶层 `collaboration` 计数及修订 |
| 应用管理窗口 | 客户端授权沿用协作存储，默认不授予外部写入。管理选择、待恢复请求和一次性显示内容只在本次运行中使用。无新增设置。 | `collaboration.client`、`collaboration.management`、`collaboration.grant`、`collaboration.revoke`，查 `managementRepository`、`managementClient` |

## 提交评论与历史分隔

评论开关和草稿目标属于当前页面，沿用 `collaboration.view`、`collaboration.draft` 及 `ui.state.repositories[].pages[].collaboration` 的 `Open`、`Editing`。短窗口的显示高度由已打开评论和可用区域计算，默认无额外限制，不增加设置或保存字段。换页面、文件或重启按原状态重新计算，不重放编辑或调整尺寸。只有显式拖动沿用 `layout.resize`，偏好值查 `ui.state.layout.historyHeight`。改动导航仍为 `diff.navigate`，工作区徽标的展示后缀不改变菜单目标或排序身份。

## 操作历史、组合 Todo 和诊断

本轮不增加设置项或存档字段。切换页面、仓库、文件及重启沿用原工作区恢复，恢复只安装已有值，不执行筛选按钮、清空、逆向或发布动作。

- 应用操作历史用 `operations.filter`、`operations.select` 和 `operations.clear`，查看 `ui.state.operations` 的 `query`、`scope`、`result`、`visibleCount`、`retainedCount` 及 `token`。清空确认是组件瞬态，默认关闭，仅未筛选的同一版本可确认。明确调用命令仍清空全部记录。当前仓库的 `history.undo`、`history.redo` 沿用 `repositories[].undo`，仅完成后显示原操作回显，视图版本改变即失效。
- 引用属于仓库，列表条件和编辑对象属于 Todo 页。查 `ui.state.repositories[].pages[].collaboration` 的 `Selected`、`Editing`、`Tag`、`Query` 和 `Filter`。选择器是临时菜单，默认关闭，输入和键盘候选不保存。用 `todo.list` 查询候选，用 `todo.update` 添加或保存说明，`todo.get` 查询条目。编辑与草稿仍用 `collaboration.view` 和 `collaboration.draft`，超限阻止保存说明，收起保留草稿。缩窗不改用户保存的分隔偏好。
- 诊断属于应用，`diagnostics.filter`、`diagnostics.filters.clear` 和 `diagnostics.section` 对应 `ui.state.diagnostics` 的 `query`、`kind`、`level`、`visibleCount` 和 `detail.section`。分区查找仍经 `reader.control` 或 `diagnostics.find`，检查 `detail.find.error`。文件和命令输出共用显示逻辑，保持原正文阅读状态，紧凑布局和错误文案随当前视图计算。

## 评论界面语言

评论面板、行内讨论、工作区历史和 Todo 中的讨论界面使用应用语言设置。旧设置无语言值时按原默认值显示中文，使用 `settings.edit` 修改 `language` 后由 `settings.apply` 保存。切换仓库、页面或文件及重启均从当前应用语言生成文案。`ui.state.layout.language` 返回生效语言。

语言切换保留原讨论、作者、草稿、来源锚点和阅读位置。评论操作沿用 `collaboration.view`、`thread.create`、`comment.reply`、`comment.edit`、`comment.retract`、`comment.restore`、`thread.resolve`、`thread.reopen`、`thread.delete` 和 `comment.locate`。讨论开关和阅读位置仍从 `ui.state.repositories[].pages[].collaboration` 查询，工作区历史仍使用 `workingComments`。恢复按保存的页面状态重新投影。

前台执行 `workspace.open` 默认复用同工作树的工作区页。执行 `comment.locate` 默认复用已显示对应提交、比较或行内 Diff 的页面并定位讨论。未命中时沿用建页流程。标签、文件、讨论展开和选区属于页面，切页和重启按工作区快照恢复，不重放定位，无新增偏好。查询 `ui.state.repositories[].pages[]` 的 `id`、`active`、`worktree`、`scope`、`file`、`comparison`、`collaboration` 和 `reading`。

行内讨论的高度、留白、缩进和回复线由已挂载的讨论内容及可用宽度计算，无设置项或持久字段。折叠仍通过 `collaboration.view` 的 `expand` 和 `collapse` 操作，沿用页面 `collaboration` 的展开、折叠和阅读位置。切换文件、页面或重启时安装已保存的讨论状态，再测量布局。
