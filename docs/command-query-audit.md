# 界面与 CLI 的命令、查询和状态所有权

2026-12-21 第一轮审查以 `cbace0c` 为生产代码基线，审查和测试记录在 `7bc64bf`。命令清单以[实际注册合同](command-contracts.md)为准。

## 修复结果

四类差异的七项对照均已转成普通回归测试，无需打开严格模式。下表给出当前行为。[复现和验收](#复现和验收)保留原问题、旧实现名称和审查时的观察，便于核对修复前后的差别。

| 问题和用例数 | 现在由谁决定 | 验收结果 |
| --- | --- | --- |
| 分支变更取消、失败后的查询和打开，共 4 项 | [历史范围](../internal/app/history_range.go)与[历史结果发布](../internal/app/history_read_result.go) | 表格和定位保留原范围。默认列表、只读首条与打开首条均继承已生效的引用名。打开首条时，分支徽标与新索引一起更新 |
| 变更行地址，1 项 | [文件列表](../internal/app/file_list.go)的 `target` | 变更行保持补丁地址，源码预览的地址只随正文返回 |
| 文件树状态，1 项 | 文件列表的 `row` | 界面和 CLI 使用同一比较下的变更标记，保留原始树对象 |
| 等待文件交付的选择，1 项 | `displayedFiles` 与[原文件请求](../internal/app/file_selection_execution.go) | 高亮行、`files.path`、选中项和相邻移动一致。正文和存档仍指向已装入文件 |

[状态所有权与恢复](state/cli.md#已生效的历史范围与文件选择) · [回归证据](archive/validation-2026.md#历史范围与文件列表一致性)

## 筛选期间的准入差异

第六轮之后，窗口已经能在筛选过程中点击连接词，CLI 却在核对查找令牌前拒绝了除取消以外的操作。新令牌无法提交，旧令牌也得到了错误的拒绝原因。

[页面筛选状态](../internal/app/history_filter.go)现在统一提供编辑、读取和进度动作。正式命令继续核对具体动作与原目标。CLI 只处理协议、授权、前台和令牌。窗口使用同一结果禁用控件。编辑定位不会替换筛选，编辑筛选使用屏幕上已经生效的条件。两者都会使旧操作的等待回执过期。

清单从 2,901 增至 2,906 个受检函数。254 个命令及分派路线保持不变。[跨入口回归](../internal/app/command_query_filter_test.go)覆盖运行中编辑、刷新、排序、翻页、恢复、取消和失败。另见[原生验收](archive/validation-2026.md#筛选期间的跨入口验收)。

## 审查范围

首次审查扫描了 2,858 个受检查函数和 254 个稳定命令。运行时注册、分派审查与生成合同一致。242 个走专用执行路线，12 个走查询路线。目标准入有三种，171 个解析指定目标，50 个接受显式目标或前台，33 个要求前台。登记了 48 种可用性策略和 17 组结果合同。受检清单中没有 `known-bypass`。静态门禁能检查入口和路线，无法证明两个调用方对同一行的解释相同。

实际跟踪了本机协议 3 的查询、操作、等待和结果读取。下表是从适配代码追到的 31 个直接操作 ID，包含根据页面或参数选择的分支。一个 CLI 动作可能对应多个 ID。表中没有把命令内部的子步骤、协议方法或 CLI 别名重复计算。动态对照集中在历史、定位、文件栏与协作读取，未逐一操作所有控件。

| 入口 | 最终提交的稳定命令 | 适配代码 |
| --- | --- | --- |
| 切仓、别名、页签与导航 | `catalog.activate`、`catalog.edit`、`repo.activate`、`page.activate`、`navigation.back`、`navigation.forward`、`page.top`、`page.refresh`、`workspace.open` | [对象入口](../internal/app/object.go)、[页面操作](../internal/app/object_ui.go) |
| 主历史、指定提交和相邻行 | `history.main`、`history.latest`、`history.locate`、`history.select`、`comparison.inspect` | [页面操作](../internal/app/object_ui.go)、[Git 对象解析](../internal/app/object_git.go) |
| 查找、筛选、补全、取消和重试 | `history.find`、`history.search`、`history.filters.clear`、`history.background`、`task.cancel`、`page.query.retry` | [列表查找](../internal/app/cli_ui_find.go)、[历史条件](../internal/app/cli_history_search.go) |
| 文件、展示和临时标记 | `file.select`、`file.blame`、`ui.show`、`ui.mark.set`、`ui.mark.clear` | [页面操作](../internal/app/object_ui.go)、[Git 对象解析](../internal/app/object_git.go)、[展示](../internal/app/cli_ui_show.go)、[标记](../internal/app/cli_marks.go) |
| Todo 和讨论 | `todo.open`、`collaboration.view`、`todo.create`、`todo.update`、`thread.create`、`comment.reply` | [对象入口](../internal/app/object.go)、[列表查找](../internal/app/cli_ui_find.go)、[发布](../internal/app/cli_todo.go)、[组合事项](../internal/app/cli_composite.go) |

例如，[点击提交](../internal/app/history_command_port.go)先校验控件帧和选择版本，再按 OID 执行 `history.select`。CLI 的 `history next` 先从当前表格求相邻 OID，再提交同一命令。比较表的临时查看走 `comparison.inspect`。[点击文件](../internal/app/filetree_host.go)从节点解析实际路径，CLI 的 `file next` 从有序清单解析路径，最终都执行 `file.select`。命令相同仍需检查上游选中的目标、下游读到的结果以及这两者的生效时点。

### 四种不同的请求

| 意图 | 数据来源和约束 | 对照方法 |
| --- | --- | --- |
| 改变业务状态 | 控件和 CLI 解析意图后进入 [ExecuteUICommand](../internal/app/ui_command_execution.go)。异步任务沿原目标和请求交付 | 核对命令 ID、原请求、终态和实际落点。等待不重复提交。`accepted` 时旧正文可以继续显示 |
| 查询已加载状态 | [注册查询](../internal/app/command_routes.go)读取当前模型。单独调用不记录执行，不启动任务，不写业务状态。组合内查询可单独追踪 | 全部 12 项使用有效目标，核对前后状态令牌、操作记录修订、任务、回执及执行记录 |
| 查看窗口或已发布对象 | [本机协议入口](../internal/app/automation.go)按实例、来源、可读范围和前台条件裁剪。CLI 的 `ui state` 使用公开投影。协作读取按公开编号和地址寻址 | 对照共有事实。保留权限限制、分页、短期引用和协议缓存，不能直接序列化内部 `ui.state` |
| 独立读 Git | `history list`、`read xggit://ui/history/latest`、`file list --rev` 可重新读取仓库，不切页、不改选择。无版本的 `file list` 和 `read xggit://ui/current/list` 查看现场 | 固定仓库、工作树、引用和条件再比较。完整范围可以超出已加载窗口，最新提交也可以不同于屏幕第一行 |

12 个注册查询分别是 `ui.state`、`ui.commands`、`ui.result`、`operations.receipts`、`commands.definition.validate`、`commands.sequence.result`、`automation.context`、`automation.status`、`todo.list`、`todo.get`、`thread.list`、`thread.get`。新增注册查询必须补对照样例。完整默认值、保存失败语义和恢复方式见[状态合同](command-contracts.md#状态默认与保存恢复)。

## 状态所有权

按注册的主要状态合同分组。同一组可有多个所有者，数字按命令计一次。运行期状态可包含从快照恢复的阅读位置，实际执行、任务和临时引用不能重放。

| 所有者 | 主要状态合同与命令数 |
| --- | --- |
| 应用 | `tab-layout` 5 |
| 应用、运行期 | `settings` 8、`settings-draft` 4、`theme` 16、`command-definitions` 10、`log-console` 18、`operation-history` 5、`repository-browser` 1、`update-restart` 6 |
| 应用、仓库 | `repository-preferences` 4 |
| 应用、仓库、运行期 | `catalog` 20、`execution-configuration` 4、`navigator` 3 |
| 仓库、页面 | `collaboration` 21 |
| 仓库、页面、运行期 | `history` 20 |
| 仓库、页面、文件、运行期 | `workspace` 36、`undo` 2 |
| 页面 | `page-list-reading` 1 |
| 页面、运行期 | `version-files` 8、`cli-marks` 2 |
| 页面、文件、运行期 | `file-reading` 20、`reader` 7 |
| 运行期 | `observation` 12、`task-lifetime` 2、`command-panel` 10、`external-output` 7、`about` 2 |

共 27 组主要合同。另有一组 `original-execution-companions`，由原执行按真实效果更新最近项、工具栏用量和面板状态。它不创建新执行。组件内部的输入法组合、拖动和绘制细节留在控件内。工作区恢复安装保存值并按需重新读取，不能把用户操作当成恢复脚本。

### 同一页面上的不同事实

| 事实 | 谁持有、何时变化 | 应核对的值 |
| --- | --- | --- |
| 继承的主历史范围 | 仓库提供引用。页面分别保留输入、成功安装的查询和筛选基线。动态引用在需要刷新时按生效的名字重新求值，固定版本保留原范围 | `history.scope.input/applied`、`appliedQuery`、`historyWindow`、有序 OID 和索引匹配 |
| 可见提交与阅读目标 | 页面持有行序、折叠、光标、选择、比较和临时查看。[displayedHistory](../internal/app/history_table.go) 提供普通历史和比较表的行，[displayedReading](../internal/app/reading_model.go) 提供已展示正文 | `ui/current/list`、`list/selection`、`list/cursor`、`history.rows/cursor/selectionCount`、`displayedTarget` |
| 定位与高亮 | 页面持有输入、当前命中和定位扫描。普通历史在已筛选完整范围内定位，比较表和 Todo 在各自列表内查找。当前位置不替换选中的提交 | `historySearch`、`search.locate`、`find`、行 OID、命中高亮、按钮可用性。区分局部预览、完成、取消、失败和无效草稿 |
| 文件行、选择与正文 | 页面持有模式、范围、过滤、排序和请求。已安装文件持有正文、阅读侧和位置。树行关联版本对象，变更行关联补丁 | `fileRequest`、`filesView`、`files.path`、`items[].selected/status/address`、`selectedTarget`、`displayedTarget`、`relations.displayed` |
| 协作对象与阅读 | 仓库协作存储持有已发布对象、修订和公开编号，页面持有筛选与当前选择 | 对照 `todo.list/get`、`thread.list/get` 和 `xggit://collab/…` 的编号、正文、状态或根评论。内部 ID、排序和分页游标分别遵循各自合同 |

## 复现和验收

以下为修复前的复现记录。当前行为见[修复结果](#修复结果)。

### 1. 主历史误用未生效的引用范围

临时仓库中 `main` 有 `Second → First` 两次提交，`first-only` 指向 `First`。从全部引用执行 `history.scope` 只看 `first-only`，分别等待成功、取消任务、令 Git 读取失败。失败后先恢复 Git，再做所有查询。期间不移动 HEAD 和分支。

| 结果 | 输入 / 已应用 | 当前表格 | 定位 Second | 默认 list / 只读 latest | 打开 latest 后 |
| --- | --- | --- | --- | --- | --- |
| 成功 | selected / selected | First | 0 | First / First | First，范围正确 |
| 取消或失败 | selected / all | Second、First | 1 | First / First | 选中 First，索引只剩 First，仍报告 applied=all |

反向也能复现。先成功限定到 `first-only`，再请求全部引用或另一条分支，未生效时表格只有 First，默认查询却多读了 Second。即使输入和已应用的模式都是 `selected`，引用名也可能不同。验收需要核对实际引用集合和有序 OID，单独比较模式会漏掉这个情况。

[applyReferenceScope](../internal/app/reference_scope_commands.go) 先安装输入，读取成功后才由 [installHistoryResult](../internal/app/history_read_result.go) 更换生效基线。[planObjectGit](../internal/app/object_git.go) 复制已应用查询时同时取了输入中的引用名。[applyHistoryLocation 和 publishHistoryLocation](../internal/app/history_location_execution.go) 也用输入重新求引用并发布新的查询和索引。两条路线都能绕开仍有效的筛选基线。

**验收目标**是让列表、只读首条、打开首条和完整定位继承相同的生效范围。失败或取消后应读到两条，首条应为 Second，草稿可保留。参考 [restoreHistoryQuery](../internal/app/restore.go) 的已应用引用选择，统一生成读取计划和安装结果。保留动态引用刷新、旧快照回退、显式 `--ref` 与 `--unfiltered`。禁止用当前窗口第零行代替独立读取。

### 2. 切换源码预览改变变更行地址

固定提交有两个修改过的文件。变更模式下两行起初都是 `diff` 地址。选中 `other.txt` 并切到源码，列表仍是变更，只有这一行变成 `blob`。[objectFileAddress](../internal/app/object_reading.go) 对当前预览做了特判。[CLI 指南](cli.zh-CN.md)约定从变更清单取得补丁。验收时令变更行保持原补丁地址，`relations.displayed` 仍能准确返回源码地址。固定版本文件树保持每行自己的 `blob`。

### 3. 文件树丢失变更状态

同一提交切换到文件树，Git 和 GUI 都显示 `M`，无版本的 `file list` 却给出空状态。[projectFileTreeRows](../internal/app/filetree_projection.go) 叠加目录中的变更数据，[objectUI](../internal/app/object_ui.go) 直接返回原文件状态。验收时在同一份已加载树上共用状态，GUI 再映射图标和颜色。独立版本树 `file list --rev` 不继承当前比较的标记。

### 4. 读取期间同一次响应给出两种选择

从 README.md 点击 other.txt，暂不交付异步正文。GUI 高亮和 CLI 的 `selectedTarget` 已指向 other.txt，`displayedTarget` 保留 README.md，符合等待语义。但同一响应的 `files.path` 与 `items[].selected` 仍标记 README.md。交付后恢复一致。

[fileRequestState](../internal/app/file_selection_execution.go) 按请求目标和页面校验，[cliPendingFile](../internal/app/cli_ui_state.go) 另行倒查执行记录，[objectUI](../internal/app/object_ui.go) 直接读 `currentPath`。建议把当前高亮与已安装文件分别命名，确认 `files.path` 的兼容语义后统一消费。测试暂按该字段表达高亮行对照。不能为消除差异而提前切换正文。

## 历史定位的状态和跳转

在 `01af892` 上补测后发现，直接提交命令可以重试已完成的定位，CLI 会提前拒绝。取消或失败后再输入无效草稿，窗口可能还显示旧的重试按钮。轻量 `find` 缺少重试能力，旧索引的失败或进度也可能影响当前页面。零命中时 F3 仍会生成命令。这些问题与前一轮七项差异分别记录。

| 决策 | 当前实现 | 核对方式 |
| --- | --- | --- |
| 当前阶段、方向准入和进度动作 | [页面定位模型](../internal/app/history_locate.go) | [进度条与内部查询](../internal/app/history_search_bar.go)、[按钮](../internal/app/history_projection.go)、[F3](../internal/app/keyboard_command_port.go)、[轻量查找](../internal/app/cli_ui_find.go)与[完整条件](../internal/app/cli_history_search.go)同时观察 |
| 取消和重试 | [命令准备和发布](../internal/app/list_find.go)委托 `historyLocateAction` | 直接命令与协议入口拒绝相同的错误阶段。已有回执、目标、滚动和任务保持不变 |
| 命中顺序和当前行 | [完整扫描](../internal/app/history_scan.go)保留 Git 顺序，立即和延后移动使用同一计划 | 命中跨越已加载窗口或折叠时，以提交 ID 重新查行。只有待执行的最后一个方向可移动，失去前台后作废 |

空结果下按钮和 F3 同时停用。显式 `next`、`previous` 保留成功返回零结果的兼容行为。两者均不移动。完整动作表见[状态合同](state/history.md#组合搜索定位和后台补全)，实测见[验证记录](archive/validation-2026.md#历史定位的状态跳转和重试)。

## 视图令牌的依赖范围

在 `0c152c0` 上，从 Second 定位 First 并转成筛选，列表先到达 `status=complete`。页面仍为 `readiness=loading`，原 `history.search` 仍为 `accepted`。旧实现用整个页面的令牌生成查找令牌。若在这段时间取得下一次编辑的令牌，随后交付详情，分派会返回 `view_changed`。表格、当前选择和条件都没有变化。这一问题独立于首轮七项差异。

[本机入口](../internal/app/cli_local.go)在交接前为未指定令牌的操作固定目标。显式 `--if-view` 保留原值。[查找查询、分派与回包](../internal/app/cli_ui_find.go)和本机入口均通过 [cliFindGuard](../internal/app/cli_find_guard.go) 核对同一列表。核对时不求命中序号，不生成预览或公开目标。需要返回计数时才在同一份列表上取结果。

| 保护对象 | 需要重新观察 | 仍可继续 |
| --- | --- | --- |
| [页面令牌](../internal/app/cli_ui_state.go) | 打开、标记和相对导航所依赖的提交、阅读目标、文件请求、侧别或预览已变 | 单独移动历史定位且阅读现场保持原样 |
| 普通历史查找 | 改选提交、切页后返回、替换索引或窗口、范围或条件变化、定位阶段或排队方向变化、筛选重启 | 同一选择的详情交付、文件选择和交付、切换 Diff 侧别或源码、文件过滤和排序 |
| 比较表查找 | 端点、差距结果、临时查看或限定文件发生变化 | 比较范围未限定文件时只换文件 |
| Todo 查找 | 协作内容、分支索引、筛选、标签、当前定位或选中事项变化 | 同一份列表和选择上的重复查询 |

[后台补全](../internal/app/history_background.go)从安装索引起计算操作代次，首次绘制、进度和自然结束不打断查找。用户控制、失败和重试会更新代次。执行补全动作时另行核对索引、代次和任务状态，旧按钮在新索引首次绘制前和补全结束后都不能生效。

查找令牌不能替代页面令牌。真实变更使原令牌失效时，拒绝发生在提交命令之前，不替换回执或自动重发。文件分页仍按[文件列表](../internal/app/file_list.go)的选择和顺序核对。详见[状态合同](state/cli.md#页面和查找令牌)和[复现记录](archive/validation-2026.md#查找令牌与详情交付)。

## 历史条件编辑和最终复审

第五轮与第六轮合并验收。原来 CLI 在分派前自行修改连接词，并将旧条件和新操作拼成整条表达式。仅改一个连接词也可能超过命令参数上限。现在[协议适配](../internal/app/cli_history_search.go)只提交编辑动作、目标和必要的输入。查询返回表达式时才生成展示文本。

| 复审点 | 归属及核对结果 |
| --- | --- |
| 条件编辑 | [筛选准备](../internal/app/command_routes.go)与[定位准备](../internal/app/list_find.go)检查同一份字段规则。[条件模型](../internal/app/history_terms.go)处理位置、连接词、替换和取反，[分组模型](../internal/app/history_groups.go)维护嵌套范围。点击切换，显式赋值重复设置保持不变 |
| 草稿和命令面板 | 更新编辑中的定位项后点击连接词，曾把替换误作追加。现在编辑位置跟随原项，移除目标时丢弃该草稿。[面板](../internal/app/reading_presentation.go)按操作选取字段，独立的跳转和代码输入不再阻塞条件操作 |
| 范围和文件 | [只读 Git](../internal/app/object_git.go)取得已应用的范围副本。[列表读取与前后移动](../internal/app/object_ui.go)使用同一历史表和文件列表。原七项对照用例仍参与普通回归 |
| 定位和回执 | `historyLocate` 决定阶段及可执行动作。`cliFindGuard` 校验相同的列表版本。无效草稿、失效目标和已关闭定位的转换在发布前被拒绝。详情交付单独更新阅读现场 |
| 恢复和撤销 | 按工作区保存的条件、固定项、编辑位置和输入恢复。重启不重放动作。筛选撤销和重做保留独立路径限制并恢复相同的提交序列 |

第六轮清单覆盖 2,901 个函数。254 个稳定命令仍有 242 个操作、12 个查询。目标准入仍为 171 个解析指定目标、50 个可用显式目标或前台、33 个要求前台。48 种可用性策略、17 组结果合同。没有登记为 `known-bypass` 的入口。七个混合职责函数在设置和协作管理，逐项保留原审查说明。静态清单不等于原生逐项操作，动态覆盖范围见[验收记录](archive/validation-2026.md#条件编辑与跨入口验收)。

**定位高亮。** 输入时允许在已加载内容中预览。完整扫描结束后，[行投影](../internal/app/history_projection.go)将命中集合交给行文档，是否命中由 OID 决定，片段匹配负责画出位置。[已有回归](../internal/app/reading_consistency_test.go)逐行核对多行消息、Unicode、日期及不可见字段。无效草稿可以显示上次有效结果，需同时检查状态和移动是否受限，不能把保留的高亮计作新输入的命中。

## 测试入口

| 用例 | 检查内容 |
| --- | --- |
| [TestCommandQueryRoutes](../cmd/xggitctl/objects_test.go) | 11 种 CLI 参数到动作和地址的映射、路径转义、视图保护 |
| [TestCLIHistoryLocateOutcomes](../cmd/xggitctl/ui_test.go) | 协议回包到终端退出码和 JSON 的转换，区分主动取消、被拒绝的移动、重试失败与独立筛选结果 |
| [TestCommandQueryRegisteredObservations](../internal/app/command_query_observation_test.go) | 所有注册查询的只读性、Todo 和讨论的公开身份与详情 |
| [HistorySelection、FilterJoin、ReferenceScope](../internal/app/command_query_consistency_test.go) | 真实控件与协议命令、过滤后的结果和保存值、引用范围成功与失败、显式查询与过期请求 |
| [Term 系列](../internal/app/command_query_terms_test.go) | 条件命令传参、定位草稿、命令面板、两种范围的连续编辑、拒绝与回执、长表达式、独立输入和过滤撤销重做 |
| [FilterDetailDelivery](../internal/app/command_query_locate_test.go) | 在列表与详情交付之间固定本机简写、回执、search、find 四种来源的令牌。详情到达后编辑成功一次，更改条件后拒绝旧令牌 |
| [FindToken 系列](../internal/app/command_query_find_token_test.go) | 阅读与列表隔离、改选后返回、切页、索引与精确范围、筛选取消、定位阶段、比较路径、Todo、补全生命周期及校验时不计算命中预览 |
| [LocateTransitions、EmptyLocateDoesNotMove](../internal/app/command_query_locate_test.go) | 同一时点的 GUI 模型、内部状态与 CLI，点击、F3、Shift-F3、前后移动、取消、失败、重试、草稿和零结果 |
| [LocateAdmission、LocateDraftMasksOldActions、LocateScanIdentity](../internal/app/command_query_locate_test.go) | 直接命令和本机协议的拒绝、旧索引错误与进度、草稿遮住旧动作、同条件恢复取消 |
| [LocateRetryDuringFilter、LocateQueuedDirection](../internal/app/command_query_locate_test.go) | 正在筛选时暂停定位动作，回执区分范围，最后一次方向替换、过期回执及循环顺序 |
| [FileOrder、FileSelection、FileRowIdentity](../internal/app/command_query_files_test.go) | 独立遍历 GUI 节点对照 CLI 分页、过滤、排序、目录优先、临时选择、状态和地址 |
| [AppliedHistoryRange](../internal/app/history_range_test.go) | 反向切换分支、同模式不同引用名、显式重试、分支前进、续页、排序失败、过期交付和恢复 |
| [FileList](../internal/app/file_list_test.go) | 等待中改选或取消、分页失效、过滤隐藏选择、预览与补丁、改名和旧比较状态 |

原七项用例保留名称和断言，已删除全部已知差异跳过分支。可对照[首次审查记录](archive/validation-2026.md#命令查询和状态所有权第一轮审查)与[修复后的验证](archive/validation-2026.md#历史范围与文件列表一致性)。
