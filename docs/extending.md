# 扩展功能的步骤

新增或改动某类功能时按需查阅。通用规则和检查命令见[开发与测试](development.md)。

## 改变源码或 Diff 的阅读位置

- 用户发起的定位由功能包确定文件、侧别和选区。`body.Documents` 管理可恢复的位置和未交付的目标，`body.Viewport` 核对挂载与布局代次。切页、前进后退、刷新、退出都沿用同一个捕获和恢复过程。组件只回报已显示的范围，不把光标自动解释为滚动请求。
- 独立运行 `./scripts/go.sh test ./internal/feature/body`，再跑 `./scripts/go.sh test ./internal/app -run 'Test(RevisitSource|SourceVisitBeforeFirstLayout|ReadingCheckpointTracksFirstLayout|NewReadingSupersedesPendingVisit|DiffVisitAwaitingLayout|MutableReadingThroughWorkspaceRestore)'`。新场景要同时覆盖尚未布局、已布局后手动滚开、离开期间内容被改和旧回报晚到。核对可见行与选区，光标正确不能证明目标已显示。

## 增加表单或排序选项

1. 普通命令从参数声明取得表单。若需要专门的窗口规则，按功能找到 `command_form_reading.go`、`command_form_workspace.go` 或 `command_form_tools.go`，在同一条 `add` 里给出完整规则。只有完全相同的规则才用 `add.share`。多个默认值来源需要明确顺序时使用 `fillInOrder`。公共字段是后备值，同名不代表含义相同。新建表单统一核对规范化后的枚举值，显式编辑和旧草稿不能套用这条过滤规则。不要另按命令名给控件、候选或提交路径分派。
2. 文件排序的取值和展示顺序在 `filelist.SortChoices`。新的比较字段由 `files.fileOrder` 实现。用独立预期补全 `TestDeclaredFileOrders` 的行序，核对声明、菜单勾选、表单、状态、回执和重启恢复。仓库目录排序用 `browse` 的目录选项和 `TestOrder`。
3. 先运行 `./scripts/go.sh test ./internal/filelist ./internal/feature/files ./internal/feature/browse ./internal/feature/palette` 和 `./scripts/go.sh test ./internal/app -run 'Test(DeclaredFileOrders|DeclaredFormsUseDetachedDefaultsAndSuggestions|CommandFormsRejectSplitRegistration)$'`。涉及其他功能时还要跑对应的包内测试。公开参数或菜单真的改变时，再核对相关录制与合同。

菜单打开和选择可能处在不同帧。新增状态时，要区分影响操作对象或可用性的变化和单纯显示进度。用 `./scripts/go.sh test ./internal/feature/external` 及 `./scripts/go.sh test ./internal/app -run 'TestCommand(Menu|Execution)'` 同时检查手势能正常完成、目标变化后手势失效、查询仍显示进度。

历史顺序在 `internal/historyorder/order.go` 声明稳定值、文案和固定的 Git 参数。侧栏模式在 `feature/sidebar/preferences.go` 的 `modes` 声明命令值和原存档名称。新增显示模式还需要在所属功能实现行过滤。不要拿命令入参直接拼 Git 参数。验证菜单、空输入和前缀候选、完整值改选、旧存档和无效值，再跑 `./scripts/go.sh test ./internal/historyorder ./internal/feature/history ./internal/feature/navigator ./internal/feature/sidebar`、`./scripts/go.sh test ./internal/gitread -run '^TestHistoryOrderingAndPaging$'` 和 `./scripts/go.sh test ./internal/app -run '^Test(SidebarForm|RepositoryPreference)'`。

## 新增设置

1. 先确定生效时机、默认值和缺项语义。对于同类的默认关闭、可独立选择的连接选项，在 `workspacesnapshot.AppOptIns` 末尾增加带持久化键的字段，在 `preferences.ConnectionSwitches` 中声明稳定名、文案和成员。前者决定文件顺序，后者决定命令与窗口顺序。已安装偏好用布尔值，未提交的草稿用指针区分缺项和明确关闭。字段会随组参与读写、复制、编辑、定位和回访。业务消费者只读已安装值，新增权限需单独设计准入。
2. 其他设置按字段类型在 `feature/settings/fields.go` 声明。数字字段的键在工作区中有历史含义，范围和读写用同一条声明。枚举与菜单共享选项，专用控件在 `Engine.Window` 中安排布局。要改日志联动、换行互斥、Git 探测、即时生效或旧存档补值时，更新相应功能规则及测试。不要用普通开关替代这些逻辑。新增存档组要核对 `preferencefile.File`、`Values()`、`WithValues` 和工作区编解码。
3. 先跑 `./scripts/go.sh test ./internal/preferences ./internal/preferencefile ./internal/feature/settings ./internal/settingsui ./internal/settingsview ./internal/workspacecodec`，再跑 `./scripts/go.sh test ./internal/app -run '^Test(Settings|CLIUsage|EditorWrap|ListHover)'`。核对新旧文件、命令参数、控件、未提交重启、保存失败和应用后重启。菜单和录制变化要核对具体内容。增改对外字段还要维护命令合同、使用说明、翻译和逐项审查。

## 确定一个控件何时失效

1. 在 `ui_state_wire.go` 判断新字段的用途。只供显示的进度或统计放在外层。确实会改变请求目标的输入放入相关命令字段组。按功能裁剪时只保留影响目标的值，参考 `Freshness.ForCommand` 和 `Status.CommandAccess`。大型查询和选区继续用完整内容的摘要。
2. 如果命令操作的是一份会变化的结果，在功能的 `feature.Definition.Target` 中声明 `Subject`。例如同一个复制命令可以指向历史通知、当前输出或 CLI 报告。只有操作报告时才绑定报告的版本。新控件从 `Panel.Gesture` 取得按下与交付所需的同一标识，新种类必须有明确分支。异步任务继续通过原任务和回执发布。
3. 跑 `./scripts/go.sh test ./internal/app -run '^Test(CommandGestures|CommandReport|CommandSubjects|CommandPanelSession|CommandMenu|CommandExecution|CommandUI)'`。至少验证无关更新后只提交一次、换目标后零提交、原会话已关闭后零提交。即使最终状态看起来相同，也要验证中途离开过的手势。另确认外部旧版本请求仍被拒绝。

## 让参数、候选和操作指向同一对象

- 新的复制格式在 `internal/feature/clipboard/kinds.go` 选用已有来源，在对应内容生成函数处理格式。需要新的对象类型时，同时确定来源、必要参数、候选和执行时的复核方式。显示名称与实际参数不同时，字段的 `palette.Candidates` 同时提供标识和标签，避免显示时逐项重新查找。切换种类时，随声明调整不兼容的旧值，显式传入的字段优先。草稿恢复只安装保存的值。
- 在 `feature.Definition` 上决定 `Sequence` 及需要的 `GroupCondition`。对内置命令各试一次直接调用、普通步骤、嵌套引用和组撤销，核对手工校验、保存、快捷键、恢复与实际冻结。仅支持单步撤销的动作不要声明为可参与整组撤销。公开传输字段只声明用户能提供的值，宿主已核验的来源保留在本次调用。每种对象数组至少用一组合法行和一组末行错误的数据核对拒绝时零变更。
- 在每帧构建的控件和候选中，仅需地址或可用性时用 `commandTargetPolicy` 和 `commandSummaryFor`。不要为每个命中区复制完整参数表。添加需要依赖页面的表单调整规则时，验证切换命令和继续编辑分别使用初值和已有草稿，观察与恢复都不执行调整。
- 先区分环境要求 `Needs`、地址和版本主体。普通页内操作沿用 `NeedsPage`。只有环境要求时用 `NoPageAddress`，明确地址用 `NamedPage`，由宿主绑定的隐藏页用 `BoundPage`，条件地址用 `WhenPage`。只有允许直接调用省略地址的分支才采用 `CurrentIfOmitted`，要同时测试显式空值、关页、同 ID 重开和来源变化。
- 分支参数使用 `WithCondition`，同时校验草稿展示、提交、定义保存与实际执行。协作请求在 `feature/discussion/parameters.go` 声明可接受字段和权限，底层存储单独复核动态身份与版本。需要幂等的写入给请求键标记 `IntentKey`，禁止在绘制、编辑或恢复时生成可重放的操作。新增参数后核对自动生成的请求表。
- 对依赖版本的操作，在该命令的 `Target.Subject` 中按准入参数选择。窗口在按下时取得目标，服务在实际修改或取样时再次核验。已保存组合在安装目录时通过 `commandschema.BindInputs` 把步骤字段映射回输入，观察时读取现场输入值。依赖上一步结果的字段等那一步真实完成后再绑定。
- 对同一份数据分别走直接执行、表单选择和已保存组合。验证无关变化不丢操作，相关变化会拒绝旧操作，长任务等待后不重新选择对象。可先跑 `./scripts/go.sh test ./internal/commandschema ./internal/feature/{palette,sequence,clipboard} ./internal/automation` 和 `./scripts/go.sh test ./internal/app -run '^Test(ReportGestures|CollaborationNumbers|CommandMenu|CommandExecution|CommandPageDependencies|CommandReport|SequenceNavigation)'`。

## 增加跨功能命令

先写一条真实调用，选中的对象要与前台对象不同。再让两个对象具有相同的显示名称，确认依靠的是原始身份。沿下面的顺序确定改动位置。

| 需求 | 生产代码落点 | 要保留的对照 |
| --- | --- | --- |
| 用现有步骤组成操作 | 在命令库保存定义，引用明确步骤和字段 | 新建与复用、字段缺失、前台切换、未选对象的内容 |
| 新增已有来源的复制格式 | 在 `feature/clipboard/kinds.go` 的 `declareKinds` 中声明来源。提交格式用 `commitKind` 同时指定所需数据和取值方法。菜单入口留在各自的展示位置 | 未载入目标、只含摘要、指定目标和默认目标的复制字节。读取摘要中已有的字段时任务数应为零 |
| 增加消费已有结果的操作 | 在消费功能中定义参数、来源类型、准备和 `Outcomes`，将新 ID 放入 `feature.PublicOrder`。沿用已有宿主接口时无需增加宿主分支 | 错类型在编辑时指出，失效或跨仓来源在派发前拒绝。核对单步、组合、再次执行、撤销及重启 |
| 需要新展示或持久状态 | 页面或窗口功能声明状态与结果，分别实现视图、查询和存档适配 | 新窗口会话不能继承旧点击。冷恢复只安装值，不重放原操作 |

新增 ID 时优先追加到 `feature.PublicOrder` 末尾，保持已有 ID 的公开序位。菜单顺序在展示位置决定。若必须插入，逐项审查受影响的旧命令位置。补齐英文文案和受影响入口的人工审查，用 `./scripts/go.sh run ./scripts/command-contracts -write` 生成合同。录制差异还要检查目录计数、选项、禁用原因和被引用的实际 ID，不能只看差异行数。

打开辅助窗口时，用 `Definition.Windows` 指定成功后可收起哪些命令窗口。声明会同时用于授权和执行。若同一命令既能打开页面又能显示窗口，应分开验证页面、窗口已就绪、窗口需补读、读取失败四种路径。

`feature.Publishes` 声明本操作的直接结果。需要复用其他能力时按步骤组合已有计划。仅在真实需要时添加 `Reads` 或 `Transaction`。`Async` 说明调用条件是否需要窗口，两者分别检查。能替换文件、清空内容、启动进程或写配置的路径，应在外部动作前用同一计划的 `BeforeWrite` 或精确的 `RequireEffects` 检查承诺的所有阶段。正式提交继续核验实时对象。测试时删去最后一步的声明，断言未写盘、未提交、未启动外部动作。另用真实失败验证已经确认的前缀。

同一动作能触发另一个窗口时，把显示与退场放在 `Windows` 或 `ActivityVisit`。跨功能发布使用具名来源。`After` 要求已有主提交，`Companion` 只能用于主操作无变化也允许发生的交接。核验错来源、提前交接、重复完成、晚到和同一面板重开。生成清单可在[实际效果、任务与通知](command-contracts.md#实际效果任务与通知)逐条核对。

先跑所改功能的包测试，再选择相关的应用测试。跨功能合同或任务边界变化后按本文的完整回归和命令审查流程复查。

```sh
./scripts/go.sh test ./internal/feature ./internal/cmdkernel ./internal/feature/catalog ./internal/feature/panels
./scripts/go.sh test ./internal/app -run '^Test(EveryCommandUsesExactResults|ActivityArrival|ExternalStagesRequire|RegisteredQueriesRemain|StepBinding|SequenceTerminalEvent)'
```

## 让组合继续操作打开的页面

打开与复用优先沿用已有的页面到达回执。新增一种结果时在 `feature.PublishedPage` 说明主体、交接、交付与就绪。新页面复用已有结果时沿用当前规则。恢复身份和交付内容可能分两次发生。若复用另一个执行的在途读，观察它登记的原任务，不再启动相同读取。无需让各个调用方重新解释目标或读取事后的前台。验证同一份定义连续打开两次，核对步骤的页面输出、真正变化的页面和未选中页面。再加入后台更新、切页、关闭重开对照。

```sh
./scripts/go.sh test ./internal/feature ./internal/feature/sequence ./internal/feature/navigator
./scripts/go.sh test ./internal/app -run '^TestSequence(NewPage|Navigation|Publication|ExplicitNewPage)'
```

## 增加一种页面读取

1. 先写明谁发起、哪一页等待、什么会让结果失效、成功后是否有下一段读取。能在现有类型中增加一个目标时，沿用它的启动和交付过程。
2. 在功能包准备不可变的读取目标、判断结果是否匹配。窗口用 `newPageRead` 固定原页面和任务。新命令调用 `bindCommand`，从恢复或已完成任务继续时传原绑定。不要在回调里改用当前选中的仓库或新建用户命令。
3. 用 `start` 启动。调度拒绝时保持原任务，交付前复核 `current` 和功能目标。普通正文使用 `publish`。需要独立的回执、撤销或分步安装时，明确区分命令和快照两条入口。新增读取或交接点同时更新 `internal/commandaudit/page_read.go` 对应规则与反例，并按命令合同逐项审查。
4. 先跑功能包，再用 `./scripts/go.sh test ./internal/app -run 'Test(PageRead|RefusedPageRead|EveryPageRead|PageRestore|RestoredPageRead|HistoryStoppedRestore|DetailSnapshot|MergeStatsPublication|ResultSelectionContext)'` 检查调度与交接。补测同 ID 替换、取消后结果晚到、前进后退、冷启动和执行绑定变化。提交前仍跑完整命令检查，跨功能改动再跑全量和同一仓库的性能对照。
