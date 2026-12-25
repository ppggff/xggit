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
| 宿主 | `app` | 持有应用、仓库、页面状态，注册并执行命令，管理任务，把状态投影给组件 |
| Git 读取 | `gitread` | 通过已绑定的执行环境只读访问本地或 SSH 仓库 |
| 读取准备 | `historyread`、`detailread`、`searchread`、`blameread`、`sourceread`、`workingcommentread` | 把 Git 数据整理成页面、CLI 或评论需要的结果，不依赖 `app` |
| 命令内核 | `cmdkernel` | 命令的执行、任务、守卫、提交和回执，只在 UI 线程上修改 |
| 命令执行 | `cmdexec` | 一次命令执行携带的内容：参数、准备好的目标、任务槽、任务和结果。只依赖 `cmdkernel` 和 `gitread` |
| 显示值 | `*view`、`historyrow`、`pathlabel` | 与宿主状态分离的显示数据。`pathlabel` 把同名文件区分开，并把过长的名称截成可缩短的头和保留的尾 |
| 原生组件 | `*ui`、`stdwidgets`、`stdreader`、`viewui` | 绘制、布局和临时手势，向宿主报告用户意图 |
| 语义动作 | `historycommand`、`filetreecommand`、`navigationcommand`、`searchcommand`、`keyboardcommand` | 组件可以提出的有限动作，由宿主解析成稳定命令 |
| 阅读计算 | `filereading`、`diffreading`、`readingcontrol`、`patchread`、`graph`、`fuzzymatch` | 查找、折叠、补丁解析、提交图和候选排序 |
| 阅读目标 | `readtarget` | 一次改动阅读看的是哪个比较、哪个范围、哪个文件和哪一侧。是可以直接比较的值，页面、访问记录、读取计划和文件选择共用，并由它生成文件列表与正文的读取请求 |
| 页面显示选项 | `filelist` | 文件列表的过滤、范围、形态和排序，是不可变的值，负责修改规则、存档分组和公开描述，不依赖 `app` |
| 页面部件状态 | `blamestate`、`readwait`、`historyread.Draft` | 页面某一部分的状态和内容。字段私有，只能经方法修改。只存值，不读仓库，不启动任务。`readwait` 判断哪次读取可以换上内容，`Draft` 是历史和代码搜索的输入框内容 |
| 连接的窗口 | `connectionform`、`connectionview`、`connectionui` | SSH 地址和共享配置的草稿、怎样校验、两个窗口都有的控件，以及显示值和绘制。SSH 窗口、仓库管理和起始页共用，不依赖 `app` |
| 颜色与字体 | `colors`、`typeface` | `colors` 有内置主题、每个可改的颜色角色及其默认值，以及正在使用的调色板 `Palette`：它由一个主题算出，不可变，绘制代码按含义向它要颜色。`typeface` 是界面各区域的字体设置。不依赖 `app` |
| 主题编辑 | `themeedit`、`themeview`、`themeui` | 编辑一步的规则和主题文件的格式，以及编辑窗口的显示值和绘制 |
| 作者头像 | `avatar` | 头像的设置项和取值规则；在后台读取本地图片或下载头像并缓存，只向宿主交付解码后的图片 |
| 应用设置 | `preferences` | 设置的内容、每项的范围和默认值，以及设置窗口里编辑的表单 `Form`。`Values.Known` 把旧版或手改过的值归到认识的范围。不依赖 `app` |
| 书签 | `bookmark` | 收藏和最近访问共用的一条：种类、目标、路径和显示名称。显示名称不参与比较 |
| 页面类型 | `pagekind` | 页面有哪几种，以及每种的主列表、名称、图标、标题前缀、分隔条范围等固定特征，写成一张表。类型的文字值进入存档和回执，不能改 |
| 预览 | `previewresource`、`previewexec`、`previewrender` | 组件侧的请求协议、执行归属和离屏渲染 |
| 本机连接 | `automation`、`address`、`agentguide` | 连接与请求校验、对象地址、离线指南 |
| 存储 | `sessionstate`、`collaboration`、`repocatalog`、`commanddefs`、`operation`、`diagnostic` | 各自管理一类持久数据，见[存储位置](#存储位置) |
| 文件原语 | `durablefile`、`filelock`、`exportfile` | 可靠写入和文件锁。`exportfile` 先在目标旁边写完整个文件再放到位，中途失败或取消不留文件 |
| 更新与进程 | `updatecheck`、`updatecontrol`、`selfupdate`、`updateexec`、`appexec`、`buildinfo` | 检查计划、更新的检查、安装过程与恢复工具定位、更新事务与恢复、更新执行能力、应用进程、构建信息 |
| 测试宿主 | `featuretest` | 功能包的直接测试用它执行命令，不创建 `App`。结构检查禁止产品代码导入 |
| 源码检查 | `commandaudit`、`appsource`、`structure` | 静态检查命令入口、写入权限、包边界和共享字段的归属，不参与应用运行 |

每种页面能做什么（何时算打开完成、怎样描述和找回、怎样画、刷新和恢复读什么）由 `app` 的 `behaviorOf` 给出，这是唯一按页面类型分派的地方。其他代码查表，或者只判断「是不是某一种」。功能搬出后，它那一行仍指向 `app` 的薄函数，由它们把页面里的值交给功能包判断和显示。门禁拒绝用文字写类型、在表外对类型写 `switch`（包括先转成别的类型）、另建一张以类型为键的表，以及绕过表直接调用刷新、恢复和重建的函数。

`app` 正在按功能拆成 `internal/feature/` 下的独立包。[files.txt](../internal/structure/files.txt) 列出每个文件归哪个功能、是否还要搬走，[fields.txt](../internal/structure/fields.txt) 列出 `App`、`page`、`session` 每个字段的归属、类别和对应的存档字段。

已搬出的功能状态写成不可变的值：字段不导出，修改用 `With…` 方法返回新值，map 在出入时复制；作者邮箱表每帧都要交给绘制代码，所以不复制，只整张替换、只读共享。`app` 在命令提交时把新值装进页面；窗口自己的提示，例如关于窗口的失败原因，由处理界面动作的代码在命令返回后写入。目前有 `feature/sidebar`（侧栏的过滤、范围、排序、展开与选中，以及 `sidebar.configure`）、`feature/favorites`（收藏的增减和排列）、`feature/search`（目前只有搜索记录）、`feature/about`（关于窗口的状态、显示模型和链接命令，窗口的挂载还在 `app`）、`feature/tag`（标签页）、`feature/external`（察觉仓库在应用之外的改动）、`feature/avatars`（作者查询和配色）、`feature/updates`（检查、安装、取消、恢复工具和健康确认）、`feature/restart`（重启应用）、`feature/logs`（诊断控制台）和 `feature/connections`（本地 Git、SSH 服务器和共享配置），其余见下文各节。

`external` 和 `avatars` 没有命令，只有不可变的状态和它的规则。`external.Repository` 记着上次看到的内容、下次何时检查和失败次数，检查结果经 `Observed` 变成新的状态和一个 `Change`，说明引用或工作区有没有变；`app` 据此给页面做标记，并在合适的时候刷新。窗口是否在前台是另一个值 `external.Window`，每次来去都换一代，旧一代的结果不再安装。`avatars.Authors` 是页面已知的作者，查询由它的 `Next` 决定，图片的下载和缓存仍归 `avatar`。原生的焦点事件、定时器和任务槽留在 `app` 的 `external_host.go`、`external_pages.go` 和 `avatars_host.go`。

`feature/tag` 是第一个完整搬出的功能，其余功能照它的分法：

- 功能包里有状态、读到的内容、命令和显示模型，各占一个文件，另有不创建 `App` 的直接测试。它需要应用做的事写成 `Host`：找页面、建页面、在一份回执里打开页面、启动读取、记入最近。
- `app` 里剩三个文件。`tag_pages.go` 实现 `Host`，并接上侧栏：从侧栏打开标签时，侧栏光标的改动由它追加到同一份回执，标签包不知道侧栏。`tag_read_result.go` 把标签的读取接到共用的 `pageRead`。`tag_host.go` 把显示模型交给原生组件，核对组件的报告。
- 页面仍持有 `tag.State` 和 `tag.Content` 两个值。对象标识是各种页面共用的 `sourceRev`，所以标签的目标由两者合成（`shownTag`）。标签页从创建起只对应一个目标，不会等待另一个，因此不需要 `readwait`。

其余小包的职责见各自的包注释。`app` 仍是最大的包。

命令内核在 `cmdkernel`：执行和任务的登记与结算、目标守卫、提交时的核对、回执，以及取消策略。它不依赖 `app`，也不认识按钮、页面和任务槽，这些由 `app` 接上。`cmdexec` 在它之上一层，放一次执行（`Execution`）、它的任务（`Task`）、任务所在的槽（`Slot`）、参数（`Args`）和结果（`Result`），同样不认识任何功能，功能包和 `app` 都可以使用它。启动任务、安装结果和发布仍由 `app` 完成。`Args` 是现有命令共用的参数表，功能包里的命令声明自己的参数类型。回执的目标只有各功能共用的字段（归属、路径、版本、提交等），另有三个只由历史选择填写的字段，因为每份回执都会输出其中的 `selectionCount`，为保持格式留下，各功能报告的事实由功能自己登记：`cmdkernel.NewFact` 给出事实的类型、JSON 名字和位置，`xFact.In(target)` 读取，`xFact.Of(v)` 写入。名字和位置属于对外格式，登记后不能改。内核不依赖任何功能的包。

功能包在 `internal/feature` 之上编写，这个包规定三件事：

- **应用服务。** `feature.Host` 是每个功能都能用的接口：是否正在关闭、运行标识、翻译和界面状态令牌。功能需要更多时，在自己的包里写一个包含它的小接口，例如 `about.Host`。接口不出现 `App`、`page` 和 `session`，由 `app` 的适配器实现。
- **命令。** 功能用 `feature.NewCommand` 声明命令，一处写明定义和准备函数。参数由功能自己的类型解码。命令用 `Needs` 声明需要打开的仓库或页面，由 `app` 先核对。只有这样的命令才用 `repository` 和 `page` 参数指明目标，其他命令可以拿这两个名字表示别的意思，如日志的仓库条件。可用条件是功能的 `Rule`，几条命令可以共用一条，询问时能看到命令标识和已填的参数原文。菜单和命令表单总会询问；规则可以声明 `Windowless`，表示后台命令不一定需要窗口，由规则自己判断。执行时，只有 `Admission` 按前台判断的命令才询问，已指明目标或声明为自行解析目标的命令由准备函数判断。登记时只记录定义，接口在询问或准备时传入，对应命令指明的仓库和页面，没有指明时是前台的。准备得到一个 `Intent`，命令被接受时调用一次它的 `Start`，给出回执目标、守卫、读取所用的连接和结束时要放手的东西，交给内核后沿用同一条执行路径，没有第二套分派。需要仓库的命令会取消正在进行的撤销，不需要仓库的不会。要在后台读取的命令，`Intent` 还得实现 `feature.Reader`，说明结果此时仍属于谁；没有实现的登记后台任务会明确失败。把文字写到剪贴板、把内容写成文件是各功能共用的两种结果，分别用 `feature.NewCopy` 和 `feature.NewExport` 声明：功能只交出冻结好的内容，写剪贴板、选路径、写临时文件和替换仍由 `app` 完成，回执也相同。
- **存档。** `feature.NewPart` 写明功能的保存形式和恢复函数。保存形式的字段就是它在工作区存档某个记录里拥有的字段，一个字段只能有一个归属，由测试核对名称、JSON 形状和恢复后不丢失。`Part` 目前只用于声明和这项核对，实际的保存与恢复仍由 `app` 里拼装页面存档的代码调用功能的 `Save` 和 `Restore`。存档格式仍由 `workspacesnapshot` 定义。

命令的 `Intent` 可以实现 `feature.Transient`，说明这一次不进操作历史。设置窗口里的搜索用它，输入的文字因此不会留在记录里。

只回答、不改动的命令用 `feature.NewQuery` 声明，状态和结果合同是固定的，不留记录和回执。一个功能要另一个功能在同一次执行里做一步时，用 `feature.NewStep` 包住对方的 `Intent`：开始前的失败先返回，对方读取的归属仍由它自己的 `TaskGuard` 说明。

每个功能用一个 `Feature()` 列出它的命令、状态合同和存档部分，`app` 只在 `internal/app/features.go` 的 `registeredFeatures` 里接入。功能包不导入 `app` 和别的功能。

功能的状态和读到的内容只能是数据：`State` 以及引擎直接持有的结构，字段不公开，里面也不能有回调、接口、通道或可写的服务。引擎可以持有任务槽和组件，但不能留下 `Host`，它只属于当前这条命令。`app` 要换引擎的 `State` 时，只能从原来的状态经它自己的方法得到新值。替功能保存设置的函数先写文件，把安装作为结果返回，由功能放进命令的提交里。命令门禁按类型核对。

更新、重启、日志和连接是有后台任务的功能。命令的 `Apply` 会拿到执行对象，但只能检查它是否仍有效、要求影响和提交改动，读写其余内容会被门禁拒绝。`feature.Answer` 是一份回执的写入口，`feature.Work` 是要在后台做的一段工作，写明名称以及取消后怎样结算：只读的工作丢弃结果，可能已经改动磁盘的工作按实际结果结算。工作要运行 Git 时还带上所用的 `gitread.Binding`，它按这个绑定执行，活动列表和日志显示对应的服务器。这类工作由功能指定自己的任务槽，经 `app` 的 `runWork` 启动，它用命令自己的 `TaskGuard` 核对结果仍属于谁。重启要活过应用关闭，不占任务槽，由 `restartTask` 直接向内核登记任务。

`feature/updates` 的 `Engine` 是一次运行里更新功能的全部内容：窗口与安装记录是不可变的 `State`，另有任务槽、检查计划和 `updatecontrol` 的两个控制器。`updatecontrol` 仍负责检查、安装和恢复工具各一步的次序，它要的适配器在功能包里。检查和安装共用一个槽，恢复工具单用一个。启动后的健康确认是 `Confirmation`，不是命令，也不保存。

`feature/restart` 的 `Controller` 持有唯一的重启，并就地记录它进行到哪一步，因为同一次执行要贯穿整个关闭过程，没有可供替换的状态值。重启跨过应用关闭：命令先保存工作区和设置，再请求退出，关闭过程依次调用 `Closable`、`Saved`、`Shutdown` 和 `HandedOver`，事件循环结束后才创建新进程，每一步都写进同一份回执。能退出和启动进程的 `Authority` 只在启动时由 `native_process_host.go` 交给它。

更新窗口是否打开仍由 `app` 的工作区存档统一保存和恢复，与其他窗口一起处理，更新功能没有自己的存档部分。

`app` 里剩下的是 `updates_pages.go`、`updates_host.go`、`restart_pages.go`、`native_process_host.go` 和共用的 `feature_work.go`。

`feature/logs` 的 `Engine` 是诊断控制台的全部内容，分三部分：

- **选择。** 不可变的 `State` 是用户选的条件、打开的记录、换行和阅读位置，存进工作区存档。
- **读到的内容。** 一次读取得到的列表整份替换。打开的记录是一份拷贝，列表刷新不影响它。筛选结果和各分区的文字由前两者算出，不保存。
- **读取。** 命令的读取和清理用一个任务槽，跟随新记录用另一个。跟随由 `watch` 持有，随它所属的那次打开结束；恢复窗口时直接读取，不产生命令。

清理分三步：后台准备要删的文件，期间日志写入等待；在应用的主流程里提交；再读一遍剩下的记录。准备好的改动经一次性的交接传回，命令先结束时立即归还，日志写入继续。控制台收到的界面事件先核对画面、记录和正文是否还是原来那份，再变成稳定命令。日志存储、筛选条件的规则和绘制仍在 `diagnostic`、`logconsole`、`logview` 和 `logui`。

`app` 里剩下 `logs_pages.go`（接口实现、命令在表里的位置）、`logs_host.go`（挂载和报告的处理），以及长时间运行测试用的 `log_soak_native.go` 和 `log_soak_stub.go`。在正文里查找、打开日志设置和返回操作历史这五条命令归阅读器、设置和操作历史，没有搬。

`feature/connections` 决定怎样运行 Git，分三部分：

- **本地 Git。** 探测一个程序，或者探测成功后写入设置，再让仓库目录里的默认执行配置跟上。三步各有自己的回执，后一步失败时保留前一步。保存整个设置窗口的 `settings.apply` 仍是设置的命令，由 `app` 说明要保存什么，换了 Git 程序时先走同样的探测（`ApplySettings`）。
- **SSH 服务器。** SSH 窗口的表单和测试。命令属于发起它的窗口，窗口关闭或草稿变化后结果作废，命令行发起的不受窗口影响。成功打开过的服务器由 `Remember` 写入设置。
- **共享配置。** 连接和执行配置先逐个验证，全部成功才按版本号写入仓库目录。验证占用仓库目录的任务槽，一次只有一项。

`Engine` 持有不可变的 `State`、本地和 SSH 两个任务槽，以及正在运行的命令。每次提交后 `Retire` 结束目标已经变化的命令。状态里的服务器和程序只留标识字段，不带连接对象。设置和仓库目录不归它，经 `Host` 里的 `Settings` 和 `Catalog` 两个小接口读写：接口负责写文件并返回安装函数，安装在命令的提交里进行。

`app` 里剩下 `connections_pages.go` 和 `connection_host.go`。前者实现 `Host`，并在 SSH 仓库打开后依次等页面可读、保存服务器、关闭窗口，这三步属于打开仓库的命令。后者挂载 SSH 窗口、仓库管理和起始页，三者的报告经同一个函数核对，再由各自的窗口说明控件对应哪条命令。`catalog_profiles.go` 和 `settings_apply.go` 是仓库目录和设置给它的接口实现。前者随仓库目录一起搬，后者连接两个功能，留在 `app`。打开 SSH 仓库本身归仓库的打开流程，没有搬。

`feature/browse` 是选文件夹的窗口：从本机或一台服务器里找一个文件夹，把它作为仓库打开，或者填进仓库管理正在编辑的草稿。只有 `repo.browse` 一条命令，换来源、输地址、过滤、排序、选择和进入都是它的模式。

- **两份数据分开。** `State` 是用户的选择：来源、地址、过滤、选中的文件夹、排序和等着填的草稿。`listing` 是读到的文件夹。换文件夹时旧列表和旧选择留到新列表读完；读取失败时不变。能不能打开、打开哪个文件夹每次从两者算出，不保存。
- **打开由别的命令做。** 窗口只说明要打开的命令和参数（`Opening`），`repo.open` 和 `repo.ssh.open` 在准备时用 `Validate` 核对这些参数仍是窗口显示的，提交时用 `HandOver` 关闭窗口。
- **填草稿。** 窗口记住打开时草稿的标识和版本，草稿变了就不能再填。填写和手工编辑走同一个函数，和关闭窗口在同一条命令里提交。
- **路径历史属于应用设置。** 列表显示之后才写设置文件，写成功后再在提交里换上；写失败时保留已显示的文件夹和原来的历史。

它与主题导入共用 `App` 的选择任务槽，两者不会同时进行。`app` 里剩下 `browse_pages.go`（接口实现、打开与关闭的协调）和 `browse_host.go`（窗口挂载和报告），`catalog_folders.go` 是仓库目录给它的接口实现，随目录一起搬。

`feature/theme` 是主题编辑器，也管选用、保存、删除、导入和导出主题，共 17 条命令。

- **状态。** `State` 是正在编辑的草稿、分组和筛选，加上输入框的代次、滚动位置和上一次被拒绝的原因。编辑一步的规则在 `themeedit`：`Prepare` 由当前的值算出下一份草稿、要用的主题和要存的主题，命令在提交时一起换上。要写设置时先写文件，失败则都不变。
- **调色板是算出来的。** `State.Palette` 由「正在预览的草稿」或「设置里选中的主题」得到 `colors.Palette`，草稿、设置或系统外观变化后由 `app` 的 `refreshTheme` 重算，这是唯一写它的地方。编辑窗口自己的控件固定用内置配色，草稿把颜色改得看不清时也能操作。
- **设置窗口。** 编辑器盖住设置窗口，关闭后回到它。设置里还没应用的主题选择归设置，编辑器经 `Settings` 接口读写。
- **导入。** 选文件和读文件在后台，期间编辑器或设置变了就作废。导入的主题先成为草稿，保存后才进入设置。

`app` 里剩下 `theme_pages.go`（接口实现和重算调色板）和 `theme_host.go`（窗口挂载和报告）。主题列表由 `theme.List` 给出，设置、标题栏菜单和 `ui.state` 共用。

`feature/settings` 是设置窗口，加上直接改设置的三条命令：界面缩放、活动动画和标题栏快捷入口数。

- **草稿是一份完整的表单。** `State` 保存 `preferences.Form`、数字框里输入的原文、所在的分类、搜索和滚动位置。`settings.edit` 在副本上改完再装上，不写设置文件。数字没输完时原文留着，表单里仍是上一个有效值。
- **标识。** `Token` 由运行、会话、分类和表单内容得到，命令和按钮都带着它。一次绘制里先报告输入、再报告点击时，后一个动作按前一个留下的标识核对，所以刚输入的程序路径可以马上探测。
- **窗口的内容由功能给出。** `Engine.Window` 由表单和 `app` 给的几项情况（主题列表、更新状态、Git 程序、CLI 连接）算出全部字段和选项。`Check`、`Fits` 和 `Order` 核对组件的报告，并说明每个控件对应哪条命令。
- **保存。** 立即生效的三条命令先写文件，把安装放进命令的提交里。整张表单的 `settings.apply` 可能要先探测新的 Git 程序，由 `feature/connections` 执行，这里只用 `Ready` 核对表单能不能保存。
- **标题栏的快捷入口。** 哪些命令可以放上去、按使用次数怎样排、次数怎样累加，由 `toolbar.go` 决定。`app` 看到打开窗口的回执后调用 `Learn` 并保存。

`app` 里剩下 `settings_pages.go`（接口实现）、`settings_host.go`（窗口挂载和报告）、`settings_apply.go`（交给连接功能的表单）、`toolbar_use.go`（看回执累计次数）和 `interface_zoom.go`（「视图」菜单）。打开和关闭窗口还要处理其他面板，仍在 `app` 的面板协调里。设置文件里除 `preferences.Values` 以外的部分（收藏、搜索记录、主题、服务器等）归各自的功能。

收藏、搜索记录和侧栏设置各按仓库或页面保存，命令分在 `feature/favorites`、`feature/search` 和 `feature/sidebar`。三个包互不导入，做法相同：准备时在副本上算一遍，参数不合适就拒绝；执行时先核对仓库或页面还在，再按那时的内容重算，因为命令开始前可能刚停下一次撤销。没有变化就不产生回执。

- **应用侧。** `repository_host.go` 说明命令指向的仓库能不能改、现在是不是原来那一个，三个 `*_host.go` 各自读写自己的内容。声明 `StateRepositoryPreferences` 的命令只停下目标仓库正在进行的撤销读取。
- **先写文件再显示。** `Save` 写完文件，返回一个把新内容装上的函数，功能包只在提交回执的那一刻调用它，门禁检查这一点。收藏同时改设置和工作区两个文件，由 `paired_preferences.go` 写成一对，撤销也用它。
- **收藏的顺序。** 移动以侧栏当前显示的顺序为起点，没有显示的收藏留在原位，之后侧栏改用自定义顺序。`Host.Listed` 给出显示的顺序和侧栏前后的摘要，收藏包不知道侧栏怎样排序。
- **侧栏的分组和顺序。** 哪些分组能选哪些顺序、没有单独设置时跟随什么，都在 `feature/sidebar`，菜单、命令面板和 `ui.state` 共用。存档里仍是原来的中文名称，命令用固定的英文标识。

`feature/keyboard` 负责把焦点移到某个区域（只有 `ui.focus` 一条命令），以及整个窗口都有效的快捷键。

- **哪里能获得焦点。** `app` 用 `Place` 描述眼前的情形：有没有面板盖住、是哪种页面、有哪些列表和正文。`Place.Key` 由它得到某个区域对应的组件，或者不能聚焦的原因。命令、`ui.state` 和快捷键都问它，区域的名称、顺序和显示的快捷键写在一张表里，注册用的组合键另有一张表，由测试核对两者一致。
- **请求与执行分开。** 命令只发布一个请求和让目标可见的布局，焦点在下一次绘制时由窗口移动。`State` 是最近一次请求。目标换了内容、被盖住或已经不在，请求就作废；窗口按请求的序号和身份报告结果，对不上的报告不起作用。重启后恢复焦点直接交给窗口，不算请求。
- **快捷键。** `Shortcuts` 列出此刻有用的组合键、对应的命令和参数，以及它们依赖什么。按下时先由 `Shortcut.Current` 核对依赖的东西没变，再提交那条命令。用户给自己的命令设的组合键由 `ParseChord` 检查，命令本身仍归组合命令。

`app` 里剩下 `keyboard_pages.go`（描述眼前的情形、保存和发布布局）和 `keyboard_host.go`（登记组件和快捷键、把窗口的报告交给状态）。

`feature/operations` 是操作历史窗口：列出做过的操作和它们的任务，按文字、仓库和结果筛选，展开一条看前后状态、实际收据和关联日志。

- **记录不在这里。** 记录由 `internal/operation` 的 `Store` 保存和写盘，执行命令时写入。`Engine` 只在 Store 的版本变了时复制一份来显示，自己拥有的是 `State`：窗口、筛选条件、展开的记录和阅读位置。
- **显示的列表有一个标识。** `Token` 由运行、窗口、Store 版本和筛选条件得到。命令和按钮带着它，列表变了就拒绝，不会作用到另一条记录。清空还要求先打开确认菜单。
- **查询和命令分开。** `operations.receipts` 用 `feature.NewQuery` 声明，只回答不留记录，门禁限定它只能调用列出的几个读取方法。
- **请别的功能做一步。** 看关联日志由日志功能准备（`feature.Step`），在同一次执行里打开诊断控制台并读取。操作历史不导入日志包，由 `app` 接上。

`app` 里剩下 `operations_pages.go`（接口实现）、`operations_host.go`（挂载，以及撤销和重做两个按钮），还有 `operation_snapshot.go`（把仓库和页面的状态写进记录）和 `operation_inspection.go`（把记录里的命令作为表单打开）。

`feature/activity` 是标题栏的活动按钮和面板：正在运行的任务、最近浏览的地方和更新进度。它自己只保存面板开没开。任务由 `app` 每次现查，功能给出标题、图标和取舍；最近浏览的候选核对归快速跳转，仍在 `app`（`activity_recents.go`）；更新的一行文字由 `feature/updates` 的 `Engine.Line` 给出。按钮按下时先核对面板、仓库和任务还是绘制时的那个，再提交一条命令。

`feature/export` 把页面上的内容存成文件：搜索结果、提交列表、Diff 和 Patch。别的功能要存文件时（主题、诊断日志）只交出 `feature.Export`，说明文件名、内容怎样写和用哪个读取绑定，由这里问位置、写入并放到位。

- **准备时就定下来。** `app` 用 `Source` 描述命令指定的那一页，行和正文都是副本，之后页面怎么变都不影响文件。历史没有读完时，由后台按原来的查询读完整个列表。
- **放到位和回执在同一处。** 后台写好的文件经 `exportfile.Handoff` 交回 UI 线程，在那里放到位并发布 `file.exported`。取消也在 UI 线程上，所以已经换掉文件的命令不会以「已取消」结束。
- **Diff 和 Patch 的页面。** `Artifact` 是定下来的两个版本，能不能带上提交说明由它判断。页面本身仍在 `app` 的 `artifact_pages.go`，正文走共用的读取。

`feature/versions` 是「选择版本文件」窗口：输入一个版本，列出其中的文件，筛选后打开某个文件的历史或 Blame。

- **窗口只有一个，属于打开它的仓库。** `State` 记着仓库的编号和来源。仓库不在前台、来源换了或已经关闭，命令就不能执行；让它离开的那条命令在自己的回执里关闭窗口（`Engine.Follow`）。
- **改动先算好再装上。** 每条命令由 `prepare` 在副本上算出下一个状态，以及随之要做的事（停止读取、列表回到开头、显示选中行、聚焦），发布时一起生效。这期间的滚动不会被还原。
- **读取期间可以继续筛选。** 读取只对应版本、仓库和页面。文件到达时用当时的筛选和选择，换了版本或关了窗口就作废。
- **打开文件由 `app` 做。** 打开会建页面，所以 `navigation.files.activate` 留在 `app`（`fixed_file_commands.go`）。功能包给出选中的文件（`Choice`）、核对它是否还有效，并给出关闭窗口的改动，与打开页面在同一次发布里生效。
- **只对前台仓库的命令。** 命令定义里的 `FrontOnly` 表示它不按参数另选仓库，只核对参数是不是前台那个，历史记录里也不写归属。

`app` 里剩下 `versions_pages.go`（接口实现）和 `versions_host.go`（挂载、逐个执行控件的请求，以及保存和恢复）。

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

1. **定义**。`buildCommandDefinitions`（`internal/app/ui_commands.go`）汇总各领域的命令定义，包括参数、准入方式、状态合同、结果合同和撤销方式。处理器标识在 `command_registry.go` 声明，对应 `buildFormalCommandRoutes`（`internal/app/command_routes.go`）中的一条路由，没有兜底执行器。
2. **准入**。`executeUICommand`（`internal/app/ui_command_execution.go`）依次核对协议版本、命令、期望的状态令牌、参数和可用性。拒绝时返回错误码，不开始执行。查询在这里直接返回，不建立执行。
3. **准备与执行**。`prepare` 把参数解析为具体目标，`start` 用该目标建立带身份的执行，`apply` 应用改动或启动读取。
4. **任务**。`runTask`（`internal/app/app.go`）替换同一任务槽中的旧任务，固定 Git 绑定，在后台读取。`completeTask` 回到 UI 线程，按任务代次和目标守卫丢弃过期结果。取消策略有两种：读取被取消后丢弃结果，事务类任务以实际返回的结果为准。
5. **发布**。`Commit`（`internal/cmdkernel/execution.go`）核对来源、仓库、工作树、页面实例和请求代次，以及效果是否在结果合同内，再一次性替换状态并留下回执。

命令的参数有两种写法。多数命令共用 `cmdexec.Args`。较新的命令用 `requestCommandRoute`（`internal/app/command_domain_route.go`）声明自己的请求类型，注册时核对它与公开参数是否一致。`cmdexec.Execution` 不写死任何功能：准备好的目标放在 `Intent`，执行过程中由协调代码附加的值（操作记录、面板协调、撤销和导航投影等）按类型各存一份。每个功能在自己的类型旁提供一个取值函数，例如 `lifecycleOf(e)`，除读取外不做别的事，附加和取下只允许在登记过的几处。需要后台读取的目标可以实现 `guardedIntent`。读取结果用 `executionResult`，它在通用结果上补充组合命令的进度。页面经任务可以引用到执行，因此附加在执行上的值和组合命令的运行记录都不引用 `App`。

用户自定义的组合命令逐步调用同一入口，每一步有自己的执行身份。恢复工作区只安装保存的状态，不重放命令。

CLI 请求先由 `automation` 校验，再由 `App.queryAutomation` 分发。读取可变状态的部分切回 UI 线程，Git 读取使用独立的查询快照。

当前全部命令见自动生成的[命令合同](command-contracts.md)。入口、分派和写入位置由 `internal/commandaudit` 检查，人工审查的原因保存在 `reviews.json`。规则适用于 `app`、`internal/cmdkernel`、`internal/cmdexec` 和 `internal/feature/` 下的功能包，范围由 `appsource.Owns` 决定。

## 状态归属

| 归属 | 主要类型 | 内容 | 保存位置 |
| --- | --- | --- | --- |
| 应用设置 | `prefs` | 主题、字体、布局、语言、历史上限等。收藏、最近访问和搜索记录也在这里，按仓库分组 | `settings.json` |
| 仓库 | `session` | Git 仓库、引用、工作树、打开的页面、访问轨迹、撤销记录 | 可恢复部分写入工作区快照 |
| 页面 | `page` | 查询条件、列表、选择、面板布局和各任务槽 | 可恢复部分写入工作区快照 |
| 当前文件 | `page` 内的 `pageState` 和正文内容 | 阅读目标、提交、文件和版本、侧别、显示方式；正文和位置另存 | 目标和位置随页面保存，正文重新读取 |
| 运行时 | `cmdexec.Slot`、`cmdexec.Execution`、各 `*Mount` | 任务、命令执行、组件挂载和令牌 | 不保存。组合命令的运行记录和命令面板的表单例外，随工作区快照保存，恢复后不续跑 |

页面是哪一页、读什么、停在哪个提交和文件，合成 `pageState` 一个值。改动写成 `p.pageState = p.withMode(1).withSide(0)`，每个 `with…` 返回改过的副本，页面只整体换上新值。读取、回执和保留在屏幕上的旧详情拿到的状态因此不会随页面改变。`internal/structure` 按编译后的类型检查：不能就地改它的字段、取它的地址或丢掉 `with…` 的结果，方法内也不能改与原值共用的切片、映射和指针内容。先把切片赋给另一个变量再改的写法检查不到，要靠审查。其他字段属于各个功能，在功能搬出时改成同样的写法。

文件列表的显示选项是 `page.fileOptions` 一个值（`filelist.Options`）。命令准备好 `filelist.Change`，发布时应用到当前选项得到新值，回执的前后描述和安装使用同一对值。状态令牌直接包含该值，它的 JSON 编码必须覆盖每个字段。存档仍使用原来的平铺字段名。

历史条件分三处，各有一个归属：

| 含义 | 位置 | 何时改变 |
| --- | --- | --- |
| 正在输入 | `page.draft`（`historyread.Draft`）：文字、类型、正则、正在替换的条件序号、路径和日期输入 | 输入、提交、点选条件、撤销和恢复 |
| 已提交、正在读 | 读取计划中的查询和 `page.requestedQuery` | 每次读取开始时 |
| 已生效 | `page.query` 与 `page.appliedFilter`，描述当前列表 | 只在读取成功、安装已有结果或恢复存档时 |

改条件的命令用 `conditionBase` 取得基础查询，加上本次改动算出完整查询，再交给 `readHistoryQuery`。基础是已生效的查询。页面上一次读取还没完成而这次要取代它时，基础是那次读取的查询，这样连续修改不会丢掉前一步。读取不看输入框。排序和范围修改同样从这个基础出发，刷新只重读已生效的查询。失败和取消留下 `failedQuery` 供重试，不改已生效的查询。

条件序号属于选定它的那次查询。已生效的搜索一变，`installHistoryRange` 就经 `Draft.Follow` 结束替换。搜索被删除时，输入框若仍显示它就清空，读取开始后输入的文字保留。撤销经 `Draft.Restore` 处理：搜索没变时不动输入框；搜索变化时，输入框为空或仍显示原来的搜索就换成恢复的搜索，否则保留文字。能否撤销只看已生效的条件和引用范围。

引用范围也分选择和已生效两份：`page.included`、`hidden`、`referenceMode` 是侧栏的选择，`appliedFilter` 是当前列表的范围。`history.scope` 先改选择再读取，失败或取消后选择保留。修改条件和排序用 `scopeBase` 取得范围，它与 `conditionBase` 对应：正在读的范围被取代时沿用，没有生效的选择不带入。撤销的核对、记录和回执都取 `appliedFilter`。

存档仍按原字段名写出路径、日期和条件列表，值取自 `page.query`。旧版本可能存有输入过但没有生效的路径或日期，恢复时放进输入框，不自动提交。标签页的名称在页面自己的 `tag.State` 里，与对象标识一起认定目标。存档仍把它写在搜索文字里，格式不变：标签页保存时写的是标签名，不是输入框当时的文字。

Blame 页的状态和内容是一个值 `page.blame`（`blamestate.State`），分「已显示」和「等待中」两格。已显示的目标与内容成对替换，等待中只有目标和读取它的任务代次。打开、刷新和重启恢复都由 `beginBlameRead` 启动，由 `publishBlameResult` 发布，成功后整体换上，失败或取消只丢掉等待格。还没有显示过内容时保留目标，供存档和重试使用，但不自动重读。滚动位置由组件报告，`State` 单独保存，读取新内容时沿用。

`blamestate` 负责选中行的查找、分组跳转、滚动请求和文档行的生成。文件路径和版本由页面给出，因为首次读取完成前就要显示。`app` 负责任务、准入、提交、存档字段的对应关系和组件挂载。

需要判断页面是否在等待恢复时，用 `restorePending`、`restoreParked`、`restoreUnfinished` 等方法，写入存档用 `awaitRestore`，不直接读写槽位。

tag、Blame、代码搜索、搜索上下文和单独读文件这五种读取共用 `pageRead`（`page_read.go`）。它在准备时取定页面、任务槽和守卫，负责启动、核对页面和任务是否还是原来那一组、提交回执和放弃过期结果。每种读取只写自己的目标核对和安装内容。打开页面的命令可以换上自己的回执内容和守卫（`opened`、`live`），提交仍是同一处。历史、详情和页面恢复仍用各自的写法。

历史、Blame、tag、搜索和页面恢复的首次读取共用一个任务槽 `page.primaryJob`，同一页面上后启动的取代先启动的。各种读取只用它的代次判断结果是否过期，目标由自己的值核对。从 Blame 行打开提交时，历史定位只问来源（`blameOrigin`）是否仍显示在原页面上，不直接读 Blame 的内容。

其他页面有两个槽位，定义在 `page_slots.go`。它们只有「等待中」一格由 `slotWait` 管理，即一个目标加上与 Blame 共用的 `readwait.Wait`，已显示的内容仍在 `page` 原来的字段里，由各自唯一的安装函数替换。

| 槽位 | 任务 | 等待中的目标 | 已显示 |
| --- | --- | --- | --- |
| `page.primary` | `primaryJob` | 待恢复的存档，以及仓库身份是否已核对。存档重建的是历史列表或代码搜索结果。普通读取没有存档，条件记在 `requestedQuery` 或搜索输入 | 列表或匹配结果，以及 `primaryReady` |
| `page.detail` | `detailJob`，单独读文件和切换版本侧用 `fileJob` | 是否已选中新提交、请求的模式和版本侧、要打开的文件，以及在其中要回到的位置 | `detail.shown` 快照、详情字段与正文 |

详情依赖首层内容。首层换了选中目标时，用 `retargetDetail` 等方法放入新的详情目标，旧的详情读取随即不能再发布。目标没变时，正在进行的详情读取继续有效。读取由任务代次认领，任务启动后才登记，成功、失败、取消或结果被拒都会结束它。有存档目标时失败会保留目标，供保存和刷新重试，不自动重读。

三条规则例外：

- 搜索页在存档结果重建期间仍可用，新的搜索成功后取代存档，失败则保留存档。所以 `restoreUnfinished` 对搜索页不计这一阶段。
- 版本侧由 `fileJob` 读取，不占用 `detailJob` 的代次，靠目标中的指针判断结果是否仍属于当前请求。换了详情目标，请求随之撤下。
- 文件已读到但只显示提示时（例如过大未加载），要回到的位置留在槽位里供加载后使用。`placePending` 此时为假，页面不算在等待。

`internal/app/ui_state.go` 从这些状态生成公开的 `ui.state` 和状态令牌。

### 绘制与组件

`App.view` 每帧先调用 `beginWorkspaceFrame`，再绘制，最后调用 `endWorkspaceFrame`。宿主把状态投影成 `*view` 值交给 `*ui`。组件只保留焦点、滚动和手势等临时状态。七个阅读组件用 `readingMount` 记录当前挂载的页面，切页或隐藏时先取回阅读位置，再释放原生场景。

### 存储位置

状态目录依次取构建时固定的目录、`XGGIT_STATE_DIR`、构建默认目录，最后是系统用户配置目录下的 `xggit`。

| 路径 | 内容 | 负责的包 |
| --- | --- | --- |
| `settings.json` | 应用设置 | `app` |
| `avatars/` | 从网络取得的作者头像，文件名为哈希，可随时删除 | `avatar` |
| `workspace/session.json` | 工作区快照。平时由后台队列写入，关闭前和部分命令同步保存 | `sessionstate`，内容由 `app` 编码 |
| `workspace/window.json` | 窗口位置 | `app` |
| `catalog.json` | 仓库目录和访问配置 | `repocatalog` |
| `collaboration.json`、`collaboration/` | Todo、讨论和草稿 | `collaboration` |
| `commands/definitions.json` | 自定义命令 | `commanddefs` |
| `operations/` | 操作历史 | `operation` |
| `logs/` | 诊断日志 | `diagnostic` |
| `updates/` | 检查计划、安装事务和回退材料 | `updatecheck`、`selfupdate` |
| `automation/endpoint.json` | 本次运行的 CLI 连接信息 | `automation` |

## Git 读取

`gitread.Executor` 是可保存的执行配置，`gitread.Binding` 是由它生成的不可变运行时快照，包含命令执行方式和文件访问方式。任务通过 context 携带绑定，读取途中修改 Git 或 SSH 设置不影响已开始的任务。本地与 SSH 使用相同的上层读取接口。

Git 子进程正常退出后会读完全部输出。取消时等待 250 毫秒，仍未结束则关闭管道。

## 修改时从哪里开始

| 目标 | 起点 |
| --- | --- |
| 新增命令 | 功能已有自己的包时，写进它的 `Feature()`，并在 `ui_commands.go` 用 `featureDefinition` 放到列表中的位置。其他命令改 `ui_commands.go` 或对应领域文件的定义、`command_registry.go` 的处理器标识、`command_routes.go` 的路由、对应的 `*_commands.go`，再更新合同和审查记录 |
| 新增文件列表显示选项 | `filelist` 的值与修改规则、`workspacesnapshot` 的存档分组、`files_view_commands.go` 的请求与定义、`filetree_projection.go` 的控件，以及使用它的列表代码 |
| 新增组件 | `*view` 的显示值、`*ui` 的绘制、`app` 中的 `*_projection.go` 与 `*_host.go`。阅读组件的挂载使用 `readingMount` |
| 新增 Git 读取 | `gitread` 的命令，按需在 `*read` 整理结果，由 `app` 的任务安装 |
| 新增持久字段 | 先在[功能状态约定](feature-state-contract.md)确定归属，再改对应类型和恢复逻辑 |
| 新增 CLI 能力 | `cmd/xggitctl` 的语法、`automation` 的校验、`app` 中的 `cli_*.go` 或 `object*.go` |
