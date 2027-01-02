# 历史、筛选与定位

[功能状态约定](../feature-state-contract.md)的分页，写法和共同规则见该页。结构变化时直接改写对应段落。

## 历史窗口与命令归属

| 归属 | 稳定命令 | 默认、切换与恢复 | `ui.state` 核对 |
| --- | --- | --- | --- |
| 当前页的筛选和范围 | `history.search`、`history.filter.add`、`history.filters.clear`、`history.condition.remove`、`history.scope`、`history.order` | 新主历史包含全部引用，默认输入类别为提交。切换文件保留本页输入。切页和重启分别恢复草稿与已应用条件，失败保留已显示的列表。 | `historySearch`、`referenceScope`、`requestedQuery`、`failedQuery` |
| 当前页的窗口和选集 | `history.select`、`history.fold`、`history.load`、`history.find`、`history.background` | 初始无折叠，定位关闭。重建列表时按已加载数、顶端提交、已选提交和焦点身份找回阅读位置。折叠可隐藏光标，选择仍有效。命中、预览、补全和任务在运行时重新计算。 | `historyWindow`、`graph`、`selectionState`、`selectedTarget`、`displayedTarget`、`readingPending`、`historySearch` |
| 仓库及原页面的跳转 | `history.main`、`history.latest`、`history.locate`、`history.related.open`、`identity.search`、`search.navigate` | 只有成功落位才更新目标和最近访问。重启按已保存的页面目标恢复，不重新执行定位、建页或步进。切换文件不引发跳转。 | `locationRequest`、`resultNavigation`、`selectionState`、`relatedOrigin` |
| 文件历史页 | `file.history.configure` | 新页默认只看该文件，跟随选项沿原请求或已保存查询恢复。选项随页保存，变化时按需重读历史或详情。 | `onlyFile`、`effectiveOptions`、`fileHistoryStart` |
| 工作区标签类型 | `history.columns` | 新工作区使用内建列。历史与比较各用对应标签类型的布局，切换文件不变。恢复时校验列值并直接安装。 | `historyColumns` |
| 应用设置 | `history.graph.spacing` | 默认 24 点，允许 16 到 48 的整数。所有窗口和页面共用，保存失败保留原值。 | `layout.graphLaneSpacing` |

除已有的图间距偏好及搜索、最近访问等独立记录外，上述页内值不写入应用设置。任务代次、查询令牌和原生组件状态不跨重启保存。

## 历史筛选进行中的编辑

普通历史页拥有已应用列表、提交的筛选请求和独立的定位输入。默认无待处理请求。切文件保留，切页随原页面保留。可编辑性、进度按钮和任务代次只在运行时派生，不进设置。重启按已生效条件装入列表，恢复的未完成请求标为中断。只有显式重试才重新提交。

| 页面状态 | 操作和观察 |
| --- | --- |
| 可替换的筛选正在读取 | `history.find` 编辑保留原筛选。用 `history.search` 编辑已显示条件或用 `history.filters.clear` 清空会取代旧请求。定位移动、取消定位、重试和 `history.background` 暂停。仅 `task.cancel` 可按原代次取消筛选 |
| 刷新来源或列表、排序、翻页、恢复 | 只读保留原列表。暂时禁用定位输入和条件提交，拒绝时返回 `view_not_ready`。完成后重新获取查找令牌 |
| 筛选取消或失败 | 已应用列表保持不变，按原查询的重试资格显示 `page.query.retry`。重试成功后按新列表重算定位 |

内部状态 `historySearch.canEdit` 表示可提交编辑，`filterStatus` 报告 `running`、`complete`、`canceled` 或 `failed`。`filterAction` 可为 `cancel`、`retry`，无动作时省略。筛选和定位分别报告自己的动作。

`ui state --include search,find,actions` 的 `actions` 中，`ui.find`、`ui.filter` 表示编辑准入，`ui.background` 表示补全准入。`search.filter.requested` 与已显示条件分开，`canCancel` 与 `canRetry` 对应当前筛选的可用操作。新操作获准后旧的等待回执返回 `view_changed`。只修改定位时，原筛选仍可交付。

## 大历史定位的运行时数据

定位输入、模式和当前命中仍归页面，默认不启用定位。切文件保留，切页按各自的条件与索引处理。重启安装已保存的输入和当前命中，再计算结果，不重放前后跳转。比较列表保留独立输入。解析结果、高亮规则、正文块号和命中切片仅供运行时读取，不增加设置项、存档字段或命令。

控件和 CLI 仍使用 `history.find`。通过 `ui state --include history,search,find` 核对 `history.rows/cursor/selectionCount`、`search.locate.status/matchCount/currentIndex/currentTarget` 和 `find.mode`。预览只覆盖已加载内容，完整数量以 `status=complete` 为准。切换筛选或索引后不沿用旧扫描的结论。

完整定位的有序命中、按提交 ID 判断是否高亮的集合和不可见字段提示均由当前页派生。默认为空。切换文件不改变历史范围，改变筛选时按新索引重算。恢复时跟随分支的页面使用重新读取的引用，固定版本保留原提交范围。定位和 `history.load` 都使用与 `historyWindow` 相同的查询。按提交 ID 找回当前命中，序号可以随新提交变化，不重放上一个或下一个命令。已筛选范围的加速路径不新增设置、命令或持久化数据。

## 比较详情与搜索选择

普通切页保留当前临时查看，重启恢复原比较。显式请求整个比较的 `ui.show` 跳过正在临时查看的标签，优先复用显示相同完整比较的页面。核对 `ui state` 的 `displayedTarget.old` 和 `displayedTarget.new`。固定单文件比较的 `detail.mode`、`page.refresh` 保留原侧别和改名前后的路径映射，用 `displayedTarget.path` 核对实际源码。

`search.open` 等待恢复期间，`search.select` 改选会使先前的跳转失效。等待和占位行只属当前页面运行期，不存储、不重放。无新增设置或命令。

## 休眠主历史和文件定位

`history.latest` 和自动化的 `history.locate` 可以从其他标签直接读取尚未恢复的主历史。`history.select` 安装实际选中提交。失败、取消或用户切走时不接管前台。筛选、查询和所选提交属于历史页，重启按快照恢复，不重新执行定位。只读查询不激活标签。

`file.blame` 的路径、版本、选中行和视口属于该标签，由 `internal/feature/blame` 保存和恢复。选中行同时存行号和位置，重新读取后按行号找回。空选择时 `blame.move` 的 `first` 和 `last` 直接选首行或末行，四种相对移动首次仍选第 1 行。`blame.select`、`blame.move`、`blame.open` 和 `blame.columns` 是稳定命令，结果查询 `ui state` 的 `blameNavigation` 和 `blameColumns`，恢复时不重放。重启后直接恢复注释列表，读取成功后 `ui state` 的 `readiness` 为 `ready`，无需切换标签或打开文件正文。

`search.open` 和 `ui.show` 共用已验证的文件阅读页。明确行号时定位到原文件对应行，未提供行号时保留阅读位置。切换文件或标签后，阅读选项和草稿仍属原页面，重启沿用页面快照，不重放打开请求。通过 `ui state` 的 `page`、`displayedTarget`、`readiness` 和 `read xggit://ui/tabs` 的 `items[].id`、`active` 核实结果。不新增设置或持久化字段。

## 类型变更与历史日期范围

`file.select`、文件栏选择和前后导航沿用页面的当前路径。类型变化的两个补丁段属于同一项，切换文件、页面和重启后按原版本与路径重新读取，保留原有目录展开状态。文件地址和路径两种 `diff read` 均保留 Git 输出，包括子模块提交 ID。查询继续使用 `ui state --include files,diff`。

日期属于原页面的定位或筛选条件。`history.find`、`history.search` 和 CLI 的 `ui find`、`ui filter` 在同一历史范围按提交者时间判断成员，`ui state --include search` 报告命中数量与完成状态。切换文件保留条件，切页或重启沿用原恢复策略。以上修复不新增设置、默认值或持久化字段，不重放用户操作。

## 组合搜索、定位和后台补全

`history.find` 的条件和当前命中属于页面，窗口隐藏或最小化不会暂停当前页的定位。切换文件继续定位，切页时取消旧页面等待中的定时回调，返回该页后按现有条件和索引继续。重启只恢复已保存的输入与位置，重新计算命中。防抖定时器属于当前窗口，默认不存在，不保存到设置或工作区。

普通历史启用定位后，内部查询 `historySearch.locateStatus` 和 `historySearch.locateAction` 报告阶段及当前进度按钮的命令模式。没有可用操作时省略该动作。CLI 的 `find.status`、`search.locate.status` 与前者一致，两处 `canRetry` 只在允许重试时为真。轻量 `find` 不带输入或错误原文。切回过滤后，`search.locate.status` 为 `inactive`，方向操作返回 `locate_disabled`。比较表和 Todo 仍使用各自的本地查找。

| 定位阶段 | 按钮、回车、F3 与前后移动命令 | 允许的进度操作 |
| --- | --- | --- |
| `running` | 完整顺序待定时只记录最后一个方向。顺序已就绪时可改选正在加载的目标 | `cancel` |
| `complete` | 按提交 ID 在完整序列中循环。零命中时控件和快捷键停用，显式命令成功返回空结果 | 无 |
| `invalid` | 禁止移动，命令返回 `search_invalid` | 无 |
| `canceled` | 禁止移动，命令返回 `search_canceled` | `retry` |
| `failed` | 禁止移动，命令返回 `search_failed` | `retry` |

历史列表读取期间暂停定位移动、取消和重试，命令返回 `view_not_ready`。在其余阶段，不适用的取消或重试返回 `invalid_arguments`。拒绝发生在发布前，不改工作区、滚动请求、任务及上一条回执。重试按当前生效范围重新计算，不重放移动。进度动作和待执行方向默认均为空，只在运行期有效。筛选重试和后台重试仍各自判断，`historySearch.retry` 仍是后台补全的尝试次数。

`history.search` 成功后按新列表定位，`task.cancel` 取消筛选或筛选失败后继续使用原列表。取消定位沿用 `history.find mode=cancel`，重试用 `mode=retry`。主动取消的标记只属于本次运行中的页面和定位条件。翻页、刷新、切页返回以及筛选成功、失败或取消都保留该标记。重试、清除或修改定位条件后解除。当 `search.locate.status=canceled` 时，`history.find` 的 next、previous 方向和 CLI 对应操作均返回 `search_canceled`，即使已有局部命中也不移动当前目标或滚动位置。按钮、回车及 F3 的两个方向均停用。标记不写入工作区或设置，重启按保存的条件重新计算。CLI 的 `ui find` 和 `ui filter` 共用这些命令。通过 `ui state --include search,find` 分别观察 `search.locate.status`、`search.locate.matchCount` 和 `search.filter.status`。读取状态和等待回执不触发搜索。

普通历史页的定位草稿不完整时，`search.locate.status` 为 `invalid`。按上次有效条件显示的命中只供参考。`history.find` 的前后移动在命令准备时返回 `search_invalid`，失败的扫描返回 `search_failed`。两者都保留当前命中、阅读位置和原回执。未完成的草稿会撤销排队中的跳转。补全草稿后按有效条件继续搜索。沿用页面输入的保存与恢复规则，不新增设置，恢复时不重放跳转。

历史操作回包的 `mode` 取自当前页面，`scope` 区分 filter、locate、background。定位期间筛选的 `matchCount` 属于 filter，`locateStatus` 说明关联定位扫描的状态。使用 `--wait` 时等待关联扫描结束，定位命中数从 `search.locate.matchCount` 读取。筛选取消时 `search.filter.status=canceled`，`canRetry` 反映实际可用性。原生 `historySearch.stopped` 与 `failure` 区分取消和错误。

行高亮和正文预览由页面的当前查询派生，初始为空，切换文件不变，切页独立，条件或索引变化即失效。当前命中只在目标行可以显示时更新。未安装的跳转与 CLI 回执绑定原前台选择，切页返回仍使旧请求失效。重启按工作区条件重算，不保存预览、命中集合或任务，不重放移动和重试。沿用既有历史命令，无新增偏好。

本机 `history list --expr` 读取独立 Git 结果，无页面状态。日期查询以当前仓库绑定下的提交者时间为准，旧 Git 的兼容路径在建立命中索引后才分页，沿用查询和恢复合同。前台 `ui filter set --expr` 使用 `history.search mode=set`，替换全部附加条件并保留文件历史的固定路径。清空沿用 `history.filters.clear`，取消按任务身份提交 `task.cancel`，重试沿用 `page.query.retry`。`ui find set --query` 对应 `history.find mode=set`，`--expr` 用 mode=expression，均可从过滤模式直接定位。clear 清除定位，普通历史的前后移动等当前条件的全量命中再执行。待移动方向属于本次页面定位，取消、改条件、切页或重启时失效。两种范围的增删和分组均向原命令提交编辑动作，AND 追加保留两侧顶层 OR 的分组。convert 要求定位已开启且条件有效，取两者交集。补全沿用 `history.background`。

`ui state --include search` 显式返回有效条件、可复用表达式、组目标、当前命中、进度和可重试状态。filter.requested 单独描述未安装条件。find 轻量投影不带原文。搜索令牌、回执、等待和进度只在运行时有效，默认无等待，换页或重启不重放。无新增应用设置。工作区按原页面恢复条件和阅读位置，标记和后台补全依旧按各自生命周期处理。

条件栏的高度、连接词及括号样式从页面条件和主题派生，不进设置。默认 AND，点击沿用 `history.search` 或 `history.find` 的 mode=join，target 为后项序号。通过 `historySearch.terms` 和 `historySearch.locate` 读取 or、exclude、open 和 close。页面工作区、过滤记录、收藏、撤销恢复原条件，不补发操作。

两种命令都支持 mode=expression 整行替换、mode=group 按包含首尾的序号区间（如 `0:2`）分组。ungroup、negate-group 和 remove-group 的 target 为起点、终点、起点处的左括号序号，例如 `0:2:0`。均从零计数。复制表达式沿用 `clipboard.copy`，kind=condition，target 为 expression 或 locate-expression。草稿的提示见 historySearch.syntaxHint。未完成定位的上次有效条件随该页 Find.PreviousTerms 恢复。

`search.input` 的 target 形如 `mark:filter:0` 或 `pair:locate:0:2:0`，分别选择端点、选中一对括号。selectionMode、selection、pair 仅在 historySearch 中按原页及条件内容显示。默认无选择，换文件保留，切页各自独立，切模式、替换条件或重启后清除。

- 过滤与定位草稿、编辑目标、已应用条件、正则和逻辑命中归历史页。默认综合、无条件，切文件保留，各页独立。工作区安装原始条件及阅读位置，不模拟回车、展开或选择。搜索记录及收藏按仓库保存整组过滤。无新增偏好。比较表格沿用自己的单独输入。
- `search.input` 编辑草稿或以 `target=term:0` 编辑首项。`history.search` 的 mode 可为 append、replace、remove、join、exclude、convert，target 是从 0 起的字符串序号。未指定 mode 的旧调用沿用替换语义。branch 是引用过滤，ref 仍为跳转。位置、日期及哈希的类型键分别是 path、date、hash。
- `history.find` 支持定位模式和方向，kind 和 regexp 选择字段与正则，pin、edit、join、exclude、remove 编辑固定项，cancel、retry 控制当前查询。对原筛选结果的临时定位不提交新过滤。查看 `ui.state.repositories[].pages[].historySearch` 的 terms、locate、edit、incomplete、stopped、failure 和 `inputDrafts.Find`、`appliedQuery`、`historyWindow`。CLI 定位在结果尚未完整时给出 incomplete。
- `history.background` 的 pause、resume 作用于仓库会话，默认允许补全，切换页或文件不解除暂停。hide、retry 针对原页面和代次。查看 historySearch 的 loaded、total、retry、paused、hidden 与 `ui.state.activity.jobs`。关闭仓库取消任务，重启不恢复暂停、缓存、退避计时和浮层。用户取消搜索仅终止此次查询，过滤使用 `task.cancel` 和 `page.query.retry`。已应用结果在新查询成功前保留。

## 搜索与阅读反馈

以下页面字段均相对 `ui.state.repositories[].pages[]`。本轮不增加应用设置或新存档字段。换页、换文件和重启沿用原工作区的草稿、选择、阅读位置与已应用查询，恢复不重放操作。

- 仓库搜索记录沿用 `ui.state.repositories[].searchRecords` 与 `searchRecordCount`。历史和代码搜索共用 `layout.panel` 的 search-records、`search.input`、`search.replay`、`search.record.manage`。弹层的键盘候选和清除确认是临时控件状态，默认未确认，关闭后释放。筛选中隐藏清空入口。菜单确认只提交一次 clear-recent，取消或令牌失效不改变记录。收藏和单条删除仍按记录 ID。
- 当前页用 `history.search` 提交代码输入，`page.query.retry` 重试原请求，查看 `draft`、`failedQuery` 和 `appliedCodeQuery`。零结果的修改搜索词与搜索记录入口分别使用 `ui.focus` 的 search-input 和 `layout.panel`。操作不自动执行搜索或修改结果区域的比例。
- `search.select`、`search.navigate`、`results.open`、`results.export` 沿用当前结果身份。查看 `resultNavigation.selectedCount`、`displayedContextPath` 与 `displayedContextLine`。提示文字和当前缩放的可见性只驻留在组件内。Blame 使用 `blame.select`、`blame.move` 和 `resultNavigation.line`，命令输出沿用 `reader.control` 与 `ui.state.commandOutput`。尺寸变化不触发切换匹配或选择命令。
- Blame 人物菜单默认关闭，只属于当前页面挂载。角色与身份来自当前文档该提交首次出现的行，换页、改选或换文档使旧菜单失效。切回和重启不重放动作，不写设置。继续使用 `identity.search` 和 `clipboard.copy`，以 `resultNavigation.line`、原命令回执及搜索目标核对结果。
- 版本文件缩写、Blame 页签标题、Git 对象类型是显示值。沿用 `navigation.files.filter`、`navigation.files.activate`、`page.activate`、`tag.open` 和 `clipboard.copy`，从 `ui.state.versionFiles`、页面 `resultNavigation`、`tag` 核对原始身份。完整路径和对象 ID 保持不变。

## 历史定位与比较展示

以下字段相对 `ui.state.repositories[].pages[]`。显示偏好属于页面，切换文件不改变，切换标签独立保留，重启直接安装工作区快照，不写应用设置，不重放动作。

- `history.fold` 的 `mode=reveal` 无需 target。仅在已选光标被折叠时生效，校验原页、投影与隐藏光标，只展开包含它的合并，居中原行，保留文件和选择。查看 `graph.cursor`、`graph.cursorVisible`、`graph.collapsedCount` 和 `reading`。失效时拒绝，不换页、不读取新详情。
- `layout.panel` 使用 `panel=comparison-compact` 和 `visible`，仅固定比较生效。默认关闭，存为 ComparisonCompact，查询 `comparisonOptions.history.compact`。展开差距期间保留选择但按原分隔尺寸显示。关闭差距后恢复紧凑选择，详情最大化独立。
- `panel=comparison-metadata` 只在已展开信息且双端比较就绪时设置，默认关闭，存为 ComparisonMetadata，查询 `comparisonOptions.metadata`（省略即关闭）和 `commitInfoOpen`。不适用的页面拒绝写入。临时查看提交保留原比较和两项偏好。
- 同名工作区、页签标题、归属、定位范围和空态只从现有数据生成。操作沿用 `worktree.activate`、`page.activate`、`comparison.pin`、`comparison.swap`、`comparison.inspect`、`history.find`、`history.load`、`history.select`、`layout.panel` 的 commit-info 与比较范围开关，以及 `detail.mode`。查看 `worktree`、`comparisonOptions.endpoints`、`comparisonOptions.history`、`historyWindow`、`loadedFileCount`、`detailMode` 和 `detailState`。慢读提示与弹出菜单仅在当前显示期间有效，结束、换页或重启不恢复。

每个交互都要说明状态属于应用、仓库、页面还是当前文件，记录默认值、保存位置，以及切换文件、切换页面和重启时如何恢复。用户动作进入稳定命令，控件和 CLI 共用同一执行过程。恢复时直接安装保存的数据。

| 状态 | 保存与恢复 |
| --- | --- |
| 应用设置 | 保存界面偏好、连接配置和用户授权；重新启动后按保存值生效。 |
| 工作区与页面 | 各页独立保存查询、选中项和阅读位置。还原到对应仓库、页面和文件，异步读取在结果返回时核对归属。 |
| 行内讨论 | 讨论及锚点属于仓库，草稿按页面与来源保留。重开后恢复阅读和编辑状态。 |
| 终端现场标记 | 属于当前作者、页面和正文版本，重启或现场变化后失效。 |

每项改动需要记录对应的稳定命令、可查询字段以及失败时的结果。验证应覆盖命令入口、切换和重启。新增事件 API 或 UI 包时，也要扩展命令边界检查。[命令注册与状态清单](../command-contracts.md)

操作历史属于应用。切换仓库、页面或文件时保留，重启时读取已保存的记录，将未完成的操作标记为中断。沿用 `operations.open`、`operations.clear`、`operations.receipts` 与 `ui.state.operations`。清空记录不清空工作区，迟到的任务结果不能恢复已删除的记录。编码后的记录副本与上次工作区快照大小只用于运行时分配，不新增设置、命令或查询字段。工作区继续按原页面和文件恢复。

SSH 公钥配置提示是打开 SSH 仓库时按当前界面语言显示的静态说明。切换页或文件、重开面板或重启后都按同一规则生成，无新增设置或恢复状态。窗口沿用 `repo.ssh.dialog`，测试与打开沿用 `repo.ssh.probe` 和 `repo.ssh.open`。窗口开关、连接草稿与探测结果沿用 `ui.state.panels.ssh`、`ui.state.inputDrafts.ssh` 和 `ui.state.sshProbe`。

「SSH 配置说明」属于打开中的 SSH 面板。只在面板可见时执行 `repo.ssh.help`，使用发起时的面板会话，接收固定的 README 章节地址。浏览器接收请求后返回 `ssh.help.opened` 效果，交接失败时返回命令错误。可用性可从 `ui.commands` 和 `ui.state.panels.ssh` 查询。草稿照常保存和恢复，链接没有默认设置或独立持久化，换页、换文件、重开面板或重启均不重放浏览器打开动作。

仓库浏览属于当前打开的应用面板。无路径的 `repo.open` 打开窗口，默认本地、过滤为空、隐藏点目录。从当前本地仓库的上一级开始，其他情况从本地主目录开始。切换到已保存的 SSH 连接从该账号的主目录开始。`repo.browse` 的 `source`、`address`、`go`、`home`、`up`、`refresh`、`enter`、`select`、`filter`、`hidden` 和 `close` 更新面板。过滤不区分大小写，只作用于当前目录。成功换目录时清空过滤和选择，隐藏开关保留到关窗。读取失败保留同一来源已显示的目录。`ui.state.repositoryBrowser` 返回来源、地址、目录、可见项、选择、过滤、加载状态和会话令牌。选择的来源随正式 `repo.open` 或 `repo.ssh.open` 使用，令牌防止把过期选择带到新窗口。切换页面或文件不写浏览状态。关闭和重启都释放浏览状态和任务，不恢复面板、不重放读取；已打开仓库沿用原工作区恢复。

排序用 `repo.browse` 的 `sort` 模式，`target` 取 `name-asc`、`name-desc`、`modified-asc` 或 `modified-desc`。默认名称升序，在当前窗口换目录或来源时保留。未知修改时间排在已有时间之后。`repositoryBrowser.sort` 和 `entries` 返回当前排序和可见条目的名称、时间及符号链接状态。排序和显示隐藏文件夹只改变当前列表，不提交目录读取。

路径历史属于应用设置，默认空。以本地或 SSH 端点身份分组，只保存成功访问的目录，去重后最近访问在前。`repositoryBrowser.history` 返回当前来源的历史路径，`repo.browse` 的 `history` 模式选择其中一条并沿原任务读取。保存失败保留已显示目录和上次历史。重启直接加载历史，切换页面或文件不改变历史，也不重放访问动作。

列表的 `..` 在有上级时固定为首行，不参与过滤、排序或目录元数据列表。单击选择后可双击或回车进入，稳定操作为 `repo.browse` 的 `enter`，`target` 为 `..`。路径框内的历史和隐藏图标沿用原命令与归属。

仓库管理的「浏览…」用 `repo.browse` 的 `catalog` 模式绑定当前管理面板、来源草稿和连接，从已有仓库路径或该来源的主目录开始。`repositoryBrowser.catalogDraft` 返回目标草稿。`choose` 确认时沿原草稿合同填写所选位置和连接，仍由管理面板的保存命令登记或修改仓库。取消或草稿被替换时不提交浏览结果。重启只恢复已保存的管理草稿和路径历史，选择窗口默认关闭。

窄窗标题栏按当前宽度分配仓库菜单和操作按钮的空间。切换仓库沿用 `repo.activate`，当前仓库可从 `ui.state.activeRepository` 查询。重新启动时从工作区恢复已选仓库。

主界面的「+」菜单是临时控件，默认收起，菜单展开和光标不保存。切换仓库、页面或文件后按当前标题栏投影构建菜单，重启直接读取已保存的目录登记数据。首项「新增…」与 `⌘O` 共用无路径的 `repo.open`，窗口状态见 `ui.state.repositoryBrowser`。已登记项来自 `ui.state.catalog.data.entries`，按 `ui.state.catalog.data.sort` 排序、排除归档项，每项按 `defaultSourceId` 调用 `catalog.activate` 的 `repository` 参数。已打开仓库继续沿原工作区恢复，恢复时不重放菜单动作。

整窗缩放属于应用设置，默认 100%，支持 75% 至 200% 的预设级别。视图菜单与原生快捷键调用 `interface.zoom`，`direction` 为 `in`、`out` 或 `reset`。`ui.state.layout.interfaceZoom` 返回百分比。保存成功后应用新倍率，重启直接载入保存值。切换仓库、页面或文件继续使用同一倍率，现有字体和字号继续作为渲染基准。

分区字体覆盖属于应用设置，缺省时分别沿用区域已有的字体和字号。开着的设置草稿随工作区恢复。`settings.edit` 的字段名为 `typeface.<区域>.family` 或 `typeface.<区域>.size`，区域为 `chrome`、`sidebar`、`history`、`files`、`detail`、`diff`、`source` 和 `blame`。空字体或字号 `0` 表示继承，支持 9–30 点。由 `settings.apply` 保存。查询使用 `ui.state.layout.typefaces` 和 `ui.state.settingsForm.typefaces`。草稿恢复只安装数据，应用设置后不重放页面操作。

快速跳转属于当前工作区，默认关闭。新打开时绑定当前仓库与页面，采用空查询和「全部」。候选缓存和仓库引用只属于这次打开，查询普通文本或改选「提交」时同步纳入已载入的提交。直接通过 `panel.close` 关闭或在候选激活后协调关闭时解绑仓库。恢复关闭状态不绑定仓库。重启按工作区恢复面板、查询、分类与请求选择，再按恢复后的来源重建候选。切换仓库或页面后沿用原目标和投影校验，不新增设置。快捷键和按钮共用 `navigation.open`，编辑与选择沿用 `navigation.input` 和 `navigation.select`。`ui.state.navigator` 的 `token`、`selected`、`count`、`total` 和 `candidates` 继续描述当前查询。

同一仓库的标签共用前进和后退记录，缺省为空，最多保留 100 项。切页或切文件时按实际到达的目标记录，关闭页面后去掉它的访问项。重启按原工作区保存的页面和位置恢复，不执行跳转，也不把面板的请求选择当成已访问目标。最近浏览仍保存在原设置中，不增加开关。沿用 `navigation.back`、`navigation.forward` 和 `navigation.recent.open`，从 `ui.state.repositories[].navigation` 查询 `index`、`count`、`back`、`forward`，从 `recentPages` 查询可重新打开的目标。快速跳转内的 `requestedSelection` 与当前有效的 `selected` 可分别查询。

类型弹层的打开、筛选和光标属于当前面板控件，关闭、切换或重启后按关闭状态安装。点击输入框内的 `/` 或在输入起点按 `/` 打开弹层。确认类型或点击框内类型标记恢复「全部」，都经 `navigation.input` 更新 `ui.state.navigator.category` 并保留查询草稿。类型标记随已保存的分类派生，默认「全部」时省略。过期视图和动作直接丢弃，业务失败使用原命令错误。哈希查询在「全部」或「提交」分类可派生版本文件候选，继续保留原首选定位项。候选的 `activation` 使用 `navigation.files.open`，传入可选 `revision` 及原 `repository`、`worktree`，打开后在 `ui.state.versionFiles.revisionDraft` 可查询。版本改变会使旧文件清单和读取代次失效。版本草稿随选择器恢复，文件清单由 `navigation.files.load` 显式读取。

远程更新事务属于当前安装和状态目录，切换仓库、页面或文件沿用同一记录。默认没有待安装事务。事务阶段保存在更新日志中，当前进程的 MyGo 换包助手仅在内存中记录。`updates.check`、`updates.install` 和 `app.restart` 是面板和活动入口共用的命令。`ui.state.updates` 提供 `phase`、`swapOnExit`、`recoveryAvailable`、`healthChecking` 和 `healthError`。重启后恢复工作区，仅新版可在实际校验后确认原事务。重启结果的 `updateRelaunchRequested` 表示已请求框架重开，后续取消命令跟踪也会保留这项事实。

同一状态目录只有一份更新日志，可能来自另一个位置或标识的 xggit。读取时按以下规则处理，不改写日志：

| 日志内容 | 处理 |
| --- | --- |
| 属于另一份安装，已结束（`healthy`、`failed`、`recovered`） | 按本安装没有事务处理，检查和安装照常可用。本安装下次更新时换成自己的事务，从那时起对方的恢复工具不再可用，确认健康后清理旧备份 |
| 属于另一份安装，尚未完成 | 检查、安装和恢复入口停用，避免覆盖对方的恢复材料。面板可以打开，显示对方的应用位置、恢复工具和还原范围，`ui.state.updates.unavailable` 带应用位置 |
| 无法解析、字段不合法或阶段未知 | 检查和安装停用，打开面板时报告「更新恢复记录无法读取」 |

更新面板的发布说明属于当前运行的更新候选。`updates.check` 收到候选后，更新面板默认以只读 Markdown 显示说明。`ui.state.updates.candidate` 可查询对应版本。切换仓库或文件保留该候选，重新打开面板或收到新候选时从说明顶部开始。说明和滚动位置不保存到设置或工作区，应用重启后由新的检查取得。下载、取消和重启沿用原命令，恢复时不重放检查。

「关于 xggit」属于当前应用运行，默认关闭。打开后覆盖主窗口，可继续保留原面板和草稿，切换仓库、页面或文件共用同一份安装信息。关闭后重开从说明顶部开始，重启后面板关闭，应用直接读取当前包内说明。面板与滚动位置不写入设置或工作区。菜单使用 `app.about`，关闭使用 `panel.close`（`panel=about`），链接使用 `about.link`（`target=repository` 或 `releases`）。`ui.state.panels.about` 和 `ui.state.about` 返回开关、随包说明可用性及打开时的动作令牌，版本字段沿用 `appVersion`、`build` 和 `channel`。关闭或重启后旧令牌失效，恢复时不打开浏览器。

自动检查和检查间隔属于应用设置，缺少字段时默认开启，每 24 小时检查一次。可选 1、6、12、24、48 小时或 7 天。`settings.edit` 使用 `autoUpdateChecks` 或 `autoUpdateCheckIntervalHours` 修改共用草稿，`settings.apply` 保存并更新调度。重启恢复已保存的设置和原有草稿。`ui.state.updates.automaticChecks` 和 `checkIntervalHours` 返回生效值。关闭后取消后续调度，已开始的检查允许完成并记录结果，自动提醒保持关闭。手动检查沿用 `updates.check`。切换仓库、标签或文件时沿用同一安装的设置与候选。

设置的「立即检查」执行应用级 `updates.check`，关闭自动检查时仍可手动提交。检查中、更新占用或未配置更新源时按钮禁用。进度沿用 `ui.state.updates.checking`，完成后原地显示最近结果。设置窗口和未保存的草稿保留，关闭或切换设置页后检查仍可完成。重启恢复已完成的结果，按钮操作不保存或重放。

检查记录属于当前安装的渠道和更新源，独立于设置和工作区保存。设置显示最近一次完成的手动或自动检查，重启恢复结果。取消保留最近一次完成的结果。旧记录从最后一次成功检查恢复显示。`ui.state.updates` 返回 `latestCheckAt`、`latestCheckOutcome`（`up_to_date`、`update_available` 或 `failed`）及发现的 `latestCheckVersion`。`lastCheckedAt` 仍表示最后一次成功检查，`availableVersion` 保留已观察到的新版，`candidate` 表示本次运行持有的可执行候选。失败保留上一次成功检查和候选。重启恢复左上角标记和消息历史，消息、动画及检查操作均不重放。同一新版只提醒一次。消息和活动菜单的「版本与更新」使用 `app.updates`，面板内沿用检查、下载、取消和重启命令。

本地更新属于当前安装及状态目录，随应用使用与恢复，切仓库、标签或文件不改变。固定入口为 `local-updates`，空目录默认没有候选。自动检查默认沿用应用的开关，约每五秒检查清单是否变化。手动和自动发现均用 `updates.check`，只有校验成功才提供本地候选。候选和清单观察信息属于当前进程，重启重新检查磁盘，无新增设置项。 `ui.state.updates.candidateBuild` 标识本地候选，`candidate` 仍返回版本号。安装用 `updates.install` 并保存准确的 `fromBuild`、`build` 和 `phase`。工作区恢复只加载事务和检查记录，使用新构建启动后才确认健康，重启仍用 `app.restart`。

左上角更新标记是应用级更新状态的派生显示，无新版时隐藏。`ui.state.activity.updateAvailable` 提供显示依据，`ui.state.updates.phase` 和 `swapOnExit` 可区分待重启。切换仓库、页面和文件共用同一状态，重启从已观察版本及实际更新事务重新投影。标记不另存设置，关闭动画仍可见，点击沿用 `activity.panel`。

本地开发升级属于安装和状态目录。维护命令 `python3 scripts/upgrade-local-macos.py` 在旧应用正常退出后执行。事务中的 `FromBuild` 和 `Build` 记录旧包和候选的构建号，旧日志缺省时沿用版本校验。工作区、页面及文件随会话恢复。新版首次启动校验自身和目标包后，通过 `ui.state.updates.phase` 报告健康，`fromBuild` 和 `build` 可区分同一版本的两次构建。升级命令本身不写入会话。

版本文件面板的版本草稿、查询、跳转方式、选中路径和阅读位置属于当前工作区的选择器，默认关闭，方式为文件历史。候选表只在显式执行 `navigation.files.load` 后生成。切换仓库或工作区按原来源校验并收起面板，同一上下文重开可复用已加载的版本。重启直接恢复草稿和选中锚点，重新加载后以当前查询核对锚点，零匹配时清除选中路径。控件和命令共用 `navigation.files.filter`、`navigation.files.select` 和 `navigation.files.activate`。`ui.state.versionFiles` 的 `loaded`、`pathCount`、`matchedCount`、`candidates` 和 `selectedPath` 分别表示是否已加载、版本文件总数、完整命中数、可见候选和当前选中项。截断提示和空态从这些值派生。排名只显示前 50 项，保留完整命中数。中间下标与评分只用于当前查询，切页与恢复不保存这些值，不新增设置。

Mermaid 块的图形或源码模式属于当前文件的 Markdown 阅读状态，默认显示图形。`markdown.diagram` 负责切换，`ui.state.repositories[].pages[].markdown.diagrams[]` 提供块的 `index`、`key` 和 `mode`。切页或重启时直接安装保存的模式，源码模式直接呈现代码。位图只在图形模式请求，渲染失败显示源码和错误提示，位图与后台任务不写入工作区。

## 历史分支条件与预览资源

引用范围属于当前历史页，不作为条件显示。侧栏顶部显示范围，侧栏收起时在搜索框左端显示，菜单用 `history.locate`、`clipboard.copy` 和 `history.condition.remove` 定位、复制或移除其中的引用，侧栏用 `history.scope` 修改范围。查询 `includedRefs`、`hiddenRefs` 和 `referenceScope`，重启由页面恢复。

「设置 → 阅读与 Diff → 分支图横向间距」属于应用偏好，单位为逻辑点，范围 16–48，默认 24。用 `settings.edit` 的 `graphLaneSpacing` 字段编辑草稿，`settings.apply` 保存，取消丢弃草稿。保存后当前及其他仓库、页面共用同一间距，切换文件不改变它。横向滚动保留在新图幅的有效范围内。重启从设置恢复，旧版设置文件缺省时使用 24，旧版设置草稿缺省时继承已保存的值。`ui.state.layout.graphLaneSpacing` 返回生效值，打开设置时 `ui.state.inputDrafts.settings.GraphLaneSpacing` 返回草稿有效值，`ui.state.settingsNumbers.graphLaneSpacing` 返回当前输入文本和有效性。

分支图右键菜单的「分支图间距」可选 16、24、32、40、48 点，勾选当前值，并提供每次增减 1 点的入口。菜单和命令调用共用 `history.graph.spacing`，传入 `{"value":"32"}` 这样的绝对间距。保存成功后立即生效，设置中未编辑的间距字段随之更新。已输入的间距草稿和其他设置草稿保留。过期菜单失效，越界或保存失败时保留已生效值。切页和重启从同一应用偏好读取间距，无菜单状态需要恢复。

「自定义间距…」从当前值开始编辑，确认和回车沿原菜单作用域提交 `history.graph.spacing`。越界可当场更正，取消或 Escape 丢弃输入。输入框是历史组件的临时状态，打开时绑定原页面，切页或重启后关闭。实际间距仍可从 `ui.state.layout.graphLaneSpacing` 查询。

右键「拖动调整列宽」和「更多 → 调整列布局」打开同一个列头编辑状态。拖动列头右边缘时预览，松手后通过 `history.columns` 保存该标签类型的列布局，`ui.state.repositories[].pages[].historyColumns` 可查询。列宽默认随原历史布局计算。列头编辑状态跟随当前挂载，换页和重启时从关闭状态开始。

文件列表右键的「拖动调整列宽」与「排列 → 调整列布局」共用临时列头开关。拖动时预览，松手通过 `files.columns` 保存该标签类型的列布局，从 `ui.state.repositories[].pages[].filesColumns` 查询。未设置的类型采用自动列宽。首次挂载从关闭列头编辑开始。

在历史列表内按住 Option 时，各可见列的右边缘显示拖动把手。文件列表的文件名列沿用同一手势。松手通过 `history.columns` 或 `files.columns` 保存到当前标签类型，并沿用上面的查询字段。拖动过程中可先松开 Option，鼠标松手时仍提交。取消拖动、切换来源或拖动中的列被隐藏时丢弃预览。Option 和把手只由当前挂载和指针决定，无设置或存档字段。切页、切文件和重启直接安装该标签类型已保存的列宽，默认沿用自动布局。文件列表平时保留紧凑行，在 Option 临时分列或右键开启列头时使用已保存的宽度。

展开的提交详情区底部分隔线通过 `layout.resize` 的 `commit-info` 区域接受 100–10000 逻辑点，松手时提交。已保存高度由 `ui.state.repositories[].pages[].commitInfoHeight` 返回，字段缺省表示随可用高度自动取 100–220 点。窄窗中的临时限制不会写回。同类标签跨仓库共用高度，关掉再展开、切文件或重启均恢复。详情的开关和滚动仍属于原标签。恢复直接安装高度。

右上角应用菜单的「恢复此类标签的默认布局」与稳定命令 `layout.reset` 共用一次发布。传入有效的 `repository` 和 `page`，由目标页决定类型。应用从 `TabLayouts` 清除该类型的列宽和顺序、提交信息高度、双栏 Diff 比例，以及该类型所用的搜索或 Todo 分隔位置。`ui.state` 通过页面的 `historyColumns`、`filesColumns`、`searchColumns`、`blameColumns`、`commitInfoHeight`、`diffSplitPercent`、`searchSplitPercent` 和 `collaboration.Split` 返回对应的生效布局。回到默认后同类标签跨仓库同步使用自动列宽和内置分隔尺寸，重启直接安装默认布局。现有选择、滚动、查询、开关、全局分隔尺寸和分支间距各自保留。应用后保存失败时报告失败，可重试同一命令补做保存。

双栏 Diff 的分隔比例按标签类型保存，默认左右各半。拖动时只预览，松手或在分隔线上按方向键后通过 `layout.resize` 提交 `{"panel":"diff-sides","value":"65"}`，比例表示左栏所占百分比，必须大于 0 且小于 100。`ui.state.repositories[].pages[].diffSplitPercent` 查询已应用的比例。切文件、切换到单栏或源码再切回、新开同类标签及重启，均使用共享比例。

表格列布局和阅读区分隔属于应用内的标签类型，跨仓库共用，在工作区的 `TabLayouts` 每种类型存一份。搜索和 Blame 使用 `search.columns`、`blame.columns`，可从页面的 `searchColumns`、`blameColumns` 查询。搜索分栏沿用 `layout.resize` 的 `search-results`，状态字段为 `searchSplitPercent`，默认 60%。Todo 分栏沿用 `collaboration.view` 的 `split`，状态字段为 `collaboration.Split`，默认 230 点。列宽命令的 `reset` 让该类型恢复自动列宽。工作区直接安装生效值，迁移旧工作区时优先采用活动仓库的当前标签的自定义值，逐项从其他已开标签和关闭仓库的保存记录补齐。存盘失败时保留旧快照并报告失败，本次已应用尺寸可重试保存。选中项、筛选、滚动和阅读位置仍由各个标签页各自保存。

历史行的 `HEAD` 标签从仓库的 HEAD、分支和引用派生。同一行已有当前本地分支标签时省略重复名称。标签随仓库刷新、切页和重启重新生成，采用同一默认规则，无额外设置。`ui.state.repositories[].head` 和 `.branch` 查询对应仓库状态，标签菜单沿用 `clipboard.copy`、`worktree.activate` 和 `history.locate`。

`history.scope` 取消最后一个包含的分支，或 `history.condition.remove` 移除最后一个分支条件后，范围回到 `all`，其余排除、路径和搜索条件继续生效。选择「清除以上条件」还会移除其余已应用条件。每页的 `referenceScope.input` 与 `referenceScope.applied` 分别反映请求和已安装范围，`historyWindow` 提供加载数量。关闭再重开直接恢复该页已保存范围，其他标签继续使用各自的选择。固定修订和显式提交选集保留它们的来源范围。

历史重载的阅读状态属于原页。更新历史窗口期间，`selectedTarget` 和 `displayedTarget` 描述已打开的提交和文件。新窗口中的有效选择复用已有文件与阅读位置。选中提交变更后，`selectedTarget` 描述新目标，`displayedTarget` 继续描述原画面，直到原命令完成新详情交付。`history.search`、`history.order`、`history.filter.add`、`history.filters.clear`、`history.scope`、`page.refresh` 和历史撤销、重做沿用各自的命令。提交搜索时重置分支图的横向偏移。排序、刷新和仅调整引用范围时沿用已生效的搜索条件，保留搜索框草稿。重启和切标签按已保存的页面阅读状态恢复，无新增设置。

代码搜索的结果、选中的行和上下文属于当前搜索标签，由 `internal/feature/search` 保存和恢复，恢复时重新执行存档的搜索，不重放命令。`search.select` 和 `search.navigate` 提交选中位置。`resultNavigation.path` 与 `line` 返回当前结果，`displayedContextPath` 与 `displayedContextLine` 返回实际显示的上下文，尚未交付任何上下文时省略。`contextState` 描述当前请求。上下文等待时沿用上一份可读内容，失败时在阅读区显示错误。切换标签保留各自已完成的上下文，重启仅按工作区保存的查询、结果位置及阅读位置恢复。等待中的旧画面和手势属于运行时，无新增偏好。

文件统计沿用文件阅读的原任务和 `filesView.statisticsLoading`。提示随任务显示，文件列表视口与锚点归当前标签。固定工具栏的焦点和按下状态属于当前原生控件；换页或重启重新安装控件，历史手势不保存和重放。

Diff 的纵向偏移使用窗口逻辑点。相同布局恢复保存的偏移；当窗口变高使保存值越过内容底部时，恢复到新的合法底部。Mermaid 图形/源码模式继续属于文件；渲染预算、离屏取消信号及编码结果缓存属于运行中的窗口，切页时不会启动后台页的图表渲染。

### 本地分支首读与完整提交

本地仓库首次 `repo.open` 和未就绪页面的快照恢复沿用本页历史范围，应用设置 `HistoryBatch` 默认 200、`AutoHistoryLimit` 默认 100,000。简单分支历史达到 2,000 条时，即使引用少也可按实际条数显示摘要。自动上限为 0 时仍按批读取，-1 或显式全部可一次读取整个范围。没有新增设置。切换文件不改变窗口，切页保留该页的已发布内容。重启按原查询、选择、折叠与阅读锚点安装，不重放命令或保存补读任务。

`history.select`、`message.open`、`clipboard.copy` 和 `identity.search` 按固定 ID 补齐所需记录。`history.find` 可先显示摘要命中，再从历史索引核对完整结果。`history.search` 的提交信息查询可命中正文，混合全文与摘要的分页窗口也由 Git 搜索。通过 `ui.state.repositories[].pages[]` 的 `historyWindow`、`selectedTarget`、`displayedTarget` 和 `selectionState` 核对安装范围及选中详情。

### SSH 历史加载与完整提交

`repo.ssh.open` 的历史窗口、选择、定位和滚动位置归属原页面。后台补齐按提交 ID 保留阅读位置，切回页面观察现有结果。重启按原查询、窗口和锚点恢复，摘要标志随已有快照保存。分批进度、单提交缓存和在途任务只在运行时有效，恢复不重放用户动作。沿用应用设置 `HistoryBatch`（默认 200）和 `AutoHistoryLimit`（默认 100,000，0 关闭自动全量，-1 不限），无新增设置。`history.load` 的 `next` 和 `all` 可继续读取，`page.refresh` 重新确定范围，`task.cancel` 取消在途任务。

`history.select` 补齐选中项。未选中行的 `message.open`、`clipboard.copy` 与 `identity.search` 用固定提交 ID 补读，关闭页面时取消。身份搜索接受 `query` 或已载入的 `target`，两者互斥。`history.find` 定位覆盖摘要未提供的正文及未显示页。用 `history.search` 按提交信息过滤可命中正文。

原页面的 `historyWindow` 公开 `start`、`loaded`、`totalKnown`、`total` 和 `hasMore`。任务列表中 `history` 为历史读取，`detail` 为选择详情，`commit-info` 为独立提交信息读取。获授权的 `xggitctl ui state --include jobs` 同时返回窗口及可用的 `historyResult`，不额外返回提交内容。

`message.open`、`clipboard.copy` 和 `identity.search` 补读未选中行时，`commit-info` 属于请求页面。活动面板从 `ui.state.activity.jobs` 即时展示，前台页面的任务满 250 毫秒后可由 `ui.state.activity.progress` 展示。两处使用相同的 `task.cancel` 和原任务代次。取消只结束这次补读，迟到结果不再打开信息、写入剪贴板或发起搜索。切换文件不改变原目标，切页后进度随前台页，关闭原页会取消任务。无新设置，默认无任务，重启不恢复进行中的补读。

`page.refresh` 按当前 Git 读取重新确定选中提交的父关系和完整信息，单提交以更新后的父版本或空树为比较起点，仍在结果中的显式比较沿用两端 OID。沿用 `ui.state.repositories[].pages[]` 的 `comparison`、`selectedTarget`、`displayedTarget`、`readingPending` 和 `detailState`。补读时遇到父关系再次变化则提示刷新，避免把不匹配的正文与文件一起交付。标题按 Git 首段生成。替换引用检查结果、标题展示与等待画面不单独保存，重启按原页面查询、选择和文件阅读位置重新读取。

### 大仓库历史首屏

堆增长目标和关闭后的回收请求属于 macOS 应用进程，只在运行期间生效。默认按最近一次回收的存活堆分档管理，显式设置 `GOGC` 或 `GOMEMLIMIT` 时尊重外部配置。沿用 `repo.close`、`repo.open`、`repo.activate`、`page.activate` 和 `file.select`，用 `ui.state.repositories`、`activeRepository` 和页面的 `selectionState`、`reading` 核对目标。只有最后一个仓库关闭才安排一次空闲检查，重开取消未执行的清理。默认在尚未归还的 Go 堆达到 32 MiB 时处理，仍有打开任务、排队路径或在途命令则推迟。切换页面或文件仍保留选择与阅读位置。重启按已有工作区恢复，不保存回收参数或回放清理，无新增偏好、命令或查询字段。

控件标识和命令参数只属于本次界面投影，历史行索引只属于本次列表。切换文件或标签后重新核对当前目标，原生列表仍按完整提交 ID 选择。重启时按已有工作区恢复仓库、页、选择和阅读位置，重新生成索引与控件标识，不保存派生数据或重放动作。沿用 `repo.activate`、`page.activate`、`history.select`、`history.fold` 和 `file.select`，通过 `ui.state.activeRepository` 和对应页面的 `selectionState`、`historyWindow`、`reading` 核对，无新增设置、默认值或命令。

本地分支与提交信息搜索的缓存默认在应用内共用容量，结果按仓库会话隔离。`repo.activate`、`page.activate` 和切换文件保留原页已装入的历史、选择和阅读位置。缓存淘汰只影响下一次查询，`repo.close` 释放该会话的缓存，重启从工作区恢复各页，不保存缓存或重放操作。沿用 `history.scope`、`history.search` 和 `history.fold`，通过 `ui.state.activeRepository` 与 `ui.state.repositories[].pages[]` 中的 `historyWindow`、`selectionState` 和 `reading` 核对。无新增设置、命令或查询字段。

`repo.close` 和来源替换移除仓库实例后，立即解绑该实例的外部变化监测，后台窗口也一样。其他仓库的检查状态仍通过 `ui.state.repositories[].freshness` 查询。访问记录按仓库保留，分批加载完成和反复切换分支、搜索条件都可共用同一页内容完全相同的提交数组。完整记录与摘要分开保留。此复用只在运行时生效，切页、切文件和重启时仍按原记录恢复，无新增设置或命令。

历史行、路径和每 32 行的车道记录只属于本次加载。判定合并是否允许折叠的临时索引由本次计算独占。`history.fold` 仍操作当前页的折叠选择，切换和重启只恢复原选择，不保存索引，不重放命令。显示连线按行计算，后台仓库可以释放大表格的显示缓存。切页、切仓库和切文件保留原来的选择、折叠与阅读锚点。大仓库旧查询的导航记录仍归原仓库，可释放本地提交数组，回访用对应的已保存快照恢复。沿用 `repo.activate`、`page.activate`、`navigation.back`、`navigation.forward`、`history.select` 和 `history.fold`，通过 `ui.state.repositories[].navigation`、对应页面的 `historyWindow`、`selectionState` 和 `reading` 核对。重启按工作区快照恢复，不持久化索引或缓存，不重放访问。无新增设置、命令或查询字段。

切回仓库时复用的父子行号只属于本次历史布局。刷新或折叠时整份替换布局和位置索引，旧列表保留原代的只读数据，不能操作新列表。比较列表独立排序，折叠隐藏的提交仍参与祖先与后代计算。姓名和邮箱按字节去重只在一条 Git 输出流内生效。均无新增设置、命令或查询字段，切换文件、页面与重启沿用原规则。

原生历史列表的行键与命令只属于该次挂载。切页先保存阅读位置，再释放表格；切文件保留当前页的选择，过期回调不得操作替换后的列表。访问记录属于仓库，同页内容一致时可以共用只读提交数据。每次访问的查询、选择、文件和滚动锚点仍独立保存。内存共享默认自动处理，无设置项，重启按原工作区恢复，不重放动作。使用 `page.activate`、`navigation.back`、`navigation.forward`、`history.select` 和 `history.fold`，通过 `ui.state.repositories[].navigation` 的 `count`、`index`、`back`、`forward` 及同仓库页面的 `selectionState`、`historyWindow` 和 `reading` 核对。

本地分支切换时，摘要复用只影响同一页面的本次读取。相同顺序的完整只读窗口可共享提交数组，各页选择、折叠与阅读锚点独立。完整身份信息沿用原工作区字段，摘要的复用权限只在运行时有效。启动校验补全相同 Git 的路径和版本后可继续复用原始摘要，变更配置或无法核对时重新读取。分支图的共享连线属于当前运行的布局与显示快照，按原页面重建。两者均默认自动处理，不写设置或工作区。切换文件不更改历史范围，换页和重启仍按原页保存的范围、折叠、选择和锚点恢复。沿用 `history.scope`、`history.fold`、`history.select`、`page.activate` 与 `ui.state.repositories[].pages[]` 中的 `referenceScope`、`historyWindow`、`selectedTarget`、`displayedTarget`。恢复不重放命令。

`repo.open`、`history.scope` 与 `history.condition.remove` 沿用当前历史页的范围。简单本地查询满足原自动加载条件时，可以先安装一批可选择的提交。`historyWindow.start`、`loaded`、`total` 和 `hasMore` 返回当时实际安装的窗口。后台继续读取同一 Git 索引，完整历史安装后按当时的光标、顶行提交和行内偏移恢复。用户在此期间切换范围或关闭页面会使旧结果失效。首批与补全共用原执行，撤销只记录一次范围变化。

分批读取属于运行时安排。加载上限、读取批量和页面保存方式沿用现有选项。重启按原保存窗口、选中项和阅读锚点恢复；正在运行的补全任务不写入工作区。普通提交、合并提交和折叠行仍使用 `history.select` 及原详情状态字段。

历史引用徽标属于当前历史文档的派生展示。上游标记归引用快照，切标签或文件时按目标文档读取，引用刷新或重启时按仓库信息重算。不新增设置或默认值。引用和工作树菜单仍绑定原帧的提交、完整引用名或工作树路径，失效后不得重定向。沿用 `history.select`、`history.scope` 和原菜单各项的稳定命令，选中提交与工作树仍查 `ui.state.repositories[].pages[].commit` 和 `worktree`。

分支图中的高亮起点由已发布布局和当前选择推算，属于本次页面显示。切文件保持所在页面的历史选择，切标签和重启安装原先保存的选择与折叠值，不保存子行索引或重放选择操作。沿用 `history.select`、`history.fold` 及 `ui.state.repositories[].pages[]` 的 `selectionState`、`selectedCommits` 和 `commit`，无新增默认值。

构图时的提交位置只属于对应的只读历史窗口。相同页面切换文件不改变位置表。切标签可复用原窗口，恢复、换查询或折叠时按新布局重算，不把位置或哈希种子写入设置。原先的选择按提交 ID 恢复，不回放操作。沿用 `history.select`、`history.fold`、`history.locate` 与 `ui.state.repositories[].pages[].selectionState`，没有新增默认值。

折叠资格根据当前历史窗口判定，归本次加载的派生数据。窗口变化时重新计算，切文件不会修改折叠选择。切换页面或重启仍按原页面记录恢复选择，不保存层级、访问标记和未完成的手势，不重放操作。沿用 `history.fold`、`history.load` 与 `ui.state.repositories[].pages[].selectionState`，不增加新的用户设置。

摘要中的父提交顺序属于仓库当前历史快照。切文件不重读，切页和恢复沿用页面历史范围，需重读时由 Git 决定。ID 分块、补读位置及字符串复用仅存在于内存，不写设置，也不回放交互。仍用 `history.load`、`history.select` 和 `ui.state.repositories[].pages[].commit`，没有新默认值。

历史读取的标准输入游标只归当前请求，取消、重试、切页或重启时不保存。读取顺序来自同一次遍历，切文件不影响原窗口。继续使用 `history.load`、`history.search` 和 `ui.state.repositories[].pages[].historyWindow`，无新增设置或恢复动作。

正文筛选的完整索引和已显示数量归当前历史页。切文件不改变已加载范围，切页与重启仍按已有的范围和阅读位置恢复。保留自动上限与批量的原设置和默认值，不保存临时筛选标记。继续使用 `history.search`、`history.load`、`history.locate` 与 `ui.state.repositories[].pages[].historyWindow` 的 `loaded`、`totalKnown`、`hasMore` 字段。

参数缓冲区只在一次编码中独占使用，清零后可复用，不归应用设置、仓库、页面或文件持有。切换与重启继续按原状态恢复，不通过编码重放动作。各控件沿用对应的稳定命令与 `ui.state` 字段，没有新增交互或默认值。

快速跳转的内部排名和高亮只属于当次面板的候选快照，不保存得分或临时名额。刷新后按原 ID 尝试恢复选择，切换来源时仍核对原面板令牌。关闭与重启不回放输入或选择，不增加设置。沿用 `navigation.open`、`navigation.input`、`navigation.select` 和 `ui.state.navigator` 的 `count`、`total`、`selected`、`candidates`。

普通提交快照跟随本次快速跳转的来源，在输入命令的准备和安装之间共享只读内容。关闭面板或恢复时补绑仓库会丢弃旧快照。页面、仓库与令牌校验沿用原路径，提交仍由 `history.locate` 激活。快照不写入设置或工作区，不增加查询字段或默认值。

### 提交信息搜索与大合并统计

`history.search` 的简单本地提交信息查询属于当前历史页。首批不足以确定总量时，`historyWindow.totalKnown` 为 `false`，`loaded` 是已安装数量，`hasMore` 表示仍有命中；得到完整 Git 索引后才报告实际总数。现有自动加载上限继续决定最终显示条数。原选中提交若也可能命中、且在首批之外，先取得完整索引，再按原加载上限恢复窗口内的光标。切换范围、取消、撤销和重启沿用原页约定。查询结果的内存缓存随会话释放。

全量导出继续遵守原有的忙态检查。取消补全后以 `results.export` 导出全部结果时，工作线程从原查询、执行绑定和已验证的前缀重建完整索引。接收回执的 `target.export.countPending` 可以为 `true`，文件成功写入后的 `file.exported` 效果给出实际 `count`。选中项导出继续按原冻结选集执行。

`history.select` 选择本地大合并时，文件清单、所选文件和阅读位置属于当前页面。能独立确认第一项时先展示正文，`filesView.partialList` 为真，文件过滤仅作用于已载入路径。完整清单通过来源校验后此字段恢复为假，即可用文件树或 `file.select` 改选任意路径，即使 `statisticsLoading` 仍为真。原命令的统计任务只更新计数，保留当前文件、正文和阅读位置。`filesView.statisticsLoading` 表示补全仍在进行，`statisticsError` 提供失败或取消的原因。通过 `page.cancel` 或按代次取消清单补全后，已显示的文件仍可阅读，`partialList` 继续为真，刷新可重新加载。切换提交、关闭页面或替换仓库使旧结果失效。部分清单、统计缓存和任务属于运行时，无新增设置。重启沿用已保存的比较、选中项和阅读位置重新读取。

历史页的图线、高亮与定位命中均可从已加载的提交重新计算。`history.find` 的查询、当前命中和阅读位置沿用原页状态，`page.activate` 返回该页后恢复原选择。运行中的显示缓存以页面及行投影为身份，换页不重放选择命令，重启按已保存的状态重新读取。这些性能优化沿用原设置和查询字段。

`history.select` 和 `file.select` 的本地优化只改变同一读取任务内部的调度。所选提交、文件、旧新侧和阅读位置仍属于原页，完成时核对页实例与比较代次。大合并的统计分组和一次性文件元数据查询随选择取消而释放。二者均为运行时资源，不保存到设置或工作区。严格的文件选择读取失败时保留原文件，取消的任务不会安装晚到的正文。恢复和公开状态查询沿用原有字段与默认值。

### 完整提交高亮与页面列表回顶

`history.search` 可从本页完整的同范围载入历史重建普通文本结果。内存基线和匹配跨度属于运行时，默认没有缓存，换范围按已安装结果更新，重启按原查询独立读取，沿用 `appliedQuery` 与 `historyWindow`。展开信息沿用 `layout.panel` 的 `commit-info` 与页面的 `commitInfoOpen`，正文使用应用代码字体和大小。高亮由已应用的搜索条件与 `history.find` 的定位词派生，切页、切换提交或重启后按恢复的页面重新计算。父链接继续提交 `history.locate`。

提交摘要旁的悬停 ⓘ 由当前摘要的指针位置及可用空间决定，默认隐藏，无设置或存档字段。切换文件、提交、标签或重启后从当前摘要重新计算。两个 ⓘ 共用 `layout.panel` 的 `commit-info` 及 `visible`，查询 `ui.state.repositories[].pages[].commitInfoOpen`。展开状态属于标签，默认收起，同页切文件时保留，切回或重启直接安装已保存状态。

双击可见标签与 `page.top` 共用页面阅读操作。历史及文件历史回到当前已载入列表的第一行，代码搜索和 Blame 回到各自结果顶部，Todo 回到条目列表顶部，工作区和固定比较回到文件列表顶部。标签详情将正文纵向偏移归零。回顶保留选择、筛选与文件正文，默认阅读位置为顶部。列表位置从 `ui.state.repositories[].pages[].reading` 查询，Todo 沿用该页的 `collaboration.ListScroll`。工作区直接保存和恢复阅读位置。
