# 开发与测试

开工前先读[架构](architecture.md)，了解包职责、命令路径和状态归属。界面改动另看[界面规范](ui-guidelines.md)和[固定验收清单](ui-acceptance.md)。以往改动的实现说明与测量在[开发记录](development-log.md)，需要追溯时再查。

## 构建与检查

从源码根目录使用 `./scripts/go.sh` 调用项目的 Go 工具链。入口 `main.go` 启动 GUI，`cmd/xggitctl` 提供终端客户端。`internal/gitread` 读取仓库，`internal/app` 协调页面、命令和异步结果，`internal/collaboration` 管理讨论数据。

```sh
./scripts/go.sh test -timeout=20m ./...
./scripts/go.sh vet ./...
python3 scripts/test-release-profile.py
```

日常调试时先运行改动所在的功能包，再按接入方式选取应用用例。功能规则可以脱离窗口单独测。下面以页面命令为例，先验证目标准备和拒绝条件，再跑页面与旧存档的恢复对照。

```sh
./scripts/go.sh test ./internal/feature/pages
./scripts/go.sh test ./internal/app -run '^TestRecorded(PageRestore|OldWorkspace)$'
```

一种实用的顺序是先用功能包测试固定规则和失败条件，再用少量宿主测试覆盖接线、迟到交付和恢复。例如改动历史窗口时可先跑 `./scripts/go.sh test ./internal/feature/history -run 'Test(ReceiveRows|WindowUpdate)'`，再跑 `./scripts/go.sh test ./internal/app -run 'Test(HistoryWindow|HistorySelection|HistoryRestore)'`。涉及真实 Git、跨包接线、并发或持久化时补相应的集成、竞态和旧存档检查。合入前做完整回归和命令门禁。

### 本地完整回归

普通开发先测改动的功能及其宿主入口。要覆盖整个应用包，使用 `python3 scripts/test-app.py`。要同时运行仓库内其余 Go 包，使用 `python3 scripts/test-app.py --all`。这两条命令只编译一份应用测试程序，使用系统构建缓存，默认启动三个隔离的应用测试进程，枚举并核对所有顶层名称。子测试跟随父测试。每个进程使用 `GOMAXPROCS=2`，其余包最多同时运行两个。机器繁忙时可加 `-j 2` 或 `-j 1`。计时不使用测试结果缓存。

脚本保留 `XGGIT_GO` 和系统构建缓存，将本次子进程的 `GOFLAGS` 设为 `-count=1`，避免继承筛选而少跑测试。它隔离应用状态，不继承其他 `XGGIT_` 验收、远程仓库或录制开关。需要真实 SSH、重录或专项构建标签时用原有的单独流程。多进程可能隐藏进程内状态相互影响，涉及全局缓存、账号、应用退出或测试隔离的修改还要在同一进程运行完整应用包。

| 验证目标 | 命令 |
| --- | --- |
| 对照串行和分片的全部用例、子用例和跳过原因 | `python3 scripts/test-app.py --compare` |
| 同一程序的覆盖对照，含直接用例与回放子进程 | `python3 scripts/test-app.py --compare --cover` |
| 保存一份新的全仓覆盖文件 | `python3 scripts/test-app.py --all --coverprofile /tmp/xggit-check.cover` |
| 验证分片工具对遗漏、重复及覆盖缺口的检测 | `python3 scripts/test-app-runner.py` |

`--cover` 沿用应用、功能、命令内核和执行层、Git、更新、操作记录、讨论存储与命令审查的范围。加 `--all` 会扩大插桩和包内测试范围，应分开比较。串行和分片的直接包测试只跑一次，分别与各自应用覆盖取并集。具体到源文件、起止行列和语句数，串行命中而分片未命中的块会报错。覆盖率运行不与普通测试混合计时。

准备提交时保留完整的回归检查。分析慢用例时用 `./scripts/go.sh test -count=1 -json` 重新运行，保留 Go 构建缓存。先按顶层用例找出耗时集中的部分，再检查外部进程、等待和样例准备。父子用例不要重复计时。并行子用例可以在父函数返回后执行，比较这类改动时看同一组用例的包耗时。

准备大量文件或长历史的只读 Git 测试时，可参考 `TestLargeMergeStatisticsParityAndValidatedReuse`，在独立临时仓库用 `git fast-import` 一次写入所需提交。需要已展开工作区时，再按同一棵树填充索引和文件。更换准备方式前后可用 `git rev-parse`、`git ls-files -s -z` 和 `git diff --numstat -z` 核对树、索引及含特殊字符的路径。测试 Git 写入过程本身时保留原始写入步骤。

精简测试时，先核对操作、初始状态、故障条件和断言。相同准备可以合并，写入仍使用独立仓库和状态目录。对照两版的测试名、跳过项和原有断言。生产代码没变时，用相同的 `-coverpkg` 范围和 `-covermode=set -coverprofile=文件名` 逐块比较命中位置，防止总百分比掩盖丢失的路径。

提交交互改动前还要运行两项命令边界检查。

```sh
./scripts/go.sh test ./internal/commandaudit
./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'
```

命令合同变更后运行 `./scripts/go.sh run ./scripts/command-contracts -write` 生成清单并审查差异。受检查的事件入口和执行路径还需逐项更新 `internal/commandaudit/reviews.json`。代码搬到新包时，先用 `review-carry` 核对，再审查其余函数：

```sh
./scripts/go.sh run ./scripts/review-carry -move names.json          # 列出需要重新审查的函数
./scripts/go.sh run ./scripts/review-carry -move names.json -write   # 更新只改了名字的条目
```

`names.json` 记录原来的包、新包，以及每个新名字对应的旧名字。只在原处改名时两个包写成同一个，类型没改名就不用列。工具取出搬移前的提交（默认 `HEAD`，用 `-base` 指定），对两边做类型检查后成对比较。语法、每个名字所指的声明、表达式的类型和常量值都相同的函数，才沿用原来的审查，其余列为需要审查，此时退出码不为 0。

- 「declaration」：内容变了的类型、变量、常量，或不受门禁检查的搬走的函数。搬走的声明变了，用到它的函数也不能沿用。留在原处的声明变了只会列出来，用到它的函数仍可能沿用，需要自己判断影响。
- 「method now called through interfaces」：搬走时改为导出、名字又恰好是 `String`、`Close` 这类标准库会按接口调用的方法，要确认没有因此多出调用。
- 「gone or no longer checked」：规则没有跟上而不再被检查的函数，需要先改规则。

搬走的字段改名后，JSON 里的键必须不变：原来不导出的字段导出时带 `json:"-"`，原来导出的字段改名时写明旧键。一个声明在新旧两处都存在时直接报错。

### 拆分后的维护

- 新增页面属性先区分完整重启、同页回访、跨查询新页和后台结果到达。页面偏好只进页面功能及其存档。确实随访问变化的值才进入功能的访问类型和 `visitPosition`。验证一次离开前和一次重启后修改，分别后退、前进并再次保存。以 `TestVisitsKeepPageChoicesAcrossRestart` 和 `TestFirstNavigationFreezesOriginBeforeSelection` 为参考。

- 在功能包中决定命令是否允许、状态如何变化、哪些字段进入存档和如何产生摘要。跨多个功能时由窗口绑定实际的仓库、页面、任务和组件。复查新增回调和长函数时，逐项核对还留在窗口里的分支、循环和字段修改。更新归属表不能替代这一步。
- 移动代码时同时核对原用例名称、命中分支和断言。移到独立包的用例要计入原总数。先补对应的错误、取消、空值和旧目标反例，再移除已不需要的宿主入口。开发时优先复用已有夹具，纯规则直接使用值构造，减少重复建库与等待。
- 用相同的 Go 工具链、系统缓存和输入交替测量两个版本。`BenchmarkOpenLargeRepository` 测首次打开，`BenchmarkLargeRepository` 测刷新和滚动。记录轮次、每次操作时间、字节和分配次数，避免把测试轮询、构建和真实帧耗时混在一起。原生可见行要在 QA 窗口就绪后核实。

### 功能包和宿主

在 `internal/feature/<名称>` 编写功能，用唯一的 `Feature()` 接到 `internal/app/features.go` 的 `registeredFeatures`。声明和准备函数可以分文件，准备函数必须是同一个包内有实现的具名函数。用 `feature.NewQuery` 登记查询，其他命令按需要选用 `NewCommand`、`NewCopy`、`NewExport` 或 `NewLocate`。新增声明同时核对 `internal/feature/order.go` 中的 `PublicOrder`、参数、可用策略和状态合同。查询只读，不登记撤销。

- 功能不能导入 `app` 或其他功能。把共用的计算移到中立包，需要协调多个功能的动作留给窗口。
- 在 [files.txt](../internal/structure/files.txt) 登记每个宿主生产文件，文件头说明原生挂载、跨功能协调或登记的具体职责。归属使用功能包名或共享的 `app`、`kernel`、`page`、`text`。功能留在窗口的代码以及所有登记文件都逐函数审查。
- 在 [fields.txt](../internal/structure/fields.txt) 为共享字段登记唯一的归属、类别与存档位置。只有状态能写存档。没有存档位置时填 `-`。外部代码不得赋值、取可写地址或调用修改方法。
- 运行 `./scripts/go.sh test ./internal/structure` 检查依赖与归属。新增功能时把包名加入 `owners`，同时在包内写直接测试。登记表、字段归属或命令合同改变时，先用反例证明检查能发现违规。

#### 改变源码或 Diff 的阅读位置

- 用户发起的定位由功能包确定文件、侧别和选区。`body.Documents` 管理可恢复的位置和未交付的目标，`body.Viewport` 核对挂载与布局代次。切页、前进后退、刷新、退出都沿用同一个捕获和恢复过程。组件只回报已显示的范围，不把光标自动解释为滚动请求。
- 独立运行 `./scripts/go.sh test ./internal/feature/body`，再跑 `./scripts/go.sh test ./internal/app -run 'Test(RevisitSource|SourceVisitBeforeFirstLayout|ReadingCheckpointTracksFirstLayout|NewReadingSupersedesPendingVisit|DiffVisitAwaitingLayout|MutableReadingThroughWorkspaceRestore)'`。新场景要同时覆盖尚未布局、已布局后手动滚开、离开期间内容被改和旧回报晚到。核对可见行与选区，光标正确不能证明目标已显示。

#### 增加表单或排序选项

1. 普通命令从参数声明取得表单。若需要专门的窗口规则，按功能找到 `command_form_reading.go`、`command_form_workspace.go` 或 `command_form_tools.go`，在同一条 `add` 里给出完整规则。只有完全相同的规则才用 `add.share`。多个默认值来源需要明确顺序时使用 `fillInOrder`。公共字段是后备值，同名不代表含义相同。新建表单统一核对规范化后的枚举值，显式编辑和旧草稿不能套用这条过滤规则。不要另按命令名给控件、候选或提交路径分派。
2. 文件排序的取值和展示顺序在 `filelist.SortChoices`。新的比较字段由 `files.fileOrder` 实现。用独立预期补全 `TestDeclaredFileOrders` 的行序，核对声明、菜单勾选、表单、状态、回执和重启恢复。仓库目录排序用 `browse` 的目录选项和 `TestOrder`。
3. 先运行 `./scripts/go.sh test ./internal/filelist ./internal/feature/files ./internal/feature/browse ./internal/feature/palette` 和 `./scripts/go.sh test ./internal/app -run 'Test(DeclaredFileOrders|DeclaredFormsUseDetachedDefaultsAndSuggestions|CommandFormsRejectSplitRegistration)$'`。涉及其他功能时还要跑对应的包内测试。公开参数或菜单真的改变时，再核对相关录制与合同。

菜单打开和选择可能处在不同帧。新增状态时，要区分影响操作对象或可用性的变化和单纯显示进度。用 `./scripts/go.sh test ./internal/feature/external` 及 `./scripts/go.sh test ./internal/app -run 'TestCommand(Menu|Execution)'` 同时检查手势能正常完成、目标变化后手势失效、查询仍显示进度。

历史顺序在 `internal/historyorder/order.go` 声明稳定值、文案和固定的 Git 参数。侧栏模式在 `feature/sidebar/preferences.go` 的 `modes` 声明命令值和原存档名称。新增显示模式还需要在所属功能实现行过滤。不要拿命令入参直接拼 Git 参数。验证菜单、空输入和前缀候选、完整值改选、旧存档和无效值，再跑 `./scripts/go.sh test ./internal/historyorder ./internal/feature/history ./internal/feature/navigator ./internal/feature/sidebar`、`./scripts/go.sh test ./internal/gitread -run '^TestHistoryOrderingAndPaging$'` 和 `./scripts/go.sh test ./internal/app -run '^Test(SidebarForm|RepositoryPreference)'`。

#### 新增设置

1. 先确定生效时机、默认值和缺项语义。对于同类的默认关闭、可独立选择的连接选项，在 `workspacesnapshot.AppOptIns` 末尾增加带持久化键的字段，在 `preferences.ConnectionSwitches` 中声明稳定名、文案和成员。前者决定文件顺序，后者决定命令与窗口顺序。已安装偏好用布尔值，未提交的草稿用指针区分缺项和明确关闭。字段会随组参与读写、复制、编辑、定位和回访。业务消费者只读已安装值，新增权限需单独设计准入。
2. 其他设置按字段类型在 `feature/settings/fields.go` 声明。数字字段的键在工作区中有历史含义，范围和读写用同一条声明。枚举与菜单共享选项，专用控件在 `Engine.Window` 中安排布局。要改日志联动、换行互斥、Git 探测、即时生效或旧存档补值时，更新相应功能规则及测试。不要用普通开关替代这些逻辑。新增存档组要核对 `preferencefile.File`、`Values()`、`WithValues` 和工作区编解码。
3. 先跑 `./scripts/go.sh test ./internal/preferences ./internal/preferencefile ./internal/feature/settings ./internal/settingsui ./internal/settingsview ./internal/workspacecodec`，再跑 `./scripts/go.sh test ./internal/app -run '^Test(Settings|CLIUsage|EditorWrap|ListHover)'`。核对新旧文件、命令参数、控件、未提交重启、保存失败和应用后重启。菜单和录制变化要核对具体内容。增改对外字段还要维护命令合同、使用说明、翻译和逐项审查。

#### 确定一个控件何时失效

1. 在 `ui_state_wire.go` 判断新字段的用途。只供显示的进度或统计放在外层。确实会改变请求目标的输入放入相关命令字段组。按功能裁剪时只保留影响目标的值，参考 `Freshness.ForCommand` 和 `Status.CommandAccess`。大型查询和选区继续用完整内容的摘要。
2. 如果命令操作的是一份会变化的结果，在功能的 `feature.Definition.Target` 中声明 `Subject`。例如同一个复制命令可以指向历史通知、当前输出或 CLI 报告。只有操作报告时才绑定报告的版本。新控件从 `Panel.Gesture` 取得按下与交付所需的同一标识，新种类必须有明确分支。异步任务继续通过原任务和回执发布。
3. 跑 `./scripts/go.sh test ./internal/app -run '^Test(CommandGestures|CommandReport|CommandSubjects|CommandPanelSession|CommandMenu|CommandExecution|CommandUI)'`。至少验证无关更新后只提交一次、换目标后零提交、原会话已关闭后零提交。即使最终状态看起来相同，也要验证中途离开过的手势。另确认外部旧版本请求仍被拒绝。

#### 让参数、候选和操作指向同一对象

- 新的复制格式在 `internal/feature/clipboard/kinds.go` 选用已有来源，在对应内容生成函数处理格式。需要新的对象类型时，同时确定来源、必要参数、候选和执行时的复核方式。显示名称与实际参数不同时，字段的 `palette.Candidates` 同时提供标识和标签，避免显示时逐项重新查找。切换种类时，随声明调整不兼容的旧值，显式传入的字段优先。草稿恢复只安装保存的值。
- 在 `feature.Definition` 上决定 `Sequence` 及需要的 `GroupCondition`。对内置命令各试一次直接调用、普通步骤、嵌套引用和组撤销，核对手工校验、保存、快捷键、恢复与实际冻结。仅支持单步撤销的动作不要声明为可参与整组撤销。公开传输字段只声明用户能提供的值，宿主已核验的来源保留在本次调用。每种对象数组至少用一组合法行和一组末行错误的数据核对拒绝时零变更。
- 在每帧构建的控件和候选中，仅需地址或可用性时用 `commandTargetPolicy` 和 `commandSummaryFor`。不要为每个命中区复制完整参数表。添加需要依赖页面的表单调整规则时，验证切换命令和继续编辑分别使用初值和已有草稿，观察与恢复都不执行调整。
- 先区分环境要求 `Needs`、地址和版本主体。普通页内操作沿用 `NeedsPage`。只有环境要求时用 `NoPageAddress`，明确地址用 `NamedPage`，由宿主绑定的隐藏页用 `BoundPage`，条件地址用 `WhenPage`。只有允许直接调用省略地址的分支才采用 `CurrentIfOmitted`，要同时测试显式空值、关页、同 ID 重开和来源变化。
- 分支参数使用 `WithCondition`，同时校验草稿展示、提交、定义保存与实际执行。协作请求在 `feature/discussion/parameters.go` 声明可接受字段和权限，底层存储单独复核动态身份与版本。需要幂等的写入给请求键标记 `IntentKey`，禁止在绘制、编辑或恢复时生成可重放的操作。新增参数后核对自动生成的请求表。
- 对依赖版本的操作，在该命令的 `Target.Subject` 中按准入参数选择。窗口在按下时取得目标，服务在实际修改或取样时再次核验。已保存组合在安装目录时通过 `commandschema.BindInputs` 把步骤字段映射回输入，观察时读取现场输入值。依赖上一步结果的字段等那一步真实完成后再绑定。
- 对同一份数据分别走直接执行、表单选择和已保存组合。验证无关变化不丢操作，相关变化会拒绝旧操作，长任务等待后不重新选择对象。可先跑 `./scripts/go.sh test ./internal/commandschema ./internal/feature/{palette,sequence,clipboard} ./internal/automation` 和 `./scripts/go.sh test ./internal/app -run '^Test(ReportGestures|CollaborationNumbers|CommandMenu|CommandExecution|CommandPageDependencies|CommandReport|SequenceNavigation)'`。

#### 让组合继续操作打开的页面

打开与复用优先沿用已有的页面到达回执。新类型要在 `feature.PublishedPage` 说明结果是否交接后续目标。更新内容只报告归属，保留原有的交接。无需让各个调用方重新解释目标或读取事后的前台。验证同一份定义连续打开两次，核对步骤的页面输出、真正变化的页面和未选中页面。再加入后台更新、切页、关闭重开对照。

```sh
./scripts/go.sh test ./internal/feature ./internal/feature/sequence ./internal/feature/navigator
./scripts/go.sh test ./internal/app -run '^TestSequence(NewPage|Navigation|Publication|ExplicitNewPage)'
```

#### 增加一种页面读取

1. 先写明谁发起、哪一页等待、什么会让结果失效、成功后是否有下一段读取。能在现有类型中增加一个目标时，沿用它的启动和交付过程。
2. 在功能包准备不可变的读取目标、判断结果是否匹配。窗口用 `newPageRead` 固定原页面和任务。新命令调用 `bindCommand`，从恢复或已完成任务继续时传原绑定。不要在回调里改用当前选中的仓库或新建用户命令。
3. 用 `start` 启动。调度拒绝时保持原任务，交付前复核 `current` 和功能目标。普通正文使用 `publish`。需要独立的回执、撤销或分步安装时，明确区分命令和快照两条入口。新增读取或交接点同时更新 `internal/commandaudit/page_read.go` 对应规则与反例，并按命令合同逐项审查。
4. 先跑功能包，再用 `./scripts/go.sh test ./internal/app -run 'Test(PageRead|RefusedPageRead|EveryPageRead|PageRestore|RestoredPageRead|HistoryStoppedRestore|DetailSnapshot|MergeStatsPublication|ResultSelectionContext)'` 检查调度与交接。补测同 ID 替换、取消后结果晚到、前进后退、冷启动和执行绑定变化。提交前仍跑完整命令检查，跨功能改动再跑全量和同一仓库的性能对照。

### 录制与性能

`TestRecorded*` 执行固定的命令序列，把回执、`ui.state` 和存档与 `internal/app/testdata/behavior/` 中的录制逐字节比较，也包括旧存档的恢复。只搬代码时录制不能变。有意改变行为时重新录制，并像代码一样审查差异（`git diff --text`）。`old/` 里的存档是拆分前写下的，不重新生成：

```sh
XGGIT_RECORD=1 ./scripts/go.sh test ./internal/app -run 'TestRecorded(History|Reading|Files|Workspace|Discussion|OldWorkspace|PageRestore)$'
```

`TestRecordedWorkspace` 的快速跳转在仓库路径里模糊匹配 `long`。这项回放单独在 `/tmp` 创建有固定字母前缀、随机数字后缀的私有目录，结束时清理，保持原有 29 个候选、顺序和选中项。其余用例沿用系统临时目录。修改匹配规则时还须核对 `TestNavigatorRanksTheActualPathEvenWhenTitlesMatch`。

大仓库基准使用临时 Git 仓库、5 万次提交和 5 万行文件。首次打开每次重建应用状态，历史测打开仓库，文件和 Blame 单测仓库打开后的操作。刷新从已显示页面开始。两者均计到绘制一帧。连续滚动每次输入后也绘制一帧。要比较两个版本，先编译各自的测试程序，退出其他测试后交替测五轮，再取中位数。

```sh
./scripts/go.sh test ./internal/app -run '^$' -bench '^Benchmark(Open)?LargeRepository$' -benchmem -benchtime 5x -count 5
./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkLargeRepository$/^scroll$' -benchmem -benchtime 120x -count 5
```

基准中的命令通过测试窗口的回调队列交付。等待期间只在收到回调后读取结果，并保留每条命令一分钟的上限。不要按固定间隔反复复制回执或枚举全部任务。跨版本比较时两端要用相同的等待逻辑，旧的轮询数据不能与新基准直接计算增减。先查每次分配和进程 CPU，再区分应用逻辑、Git 子进程与计时器自身的开销。

控件、CLI 和恢复行为的要求见[功能状态约定](feature-state-contract.md)。

真实仓库测量可在终端设置 `XGGIT_BENCH_REPO` 指向测试仓库，`XGGIT_BENCH_TERM` 指定搜索词。版本文件规模测量还需显式设置 `XGGIT_VERSION_FILES_MEASURE=1`。远端恢复与工作区评论的实机测试读取 `XGGIT_APP_SSH_FIXTURE`，并要求清单的主机等于显式配置的 `XGGIT_TEST_SSH_HOST`。夹具使用专用临时根、受控 Git 和所有者标记。

本地日常升级运行 `python3 scripts/upgrade-local-macos.py`。默认从当前提交独立构建，同时支持安装已经演练过的候选包。macOS 远程升级沿用标准 MyGo 的退出后换包机制。开发和验收时使用独立应用标识、状态目录、签名密钥和回环源。[升级与回退](upgrades.md)

[构建依赖](dependencies.md) · [原生验证](validation.md) · [命令合同](command-contracts.md)

## 切换内容时的呈现规则

1. 控件键按控件所属的页面或目标定义。交换按钮属于有序的提交对，文件路径、任务代次和提交摘要更新都可以在同一控件内生效。
2. 数据、控件外观和命令准入各按自己的时机更新。短读期间保持固定工具栏的外观，读屏仍可知道操作暂不可用。按下时记录目标和可用性，释放时再次核对，旧手势在切换目标或经过不可用状态后失效。
3. 文件行、正文、位置和正文附属控件作为一份画面交付。就绪条件包括原生布局。框架若在绘制时才算出布局，须让依赖该几何的控件在呈现前就绪，或继续保留上一份一致画面直到新布局就绪。
4. 回归覆盖读取前、等待中及结果首次绘制。检查画面位置和像素，也核对焦点、读屏状态和命令回执。仅检查所有重绘完成后的界面会漏掉单帧闪动。
5. 新增正文定位时，先确定光标或选区，再走 `body.Viewport` 交付。位置的保存和回访统一走 `body.Documents`。在定位后分别绘制零帧和一帧，检查切页、回访、刷新、重启后的实际可见行。至少保留一条新定位覆盖旧请求的时序和一条用户滚回顶部的用例。可从 `TestSourceVisitBeforeFirstLayout` 和 `TestReadingCheckpointTracksFirstLayout` 入手。

## 公开主线与推送前检查

项目采用一个仓库、一条公开 `main`。首次公开时，将已验收的干净源码和本推送约定放入无父提交的根提交。原仓库留作本地备份。此后在同一条主线上开发，发布标签指向已验收的提交。

1. 每次推送先核对远端地址和实际要更新的分支、标签及其目标。首次推送检查从根提交开始的完整历史；后续检查自上次已检查并推送的版本以来，所有即将公开的提交，包括合并带入的旁支。新分支、新标签或改写后的历史如无法追溯到已检查的起点，检查其全部可达历史。
2. 核对各提交的文件名、文件内容和提交元数据，以及标签说明和标签实际指向的对象。检查凭据、个人路径、私有主机或仓库地址、内部样本、日志和构建产物；包含二进制或嵌套归档时也核对其公开用途与内容。扫描结合人工复核，覆盖中间版本中后来删除或替换的内容。
3. 发现不应公开的内容就暂停推送。按需修改尚未推送的提交，并更新仍指向旧对象的待推标签。清理后重新检查最终分支和标签的完整待推范围，再推送已核对的引用。若涉及已公开历史，先与维护者确认受影响的远端分支、标签及协作者，再执行远端历史替换。

在维护者的检出中，先用 `git config --show-origin --get core.hooksPath` 核对已有配置及默认 Git 钩子。没有其他钩子时，用 `git config --local core.hooksPath .githooks` 启用仓库的 `pre-push`。

```sh
python3 scripts/public_review.py
# 审阅命令列出的提交、截图和文档，再记录同一个 Review ID。
python3 scripts/public_review.py --record-reviewed REVIEW_ID
git push origin HEAD:refs/heads/main
```

扫描会逐个读取待公开的提交，报告疑点的位置与类型。截图、文档和其它需要上下文的内容由审阅人核对。记录保存在 Git 忽略的 `.cache/public-review/`，绑定实际远端、基线和提交。远端或提交变化后重新检查。钩子允许已审查的 `main` 快进和相应稳定版的新标签，发布标签还需要绑定产物的审查记录。

## 文档分工

| 内容 | 位置 |
| --- | --- |
| 包职责、命令路径、状态归属的现状 | [架构](architecture.md)，直接改写 |
| 单个功能的状态、命令、查询字段和恢复方式 | [功能状态约定](feature-state-contract.md) |
| 一次改动的实现、取舍和测量 | [开发记录](development-log.md)，新条目加在最前面 |
| 验证范围、结果和未测项 | [验证记录](validation.md) |
