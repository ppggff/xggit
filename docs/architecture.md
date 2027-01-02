# 架构

本页只描述当前实现。结构变化时直接改写对应段落，改动经过和测量写入[开发记录](development-log.md)。单个功能的状态与命令见[功能状态约定](feature-state-contract.md)，构建和检查命令见[开发文档](development.md)。

## 进程与入口

| 入口 | 职责 |
| --- | --- |
| `main.go` | 先处理升级恢复参数和更新后的重新启动，再调用 `app.Run` 启动 GUI |
| `cmd/xggitctl` | 终端客户端。解析参数，经本机连接向运行中的 GUI 发请求。指南与帮助可离线使用 |
| `cmd/localupgrade`、`cmd/releasectl` | 本地升级和发布工具，供脚本调用 |

GUI 使用 MyGo。`App` 的状态只在 UI 线程读写。后台 goroutine 不访问 `App` 状态，负责读取、计算，以及写入工作区快照、操作历史和安装更新等事务。需要改变界面状态的结果交回 UI 线程安装。

## 包职责

```mermaid
flowchart TD
    CLI["cmd/xggitctl"] -->|本机连接| AUTO["automation"]
    MAIN["main.go"] --> APP["app"]
    APP --> FEATURES["feature/* 功能规则、状态与投影"]
    APP --> EXEC["cmdexec 执行协调"]
    FEATURES --> EXEC
    EXEC --> KERNEL["cmdkernel 命令内核"]
    APP --> AUTO
    APP --> UI["*ui 原生组件"]
    UI --> VIEW["*view 显示值"]
    UI --> CMD["*command 语义动作"]
    APP --> READ["*read 读取准备"]
    READ --> GIT["gitread"]
    APP --> GIT
    APP --> STORE["存储包"]
```

箭头表示主要的依赖或调用方向，未画出全部依赖。

| 分组 | 包 | 职责 |
| --- | --- | --- |
| 宿主 | `app` | 绑定窗口、仓库、页面和原生组件，登记各功能的命令与状态，在窗口线程协调读取、保存和发布 |
| Git 读取 | `gitread` | 通过已绑定的执行环境只读访问本地或 SSH 仓库 |
| 读取准备 | `historyread`、`detailread`、`searchread`、`sourceread`、`workingcommentread` | 把 Git 数据整理成页面、CLI 或评论需要的结果，不依赖 `app` |
| 命令内核 | `cmdkernel` | 命令的执行、任务、守卫、提交和回执，只在 UI 线程上修改 |
| 命令执行 | `cmdexec` | 核对请求、执行身份、任务归属和取消策略，管理任务槽、准备结果及有界执行记录 |
| 显示值 | `*view`、`historyrow`、`pathlabel` | 与宿主状态分离的显示数据。`pathlabel` 把同名文件区分开，并把过长的名称截成可缩短的头和保留的尾 |
| 原生组件 | `*ui`、`stdwidgets`、`stdreader`、`viewui` | 绘制、布局和临时手势，向宿主报告用户意图 |
| 语义动作 | `historycommand`、`filetreecommand`、`navigationcommand`、`searchcommand`、`keyboardcommand` | 定义组件能提出的动作。功能决定意图，宿主绑定真实目标并提交稳定命令 |
| 阅读计算 | `filereading`、`diffreading`、`readingcontrol`、`patchread`、`graph`、`fuzzymatch` | 查找、折叠、补丁解析、提交图和候选排序 |
| 阅读目标 | `readtarget` | 一次改动阅读看的是哪个比较、哪个范围、哪个文件和哪一侧。是可以直接比较的值，页面、访问记录、读取计划和文件选择共用，并由它生成文件列表与正文的读取请求。两次读取是不是同一个目标、目标会不会随工作区变化，也在这里判断 |
| 列表的部件 | `rowset`、`tablecolumns` | `rowset.Set` 是一组选中的键和它的版本号，历史、搜索、文件树共用。`tablecolumns` 是表格的列：哪些列显示、什么顺序、多宽，以及存档内容怎样归到认识的范围 |
| 引用名称 | `refname` | 引用的种类、显示名称和分组，以及每个提交旁边的引用标签。`Index` 从一次读到的引用和工作区算出，历史、侧栏和快速跳转共用 |
| 查询条件 | `searchterm` | 历史条件的文字：种类的名称和标识、解析、增删改、分组和高亮。只计算，不读仓库 |
| 侧栏 | `feature/sidebar` | 过滤与折叠、分组排序、引用范围内的可见行、光标和目录操作。当前页的历史条件决定引用读取范围 |
| CLI 和自动化 | `feature/cli`、`automation` | 前者登记命令，核对授权，计算前台、对象与工作区摘要，准备查找、标记、导航、讨论和来源读取。后者校验传输协议并管理本机连接 |
| 工作区 | `feature/workspace`、`workspacenav` | 仓库和页面切换、关闭范围、候选顺序、启动恢复及保存与安装的固定顺序 |
| 工作区格式 | `workspacecodec`、`workspacesnapshot` | 通用阅读、查询、配置等值的转换和固定的存档字段。磁盘内容只由后者的结构决定 |
| 快速跳转与访问记录 | `feature/navigator` | 候选、匹配和选择，按仓库记住的访问轨迹，以及保存在设置里的最近目标 |
| 讨论和 Todo | `feature/discussion` | 页面面板和 Todo 列表、草稿与输入交接、工作区锚点、分支筛选、查询与管理。面板的英文词表随功能维护，原始记录和事务由 `collaboration` 保存 |
| 提交历史 | `feature/history` | 查询与草稿、引用范围、历史窗口、图与折叠、选集和焦点、查找与定位、读取计划、消息补全及存档。扫描跟踪、命中步进和预览条件由此包维护 |
| 列表查找 | `listfind` | 在有序行中计数、定位和回绕，供历史、Todo 与其他列表复用。命中如何生成、何时显示由各功能决定 |
| 提交详情 | `feature/detail` | 父提交、储藏分量、信息和布局，模式与版本切换、工作区计数、独立完整信息面板及其存档 |
| 正文与阅读 | `feature/body` | 文件选择、文档、预览和阅读状态，文本查找与跳行、Diff 展开与导航、图表和图片命令，保存恢复与只读摘要 |
| 文件内容 | `filecontent` | 读一个文件的差异、源码或图片，整理成正文要显示的内容，附带读取缓存。启动任务和装上页面由宿主完成 |
| 页面显示选项 | `filelist` | 文件列表的过滤、范围、形态和排序，是不可变的值，负责修改规则、存档分组和公开描述，不依赖 `app` |
| 页面部件状态 | `readwait`、`historyread.Draft` | 页面某一部分的状态和内容。字段私有，只能经方法修改。只存值，不读仓库，不启动任务。`readwait` 判断哪次读取可以换上内容，`Draft` 是历史和代码搜索的输入框内容 |
| 连接的窗口 | `connectionform`、`connectionview`、`connectionui` | SSH 地址和共享配置的草稿、怎样校验、两个窗口都有的控件，以及显示值和绘制。SSH 窗口、仓库管理和起始页共用，不依赖 `app` |
| 来源的访问 | `sourceaccess` | 目录里的一个来源在哪里，用哪个程序和连接去读，以及读取条件变没变。只计算，不执行 Git |
| 颜色与字体 | `colors`、`typeface` | `colors` 有内置主题、每个可改的颜色角色及其默认值，以及正在使用的调色板 `Palette`：它由一个主题算出，不可变，绘制代码按含义向它要颜色。`typeface` 是界面各区域的字体设置。不依赖 `app` |
| 主题编辑 | `themeedit`、`themeview`、`themeui` | 编辑一步的规则和主题文件的格式，以及编辑窗口的显示值和绘制 |
| 作者头像 | `avatar` | 头像的设置项和取值规则；在后台读取本地图片或下载头像并缓存，只向宿主交付解码后的图片 |
| 设置文件 | `preferencefile` | 按原字段顺序读写设置。独立工作区已持久化后，从待写的副本移除旧会话镜像 |
| 仓库目录 | `feature/catalog` | 来源解析、打开与归档条件、关闭计划、来源切换和各来源的阅读记录 |
| 界面文案 | `uitext` | 按当前语言解析内置文案并为历史视图提供格式化函数 |
| 堆内存 | `desktopheap` | 根据仓库打开和关闭情况调整 Go 堆回收策略，尊重显式运行参数 |
| 应用设置 | `preferences` | 设置的内容、每项的范围和默认值，以及设置窗口里编辑的表单 `Form`。`Values.Known` 把旧版或手改过的值归到认识的范围。不依赖 `app` |
| 书签 | `bookmark` | 收藏和最近访问共用的一条：种类、目标、路径和显示名称。显示名称不参与比较 |
| 页面类型 | `pagekind` | 页面有哪几种，以及每种的主列表、名称、图标、标题前缀、分隔条范围等固定特征，写成一张表。类型的文字值进入存档和回执，不能改 |
| 预览 | `previewresource`、`previewexec`、`previewrender` | 组件侧的请求协议、执行归属和离屏渲染 |
| 本机连接 | `automation`、`address`、`agentguide` | 连接与请求校验、对象地址、离线指南 |
| 存储 | `sessionstate`、`collaboration`、`repocatalog`、`commanddefs`、`operation`、`diagnostic` | 各自管理一类持久数据，见[存储位置](#存储位置) |
| 崩溃记录 | `crashlog` | 把 Go 运行时的崩溃输出写进状态目录。每次运行独占一个加锁的文件，下次启动时归档有内容的文件，删除空的 |
| 文件原语 | `durablefile`、`filelock`、`exportfile` | 可靠写入和文件锁。`exportfile` 先在目标旁边写完整个文件再放到位，中途失败或取消不留文件 |
| 更新与进程 | `updatecheck`、`updatecontrol`、`selfupdate`、`updateexec`、`appexec`、`buildinfo` | 检查计划、更新的检查、安装过程与恢复工具定位、更新事务与恢复、更新执行能力、应用进程、构建信息 |
| 测试宿主 | `featuretest` | 功能包的直接测试用它执行命令，不创建 `App`。结构检查禁止产品代码导入 |
| 源码检查 | `commandaudit`、`appsource`、`structure` | 静态检查命令入口、写入权限、包边界和共享字段的归属，不参与应用运行 |

页面的主列表、标题、布局和能力在 `pagekind` 的表中声明。`app/page_kinds.go` 的 `behaviorOf` 按类型选择视图、刷新、恢复与重新打开的实现。新页面类型须在这两处说明组成和行为。其他代码可核对单个类型的身份，例如确认返回的 Blame 内容仍属于这个页面。多个类型共享同一规则时，通过 `Traits` 判断如何取消详情、核对结果选择和重新打开文件。审查拒绝表外按类型分派、用字符串比较类型、用多个类型拼出另一套规则，以及绕过表调用读取入口。

### 功能与宿主的边界

`internal/feature` 下有 38 个功能包。它们可以使用公共服务、命令底座和中立的计算包，不导入 `app` 或其他功能包。`app` 负责在窗口线程组合这些功能。[文件表](../internal/structure/files.txt) 逐个列出宿主生产文件的归属和职责，文件开头也要说明理由。

| 职责 | 实现范围 | 例子 |
| --- | --- | --- |
| 原生挂载 | 装配控件，按原始帧和组件身份接收报告 | `filetree_host.go`、`history_reading.go` |
| 跨功能协调 | 解析仓库和页面，依序交接任务、导航、保存与发布 | `sidebar_location.go`、`page_visits.go`、`feature_work.go` |
| 登记 | 绑定功能、命令、页面行为和存档适配器 | `features.go`、`command_registry.go`、`page_kinds.go` |

[字段表](../internal/structure/fields.txt) 覆盖 `App`、`session`、`page` 及拆出的共享结构。每个字段有一个归属。状态记录用户的选择，内容来自读取，派生值由前两者计算，运行时字段持有任务槽、原生组件及其回报。只有状态可以列出存档位置。检查按声明追踪跨归属赋值、取地址及修改调用，四类都不允许越界写入。引擎和它的状态分列，例如 `App.activity` 是运行时对象，`App.activity.State` 拥有工作区的活动面板记录。

`feature/pages.State` 拥有页面标识、阅读目标和文件选择，应用的 `pageState` 还绑定实际仓库。功能持有的状态字段不公开，编辑返回新值。命令把新旧值交给同一个摘要函数生成回执，核对通过后才安装新值。面板关闭、侧栏选择和目录展开都使用这条路径。读取等待期间发生的筛选、选择或滚动，以接收结果时的有效值为准。

需要交给调用方编辑的集合必须分离底层数据，包括匹配范围、目录备份字节和回执中的事实。高频绘制通过 `rowset.Lookup` 查询已发布的作者邮箱和图片。持有方更新时换一张表，各帧共享只读索引。

`external` 和 `avatars` 只登记观察状态，不提供可执行命令。`external.Repository` 记着上次看到的内容、下次何时检查和失败次数，检查结果经 `Observed` 变成新的状态和一个 `Change`，说明引用或工作区有没有变；`app` 据此给页面做标记，并在合适的时候刷新。窗口是否在前台是另一个值 `external.Window`，每次来去都换一代，旧一代的结果不再安装。`avatars.Authors` 是页面已知的作者，查询由它的 `Next` 决定，图片的下载和缓存仍归 `avatar`。原生的焦点事件、定时器和任务槽留在 `app` 的 `external_host.go`、`external_pages.go` 和 `avatars_host.go`。

以 `feature/tag` 为例，功能和窗口各自负责以下工作。

- 功能包负责状态、读取的内容、命令和显示模型。`tag.Host` 列出查找和建立页面、发布打开结果、启动读取、记入最近访问等服务。直接测试用替身执行这些操作，无须创建 `App`。
- `tag_checkpoint.go` 连接标签位置与工作区。`tag_pages.go` 实现 `Host`，从侧栏打开标签时把光标的改动追加到同一份回执。`tag_read_result.go` 把读取接到共用的 `pageRead`。`tag_host.go` 把显示模型交给原生组件并核对报告。
- 页面仍持有 `tag.State` 和 `tag.Content` 两个值。对象标识是各种页面共用的 `sourceRev`，所以标签功能通过 `tag.State.DocumentTarget` 组合名称与源版本。标签页从创建起只对应一个目标，不会等待另一个，因此不需要 `readwait`。

### 共享功能

| 功能 | 本包负责 | 窗口负责 |
| --- | --- | --- |
| `feature/pages` | 管理页面值与等待目标，准备建页、刷新、恢复、显式打开和阅读复用 | 找到活的会话与页面，交接读取、撤销和访问记录 |
| `feature/presentation` | 布局、编辑器、列表置顶和输入草稿的参数与变更 | 采集当前控件位置，提交对应页面与设置的变化 |
| `feature/panels` | 面板开关、通知历史、仓库输入、相邻面板的状态变化与发布顺序 | 协调关闭顺序，交接原生输入、焦点和任务 |
| `feature/clipboard` | 核对复制目标、缺失元数据及回执摘要 | 读取尚缺的内容并写入剪贴板 |
| `feature/tasks` | 根据运行标识、所有者和代次选择可取消的任务，决定取消范围和显示提示 | 停止对应槽，按原执行的取消策略结算 |

各功能包持有什么、窗口负责什么，见[各功能包的分工](architecture/features.md)。

## 命令路径

按钮、菜单、快捷键、快速跳转和组合命令都提交稳定命令 ID。CLI 的导航、查找、标记和讨论动作也走同一入口。

```mermaid
flowchart LR
    E["组件意图 / CLI 动作"] --> X["ExecuteUICommand"]
    X --> A["查定义 · 解析参数 · 准入"]
    A -->|查询| Q["返回数据"]
    A -->|动作| P["prepare 解析目标"]
    P --> K["start 建立执行"]
    K --> Y["apply"]
    Y -->|需要读取| T["runTask 后台任务"]
    T --> D["completeTask"]
    Y --> C["commit 核对并发布"]
    D --> C
```

1. **定义**由各功能声明。`feature.PublicOrder` 给出内置命令的公开顺序。`ui_commands.go` 把顺序和参数绑定到本次安装，`command_registry.go` 核对唯一性、参数、准备入口和结果合同。`feature.AddressFields` 统一判断是否声明仓库和页面参数，菜单、表单和组合通过装配后的 `TargetPolicy` 确定目标。
2. **准入**从 `executeUICommand` 开始。`cmdexec.Result.CheckRequest` 检查版本、命令、重启和期望状态。`feature.ParseCommandInput` 解析参数，`admitCommandInput` 依次核对目标、可用性与撤销令牌。被拒请求不创建任务。
3. **准备与执行**复用原请求身份。`prepare` 解析目标并保留登记时的命令标识。`preparedCommand` 持有同一个 `preparedAction`，其中记录标识、回调和本次执行。`start` 核对标识，先收回启动入口再调用宿主。启动失败可以重试，成功后只允许提交一次。`apply` 必须拿到刚才启动的同一个执行对象。核对请求、命令、内核和意图后，先收回提交入口，再应用改动或启动读取。
4. **任务**用 `cmdexec.TaskPolicyRejection` 在调度与交付时核对取消策略。`runTask` 在替换同槽旧任务前检查原执行和父任务，`cmdexec.Slot.RegisterTask` 固定代次与绑定。`cmdexec.RunRead` 区分可丢弃的读取与必须结算的事务。`completeTask` 在窗口线程复核原命令、绑定和当前代次，交付后还原原执行上下文。`tasks.Inventory` 按任务槽点查时只比对身份并在首次命中时结束。控件在任务空闲时无需遍历工作区，忙碌时按已登记的原任务生成取消请求。需要停止多个任务时先取得完整快照。
5. **发布**时，功能先核对即将发生的外部写入与事务。每次 `Commit` 再检查原执行、仓库、工作树、页面实例和请求代次，逐项核准本次效果，安装状态后留下回执。观察者只消费已经提交的事实。
6. **结束**时，必需任务及其后续读取都已结算。`BeforeSuccess` 只在没有错误时运行一次。失败或取消保留真实前缀。组合执行、运行历史与重启摘要取自同一个根结束事件，彼此不持有可写数据。

`commandjson.Object` 供传输层的表单字段和命令声明共用。该包只依赖标准库的 JSON、字节、UTF-8 和错误格式化函数，门禁阻止它导入执行或功能代码。读取时先验证完整 JSON，再按解码后的键名识别重复字段，保留原始值的字节片段。`SubmittedFields` 与 `InputFields` 分别处理直接请求和组合字面量的大小及错误位置。两种入口按声明顺序共用递归检查，对象的每行都必须通过。注册时从实际解码结构取得整数范围。允许空字符串的必填草稿字段仍要有键。`feature.CommandInput` 只保留原文、字段是否出现、仓库和页面地址，以及判定页面要求的 `panel`、`scope` 和 `kind`。登记的请求类型负责业务参数。`cmdexec.Payload` 为内部提交提供共同的类型约束。表单和组合调用通过登记的策略取得默认值、候选、目标要求和预览范围。

`feature.Definition.Target` 由命令所在功能声明。`Needs` 决定命令需要的环境，`TargetParameters` 在装配时确定需要提交的地址、提供者、额外版本对象和请求键。后退可以要求当前页面存在而不接受指定页。侧栏配置绑定原页。阅读控制只有在页内范围才使用页面，直接调用显式给出的空地址、失效页及错误来源不能退回前台。手势、组合、表单和执行使用同一选择条件，宿主保留实例和版本检查。

`commandschema.Condition` 共同约束草稿、字面值、输入绑定和实际参数。未解析的步骤结果在有值后复核。`feature/discussion` 逐项声明协作请求的字段、依赖、许可、外部输入和已核验的 CLI 发布范围。`collaboration.Request` 是传输载体。外部请求在查询仓库前排除本机字段，授权身份只在本次调用有效。存储核对作者、权限、修订和业务指纹。用户明确提交或组合执行时，声明了请求键且省略它的操作使用本次执行号。显式键照传，直接调用必须自行提供。详情见[生成的请求与授权表](command-contracts.md#协作操作的请求与授权)。

#### 跨功能操作的交接

| 要回答的问题 | 规则所在 | 运行时的核验 |
| --- | --- | --- |
| 操作哪一个对象，哪些变化使它失效 | 功能的 `Definition.Target` 和参数条件 | `app` 绑定活的仓库、页面、源和文件版本。`Interrupt` 单独指定中断范围，修改状态的存档归属不改变取消规则。 |
| 下一步能取到什么 | `Exports` 及接收参数的类型 | `commandschema` 检查来源和类型，`sequence` 只转交本次产生的值。宿主检查原仓库及页面实例仍在。 |
| 实际做了什么 | `Definition.Outcomes` 和专门的交接声明 | `cmdkernel.ResultSpec` 冻结准确的命令与结果名。`CommitRelated` 要求匹配来源，后置动作还须已有直接回执。查询不持有业务能力。 |
| 页面去了哪里，内容何时可用 | `feature.PublishedPage` | `PageResult` 分开记录操作对象、到达地址、前台变化、恢复身份与内容交付。访问、组合、固定文件、目录和面板分别使用需要的事实。 |
| 什么能留下来 | `StateContract` 和各功能的保存、安装适配器 | 工作区安装状态，按需重新读取。当前执行的窗口代次、任务和授权不会恢复。 |

`Result` 提供结果类别的说明，`Outcomes` 给出确切能力。共享显示规则与授权分开。窗口需要、允许发起的任务和本次是否真的启动任务也是三个问题。命中缓存可以同步完成。写事务发出取消请求后，仍要等实际安装、撤回或失败。保存后重载失败时，回执和界面保留已发生的保存阶段。

`ActivityVisit` 只决定一次访问是否参与活动面板交接。原执行在真正到达时记住仓库、页面实例和连续的前台选择。已有读取仍由它原来的任务完成。同一访问已在等待就不再重复登记。若这次访问需要等待别的读取，`readingCompletion` 只传递完成通知，窗口线程复核同一面板、前台、目标及下一阶段。取消观察不取消原来的读取。目录激活与来源重载共用 `catalog.ReadingDelivered`。只恢复身份通常还需等正文，Blame 快照可以同时交付正文，本地 Todo 和无查询的搜索页无需等不存在的任务。

窗口交接由 `Definition.Windows` 声明。装配时由这份声明授予可以收起的面板，运行时 `publishWindowIntent` 按同一顺序收起。消息打开既可以立即显示，也可以先补读原提交。两种时机都由发起操作决定是否保留命令库。搜索结果若打开普通页面，就走页面交接流程。

`clipboard.declareKinds` 给出复制格式、来源和提取方法。复制提交时，完整 ID 可以来自尚未载入的父提交，普通历史行提供摘要。读取完整身份或消息时，只有缺少必要内容才发起补读。`Value.finish` 在准备时核对实际目标，有内容后核对期望版本并生成回执所需的数据。补读复用同一流程。窗口管理读取、代次和写剪贴板，不另列哪些字段需要 Git。

`cmdexec.Execution` 持有已准备的意图。操作记录、面板交接、撤销和导航投影按类型附加到这次执行。`executionResult` 从通用结果生成带组合进度的查询值。任务、回调和未提交的执行都不写入工作区。

用户自定义的组合命令逐步调用同一入口，每一步有自己的执行身份。恢复工作区只安装保存的状态，不重放命令。

`App.queryAutomation` 把请求交给 `feature/cli` 的方法表。`automation` 先校验协议。本机对象请求走独立入口，其他本机请求在界面线程固定简写所指的目标，再按方法选择读取器。`automation_routes.go` 只登记方法和摘要函数。需要可变状态的读取器回到界面线程，后台读取使用已绑定的执行器和独立目标。

- 连接由 `cli.PlanListener` 根据开关、工作区锁和当前窗口决定如何启停。客户端请求先核对协议、实例和运行号。本机请求冻结当时的目录范围，注册客户端携带原授权版本。异步返回时重新读取当前权限。
- `cli.ReadAccess` 只读已发布数据，按仓库和实例限制可见范围。`cli.Todos` 额外取得活动标记和唯一的提交端口，发布仍由 `app.submitCLITodo` 执行稳定命令。`discussion.Caller` 随本次请求进入讨论宿主，窗口不保存其他请求的作者或权限。`PublicationRequest` 分出公开参数与私有的已核验来源，准备时比对命令和全部公开值后取回摘录、标记和重试凭据。重试先用幂等回执。
- `cli.SourceRead` 和 `cli.Excerpts` 先准备目标，后台只用这次读取的执行绑定。返回后核对实例、授权、来源和目标再交付。每次运行的 `cli.ReferenceBook` 按首次登记顺序保留至多 1,024 条位置。不可变的记录窗口给出淘汰顺序，界面线程维护按键和选区查找的索引。选区用仓库、文档、阅读姿态、侧别和起止行直接判等，命中时还要核对完整来源绑定。关闭连接时一并释放。

- `cli.PageDirectory` 先核对仓库范围再选页面。`cli.FindOwner` 和 `cli.SearchReceipt` 把查找绑定到列表与原执行，`cli.PlanMark` 核对所选范围及作者。`cli.ShowTicket` 只在命令的界面线程更新，后台只取得分离的 `cli.ShowRead`。返回时重新核对来源、授权与前台，查询回执不会重放动作。
- 对象查询在 `cli` 中按地址选择所需的历史、列表、讨论、正文或可见行。`filereading.Model.TextSnapshot` 提供已安装的只读文本索引。实际高亮、可见行和侧别来自对应的列表或原生阅读器。`app` 把这些现场信息接到各自的命令、任务与交付位置。
- `cli.Workspace` 依登记顺序取仓库、页面和目录摘要，先计算不含显示附加项的状态版本，再补展示值。页面功能提供各自的窗口、加载、选项及位置摘要，`cmdexec.Slot.LoadStatus` 只传出五项加载状态。工作区查询不保存临时页面指针、任务槽或取消回调。

[命令合同](command-contracts.md) 由功能声明与运行时清单对照生成。`internal/commandaudit` 检查受理、登记、查询、任务和写入位置。审查追踪声明中的具名实现以及 `registeredFeatures` 对真实功能包的绑定。应用测试另对照每条运行时命令的处理器、目标、撤销和状态合同。直接接触原生事件 API 的函数（事件入口）和 `reviewedFunctions` 点名的函数逐项审查，理由和摘要保存在 `reviews.json`。点名的是命令入口、把组件报告转成命令的 `consume*` 函数和生命周期函数。其他函数不登记摘要，由规则限定能做什么：`publicationAccess` 列出谁能保存设置、启动任务和提交命令，`featureEffects` 列出功能的哪些函数能在不交出执行对象的情况下让宿主做事，也不许把宿主接口交给功能以外的函数。

[结构检查](../internal/structure) 对生产源码检查导入方向。Go 的私有声明限制外部访问，依赖检查也拒绝通过导出的函数、嵌入方法或子包跨功能调用。文件与字段表中的功能名必须与实际包名一致，另有四个共用归属 `app`、`kernel`、`page`、`text`。其中的事件入口逐项审查，其余函数受上述规则约束。

## 状态归属

| 归属 | 主要类型 | 内容 | 保存位置 |
| --- | --- | --- | --- |
| 应用设置 | `prefs` | 主题、字体、布局、语言、历史上限等。收藏、最近访问和搜索记录也在这里，按仓库分组 | `settings.json` |
| 仓库 | `session` | Git 仓库、引用、工作树、打开的页面、访问轨迹、撤销记录 | 可恢复部分写入工作区快照 |
| 页面 | `page` | 查询条件、列表、选择、面板布局和各任务槽 | 可恢复部分写入工作区快照 |
| 一次访问 | `visitPosition`、`history.Visit`、`files.Visit` | 目标、已应用的历史窗口、选中项、当前目录和阅读位置 | 轨迹保留冻结快照，同页回访只投影访问字段 |
| 一次恢复 | `pageRestoreRead` | 仓库请求、任务所有权、已验证工作树与下一段读取 | 运行期持有，不序列化，重启从工作区重新核实 |
| 当前文件 | `pages.State` 和 `body.State` | 阅读目标、提交、文件和版本、侧别、显示方式；正文和位置另存 | 目标和位置随页面保存，正文重新读取 |
| 运行时 | `cmdexec.Slot`、`cmdexec.Execution`、各 `*Mount` | 任务、命令执行、组件挂载和令牌 | 不保存。组合命令的运行记录和命令面板的表单例外，随工作区快照保存，恢复后不续跑 |

历史、详情、正文、文件列表、工作区和侧栏的具体归属与读取流程，见[页面与运行时的状态](architecture/state.md)。

### 存储位置

状态目录依次取构建时固定的目录、`XGGIT_STATE_DIR`、构建默认目录，最后是系统用户配置目录下的 `xggit`。

| 路径 | 内容 | 负责的包 |
| --- | --- | --- |
| `settings.json` | 应用设置 | `app` |
| `avatars/` | 从网络取得的作者头像，文件名为哈希，可随时删除 | `avatar` |
| `workspace/session.json` | 工作区快照。平时由后台队列写入，关闭前和部分命令同步保存 | `sessionstate`，内容按工作区登记表转换成 `workspacesnapshot.State` |
| `workspace/window.json` | 窗口位置 | `sessionstate.WindowStore` 存取，`app` 绑定原生窗口 |
| `catalog.json` | 仓库目录和访问配置 | `repocatalog` |
| `collaboration.json`、`collaboration/` | Todo、讨论和草稿 | `collaboration` |
| `commands/definitions.json` | 自定义命令 | `commanddefs` |
| `operations/` | 操作历史 | `operation` |
| `logs/` | 诊断日志 | `diagnostic` |
| `crash/` | 本次运行的崩溃输出 `run-<pid>.log`，最近五份崩溃记录 `crash-<时间>-<pid>.log`，以及启动时依次整理用的 `lock` | `crashlog` |
| `updates/` | 检查计划、安装事务和回退材料 | `updatecheck`、`selfupdate` |
| `automation/endpoint.json` | 本次运行的 CLI 连接信息 | `automation` |

## Git 读取

`gitread.Executor` 是可保存的执行配置，`gitread.Binding` 是由它生成的不可变运行时快照，包含命令执行方式和文件访问方式。任务通过 context 携带绑定，读取途中修改 Git 或 SSH 设置不影响已开始的任务。本地与 SSH 使用相同的上层读取接口。

Git 子进程正常退出后会读完全部输出。取消时等待 250 毫秒，仍未结束则关闭管道。

## 修改时从哪里开始

| 目标 | 起点 |
| --- | --- |
| 新增命令 | 在所属功能的 `Feature()` 声明参数和准备逻辑，在 `internal/feature/order.go` 的 `PublicOrder` 确定公开位置。常规表单随参数生成，需要窗口规则时在对应组一次登记 `commandForm`。接入已有规则或声明新规则，再核对状态、结果与撤销合同，补直接测试，更新命令审查和合同文档 |
| 新增文件列表显示选项 | `filelist` 的值与修改规则、`workspacesnapshot` 的存档分组、`feature/files/commands.go` 的请求与定义、`feature/files/view.go` 的控件，以及使用它的列表代码 |
| 新增组件 | `*view` 的显示值、`*ui` 的绘制、`app` 中的 `*_projection.go` 与 `*_host.go`。阅读组件的挂载使用 `readingMount` |
| 新增 Git 读取 | `gitread` 的命令，按需在 `*read` 整理结果，由 `app` 的任务安装 |
| 新增持久字段 | 先在[功能状态约定](feature-state-contract.md)确定归属，再改对应类型和恢复逻辑 |
| 新增 CLI 能力 | `cmd/xggitctl` 的语法、`automation` 的校验、`feature/cli` 的路由、授权规则及投影、`app` 中的现场授权读取与跨功能协调 |
