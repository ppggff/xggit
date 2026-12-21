# xggit 功能与 xggitctl 命令对照表

[设计方案](xggitctl-design.md) · [分阶段开发计划](xggitctl-plan.md) · 2026-12-15 整合稿 · 基线 `c2529c3` · 分阶段实施中。下文保留目标范围，已实现用法见[开发版快速入门](cli.zh-CN.md)

依据 [PRD](../PRD.md)、[固定验收场景](ui-acceptance.md)、[状态约定](feature-state-contract.md)、[内部命令注册表](command-contracts.md) 和[现有 CLI](../cmd/xggitctl/main.go)。按用户任务归组，每个内部 ID 只在主归属行出现一次。多处操作复用同一 ID 时，在文字中说明。注册表覆盖稳定入口，菜单子动作、参数组合和控件私有状态没有独立编号。

**读表方式**　阶段为对应功能的主要交付步骤。早期共有能力和后续扩展另标在右栏。1A 中明确移除三项授权命令。GUI 表示保留图形操作。`—` 表示独立查询、协议操作或新增协调逻辑，未单列现有内部 ID。右栏省略 `xggitctl`，大写参数为占位符，方括号内可选。旧协议行为和拟议用法的区别见设计方案第 11 节。

本次整理 94 组任务。250 个内部 ID 中，第一期覆盖 41 个（含移除的 3 个授权入口），第二期 49 个，第三期 23 个，137 个保留 GUI。每个 ID 按主归属只算一次，不根据 ID 数推算 CLI 命令数量或工期。

## 1. 本机连接、命令发现与控制

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 查看连接状态 | `automation.status` | 1A | `status` 可选 `--brief` 或 `--verbose`，二者互斥，自动发现当前实例。精简模式省略全库列表 |
| 查询当前阅读内容 | `automation.context` | 1C | `ui state` 扩展 `--selection [--around N]`、`--visible` 或 `--lines N-M [--side SIDE]`，与状态分组同帧取值。保留内部读取能力，不另设公开入口 |
| 本机服务启停 | `automation.configure` | GUI | 只有统一设置页可更改，CLI 不能通过查询启动服务 |
| 创建凭据、范围与权限、启停和删除客户端 | `collaboration.grant`、`collaboration.revoke`、`collaboration.client` | 1A | 移除这三个入口和旧授权页面，保留历史记录与回退数据 |
| 查询页面、选区与可用动作 | `ui.state` | 1A | `ui state [--page ID] [--include targets,panels,focus,actions,jobs,find]`，可用 `--wait --until target-ready`、`--until history-idle` 或 `--after-view TOKEN` 区分等待条件。1B 加 `history,files`，2B 加 `diff,comparison`。只读指定页，不自动切页 |
| 展示讨论、源码引用、查询结果 | `ui.show`、`ui.result` | 1C | `ui open REF [--mark TEXT]`，可用 `--if-view`、`--if-selection` 核对现场。兼容 `ui show REF [--wait]`。`ui result ID [--wait]` 在 1A 先提供基础续查，1B 起区分已到达和现在是否仍在目标 |
| 当前目标临时标记 | `ui.mark.set`、`ui.mark.clear` | 1C | `ui mark list`、`ui mark set --at REF [--label TEXT]`、`ui mark get ID`、`ui mark clear ID --revision N`。更新按组和修订，批量保留 8 项上限，分开报告已安装与可见 |
| 命令发现 | `ui.commands` | 1A | `commands list [--effect query] [--available]`、`commands describe PATH`、`help GROUP ACTION`。仅列公开定义，离线帮助不依赖连接 |
| 本次运行的 CLI 任务 | `task.cancel` | 1A | `task list` 跨页列出 CLI 任务，`task cancel OPERATION_ID`。校验运行代次和任务归属，取消请求与实际终态分别查询 |

## 2. 仓库、页面、导航与引用

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 仓库、来源与当前目标 | — | 1A | `repo list [--opened] [--repo ID] [--include sources]`、`ui state`、`repo resolve --path .`、`page list`。区分目录条目、来源、终端目录、工作树和活动页面 |
| 切换已打开仓库或标签 | `repo.activate`、`page.activate` | 1B | `repo switch ID` 或 `repo switch NAME`、`page switch ID`。后台读取不能触发切换 |
| 访问轨迹 | `navigation.back`、`navigation.forward` | 1B | `back`、`forward`。按仓库恢复页面、选择和阅读位置，区别于撤销与重做 |
| 回顶、刷新和失败重试 | `page.top`、`page.refresh`、`page.query.retry` | 1B | `page top`、`page refresh`、`page retry`。重试原失败查询，保留新输入 |
| 打开本地路径、登记仓库和 SSH 来源 | `repo.open`、`catalog.activate`、`repo.ssh.open` | 2B | `repo open PATH`、`repo open --id ID [--source-id ID]`。沿用已保存 SSH 配置和 GUI 最近记录，不接收任意执行程序或远端命令 |
| 工作树发现 | — | 2A | `worktree list` 给出工作树路径、分支、HEAD 和活动状态，不激活其他工作树 |
| 已存在工作树 | `worktree.activate` | 2B | `worktree switch PATH`。切换只影响阅读 |
| 关闭单个标签或仓库 | `page.close`、`repo.close` | 2B | `page close ID`、`repo close ID`。保留主历史，输入交接失败则拒绝。批量关闭左侧、右侧或其他页留 GUI |
| 取消页面读取 | `page.cancel` | 1A | `task cancel OPERATION_ID` 仅取消已确认归属的 CLI 读取，不额外提供按当前页取消的捷径 |
| 最近阅读 | `navigation.recent.open` | 3 | `recent list`、`recent open ID`。重新验证原来源和内容，失效不重定向 |
| 侧栏引用、提交、收藏与工作树定位 | `sidebar.navigate` | 3 | `ref list`、`favorite list`。按引用名定位复用 `history select REV`，不模拟侧栏光标 |
| 快速跳转面板、分类、候选、回车 | `navigation.open`、`navigation.input`、`navigation.select` | GUI | 命令行直接按仓库、标签、引用、版本或公开命令指定目标。面板输入和焦点不经 CLI |
| 侧栏布局、收藏增删和排序 | `sidebar.configure`、`favorite.set`、`favorite.move` | GUI | 保留个人偏好。`favorite list` 只读 |
| 仓库级撤销和重做 | `history.undo`、`history.redo` | GUI | 共享栈可能含用户刚才的操作。CLI 使用明确导航和范围命令 |
| 焦点和通用弹窗 | `ui.focus`、`panel.close` | GUI | 不接管输入法、强制关窗或跳过表单确认 |

## 3. 历史、分支图、提交和搜索

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 回主历史 | `history.main` | 1B | `history` 或 `history open`。恢复原现场 |
| 历史信息与第一条提交 | — | 1B | `ui state --include history`、`history list [--ref NAME] [--unfiltered] [--first-parent] [--limit N] [--cursor C]`、`history latest`。最后一个增加稳定执行入口，详见主方案第 5 节 |
| 文件历史与区间查询 | — | 1C | `history list --path PATH --follow` 只读跟随改名。2A 增加 `history list --base BASE --tip TIP`，按可达性列独有提交 |
| 定位与选择 | `history.locate`、`history.select` | 1B | `history select REV`，`history head` 是传入 HEAD 的短写。单选并显示，支持筛选外固定页。阶段 3 扩展 `history select REV…`、`--range A B`、`--toggle`、`--all-loaded`、`--clear`，按列表和选集版本校验 |
| 按提交列表行序移动 | `history.select`、`comparison.inspect` | 已实现 | `history next` 向下，`history prev` 向上。使用当前已加载的可见行序，比较列表只临时查看。边界不循环，返回 `end_of_window` |
| 提交详情 | `message.open` | 1B | `commit show REV` 返回完整说明、作者、提交者、父提交和引用。`commit open REV` 复用固定页。原提交信息弹窗保留 GUI |
| 后台分支、标签和对象 | — | 2A | `branch list`、`branch show NAME`、`tag list`、`tag show NAME`、`object show OID`。仅输出对象及引用，不改主历史 |
| 分支、远端分支、标签范围 | `history.scope` | 2B | `history scope only NAME`、`include NAME`、`hide NAME`、`restore NAME`、`all`。后四项沿用 `history scope` 前缀。范围使用可解析的 Git 引用名 |
| 标签及 Git 对象 | `tag.open` | 2B | `tag open NAME`。标签详情保留对象类型，限定标签历史改用 `history scope only NAME` |
| 排序与加载 | `history.order`、`history.load` | 2B | `history order date` 或 `topo`、`history load next` 或 `all`。明确加载全部才突破自动批量，后台计数未知时不伪报总数 |
| 路径、日期、条件标签 | `history.filter.add`、`history.condition.remove`、`history.filters.clear` | 2B | `history filter add --path PATH --since DATE --until DATE`、`history filter remove KEY`、`history filter clear`。条件键由 `ui state --include history` 返回 |
| 提交检索与按身份搜索 | `history.search`、`identity.search` | 2A | `search commit TEXT [--kind KIND] [--literal]`，可改用 `--regexp`。支持消息、作者、提交者、内容变化和引用。2B 加 `search open commit TEXT` 与 `--kind author --from REV` 的界面操作 |
| 历史组合条件与定位 | `history.search`、`history.find`、`history.filters.clear` | 已实现 | `history list --expr` 独立读取，`ui state --include search` 取结构。前台 `ui find` 和 `ui filter` 支持替换、追加、编辑、逻辑与分组、清除和等待。普通历史定位覆盖过滤范围，Todo 及比较表格保留列表内定位 |
| 取消与重试 | `task.cancel`、`page.query.retry`、`history.find`、`history.background` | 已实现 | `ui filter cancel`、`ui find cancel`，失败或取消后分别用 retry。补全由 `ui background pause/resume/retry/hide` 独立控制 |
| 版本代码搜索 | `code.search` | 2A | `search code TEXT` 默认 HEAD，支持 `--rev REV`、`--version index`、`--version worktree`，工作树可加 `--include-untracked`。回显完整性。2B 加 `search open code TEXT` |
| 结果行、文件、上下文 | `search.select`、`search.open` | 2B | `search results`、`search select ID`、`search next`、`search prev`、`search goto ID`。按结果快照选择，打开原版本源码并定位行 |
| 选集新页和结果导出 | `results.open`、`results.export` | 3 | `search select ID…`、`search pin`、`history pin`。`search results --selected --format csv` 或 `history list --selected --json` 输出到终端。文件对话框留 GUI |
| 合并折叠、显示隐藏选择、相关引用 | `history.fold`、`history.related.open` | 3 | `history fold REV`、`history unfold REV`、`--all`、`history reveal`、`history related REV`。最后一项在新标签看相关分支和标签 |
| 重用已有检索 | `search.replay` | 3 | `search records`、`search replay ID`。明确重放才重新读 Git |
| 搜索框草稿、收藏与记录管理 | `search.input`、`search.record.manage` | GUI | 只提交 CLI 显式参数，不改输入草稿、不删除个人历史 |

## 4. 比较、工作区、文件树与版本

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 两端差异清单及分支审阅 | — | 2A | `diff files OLD NEW --stat`、`diff read OLD NEW --path PATH`。可加 `--merge-base`，明确共同基点和实际端点 |
| 工作区、版本树及归因查询 | — | 2A | `workspace list [--scope SCOPE]`、`file list --rev REV`、`blame read PATH --rev REV`。按实际版本和内容标识返回，不切页 |
| 双提交比较、固定、交换、临时查看 | `comparison.pin`、`comparison.swap`、`comparison.inspect` | 2B | `compare OLD NEW` 明确旧侧到新侧，直接解析两个端点。`compare pin` 固定现有双选，`compare swap`、`compare inspect REV`、`compare return`、`ui state --include comparison`。复用同方向同工作树比较 |
| 合并父序号、空白、工作区范围和储藏分段 | `comparison.configure` | 2B | `compare parent N` 从 1 开始，`compare ignore-space on` 或 `off`。范围和分段由下列命令复用 |
| 未提交内容 | `workspace.open` | 2B | `workspace [SCOPE]` 打开或复用，省略时沿用原页，新页默认 `unstaged`。支持 `staged`、`unstaged`、`untracked`、`conflicts`、`all` |
| 储藏和子模块 | `stash.open`、`submodule.open` | 3 | `stash list`、`stash open NAME [--part PART]`，支持全部、暂存、未暂存、未跟踪。`submodule list`、`submodule open PATH [--rev REV]`。只读记录版本 |
| 现有 Git 读取与来源跳转 | — | 1C | `git read --at-ref REF`，保留按提交、双端、父序号、版本、范围、路径、侧别、补丁、行区间和游标读取。来源不可用时不退回工作树当前文件 |
| 当前详情文件列表与选择 | `file.select` | 1B | `ui state --include files`、`file list`、`file select PATH`、`file next`、`file prev`。区分已加载路径与完整清单。选中不同提交后不得对旧清单定位 |
| 直接读文件和补丁 | — | 1C | `commit files REV [--parent N] [--stat]`、`file read [PATH] [--rev REV] [--lines N-M]`、`diff read --at-ref REF [--cursor C]`。新接口支持旧侧源码范围与行引用、长行和跨页补丁。2A 支持双端参数。省略目标只读已显示内容 |
| 浏览固定版本文件 | `navigation.files.load`、`navigation.files.activate` | 1C | `file open PATH --rev REV [--line N]` 复用原版本。2A 加 `file list --rev REV [--path DIR]`。版本树和提交变更清单分开返回 |
| 版本文件选择器 | `navigation.files.open`、`navigation.files.configure`、`navigation.files.filter`、`navigation.files.select`、`navigation.files.cancel`、`navigation.files.close` | GUI | 面板筛选、编辑版本、选候选、取消、关闭留 GUI。CLI 直接传目标 |
| 变更与文件树、树形与平铺、路径过滤 | `detail.mode`、`files.layout`、`files.filter`、`files.scope` | 2B | `file mode changes` 或 `tree`，`file layout tree` 或 `list`，`file filter TEXT [--scope loaded]`，`--scope all` 明确检索全部。切模式各自恢复选择 |
| 旧新版本、冲突各侧、阅读及超限内容 | `file.side`、`file.view`、`file.load` | 2B | `file side SIDE` 支持 `old/new/worktree/base/ours/theirs`，`file view diff`、`source`、`preview`。`file load` 仅明确加载当前大文件，返回实际限制 |
| 文件历史与重命名 | `file.history`、`file.history.configure` | 2B | `file history PATH [--rev REV] [--follow] [--only-file]`。跟随改名与仅显示本文件改动是独立选项，保留删除前版本语义 |
| 逐行归因 | `file.blame`、`blame.select`、`blame.move`、`blame.open` | 2B | `file blame PATH [--rev REV] [--line N]`、`blame select N`、`blame next [--commit]`、`blame prev [--commit]`、`blame open`。最后一项定位归因提交 |
| 展开与重试目录 | `tree.expand`、`tree.retry` | 3 | `tree expand DIR [--recursive]`、`tree collapse DIR`、`tree retry DIR`。只操作当前页文件目录 |
| 提交 Patch 和 Diff 预览与导出 | `artifact.open`、`artifact.export` | 3 | `artifact open patch REV`、`artifact open diff REV`、`artifact read ID --format raw` 保留原字节。GUI 继续使用保存面板 |

## 5. Diff、正文、预览和界面

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 改动导航、上下文与折叠段 | `diff.navigate`、`diff.context`、`diff.expand` | 2B | `diff next`、`diff prev`、`diff context N`、`diff expand all`、`diff expand REGION --direction up`、`diff collapse REGION`。`ui state --include diff` 返回当前段、可用上下文和折叠区 ID |
| 当前标签的代码阅读选项 | `editor.configure` | 2B | `diff mode unified` 或 `split`，`view wrap on` 或 `off`，`view whitespace on` 或 `off`。只改本页，默认字体、Tab 宽等全局设置留 GUI |
| 正文查找与跳行 | `reader.control`、`content.find`、`content.find.move`、`content.find.close`、`content.goto`、`content.goto.apply`、`content.goto.close` | 2B | `reader find TEXT [--regexp]`、`reader next`、`reader prev`、`reader clear`、`reader goto N [--side old]`。只作用于当前阅读器。Diff 使用指定侧的源码行号，不能把补丁显示行当源码行 |
| 详情最大化、显隐与比较范围 | `layout.detail`、`layout.panel` | 2B | `view maximize`、`view restore`、`view details on`、`view files off`、`view commit-info on`。阶段 3 加 `compare items`、`compare gap`、`compare common`、`compare file-history`、`compare compact`、`compare metadata`，均接 `on` 或 `off`。全局侧栏保留 GUI |
| 图片、Markdown 目录、图表 | `image.zoom`、`markdown.toc`、`markdown.diagram` | 3 | `image zoom fit`、`image zoom reset`、`markdown headings`、`markdown goto ID`、`markdown diagram ID`。提供目录和图表状态，预览失败可读源码 |
| 各类标签的列序、列宽、分隔和布局重置 | `history.columns`、`files.columns`、`search.columns`、`blame.columns`、`layout.resize`、`layout.reset` | GUI | 跨同类页面保存，留给用户手动调整 |
| 整窗缩放、分支图间距、工具栏和活动偏好 | `interface.zoom`、`history.graph.spacing`、`toolbar.configure`、`activity.configure` | GUI | 避免一次阅读改变跨仓库设置 |
| 复制哈希、路径、消息、编号、代码和命令等 | `clipboard.copy` | GUI | CLI 对应查询直接输出，避免覆盖系统剪贴板 |

## 6. 讨论、Todo 和草稿

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 已发布事项与讨论 | `todo.list`、`todo.get`、`thread.list`、`thread.get` | 1D | `todo list [--all-repos] [--type TYPE] [--status STATUS] [--query TEXT] [--mentions-me]`、`todo show REF [--source] [--item NUMBER]`，含分层评论、明确回复目标、分页和 `--since REV --wait` |
| 普通与组合事项、代码讨论、回复、引用增删移动与备注 | `todo.create`、`thread.create`、`comment.reply`、`todo.update` | 1D | `todo create --repo ID --title TITLE`、`todo create --type composite --item REF`、`thread create --at-ref REF` 或 `--todo REF`、`thread reply REF [--parent REF] [--if-discussion-version V]`、`todo update REF --if-revision N`。兼容 `todo create --at-ref` 和 `todo reply`，保留正文、提及、摘录和幂等请求键。`--author` 仅署名 |
| 查作者与持久写入收据 | — | 1D | `author list --repo ID`、`todo list --author-number N`、`receipt get --repo ID --request-key KEY`。原实例、仓库和请求键缺一不可。与运行期 `ui result` 分开 |
| 讨论面板与页内定位 | `collaboration.view` | 1D | `ui find`、`ui open` 和兼容 `ui show` 选中及定位。阶段 3 加 `todo filter` 按类型、分支和状态过滤及 `view discussion on`。不开放草稿和编辑历史 |
| 展示事项、组合子项、原始代码位置 | `todo.open`、`todo.item.open`、`comment.locate` | 1D | `todo open [REF] [--item NUMBER]`、`todo locate REF`。复用同版本页面，工作区锚点失效要明确报告 |
| 由讨论建事项、状态和归档 | `todo.create-from-thread`、`todo.status`、`todo.archive`、`todo.restore` | 3 | `todo from-thread REF`、`todo status REF STATUS`、`todo archive REF`、`todo restore REF`。状态可取 `open/doing/done/cancelled`。均要求原对象修订和幂等键 |
| 解决或重新打开讨论 | `thread.resolve`、`thread.reopen` | 3 | `thread resolve REF`、`thread reopen REF`。复用已发布对象规则，必须给修订，失败不更改草稿 |
| 删除讨论、编辑、撤回和恢复原评论 | `thread.delete`、`comment.edit`、`comment.retract`、`comment.restore` | GUI | 保留人工确认和原作者规则，不通过署名模拟身份 |
| 管理个人草稿、恢复、丢弃 | `collaboration.management`、`collaboration.draft`、`collaboration.draft.discard` | GUI | 个人草稿留 GUI。独立授权入口移除，旧管理界面跳转在设置页兼容 |

## 7. 配置、管理与诊断

| 现有功能或需求 | 内部命令 ID | 阶段 | CLI 设计与范围 |
| --- | --- | --- | --- |
| 本地与 SSH 目录浏览、地址历史、表单、帮助和探测 | `repo.browse`、`repo.draft`、`repo.ssh.dialog`、`repo.ssh.help`、`repo.ssh.probe` | GUI | CLI 只接受明确的打开目标，无远端任意目录浏览与探测 |
| 仓库管理面板、分类、过滤、选择与配置草稿 | `catalog.open`、`catalog.section`、`catalog.filter`、`catalog.select`、`catalog.draft`、`catalog.profile.draft`、`catalog.profile.select` | GUI | `repo list` 只提供已保存的必要摘要 |
| 登记、编辑、分组、排序、归档、恢复、关闭和默认来源 | `catalog.add`、`catalog.edit`、`catalog.remove`、`catalog.restore`、`catalog.close`、`repo.source.configure`、`repo.source.select` | GUI | 显式打开产生的目录记录沿用 GUI。CLI 选择来源不改保存的默认值 |
| 共享 SSH 连接、Git 路径、执行配置与测试 | `connection.configure`、`connection.probe`、`connection.remove`、`execution.configure`、`execution.remove`、`git.configure`、`git.probe` | GUI | 不通过本机阅读接口改程序、协议、连接或执行探测 |
| 通用、外观、字体、悬停、阅读、历史加载、CLI 和诊断设置 | `settings.open`、`settings.edit`、`settings.apply` | GUI | 沿用设置搜索、表单验证、保存和错误定位。命令行只读服务状态 |
| 主题和颜色编辑器 | `theme.editor`、`theme.select`、`theme.duplicate`、`theme.draft`、`theme.edit`、`theme.filter`、`theme.group`、`theme.role.move`、`theme.role.select` | GUI | 主题切换、搜索、颜色角色和编辑草稿保留 GUI |
| 预览、应用、自定义主题文件和重置 | `theme.apply`、`theme.cancel`、`theme.delete`、`theme.export`、`theme.import`、`theme.preview`、`theme.reset`、`theme.save` | GUI | 不修改全局外观和外部文件 |
| 命令面板、命令库与结果阅读 | `commands.open`、`commands.form`、`commands.output`、`commands.library.open`、`commands.library.filter`、`commands.library.select` | GUI | CLI 公开命令帮助独立，不能读出用户表单与旧命令原始输出 |
| 新建、模板、定义编辑、组合步骤和校验 | `commands.definition.new`、`commands.definition.draft`、`commands.definition.editor`、`commands.definition.edit`、`commands.definition.input`、`commands.definition.step`、`commands.definition.validate` | GUI | 不接收任意定义或组合脚本 |
| 定义保存、归档、快捷键、组合执行与结果 | `commands.definition.archive`、`commands.definition.binding`、`commands.definition.discard`、`commands.definition.save`、`commands.sequence.cancel`、`commands.sequence.result` | GUI | 保留 GUI 编排与原有执行边界，CLI 结果仅涉及公开操作 |
| 实际操作回执 | `operations.receipts` | 3 | `ui result ID --verbose` 只取指定 CLI 操作的有限步骤、耗时、取消与失败原因 |
| 操作记录浏览、过滤、关联诊断和清空 | `operations.open`、`operations.filter`、`operations.select`、`operations.diagnostics`、`operations.clear` | GUI | 不提供跨仓库原始记录导出或删除 |
| 诊断控制台和详情 | `diagnostics.open`、`diagnostics.close`、`diagnostics.section`、`diagnostics.select`、`diagnostics.detail.close`、`diagnostics.refresh`、`diagnostics.follow`、`diagnostics.wrap` | GUI | 不暴露原始命令行、日志或本机环境 |
| 日志筛选、查找和跨面板跳转 | `diagnostics.filter`、`diagnostics.filters.clear`、`diagnostics.find`、`diagnostics.find.close`、`diagnostics.find.move`、`diagnostics.settings`、`diagnostics.operations` | GUI | 保留 GUI 排查流程 |
| 诊断任务、清理、复制、导出 | `diagnostics.task`、`diagnostics.cancel`、`diagnostics.clean`、`diagnostics.copy`、`diagnostics.export` | GUI | 不提供本机日志清理和外部写入 |
| 活动面板和通知历史 | `activity.panel`、`notification.history` | GUI | `ui state --include jobs` 只展示关联任务，不导出历史通知正文 |
| 版本、外部链接、更新、恢复和重启 | `app.about`、`about.link`、`app.updates`、`app.restart`、`updates.check`、`updates.cancel`、`updates.install`、`updates.recovery.reveal` | GUI | `status` 只返回当前版本、渠道与构建号，不触发检查或重启 |

## 8. 怎样读这份清单

- 一个功能可能需要数个内部命令，例如 `history latest` 要协调历史读取、页面激活、选择、滚动和详情。单个内部命令也可能对应多个用户动作，例如比较配置覆盖父序号、忽略空白、工作区和储藏。
- 纯数据查询不能用“切到那一页再读出来”替代。`history list`、`search code`、`blame read`、`file list --rev` 等需要独立的查询接口和结果快照。直接比较两端、跳到指定文件行及跨页导航也需新增协调逻辑。
- 现有 `context add`、`ai register`、`ai rename` 属于客户端或传输层，未计入内部 GUI 命令。新版本移除这些入口并提示迁移。`git read`、`ui mark get` 等现有能力同样有独立的协议处理。
- 稳定 ID 覆盖核对只说明每项有设计去向，不表示对应命令已开发或每种参数已验收。实施前重新核对实时注册表、新页面和用户自定义命令的边界。
