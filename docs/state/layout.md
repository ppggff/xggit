# 布局、侧栏与键盘

[功能状态约定](../feature-state-contract.md)的分页，写法和共同规则见该页。结构变化时直接改写对应段落。

## 界面优化的状态归属

2026-12-22。只有作者头像新增了设置，其余沿用原有命令和存档。以下查询相对 `ui.state`，页面字段位于 `repositories[].pages[]`。恢复时只安装状态，不重放操作。

### 作者头像

来源、文件夹和形状属于应用设置，切换页面、文件和仓库时不变，重启从 `settings.json` 恢复。

| `settings.edit` 字段 | 取值 | 默认 |
| --- | --- | --- |
| `avatarSource` | `none`、`letters`、`local`、`gravatar`、`platform` | `letters` |
| `avatarShape` | `rounded`、`circle` | `rounded` |
| `avatarDirectory` | 本地图片文件夹的绝对路径，来源为 `local` 时使用 | 空 |

用 `settings.apply` 保存后生效，缺省或未知的值按默认处理。`layout.avatarSource` 和 `layout.avatarShape` 返回生效值，草稿从 `inputDrafts.settings` 查询。切换来源保留已填的文件夹。姓名缩写的颜色从当前主题的五个分支图颜色派生，换主题或编辑主题后重新计算，不保存。同一主题下同名作者颜色不变。

图片、作者邮箱对照和读取任务只属于当前运行。`none` 和 `letters` 不启动读取。其余来源只请求阅读位置附近的作者，关闭仓库、切换来源或关闭窗口时取消，读取失败后隔 5 分钟才重试。网络图片缓存在 `avatars/`，找到的保留 30 天，未找到的保留 7 天。

`platform` 支持 github.com、gitlab.com 和域名以 `gitlab.` 开头的自建站点，按仓库的远端地址选择。邮箱只发给该站点，拒绝跳转到其他站点。GitLab 返回的图片地址可能指向 Gravatar，此时按该地址下载。历史摘要只有作者姓名，因此同一页中同名的作者共用一张头像。

### 其他界面

| 界面 | 状态、默认和恢复 | 命令与查询 |
| --- | --- | --- |
| 仓库标签的右键菜单 | 组件的临时状态，不保存。关闭右键点到的仓库，窄窗下拉按钮的右键菜单关闭当前仓库 | `repo.close`，查 `repositories` |
| 搜索模式、条件行 | 模式和条件行显隐属于历史页，随页面恢复 | `history.find`、`layout.panel` 的 `conditions`。查 `historySearch`、`inputDrafts.ConditionsHidden` |
| 提交详情的人员、哈希和父提交 | 布局由当前提交和窗口宽度派生，不保存。展开状态与高度沿用原有恢复 | `layout.panel` 的 `commit-info`，查 `commitInfoOpen`、`commitInfoHeight` |
| 快速跳转的候选行 | 属于当次面板，行数由窗口高度派生，不保存 | `navigation.input`、`navigation.select`，查 `navigator` |
| 历史信息卡、正文浮层 | 组件的临时状态，默认关闭，换行、切页或重启后关闭 | 复制用 `clipboard.copy`，展开详情用 `layout.panel` 的 `commit-info` |
| 文件菜单中的全文和收起上下文 | 属于当前文件的阅读状态，沿用原有恢复 | `diff.expand`，查页面 `reading` |
| 评论区高度 | 由讨论内容派生。少于 128 条评论且没有待恢复的讨论位置时按内容取高，不超过原上限，否则用固定高度 | `layout.panel`，查 `collaboration` |
| 文件树的行数列、树形缩进 | 由当前清单派生，不保存 | `files.layout`、`tree.expand`，查 `filesView`、`expandedDirectories` |
| SSH 端口错误 | 由表单草稿派生，草稿随工作区恢复 | `repo.draft`，查 `inputDrafts.ssh` |
| 诊断控制台的条件 | 属于诊断面板，沿用原有恢复。运行范围单独选择，不计入条件数 | `diagnostics.filter`，查 `diagnostics` |

## 侧栏默认引用排序

默认引用排序属于页面。新页面按名称排序，文件夹优先关闭。切换文件保留当前值，切页和重启直接恢复对应页面的侧栏偏好。单独配置的分组保持覆盖值，恢复跟随时重新使用该页默认值。文件栏偏好独立，不新增应用设置。

菜单和命令面板共用 `sidebar.configure`。表单由宿主提供原页 ID，组排序从目标页的对应组读取。切前台不替换显式目标，关页或同 ID 重开后需重新选择。省略 `group` 时，`sort` 可取 `name` 或 `recent`，`foldersFirst` 为独立布尔值，未指定项保持原值。仍接受 `folders-name` 和 `folders-recent`，显式传入的 `foldersFirst` 优先。读取 `sidebarPreferences.order`、`sidebarPreferences.foldersFirst` 可分别获得两个值，`sidebarPreferences.sort` 继续返回原组合标识。回执中的 `order` 与 `foldersFirst` 对应此次设置的页面默认值或目标分组有效值。

`sidebar.configure` 的 `mode` 候选与侧栏共用 `all`、`references`、`selected`、`hidden`。新页默认 `all`，当前值见 `sidebarPreferences.mode`。选择候选只编辑命令草稿，执行成功才改变本页。切换文件保留，切页和重启恢复对应页，不改变应用设置。

## 子页面布局与紧凑控件

下列入口复用原命令和状态。没有新增设置项或持久化字段。菜单默认收起，布局、截短、筛选外标记与错误提示随当前投影计算。换页、换文件或重启时只安装原有状态，菜单不自动展开，不重放定位、保存、丢弃、授权、复制或重试。表中字段相对 `ui.state`，页面字段位于 `repositories[].pages[]`。

| 界面 | 状态、默认和恢复 | 命令与查询 |
| --- | --- | --- |
| 设置 | 分类、查找与无效原文属于应用的设置草稿。切分类和显露字段不提交，默认无定位请求。切文件不改变草稿，重启由原有偏好及草稿恢复 | `settings.edit` 的 `category` 或 `reveal`，`settings.apply`。查 `settingsForm.category`、`settingsForm.revealedField`、`settingsNumbers`、`inputDrafts.settings` |
| 管理、草稿和授权 | 分区和筛选属于管理面板，草稿与其仓库绑定，授权沿用客户端实际范围。切换选择不修改权限，丢弃确认默认关闭，恢复时按原身份核对目标 | `panel.close`、`collaboration.management`、`collaboration.draft.discard`、`collaboration.client`。查 `managementSection`、`managementRepository`、`managementClient`、`collaboration` |
| 配置、主题和目录 | 目标与查询属于各面板，切换文件不改变表单。显示当前配置清除列表查询，显示当前颜色使用角色 ID 搜索并取消仅已修改。原有目录历史与表单按来源恢复，筛选不选中其他对象 | `catalog.filter`、`catalog.profile.select`、`catalog.profile.draft`、`theme.filter`、`repo.browse`。查 `catalog`、`draftForms`、`inputDrafts.themeEditor`、`repositoryBrowser` |
| 储藏与预览 | 范围、最大化和图片比例归页面，默认未最大化，重置为预览基准 100%。切文件沿用页面阅读选项，目录与跳行依当前文档。换页和重启按对应页面阅读状态恢复 | `comparison.configure`、`layout.detail`、`image.zoom` 的 `reset`、`markdown.toc`、`content.goto`、`content.goto.apply`。查页面 `comparisonOptions.part`、`detailFocused`、`imageZoom`、`markdown`、`reading` |
| 命令、阅读与诊断 | 命令草稿和诊断面板属于应用，切文件不改编辑目标。分区依当前记录，查找和跳行依所属阅读器恢复。通知和复制按钮的布局不保存 | `commands.definition.new`、`commands.definition.editor`、`commands.definition.save`、`commands.definition.discard`、`reader.control`、`diagnostics.section`、`diagnostics.copy`、`clipboard.copy`、`history.locate`。查 `commandDefinitions`、`readers`、`diagnostics`、`commitMessage`、`notifications` |

## 视觉一致性与操作位置

本轮复用已有命令和状态，未新增设置或更改默认值。间距、折行、按钮位置、短标签和链接颜色按当前窗口、主题与投影重算，换页、换文件及重启均不持久化这些几何信息。恢复只安装原有偏好、草稿、选择及阅读位置，不自动打开链接、执行命令、清空、保存或触发远端连接。以下字段相对 `ui.state`。

| 范围 | 归属与恢复 | 稳定命令和查询 |
| --- | --- | --- |
| 跳转和版本文件 | 应用面板，默认关闭。完整候选身份、版本草稿和回车作用域不变。缩短只影响显示，恢复不会发起新查询 | `navigation.open`、`navigation.select`、`navigation.files.load`、`navigation.files.activate`。查看 `navigator`、`versionFiles` |
| 设置、草稿和仓库配置 | 设置与配置沿用应用表单，草稿筛选属于管理面板。存盘仍需显式操作，删除和添加并打开保持原有约束 | `settings.edit`、`settings.apply`、`collaboration.management`、`catalog.section`、`catalog.add`、`catalog.edit`、`connection.configure`、`execution.configure`、`connection.probe`、`connection.remove`、`execution.remove`。查看 `settingsForm`、`managementRepository`、`catalog`、`draftForms` |
| 工具窗口 | 面板状态属于应用。关闭与清空分别执行，关闭保留记录。命令库按原目标和滚动位置恢复，查看参数不运行命令 | `commands.library.select`、`commands.form`、`panel.close`、`operations.clear`、`diagnostics.close`、`diagnostics.detail.close`。查看 `panels`、`commandForm`、`commandLibrary`、`operations`、`diagnostics` |
| 关于、更新和帮助 | 应用的构建身份与主题设置决定显示，默认不打开外部链接。活动面板无记录时只显示空态 | `app.about`、`app.updates`、`about.link`、`repo.ssh.help`。查看 `about`、`updates`、`appVersion`、`build`、`channel`、`activity` |
| 历史、代码搜索和文件阅读 | 计数跟随页面结果，分组随文件工具栏重绘。切页或重启使用各页现有条件与选择，不自动切换分栏或隐藏侧栏 | `history.search`、`history.condition.remove`、`code.search`、`search.navigate`。查看 `repositories[].pages[]` 的 `inputDrafts`、`resultNavigation`、`reading` |

## 键盘操作与紧凑窗口

历史条件列表的显隐属于单个历史页面，默认展开。执行 `layout.panel`，参数为 `{"panel":"conditions","visible":false}`，设为 true 可展开。菜单和外部请求走相同的页面所有者与阅读发布计划。查询 `ui.state.repositories[].pages[].inputDrafts.ConditionsHidden`，为 true 时收起，缺省为 false。随页面工作区保存，换文件保留，切换页面各自独立，重启由页面输入快照直接恢复。原有 filters 控制路径日期编辑条，两个开关互不替代。显隐不重查历史、不清除条件、不覆盖未应用输入。

以下其余改动不新增设置项。按键光标、临时高亮、滚动显露请求和缩略文字由当前界面派生，恢复不模拟按键、插入、发布、复制或清空。字段相对 `ui.state`。

| 界面 | 状态与恢复 | 命令与观察 |
| --- | --- | --- |
| 设置查找 | 查询及定位属于设置会话，默认无查询。关闭后重开重置。方向键只移动临时选中行，回车和点击沿用定位，搜索框 Esc 清除查询。切换文件不改草稿 | `settings.edit` 的 query 或 reveal，`panel.close`。查看 `settingsForm.searchQuery`、`settingsForm.revealedField`、`settingsForm.category` |
| 类型菜单、侧栏与空列表 | 类型筛选和光标只存在于弹层，默认关闭。已确认查询按跳转面板或历史页恢复。侧栏名称展示依赖页面过滤与原引用，焦点提示跟随实际列表 | `navigation.input`、`search.input`、`ui.focus`。查看 `navigator`、`focus.region` 及页面 `sidebar`、`inputDrafts` |
| 模板、页签和图间距 | 模板目标及列表位置沿用应用命令库。重启直接安装阅读位置，布局变化不更换命令。页面选择沿用仓库标签。间距属于应用偏好，默认 24 点，错误输入只留在本次弹窗 | `commands.library.select`、`commands.definition.editor`、`page.activate`、`history.graph.spacing`。查看 `commandLibrary`、`commandDefinitions`、`activePage`、`layout.graphLaneSpacing` |
| 行内草稿、通知、提交浮层 | 草稿仍由仓库、页面和原文件行锚点恢复，输入高度根据可用宽度重算。通知记录按应用恢复，提交浮层默认关闭，无恢复复制操作 | `collaboration.draft`、`collaboration.view`、`notification.history`、`clipboard.copy`。查看 `collaboration`、`notifications` 和页面 `commit` |

## 预览与操作反馈

下表的页面字段位于 ui.state.repositories[].pages[]。没有新增全局设置。恢复直接安装状态，不重放读取意图、键盘、导航、复制、取消或导出动作。

| 范围 | 命令与可观察状态 | 默认与恢复 |
| --- | --- | --- |
| 图片 | image.zoom 增加 direction=fit，原有 reset、set、in、out 退出适配。页面 imageFit、imageZoom 和 reading.presentation.applied 说明所选模式和手动倍率。 | 按页默认未适配、预览 100%。切文件沿用本页选择，切页及重启恢复适配标志、手动倍率和既有图片位置。适配几何不入盘。 |
| 子模块与大文件 | clipboard.copy 的 submodule-recorded 和 submodule-head、repo.open、file.load，沿用 file、fileState、content 与对应效果。 | 文件状态随目标重新读取，提示区滚动仅在当前挂载内生效。超限时不提供无效加载按钮。 |
| 活动与铃铛 | activity.panel、task.cancel、notification.history、panel.close，沿用 ui.state.activity.jobs、ui.state.notifications。 | 任务说明派生于页面和当前请求，活动面板沿原开关恢复。任务和短反馈不因重启重建，铃铛几何不持久化。 |
| 主题 | theme.filter、theme.role.move、theme.role.select、theme.draft，沿用 ui.state.inputDrafts.themeEditor 的 query、role、visibleRoles、valid 等。 | 默认无筛选。搜索跨组且不自动换角色，清空后按原组查看。恢复草稿和滚动位置，不重放移动。错误位置、对比度样本和比值随界面计算。 |
| Markdown | markdown.toc、markdown.diagram、clipboard.copy，页面 markdown.filter、open、pendingTarget、diagrams 和复制回执。 | 当前文档保留原目录和图表选择。查询改变或重新打开时键盘候选从首项开始。输入法组合时不提交标题。跳转标记、图表错误详情与复制反馈不保存，失败回退不改用户模式。 |
| 提交 Patch | artifact.open、clipboard.copy、artifact.export，沿用 commit、comparison、fileState 和 file.exported。 | 页内摘要来自原提交，缺少匹配元数据时省略。切换和重启按原产物恢复，不把摘要拼入原文。 |
