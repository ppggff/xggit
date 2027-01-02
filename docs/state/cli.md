# CLI、AI 与共读

[功能状态约定](../feature-state-contract.md)的分页，写法和共同规则见该页。结构变化时直接改写对应段落。

## 界面和 CLI 的共同观察边界

| 归属 | 默认值、切换及重启 | 操作与查询 |
| --- | --- | --- |
| 应用连接 | 新安装默认关闭。显式配置同时设置连接和正文读取，切仓、切页、换文件都保留已保存设置。恢复工作区不会触发设置命令。 | `automation.configure`、`automation.status` 和 `ui.state.automation` 的 `enabled`、`running`、`contentRead` |
| 本次运行的报告 | 报告初始隐藏，只对当前连接设置会话有效。重启、关闭服务或重新配置记录后不自动打开。清空须校验原会话且报告已显示。复制、清空绑定同一监听器和内容版本，直接请求、设置、预设和嵌套组合均适用。 | `automation.report` 的 `show`、`hide`、`clear` 及 `clipboard.copy` 的 `cli-usage`，查 `automation.reportVisible`、`automation.usageCount`、`automation.feedbackCount` 及请求结果 |
| 本次运行的页面标记 | 默认无标记。作者与授权、页面、文档或阅读姿态不符时不显示。撤销正文许可移除含行号的组，关闭连接或重启清空所有组。 | `ui.mark.set`、`ui.mark.clear`，查 `automation.markCount` 和获准页面的 `cli.ui.state` |
| 查询与跳转 | 状态令牌、上下文版本、轮询回执和来源引用只对原运行有效。打开目标交由页面功能保存已落位的阅读状态。切换和恢复均不重新发送请求。 | `ui.state`、`ui.commands`、`ui.result`、`automation.context`、`ui.show`，查 `token`、`repositories`、`jobs` 与 `activePage` |

选区引用属于本次连接中的原页面和文件，默认没有，设置与工作区快照不保存。查询 `cli.ui.state` 的 `selection[].ref` 或包含目标的 `targets[].ref` 时，同一文档的 Diff 左右侧、不同起止行以及源码阅读姿态各自取得引用。同一选区且绑定一致时复用尚未过期的引用。`ui.mark.set` 和 `ui.show` 使用前重新核对现场。切页或换文件不重放标记，关闭连接或重启后原引用失效。

外部状态、命令和回执只包含各自允许的字段。远程等待按原请求或页面继续观察，不再提交打开或查找。只读观察本身没有独立页面、等待槽或工作区存档。


[第一轮审查](../command-query-audit.md)记录了四类差异及修复结果。单独查询不得创建业务执行、发起任务或替用户提交草稿。CLI 只返回允许公开的字段。验证时按相同仓库、工作树、页面、版本和读取阶段对照。

- 仓库提供引用，历史页分别持有输入与已生效条件。用 `history.scope`、`history.search`、`task.cancel`、`history.latest` 核对 `history.scope.input/applied`、`history.rows/cursor` 和 `appliedQuery`。切文件保留范围，切页按页恢复。重启按已应用条件重建动态范围，固定版本仍读原范围，不重放筛选或跳转。
- 页内定位默认关闭。`history.find` 的当前命中与 `history.select` 的选择分别观察。核对 `search.locate`、`find`、行高亮和 `selectedTarget`。重启重新计算命中，不恢复扫描任务，不自动向前或向后移动。
- 文件栏模式、排列与选择属于页面，正文和阅读位置属于当前文件。用 `detail.mode`、`files.sort`、`file.select`、`file.view` 核对 `fileRequest`、`files`、`selectedTarget`、`displayedTarget` 和行地址。切页或切文件时按原目标交付，重启只恢复已保存的阅读目标和位置。等待中的选择、视图令牌、分页游标和派生地址不保存。

### 历史条件编辑

添加、替换和删除条件只提交这一项改动，搜索框、路径和日期里没有提交的内容原样保留。读取成功前，条件标签、`appliedQuery` 和 `inputDrafts` 的条件列表都仍描述当前列表，正在读的条件从 `requestedQuery` 查询。读取失败或取消后条件不变，用 `page.query.retry` 重新提交。读取期间继续修改会取代它并保留前一步的改动。`history.scope` 取代未读完的筛选时，产生一个筛选撤销项，一次撤销同时恢复条件和引用。修改条件或排序取代未读完的 `history.scope` 时，新列表使用那次的范围，侧栏选择与列表一致，一次撤销恢复两者。范围读取失败或取消后，侧栏保留没有生效的选择，`history.scope.input` 与 `applied` 不同，之后修改条件仍用已生效的范围。撤销和重做只核对已生效的条件和引用范围，侧栏没有生效的选择和搜索框里没提交的文字不影响能否撤销，也不会被改写。撤销没有改变搜索时，输入框和正在替换的条件不动。搜索变化时，搜索框为空或仍显示原来的搜索，就显示恢复的搜索。已生效的搜索发生变化时，正在替换的条件随之结束，文字保留。`history.condition.remove` 的 `reading.configuration.applied` 只在读取成功时发布，失败或取消的回执不含它。

筛选、固定的定位条件和正在替换的草稿都属于当前页面。新页面默认无编辑目标，追加默认用 AND。切文件不变，切页各自保留。工作区保存原条件和页面输入，重启直接恢复。恢复不执行固定、删除、转换、跳转或重试。连接词操作和命令回执不写入应用设置。

| 操作 | 命令参数与范围 | 查询与恢复 |
| --- | --- | --- |
| 点击 AND 或 OR | `history.search` 或 `history.find` 的 `mode=join`，`target` 指后项，省略 `join` 切换一次。首项没有连接词 | 内部查询的 `historySearch.terms`、`historySearch.locate` 返回 `or`。公开查询的 `search.filter.terms`、`search.locate.terms` 返回 `join` |
| 按查询结果编辑 | 同一命令指定 `scope=effective`。按已生效筛选或包含有效草稿的定位编辑。支持 `append`、`replace`、`join`、`exclude`、`remove` 和四种分组操作。追加和替换的 `query` 是本次表达式，连接词赋值用 `join=and` 或 `join=or` | 以同次查询的 `terms[].index`、`groups[].target` 和 `search.viewToken` 为准。原子提交后定位采用新的固定条件。替换保留连接、取反和括号。无效草稿或过期请求不替换原回执 |
| 编辑固定定位条件 | `history.find mode=edit` 后保留输入和替换位置。修改连接词、分组或排除只作用于固定条件。删除前项时调整序号，删除目标或所在组时丢弃该目标的输入。独立的追加草稿仍保留 | `historySearch.locate` 和 `search.locate` 观察有效条件。页面保存的 `Find.Editing`、`Find.Pinned` 和 `Find.Query` 共同恢复编辑目标、固定条件和草稿 |

定位关闭时 `history.search mode=convert` 拒绝使用隐藏条件。删除最后一个普通条件保留独立的路径和日期限制。明确清空全部筛选才使用 `history.filters.clear`。过滤撤销和重做保留生效查询的条件和范围，普通定位沿用无撤销合同。

### 页面和查找令牌

令牌由前台页面的运行时状态派生。默认不签发给后台页。切仓库或切页后再返回，旧令牌仍然失效。工作区恢复页面的条件、选择、命中和阅读位置，重启重新生成令牌，不重放编辑、跳转或重试。令牌不进入工作区或设置。沿用协议 3 的字段和命令。

| 用途 | 令牌来源 | 应该重新观察的变化 |
| --- | --- | --- |
| 打开、相对导航、标记 | `ui state` 顶层 `viewToken` | 提交选择、文件请求或交付、Diff 侧别、源码预览、目录加载或文件顺序等阅读现场变化 |
| 普通历史定位、筛选和补全控制 | `find.viewToken`、`search.viewToken` 或上一次查找操作回包的 `viewToken` | 已安装索引、表格、提交选择、范围、输入、待移动意图、定位阶段、筛选任务及补全操作代次 |
| 比较表查找 | `find.viewToken` | 比较端点、差距结果、共同提交、当前查找和临时查看。启用“只看当前文件”时还包括路径 |
| Todo 查找 | `find.viewToken` | 仓库内容代次、分支索引、过滤、定位、标签和选中事项 |

`history.search` 或 `history.filters.clear` 安装新列表后，筛选可先达到 `status=complete`。此时页面的 `readiness` 仍可能为 `loading`。核对 `selectedTarget` 和 `displayedTarget`，前者已经指向新提交，后者可能仍在旧提交。单独交付该详情或切换普通历史的文件、预览、排序和 Diff 侧别会更新页面令牌，查找令牌仍有效。初次绘制或自动补全结束不打断查找。

`history.find`、`history.background`、`task.cancel`、`page.query.retry` 沿用现有准入。令牌相同仍须检查前台、授权、输入法、当前任务和动作可用性。已结束的补全操作和旧索引的按钮均失效。显式令牌原样保留，省略时本机入口在异步交接前固定同一份令牌。实际范围或目标发生变化时返回 `view_changed`，不换新令牌补发。

### 已生效的历史范围与文件选择

主历史默认包含全部引用。页面的引用输入可先变化，读取成功后才一起安装查询、索引和生效条件。取消或失败保留原列表，`page.query.retry` 可重试尚未被替代的请求。`history.order` 的顺序和成功回执也在读取成功后生效。`history.load` 续用已安装的索引。

刷新、重启、默认 `history list` 和 `history.latest` 按已生效的引用名重新解析分支，允许读到外部新增的提交。只读查询保留现场。打开首条或自动化 `history.locate` 在主历史内成功落位时，同步更新本次读取发现的引用和工作树信息。用 `history.location.applied` 的 `lifecycle` 核对变化时的 HEAD 和引用数量，同时核对引用徽标和有序提交 ID。检测过期交付的引用版本属于本次请求，重启不保留。

同一文件列表内，`file.select` 被接受后，界面高亮、CLI 的 `files.path`、`items[].selected`、`selectedTarget.path` 与 `xggit://ui/current/files/selection` 跟随本次选择。内部页状态的 `fileRequest` 给出请求和阶段，`file`、`displayedTarget` 与存档保留已安装的文件。取消时高亮回到已安装文件，改选后旧请求不能覆盖它。过滤隐藏所选行时保留选择，匹配列表中可以没有选中行。

变更行使用固定比较和清单路径生成补丁地址，文件树行使用版本与文件路径生成源码地址。只叠加同一次比较的状态与统计。`comparison.configure` 改变比较后，旧的树行标记和行数同时失效，新结果就绪时再显示。单独切换源码预览不改变变更行或文件分页游标，阅读目标的 `viewToken` 仍需重新取得。文件栏默认模式、排列和恢复沿用既有规则。两种模型均从原页面状态派生，不增加设置、命令或存档字段，恢复不重放用户动作。

## 共读地址、可见列表与日期定位

- 阅读位置属于当前标签的文件正文。默认按已安装的阅读侧生成 `relations.displayed`，显式读另一侧的行保留当前侧。文件切换后重算，切回或重启从已保存的比较和阅读位置恢复。通过 `ui.show` 打开固定地址。核对 `ui state` 的 `selectedTarget.path`、`displayedTarget.path/version/side` 和 `relations.displayed`，改名时清单路径与源码路径可以不同。
- 行序、选择和光标属于当前标签的表格。默认显示原列表。普通历史用 `history.select`，比较行用 `comparison.inspect`。固定比较初始选中两端且没有单行光标。比较表无可见光标时 next 从首行、prev 从末行开始，到边界返回 `end_of_window`。切换文件后按适用的比较范围重算，切页保留临时查看，重启只恢复原比较和已保存的列表选项。查询 `ui state --include history,comparison` 的 `history.rows/selectionCount/cursor/window`、比较列表的 `history.view/filter`、`comparison.endpoints/inspectedCommit` 及 `ui/current/list`、`list/selection`、`list/cursor`。使用旧 `viewToken` 操作变化后的列表会被拒绝。
- 日期高亮由当前历史页的 `history.find` 条件、索引与命中集合派生。默认无高亮，换文件保留历史条件，切换标签或重启后按对应页面的条件和索引恢复。扫描未完成时不预先标记整列。核对 `ui state --include search` 的 `search.locate.status/matchCount`。
- 以上修改不增加命令、设置项或存档字段。链接、行投影、校验值和命中集合仅在运行中生成。恢复不重放打开、定位跳转、行选择或临时查看。

## AI 发现和复制

- 应用级 `clipboard.copy kind=cli-ai` 按 `a.prefs.Language` 固定中英文文案与指南语言，带上应用路径、状态目录和实例 ID。SSH 目标由调用方提供。仍只返回剪贴板效果摘要，不保存复制内容、不建立连接、不写入外部目录。切页和重启不重放，应用语言沿用原设置。
- `guide` 与 `--help` 是离线查询，`--lang zh|en` 仅影响当前调用，未指定时按终端语言选择。`inspect URI` 的 actions、relations、regions 为即时投影，显式请求的原视图动作可用性可查 viewActions。原 `ui state --include actions` 保持原有字段。查询不移动焦点、不追加导航。

### 本机 CLI 使用记录

- `cliUsageRecording` 是应用偏好，默认为关闭。设置和命令共用 `settings.edit` 布尔字段与 `settings.apply`。未提交的草稿可恢复，不能启动记录。保存后的选择随应用恢复，切仓、切页、切文件均保持。开关不改变连接权限，不单独启动服务。
- `automation.status` 和 `ui.state.automation` 的 `usageRecording`、`usageActive`、`usageCount` 分别表示偏好、实际启用状态、在内存中保留的条数。`xggitctl status --brief --json` 公开 `usageActive` 和本机反馈入口。`clipboard.copy kind=cli-usage` 从当前服务复制报告，在任一收集项开启时生效，回执不含报告正文。
- 记录属于当前应用连接和当前启用时段。关闭记录、停用连接或退出会清空记录，重启后依照偏好从空集合开始。恢复不重放调用或剪贴板写入，不从旧时段接收迟到回报。用户已经复制的报告不随内存清空。

### AI 主动反馈

- `cliFeedback` 是应用偏好，默认关闭。`settings.edit` 修改草稿，`settings.apply` 保存后独立于 `cliUsageRecording` 生效。切仓、切页、换文件不改变开关，恢复草稿不启用，重启按已保存选择开启空的接收时段。仅反馈开启时不产生调用记录。
- `automation.status` 及 `ui.state.automation` 提供 `feedbackEnabled`、`feedbackActive`、`feedbackCount` 和 `reportVisible`。本机「设置 → 命令行与自动化」用 `automation.report kind=show|hide|clear`。只有展开时允许清空，清空两类数据并更新收集代次，开关不变。预览只在当前设置会话的连接分类显示，不持久化、不重放。`clipboard.copy kind=cli-usage` 可复制两类数据，原始文字不进入命令回执。
- `automation.report` 清空失败不产生已清空的回执。已接收的内容、去重记录、预览、收集时段和报告版本保持不变，原设置会话可重试。关闭某项时仍立即停收并清除该项，关联的旧调用标识随调用记录清除。配置同步可以重试未能发布的关闭状态。沿用原有查询、默认值与会话归属，无新增偏好或存档字段。
- 开始操作后收到反馈或调用记录，即便最近 200 条的总数未变，旧的清空和复制也不得处理新记录。重复反馈没有新增内容，不使手势失效。设置里的普通输入不依赖报告版本。组合等待中仍核对开始操作时的报告，失效时保留已提交步骤及其回执，不重放。
- `feedback send` 提交的主动反馈按问题去重，不设条数上限，`status` 只返回 `feedback.enabled/localOnly/help`。关闭接收清除反馈，关闭调用记录清除自动记录及反馈中的 `callId`，停用连接或退出清除两者。客户端不能读取和清空记录。已复制文本仍由系统剪贴板管理。

### 文件批量、字节范围和行内续读

- `file read PATH...`、`file read PATH --offset N --length N` 和 `read URI` 走只读对象查询，状态仅存在于调用和返回值中，不写设置、不改变当前文件或焦点、不追加导航。切页和重启不重放，使用固定版本地址可重新读取同一提交。查看现场仍用 `ui state` 的 `viewToken` 和 `displayedTarget`。
- 单路径保留 `git/blob` 地址，`git/blobs` 的路径集作为同一请求参数传入，每个结果返回独立地址。`items[].status/complete` 区分失败和未读完。字节读取只返回指定范围与 `source.size/offset/encoding/data/eof`，不签发讨论锚点。分页中的 `source.lineByteOffset/partialLine` 表示行内位置及是否分片，`returned` 只计已完成的行。`--all` 自动合并，内容变动时拒绝跨版本混拼。

## 本机 CLI、地址和主历史首条

| 归属 | 保存与恢复 | 命令和观察 |
| --- | --- | --- |
| 应用连接 | `localCLIEnabled` 默认关闭。旧授权开关不迁移为开启，保留旧工作区草稿字段用于无损往返。新草稿切页、重启可恢复，保存成功才开关监听及正文能力 | `settings.open`、`settings.edit`、`settings.apply`、`automation.configure enabled`、`automation.status`、`clipboard.copy kind=cli-connection`。CLI 用 `status` 查询 instanceId、runId 和 protocol |
| 仓库别名 | 按目录条目保存为目录的命名空间别名，首次由末级目录和可用的远端名生成，冲突加编号。无应用设置。切仓、改显示名、重启保留已保存值 | `repo list` 的 alias、id、sourceId、location、worktrees。`repo alias OLD NEW` 走 `catalog.edit` 的 target 字段 |
| 文件整读和工作区比较 | 查询参数仅本次有效，默认分页，不写设置。切页和重启不恢复查询或重放比较。显式展示仍沿用当前页面的 `ui.show` | `file read`、`commit files`、`diff files/read`、`workspace list` 可加 `--all`，观察 `pages/total/returned/complete`。`HEAD WORKTREE`、`HEAD INDEX`、`INDEX WORKTREE` 返回 `scope/head/includesUntracked`，显式 `compare … --path` 后查 `ui state` 的 `displayedTarget.scope/old/new/path` |
| 主历史 | 保留原查询和行序，刷新后以 OID 保存选中项。切页或重启恢复这个提交，绝不重新执行 latest 或把它替换为 HEAD | `history.latest`、`history.locate` 和 `history.select`。`ui state --include history,files` 的 history.cursor、selectedTarget、displayedTarget、viewToken。定位回执另查 arrivedTarget 和 stillCurrent |
| 文件和视口 | 当前文件沿用既有页面阅读状态。实际可见行、当前焦点、选择版本、标记、短期来源引用与操作回执均不作为设置，切换后需重新核实现场，关闭连接时清除临时标记与操作表 | `ui.show`、`file.select`、`ui.mark.set/clear` 和列表查找。`ui state` 的 regions、relations、selectionToken、selection、visible、lines、focus、markCount。`ui result` 只查本机已接纳操作 |
| 已发布讨论 | 新建或回复时共享 CLI 作者，既有作者和已发表内容保留。使用原协作存储和幂等收据，重启不重发 | `todo.create`、`todo.update`、评论发布命令。CLI 用 `todo list/show`、`receipt get` 查 address、ref、revision、requestKey 等适用字段 |
