# 功能状态与命令约定

## 活动面板、操作结果和恢复

- `message.open` 和历史上的 `search.open` 都打开指定提交的应用窗口快照。前者同时收起命令面板和命令库，后者只收起命令面板。补读后仍按原操作交接，不切换历史选中项。`ui.state.panels.commitMessage` 与 `commandLibrary`、`commands` 显示实际窗口状态。工作区恢复已保存的内容和可见性，不重开来源操作，不增加设置。
- `clipboard.copy` 读取已绑定的页面对象或已打开的提交信息。格式声明决定需要的内容。异步补读属于原请求，切换或替换源后按原有页面守卫核对，后来的复制请求使旧回调失效。实际写入才有 `clipboard.written`。`ui.result` 保留目标、字节数和摘要。复制正文、读取授权和待执行的复制不随工作区恢复，不增加设置或更改默认值。
- `activity.panel` 控制工作区里的面板开关，初始关闭。`activity.configure` 控制应用级动画偏好，默认启用并遵守系统减少动态效果选项。`ui.state.activity.open`、`ui.state.activity.animationEnabled` 分别返回它们的值。重启可以恢复面板开关，不恢复原窗口的会话号和旧任务。
- 参与活动面板交接的页面访问在同一次执行中完成。新建、复用、已经在当前页、切到冷页面都需确认原目标已经到达并就绪。切到别处再回来、关闭重开面板、读取失败或取消时，旧请求不能收起新窗口。重新主动访问可以等待原来已在进行的读取。普通后台补读不激活页面。`page.activate` 和 `repo.activate` 没有需要交接的面板时仍立即完成，快照恢复独立进行。没有新增设置。
- 侧栏视图归页面，编辑器默认值归应用，本页覆盖归页面。切页或切文件保留页面各自的选择。`sidebar.configure` 和 `editor.configure` 分别通过 `ui.state.repositories[].pages[].sidebar`、`effectiveOptions` 观察。`automation.report` 的报告可见性限当前运行，查询 `automation.reportVisible`。保存与恢复不会重放清空、配置写入、撤销或关闭。
- `ui.commands` 提供按命令限定的结果和任务说明。`ui.result` 查询仍在保留期内的本次执行。`commands.sequence.result` 与 `ui.state.commandSequences.runs` 反映组合运行及只读历史。`commands.sequence.cancel` 仅请求取消本次运行，不撤回已发生的步骤。独立查询没有业务任务或回执，组合子查询可单独查到请求身份。未完成运行在重启后只保留中断摘要。

## 命令目标和协作提交

- 草稿和预填值属于命令窗口，已选页面的实例属于本次运行。重启从保存地址重新绑定，缺失地址保留原输入并提示失效。切文件按命令的实际内容或文档版本重新核验。`commands.open`、`commands.form`、`ui.commands` 及 `ui.state` 沿用原字段。条件不适用的输入留在草稿中，停止提交。
- 协作内容、版本和已提交的业务凭据属于仓库的协作存储，阅读和编辑上下文属于原页。控件和组合首次执行写请求可使用执行号作为 `requestId`。外部显式请求沿用自己的键，未给键时不能借用控件权限。同客户端、仓库和键重试已经成功的相同业务写入，返回原结果，内容冲突则拒绝。草稿保存按内容替换，不累计发布回执。失败的发布保留原稿。
- 表单编辑、保存定义、切页、切文件与重启只安装状态，均不发起写入。没有新增设置或默认授权。`todo.list`、`todo.get`、`thread.list`、`thread.get` 和 `ui.state` 的 `collaboration` 继续查询当前内容。各条命令所需的键、选择条件和权限见[命令合同](command-contracts.md#协作操作的请求与授权)。

## 内置命令、页面交接与运行期观察

一次交互只提交一条原始命令。启动时从各功能的 `Feature()` 建立命令、状态、结果、撤销与存档清单。控件、命令面板、组合步骤和 CLI 使用同一套定义与目标检查。下面列出跨功能时由谁负责，详细字段与默认值沿用各节约定。

| 所属范围 | 切换、恢复和保存 | 命令与可查询状态 |
| --- | --- | --- |
| 仓库和页面 | 以正式目标选择当前会话或指定页面。等待时继续显示上次交付的内容。失败、取消、过期交付都不能把其他页面的读取装上。重启只按工作区保存的有效目标发起读取。 | `page.refresh`、`page.query.retry`、`file.history`、`file.blame`、`search.open`、`search.replay`，查询 `repositories`、`activePage` 和页面的结果、位置、错误 |
| 面板、选择与显示设置 | 草稿、选择和阅读位置归各自功能。跨页转交前核对原始面板、选择和来源代次，发布时从同一对新旧值生成前后事实。恢复只安装值。 | `panel.close`、`sidebar.navigate`、`layout.panel`、`layout.resize`、`editor.configure`，查询 `panels`、`layout` 及对应页面 |
| 当前执行 | 初始没有待执行的复制和取消。任务、调度、回调、未提交的改动不进设置或工作区。查询结果保留在本次运行的有界记录中，操作历史按原合同另存。 | `clipboard.copy`、`task.cancel`、`page.cancel`，查询 `jobs` 和该请求的结果与回执 |
| 仓库外部变化 | 首次打开尚无观测值。只对仍属该仓库的前台目标交付，重启重新观测。暂停、失败与重试时间不随工作区保存。 | 随窗口自动检查，`ui.state` 的 `repositories[].freshness` 提供状态 |
| 页面作者与头像 | 初始无作者地址，按可见行读取。页面换来源后丢弃旧索引。只保存设置里的头像来源和形状，邮箱表与读取任务不写入工作区。 | `settings.edit` 与 `settings.apply` 处理偏好，`ui.state` 的 `layout.avatarSource`、`layout.avatarShape` 描述显示方式 |

`updates.cancel` 必须使用发起更新的任务和正确的取消阶段，通用的 `task.cancel` 不能代替它。查询 `jobs` 和原命令的结果判断实际进度。准备和执行的绑定只在本次调用有效，初始为空，不写入设置或工作区。复制准备对象不会产生新的启动或提交权限。重启不会续跑或重放取消。

比较查找条件和两端输入都属于原页面。`comparison.inspect` 临时覆盖比较时，编辑的输入随原比较一起保存和恢复。`ui.state` 的 `repositories[].pages[].inputDrafts` 保留原字段顺序。未输入的端点为空串，不写进应用设置，恢复不执行比较。

本次拆分没有增加用户动作、设置键或工作区版本。头像与外部变化监视仅登记观察合同。

### 如何检查新增声明

把操作登记在状态所属的功能里，给出可用条件、目标策略、请求类型、状态和结果合同。命令只能发布本次登记允许的变更，回执记录实际提交的结果。只读查询用 `feature.NewQuery`，状态和结果固定为 `observation`，没有业务撤销。状态的查询字段应能在 `UIStateSnapshot` 中找到，同时说明默认值、保存失败的处理以及切换和重启后的结果。

检查时先在功能包验证准备及新旧值，再从实际命令入口验证查询与回执。涉及存档时还要对照旧工作区，确认恢复没有执行用户操作。[开发文档](development.md#功能包和宿主)列出了结构检查和命令审查的入口。

## 命令面板、定义和组合运行

| 范围 | 初始值、切换和重启 | 稳定命令和观察 |
| --- | --- | --- |
| 窗口的表单与输出 | 面板默认关闭。首次打开无目标时选 `ui.state`。切换仓库、页面和文件保留输入，涉及页面的动作重新核对目标。工作区存表单、滚动、阅读和展开选择。恢复打开的面板时重建状态预览，只在结果仍受限时恢复展开。 | `commands.open`、`commands.form`、`commands.output`。查 `ui.state.commandForm` 和 `commandOutput` |
| 窗口的命令库与定义草稿 | 初始无筛选和草稿。切页和换文件保留选择、输入和阅读。重启从工作区安装草稿和筛选，已保存的用户定义从独立存储读取。写入失败保留草稿。 | `commands.library.open`、`commands.library.filter`、`commands.library.select` 和 `commands.definition.*`。查 `commandLibrary` 和 `commandDefinitions` |
| 组合运行 | 初始无运行，执行时冻结定义和来源。只有本次组合发布的页面去向才改变后续隐式目标，新建、复用、前进和后退共用这条规则。手动切页和内容更新不转移目标。目标消失或被替换时拒绝沿用。无独立设置，重启只安装最近至多 10 条记录，未结束的运行标为中断。已结束的根执行与历史共用完成时刻，重启不重算。 | 运行已保存的 `user.*`，以运行标识调用 `commands.sequence.result`、`commands.sequence.cancel`。查 `commandSequences` 和步骤的 `outputs.page`、`outputs.repository` |

组合资格由内置命令声明。[命令合同](command-contracts.md)列出组合能力，`ui.commands` 的 `disabledReason` 报告用户命令的当前阻塞原因。命令库、快捷键与实际运行按同一条件判断。命令库加载旧定义时保留原文、版本和问题位置，无法运行的定义仍可编辑。手动修正并保存后重新核验依赖。重复键、类型错误、缺少必填键和非法空值一律拒绝。允许清空的草稿字段可显式提交空文字，目录批量更新允许显式 `false`。预览、恢复和校验均不执行步骤，不新增设置。

协作作者、授权及 CLI 已核验的组合引用只属于本次请求。默认无外部身份。切换页面、完成请求或重启都不能把身份带入其他调用。`todo.create` 和 `todo.update` 的公开字段不含私有的标记来源和摘录凭据，只有原 CLI 请求可以在提交前还原。已发布内容和重试回执按原协作存储合同保留，查询仍由 `todo.get`、`thread.get` 和各自列表提供。

组合可以引用前序成功步骤的 `requestId`、`commandId` 和 `status`。`actionId`、`page`、`repository`、`commit`、`path` 以[各命令声明](command-contracts.md)和实际结果为准。查询没有变更身份。关闭后台页不导出未变的前台页。Blame 同行无滚动时可确认页面和文件，只有已提交行可提供提交。标签查看仅在实际读取的对象本身是提交时提供该对象的 ID。协作空间、话题、事项和评论标识不作为提交或文件导出。

`commands.definition.validate` 和保存会拒绝必定缺少的字段和类型错误，旧定义保留源码供修改。运行中缺少条件字段时，`commands.sequence.result` 的 `steps` 保留已完成前缀，消费步骤显示拒绝且不派发。省略绑定可以沿用合法的隐式目标，显式空页面不能回退前台，合法的空文本仍可清空筛选。子组合只沿末步导出业务字段。执行期的来源与页面实例随调用结束释放，页面切换和重启均不复用旧授权。

没有新增设置或工作区版本。恢复不会保存草稿、执行用户命令或重放上次结果。

从菜单中选择命令通过 `commands.form` 的 `select` 模式更换当前表单，不执行所选命令。后台检查进度、未引用页的查询和文件读取变化不影响选择或执行。菜单核对前台会话和所选项的身份、标题与可用性。当前表单指定的后台页变化不妨碍改选，只有编辑和执行该表单还要核对指定页。相关页面实例、文件内容、查询、选区、来源、权限或待刷新状态变化时，旧手势失效。切走又切回也要核对连续的前台会话。原始查询和外部版本仍覆盖整个工作区。重启只安装已保存的表单，不重放菜单选择。

提示到期、CLI 用量或反馈增加、文件缓存统计改变时，普通表单仍可选择、编辑和执行。相关数据照常在 `ui.state.notifications`、`automation`、`filePayloadCache` 中可查，外部请求的 `expected` 仍严格生效。`panel.close` 关闭通知时核对原提示，`notification.history` 核对历史版本，`clipboard.copy` 按复制来源检查对象，`automation.report` 清空时检查原报告。展开输出、正文操作和取消运行分别绑定原输出、原阅读器和原运行。操作标识和报告版本只属于本次运行，不保存为设置，重启不重放。

编号复制的命令仍为 `clipboard.copy`，`kind` 取 `todo-number`、`thread-number` 或 `comment-number`，`target` 是内部对象 ID。对象属于指定页所在的仓库协作空间。表单显示对应种类的公开编号，可按 `#` 加编号前缀或对象 ID 筛选，最多列出 128 项。新开编号表单默认不选对象，显式指定优先。切换类别或来源时移除不兼容的旧目标。表单值属于命令面板，随现有草稿恢复，重启不复制。查 `commandForm`、`drafts.commandArguments` 和复制回执。没有新增设置。

目标要求、显示条件、候选和分阶段默认值是命令声明的一部分。宿主在启动时把每条命令的窗口规则绑定一次。候选和初值按当前选择的仓库或页面读取，当前表单持有自己的字段副本。打开或编辑表单不执行目标命令。没有新增设置、工作区字段或查询字段。

通过选择命令或 `commands.open`、`commands.form` 的选择模式新建内置表单时，命令自己的合法初值优先。归一化后仍不在允许选项里的初值会清空。必填项等待用户选择，可选方向留空时不提交。关闭面板默认目标为命令面板。显式填写非法选项仍被拒绝。切换页面或仓库不重算当前草稿，重启原样恢复已存字段，重新选择命令才重建。沿用 `ui.state.commandForm` 摘要，无新设置或存档字段。

## 组合步骤中的设置定位

`ui.state.settingsForm.fields` 列出可单独编辑的字段，`settings.edit` 的字段名和定位名还接受旧的 `wrap`。数字原文见 `settingsNumbers`，草稿见 `inputDrafts.settings`。列表悬停分组和换行分组由字段投影决定，只在窗口内使用，不增加工作区字段。

连接选项 `cliUsageRecording` 和 `cliFeedback` 属于应用设置，默认均关闭，不授予连接权限。控件与 `settings.edit` 只编辑同一份草稿，切分类、切页或换文件保留。重启时工作区恢复未提交的明确选择，旧草稿缺项显示当前已应用值，提交时保留该值。只有 `settings.apply` 成功才替换设置文件及已安装偏好。旧字段 `AutomationEnabled` 恢复时不授予权限。

`settings.edit` 的 `reveal` 传入字段名。直接调用和组合步骤共用设置面板的定位动作，`ui.state.settingsForm.revealedField` 反映当前定位。定位标记属于当前设置面板，默认空，切页或换文件不重放。定位仅改变浏览位置和分类，不保存为偏好。重启沿用工作区内的草稿、分类和滚动位置，不恢复标记、不执行组合。

## 工作区、标签与重启恢复

仓库的访问轨迹初始为空。第一次成功移到另一处时，起点使用移动前的提交、文件和阅读位置。命令失败或取消且没有发布目标时不新增访问。切页和重启保留相同的前后顺序，恢复不重放命令。沿用 `history.select`、`history.search`、`navigation.back` 和 `navigation.forward`。用 `ui.state` 中的仓库导航状态及页面提交、文件核对。没有新增设置。

同一标签回访时，提交与父项、比较端点和侧别、选区、文件、展开目录及对应阅读位置取自访问记录。页面保留当前排序、目录优先、列表布局与范围、过滤词、显示选项、侧栏及草稿。只有查询范围改变需要另开标签时才用原访问建立独立上下文。重启后和同一会话内遵循相同归属。工作树核实中已接受的输入由页面继续持有，内容绑定后旧目录令牌失效。沿用工作区 v2 和原默认值，通过 `files.sort`、`files.layout`、`files.filter`、`sidebar.configure`、`layout.detail` 与导航命令验证。查 `ui.state.repositories[].pages[]` 下的 `filesView`、`fileTreeToken`、`detailFocused`、`selectedTarget` 和 `displayedTarget`。

| 范围 | 默认、切换与重启 | 原有操作与查询 |
| --- | --- | --- |
| 应用的仓库标签 | 无记录时从空列表或显式路径开始。工作区保存顺序和活动位置，打开失败保留原标签的草稿与页面。已经接受的切换优先于尚未完成的启动恢复。 | `repo.activate`、`repo.close`。查 `ui.state.activeRepository` 和 `repositories[].active`、`available`、`error` |
| 仓库内的页面 | 首个主历史页面不能关闭。切换标签保留各自的页面和文件阅读值。关闭其他页、左侧或右侧按实际页签顺序核对。重启按原选择恢复，内容读取仍校验目标和代次。 | `page.activate`、`page.close`。查 `ui.state.activePage` 和 `repositories[].pages`，关闭页的撤销记录随原仓库保存 |
| 面板与输入 | 无记录时使用原面板默认值。重启先安装草稿与阅读，再接入仍匹配的延迟面板。切换页面或文件不会重放命令。 | 沿用各面板的打开、编辑和关闭命令。查 `ui.state.panels` 与对应的功能摘要 |

没有新增用户设置或页面开关。持久化仍用工作区 v2。安装过程本身没有可执行的用户命令，读取失败保留此前保存的现场。关闭页的独立撤销载荷仍有 256 KiB 上限。

## 崩溃记录

- **归属。** 属于应用的一次运行，与仓库、页面和当前文件无关。总是开启，不增加设置。
- **恢复。** 下次启动把上次留下的记录归档，恢复通知历史之后追加一条未读提示，写明文件位置。一份记录只提示一次。提示不算当前错误，不影响更新后的启动检查，也不重放操作。
- **命令与查询。** 没有新命令。提示用 `notification.history` 标为已读或清除，用 `clipboard.copy` 复制。查 `ui.state.notifications` 的 `count`、`unread`、`hasUnreadError`。
- **内容。** 第一行是版本、构建号和启动时间，其后是 Go 运行时的原始输出，可能含仓库路径。只留在本机，保留最近五份。强制结束进程和断电不产生记录。

## 仓库撤销与重做

| 归属 | 保存与恢复 | 命令与查询 |
| --- | --- | --- |
| 每个仓库的两侧操作栈 | 初始都为空。工作区沿用 `Undo` 和 `Redo`。切仓库显示其自己的栈，切页或切文件保留原目标，恢复只安装记录，不重放操作，不自动继续组合。没有新增设置或单独的页内状态。 | `history.undo` 与 `history.redo` 作用于前台仓库。操作历史按钮、菜单和命令入口共用处理器。查询 `ui.state.repositories[].undo` 的 `pastCount`、`futureCount`、`nextUndo`、`nextRedo`、`busy`、`digest` 和 `token`。 |
| 执行与关联 | 任务、连接、取消回调和忙碌状态只在本次运行有效。组合和实际回执关联随载荷保存。无关联的旧记录仍按载荷核对。移动成功而保存失败时报告失败，已经发布的实际效果保留。 | 可选 `projectionToken` 使用查询的 `token`，过期则在执行第一步前拒绝。端点可查 `kind`、`payloadKey`、`groupRemaining`、`origin` 与 `latest`。组合进度查 `commandSequences`。 |

收藏只恢复成员变化，设置与栈配对保存。筛选或范围读取失败、取消和结果过期时不移栈，保留已发布的列表和后输入的草稿。重新打开页面使用原位置和新实例。再次关闭前核对页面仍是当前非主页，导航和输入与保存的页面相符。

## 讨论、Todo 与管理面板

| 归属 | 保留与恢复 | 命令与查询 |
| --- | --- | --- |
| 各页的讨论面板 | 初始收起。编辑标识、展开折叠、话题、面板滚动和阅读锚点随原页面保存。切文件按内容锚点选择讨论，工作区历史确认、临时定位和输入法组合不落盘。 | `collaboration.view`、`comment.locate`、`thread.create`、`thread.delete`，查页面 `collaboration` 和 `workingComments` |
| 各 Todo 页的列表 | 各页单独保留选择、筛选、标签、分支、查找和列表位置。新页无选中项，查找默认关闭。分隔位置沿用页种布局。找回位置不重放打开、选中或滚动操作。 | `todo.open`、`todo.item.open`、`collaboration.view`，查页面 `collaboration` 与查找令牌 |
| 目录仓库的事项、评论和草稿 | 由原协作存储按修订保存，窗口重启读取记录。保存失败时本机暂留输入并保留原页。其他仓库来源仍在编辑时禁止迁移同一草稿。 | `todo.list`、`todo.get`、`thread.list`、`thread.get`、`todo.update`、`comment.reply`、`collaboration.draft`、`collaboration.draft.discard`，查顶层 `collaboration` 计数及修订 |
| 应用管理窗口 | 客户端授权沿用协作存储，默认不授予外部写入。管理选择、待恢复请求和一次性显示内容只在本次运行中使用。无新增设置。 | `collaboration.client`、`collaboration.management`、`collaboration.grant`、`collaboration.revoke`，查 `managementRepository`、`managementClient` |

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

## 提交详情和完整提交信息

- `detail.mode` 和 `file.side` 属于页面当前阅读目标。默认使用变更列表和新侧，冲突文件可选择工作区、基准、我方或对方。用 `ui.state` 中的 `reading`、`detailMode`、`pendingDetailMode`、`availableFileSides` 和 `contentMessage` 区分请求与已显示内容。切换或重启只恢复已生效的模式和版本。未完成的选择不入存档，工作区计数从新读取计算。
- `layout.detail` 改变页面的详情放大状态。默认不放大，随页面恢复父提交、储藏分量、信息区展开、位置与详情布局。查询 `detailFocused`、`detailsVisible`、`detailsAvailable` 和 `commitInfoOpen`。切换文件不改变页面布局。
- `message.open` 打开应用级的完整提交信息，默认关闭。查询 `panels.commitMessage` 和 `commitMessage`。切换或关闭来源页不改变面板，恢复保存的提交、开关和滚动位置，不重放打开动作。上述四条命令都不写全局偏好。

## 正文、文件选择与各处文本阅读

- `file.select`、`file.load` 与 `file.view` 作用于指定页的当前文件。用 `ui.state` 中的 `fileRequest`、`fileState`、`selectedTarget`、`displayedTarget` 和 `content` 核实请求与实际显示状态。文件未就绪时继续显示上一次成功内容，取消和失败不发布新路径。扩大的文件读取上限只对本次操作生效。
- 源码的顶行与行内偏移随原页面和文件保存，默认在文首。切页、换文件返回或重启时按原文档的行锚点恢复。缩小字号或增大宽度后，超出当前行高的偏移回到原行行首。旧记录没有有效锚点时沿用纵向坐标。显式用 `xggitctl file open --line` 指定的行和 `content.goto.apply` 仍优先。恢复不重放命令，不增加设置。用 `ui.state` 的 `visible.lines` 核对可见行。
- `diff.context`、`diff.expand`、`diff.navigate`、`image.zoom`、`markdown.toc` 和 `markdown.diagram` 分别由 `diff`、`imageZoom`、`imageFit` 与 `markdown` 反映。上下文默认继承设置，图片默认原尺寸，目录关闭，图表默认显示图形。页面保留显示选项，阅读位置按文档恢复。换文件或重启时先核对文档和块摘要，再安装保存值。
- `reader.control`、`content.find`、`content.find.move`、`content.find.close`、`content.goto`、`content.goto.apply`、`content.goto.close` 与三条 `diagnostics.find` 系列命令只改变所属文档或面板的阅读状态。用 `readers`、页面 `content` 和日志摘要核实。默认查找和跳行关闭，未提交文本按原草稿规则保存，恢复不触发定位或焦点请求。上述命令均不增加全局设置。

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

## 历史筛选进行中的编辑

普通历史页拥有已应用列表、提交的筛选请求和独立的定位输入。默认无待处理请求。切文件保留，切页随原页面保留。可编辑性、进度按钮和任务代次只在运行时派生，不进设置。重启按已生效条件装入列表，恢复的未完成请求标为中断。只有显式重试才重新提交。

| 页面状态 | 操作和观察 |
| --- | --- |
| 可替换的筛选正在读取 | `history.find` 编辑保留原筛选。用 `history.search` 编辑已显示条件或用 `history.filters.clear` 清空会取代旧请求。定位移动、取消定位、重试和 `history.background` 暂停。仅 `task.cancel` 可按原代次取消筛选 |
| 刷新来源或列表、排序、翻页、恢复 | 只读保留原列表。暂时禁用定位输入和条件提交，拒绝时返回 `view_not_ready`。完成后重新获取查找令牌 |
| 筛选取消或失败 | 已应用列表保持不变，按原查询的重试资格显示 `page.query.retry`。重试成功后按新列表重算定位 |

内部状态 `historySearch.canEdit` 表示可提交编辑，`filterStatus` 报告 `running`、`complete`、`canceled` 或 `failed`。`filterAction` 可为 `cancel`、`retry`，无动作时省略。筛选和定位分别报告自己的动作。

`ui state --include search,find,actions` 的 `actions` 中，`ui.find`、`ui.filter` 表示编辑准入，`ui.background` 表示补全准入。`search.filter.requested` 与已显示条件分开，`canCancel` 与 `canRetry` 对应当前筛选的可用操作。新操作获准后旧的等待回执返回 `view_changed`。只修改定位时，原筛选仍可交付。

## 界面和 CLI 的共同观察边界

| 归属 | 默认值、切换及重启 | 操作与查询 |
| --- | --- | --- |
| 应用连接 | 新安装默认关闭。显式配置同时设置连接和正文读取，切仓、切页、换文件都保留已保存设置。恢复工作区不会触发设置命令。 | `automation.configure`、`automation.status` 和 `ui.state.automation` 的 `enabled`、`running`、`contentRead` |
| 本次运行的报告 | 报告初始隐藏，只对当前连接设置会话有效。重启、关闭服务或重新配置记录后不自动打开。清空须校验原会话且报告已显示。复制、清空绑定同一监听器和内容版本，直接请求、设置、预设和嵌套组合均适用。 | `automation.report` 的 `show`、`hide`、`clear` 及 `clipboard.copy` 的 `cli-usage`，查 `automation.reportVisible`、`automation.usageCount`、`automation.feedbackCount` 及请求结果 |
| 本次运行的页面标记 | 默认无标记。作者与授权、页面、文档或阅读姿态不符时不显示。撤销正文许可移除含行号的组，关闭连接或重启清空所有组。 | `ui.mark.set`、`ui.mark.clear`，查 `automation.markCount` 和获准页面的 `cli.ui.state` |
| 查询与跳转 | 状态令牌、上下文版本、轮询回执和来源引用只对原运行有效。打开目标交由页面功能保存已落位的阅读状态。切换和恢复均不重新发送请求。 | `ui.state`、`ui.commands`、`ui.result`、`automation.context`、`ui.show`，查 `token`、`repositories`、`jobs` 与 `activePage` |

选区引用属于本次连接中的原页面和文件，默认没有，设置与工作区快照不保存。查询 `cli.ui.state` 的 `selection[].ref` 或包含目标的 `targets[].ref` 时，同一文档的 Diff 左右侧、不同起止行以及源码阅读姿态各自取得引用。同一选区且绑定一致时复用尚未过期的引用。`ui.mark.set` 和 `ui.show` 使用前重新核对现场。切页或换文件不重放标记，关闭连接或重启后原引用失效。

外部状态、命令和回执只包含各自允许的字段。远程等待按原请求或页面继续观察，不再提交打开或查找。只读观察本身没有独立页面、等待槽或工作区存档。


[第一轮审查](command-query-audit.md)记录了四类差异及修复结果。单独查询不得创建业务执行、发起任务或替用户提交草稿。CLI 只返回允许公开的字段。验证时按相同仓库、工作树、页面、版本和读取阶段对照。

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

## 大历史定位的运行时数据

定位输入、模式和当前命中仍归页面，默认不启用定位。切文件保留，切页按各自的条件与索引处理。重启安装已保存的输入和当前命中，再计算结果，不重放前后跳转。比较列表保留独立输入。解析结果、高亮规则、正文块号和命中切片仅供运行时读取，不增加设置项、存档字段或命令。

控件和 CLI 仍使用 `history.find`。通过 `ui state --include history,search,find` 核对 `history.rows/cursor/selectionCount`、`search.locate.status/matchCount/currentIndex/currentTarget` 和 `find.mode`。预览只覆盖已加载内容，完整数量以 `status=complete` 为准。切换筛选或索引后不沿用旧扫描的结论。

完整定位的有序命中、按提交 ID 判断是否高亮的集合和不可见字段提示均由当前页派生。默认为空。切换文件不改变历史范围，改变筛选时按新索引重算。恢复时跟随分支的页面使用重新读取的引用，固定版本保留原提交范围。定位和 `history.load` 都使用与 `historyWindow` 相同的查询。按提交 ID 找回当前命中，序号可以随新提交变化，不重放上一个或下一个命令。已筛选范围的加速路径不新增设置、命令或持久化数据。

## 文件树地址与阅读侧校验

文件模式和已加载范围属于页面，活动 Diff 侧属于当前文件的阅读位置。默认沿用页面原有模式、目录按需加载和新侧阅读规则。切换文件或页面后按对应内容计算地址和令牌。重启恢复保存的目标和阅读位置，装入目录后重新生成文件清单。令牌、链接及目录修订不写入设置，不重放选文件、展开目录或切侧命令。

使用 `detail.mode`、`files.scope`、`file.select`、`reader.control` 和 `ui.show` 验证。核对 `ui state --include files` 的 `files.mode/count/path`、`displayedTarget.side/version`、`relations.displayed` 和 `viewToken`。固定版本树中 `ui/current/files` 与 `files/selection` 的同一路径给出相同的 `blob` 地址。列表更新或活动侧变化后，带旧令牌的操作返回 `view_changed`，不改变当前选择。

## 共读地址、可见列表与日期定位

- 阅读位置属于当前标签的文件正文。默认按已安装的阅读侧生成 `relations.displayed`，显式读另一侧的行保留当前侧。文件切换后重算，切回或重启从已保存的比较和阅读位置恢复。通过 `ui.show` 打开固定地址。核对 `ui state` 的 `selectedTarget.path`、`displayedTarget.path/version/side` 和 `relations.displayed`，改名时清单路径与源码路径可以不同。
- 行序、选择和光标属于当前标签的表格。默认显示原列表。普通历史用 `history.select`，比较行用 `comparison.inspect`。固定比较初始选中两端且没有单行光标。比较表无可见光标时 next 从首行、prev 从末行开始，到边界返回 `end_of_window`。切换文件后按适用的比较范围重算，切页保留临时查看，重启只恢复原比较和已保存的列表选项。查询 `ui state --include history,comparison` 的 `history.rows/selectionCount/cursor/window`、比较列表的 `history.view/filter`、`comparison.endpoints/inspectedCommit` 及 `ui/current/list`、`list/selection`、`list/cursor`。使用旧 `viewToken` 操作变化后的列表会被拒绝。
- 日期高亮由当前历史页的 `history.find` 条件、索引与命中集合派生。默认无高亮，换文件保留历史条件，切换标签或重启后按对应页面的条件和索引恢复。扫描未完成时不预先标记整列。核对 `ui state --include search` 的 `search.locate.status/matchCount`。
- 以上修改不增加命令、设置项或存档字段。链接、行投影、校验值和命中集合仅在运行中生成。恢复不重放打开、定位跳转、行选择或临时查看。

## 阅读目标的所有权

页面持有阅读会话。仓库和工作树限定身份，比较版本、范围、单文件路径及侧别随标签和导航快照保存。普通切页保留临时查看，重启恢复原目标，切换方向同步文件名。旧格式继续可读。异步等待和显示投影不落盘。无新设置、命令或默认值。沿用 ui.show、search.open、comparison.pin、comparison.inspect、comparison.swap、navigation.recent.open、navigation.back、navigation.forward、file.history、file.blame、detail.mode 和 page.refresh。用 ui state 的 page、readiness、selectedTarget、displayedTarget 和 comparison.endpoints 核对结果。

比较标签的持久目标包含有序端点、范围、单文件路径及侧别。临时查看不改变最近访问目标。交换方向成功后按 Git 变更记录同步文件名。最近访问重建与重启均恢复原目标，不重放临时操作。无新增偏好或命令。新旧侧实际版本与路径由 `ui state` 的 `displayedTarget.version`、`displayedTarget.path` 联合报告，`selectedTarget.path` 仍为清单路径。

源码和 Diff 的阅读位置属于页面的当前文件，每次导航访问保留一个独立快照。离开或保存工作区时，只把与当前页、文件、版本和侧别匹配的视口与选区交给当前访问。普通切页保留页面状态，同页访问不同行分别恢复。就地定位不另增访问，也不把当前的查找草稿写到别的访问。

工作区 v2 的页面与访问记录在 `Reading` 里可带 `PendingReveal`，只取 `source`、`old` 或 `new`。它表示当前光标已接受，尚待布局显示。首帧前切走、刷新或退出，返回时仅在原文档及有效选区上显示一次。没有该字段时以保存的实际视口为准，顶部也是有效位置。新定位优先，已确认、内容过期、侧别不合或选区无效时都不能重放。原生请求、焦点和代次不写盘。没有新的设置或默认值。

控件与 `ui.show`、`page.activate`、`navigation.back`、`navigation.forward`、`page.refresh` 共用命令路径。重启只安装状态，命令完成时机不变。用 `ui.state.repositories[].navigation` 的 `count`、`index`、`back`、`forward` 和页面的 `reading` 核对。实际屏幕位置通过 CLI 的 `ui state --visible` 检查 `visible.side` 与 `visible.lines[].number`。

前进后退比较完整的已保存阅读目标，同一提交对下显式打开的不同文件范围或侧别各自保留。就地 `file.side` 和 `detail.mode` 成功后，更新该操作开始时的访问点。切到后台时只更新仍在历史中的原快照，保存侧别、模式和阅读位置。取消或失败保留原快照。工作区沿用 v2，定位按上述规则保存，恢复不重放命令。异步 `file.select` 的结果只交付到仍匹配原阅读目标和选择的标签，允许原标签处于后台。拒绝旧结果时，当前文件和已显示正文保持一致。

未跟踪文件的工作树版本和路径属于单文件阅读标签。由 `ui.show` 打开正式读取地址时使用已解析的源码坐标，`displayedTarget` 返回 source、WORKTREE 和实际路径。跟踪文件继续返回其实际比较或源码。可变地址失效时保持当前页面，重新读取地址后才能打开。重启按标签快照恢复，原地址和读取任务不持久化。CLI 参数解析仅属于单次调用，保持原命令、默认值及设置。

无对应 Diff 行时，源码行地址让 `ui.show` 在原比较标签中显示已验证的所选侧源码。用 `displayedTarget.kind`、`path`、`version` 和比较端点核对结果。Diff 选区和评论仍使用 Diff 坐标。比较刷新或恢复时按已保存的范围和文件解析新旧路径，旧格式继续读取。选区和位置沿用可变内容核对，恢复时不重放命令。无新增设置、命令、默认值或快照字段。

HEAD 驱动的工作区比较仍按工作树、范围、模式、路径及侧别识别原标签。快照中的旧 HEAD 是上次显示值，恢复时读实际 HEAD 并一并安装端点、文件清单、正文和提交元数据。界面查询与评论定位取已交付的基准。内容变化时丢弃过期源码坐标，保留仍支持的预览和侧别。无新增设置或持久化字段。行地址转发保持源码与 Diff 的坐标类型。

### 页面读取和后续任务

读取属于发起时的仓库、页面和目标。工作区保存内容目标、草稿和阅读位置，任务代次、命令执行、Git 绑定与交接副本均不进存档。重启先安装保存的页面 ID，再确认仓库和工作树，最后交给原来的内容读取。切页后可以完成仍属原页的工作。替换页面、切换文件或改变选择使原目标失效时，旧结果不得写到新目标上。失败或取消只结束自己的等待。

没有新增命令、偏好或查询字段。通过已有的 `page.refresh`、`history.load`、`history.select`、`code.search`、`file.blame` 等进入各自流程。用 `ui.state` 的 `page`、`readiness`、`selectedTarget` 与 `displayedTarget` 对照发起页、等待状态和实际交付的内容，再查看该命令的任务和回执。恢复不重放用户操作。

## 比较详情与搜索选择

普通切页保留当前临时查看，重启恢复原比较。显式请求整个比较的 `ui.show` 跳过正在临时查看的标签，优先复用显示相同完整比较的页面。核对 `ui state` 的 `displayedTarget.old` 和 `displayedTarget.new`。固定单文件比较的 `detail.mode`、`page.refresh` 保留原侧别和改名前后的路径映射，用 `displayedTarget.path` 核对实际源码。

`search.open` 等待恢复期间，`search.select` 改选会使先前的跳转失效。等待和占位行只属当前页面运行期，不存储、不重放。无新增设置或命令。

## 单文件目标和延迟恢复

`ui.show`、`search.open` 打开的单文件范围属于标签，工作区保存为可选的 `SinglePath`。默认空值，旧工作区沿用原范围。刷新、切页和重启保留该路径；完整比较仍可在不同文件间导航。最近记录对限定路径的比较保存侧别。无新增应用设置。只恢复已保存的目标和阅读位置，不重放打开、定位或发表评论。

`comment.locate`、`file.history`、`file.blame` 和 `navigation.recent.open` 命中正在恢复的页面时协调读取。核对版本、路径或评论上下文后才激活，失败和取消时保留原前台。用 `ui state` 的 `page`、`readiness`、`displayedTarget`，以及 `file list --all` 的 `total` 和 `items[].selected` 检查页面、文件范围及版本。

## 休眠主历史和文件定位

`history.latest` 和自动化的 `history.locate` 可以从其他标签直接读取尚未恢复的主历史。`history.select` 安装实际选中提交。失败、取消或用户切走时不接管前台。筛选、查询和所选提交属于历史页，重启按快照恢复，不重新执行定位。只读查询不激活标签。

`file.blame` 的路径、版本、选中行和视口属于该标签，由 `internal/feature/blame` 保存和恢复。选中行同时存行号和位置，重新读取后按行号找回。空选择时 `blame.move` 的 `first` 和 `last` 直接选首行或末行，四种相对移动首次仍选第 1 行。`blame.select`、`blame.move`、`blame.open` 和 `blame.columns` 是稳定命令，结果查询 `ui state` 的 `blameNavigation` 和 `blameColumns`，恢复时不重放。重启后直接恢复注释列表，读取成功后 `ui state` 的 `readiness` 为 `ready`，无需切换标签或打开文件正文。

`search.open` 和 `ui.show` 共用已验证的文件阅读页。明确行号时定位到原文件对应行，未提供行号时保留阅读位置。切换文件或标签后，阅读选项和草稿仍属原页面，重启沿用页面快照，不重放打开请求。通过 `ui state` 的 `page`、`displayedTarget`、`readiness` 和 `read xggit://ui/tabs` 的 `items[].id`、`active` 核实结果。不新增设置或持久化字段。

## 文件清单续页与标签读取

`file list` 默认按当前页面的文件栏返回 50 项，`--limit` 支持 1 至 200 项。使用 `--cursor` 传递上一页的 `nextCursor`，或用 `--all` 汇总。查询字段包括 `items[].selected`、`total`、`returned`、`complete`。切换文件、页面、比较对象、过滤、布局和排序或重新加载后旧游标可能返回 `cursor_expired`。重启后需从头查询。指定 `--rev` 时读取对应版本树。

`tag list` 的 `oid` 和 `targetType` 描述最终对象，`objectOID` 标识标签引用直接指向的对象。跟随 `address` 读取非提交标签详情时，若标签改指则返回 `source_changed`。文件清单及标签详情均为只读查询，不切换页面或改变选中项。续页信息只在请求间传递，不新增设置或工作区状态，恢复时不重放查询。

## 类型变更与历史日期范围

`file.select`、文件栏选择和前后导航沿用页面的当前路径。类型变化的两个补丁段属于同一项，切换文件、页面和重启后按原版本与路径重新读取，保留原有目录展开状态。文件地址和路径两种 `diff read` 均保留 Git 输出，包括子模块提交 ID。查询继续使用 `ui state --include files,diff`。

日期属于原页面的定位或筛选条件。`history.find`、`history.search` 和 CLI 的 `ui find`、`ui filter` 在同一历史范围按提交者时间判断成员，`ui state --include search` 报告命中数量与完成状态。切换文件保留条件，切页或重启沿用原恢复策略。以上修复不新增设置、默认值或持久化字段，不重放用户操作。

## 变更中同名的文件与目录

同一路径在比较两侧分别为文件和目录时，文件行与目录行独立。页面的选中文件与目录展开状态分别通过 `file.select`、`tree.expand` 操作，两者使用相同的仓库相对路径。切换文件按原规则展开父目录。切页及重启恢复原路径和展开集合，行标识随当前树重建，不重放命令，不新增设置或默认值。

`ui state --include files` 的 `files.path`、`files.count` 与 `file list` 的 `path`、`selected` 均按文件统计。无过滤、未截断时，每项变更只出现一次，`file next` 和 `file prev` 与列表同序。折叠、排序、文件夹优先和布局不改变变更集合。`diff read --at-ref` 按文件地址只读取目标变更。

## 本地更新被跳过

手动和自动检查都执行 `updates.check`。本地包无效时继续查远程源，取消时停止。面板读取 `updates.localRejected`，成功回执的 `update.checked` 同时报告该标志和远程结果。两端均失败时仍报告远程错误。本地拒绝提示属于当前应用进程，默认关闭，切换页面或文件不影响它，下次正常检查会清除。它不进入设置或重启快照，恢复工作区不会重放检查。

检查失败保留远程候选，撤销旧本地候选。安装前复核失败同样撤销本地候选。两条命令在实际撤销时发布 `update.offer.invalidated`，清空 `updates.candidate` 和 `updates.candidateBuild` 并使旧令牌失效。复核失败保留原 `updates.transactionId` 和恢复入口。重启按源恢复最近检查摘要与远程版本提示，本地可用标记仅来自当前进程已验证的候选。自动失败时根据 `updates.latestCheckOutcome` 提示重试，用户通过原检查命令重试。安装失败不改写检查历史。

## 侧栏默认引用排序

默认引用排序属于页面。新页面按名称排序，文件夹优先关闭。切换文件保留当前值，切页和重启直接恢复对应页面的侧栏偏好。单独配置的分组保持覆盖值，恢复跟随时重新使用该页默认值。文件栏偏好独立，不新增应用设置。

菜单和命令面板共用 `sidebar.configure`。表单由宿主提供原页 ID，组排序从目标页的对应组读取。切前台不替换显式目标，关页或同 ID 重开后需重新选择。省略 `group` 时，`sort` 可取 `name` 或 `recent`，`foldersFirst` 为独立布尔值，未指定项保持原值。仍接受 `folders-name` 和 `folders-recent`，显式传入的 `foldersFirst` 优先。读取 `sidebarPreferences.order`、`sidebarPreferences.foldersFirst` 可分别获得两个值，`sidebarPreferences.sort` 继续返回原组合标识。回执中的 `order` 与 `foldersFirst` 对应此次设置的页面默认值或目标分组有效值。

`sidebar.configure` 的 `mode` 候选与侧栏共用 `all`、`references`、`selected`、`hidden`。新页默认 `all`，当前值见 `sidebarPreferences.mode`。选择候选只编辑命令草稿，执行成功才改变本页。切换文件保留，切页和重启恢复对应页，不改变应用设置。

## 变更和文件树排序

文件列表属于标签，初始过滤为空、按树显示、目录按需读取。`files.filter`、`files.scope` 和 `files.layout` 管理过滤、已加载或全部路径、树或路径列表。切换文件保留这些选择，切页使用各页的值。查 `filesView` 的 `filter`、`scope`、`layout` 和 `pending`。等待全路径时新输入立即生效，路径到达时保留该输入。清空过滤还原显式展开的目录。

`tree.expand` 的文件分支记录展开选择，`tree.retry` 只重读失败的目录。查 `expandedDirectories`、`fileDirectories`、`fileDirectoriesOmitted` 和 `directoryRead`。重启直接安装保存的选择与位置，按需重读内容，不重放展开和重试。读取任务、失败、统计和目录缓存不写入设置或工作区。`files.columns` 按标签类型共享，拒绝尚未恢复的页面。

排序属于页面。新页及旧快照使用默认顺序，文件夹优先关闭。同一页面的变更和文件树共用选择，切换文件、提交或布局时保留。路径列表停用文件夹优先并记住其值。工作区恢复直接安装 FileSort 和 FilesFoldersFirst，不写应用设置，不重放菜单或目录命令。

“排列”菜单和命令面板共用 `files.sort`，至少指定 `sort`（`default`、`name`、`name-desc`）或布尔值 `foldersFirst` 中的一项。省略项保持原值，可传 `projectionToken` 拒绝过期操作。成功发布 `files.view.applied`。排序改变时从列表顶部查看新顺序，保留当前文件、正文、过滤和展开集合，不读取新目录。查询字段为 `filesView.sort`、`filesView.foldersFirst` 和 `filesView.layout`。本机 CLI 通过 `ui state --include files` 查询相应的 `files` 字段。默认顺序下 `file list`、`file next`、`file prev` 同样按目录层级遍历过滤后的已加载文件，包括已折叠的子树。箭头与图标仍使用 `tree.expand`，不新增独立状态。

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

## 本机 CLI、地址和主历史首条 · 2026-12-15

| 归属 | 保存与恢复 | 命令和观察 |
| --- | --- | --- |
| 应用连接 | `localCLIEnabled` 默认关闭。旧授权开关不迁移为开启，保留旧工作区草稿字段用于无损往返。新草稿切页、重启可恢复，保存成功才开关监听及正文能力 | `settings.open`、`settings.edit`、`settings.apply`、`automation.configure enabled`、`automation.status`、`clipboard.copy kind=cli-connection`。CLI 用 `status` 查询 instanceId、runId 和 protocol |
| 仓库别名 | 按目录条目保存为目录的命名空间别名，首次由末级目录和可用的远端名生成，冲突加编号。无应用设置。切仓、改显示名、重启保留已保存值 | `repo list` 的 alias、id、sourceId、location、worktrees。`repo alias OLD NEW` 走 `catalog.edit` 的 target 字段 |
| 文件整读和工作区比较 | 查询参数仅本次有效，默认分页，不写设置。切页和重启不恢复查询或重放比较。显式展示仍沿用当前页面的 `ui.show` | `file read`、`commit files`、`diff files/read`、`workspace list` 可加 `--all`，观察 `pages/total/returned/complete`。`HEAD WORKTREE`、`HEAD INDEX`、`INDEX WORKTREE` 返回 `scope/head/includesUntracked`，显式 `compare … --path` 后查 `ui state` 的 `displayedTarget.scope/old/new/path` |
| 主历史 | 保留原查询和行序，刷新后以 OID 保存选中项。切页或重启恢复这个提交，绝不重新执行 latest 或把它替换为 HEAD | `history.latest`、`history.locate` 和 `history.select`。`ui state --include history,files` 的 history.cursor、selectedTarget、displayedTarget、viewToken。定位回执另查 arrivedTarget 和 stillCurrent |
| 文件和视口 | 当前文件沿用既有页面阅读状态。实际可见行、当前焦点、选择版本、标记、短期来源引用与操作回执均不作为设置，切换后需重新核实现场，关闭连接时清除临时标记与操作表 | `ui.show`、`file.select`、`ui.mark.set/clear` 和列表查找。`ui state` 的 regions、relations、selectionToken、selection、visible、lines、focus、markCount。`ui result` 只查本机已接纳操作 |
| 已发布讨论 | 新建或回复时共享 CLI 作者，既有作者和已发表内容保留。使用原协作存储和幂等收据，重启不重发 | `todo.create`、`todo.update`、评论发布命令。CLI 用 `todo list/show`、`receipt get` 查 address、ref、revision、requestKey 等适用字段 |

## 提交评论与历史分隔

评论开关和草稿目标属于当前页面，沿用 `collaboration.view`、`collaboration.draft` 及 `ui.state.repositories[].pages[].collaboration` 的 `Open`、`Editing`。短窗口的显示高度由已打开评论和可用区域计算，默认无额外限制，不增加设置或保存字段。换页面、文件或重启按原状态重新计算，不重放编辑或调整尺寸。只有显式拖动沿用 `layout.resize`，偏好值查 `ui.state.layout.historyHeight`。改动导航仍为 `diff.navigate`，工作区徽标的展示后缀不改变菜单目标或排序身份。

## 第十一轮目录选择与仓库管理

本轮不增加设置或存档字段。以下面板属于应用，切换仓库页面或文件不另存一份。重启按已有工作区和草稿规则恢复，不重放目录读取、打开、探测、移动、归档或删除。

- 目录窗口默认关闭。打开时默认无选择、空过滤、名称升序，关闭或重启释放本次选择、待前往地址和错误。只沿用原有按来源保存的访问历史。用 `repo.browse` 的 `address`、`go`、`filter`、`select`、`enter`、`sort`、`refresh` 等模式浏览。查 `ui.state.repositoryBrowser` 的 `address`、`path`、`names`、`query`、`selected`、`sort`、`showHidden` 和新增的 `ready`、`missingSelection`、`target`。进入目录后还需 `repo.open`、`repo.ssh.open` 或浏览器 `choose` 才会打开仓库或填写管理草稿。
- `repo.source.configure` 切换来源时，工作区连同所选来源保存管理窗口的草稿。从未建立草稿表时保留 `null`，已用完最后一条草稿时保留 `{}`。普通窗口快照仍写出对象。恢复只安装窗口值，不执行切换来源的命令。
- 管理面板按原规则恢复筛选、选中项、阅读位置和草稿。查 `ui.state.catalog.panel`、`data`、`token`、`interactionError`。显示筛选外条目用 `catalog.filter` 清空查询，必要时范围改为全部。已保存的共享配置按 `catalog.section`、`catalog.filter` 和 `catalog.profile.select` 查找，编辑用 `catalog.profile.draft`。仓库选择和编辑用 `catalog.select`、`catalog.draft`，打开已保存来源用 `catalog.activate`。保存或组内移动沿用 `repo.source.configure`、`catalog.edit`。关闭、归档、恢复及删除沿用 `catalog.close`、`catalog.remove`、`catalog.restore`、`connection.remove`、`execution.remove`。确认菜单默认关闭，确认状态与交互错误不持久化。
- SSH 表单沿用 `repo.ssh.dialog`、`repo.draft`、`repo.ssh.probe`、`repo.ssh.open`，查 `ui.state.panels.ssh`、`ui.state.inputDrafts.ssh`、`ui.state.sshProbe`。端口和路径提示从草稿计算，滚动与焦点只在当前表单生效。

## 第十轮操作历史、组合 Todo 和诊断

本轮不增加设置项或存档字段。切换页面、仓库、文件及重启沿用原工作区恢复，恢复只安装已有值，不执行筛选按钮、清空、逆向或发布动作。

- 应用操作历史用 `operations.filter`、`operations.select` 和 `operations.clear`，查看 `ui.state.operations` 的 `query`、`scope`、`result`、`visibleCount`、`retainedCount` 及 `token`。清空确认是组件瞬态，默认关闭，仅未筛选的同一版本可确认。明确调用命令仍清空全部记录。当前仓库的 `history.undo`、`history.redo` 沿用 `repositories[].undo`，仅完成后显示原操作回显，视图版本改变即失效。
- 引用属于仓库，列表条件和编辑对象属于 Todo 页。查 `ui.state.repositories[].pages[].collaboration` 的 `Selected`、`Editing`、`Tag`、`Query` 和 `Filter`。选择器是临时菜单，默认关闭，输入和键盘候选不保存。用 `todo.list` 查询候选，用 `todo.update` 添加或保存说明，`todo.get` 查询条目。编辑与草稿仍用 `collaboration.view` 和 `collaboration.draft`，超限阻止保存说明，收起保留草稿。缩窗不改用户保存的分隔偏好。
- 诊断属于应用，`diagnostics.filter`、`diagnostics.filters.clear` 和 `diagnostics.section` 对应 `ui.state.diagnostics` 的 `query`、`kind`、`level`、`visibleCount` 和 `detail.section`。分区查找仍经 `reader.control` 或 `diagnostics.find`，检查 `detail.find.error`。文件和命令输出共用显示逻辑，保持原正文阅读状态，紧凑布局和错误文案随当前视图计算。

## 第九轮搜索与阅读反馈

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

每项改动需要记录对应的稳定命令、可查询字段以及失败时的结果。验证应覆盖命令入口、切换和重启。新增事件 API 或 UI 包时，也要扩展命令边界检查。[命令注册与状态清单](command-contracts.md)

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

## 主窗口任务进度

进度浮层属于当前应用运行，默认隐藏。打开仓库、导出、页内读取及仓库定位等任务持续满 250 毫秒后，可显示在主窗口右下角的通知图标左侧，完成即收起。切换页或仓库时按当前页和仓库重新选择，应用级任务仍可显示。浮层和显示计时均不保存，重启时从新任务开始。大合并文件清单、行数和专用面板的进度继续在各自位置提供。

`ui.state.activity.progress` 返回当前可显示任务的名称、身份、代次及取消请求。界面发布其中的 `task.cancel`，诊断导出沿用 `diagnostics.cancel`。按钮只针对原任务代次，过期事件静默失效。自动读取引用和子模块状态仍在活动面板中观察。`ui.state.activity.jobs` 继续即时列出活动面板中的任务。浮层展示变化属于派生的运行时状态，不单独增加状态版本。

## 命令目标、正文与预览

Diff 分段的函数名和行号按页内当前文件的原始 Git 版本计算。`diff.navigate` 按当前光标定位，`diff.context`、`diff.expand` 和 `clipboard.copy` 沿用原范围。换页、切文件与重启后从已有选择和上下文重建，不重放导航。派生范围缓存初始为空，不写入设置。通过 `ui.state.repositories[].pages[].diff` 的 `currentHunk`、`insideHunk`、`visibleHunks`、`regions` 与 `hunkHeaders` 核对。

| 交互 | 归属、恢复与查询 |
| --- | --- |
| 命令表单 | 可用原因属于当前工作区的命令表单，随所选命令、目标页及参数重新计算。指定页关闭或重建后须重新选目标。可通过 `ui.commands` 查询前台命令目录。提交 `comparison.pin` 等命令时使用绑定页的实例与参数，恢复表单只安装草稿。 |
| 源码及 Diff 查找 | 查询、选区和查找选项属于页内的当前文件及对应侧，由现有 `content.find` 编辑。`ui.state.repositories[].pages[].content.sides[].find` 提供命中数、当前项和正则错误。匹配摘要默认为空，切换查询、选区、侧或正文时重新核算。普通单选的 `cursor` 和 `lineCount` 从同一文本快照读取。只读结果和 `content.goto.apply`、`diff.navigate` 的计划独立持有选区、查找范围、折叠、跳转原点和展开范围，未发布时不改变当前文件。只读观察不执行查找或跳行，切页或重启仍从原有阅读状态恢复，匹配摘要不写入设置。 |
| 标签页与 Diff | 每个标签页持有自己的阅读位置、选择、评论目标与焦点。应用只在内存中复用同一文档版本的解析结果。`ui.state.repositories[].pages[].diff.noNewline` 的坐标随当前文件补丁生成，切换文件或恢复文档时按原数据重建，不新增设置或命令。切回标签页或按工作区恢复时新建控件，旧挂载的事件失效。单／双栏沿用 `editor.configure` 的 `columns` 与原页设置，增删标记位置沿用应用设置。 |
| Mermaid | 沿用文件级 `markdown.diagram` 和块的已存显示模式。靠近视口时请求图形，离屏收回像素，保持阅读位置的占位尺寸。释放后回看重新生成，失败可读源码，预算不足可滚动或切到源码。像素预算为组件常量，重启时缓存为空。 |
| AI 客户端 | `xggitctl ui state --include actions` 根据本次授权、作者、活动页和面板返回操作状态。可查询授权范围内后台页的阅读状态。前台页签发视图令牌。授权范围和写入准入仍在 `ui show`、`ui mark set`、`ui find` 执行时核对。可用原因、令牌和恢复中的状态均为运行时值。 |

分批历史属于对应仓库中的当前标签。`repo.ssh.open`、`history.scope`、`history.load` 和 `page.refresh` 继续按已设上限加载。首批可见后，`history.select` 和 `file.select` 的详情交付不会取消该页的列表补读，补读也不能抢回选择。新查询、来源变化或取消使旧结果失效。切页保留原页已完成的窗口，重启按保存的查询、选择和阅读位置重新读取，沿用既有设置和默认值。传输批量仅在同一次读取内有效，不持久化。通过 `ui.state.repositories[].pages[].historyWindow` 的 `loaded`、`totalKnown`、`hasMore` 以及同页的 `selectedTarget`、`displayedTarget` 和 `readingPending` 核对列表与详情。

历史页用 `history.select` 切换提交。等待期间可显示本页上一次成功读取的详情快照，暂停其中的文件和正文操作。新文件列表与首个 Diff 一起发布后恢复可用。已有的失败和取消反馈继续沿原命令处理。`ui.state.repositories[].pages[]` 用 `selectedTarget` 表示新选择、`displayedTarget` 表示仍显示的旧详情，`readingPending` 表示正在读取。CLI 的 `selected`、`displayed` 和 `readiness` 可查询相同的区分。快照只属于本页，切页按各自的详情状态显示，重启按已保存的选中目标读取，等待中的旧文件与阅读位置不写给新目标。本功能默认启用，无额外设置。

同页替换结果时，文件表格和正文外层由页面持有，选中项、展开目录和阅读位置在新结果首次布局前安装。等待中的行内讨论和标记沿用已显示文档。指针手势、旧菜单和临时挂载身份只在运行时存在，换页或重启由已保存的阅读状态重建。相关命令和查询字段继续沿用 `history.select`、`file.select`、`tree.expand`、`selectedTarget`、`displayedTarget`、`readingPending` 和 `reading`。

Diff 折叠控件的预布局属于当前文件的原生视口，随文件、展开范围和已应用的阅读位置重建。离屏绘制范围只影响当次测量，没有独立设置。展开继续用 `diff.expand`，通过 `ui.state.repositories[].pages[].diff` 的 `visibleHunks`、`regions` 和 `revealed` 核对。临时几何不写入工作区。切页或重启时从恢复的阅读快照构建首帧，恢复过程直接安装范围。

文件栏阅读位置与展开目录属于当前标签和比较目标。「变更」与「文件树」由 `detail.mode` 切换，各自保存顶部路径和目录展开。当前模式继续沿用工作区阅读字段，另一模式随同一比较的标签状态保存，旧工作区缺省时从默认位置开始。切换文件继续走 `file.select`；普通点击可见行保留视口，外部定位只滚到可见范围。当前模式与待切换模式从 `detailMode` 和 `pendingDetailMode` 查询，当前视口与目录从 `reading` 和 `expandedDirectories` 查询。失败或取消保留已应用状态，恢复直接安装位置与展开。

对比的两个端点属于当前标签。显示选项、列表内的查找和临时查看由 `internal/feature/compare` 保存和恢复，恢复时重新读取列表，不重放命令。`comparison.pin` 固定为独立标签，`comparison.swap` 交换方向，`layout.panel` 的 `commit-info` 显示两份信息。普通历史用 `layout.panel` 的 `comparison-items` 切换「仅显示比较项」，默认关闭，只替换历史表格的行，退出时保留原查询和阅读位置。固定比较默认在同一个历史表格显示两端，用 `comparison-history` 切换到差距、`comparison-common` 淡显共同提交、`comparison-file-history` 按当前文件的端点路径筛选。这三项默认关闭。显示模式随工作区恢复，切文件重新读取相关差距，切页可复用本页已完成结果。单击比较列表行或图节点，在原标签用 `comparison.inspect` 的 `target` 查看该提交，省略参数可返回原比较。只有当前比较列表中的提交可作为目标。查看状态属于当前标签，切页后可继续查看，重启默认恢复保存的原比较，临时查看的提交不写入设置或工作区。查看期间执行 `history.latest` 时，访问记录保留进入查看前的 `comparison-items` 选择。重启后执行 `navigation.back` 仍能看到原来的两项。固定比较的紧凑布局取离开时的值。查看时，原比较的文件过滤继续使用比较时的端点路径。`ui.state.repositories[].pages[].comparisonOptions` 报告 `endpoints`、`onlyItems`、临时查看的 `inspectedCommit` 和 `history` 的范围、状态、数量与限制，`diff.sources` 报告已安装补丁的两侧版本及路径。空路径表示该侧没有文件。

提交表格搜索共用 `history.find`。普通历史定位在当前过滤结果范围内生效。仅显示比较项、固定比较和提交差距复用同一搜索栏和行投影，默认过滤，允许切换为定位。通过 `history.find` 的 `mode: "filter"` 或 `"locate"` 选模式，`query` 编辑文本，`direction` 移动到上一或下一个命中。比较列表按当前显示的端点或差距匹配提交内容、人员或 ID，过滤保留原比较范围。比较搜索与普通历史搜索分别属于当前标签，字段为 `inputDrafts.ComparisonFind` 和 `inputDrafts.Find`。跨页和重启恢复模式、文本及逻辑命中，按键和一次性滚动不重放。旧工作区默认比较过滤词为空。

`file.history` 与 `file.blame` 的 `revision` 和 `path` 指定实际版本与路径。普通 Diff 的默认入口使用当前提交，新旧侧入口分别使用对应版本和重命名前后的路径。删除文件的默认历史包含删除提交，默认 Blame 使用旧侧仍存在的文件。文件历史标签通过 `fileHistoryStart` 查询固定起点，切换下方提交、分页、搜索和重启均沿用该起点。Blame 标签通过 `blameRevision` 查询文件版本，表格中的归因提交另由 `blameNavigation.commit` 提供。两类标签无新增应用设置。

交换按钮的挂载随本页的有序提交对。切换文件期间保留外观，命令可用性及辅助功能状态随当前读取更新。引用 `comparison.swap` 的命令目录仍报告可用性，`comparisonOptions.endpoints` 提供已显示目标。按钮手势随本次交互结束，切页或重启后从当前目标重新投影，默认沿既有命令准入，无新增设置或恢复动作。

Diff 两种标记位置的 `+` 和 `−` 共用应用主题中的 `editor.Added` 与 `editor.Deleted`。默认使用当前代码主题的增删色。主题编辑器「代码与 Diff」分组支持实时预览，`theme.edit` 修改草稿，`theme.save` 保存并应用，`theme.cancel` 放弃修改。切换仓库、页面或文件沿用当前主题，重启恢复已保存的配色。`ui.state.inputDrafts.themeEditor` 提供当前编辑草稿，`ui.state.themePreview` 提供预览状态。

Diff 行级现场标记的细线覆盖正文与行号槽，颜色随窗口主题的焦点色。双栏只在标记所属侧绘制。`ui mark set` 提交标记，`ui mark get` 查询可见性。标记的运行代次、页面归属和恢复规则沿用原合同，颜色随已保存的窗口主题恢复。

「设置 → 阅读与 Diff → Diff 增删标记位置」属于应用偏好，默认「固定栏」（`fixed`），可选「原生行首」（`native`）。保存后当前和其他标签、仓库的 Diff 使用同一位置，保留当前文档和阅读状态。打开设置用 `settings.open`，修改用 `settings.edit` 的 `{"fields":[{"name":"diffMarkerPosition","value":"native"}]}`，保存用 `settings.apply`。取消丢弃改动。`ui.state.layout.diffMarkerPosition` 返回生效值，设置打开时 `ui.state.inputDrafts.settings.DiffMarkerPosition` 返回草稿。重启直接恢复设置和未提交的草稿。旧版设置文件缺少该字段时使用固定栏，旧设置草稿缺少该字段时继承已保存的偏好。

## 工作区标签、详情和列表悬停

工作区文件目录、选中项及滚动锚点属于当前标签的文件阅读状态。默认目录折起。返回同一标签或重启时直接安装该页保存的展开与阅读位置，首次和后续后台工作区检查沿用当前目录状态。暂存范围切换沿用 `comparison.configure`，目录用 `tree.expand`，文件用 `file.select`，由 `ui.state.repositories[].pages[]` 的 `comparison`、`expandedDirectories` 和 `reading` 查询。

标题栏详情开关沿用 `layout.panel`，传入当前页、`panel: "details"` 和布尔值 `visible`。`ui.state.repositories[].pages[]` 的 `detailsAvailable` 表示当前是否有可切换的区域，`detailsVisible` 保存该页的显示选择，默认显示。切换文件沿用当前页选择，跨页切换或重启直接安装对应页面状态。Todo 开始或恢复草稿时打开阅读区，编辑期间关闭操作不可用。工作区和储藏的列表单独显示时保留原分栏中的文件栏设置。

`page.close` 可传目标 `page` 和可选 `mode`。默认关闭目标标签，`others`、`left` 与 `right` 相对右键标签批量关闭，所有范围保留主历史。在后台标签上执行且当前页被关时，选中仍打开的右键目标。关闭后的顺序和选中页由 `ui.state.repositories[].pages` 与 `activePage` 查询，重启按保存的工作区恢复。`history.undo` 逐个重新打开有撤销快照的已关闭标签。标签菜单本身不持久化。

「设置 → 列表悬停」属于应用设置，所有类型默认启用。切文件、页面、仓库或重启时使用已保存的开关，旧版缺少字段时全部启用。使用 `settings.edit` 切换到 `list-hover` 分类，字段值为字符串 `"true"` 或 `"false"`，通过 `settings.apply` 保存。以下字段分别控制提交历史、文件列表、仓库侧栏、搜索结果、Blame、Todo、快速跳转、版本文件、仓库管理、操作历史、诊断日志、搜索记录与收藏、最近浏览、命令库、草稿和设置搜索结果。

分类顶部集中说明悬停高亮。每个复选框使用列表名称，设置搜索可以同时用这条说明和列表名称定位开关。

`historyRowHover`、`filesRowHover`、`sidebarRowHover`、`searchRowHover`、`blameRowHover`、`todoRowHover`、`navigatorRowHover`、`versionFilesRowHover`、`repositoriesRowHover`、`operationsRowHover`、`diagnosticsRowHover`、`searchRecordsRowHover`、`recentRowHover`、`commandLibraryRowHover`、`draftsRowHover`、`settingsResultsRowHover`。

`ui.state.layout.listHoverDisabled` 列出关闭悬停的类型，依次对应 `history`、`files`、`sidebar`、`search`、`blame`、`todo`、`navigator`、`version-files`、`repositories`、`operations`、`diagnostics`、`search-records`、`recent`、`command-library`、`drafts`、`settings-results`。设置草稿可从 `ui.state.inputDrafts.settings.ListHoverDisabled` 查询。没有关闭的类型时省略对应字段。点击和键盘的选择状态沿用各列表原有合同。

侧栏固定操作列属于当前侧栏的呈现。悬停和快捷按钮焦点由控件持有，重启或换页后按新现场派生，默认只显示已有标记。工作区对勾来自已打开的工作区，`ui.state.repositories[].worktree` 返回其路径，快捷按钮沿用 `history.locate` 定位工作区 HEAD。引用的对勾和隐藏标记来自当前页的历史范围，经 `history.scope` 更新，可查询 `includedRefs`、`hiddenRefs` 和 `referenceScope`。收藏星标来自仓库收藏，经 `favorite.set` 更新，可查询 `ui.state.repositories[].favorites`。切换文件继续使用当前页，换页和重启沿用原有工作区、页面范围和收藏恢复。固定列和悬停状态没有设置项，恢复时直接呈现现有数据。

侧栏条目选中框由页面保存的行键派生，默认无选中框。切换文件继续使用当前页的行键，换页和重启从对应页面恢复。侧栏导航使用 `sidebar.navigate`，已保存的行键可查询 `ui.state.repositories[].sidebarRequestedCursorKey`，`sidebarCursorKey` 返回键盘导航的有效起点。快捷操作与焦点变化保留已保存的行键。若当前视图过滤掉该行，键盘导航仍可从首行开始，选中框在原行重新可见时恢复显示。

侧栏过滤、模式、排序、各组折叠和请求光标继续归当前页面。切文件保持原页取值，切页或重启直接恢复该页原值，不重放操作。未设置的远程组默认折起，过滤时沿用独立的折叠集合。“选定引用”根据页面是否跟随引用和 `history.scope` 的有效范围生成行，范围来源变化时旧的行令牌失效。只看所选引用时，引用可见集合按当前已生效的查询重读，切页或来源变化后丢弃过期结果。排序副本、匹配数和有效光标均为运行时派生值，不增加设置。继续用 `sidebar.configure`、`sidebar.navigate`、`tree.expand` 和 `favorite.set`，从 `ui.state.repositories[].pages[].sidebar` 查询 `preferences`、`collapsed`、`filteredCollapsed`、`requestedCursor`、`cursor` 与 `token`。

命令库的来源、类别、搜索、所选命令与草稿仍沿用原工作区状态和默认值，切仓库、页面或文件不丢失未保存草稿。恢复时只安装已有状态，不执行定义。内置命令摘要和按 ID 合并的临时目录仅在本次查询有效，不新增设置。沿用 `commands.library.open`、`commands.library.filter`、`commands.library.select`、`ui.commands` 以及 `ui.state` 的 `commandLibrary`、`commandDefinitions` 与 `commands`。

表单的命令目标选项、定义校验时的参数表和本地化目录都由当前定义派生。切换页面和文件不改变草稿，重启仅恢复原来保存的面板和草稿内容。没有新的选项或默认值，也不保存校验结果。显式校验仍用 `commands.definition.validate`，表单沿用 `commands.form`，目录和草稿状态查 `ui.commands` 与 `ui.state.commandDefinitions`。

命令面板的备选项、命令库中的匹配标题和快速跳转的命令行均由本次观测派生，无独立偏好或默认值。切仓库、页面、文件或语言后重新判断可用性，恢复只安装原面板的选择与筛选值，不重放命令。沿用 `commands.open`、`commands.library.select`、`navigation.select`，状态仍查 `ui.state.commandForm`、`commandLibrary.matching` 和 `commands`。

面板中正在按下的“执行”属于当前运行和面板会话。切换仓库、页面、文件或在后台更换目标会使原手势失效，重启不恢复手势或重放请求。没有新增配置。沿用 `commands.open`、`commands.form` 和目标命令自身，公开的 `ui.state.token`、`commandForm`、`repositories[].pages[].appliedQuery`、`selectedCommits`、`copyTargets` 和 `workingComments` 保持原语义。

命令窗口的会话号只在当前运行内有效。通过 `commands.open` 显式预填、从原草稿恢复显示或在面板内使用 `commands.form`，均不能覆盖窗口的会话号。关闭后重开会换会话，关闭前的手势不得影响新窗口。切页和切文件不创建新会话。重启仍按原约定恢复可见性与草稿，重新建立会话，不恢复按下的按钮。无新增配置。可查看 `ui.state.panels.commands`、`commandForm` 和打开、关闭命令的 `auxiliary.session` 回执。

## 应用主题

主题属于应用偏好，默认使用内置「深色」（空 ID）。切换仓库、页面或文件沿用当前主题，重启从设置恢复。右上角「⋯ → 主题」和「设置 → 通用与外观」共用 `ui.state.themes` 的选项和顺序。标题栏勾选 `ui.state.layout.theme` 对应的生效主题，选择时通过 `theme.select` 立即保存。设置通过 `settings.edit` 和 `settings.apply` 编辑和保存。快捷切换保留已编辑的主题和其他设置草稿，设置中未编辑的主题字段同步更新。

## 阅读标签与标题

`file.history`、`file.blame`、`comparison.pin`、`stash.open`、`submodule.open`、`artifact.open` 默认复用当前仓库同工作树、同类型、同目标的阅读页。`search.open` 复用已核实的源码并选中请求行。复用沿用目标页面的阅读选项和草稿。新查询及显式新建 Todo 页面继续独立。激活和关闭分别使用 `page.activate`、`page.close`。

查询 `ui.state.repositories[].pages[]` 的 `id`、`active`、`kind`、`worktree`、`comparison`、`file` 和 `reading`。原始 `title` 保留存储值，标签显示名按语言及同组路径即时生成。工具栏尺寸、消歧后缀和复用规则无设置项。文件和页面切换及重启按工作区快照恢复各页，重新计算显示名和布局，不重放打开操作。

## 评论界面语言

评论面板、行内讨论、工作区历史和 Todo 中的讨论界面使用应用语言设置。旧设置无语言值时按原默认值显示中文，使用 `settings.edit` 修改 `language` 后由 `settings.apply` 保存。切换仓库、页面或文件及重启均从当前应用语言生成文案。`ui.state.layout.language` 返回生效语言。

语言切换保留原讨论、作者、草稿、来源锚点和阅读位置。评论操作沿用 `collaboration.view`、`thread.create`、`comment.reply`、`comment.edit`、`comment.retract`、`comment.restore`、`thread.resolve`、`thread.reopen`、`thread.delete` 和 `comment.locate`。讨论开关和阅读位置仍从 `ui.state.repositories[].pages[].collaboration` 查询，工作区历史仍使用 `workingComments`。恢复按保存的页面状态重新投影。

前台执行 `workspace.open` 默认复用同工作树的工作区页。执行 `comment.locate` 默认复用已显示对应提交、比较或行内 Diff 的页面并定位讨论。未命中时沿用建页流程。标签、文件、讨论展开和选区属于页面，切页和重启按工作区快照恢复，不重放定位，无新增偏好。查询 `ui.state.repositories[].pages[]` 的 `id`、`active`、`worktree`、`scope`、`file`、`comparison`、`collaboration` 和 `reading`。

行内讨论的高度、留白、缩进和回复线由已挂载的讨论内容及可用宽度计算，无设置项或持久字段。折叠仍通过 `collaboration.view` 的 `expand` 和 `collapse` 操作，沿用页面 `collaboration` 的展开、折叠和阅读位置。切换文件、页面或重启时安装已保存的讨论状态，再测量布局。

## 各阅读器自动换行

在「设置 → 阅读与 Diff」用 `settings.edit` 编辑下表所列字段，`settings.apply` 保存。字段值是字符串 `"true"` 或 `"false"`。取消丢弃草稿，打开中的设置草稿随工作区保存。全新安装六项默认关闭。`ui.state.layout` 以同名布尔字段返回六项生效的应用设置。

| 设置字段 | 生效范围和恢复 |
| --- | --- |
| `diffWrap`、`sourceWrap` | 新页默认值。当前标签可在「本页查看选项」独立修改两项，命令为 `editor.configure`，使用 `scope: "page"`、目标页、`wrapEditor: "diff"` 或 `"source"` 和布尔值 `wrap`。单栏、双栏共用 Diff 选项。切文件或切视图沿用该页选择，派生页复制来源页选项，重启直接恢复。每页的 `effectiveOptions.Wrap`、`effectiveOptions.SourceWrap` 分别返回 Diff 与源码的实际值。 |
| `blameWrap`、`searchContextWrap` | 应用设置，保存后对已打开和以后打开的页面生效。Blame 仅折排代码列，搜索仅折排上下文。选择、定位和高亮继续使用 Git 的逻辑行号与原始文本。 |
| `markdownCodeWrap`、`commandOutputWrap` | 应用设置，跨文件、标签及重启沿用。前者控制预览里的代码块和 Mermaid 源码；后者控制命令面板的只读结果。Markdown 普通段落、可编辑的命令定义和诊断日志沿用原有规则。 |

327 的共享 `Wrap` 在设置、页面和未提交的设置草稿中同时作为 Diff 与源码的初始值。两值相同时继续兼容旧页面的存储格式和撤销回执。旧命令 `editor.configure` 只传 `wrap` 或 `settings.edit` 使用旧字段 `wrap` 时仍同时修改两项。一个设置请求同时指定旧字段和新的 Diff 或源码字段会整笔拒绝。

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

## 详情最大化与阅读界面

- 最大化由当前标签持有。默认关闭，复用工作区 DetailFocus 和 `layout.detail` 的 `expanded` 参数。详情按钮和最大化时的标题栏还原按钮使用原页目标，`ui.state.repositories[].pages[].detailFocused` 返回该值。切文件、切换 Diff 或源码保留。切到别的标签只显示该标签自己的状态，重启直接安装已保存值。旧版放大状态同样适用。详情被关闭时退出最大化。明确发出 `ui.focus` 到历史、历史搜索、侧栏或侧栏过滤时，原焦点命令同时退出最大化。
- 侧栏偏好仍属于应用，默认显示，`layout.panel` 的 `sidebar` 保存偏好。最大化只临时遮住侧栏，`ui.state.layout.sidebarVisible` 返回有效可见性，`sidebarPreferredVisible` 返回偏好。还原读取当下偏好，不强制显示，不覆盖分隔尺寸。显式聚焦被偏好隐藏的侧栏仍会按原命令保存显示偏好。文件列表开关仍用 `layout.panel` 的 `files`，`filesVisible`、`effectiveOptions`、`diffSplitPercent` 和 `diff.sources` 继续描述当前页。调整窗口和最大化不发布 `editor.configure`，不改增删标记设置。
- 页签可见布局、引用明度、表格选中色、文件名省略、工具栏分隔与空态高度均由当前投影派生，不保存独立状态。切页与回顶仍用 `page.activate`、`page.top`，侧栏和文件选择沿用 `sidebar.navigate`、`file.select`，工作区范围沿用 `comparison.configure` 与页面 `scope`。文件名提示随已显示文档更新。重启只恢复原页面选择、范围和阅读位置。
- 历史筛选以当前页的 `appliedQuery` 和 `inputDrafts` 为准。新组合条件逐项显示，旧单文本查询仍按原草稿匹配规则呈现。保留 `history.search`、`search.input`、`history.condition.remove` 和 `clipboard.copy`。正文命中摘录只体现已加载信息。快速跳转以 `navigation.select` 的当前选择呈现说明，可查询 `ui.state.navigator.selected`。两种展示均不改变查询和选择的原有恢复方式，不新增偏好。
- 设置继续由 `settings.open`、`settings.edit`、`settings.apply` 和 `panel.close` 管理。预览仅使用应用设置草稿的代码字体和字号，读取 `ui.state.inputDrafts.settings`。分组和预览无额外保存项，切分类保留原草稿，重启沿用工作区的设置恢复。嵌入设置的关闭按钮沿用管理窗口原关闭流程。
- 空评论标题的 `composer.start` 意图经原挂载提交 `collaboration.view` 的 `edit` 操作，沿用页面 `collaboration` 状态。是否紧凑由当前讨论目标、错误、历史、话题、编辑器与恢复状态派生，切换文件或重启均按原锚点及草稿重算，不重放新建或发布。

## 阅读细节、空结果与面板定位

本轮没有新增设置项或持久化字段。默认由当前内容、焦点、窗口宽度及本地日期派生显示。切换文件、页面、仓库或重启时按下表的所有者重新投影。恢复只安装数据，不触发查询、复制、连接、保存、授权或再次执行命令。以下查询相对于 `ui.state`，页面字段位于 `repositories[].pages[]`。

| 界面 | 状态归属、默认和恢复 | 稳定命令与查询 |
| --- | --- | --- |
| 代码搜索、Blame | 默认宽度只在没有手调列宽时生效，显式列布局按标签类型恢复。预览、分段线与短文本跟随页面文档和阅读位置，换文件后重算 | `search.select`、`search.columns`、`blame.select`、`blame.columns`。页面 `searchColumns`、`blameColumns`、`resultNavigation`、`blameNavigation` |
| 比较与文件历史 | 方向和历史选项属于页面，切文件保留，重启由页面状态恢复。合并完全相同的作者和提交者只影响比较信息的绘制 | `comparison.swap`、`file.history.configure`、`layout.panel`。页面 `comparison`、`onlyFile`、`followRenames`、`comparisonOptions` |
| 搜索记录与版本文件 | 记录属于仓库，数量按当前记录计算。版本文件面板默认关闭，回车提示仅依赖本次焦点，重启不自动加载 | `search.record.manage`、`navigation.files.load`、`navigation.files.activate`。仓库 `searchRecords` 和工作区 `versionFiles` |
| Todo 和评论 | 选择、搜索及状态条件属于 Todo 页。无结果时保留原选择和草稿。没有类型及分支条件时可一次清除查询和状态，回到默认未完成列表。时间和筛选外标记不保存，复制无恢复动作 | `collaboration.view` 的 `filter`、`clipboard.copy` 的 `comment-number`。页面 `collaboration` 与仓库讨论投影 |
| 命令库及表单 | 目标、筛选、阅读位置属于应用面板。仅显式指定目标的打开及选择产生一次显露请求，默认无请求。换页或文件不改变目标，重启安装原列表位置，恢复不滚动到目标 | `commands.library.open`、`commands.library.select`、`commands.library.filter`、`commands.form`。查看 `commandLibrary.selected`、`matching`、`listY`、`detailsY` 和 `commandForm` |
| 欢迎、仓库和 SSH | 按应用目录与面板草稿投影，默认新增仓库。切换或恢复按已有来源与草稿身份显示提示，不改变连接范围 | `repo.open`、`catalog.activate`、`catalog.add`、`catalog.edit`、`repo.source.configure`、`repo.ssh.probe`、`repo.ssh.open`。查看 `catalog`、`draftForms`、`sshProbe` |
| 草稿、授权、操作和诊断 | 草稿按原仓库与来源恢复，客户端权限来自实际授权。操作列表和诊断属于应用，显示优先级、说明和警告随筛选及快照重算 | `collaboration.management`、`collaboration.draft.discard`、`collaboration.client`、`operations.select`、`diagnostics.filter`。查看 `managementSection`、`managementClient`、`collaboration`、`operations`、`diagnostics` |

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

## 变更与工作区辨识

本轮不增加设置或稳定命令。以下字段属于 ui.state.repositories[].pages[]。重启、切页、切文件沿用页面及文件既有恢复合同，直接安装已保存的目标，不重放选择、导航、复制或清除操作。

| 对象 | 命令与状态 | 默认和恢复 |
| --- | --- | --- |
| 文件名、统计与变更说明 | files.layout、file.select、files.filter、clipboard.copy，对应 filesView.layout、filesView.filter、file、contentMessage | 后缀与提示由当前清单和所读文件派生，默认过滤为空，清除过滤显式提交空查询。 |
| 选择、引用及比较 | history.select、comparison.swap、comparison.configure、history.locate，对应 selectionState.count、selectedCommits、comparison、comparisonOptions.parent | 数量、折叠引用和当前基准随已有选择和父序号重建。菜单切换基准，链接定位历史，两者各自生效。 |
| 身份和父提交 | layout.panel、identity.search、clipboard.copy，对应 commit、comparisonOptions 和命令回执 | 只读提示不保存，复制父提交沿用 kind=hash 和完整目标。无关或失效目标沿原准入拒绝。 |
| 工作区范围和重名页签 | workspace.open、page.activate、comparison.configure，对应 id、title、scope、workingCounts | 新页默认未暂存，范围随页面恢复。修饰标题不覆盖原始标题。workingCounts 是只读快照，键为 staged、unstaged、untracked、conflicts、all。默认未知，不持久化，重新读取清单后可用，缺失键不代表零。查看全部仅由用户主动选择。 |
| 冲突文件 | file.side，对应 availableFileSides、reading.side、reading.sourceRevision | 文件默认工作区版本，切换沿用已有阅读恢复规则。缺失的版本显示原缺失提示，选择不解决冲突。 |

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
