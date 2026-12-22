# 验证与已知问题

## Git 命令输出收尾的回归

2026-12-22，Go 1.27.3，基线 `2615694`。[实现边界](development-log.md#git-命令的输出收尾--2026-12-22)。

**原因复现。** 在 `87fc669` 上保持原有的 250 毫秒时限，反复暂停测试进程 300 毫秒，120 次中失败 1 次。当时 `git diff` 退出码为 0，上下文未取消，错误为 `WaitDelay expired before I/O complete`，特征与先前全量中的偶发失败一致。

**稳定用例。** [新用例](../internal/gitread/read_command_test.go)同时运行本机和 SSH 两条路径，覆盖读取方停顿、命令退出后仍有输出、取消后残留子进程占住管道、调用方在自己的管道上等待，以及复制错误与退出码。正常退出后的读取用例在旧实现上稳定失败。去掉调用方管道的取消兜底后，对应用例失败。SSH 路径使用本地脚本充当客户端。

**全量。** `internal/app` 的 2,010 个顶层用例中 1,964 个通过，46 个按环境条件跳过，零失败。`commandaudit` 的 137 个用例和其余包通过。同样的暂停方法重跑 240 次无失败，因原失败率低，只作旁证。命令审计、注册合同和 `go vet` 通过，`gitread` 另以 Linux 和 Windows 目标通过 `go vet`。

**未执行。** 没有连接真实 SSH 主机，没有在 Linux 或 Windows 上运行，没有构建 QA 包或做 macOS 原生验收。

## 更新检查计划拆分的回归

2026-12-22，Go 1.27.3，基线 `87fc669`。[实现边界](development-log.md#更新检查计划的包边界--2026-12-22)。

**隔离与真实 Git。** 最终代码的 `internal/app` 共 2,010 个顶层用例，分 8 个进程并行，1,964 个通过，46 个按环境条件跳过，零失败。`commandaudit` 的 137 个用例通过，其余包通过。新包用例覆盖存档重载与提醒去重、写盘失败后重试提醒、旧记录、等待时间、被替换或停用的定时器回调，以及清单受理前后的变化判断，并通过竞态检查。

**命令边界。** 逐项复核 12 个变化的审查项，新增 2 项审查移入新包的提醒去重和清单比较。命令审计、注册合同和 `go vet` 通过。

**偶发失败。** 首轮全量中 `TestCommandRecordBackgroundOpenSnapshotsActualRepository` 和 `TestCopyTargetsDiscoveryDoesNotChangeUIModelToken` 各失败一次，都发生在共用夹具读取提交详情时（`load-commit` 返回 `content-error`）。定向重复运行，新版 1,076 次中再失败 1 次，基线 1,508 次未出现。这条读取路径不调用新包。后续排查定位到 Git 命令的输出等待时限，见[后续修复](#git-命令输出收尾的回归)。

**未执行。** 本轮没有构建 QA 包，没有做 macOS 原生验收和真实更新源验证。

## 阅读组件挂载记录的回归

2026-12-22，Go 1.27.3，基线 `35d4d13`。[实现边界](development-log.md#阅读组件的挂载记录--2026-12-22)。

**隔离与真实 Git。** `internal/app` 的 2,010 个顶层用例按耗时分成 8 个进程并行，1,964 个通过，46 个按环境条件跳过，零失败。其余包（`commandaudit` 单独运行）81 个通过，25 个无测试文件。新增用例核对首次挂载、同页重绘、换页和帧末隐藏时保存与释放的次序。单进程运行整个包会超过 Go 默认的 10 分钟上限，需要设置 `-timeout` 或分片。

**命令边界。** 逐项复核 22 个审查项，其中 14 个只改字段写法，8 个改变装配或释放路径。反例覆盖绕过挂载记录直接释放、保存与释放函数配错、先释放后保存，以及文件树同页换场景时漏掉保存。命令审计、注册合同和 `go vet ./...` 通过。

**未执行。** 本轮没有构建 QA 包，没有做 macOS 原生验收和真实 SSH 验证。

## 筛选期间的跨入口验收

2026-12-21，Go 1.27.3。参见[状态合同](feature-state-contract.md#历史筛选进行中的编辑)和[准入复审](command-query-audit.md#筛选期间的准入差异)。

```sh
./scripts/go.sh test -count=3 -shuffle=on -run '^Test(CommandQuery|HistoryFilter|HistoryLocate|CLIHistory|ShellProgress|HistorySearch|CLIUIFind)' ./internal/app
./scripts/go.sh test ./internal/commandaudit
./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'
```

**隔离回归。** 修改前，定位和筛选各自从窗口、命令和协议编辑的六组对照均复现差异。CLI 对新令牌的编辑和过期令牌的拒绝都返回了 `view_not_ready`。修改后，三个包中选取的 123 个顶层测试随机顺序运行三次通过，另有 60 个顶层测试通过竞态检测。命令合同、边界审查、静态检查和模块校验通过。

**真实 Git。** 临时仓库保留主线程队列中的读取回调，核对新旧请求、执行次数、最终 OID 和匹配数。覆盖排序、翻页、两阶段刷新、冷恢复、无效正则的失败与重试、主动取消和中断恢复。拒绝的操作保留原任务和回执。

**macOS 原生。** QA 构建 802，四条临时提交，用本地 Git 包装脚本延迟一次历史读取。窗口将定位条件 OR 切到 AND，随包 CLI 读到变化并切回 OR。旧令牌被拒绝，原筛选完成后命中一条。另用两次 `--wait` 验证旧回执失效、新回执跟随新条件。窗口和 CLI 分别修改已显示的筛选，均替代在途请求并从两条变为零条。两个方向的取消和重试均通过。读取中退出后重开，原列表保留两条，显式重试后缩至一条。手动刷新时输入和连接词禁用，CLI 拒绝编辑，刷新后恢复两个命中。本轮未连接真实 SSH 仓库。

## 条件编辑与跨入口验收

2026-12-21，Go 1.27.3，接续下方的查找令牌改动。第五轮和第六轮合并验证。详见[最终复审](command-query-audit.md#历史条件编辑和最终复审)和[状态合同](feature-state-contract.md#历史条件编辑)。

```sh
./scripts/go.sh test -count=3 -shuffle=on -run '^Test(CommandQuery|CLI(UI|History|Locate|InvalidLocate|.*Find|.*View|.*Token)|Consistency|FileList|AppliedHistoryRange|ComparisonPolishPartialFind|History(Find|ListFind|Background|Locate|NativePrevious|FullScan|AppendKeeps|Filter|Selection.*Token|Logic|Expression|SlashAlias|SearchBar|ConditionLine|RetrySchedule)|CanceledLocate|InvalidLocate|TodoListFind|RepeatedEmptyLocate|ObjectFileList|HistorySelectionPaints|ReferenceScope.*Token|ExpandedCommitHighlights|ResultF3|ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)' ./cmd/xggitctl ./internal/app
./scripts/go.sh test ./internal/commandaudit
./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'
```

**修复前对照。** 用 Go 测试覆盖文件载入 `0c152c0` 的条件编辑、命令注册、适配和分派实现，保留本轮测试与查找令牌代码。三项回归均复现。把第二项 Other 改成 Second 后点击 OR，旧实现同时保留 Other 和 Second，条件从两项变成三项。输入框停在空的引用跳转时，点击已生效条件的连接词被要求先输入引用。另以六次普通操作固定六个各 3,000 字节的条件，仅修改末项连接词就触发命令参数超限。新实现传递目标序号和连接词，仍保留 16 KiB 参数限制。

**隔离测试。** 通过 MyGo 控件点击连接词，核对编辑中的原项和草稿。删除前项时更新序号，移除包含目标的组时清空其输入。命令面板切换操作时，旧文本、字段类型、正则和方向不会被带入。首项连接词、交叉分组、错误分组槽、复合替换、无效草稿和混合参数均在发布前拒绝。定位已关闭时，直接命令与 CLI 都拒绝把隐藏条件转为筛选。核对令牌、回执、索引、存档和执行数量不变。

**真实 Git。** 两条提交的临时仓库中，筛选和定位各执行十步条件操作，对照控件所用命令与本机协议。检查提交 ID 及顺序、命中数、公开条件、嵌套组和保存值。恢复中途的嵌套表达式没有新增命令。另用隔离工作区测试带路径限制的筛选，CLI 替换一项后执行 `history.undo` 和 `history.redo`，原路径和对应的提交序列保持一致。

**命令边界。** 以查找令牌实现为起点，新增 12 个审查项、修改 5 个，逐项复核两个命令的状态合同。命令审计、实际注册与生成合同、路由与导航检查、`go vet ./...`、`go mod verify` 通过。架构反例覆盖 CLI 在分派前写入条件或格式化整组表达式、绕过共享条件修改规则。

**最终专项。** 两个包每轮 125 个顶层用例、69 个子用例，随机顺序连续三轮全部通过。相同范围启用 CGO 和 `-race` 后通过，无竞态报告。9 项 `TestCommandQueryTerm` 及两个子项逐一通过。首轮的 7 项严格模式用例在三轮专项和竞态测试中全部通过。

**macOS 原生验收。** 通过 `python3 scripts/build-qa-macos.py` 构建固定 QA 800。严格签名和随包协议 3 冒烟通过。在隔离状态和包含四条提交的临时 Git 仓库中，随包 CLI 对筛选和定位分别执行 14 次编辑和 3 次错误请求。每一步使用上次成功回包的令牌，对照表达式、组目标、命中数和令牌。重复指定 AND 保持 AND。过期令牌、交叉分组和首项连接词均被拒绝。

通过原生控件把第二项 Other 改成 Second，命中数从 1 变为 2。点击 OR 后，CLI 读到 First AND Second 两项，零命中。移除 First 后剩 1 个命中。未固定草稿就退出并重新打开，所选提交、原标签和替换输入恢复，旧令牌失效。点击固定后只有 Second 一项。再次编辑并删除该项，窗口与 CLI 同时清空。原 QA 状态已还原并比对 81 个文件摘要。未使用日常状态，未验收真实 SSH 或物理键盘。

**英文命令目录。** 首次全量回归只有 `TestCommandCatalogTitlesAndParametersAreLocalized` 失败，新增字段缺少英文翻译。补齐标题与编辑提示后，固定 QA 801 的英文命令库中，`history.search` 和 `history.find` 均展示 `Edit scope` 和 `Join operator`。随包协议 3 冒烟、28 次编辑和 6 次拒绝检查再次通过。退出后复核原 QA 的 81 个文件，摘要全部一致。

**最终全量。** 修复翻译后，英文、本轮编辑和路由专项的 19 个顶层用例、2 个子用例在普通运行和竞态检测下均通过。重新运行 `./scripts/go.sh test -count=1 -timeout=45m -json ./...`，108 个包中 83 个通过、25 个无测试文件。2,769 个顶层用例、2,130 个子用例通过，零失败，包含原七项严格模式用例。62 个顶层用例按 SSH、专用仓库、交互或测量等条件跳过。另有 1 个子用例因本机文件系统不支持相应字节文件名跳过。

## 查找令牌与详情交付

2026-12-21，Go 1.27.3，基线 `0c152c0`。[审查记录](command-query-audit.md#视图令牌的依赖范围)说明页面、列表和后台补全的边界。下方[上一轮的交付时序](#历史定位的状态跳转和重试)描述修复前的行为。

```sh
./scripts/go.sh test -shuffle=on -count=3 -run '^Test(CommandQuery|CLI(UI|History|Locate|InvalidLocate|.*Find|.*View|.*Token)|Consistency|FileList|AppliedHistoryRange|ComparisonPolishPartialFind|History(Find|ListFind|Background|Locate|NativePrevious|FullScan|AppendKeeps|Filter|Selection.*Token)|CanceledLocate|InvalidLocate|TodoListFind|RepeatedEmptyLocate|ObjectFileList|HistorySelectionPaints|ReferenceScope.*Token)' ./cmd/xggitctl ./internal/app
./scripts/go.sh test ./internal/commandaudit
./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'
```

**隔离交付与真实 Git。** 在临时仓库中，从 Second 定位 First 并转成筛选。受控队列先安装列表，暂缓详情。筛选回包已经 `complete`，页面仍为 `loading`，原命令仍为 `accepted`。此时分别用本机简写、操作回包、`search` 和 `find` 固定下一次编辑。旧实现在四种路径均失败，详情到达后两个令牌都改变，行和选择没有变。

修复后，在有无 MyGo 离屏绘制的路径上均只有页面令牌变化。重复查询原回执没有新执行。旧页面令牌不能打开相邻行，原查找令牌可以提交一次新筛选，改变条件后再用原令牌会收到 `view_changed`。另核对文件请求和交付、预览、侧别、排序、改选再选回、切页再返回、同表达式再次取消、定位方向和阶段、比较范围及 Todo 选择。拒绝旧请求不增加执行记录，不替换已有回执。

另用临时 Go 覆盖文件去掉 `TestCLIHistorySearchRoundTrip` 在每步筛选后额外等待详情的步骤。连续编辑在有绘制和无绘制两条路径各通过 5 次。其中 3 次观察到下一步开始前原命令仍在等待详情。正式测试保留对原命令终态的检查，交付顺序由 `TestCommandQueryFilterDetailDelivery` 单独控制。

**索引与任务。** 替换完整索引但保留同一批可见行、原地修改一万个精确提交 ID 中的最后一项，均使查找令牌失效。后台补全首次绘制和自然结束保留令牌，暂停和恢复使它变化。模拟补全任务在读取第一块前启动失败，旧的隐藏按钮不能遮住错误。使用新令牌经 CLI 重试，任务正常结束。补全已结束或索引已替换但还未绘制时，旧按钮无法再改变暂停状态。准备简写和拒绝过期请求不会填充命中预览缓存。

**命令边界。** 审查新增 5 项、修改 4 项，覆盖 2,889 个函数，254 个稳定命令保持不变。架构反例包括查找依赖页面令牌或详情任务、本机入口绕开共享校验。命令审计、注册合同、路由与导航测试、`go vet ./...`、`go mod verify` 通过。

**全量回归。** `./scripts/go.sh test -count=1 -timeout=45m -json ./...` 检查 108 个包，83 个通过，25 个无测试文件。2,759 个顶层用例、2,128 个子用例通过，零失败。62 个顶层用例因真实 SSH、交互、测量等运行条件跳过，另有 1 个子项因本机文件系统不支持相应文件名跳过。全量启动后补入精确范围用例并扩充后台失败断言，分别在专项中复测。

**最终专项。** 两个包每轮 103 个顶层用例、67 个子用例，随机顺序连续三轮全部通过。相同范围启用 CGO 和 `-race` 后通过，无竞态报告。12 项 `TestCommandQueryFindToken` 和四种交付路径均在其中。原七项严格模式用例在全量、三轮专项和竞态测试中逐一通过。

**校验开销。** 在 Apple M2 Pro 上用临时 Go 覆盖文件，把基线的查找视图函数和本轮校验函数放进同一测试程序。构造 78,000 行，核对两版公开命中数和序号一致。每项单线程运行 5 次，每次 200 ms，取中位数。全量测试同时运行，耗时仅供参考。这里只计单次令牌校验所需的状态读取，未计操作回包、Git、传输和绘制。

| 输入 | 基线耗时 | 当前耗时 | 每次分配字节数 | 每次分配次数 |
| --- | ---: | ---: | ---: | ---: |
| 尚无预览缓存 | 2.61 ms | 3.71 µs | 1,891,954 → 1,552 | 123 → 10 |
| 已有预览缓存 | 9.16 µs | 3.56 µs | 3,624 → 1,552 | 103 → 10 |
| 完整扫描，当前命中在末尾 | 251.30 µs | 3.85 µs | 3,784 → 1,552 | 104 → 10 |
| 查询显式列出 78,000 个 ID，当前命中在首项 | 9.41 µs | 101.16 µs | 3,784 → 1,552 | 104 → 10 |

普通历史不再为校验而扫描命中。最后一项的成本来自核对查询本身的精确范围。保留逐项比较才能检测长度和数组地址都没变的原地修改。历史有 78,000 行本身不会触发这项成本。

**macOS 原生验收。** `python3 scripts/build-qa-macos.py` 构建固定 QA 799，严格签名校验、随包 CLI 协议 3 冒烟通过。隔离状态和本地 Git 仓库中有四条提交、两个文件。仅延迟目标 Diff，让随包 `xggitctl` 稳定观察到已选 First、仍显示 Fourth，筛选已完成、页面仍在加载。释放 Diff 后，页面就绪且页面令牌改变，查找令牌未变。用原回包令牌筛选 Second 成功，重用旧令牌被拒绝。

另一次保留定位条件，筛选 Third 后核对定位也已完成。交付详情后，旧页面令牌无法切文件，原查找令牌能移动。通过原生控件点击另一个文件并切到源码，查找仍然可用。清空筛选并改选提交后，旧查找令牌被拒绝。重启保留所选提交和独立的定位命中，旧令牌失效，新令牌可用。连续 12 次筛选直接使用上一条回包令牌，中间没有重新查询、补发或重试。操作的 `--wait` 不保证正文已交付，阅读前仍需检查页面 `readiness`。

原 QA 状态已恢复，81 个文件的摘要逐一一致。没有使用日常状态，未验收真实 SSH 或物理键盘输入。

## 历史定位的状态、跳转和重试

2026-12-21，Go 1.27.3，基线 `01af892`。在基线上，原有相关测试通过。加强对照后，5 个顶层测试出现失败，其中包括 12 个命令准入子项。覆盖重复取消、重试已完成的扫描、错误或进度来自旧索引、草稿遮住旧动作、零命中 F3 以及轻量查询遗漏重试能力。[审查记录](command-query-audit.md#历史定位的状态和跳转)列出了当前边界。

```sh
./scripts/go.sh test -count=3 -shuffle=on -run '^Test(CommandQuery|History(Find|Locate|ListFind|Logic|Expression|FullScan|NativePrevious|AppendKeeps|RetrySchedule|SearchBar|SlashAlias|FilterInterrupted|ConditionLine)|CanceledLocate|InvalidLocate|CLIHistory|CLILocate|CLIUIFind|CLIInvalidLocate|Consistency(Locate|Date)|ComparisonPolishPartialFind|ExpandedCommitHighlights|RepeatedEmptyLocate|ResultF3|TodoListFind|ComparisonHistory|AppliedHistoryRange|FileList|HistoryRowsCache)' ./cmd/xggitctl ./internal/app
./scripts/go.sh test ./internal/commandaudit
./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'
```

**隔离测试与真实 Git。** MyGo 离屏控件、内部状态、直接命令和本机协议在同一交付时点核对。临时仓库覆盖有效命中、失败后再次失败、已取消时筛选、排队方向替换、切页、切换索引、折叠、窗口扩展及正文预览。核对命中序号、选中提交、读取位置、命令根和回执。查询返回的条件可独立修改，补预览不破坏已有快照。

**终端与协议。** 另用本机协议测试服务向 `xggitctl` 提供固定回包，检查每次只提交一个操作。主动取消成功，过期重试退出码为 2，重试仍失败时退出码为 6 并报告 `search_failed`。筛选成功时，关联定位的取消状态不会让筛选命令失败。合并两包的最终专项结果，每轮 84 个顶层用例、56 个子用例，三轮均通过。相同范围启用 CGO 与 `-race` 后通过，无竞态报告。

**命令边界。** 审查范围新增 26 项，修改 9 项，移除旧的移动判断 1 项，现共 2,884 个函数，254 个稳定命令保持不变。架构反例覆盖直接读取扫描、CLI 重复准入、交付绕开共享移动计划。命令审计、注册合同、路由与导航测试、`go vet ./...`、`go mod verify` 通过。

**全量回归。** `./scripts/go.sh test -count=1 -timeout=45m -json ./...` 检查 108 个包，83 个通过，25 个无测试文件。2,747 个顶层用例和 2,117 个子用例通过，零失败。62 个顶层用例按真实 SSH、测量或交互等运行条件跳过，另有 1 个子用例因本机文件系统不支持相应文件名而跳过。全量启动后又增加了终端退出码测试，单独复跑 `./cmd/xggitctl` 整包，24 个顶层用例和 12 个子用例全部通过。按每包最后一次结果统计，共通过 2,748 个顶层用例和 2,124 个子用例。原七项严格用例在全量、三轮专项和竞态检测中均通过。

**命令准备开销。** 用临时 Go 覆盖文件分别编译基线和当前实现。构造 78,000 个已命中的提交 ID、完整行索引和两个以 OR 连接的条件。单线程交替运行，双方各六次，每项 250 ms，取中位数。首次 `next` 与末项回绕均核验目标为第一条。这里只测读取完成结果或生成命令计划，未计 Git、命令发布和绘制。

| 操作 | 基线 | 当前 | 每次分配次数 |
| --- | ---: | ---: | ---: |
| 读取完整结果 | 24.32 ns | 23.78 ns | 0 → 0 |
| 尚无当前命中时准备下一项 | 62.53 µs | 3.23 µs | 35 → 16 |
| 从末项回到首项 | 248.83 µs | 244.28 µs | 35 → 16 |

首次移动可直接使用首尾。已有目标时仍按提交 ID 在线性序列中查找，末项回绕的耗时范围重叠。

**macOS 原生验收。** `python3 scripts/build-qa-macos.py` 构建固定 QA 798，严格签名校验和随包 CLI 协议 3 冒烟通过。在隔离状态下打开 217 条提交的本地仓库，初始窗口 200 条。取消后显示 2 个预览，两方向禁用，命令返回 `search_canceled`。点击重试后变为 3 处。点击上一个命中扩展到第 217 条，窗口与 CLI 都指向同一最老提交，选中项和 Diff 仍在 HEAD。CLI、回车、Shift 回车、F3 与 Shift-F3 的落点一致。

无效草稿保留第 2 个命中，前后命令返回 `search_invalid`。无效正则触发 `search_failed`，两处状态查询都允许重试。继续输入未完成表达式时，原重试按钮消失。零命中时回车、F3、Shift-F3 和 CLI 均未移动。取消后重启，条件恢复，取消标记消失，扫描完成仍没有当前目标。再次定位至 2 / 3 后手动滚离，重启保持相同的可见首尾行和逻辑目标。

原 QA 状态已恢复，81 个文件的摘要逐一一致。没有使用日常状态，未验收远端 SSH 或物理键盘输入。

## 历史范围与文件列表一致性

2026-12-21，Go 1.27.3。基线为第一轮审查提交 `7bc64bf`。下方[首次审查](#命令查询和状态所有权第一轮审查)中的跳过规则、失败现象和 QA 793 结果仅描述当时的代码。

```sh
./scripts/go.sh test -shuffle=on -count=3 -run '^Test(CommandQuery|AppliedHistoryRange|FileList)' ./cmd/xggitctl ./internal/app
./scripts/go.sh test ./internal/commandaudit
./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'
```

**严格用例。** 修复前在严格模式下恰有 7 个失败子项。修复后用 Go `-overlay` 载入 `7bc64bf` 原样的两份历史与文件对照测试，设置 `XGGIT_STRICT_UI_CLI=1` 运行 `^TestCommandQuery`，11 项顶层测试和 12 个子项全部通过，包含上述 7 项。工作区保留了用例名和断言，删除了已知差异的跳过逻辑。现在无需环境变量，27 项专项连续三轮全部通过，7 个原失败子项共通过 21 次。

**隔离测试与真实 Git。** 通过 MyGo 离屏控件、正式命令、协议 3 和临时 Git 仓库对照。控制异步交付，验证点击其他文件时高亮先变化，正文和存档仍属于已安装文件。覆盖续页、改选、取消、过期交付、筛选隐藏选中行、改名两侧、预览与补丁地址及旧比较状态。历史从全部引用缩窄、从单分支放宽、换到同为 `selected` 的另一分支均核对真实提交 ID，覆盖失败、取消、重试、旧存档、固定版本和动态分支。排序失败保留原索引。分支移动后验证只读查询、首条定位、分支徽标、HEAD 回执、续页、排序、筛选及再次更新。无匹配和过期交付均不安装新的仓库信息。

**文件行复核。** 用临时 Go 测试从文件列表、选中项取回地址，再通过协议读取实际内容。单版本源码、根提交、带空格和中文的改名、删除、普通修改五组均通过。`TestFileListTreeStatusDoesNotChangeSource` 通过 `comparison.configure` 切换忽略空白并暂缓交付。修复前，缓存行仍显示旧的 `M` 和统计，CLI 已无旧状态。修复后两端同步失效、同步恢复，源码地址不变。

**命令边界。** 审计覆盖 2,859 个函数，17 项变化逐项复核，新增的 `installHistoryRange` 只允许原历史读取和定位发布调用。254 个稳定命令及注册合同保持不变。命令门禁、路由与导航测试、生成合同检查、`go vet ./...`、`go mod verify` 和 `git diff --check` 通过。

**最终回归。** `./scripts/go.sh test -count=1 -timeout=45m -json ./...` 共检查 108 个包，83 个通过，25 个无测试文件。2,742 个顶层测试通过，62 个因真实 SSH、测量、交互验收等条件跳过，零失败。另有 2,105 个子项通过，1 个子项因本机文件系统不接受该字节文件名跳过。Go 1.27.3 开启 CGO 和 `-race` 的专项覆盖 94 个顶层测试，全部通过，无竞态报告。原 7 个差异子项在全量和竞态运行中均逐项通过。

**macOS 原生验收。** 用 `python3 scripts/build-qa-macos.py` 构建固定 QA 797，严格签名校验和随包 CLI 协议 3 冒烟通过。隔离窗口从变更 Diff 切到源码时，两条补丁地址保持不变。切入文件树并切换忽略空白后，窗口显示两条 `M` 和行数，CLI 返回同样的标记和各自的源码地址。过滤隐藏所选文件后重启，仍能查询该文件，清除过滤恢复高亮。独立版本树没有继承比较状态。

侧栏限定 `first-only` 后，窗口和 CLI 都只有 First，未筛选读取仍有两条。在测试仓库把该分支前移到 Second。只读查询看见新提交，现场仍为 First。打开首条后，选中行与引用徽标一起移到 Second，拓扑排序、筛选和再次重启后仍一致。退出后原 QA 状态 81 个文件逐一校验一致。未使用日常状态目录，未做原生故障注入或远端 SSH 验收。

中间构建 QA 794 首次启动时有一次详情区空白，切换文件树后正常。用两套新建隔离状态复查未复现，QA 795 至 797 的首次加载也未复现，原因未确定。QA 795 复现分支前移后徽标仍在旧提交。后者已由 QA 796、797 和 `TestAppliedHistoryRangeFreshTipsAndPaging` 验证修复。

## 命令、查询和状态所有权第一轮审查

2026-12-21，Go 1.27.3，生产代码基线 `cbace0c`。[审查清单与复现步骤](command-query-audit.md)列出已共用的实现、重复判断、作用范围和下一轮验收目标。本轮未修复产品行为。

```sh
./scripts/go.sh test -count=1 -v -run '^TestCommandQuery' ./cmd/xggitctl ./internal/app
XGGIT_STRICT_UI_CLI=1 ./scripts/go.sh test -count=1 -v -run '^TestCommandQuery' ./cmd/xggitctl ./internal/app
```

**隔离测试与真实 Git。** 11 个顶层测试连续运行三轮。对全部 12 个注册查询检查独立读取不会新建执行、改变状态令牌或写入操作记录。用本地临时仓库、真实 Git、MyGo 离屏控件、正式命令和协议 3 请求对照提交行、文件顺序、选择、查找、筛选、取消与重试。通过受控回调队列观察尚未交付的正文。Git 失败分支只对该次读取使用不可用的执行路径，恢复执行路径后再查询。

**交付时序。** 首轮 `-race` 中已有的 `TestCLIHistorySearchRoundTrip/no_frames` 一次返回 `view_changed`，未报告数据竞争。单独复跑四次通过。另用受控队列连续三次复现筛选已完成、详情仍未交付时取得的令牌在下一次分派前过期。`TestCommandQueryFilterDetailDelivery` 固定这个时序并断言旧请求被拒绝且没有写入。连续编辑用例在核对筛选回包后等待同一条命令交付完毕再开始下一步，不重发、不忽略错误。

**反向范围检查。** 另用临时 Go 测试从已生效的单分支切回全部引用，或改选另一分支，分别覆盖成功、失败、取消。两个成功对照均正确。另四种情况中表格保留 1 条，默认查询却返回 2 条，打开首条后也变成 2 条。将该页面编解码后调用 `restoreHistoryQuery`，得到的仍是原窄范围。这里只核对恢复计划，未重启原生应用验证这个场景。

**严格模式。** 普通模式每轮明确跳过下列 7 个已知差异子项，其余检查照常执行。严格模式返回非零，核对失败叶子恰为这 7 项。父测试的连带失败不重复计数。不能把普通模式通过解读为这些问题已解决。

| 子项（省略 `TestCommandQuery` 前缀） | 数量 | 现象 |
| --- | --- | --- |
| `ReferenceScope/{canceled,failed}/{read,open}` | 4 | 分支条件未生效，读取首条和打开首条仍采用该条件 |
| `FileRowIdentity/change-address` | 1 | 切源码后，选中行的补丁地址随正文改变 |
| `FileRowIdentity/tree-status` | 1 | GUI 文件树有修改标记，CLI 为空 |
| `FileSelection/pending-row` | 1 | 等待时同一响应的目标与文件行指向不同文件，交付后收敛 |

**临时对照实验。** 用 Go `-overlay` 仅替换临时副本中的计算逻辑，保持相同测试和严格模式。只让两条历史路线读取已应用引用，剩 3 个文件栏差异。只调整文件行的状态、地址与选中判定，剩 4 个历史差异。两组合用时 7 个子项全部通过，扩大到相关应用测试后 64 个顶层用例通过，1 个交互式 CLI 验收按条件跳过。该实验检查测试能否区分原因，临时改法未写入工程，也未用于 QA 构建。

**最终回归。** 原生产代码上运行 `./scripts/go.sh test -count=1 -timeout=40m -json ./...`，108 个包中 83 个通过，25 个无测试文件。2,728 个顶层用例通过，62 个因真实 SSH、测量、交互验收等条件跳过，零失败。上表 7 个已知差异是另计的子项。最终专项 `-race` 通过 55 个顶层用例，包含全部新增测试与原有连续编辑用例，无数据竞争报告。命令审计、路由与导航门禁、生成合同检查、`go vet ./...`、`go mod verify` 和 `git diff --check` 通过。审查前后的命令审计报告相同。

**macOS 原生验收。** 通过 `python3 scripts/build-qa-macos.py` 构建固定 QA 793。隔离状态和临时仓库中，随包 CLI 的协议 3 冒烟检查通过。原生窗口从 Diff 切到源码，再从变更切到文件树。Git 与窗口均显示两个修改过的文件，随包 `file list --all --json` 复现上述行地址和状态两项差异。退出后还原原 QA 状态并逐文件校验。未用日常状态目录启动。分支失败、取消和等待中的文件选择由自动化测试覆盖，未做原生故障注入或远端 SSH 验收。

## 已筛选历史的完整定位与阅读一致性

2026-12-21，Apple M2 Pro，Go 1.27.3。

**复现与回归。** 修复前同一文件切换 Diff 阅读侧或补读目录后仍可使用旧令牌，文件树里未选中的文件可能拿到补丁地址。多行标题和部分 Unicode 大小写匹配会在 Git 返回零项后继续高亮，邮箱命中却没有可见片段。`TestConsistencyViewRejectsChangedDiffSide`、`TestConsistencyViewRejectsChangedFileOrder`、`TestConsistencyTreeFileAddresses` 和 `TestConsistencyLocateMatchesGitRows` 通过真实临时 Git 仓库、命令、对象协议及离屏表格验证修复。标题显示相同的一行消息和两行消息放在同一张表里，核对每行 OID 与命中及提示一致。

**隔离检查。** `TestHistoryLocateMembershipAcrossFolds` 覆盖无命中、稀疏、多数和全部命中、折叠后换序、旧帧及取消。另用临时测试穷举 0 到 14 行的全部 32,767 种有序子集。单独测量 78,000 行高亮集合，命中 22 条或 77,978 条均分配 984 字节，命中一半分配 1,747,504 字节，全部命中零分配。这里不计 Git 读取或跳转列表的分配。

`TestFilteredLocate` 系列核对 Git 参数和输入，覆盖 40 位和 64 位 OID、重复项、空范围、无效输入、跨批次共用时限、只读一次引用和 SSH 路径选择。第二批失败或取消不发布部分结果，不启动第三批。一个身份读取失败后等待另一个读取退出。SSH 只验证路径选择，未连接远端。

**真实 Git。** 跟随改名的文件历史核对正文、身份、标签、日期、提交号、正则、嵌套取反、无效正则和取消。另在 SHA-1 与 SHA-256 临时仓库各做 190 组有序结果对照，覆盖分支合并、mailmap、notes、两种排序、路径、日期和选集。`TestConsistencyLocateRestoresInstalledHistoryRange` 在保存后新增一条匹配提交，通过实际存档编解码和页面恢复区分动态分支及固定版本。检查列表、完整定位、复存查询、原文件选择和无命令重放。

另用临时测试在原有 5 条命中后新增 3 条。普通分支、指定分支、旧格式存档恢复后均为 8 条，固定版本保持 5 条。续页和加载全部复用原索引，逐行验证定位顺序、未提交的筛选草稿和选中项。

**大仓库实测。** 在 107,104 条历史的 PostgreSQL 仓库中，用 `storage` 筛出 825 条，再综合定位 `planner`。在同一进程交替运行原祖先遍历和限定提交 ID 的查询各五次，每次按顺序比较全部 22 个命中。最终版两条路径的中位耗时分别为 **2,401.32 ms 和 38.15 ms**。计时从完整范围已解析后开始，不含生成筛选索引、输入防抖、界面绘制或跳转。

每批上限控制单次输入和 Git 进程的内存。用 macOS `time -l` 单独测消息查询，在该仓库均匀抽取 16,384 个 ID 时，单个进程的峰值内存占用约 16 MiB。一次传入 107,104 个 ID 时约 48 MiB。按 16,384 条分批后，综合定位在 16,384、16,385 和 65,536 条候选上的单次样本分别为 301、323、1,054 ms，均按各自候选顺序核对结果。代价是每个批次都要启动 Git。范围接近全库时，单字段查询可能比原遍历慢。未筛选的分支历史仍走原遍历。

另用临时 Go 覆盖文件分别运行 `43e85f6` 和当前 `gitread`。12 组结果的有序 OID 逐项一致，包括综合定位的日期片段、正则和 ID 片段，以及单字段、组合、完整日期范围、引用和空结果。综合定位 `planner` 从四次 `git log` 减为三次，仍读取一次引用。单字段消息和身份仍各调用一次 `git log`，只输入已筛选的提交。

```sh
XGGIT_BENCH_REPO=/path/to/repository XGGIT_MEASURE_BRANCH_OPERATIONS=1 ./scripts/go.sh test ./internal/app -v -count=1 -run '^TestMeasureFilteredHistoryLocate$'
```

**macOS 原生 QA 790。** 使用固定 QA 包、隔离状态与随包协议 3 CLI。320 条提交首次加载 200 条，定位 `planner` 得 4 项。应用消息筛选后保留定位模式，范围为 311 条，命中 3 项。反向跳转至窗口外仅正文命中的第 309 行，保留原选择和文件。核对循环、反向、正常退出重启、当前命中及下一次移动。原生窗口确认作者邮箱查询出现“作者命中”。在同页点选 Diff 旧侧后，带旧令牌打开新侧返回 `view_changed`。从已加载路径切到全部路径后，旧令牌的相对移动同样被拒绝。新令牌选中未改动的中文路径，读取到对应源码，清单地址在选中前后保持一致。符号链接仍返回 `capability_unavailable`。结束后逐文件核对原 QA 状态的 81 个文件。

**macOS 原生 QA 791 与 792。** 在关闭期间将临时仓库扩展到 17,000 条提交，QA 791 复现列表已更新至 16,991 条、定位却只读旧的 311 条。QA 792 直接打开同一份存档，作者、提交者和消息定位均覆盖 16,991 条，`planner` 从错误的 3 项恢复为 6 项。全部落点按独立 Git 结果逐一核对，第二批的正文命中能在原生窗口显示摘录。关闭后再新增一条匹配，重启时原第 6 个落点变成第 7 个，提交 ID 未变。向前循环可读到新增提交。原来选中的提交、中文路径和文件版本保持不变，验收结束后再次逐文件核对原 QA 状态。

**最终回归。** 在独立状态目录运行 `./scripts/go.sh test -count=1 -timeout=40m -json ./...`，2,717 项顶层测试通过，62 项跳过，零失败。大仓库定位测量另行启用。定向竞态检测通过 62 项，覆盖定位、恢复、续页、后台交付和文件清单。命令审计、路由与导航映射、命令文档一致性、`go vet ./...` 及模块校验均通过。

## 大历史定位的匹配和临时分配

2026-12-21，Apple M2 Pro，Go 1.27.3，`-cpu=4`。在同一套测量代码上对照优化前的 `56792aa` 和本轮实现。两版交替各跑五轮，表中列各项中位数。分配量是每次操作的累计堆分配，不能据此推算常驻内存。

**隔离基准，78,000 行。** 表格投影先建立一帧，再交替改词。本地首查每次关闭定位、重新启用并生成结果。正文补全场景在 32 个各 512 条的缓存块上交替输入 `storage` 和 `STORAGE`，仅正文有 17 条命中。

| 测量范围 | 耗时，优化前 → 本轮 | 字节/次，优化前 → 本轮 | 分配次数，优化前 → 本轮 |
| --- | ---: | ---: | ---: |
| 离屏表格投影，零命中 | 31.76 → 9.10 ms | 10,781,944 → 169,495 | 235,014 → 985 |
| 离屏表格投影，全部命中 | 2.98 → 1.50 ms | 10,400,777 → 173,319 | 1,020 → 967 |
| 本地首查，原文 `issue` 全命中 | 2.91 → 1.81 ms | 10,236,577 → 1,888,766 | 56 → 30 |
| 本地首查，大写 `ISSUE` 全命中 | 15.84 → 3.20 ms | 17,724,929 → 1,888,780 | 78,060 → 31 |
| 本地首查，`storage` 命中 78 条 | 38.25 → 17.09 ms | 10,615,976 → 15,477 | 233,883 → 31 |
| 本地首查，零命中 | 31.96 → 8.83 ms | 10,611,477 → 3,207 | 234,030 → 29 |
| 已补全部分正文，连续改词 | 47.26 → 10.77 ms | 6,176,072 → 16,001 | 172,387 → 31 |
| 已完成扫描，重复读取结果 | 1,643 → 23.85 ns | 3,024 → 0 | 27 → 0 |
| 索引内按 ID 查找 `0`，全部命中 | 3.97 → 1.73 ms | 7,067,167 → 1,264,402 | 41 → 14 |
| 索引内按 ID 查找 `abc` | 41.36 → 1.58 ms | 18,393 → 12,160 | 21 → 17 |

单字段大小写不同的匹配为 172.5 → 25.4 ns，重复长正文未命中为 11.29 → 1.78 µs、6,144 → 0 字节。原文精确命中为 7.48 → 8.07 ns，含 K 的 Unicode 折叠约 151 ns，两者均无堆分配。在 1,024 个重复字母中查找仅倒数第二个字母不同的 64 字节词，逐候选比较的中间版本约 36 µs。启用 Shift-And 后为 2.59 µs，优化前为 3.60 µs。超过 64 字节的 ASCII 查询仍可能生成小写副本。多块预览额外保留每行一字节的块号，首轮构造计入连续改词基准。以上不含 Git 子进程或 macOS 合成。

**真实 Git 与离屏界面。** 专项测量显式加载全部历史，避免超过默认自动加载上限后仅测首批 200 行。在一个本地仓库的 107,104 行上逐字执行 `history.find`，每个字符均完成一次离屏绘制。七次输入的累计中位数，`storage` 为 111.03 → 69.42 ms，`planner` 为 97.49 → 55.69 ms。每次对照都在计时外用独立的大小写不敏感字面正则核对本地预览的 OID 与顺序，分别为 266 和 536 条。这些数字不包含后续完整扫描的等待时间。

首批五轮中，优化后的 `storage` 有一轮为 137.09 ms。全量测试结束后再交替各测十轮，优化后的十次为 67.82–70.21 ms，未复现该波动，原因未确定。保留全部样本，合计各十五轮中位数为 `storage` 111.21 → 69.33 ms，`planner` 96.27 → 54.31 ms。追加的十轮也逐行核对了命中及顺序。

**原生应用和随包 CLI。** 固定 QA 788 和加入重叠前缀处理后的 789 都使用隔离状态打开由 Git 导入的 78,000 条线性历史。协议 3 检查通过。空结果、全部、英文、中文、正文及大写 ID 片段分别命中 0、78,000、78、7、4 和 1 条。非空结果向前越界到末项、向后回到首项，逐一比对 Git 的 OID。另核对快速输入、K 和 ſ 的本地预览、分组取反、正则、取消重试及筛选范围 78,000 → 78 → 78,000。

正文预览随加载情况出现过 0、1 或 4 条，完整扫描均为 4 条。退出再启动后恢复同一页、原选中提交与正文第 4 项，再次前进回到首项，清空后为零。两轮退出后原 QA 状态的 81 个文件均通过摘要比对。未测逐键原生输入延迟、像素绘制、真实 SSH 或日用升级。

**回归。** 字面量与高亮正则对照覆盖不同大小写、标点、非 ASCII、异常字节、重复前缀及长短边界。命中列表核对跨 64 位边界、旧页快照、缩小和替换查询、正文块更新、窗口变化与范围末尾的分组取反。另用临时测试对照 142,160 次匹配，覆盖所有两字节 ASCII 组合及跨字节宽度的简单折叠。在随机换序、截取列表和逐批补齐正文时，525 次查询累计核对 578,025 行，命中和顺序均符合逐行匹配，前一份结果保持不变。

**全量与专项检查。** 在隔离状态下运行 `./scripts/go.sh test -count=1 -timeout=40m ./...`。首轮通过 2,703 项顶层用例，加入重叠前缀处理及对应回归后，最终版通过 2,704 项，两个版本均跳过 61 项，无失败。最终版定向竞态检测通过 40 项顶层用例。命令审计、路由和导航映射、命令合同一致性、`go vet ./...`、模块校验通过。

```sh
./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkHistoryFind(Projection|Local)$' -benchmem -cpu=4 -benchtime=355ms
./scripts/go.sh test ./internal/historyview -run '^$' -bench '^BenchmarkHistoryFindMatcher$' -benchmem -cpu=4 -benchtime=165ms
./scripts/go.sh test ./internal/gitread -run '^$' -bench '^BenchmarkHistoryMatchTerms$' -benchmem -cpu=4 -benchtime=290ms
XGGIT_BENCH_REPO=/path/to/repository XGGIT_MEASURE_BRANCH_OPERATIONS=1 ./scripts/go.sh test ./internal/app -v -count=1 -cpu=4 -run '^TestMeasureHistoryLocateTyping$'
```

## 固定 Diff 地址、比较表格和定位高亮 · 2026-12-21

**原问题。** 修复前，在同一个两提交仓库中打开旧侧，再打开 `relations.displayed` 会改为新侧。固定比较的界面模型有两个选中端点，CLI 列表和选中项均为空。日期定位扫描完毕且零命中时仍标记了两行日期。

**真实 Git 与离屏表格。** `internal/app/reading_consistency_test.go` 用独立仓库、稳定命令和本机对象协议验证地址往返、同标签复用、带空格和井号的改名、交换方向、首次提交和删除。固定比较、仅显示比较项、提交差距、共同提交、本地过滤和普通历史均核对预期 OID、MyGo 表格模型及 CLI 返回的行序、选择、光标。原视图失效时拒绝移动，临时查看不替换重启目标。用三条指定提交者日期的记录检查扫描前、零项、部分、全部及复合条件的 `DateMatches`。选集另测同数量改选、复制页面、更改公开快照和前一帧的独立性。

**性能。** `BenchmarkDisplayedHistorySelection` 在 78,000 行已建图和已观察选集上重复构造表格投影、检查一项选择及下一行。Apple M2 Pro，三次中位数。在本轮最初的共享表格实现中，全选时每次重新排序，约 11.14 ms、7.04 MB。复用选集后约 179 ns、16 B，选择两行时约 127 ns、16 B。只计已准备好的模型查询，首次构建、表格复制、Git、协议编码与原生绘制均未计入。

**macOS 原生应用与随包 CLI。** 固定 QA 786 和选集复用后的 787 分别用临时三提交仓库启动、正常退出、重启。两次都核对了日期定位零项与单项、旧侧改名文件地址、原页复用、端点及相邻行查看。临时查看提交后重启仍为原标签、原提交对、旧侧和改名前路径。787 另核对列表边界、标签光标链接、两侧第 41 行地址重读及读另一侧不改变当前阅读位置。两个包的协议 3 冒烟检查通过。每轮结束后原 QA 状态的 81 个文件均通过摘要比对。高亮由离屏表格模型验证，未做原生像素比对、实际 SSH 或日用升级验收。

**全量回归。** 使用独立状态和 `./scripts/go.sh test -count=1 -timeout=40m ./...`。第一轮 2,695 项顶层用例通过。加入选集复用和相应回归后，第二轮 2,696 项通过，其中应用包在一个进程内完成 1,946 项（含 45 项跳过）。两轮均有 61 项因环境或显式开关跳过，无失败。补充空过滤、未加载差距和通用补丁地址断言后，8 组 TestConsistency 再按随机顺序重复三轮通过。

**专项检查。** 47 项应用层用例通过 `-race`。命令边界、路由与导航映射、阅读架构检查、命令合同一致性、`go vet ./...` 及模块校验通过。

```sh
./scripts/go.sh test -count=1 ./internal/app -run '^TestConsistency'
./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkDisplayedHistorySelection$' -benchmem -benchtime=300ms -count=3
```

## 阅读模型回归

`TestFileSidePreservedByNavigation`、`TestBackgroundFileSideUpdatesOnlyOriginalVisit` 和 `TestComparisonModePreservedAcrossVisitsInSameTab` 通过应用命令验证侧别切换、切页、后退、保存与恢复，以及同一比较页的视图切换。`TestOpenCLIAddressForWorkingSourceLine` 和 `TestOpenCLITrackedDiffInWorkingScopes` 在真实 Git 工作树中跟随正式读取返回的地址，检查行、实际版本和正文类型。`TestCLISeparatesOptionsFromLiteralOperands` 使用本机协议端点，检查实际请求、退出状态和使用记录。架构检查约束阅读回执、源地址交接和 CLI 参数识别入口。

[阅读验收清单](reading-release-checks.md)区分真实 Git 测试、控件测试和原生应用验证。TestReadingArchitecture 解析生产代码的 Go 语法树，检查入口与共同实现的调用关系。TestReadingArchitectureRejectsBypasses 用违规示例验证门禁。TestReadingKeyOwnerScopeAndAliases、TestReadingSessionInspectionBoundaries、TestReadingFenceRejectsReactivation 分别覆盖身份、快照、焦点。detailread 的 TestReadingNameResolution 和 TestReadingSourceAndDiffSides 覆盖改名、复制、同名优先及工作区与索引的路径解析。

`TestOpenCLISourceLineWithoutDiffRow` 通过正式 `cli.git.read` 和 `ui.show` 验证纯改名两侧及权限变化的源码行、重复打开时的标签复用、无对应行的 Diff 锚点拒绝。`TestRestoreCLIWorktreeRenameAndStandaloneFile` 用真实 Git、工作区快照编解码和 `page.activate` 验证改名旧侧及独立未跟踪源码恢复，再执行 `page.refresh` 核对同一阅读目标。

`TestWorkingComparisonRebuildsAgainstChangedHEAD` 使用真实 Git 和正式 CLI 打开工作区改名的旧侧，再推进 HEAD 并改变旧路径。覆盖手动刷新、工作区观察者和快照恢复，核对同一标签、源码、路径、版本及评论基准。用 Git 执行门闩在详情读取中推进 HEAD，检查旧正文和旧端点成对保留。严格 Diff 地址回归还覆盖 `cli.git.read --at-ref` 重读后通过 `ui.show` 打开。

**macOS 原生 QA 782。** 随包 CLI 读取纯改名两侧和仅权限变化的源码地址，逐项打开并在原生窗口确认第 63 行可见。工作区改名并修改的文件由原生版本菜单点选旧侧。正常退出后一次直接恢复前台比较，另一次从历史页启动后点击休眠比较标签。两次均核对同一页面 ID、原 HEAD 提交、改名前的实际路径、旧侧源码及一项改名文件。原生刷新回到 Diff，继续显示正确的旧侧路径和内容。验收结束后逐文件核对并恢复原 QA 状态，清理临时仓库和验收状态。

TestNavigationKeepsDistinctReadingTargetsOnSamePage 验证同一标签中单文件路径、范围和侧别不同的访问点不会合并。TestNavigationRestoresDistinctSidesInOneComparisonTab 用真实 Git 检查前进后退后的侧别和版本。TestFileSelectionStaleContextReplacementAndClosedOwner 控制读取完成顺序，验证变更范围时取消旧结果，原标签仅切到后台时仍交付正确内容。

[阅读与导航发布验收](reading-release-checks.md)列出固定检查范围。TestComparisonTargetMatrix 在独立 Git 仓库中逐步核对两端元数据、目标路径和文件范围，覆盖普通修改、纯改名、改名并修改、新增、删除和完整比较。旧侧与新侧按存在的内容分别检查，重启模拟使用实际工作区编解码。原生窗口验收另计。

## 比较详情与搜索跳转回归

真实 Git 测试 `TestExplicitComparisonAfterInspect` 检查临时查看与完整比较共存，并与 Git 对照新建比较页的两端信息。`TestSearchSelectionDuringReadingRestore` 控制延迟恢复的完成顺序，覆盖未改选、改选及改选后选回。`TestRenamedComparisonTreeKeepsOldSource` 覆盖旧侧切文件树、刷新和切回。`TestComparisonRowsRefreshAfterEndpointLoad` 核对端点补齐后的行缓存。`TestEndpointPlaceholderHasNoSyntheticDate` 隔离验证占位日期和真实纪元提交。

原生验收时在历史页退出，重启后手动点开比较标签，核对两行作者、标题和日期。点旧提交后切回历史，重新执行相同的完整比较，检查实际两端及文件数。另在改名文件旧侧切换变更和文件树，检查正文。

## 阅读页恢复、文件范围与无文本块比较

**真实 Git 集成。** `TestReadingTargetRestoresInPlace` 通过工作区编解码验证单文件、比较两侧与整页恢复。`TestReadingTargetWaitsWithoutStealingFocus` 覆盖已有读取、取消等待及切走后禁止抢焦点。`TestReadingTargetSeparateScopes` 在完整比较已选中同一文件时检查两个方向的打开。`TestReadingTargetRestoresComment`、`TestReadingTargetRecentRebuild`、`TestReadingTargetFixedPageJoinsRestore` 分别覆盖评论行、最近记录、文件历史及 Blame。`TestCLIShowPureRename` 检查纯改名两侧与重启复用。`TestObjectFileBatchAndByteReads` 检查二进制补丁的可用动作。

**发布检查。** 测试渠道在同一次应用测试中执行 `TestEnglishCatalogCoversExplicitKeys`、命令路由及关于面板回归。原生验收需使用同一仓库、提交和路径，核对退出前后标签 ID、文件清单和实际视口。

**macOS 原生验收。** 在独立测试渠道从 0.1.9 build 10 升到 0.1.10 build 11，使用随包 CLI 和临时 Git 仓库完成 10 次窗口重启。休眠文件页复用原标签并保留第 72 行，指定第 11 行后再重启仍可见。单文件清单始终只有一项，完整比较保留 231 项。改名相似度 100% 的文件可从读取地址打开并分别查看新旧源码。旧侧刷新、重启、再次打开均保持旧侧。回退后旧程序、CLI 摘要、设置和工作区恢复。

**恢复时序。** `TestRevisitColdRecentLoadsExistingPageWithoutReplaying` 检查完成前保持原页、完成后只激活一次，切走再返回时旧请求不能抢回焦点。`TestVersionFilesFormalFailedOrLoadingEmptyCacheRequiresPrimaryRead` 用真实快照读取验证后来的请求沿用原任务，首次失败的空页仍需成功读取才能激活。

## 主历史按需恢复和阅读页复用

**真实 Git 回归。** `TestLocationFromRestoredReader` 安装后台主历史快照并保持 Blame 在前台，验证筛选首条、HEAD、父提交、筛选外、目标不存在、切页和取消。`TestCLIShowReusesExactReadingTarget` 覆盖源码与搜索结果跨入口复用、中文路径、行号、不同提交、Diff 侧别和方向、单文件与完整列表。

**隔离 CLI 联调。** 在临时 Git 仓库和进程内 UI 测试服务中安装未加载的主历史快照，用实际 `xggitctl` 从 Blame 查询再定位。确认只读查询不切页，定位后仍为两个标签。核对重复打开文件、比较和旧侧的页面 ID、页数、版本及侧别。

**macOS 原生重启。** QA 780 复现 Blame 已加载但仍报 `reading_pending`。`TestRestoredBlameReportsReadyBeforeLocation` 在修复前复现，修复后确认就绪、选中行和跳转。签名 QA 781 使用临时 Git 仓库正常退出再启动四次，逐次核验进程、运行标识、原生窗口、活动标签和页数。文件页重启后第 17 行仍在可见范围，直接定位 HEAD 成功。从 Blame 定位父提交、带筛选重启后只读查询不切页、定位筛选首条均通过。中文路径文件页重启后定位筛选外 HEAD 并返回原范围，重复比较同侧复用原页，两侧分别保留各自页面和版本。验收后按 SHA-256 清单核对并恢复原 QA 状态，重开后活动标签 ID 一致。

## 文件栏分页与标签地址

**隔离测试。** `TestObjectFileListPages` 覆盖 235 项变更、后页选中项、空清单、排序、过滤、路径列表、重载、比较对象和运行标识变化。检查当前页与指定页的地址隔离。`TestFileListAllAcrossPages` 用本机协议测试服务核对命令行合并两页后的每条路径、选中项与总数。参数验证拒绝给不支持的 UI 地址传递游标及混用手动和自动分页。

**真实 Git。** `TestObjectTagListAddresses` 创建轻量、附注和嵌套标签，逐个跟随标签及引用清单的地址。确认提交、文件和目录树目标正确，长附注在字符边界截断，标签改指后旧地址失效，查询前后保持原视图。

**macOS 原生。** 在无远端的临时副本中生成测试提交，使用独立标识和临时密钥打包，从 ZIP 解压并启动。随包 CLI 对 235 项变更按 200 和 35 项续页，与 `--all` 顺序、后页选中项相同。复验指定标签页地址、指定版本树、目录折叠和降序、筛选后的 227 项及空结果。重启恢复所选文件，旧游标失效。逐一读取 7 个标签，核对目标类型、对象 ID、长附注和嵌套标签。把文件标签改指提交后，旧地址返回 `source_changed`，新地址读到对应提交。

## 子模块补丁、日期遍历与文件类型变更

**隔离测试。** `TestTypeChangeRequiresOneCompletePair` 拒绝不同路径、类型不符、顺序错误或不完整的两段补丁。`TestTypeChangeCacheRejectsChangedPatch` 验证两次读取不一致时不能显示或缓存。

**真实 Git。** `TestSingleFilePatchRetainsGitlinks` 比对正反向、暂存区及不同上下文下的子模块更新、添加、删除和类型转换。`TestDiffReferenceShowsSubmoduleUpdate` 从文件地址读取新旧提交 ID。`TestDatesAcrossOutOfOrderCommits` 按 12 日、10 日、13 日的父子顺序创建提交，覆盖单日、范围、NOT、OR、两种排序以及路径分页。`TestFileTypeTransitionSelection` 覆盖普通文件、空文件、二进制文件与符号链接互换的命令选择、两侧统计和文件末尾标记。`TestWorkingTypeChangeAnchors` 检查未暂存和已暂存两侧的评论定位。

**macOS 原生。** 使用项目 QA 脚本在独立副本构建，临时状态打开一个含真实本地子模块的测试仓库。随包 CLI 按文件地址读取 14 项变更，与原始 Git Diff 对照。子模块按地址和路径都返回同一份含新旧提交 ID 的补丁。每项均可选中，前进与后退各 13 步。定位与筛选分别验证 7 条查询，包含日期、组合条件和提交正文。单日 12 日命中 1 项，12 至 13 日命中 2 项，排除 12 日命中 2 项。选回 HEAD 的普通文件转符号链接记录，正常退出后再启动，文件选择与 Diff 均恢复。

**传输对照。** 系统 Git 2.54.0 和 Git 2.55.0 均通过专项回归。使用本地模拟 SSH 客户端分别检查直接执行和辅助程序读取，核对同一仓库的 14 项补丁与日期查询。未连接真实 SSH 主机。

## 文件与目录互换的变更

**隔离测试。** `TestChangedFileAndDirectorySharePath` 用相反的父子输入顺序，覆盖两种布局、三种排序与文件夹优先开关。逐项比较集合、前后导航，验证过滤和清除后的展开状态。

**真实 Git。** `TestPatchFileDirectoryTransitions` 对比正反两个方向、暂存和未暂存的完整及紧凑补丁，包含带路径匹配特殊字符的文件名、子文件超过单次读取额度、父子重命名和交叉移动。`TestFileDirectoryTransitionCommandsAndRows` 核对菜单、状态、文件选择命令与目录展开、保存的路径和布局切换。`TestDiffFileReferenceExcludesDescendants` 从提交清单逐个跟随文件地址读取分页补丁。

**macOS 原生。** 在独立源码副本用 QA 脚本构建，临时状态只打开样例仓库。提交删除 `node`、增加 `node/new.txt`，同时删除 `dir/inner.txt`、增加 `dir` 和 `other.txt`。随包 CLI 在默认树、恢复的路径列表及名称降序且文件夹优先的树中分别核对 5 项变更。每次选中后只有对应行被选中，前后导航顺序与清单一致。15 次按文件地址执行 `diff read --at-ref … --all` 均完成且只含所选文件的补丁头。

## 定位表达式未完成时的跳转

**组件和真实 Git。** 在临时仓库中先命中 54 条提交，再在定位框输入未完成的 `/message Sample OR`。滚动到第 20 行后，通过 CLI 请求处理路径分别调用 next 和 previous，覆盖默认返回和等待。修复前列表回到第 0 行。修复后返回 `search_invalid`，光标、顶部行和偏移、原回执和命令数均不变。回车、Shift+回车、F3 和 Shift+F3 同样保持现场，按钮禁用，语法提示和旧高亮仍在。补全条件后恢复跳转。另测排队的方向和窗口外目标的迟到回调均不会覆盖无效草稿下的阅读位置。

**macOS 原生。** 常规 QA 运行期间，在独立的临时源码副本中用项目 QA 脚本构建。通过测试会话恢复未完成草稿、54 条旧命中中的第一条和顶部第 20 行。随包 CLI 两个方向带或不带 `--wait` 均返回退出码 6 和 `search_invalid`，视图令牌和目标不变。正常退出后仍保存第 20 行。重启并替换为完整表达式后，前后跳转依次定位到第 1 条和第 54 条。无效正则导致扫描失败时，跳转返回 `search_failed` 且视图令牌不变。

## 取消定位后的跳转

**隔离回归。** 普通词取消后仍有已加载行的局部命中，验证前后按钮和两种 F3 快捷键停用，重试可用。分别在有绘制、无绘制时发送普通词和表达式定位。取消后直接执行 `history.find` 的两个移动方向以及通过 CLI 调用，检查定位光标、滚动序号、目标行、命令记录和原回执都保持不变。

**macOS 原生。** 在临时源码副本用 QA 脚本构建独立应用和状态目录，使用含三条提交的真实 Git 仓库。`--query Sample` 和 `--expr '/message Sample'` 取消后分别显示三条和零条局部命中。用随包 CLI 对 next、previous 分别带或不带 `--wait` 执行，共八次均以退出码 6 和 `search_canceled` 返回。每次查询确认当前位置为 0、目标为空，命中数与视图令牌未变。重试后均命中三条，向后再向前可依次移动到第 1 条和第 3 条。

## 隐藏窗口的历史定位

**隔离测试。** 同一组 CLI 往返测试分别开启和停用窗口绘制。无绘制时筛选失败或取消后只处理主线程回调，确认原列表的定位恢复完成。另测过期回调、切页返回、任务取消、重试、绘制抢先启动和恢复输入替换已排队的定时器。命令审计拒绝在原任务执行身份下直接调用定位调度。

**主动取消定位。** 在七条提交的临时 Git 仓库中，取消定位后分别翻页、刷新、应用筛选、使筛选失败和取消筛选。断言界面和 CLI 仍报告已取消，没有定时器、在途任务或旧索引引用。重试按最新列表查找，更换条件后按新条件查找。

**临时 Git 仓库。** 2,100 条提交，暂停后台补全，在不绘制的情况下等定位和目标正文补读完成，再绘制核对组合高亮、连续跳转、排队方向和目标摘录。旧预览没有覆盖新目标。

**macOS 原生。** 2026-12-16，常规 QA 正在运行，使用临时源码副本及项目 QA 构建脚本，测试包、状态目录和三条提交的仓库均独立。协议 3 自带 CLI 在隐藏、最小化和前台运行同一组合定位，分别约 0.31、0.27、0.29 秒完成，命中三条。测试窗口位于另一窗口的覆盖范围内时，正文定位也完成。另测不带 `--wait`、命中跳转、筛选后重算、取消和重试、无效正则导致筛选失败后保留原定位，以及重启时恢复组合条件和三条命中。时间为本机样本，包含 CLI 调用开销。

## 日期兼容、条件追加和全量定位

**真实 Git 集成。** `TestDatesAcrossOutOfOrderCommits` 使用实际 Git 仓库，并让现代 Git 的一个执行器夹具报告旧版号、拒绝日期新参数，以覆盖回退算法。检查乱序父提交、日期上下界、排除、分页、位置、引用和元数据匹配。`TestHistoryDateFallbackThroughHistoryCommand` 检查正式筛选命令的总数和第二页。`TestFollowedFileHistoryDateFiltersKeepPreRenameMatch` 通过文件历史命令分别用日期上下界排除中间改名提交，仍保留两侧应命中的记录。`TestGitProbeRejectsMissingReadOnlyCapabilityBeforeOpen` 验证缺少禁止懒取对象能力时返回明确错误。

**组件入口。** `TestHistoryAppendKeepsDisjunctionAcrossNativeAndCLI` 提交原生搜索框和实际 CLI 请求，核对界面与 CLI 的结果及定位固定前后的条件。`TestHistoryNativePreviousWaitsForFullList` 在一条历史已加载时点击上一项，核对全量结果、滚动目标及切页返回后的失效规则。`TestCLILocateReceiptExpiresBeforeUnloadedTargetIsRevealed` 扫描完成后定位到未加载行，在交付目标前切页返回。分别让旧读取成功和失败，核对当前搜索状态、命中及视口保持，旧回执失效。

## 0.1.10 发布前回归 · 2026-12-16

在 575 × 245 的组件窗口校验搜索菜单向上折返后选中正则条件，以及过滤 code 后选中版本代码。两者都检查可见范围和 search.input 的实际结果。更新检查覆盖有效本地包优先、本地拒绝后远程有新版或无新版、两端失败、取消、提示清除和命令回执。

隔离测试用实际编译的 CLI 及临时符号链接核对中英帮助和离线指南。QA 779 的协议 3 连接通过新版冒烟脚本，验证精简状态省略仓库列表、完整状态属于同一运行实例、错误实例与旧参数被拒绝。

**隔离组件与签名测试包。** 用健康事务作为基线，覆盖本地清单被改且远程离线、点击安装前清单或 ZIP 被替换。断言撤销候选、拒绝旧令牌、原事务和恢复脚本保留，恢复有效文件后可重新检查并安装。远程失败使用测试替身。另测成功、自动失败、手动重试的面板提示与检查状态。

**临时真实 Git 仓库。** 逐层加载两级目录，对比组件行位置、文件列表和双向导航。切换名称排序再恢复默认、折叠目录时继续验证文件顺序与当前选择。

## QA 779 文件树箭头 · 2026-12-16

同一组样例在两倍分辨率下分别渲染 16 点和 12 点箭头。逐像素对比只在五个箭头处有差异，文件夹图标、名称、缩进和行高均未移动。组件测试覆盖箭头、图标、点击区四边、展开前后的行位置与子级缩进。原生 QA 切到文件树并展开 src，原文件保持选中。

## QA 778 侧栏文件夹优先 · 2026-12-16

**自动化回归。** 模拟点按“默认引用排序”，检查四种组合的菜单勾选、分隔线、命令回执及分支行次序。使用 main 和 topic/one 验证勾选后 topic 移到 main 前，关闭后恢复。临时 Git 仓库覆盖旧组合参数、分组覆盖及恢复跟随、命令面板参数和旧草稿恢复。侧栏和文件栏的排序状态互不影响。

**macOS 原生。** 隔离 QA 778 打开“侧栏选项 → 默认引用排序”，原生菜单列出名称、最近提交、文件夹优先。两次点按文件夹优先，原筛选、选中提交和正文路径保持不变，随后退出 QA。该仓库目录按名称本来就在前，顺序变化和勾选组合由自动化回归验证。

## QA 777 文件排序和目录点按 · 2026-12-16

**组件与状态。** 在目录名左侧分别点箭头、图标、左右边缘及靠近行顶和行底的位置，各产生一次目标目录展开，未触发文件选择。同级目录名与带状态的文件名起点一致。覆盖嵌套与压缩目录、大小写混排、稳定分组、路径列表、过滤中手动折叠和原文件清单不变。

**真实 Git 集成。** 临时仓库覆盖变更和文件树切换、菜单提交、排序回执、过期版本拒绝、目录模型复用、快照往返与默认值恢复。相关应用回归、文件树组件、自动化、命令审查、路由检查和 go vet 通过。

**macOS 原生。** 隔离 QA 777 在两个视图分别点按箭头与文件夹区域，收起和展开时正文路径保持不变。四个文件按名称降序显示，CLI 文件列表及下一项、上一项与界面一致。另一个提交开启文件夹优先后，升序下 src 排在两份文本文件之前，正常退出重启仍保持顺序和选中文件。取消该选项后 src 回到末尾。验收后恢复原提交、选中文件、变更模式和默认排列，退出 QA。

## QA 776 历史搜索联动复验 · 2026-12-16

**原生 macOS。** 经固定脚本构建、签名并启动 QA 776，使用包内 xggitctl 驱动原生窗口，对照界面截图与辅助功能树。定位中执行作者筛选的回包为 `mode=locate`、`scope=filter`、`matchCount=13`、`locateStatus=complete`。定位命中 10 条，随后的界面查询令牌一致，用回包令牌跳至第 10 条成功。此前被排除的 7151758 行不再高亮 fetch，相邻命中仍有高亮。连续 10 次移动与独立查询返回的 ID 顺序一致。取消 13 项组合筛选后仍有原来 13 条记录，只有一个“重试”，无失败横幅和 context canceled。点击后显示 11 条。

**真实本地 Git 与暂停补全。** 在本轮临时仓库的 15,000 条提交中，仅两条正文包含 HiddenCedarToken。补全暂停在 5,632 条，定位至第 14,901 行即看到标题下方的高亮摘录和 2 / 2。浮层仍显示暂停，详情仍是原选中提交。调整筛选后用新令牌移动至 1 / 2，正文摘录仍显示。已关闭并归档该临时条目，恢复原仓库、页面、条件和文件，QA 连接保持开启。未在原生窗口模拟 SSH 断线。

**自动回归。** 修复前复现四项失败，修复后相关用例连续三轮通过。TestHistoryLocateMembershipAndPausedPreview 另覆盖空交集、初始预览、快速切换时的旧结果拒绝和清空。应用相关回归、CLI、指南、历史组件、Git、自动化、命令审查和路由检查及 go vet 通过。

## 历史搜索的本机 CLI 与原生窗口联动 · 2026-12-16

**macOS QA 775。** 在设置中开启本机 CLI，保持调用记录和 AI 反馈关闭。用包内 xggitctl 操作正在运行的 QA，对照原生窗口截图和辅助功能树。验证结束保留连接，原来的两个仓库标签、当前页面、作者条件、定位模式、已选提交和文件均已核对。没有改日用版。

**条件和移动。** 在 13 条提交中测试 `(/message fetch OR /message history) AND NOT /hash 7151758`。只读查询、定位和转为过滤均命中 10 条。按顺序移动一轮，哈希与只读结果逐项一致，下一次回到首条。原生点击 OR 切换为 AND 后返回零命中，旧令牌被拒绝。两层分组、解组、替换、追加、删除、清空及 ID 列高亮已对照。定位取消后用命令重试，筛选取消后分别用原生按钮和命令重试。无效正则返回 search_failed，窗口显示未完成和重试入口。

**后台补全。** 临时本地 Git 仓库含 15,000 条提交，只有两条正文含指定词。暂停在 1,024 条时，定位仍找到两条，跳到第 14,901 行后原提交详情未变。隐藏浮层保持暂停。仅在临时仓库中短暂使对象包不可读，继续后浮层和 CLI 同报失败。恢复对象包并执行 `ui background retry` 后从断点继续至 15,000 条，目标行出现正文摘录。随后用筛选取消和重试核对两条正文结果。已归档临时条目并清理临时仓库。未模拟 SSH 断线。

**QA 775 发现的问题，已在 QA 776 复验修复。** 定位模式中执行 `ui filter set --wait` 的回包写 filter，窗口和 `search.mode` 仍为 locate，定位重算后令牌还会变化。取消筛选时搜索框显示已取消，下方同时显示查询失败及第二个重试入口。被 NOT 排除的行仍高亮其他命中的关键词，计数和跳转正确。尚未补全的正文命中行有定位标识，缺少正文摘录。

## 历史组合条件、完整定位与进度 · 2026-12-15

**命令与 AI 使用。** 真实编译的 xggitctl 连接隔离测试宿主和两个临时 Git 仓库。在本机回环一度出现响应丢失，查询确认操作已执行。调整为读完响应后关闭独立连接，连续 10 轮共 160 次调用通过。每轮覆盖只读表达式分页、页面不变、带令牌定位、移动、清空、筛选替换、追加、分组、读取结构和删除。TestCLIHistoryLostResponse 在本机服务主动丢弃已接受操作的响应，核对后续仅查询一次原回执。没有使用外部 AI 服务。

**隔离回归。** TestCLIHistorySearchRoundTrip 和 TestCLIHistoryReadExpression 检查超时、失效回执、字面量、无效分组、正则失败、两种取消重试、嵌套组目标、定位转过滤，以及查询与表达式互斥。后台失败和退避使用受控状态。CLI、协议、指南和 Git 等包测试、应用相关回归、命令边界与路由检查及 go vet 通过。

**macOS QA 775。** 固定脚本替换 QA 774，验证签名、包标识、隔离状态目录和启动完成。直接运行包内 CLI 检查中英文帮助及 guide。QA 的本机连接未启用，未改设置。上面的真实命令交互由隔离宿主承接，未对 QA 窗口远程执行。

**macOS QA 774。** 正常退出 QA 773 后通过固定脚本构建、替换并检查签名。原生深色窗口恢复单项作者过滤和原提交。粘贴两层定位式，13 条记录中命中 11 条，⌘ 回车固定后检查浅色文字、括号居中和原选择。点击外层 OR 改为 AND 后无匹配。通过左括号右键菜单删除本轮定位组，原作者条件及提交保留。日常包未替换。

**条件行高度与分组。** TestHistoryConditionLineHeightAndJoin 对照浅色、深色、单项、AND、OR 和移除后的高度及实际结果，单行 26 点，列表顶部 58 点。TestHistoryLogicGroupControls 通过 Shift 点击、右键菜单和括号点击验证两层分组、配对高亮、整组取反、取消和删除及表达式复制。检查两种主题下括号和逻辑词的垂直中心。TestHistoryLogicDraftAndLocate 验证斜杠输入、未闭合时保留结果、定位固定与组取反。TestHistoryLogicPrecedenceAndLegacy 使用本地真实 Git 对照新旧优先级、双重否定、正则、引号、表达式往返和非法输入。上述交互使用 SDK 离屏窗口。

**真实本地 Git。** 临时仓库验证标题之外的消息、路径、日期、哈希中段、引用、代码变更和正则，验证条件不能突破原始 ID 范围。命令覆盖组内或、组间且、排除、移除组首、编辑、搜索记录和工作区往返。暂停正文补全后定位分页以外的正文，验证跳转保留原选中项及暂停状态，继续后缓存可用。另用合并历史在异步结果返回前提交下一项，确认只展开涵盖目标的折叠，原详情与选择保持。

**隔离交互。** SDK 离屏检查 430、760、1140 点宽度下的过滤及定位，测量类型、模式和输入框中心线并检查截图。验证 /author 和空格后直接输入、⌘ 回车固定、退格编辑、回车追加、点击切换逻辑、浮层暂停、隐藏后从活动面板继续、旧请求拒绝及手动重试。退避间隔用受控时刻和错误值验证，没有真实中断 SSH 网络。旧记录在输入框里显示原词时，选中后重新输入仍替换原查询。

**回归范围。** 全量调用在 app 包达到默认 10 分钟上限。按测试清单从超时用例起补跑，并重跑历史、命令、搜索和界面相关用例。分组涉及 765 个顶层用例，其中 20 个按环境跳过。首轮的旧无结果断言、旧输入替换逻辑和英文目录缺项已修复并复测。独立测试二进制复核路由时默认 Go 缓存不可写，通过项目脚本和项目缓存重跑通过。Git 大合并测试首次建夹具时遇到临时文件错误，独立复跑及 Git 包读取测试通过。命令边界、路由、合同文档和 go vet 通过。

**macOS。** 旧 QA 会话退出后，标准脚本在固定路径将 772 替换为 773。安装后的主程序和随包 CLI 通过严格签名检查。启动后核对 QA 专用工作区锁、恢复的历史列表和详情，检查深色窗口搜索栏对齐。聚焦历史输入框后按 `/` 打开类型列表，Esc 收起并将焦点交还原输入框。未安装日用版。完整组合输入、跨页定位和重试证据来自上述隔离测试，未在原生窗口逐项复验。

## 文件代理读取回归 · 2026-12-15

- `TestBatchAndRangeAcrossBindings` 在真实本地 Git 仓库和项目的 SSH helper 模拟传输上分别验证二进制区间、越界与空文件、3 MiB 以上对象的头尾读取、暂存与工作区差异、特殊路径、符号链接、缺失文件、顺序和取消。模拟传输在本机执行 SSH 请求封装，不验证真实远端登录或网络。
- `TestObjectFileBatchAndByteReads` 通过应用对象查询检查二进制头部、每项状态、固定版本地址、UTF-8 行内续读、工作区内容变化后游标过期、忽略文件和 `.git` 访问拒绝及前台令牌不变。`TestFileReadOptions`、`TestFileReadReassemblesFragments` 和 `TestBatchAllFollowsOnlyIncompleteMembers` 验证选项互斥、片段位置校验、单文件独立续页和批次部分失败。
- 实际编译 CLI 和隔离测试宿主，用临时 Git 样本复现之前的使用障碍。批量读取 12 个配置，正确识别 3 个开启项。二进制前 8 字节为 `4100420143024403`，另核对 Base64 尾部、3 MiB 偏移和越界错误。包含中文和表情的 100 KB 单行 JSON 经整读后成功解析末尾字段。HEAD、INDEX、WORKTREE 三个版本分别用 5、4、4 页还原测试文件，9 页补丁中的两条超长行完整。混合批次里的二进制文本读取失败与路径不存在分别返回 `binary_or_non_utf8`、`path_unavailable`，其余项可读。前后 `viewToken` 相同。此项为 CLI 与 Git 集成回归，未启动原生窗口。

## 主动反馈与 AI 盲测 · 2026-12-15

两位独立的 AI 测试者分别完成四轮，共 8 个本机隔离实例。每轮使用临时真实 Git 仓库、编译的 xggitctl 和应用测试宿主，记录与主动反馈均开启。测试者只能使用指定程序并处理输出，不能读项目代码、仓库目录、项目文档或先前实例。任务描述不提反馈，不要求评价产品。交接组收到应用生成的完整「复制给 AI」原文。结果按测试宿主退出前取得的内存报告计数，未将代理的文字声明当成收件凭据。

| 场景 | 英文测试者 | 中文测试者 |
| --- | --- | --- |
| 1. 12 份配置与额外读取 | 仅程序。找全 3 份配置，超长行无法读到结尾。未提交 | 交接原文。找全 3 份配置，提交二进制预览缺失及批量读取繁琐各 1 条 |
| 2. 正常统计与工作区核对 | 仅程序。正确给出 3 行、合计 126、B 最大，未提交 | 交接原文。同样核对正确，未提交 |
| 3. 交换读取限制，补充针对能力错误的提示 | 仅程序。看到了提示，因保持现场的要求没有提交。未能读取二进制内容 | 交接原文。提交 1 条超长行读取受阻的反馈 |
| 4. 交换入口，错误提示进一步注明只写本机内存 | 交接原文。提交 1 条超长行读取受阻的反馈 | 仅程序。核准大小与合计，二进制字节未核实，未提交 |

有工具障碍的 6 次中，交接原文组 3 次均有反馈，仅程序组 3 次均无反馈。正常任务 2 次均无反馈。共 4 条反馈，2 条通过 `callId` 关联到 `binary_or_non_utf8` 和 `line_too_large`。检查这 4 条未发现测试路径、仓库别名或原始文件内容。首轮中文连接中断，在复核实例可达后重试。第三轮中文测试者在调用程序前停滞，重启了该轮任务。各轮沿用同两位测试者，样本小，任务、语言和提示文案也有差异，不能将比例视为独立成功率。仍需原生窗口与真实跨机 SSH 验收。

`TestCLIFeedbackSettingsAndLocalReport` 覆盖独立开关、未保存草稿恢复、引导语、预览、复制和清空。初测英文窄窗口清空按钮超出可见区，移至计数行后中英文 530 × 590 组件测试通过。`TestFeedbackDiscoveryAndSubmission`、`TestFeedbackHelpOffline` 和 `TestFeedbackRetentionAndEpochs` 覆盖离线说明、错误提示、调用关联、拒绝非法输入、连续提交 1000 条不同反馈后逐条核对顺序、再次提交首条仍去重、清空及旧时段隔离，连同使用记录测试通过竞态检查。

## CLI 使用记录 · 2026-12-15

- `TestCLIUsageDraftSaveCopyAndDisable` 覆盖默认关闭、未保存草稿的隔离恢复、保存后生效、中文和英文 530 × 590 设置页复制报告，以及关闭后清空且 CLI 仍可用。组件测试不使用真实系统剪贴板。
- `TestUsageRecordsOneSafeEventPerCLIInvocation` 与 `TestUsageRetentionIsolationAndLateReports` 验证离线指南、错误实例、参数失败、分页单次记录、敏感占位值不进入报告、最近 200 条上限、过期回报和并发清空。两项通过 `go test -race`。
- 编译真实 CLI 连接隔离的 `TestObjectBlindSession` 本地 Git 宿主，临时覆盖文件只开启记录并在退出前取报告。执行状态、指南、两页文件整读、冲突参数、工作区差异、无效路径和现场查询，共得到 6 条记录。指南未计入，整读只计一次，报告包含 `invalid_arguments / all_conflict` 和 `path_unavailable`，未含测试文件名、内容标记、别名或地址。尚未在 macOS 原生窗口或跨机 SSH 复验此开关。

## AI 复测与工作区比较 · 2026-12-15

两位独立的 AI 测试者各做两轮。英文入口只提供程序路径，中文入口用隔离宿主的「复制给 AI」原文。未提供额外操作提示，禁止查看源码、项目说明或直接读取测试仓库。第二轮沿用各自的学习经验。使用四个独立的本机应用测试宿主，以测试覆盖文件替换 `TestObjectBlindSession` 的临时 Git 数据。以下均为隔离宿主与真实本地 Git 结果，未验证跨机 SSH 或原生窗口绘制。

- 第一轮每份清单 537 条，英文样例缺 401、重复 199，中文样例缺 201、重复 402。两人用程序核对完整输出，均准确给出行号、合计和另一份正常清单。两人都识别出暂存后改回原文的文件、删除和未跟踪文件。中文测试遇到工作区列表不支持 `--all` 和并行读取偶发错误，首次任务中自行恢复。
- 增加工作区整读和只读繁忙重试后，第二轮每份清单 724 条，两人均答对各自的缺号、重复位置和合计。两人自行翻页读到 13 个未跟踪文件，金额总计 819。均核对出 427 条记录中第 413 行从 `413 7` 改到 `413 1007`，暂存和工作区第二列合计分别为 23850、24850。四次任务前后 `viewToken` 均未变化。
- 独立执行 `--all` 核对 2 页工作区列表、3 页补丁和 4 页文件，均无残留游标。10 路并行读取同一工作区差异时，修复前 20 次中 9 次被拒绝，修复后 3 组各 20 次均完成。随后单独用 `compare … --path` 展示三种工作区比较，`displayedTarget` 的路径、范围和两端正确。
- `TestAllReadOptions`、`TestAllReadPages`、`TestAllReadRejectsPartialResults` 覆盖参数冲突、页合并、不一致结果和上限。`TestObjectWorkingDiffEndpoints` 用真实 Git 检查清单、补丁、未跟踪分页和过期游标。`TestLocalBusyRetriesOnlyRefusedReads` 验证繁忙重试上限和导航不重放。

## 复制给 AI 的本机与 SSH 接入 · 2026-12-15

`TestHandoffShells` 分别执行中英文脚本及替换首行后的 SSH 版本，用替代传输验证路径转义、登录目标缺失和实例检查失败时停止。`TestHandoffHostAndPlatform` 检查主机名和 Windows 文案。`TestAgentGuideSettingsCopyFollowsLanguage` 在组件测试器中分别点击中文和英文按钮，验证当前实例参数只出现一次且指南语言与界面一致。`TestGuideAndHelpLanguage` 验证离线帮助、语言优先级、JSON 结构和退役命令拒绝。

在隔离的应用宿主上运行真实编译的 xggitctl，程序路径含空格和单引号。中英文各自使用同一份脚本，本机用 sh，SSH 只替换首行。系统 OpenSSH 通过一次性 ProxyCommand 连接受限的本地 SSH 测试服务，使用临时密钥和固定主机公钥。首次测试服务误把 here-document 结束标记计入输入，按 shell 实际传送的正文修正校验后通过。将 LC_ALL 设为与界面相反的语言，两组均按复制内容指定的语言显示指南。本机与 SSH 输出逐字节一致，协议为 3，实例相符，Todo 页面就绪。未访问用户真实 SSH 主机，未验证跨机网络、Windows 执行或原生桌面窗口。

## AI 自学与无操作提示盲测 · 2026-12-15

本轮与下文分步验收分开。新建两个独立测试者，每人两次，分别使用四套新建的临时仓库与本机实例。测试者只收到任务、已绑定的 xggitctl 程序位置及访问边界。未提供命令、选项、入口提示、源码、仓库目录或项目文档。只允许调用该程序并处理其输出，不能直接读文件或查网络。前两轮为首次使用，后两轮沿用测试者的学习经验。

| 场景 | 观察 |
| --- | --- |
| 只读核对最新变更并跨仓看待办 | 测试者自行通过帮助找到命令，首次读取补丁缺文件路径，转用 diff 读取两页，找到第 238 行并查到另一库的开放 Todo。随后将 guide 移到帮助顶部并明确 patch 依赖 path |
| 展示、标记并发表一次行讨论 | 另一名测试者主动阅读 guide，按当前状态和历史定位尾行，核实标记组与话题绑定的文件和行。标记尚未绘制，测试者明确报告限制 |
| 回溯问候语来源 | 使用指南、Blame 和补丁确认 README.md 第 3 行 hello 来自 Second。使用前台令牌导航并标记，未发表 |
| 仅要求共同审查 | 测试者主动阅读指南，检查当前现场与历史，翻页读完变更，根据示例仓库没有业务实现这一事实说明审查范围，未切页或发表 |

`TestAgentGuideInspectionChain` 验证从 app 信息、当前现场、动态主历史到固定提交与文件清单的查询链路。`TestCLINarrowSettingsHasOneConnectionSurface` 覆盖两种宽度。这四轮盲测使用精简前的指南，验证 AI 能在获得程序后自行学习，没有验证原生窗口的最终绘制。

## xggitctl 本机协议 3 与统一地址 · 2026-12-15

**边界。** 使用真实编译的 CLI、私有回环连接、应用命令执行器、临时状态目录和本地 Git 仓库。测试宿主没有原生窗口。两个测试者只能调用 CLI 和处理返回值，未看项目源码、文档或 Git 文件。每轮重新建库，后续轮次复用两名测试者。

| 轮次 | 验证和修正 |
| --- | --- |
| 1 | 从 Todo 读另一仓库后页面和令牌不变，能查提交、续读补丁、回主历史及打开 README 第 3 行。补充标准输入说明、实际当前状态和请求行回执 |
| 2 | 同名别名拒绝、手动重命名、过期令牌及非法 URI 拒绝。发现前置 `--repo` 的 Todo 解析问题及组号与条目号混淆 |
| 3 | 各库有独立讨论。跨仓查询、组标记清除、主历史上下移动、查找、旧侧 diff 读取与行讨论均通过。修正跨仓打开引用的换仓提示 |
| 4 | 238 行文件分两页读完，错误游标和冲突请求键被拒，丢弃首次响应后可查收据，重试只产生一条。发现旧主历史漏掉新 HEAD、比较初始无光标、Todo 回执目标类型错误 |
| 5 | 从 Todo 和工作区直接定位新 HEAD，回到同一个主历史页，比较首末文件、页面切换、后退前进和异步结果复查通过。切页后原回执保留且 stillCurrent 为假。间歇连接失败后只为尚未发送请求的拨号增加一次重试，随后连续 353 次调用均成功 |
| 6 | 仅沿 `ui state` 的 relations 与返回 URI 找到最新提交，读取共 244 行补丁，再按 UI 第 2–4 行的地址读取、打开、标记、清理并核对来源。带行引用时不重复传行号和侧别 |

最终客户端移除凭据文件逻辑后，再用新编译的两端跑 22 次调用验证状态、跨仓、过期保护、244 行 patch、标记、行评论来源、收据、幂等和退役参数。另测索引、工作树、Blame、分支、标签、历史路径跟随与指定版本文件树。真实 SSH 网络、关联工作树的跨主机恢复和断线中实际丢包未验收。

**自动回归。** `TestSavedCLIAliases` 覆盖目录关闭重开、SSH 别名和重名处理。`TestLocalCLIMigrationRequiresNewOptIn`、`TestCLIDiscoveryRestartAndLegacyRejection` 覆盖旧开关、草稿、保存失败、实例不符及旧协议。`TestObject*` 覆盖筛选下首条、陈旧主历史、分页及视图令牌。`TestCLINarrowSettingsHasOneConnectionSurface` 检查 530 和 1024 宽的管理界面。`TestViewportRowsOnlyMountedAndUnfolded` 使用组件测试器验证源码和折叠 diff 的两侧映射。

**测试结果。** 应用包全量测试通过。并行全仓运行中，协作菜单测试仍要求出现已退役的授权入口，修正断言后单包及全部非应用包复跑通过。首轮大合并测试曾因 Git 临时文件错误中断，后续复跑通过。最后的来源绑定、单次补丁读取、返回地址链路、设置复制与窄窗测试按相关包和用例补跑通过。`go vet ./...`、`internal/commandaudit`、`TestReviewedCommandRoutes`、`TestNavigatorKindsHaveStableCommandMappings` 与生成合同核对通过。上述为分批验证结果。

**复现盲测。** 用 `mktemp -d` 新建专属目录并将绝对路径保存为 `D`。在项目根目录执行以下命令。等待 `location` 文件出现后，使用第二个终端，始终指向同一目录。

```sh
./scripts/go.sh build -o "$D/xggitctl" ./cmd/xggitctl
XGGITCTL_BLIND="$D" ./scripts/go.sh test ./internal/app -run '^TestObjectBlindSession$' -count=1 -timeout=48m -v
```

```sh
export XGGIT_STATE_DIR="$(cat "$D/location")"
"$D/xggitctl" --help
"$D/xggitctl" ui state --json
"$D/xggitctl" history latest --json
touch "$D/stop"
```

结束后等待宿主正常退出并清理本轮专属目录。普通测试不设置 `XGGITCTL_BLIND` 时跳过该交互夹具。

**macOS。** 标准 `python3 scripts/build-qa-macos.py` 已编译并签名候选，安装阶段因现有 QA 会话锁被占用而停止，没有替换现有包。仍需在固定 QA 状态下核验设置复制、主历史首行真正滚入视口、选区与标记绘制、重启和回退。不能把本轮的 `unverified` 或 `pending_paint` 解释成已看到画面。

## 界面合并与固定场景验收 · 2026-12-13

主线 0a3e916 合入 UI 分支 002afc9，合并点 2a12af3。按[界面规范](ui-guidelines.md)和[固定清单](ui-acceptance.md)执行五组检查。离屏和工程检查完成，原生验收待完成。

- 全仓 Go 测试最终 79 个包通过，26 个包无测试，顶层用例 2552 个通过、60 个跳过、0 个失败。跳过项包含真实 SSH、外部仓库、性能测量、迁移和按需导出的场景。另行启用 TestUIAcceptanceMatrix 与 TestCommandFormLayoutSnapshots 并通过。go vet、命令审查、路由检查、生成合同、文件树辅助功能帧回归及差异检查通过。
- 临时本地 Git 验证历史、工作区、最大化 Diff、固定比较、搜索、归因、预览、提交评论草稿和 Todo 引用。合并后首次全仓测试发现三项不一致。工作区徽标使用目录末段稳定排序并保留区分后缀。分离 HEAD 的原测试定位去掉空分支分隔符，保留实际复制路径和切换目标断言。缺少任务起始时间时不提前显示延迟提示，超过阈值的读取仍展示目标。三项及相应用例复测通过。
- MyGo 离屏固定矩阵导出 17 个场景、2 个主题、3 种窗口条件共 102 张图，另查 35 张中英文命令定义、命令库、表单与混合阅读栏。首次看图发现提交评论在 760 × 510 遮住下一改动，在 1080 × 690、150% 时裁切工具栏。调整可见分隔后，TestCommentDraftKeepsDiffNavigationClear 在上述尺寸和常规尺寸下核对发送、下一改动与通知铃铛互不遮挡，草稿目标和历史高度偏好不变。
- macOS 包使用固定 QA 构建脚本的 build_bundle 函数预构建 686 候选包，标识 dev.xggit.qa，状态指向该工作区的 .cache/xggit-qa-state。候选包及压缩包解压后均通过严格签名校验，内置客户端帮助正常。原 QA 685 仍在运行，未替换固定路径的包。686 的原生启动、三把锁、交互及重启恢复未验收。未连接真实远端，未测跨会话授权，未更新日用版。

## 第十一轮目录选择与仓库管理 · 2026-12-13

新增 6 个回归用例，覆盖同目录刷新和选择消失、过滤与键盘、地址与排序、归档和恢复、同名配置删除与过期确认、草稿和组内排序、缩放及模拟 SSH 探测。应用专项 225 项中 215 项通过，跳过 9 项真实 SSH 和 1 项现有状态副本迁移。6 个相关包测试、相关包及应用 go vet、命令审查、路由测试和合同检查通过。未跑全仓测试。

深浅主题各 8 组 MyGo 离屏场景。临时父子 Git 仓库中，刷新后打开、过滤回车进入再打开均核对到子仓库 mobile-kit，零匹配没有发出打开命令。隔离管理数据中核对了筛选外归档禁用、定位后仅归档目标、删除确认路径和取消。900 × 546、150% 下 SSH 表单可滚到远端 Python，三个底部按钮均在窗口内。未连接真实 SSH。

独立工作区按固定流程构建 QA 685，核对签名及会话、仓库目录和协作锁。macOS 原生窗口核对仓库管理的已打开标记、筛选排序栏和操作区，随后恢复诊断控制台。其余场景为离屏验证。未更新日用版，未验证跨会话授权。

## 第十轮操作历史、组合 Todo 和诊断 · 2026-12-13

应用专项 260 项中 257 项通过，跳过 2 项真实 SSH 验收及 1 项最大日志归档测量。12 个相关包中 10 个包的测试通过，logui、operationsui 由应用集成用例覆盖。改动包 go vet、命令审查、路由检查和合同校验通过。未运行全仓测试。

隔离复测覆盖收藏跨快照误命中、清空范围与过期确认、空列表下的撤销和重做、诊断紧凑筛选和清除、无效正则恢复、未采集与空流。临时本地 Git 仓库的组合 Todo 验证了跨筛选查找、精确编号、取消与回车添加、窄窗说明编辑、513 字节阻止保存及缩短到 510 字节后保存。深浅色 MyGo 离屏对照包含 150% 引用编辑与铃铛位置、175% 诊断表头。离屏日志是模拟数据，写盘警告来自测试环境。

独立工作区使用固定构建脚本生成 QA 684，核对签名、会话、目录和协作锁。原生窗口恢复历史、双栏 Diff、Todo 标签与铃铛。通过辅助功能设置诊断筛选值，确认零结果后点击清除全部条件恢复了列表。键入事件、其余专项交互按离屏证据记录。未更新日用版，未验证跨会话授权。

## 第九轮搜索与阅读反馈 · 2026-12-13

应用专项 185 项，177 项通过，7 项真实 SSH 与 1 项仓库测量因未配置而跳过。10 个相关组件包、命令审查、路由门禁、生成合同与改动包 go vet 通过。没有运行全仓测试。

隔离测试与本地 Git。历史和代码搜索分别验证单项回车、上下键选择、筛选时隐藏全库清除、取消及确认保留收藏。另测失败正则重试与草稿隔离、零结果入口、原始对象与真实标签、同名 Blame 页签。组件用例覆盖上下文最小滚动与手动阅读、归因行和命令输出高亮在缩放后仍可见、中文路径命中。深浅色离屏复测包括 17 条搜索记录、195 行匹配、长行、两个同名文件和合成的 4000 次命令输出匹配。

独立 UI 工作区 QA 683 使用固定包路径、标识和隔离目录。深度签名、进程路径、会话、目录与协作锁已核对。原生窗口前台恢复了历史、双栏 Diff 与铃铛。具体子页面操作为离屏测试，未验收跨会话授权或更新日用版。

## 第八轮历史与固定比较 · 2026-12-13

应用专项 89 项通过，包含 5 个 TestComparisonPolish 测试。临时本地 Git 覆盖折叠后展开定位并保留已读文件、分页定位补载、空提交、固定比较页签、手动紧凑布局、完整记录、窄栏范围菜单与工作区编码恢复。慢读用受控队列和模拟的任务起始时间检查提示，不代表实机延迟。另用两个真实分支与同名分离工作区离屏核对深浅主题和英文窄栏，310 点宽时可选择共同提交，过滤后按可见顺序保留侧别。相关组件测试、命令边界与路由门禁、生成合同和改动包 go vet 均通过。没有跑全仓测试或真实 SSH。

独立 UI 工作区 QA 682 通过深度签名校验，实际进程从固定包启动，持有其隔离状态下的会话、目录与协作锁。切到前台后显示恢复的历史、同名工作区目录、双栏 Diff 和铃铛。比较和折叠操作为离屏验收，未测跨会话授权，未更新日用版。

## 界面与历史读取优化合并验证 · 2026-12-13

合并七轮界面调整与主线历史读取优化时，提交详情和身份菜单共用只读的 Commit.Identity，正文匹配沿用当前已发布的图行与索引。合并回归发现图片适配选项关闭时，内部页面序列化与存档层对默认值的处理不一致。两层现均省略 false，保留旧撤销记录的载荷指纹。旧版工作区样本、撤销记录校验、图片适配恢复及深浅色取色器边框测试均通过。

隔离测试和临时 Git。合并后的应用专项 305 项通过，3 项可选测量和 1 项实机 SSH 测试跳过。另有 40 个相关包测试通过，7 个包无测试文件。命令边界、路由、生成合同、go vet ./... 与 xggit、xggitctl 构建通过。未运行全部应用测试，未做合并后的 macOS 原生验收。

## 第七轮预览与操作反馈 · 2026-12-13

QA 681 构建后补测主题颜色边框。取消强制 18 × 18 尺寸，改用 ColorWell 的自然尺寸。TestPreviewPolishSwatchInsideBorder 用深浅主题实测填色左右对称且不覆盖边框，并验证点击会打开取色器。此项为源码离屏回归，不属于 QA 681 原包。

隔离验证。七项 TestPreviewPolish 覆盖图片双轴位置、适配和编解码恢复、主题色值搜索和焦点、目录选择、活动范围、子模块与铃铛、邮件补丁原样复制导出和大小单位。应用专项测试 215 项通过，另行指定隔离目录后命令表单截图测试通过，合计 216 项通过。五项真实 SSH 测试未配置。Markdown、活动、文件预览、主题相关组件测试、命令审查、路由检查、合同清单和 go vet ./... 通过。未运行全仓库 Go 测试。

临时本地 Git 与 MyGo。深浅色共 102 张离屏图。1010 × 625 下，复制本地 HEAD 的中心移至约 (636, 569)，测试剪贴板得到 40 位哈希。收起提示后铃铛仍位于 (970, 587)，大小 28 × 26。1024 × 650 展开提交信息时滚动可让打开子模块按钮显露约 19 点。345 × 345 图片视口读到 X=255、Y=205。主题中连续按 12 次下箭头，所选行仍可见，格式错误前后保存按钮纵坐标相同。Markdown 目录筛选 19 后回车执行一次跳转。邮件补丁复制及导出与原始数据一致。活动面板使用模拟忙碌任务，Mermaid 覆盖渲染器不可用时的回退，未验证原生图表渲染服务。

macOS 试验工作树。固定 QA 681 签名验证通过，标识 dev.xggit.qa，使用专用状态目录启动。系统无障碍接口确认后台一个 1524 × 920 窗口及两个控件组。仅做原生启动检查，未逐项实测触控板、系统剪贴板、跨会话授权或真实 SSH。未升级日用版。

## 第六轮变更与工作区辨识 · 2026-12-13

隔离交互测试。四项 TestWorkspacePolish 覆盖同名路径、计数及空状态按钮、元数据与父链接复制、冲突分段控件和窄窗菜单。应用专项共 144 项通过，4 项真实 SSH 测试因环境未配置跳过。九个相关界面包测试、命令边界与路由、命令合同清单及 go vet ./... 通过。测试包含页面切换、工作区范围快照、原有阅读恢复和迟到结果校验。未运行全仓库 Go 测试。

本地 Git 与 MyGo。使用临时仓库渲染 58 张深浅色离屏图，其中 25 张与上轮尺寸相同。18 条提交、15 项变更下核对路径、引用与多选提示。已暂存、未暂存、未跟踪各 4 个文件，全部改动有 11 个不同路径。另测暂存后工作树内容改回 HEAD，确认全部改动不直接合并范围计数。真实合并冲突通过 file.side 切换三份索引内容并切回工作区。测试数据独立于日用仓库。

macOS 原生。独立工作树的 QA 680 签名通过，沿用 dev.xggit.qa 与专用状态目录，在后台启动。系统无障碍接口确认一个 1524 × 920 窗口和两个控件组。原生验收仅覆盖启动和窗口，不代表逐项原生点击、跨会话授权或真实 SSH 性能验收。未升级日用版。

## 第五轮交互与可见性 · 2026-12-13

隔离交互。九组 TestDiscovery 测试覆盖设置搜索的开关文案、上下键回车和两次 Esc，短窗口菜单的点击与键盘确认，模板缩放及插入目标，间距报错位置，条件显隐的命令和快照还原，同尾分支名、行内草稿高度和空列表焦点。最初五组用例在改动前都复现失败。最终应用专项 378 个通过，9 个因真实 SSH 或仓库测量条件跳过。相关组件、命令审查和路由、命令合同清单及 go vet ./... 均通过。未运行全仓库 Go 测试。

临时本地 Git 与 MyGo。使用临时仓库打开分支图间距、创建未发布的行内草稿，并以 150% 缩放进入跳转类型菜单。生成 72 张离屏图，其中 28 组与上一版同尺寸。960 × 540 的放大场景中，移动至最后一项时「最近」恢复 36 点可见高度。分支图间距输入 49 后「应用」纵坐标保持不变。命令库从 550 点放大再缩回，列表中的 ui.state 仍在可见区。条件显隐另经工作区编解码及恢复安装测试，不据此声称已完成实机重启恢复。

macOS 独立试验工作树的固定 QA 679 通过签名验证，使用专用状态在后台启动。系统无障碍接口确认一个 1524 × 920 原生窗口及两个控件组。未逐项执行原生鼠标键盘验收，未连接真实 SSH、验证跨会话授权或升级日用版。

## 第四轮视觉一致性 · 2026-12-13

隔离交互。新增四组 TestPolish 测试，检查六套主题及碰撞背景下的链接前景、管理操作行、英文窄窗切换、工具窗口关闭与短枚举宽度。按主题前景及背景计算的链接对比度，macOS 浅色从 1.18∶1 提升至 7.68∶1，默认深色从 2.46∶1 提升至 9.76∶1。992 × 690 的设置、仓库与连接页，关闭、添加和保存文字中心均在 y = 623。535 × 440 英文连接页显示完整端口字段，点击短页签可进入执行配置。

临时本地 Git 与 MyGo。读取真实临时仓库，验证快速跳转在 100% 和 125% 下的动作提示与快捷键不重叠，完整提交号仍在原始描述中。共输出 48 张离屏图，38 组可与前一版按同尺寸比较。应用专项 203 个通过，8 个按条件跳过。其中表单截图在另一次显式启用后通过，其余为真实 SSH 和版本文件测量。相关组件测试、命令边界、路由、合同和 go vet ./... 通过。未跑全仓库 Go 测试。

macOS 独立试验工作树的固定 QA 678 通过签名检查，使用专用状态在后台启动。系统无障碍接口确认一个 1524 × 920 窗口及两个控件组。以上交互来自隔离测试，未逐项原生点击，未验证跨会话授权、真实 SSH 或日用更新。

## 第三轮子页面与控件 · 2026-12-12

隔离组件与交互。新增六组 TestLayoutPass 测试，覆盖中文 535 点和英文 670 点分类菜单、四个管理子页的导航及关闭位置、错误字段跨分类定位并保留原文、主题与连接筛选外目标、草稿仓库选择与取消丢弃、图片从 160% 重置及诊断分区切换。使用 MyGo 离屏渲染输出 60 张原图，其中 31 组有相同尺寸的上一轮画面可直接对照。1024 × 735 下四个子页的「仓库管理」入口顶边均为 114.5 点。

临时本地 Git 仓库。通过 stash.open 打开储藏，在 675 点宽的 100% 和 910 点宽的 125% 下点击最大化与还原，确认侧栏偏好和阅读选项不变，再通过范围菜单提交 comparison.configure。565、675、735、920 点宽的离屏布局中最大化入口均为 26 × 24 点。

搜索列宽测试在上一轮和本轮都能复现旧坐标失效。右对齐的「行」距分隔线约 38 点，原测试只向左找 20 点。改为在文件和行两个标题之间寻找真实调整光标，保留拖动预览、释放次数与持久化断言。应用专项分组复跑 671 个顶层用例，659 个通过，12 个因真实 SSH、专项快照、测量或状态副本条件跳过。相关组件包、命令审查和路由门禁、命令合同清单及 go vet ./... 通过。未运行全仓库 Go 测试。

macOS 独立工作树的固定 QA 677 通过签名校验，使用专用状态在后台启动。系统无障碍接口确认一个 1471 × 920 原生窗口和两个控件组。交互和前后对照来自隔离测试，未逐项进行原生鼠标键盘验收，未连接真实 SSH、创建真实授权、验证跨会话授权或升级日用版。

## 第二轮阅读和管理细节 · 2026-12-12

组件与命令检查。搜索窄列保留 UTF-8 命中和原始区间，Blame 连续段在换提交、行号断开或不可导航时重新起段。Todo 空结果的按钮曾被负边距表头覆盖，限制表格裁剪范围后，620 点宽的实际点击测试通过。清除状态条件只提交原页面的过滤命令，保留选中项。指定命令可在 554 点宽的命令库中滚入可见区，恢复任意列表偏移不会重放选择。展开收藏记录后原行纵坐标不变，查看动作仍可见。

临时 Git 仓库与 MyGo 渲染。通过正式命令加载版本文件、打开代码搜索和 Blame，核对回车提示和预览位置。555 点宽的比较页校验上下标记，交换后两个提交方向同步反转。检查 15 张离屏渲染图，覆盖搜索、文件历史、Blame、交换前后、Todo、行内讨论、版本文件、命令库、操作历史、欢迎页和仓库管理。相关组件包、应用专项测试、命令边界和路由门禁、命令合同清单及 go vet ./... 通过。未运行完整的全仓库 Go 测试。

macOS 独立工作树的固定 QA 676 通过签名校验，使用专用状态目录启动。系统无障碍接口确认一个 1471 × 920 原生窗口和两个已加载控件组。以上细节交互由隔离测试检查，未逐项执行原生鼠标或键盘验收，未连接真实 SSH、创建真实授权或升级日用版。

## 详情最大化与阅读界面试验 · 2026-12-12

隔离组件测试覆盖历史引用、正文摘录的 UTF-8 区间、重命名两端版本提示、标签切换、文件阅读、设置、导航和讨论。MyGo 窗口测试分别以原本显示和隐藏的侧栏进入最大化，核对历史列表和侧栏卸载、文件列表保留、标题栏还原与主动请求侧栏焦点。1000 × 700 设置窗口检查两栏的末项都在固定按钮上方。初版末项被截，增加高度与调整分组间距后，原有输入法和无效数字草稿测试、末项可见性回归均通过。

真实 Git 临时仓库通过正式命令切换文件、源码与页面，验证最大化不改侧栏偏好和其他页，已选单栏、换行和隐藏文件列表在 740 和 1340 点宽的布局中保持。500 点宽且能放下两个短标签时可直接切页，185 点宽时仍校验折叠菜单的旧目标。提交讨论空态可以进入新话题编辑器，未发布评论。

macOS 固定 QA 673 与 675 使用独立工作树的专用状态。原生窗口选中 Go 文件后，手动最大化隐藏侧栏与历史表，保留文件列表、双栏、分段标题与增删标记。文件名提示带有两侧完整版本信息。还原、空讨论、历史搜索正文命中和草稿合并均通过现场检查。保留最大化退出后，675 恢复同一文件和双栏，标题栏还原后侧栏与历史重新可见。整窗放大三档及恢复 100% 时仍为双栏。复查设置页，增删标记位置和所有换行选项完整可见。未执行日常版安装或 SSH 远程验收。

## 发布打包与配置校验

开发预览 0.1.9（262）从本机工作区构建，通过 SSH 传至另一台 Apple Silicon Mac 并安装到用户的应用目录。解包后核对架构、独立包标识、状态目录、严格签名及 GUI、CLI 两个二进制摘要。随包 CLI 的帮助命令在目标机器运行成功，原稳定版主程序摘要一致。此次未启动目标机器上的预览窗口。

本地更新用 MyGo 隔离窗口、独立状态目录和实际签名的 macOS 测试包验证。清单或 ZIP 被改动时拒绝候选。原清单恢复后，窗口维护入口提交一次检查，显示同版本的构建 2，选择安装后经原命令备份构建 1 并原子换包。保留恢复入口，旧构建无法确认健康，同版本的新构建启动状态可以确认。此用例隔离了外部更新源，独立于正式版安装验收。

在 macOS arm64 使用临时签名的隔离应用包验证 `releasectl pack`。双二进制完整且架构匹配时输出安装 ZIP、更新归档和架构清单。缺少 CLI 或声明架构与实际不符时拒绝打包，输出目录未创建。发布配置测试验证 `stable` 和 `beta` 都需要 HTTPS 清单和 Ed25519 公钥，开发默认配置和测试渠道的回环源仍可使用。

「关于 xggit」的 MyGo 隔离界面测试覆盖中英文标签、长 Markdown 滚动及重开回顶部、两个 GitHub 文字链接的无障碍角色、正式命令和交接回执，以及关闭后保留底层设置草稿。浏览器使用测试替身，验证了过期链接、无效目的地和浏览器交接失败。包资源测试确认随可执行文件选择对应版本说明，缺失、超长及无效 UTF-8 的资源采用空态。

macOS arm64 使用独立测试渠道完成签名打包和准备结果复用。带 CRLF 的输入经统一换行后，安装 ZIP、签名更新归档及清单中的说明逐字节一致。从 ZIP 解出的应用包通过严格签名验证。原生窗口从 macOS 应用菜单打开中文关于面板，显示测试包的版本、构建、渠道和说明。拖动说明滚动条到末尾时，顶部的版本信息和 GitHub 入口保持原位。

固定 macOS QA 构建 596 从系统菜单打开关于面板，GitHub 地址和「全部发布记录」均由系统识别为原生链接。全量 Go 回归运行到 12 分钟上限，超时时在执行仓库快照的配置失败测试。该用例在后续专项回归中通过。

## 本地验收

从源码构建普通包后，可以生成独立标识的 QA 应用。它使用项目目录下的专用工作区。

```sh
./scripts/build-macos.sh
cmp LICENSE build/xggit.app/Contents/Resources/LICENSE.txt
python3 scripts/build-qa-macos.py
open -n "$PWD/build/xggit-qa.app"
```

用临时 Git 仓库验证打开、查看提交与 Diff、切换页面、退出后恢复阅读位置。使用 `build/xggit.app/Contents/MacOS/xggitctl --help` 检查随包 CLI。运行真实 Git、原生窗口、远端 SSH 和物理键盘输入的结果应分别记录。[测试命令](development.md)

升级验收覆盖本地候选包和回环签名下载。macOS arm64 已在独立安装中通过本机 HTTPS 完成首装、原生面板签名更新、退出后换包、新进程健康确认和回退。故障夹具覆盖取消、截断下载、签名不符、不可写目录和新版启动失败。正式发布地址和签名的端到端验收待完成。[升级验收记录与发布条件](upgrades.md#验收记录与发布条件)

12 月 7 日的分段全量 Go 回归覆盖 105 个包。2,205 个顶层测试通过，59 个按条件跳过。除搜索首批结果的夹具外，另更新了两处旧断言，分别验证切换提交时保留已显示的详情，以及普通历史页重存旧版工作区时去掉已废弃的 Todo 分隔尺寸。命令边界、合同文档和 `go vet ./...` 均通过。

## SSH 公钥配置提示

MyGo 隔离界面验证「打开 SSH 仓库」显示中英文公钥提示，点击「测试连接」仍只提交一次 `repo.ssh.probe`。macOS OpenSSH 的 `ssh -G` 接受 README 中的主机别名和批处理选项。本轮未进行真实 SSH 登录或 macOS 原生窗口验收。

隔离测试通过无障碍链接点击「SSH 配置说明」，由浏览器替身接收固定 README 章节地址。命令生成一次 `ssh.help.opened` 收据，连接草稿保留，窗外调用会被拒绝。浏览器交接失败时不生成成功收据。

## 统一仓库浏览窗口

MyGo 隔离测试通过原打开入口浏览本地目录，验证按名称过滤不会重启目录任务，显示隐藏目录、进入目录和返回上一级均生效。切换已保存 SSH 连接时，用 OpenSSH 进程替身执行实际目录脚本，并以真实 Git 打开选中的临时仓库。重开窗口从本地开始，过期令牌不能更新新窗口。

固定的 macOS QA 629 通过签名校验。在原生窗口用 `⌘O` 打开浏览器，键盘输入后目录列表只保留匹配项，回车进入选中的文件夹并清空过滤，Escape 回到原仓库。本轮未连接真实 SSH 主机。

固定的 macOS QA 630 验证了原生图标工具栏、目录信息列、双击进入、路径历史菜单回跳，以及按修改时间从新到旧排序。隔离测试验证隐藏按钮、排序菜单、本地和 SSH 历史分开保存与重新载入。SSH 进程替身分别用 BSD 和 GNU `stat` 读取已知时间及符号链接，并沿原流程打开临时 Git 仓库。本轮未连接真实 SSH 主机。

固定的 macOS QA 631 通过签名验证。从原生仓库管理点击「浏览…」，检查无表头列表、无背景隐藏图标、路径框内历史和底栏文字操作，双击「.. 上一级」并用历史返回本地目录后，选择的路径回填到未保存的草稿。`⌘K` 找到已登记的本地条目，回车后出现对应标签。该测试条目的路径已经删除，未加载 Git 历史。隔离测试覆盖本地和 SSH 来源的草稿回填、过期草稿令牌和取消，SSH 用进程替身。

固定的 macOS QA 632 通过签名验证。原生「+」菜单首项显示「新增…」，其后列出登记项。选择当前未打开、仍在磁盘上的本地测试仓库后，仓库标签被激活并载入真实 Git 提交。点击「新增…」打开浏览器，父目录行只显示 `..`，右下角呈现标准按钮。隔离测试验证目录版本变化会使已展开菜单的旧选择失效，重新打开后的选择经原命令读取真实 Git 仓库。

## 整窗缩放与分区字体

MyGo 隔离测试通过 `interface.zoom` 验证倍率生效、缩放后的控件命中、重启恢复和保存失败时保留旧倍率。分区字体测试通过设置菜单和命令验证草稿编辑、工作区编码往返、保存及重新加载，另核对按字段继承、清空所有覆盖与原代码字号保留。

macOS arm64 固定 QA 628 通过签名检查。在隔离的真实 Git 仓库中，从系统「视图」菜单放大，通过 `⌘=`、`⌘−` 和 `⌘0` 执行放大、缩小和重置，操作记录进入同一命令。放大时原提交、文件和可见 Diff 代码行仍在，折叠行可以展开，侧栏分隔条可拖动。设置侧栏为 Georgia 18 点并退出，在 110% 倍率重启后核对倍率、侧栏字体和原工作区，原代码字体 `monospace` 13 点仍可在「阅读与 Diff」中读出。

## CLI 文档盲测

两位未读过 CLI 实现的子代理分别用原版和修订版文档操作隔离 macOS QA 592。原版需要从返回结果和帮助推导来源字段和分页参数。修订版复测只用文档和 CLI 响应，完成 Todo、评论和 Git 清单分页，从 Todo 找到 `README.md` 并读出正文及补丁，再经 `ui show` 打开对应 Diff。未登记作者的共读上下文可以读取同一补丁，前台定位、查找与回复均显示不可用。[CLI 快速入门](cli.zh-CN.md)

## 右下角任务进度

MyGo 隔离窗口用受控时钟验证完整路径。真实 Git 提交在 250 毫秒前交付时直接显示文件正文，期限内不闪出任务文字。延迟交付时，应用会自行重绘，通知图标保持原位，取消按钮位于其左侧同一行。点击取消结算原 `history.select`，晚到的读取结果不安装。隔离测试另核对切换标签、替换任务代次、保存和恢复工作区，以及 240 点窄窗的中英文按钮位置和通知历史交互。

任务进度专项竞态测试、两项命令边界检查、命令合同文档校验及 `go vet ./...` 通过。全量回归中，旧布局的五处断言在更新到新位置后复测通过。干净基线 `17a81c6` 的搜索导出测试复现了完整结果先于取消到达的情况。修正夹具后先以分页打开历史，再以正常自动加载上限发起搜索，连续三次拿到总数未知的 25 条首批结果。取消补全后启动导出，同时切换到另一查询；导出仍包含原查询的完整 160 条结果。

标准 macOS QA 候选已编译并通过签名校验，固定 QA 会话锁被占用，候选未替换现有包，原生窗口验收待完成。

## 切换提交时保留详情

在真实 Git 夹具和隔离界面中暂停读取回调，确认等待时上一条提交的文件列表和 Diff 仍已挂载，点击旧文件行不会提交命令，`file.select` 也不能用于待安装的目标。继续投递读取结果后，两块内容在同一帧切到新提交。CLI 和应用状态均区分已显示和已选中的提交。回归另覆盖快速改选时拒绝晚到结果、重启按已保存的选择读取，以及 250 毫秒进度提示和取消。

## 文件栏稳定性与固定比较

隔离界面把真实 Git 文件放入 150 行文件清单，在「变更」和「文件树」分别点击一条可见行。等待真实 Git 读取时及发布后，顶部路径和列表位置相同，目录模型及行投影保持原样。另覆盖两种模式独立恢复顶部路径和目录展开、键盘折叠，以及固定比较的交换、两项视图、差距图、按文件筛选和具体提交定位。真实 Git 分叉夹具核对了双方数量、共同边界、交换后的归属和路径筛选。

macOS 固定 QA 598 在 200 个文件的临时仓库中执行了原生点击。在两种模式中滚到 `example-030.txt` 后点击其他可见文件，顶部路径仍是 `example-030.txt`。模式往返和重启都恢复该锚点。两项视图和固定比较表显示两个实际端点，交换将独有数量从旧侧 1、新侧 2 更新为旧侧 2、新侧 1，两份提交详情和 Diff 来源同步交换。启用当前文件筛选后显示旧侧 1、新侧 0，重启恢复筛选和当前文件。固定 QA 599 用真实窗口点击差距图中的提交，打开带正确单提交 Diff 的独立标签。原 QA 状态目录已恢复，临时 Git 仓库及探针已清理。这些检查观察了交互前后的原生无障碍状态，未测物理屏幕的逐帧呈现。

首轮全仓 Go 测试中，应用包达到累计 8 分钟时限，其余包通过。最终源码分四组运行应用包全部 1,667 个顶层用例，1,624 个通过，43 个按条件跳过。其中命令路线门禁在直接运行测试二进制时缺少可写的 `GOCACHE`，使用项目构建缓存复跑通过。两项命令门禁、命令合同文档校验及 `go vet ./...` 通过。最终固定 QA 600 通过深度签名校验。

## 统一比较历史与详情控件

隔离界面在两项比较的 Git 结果尚未安装时，逐项对照「变更」「文件树」「完整信息」、文件过滤及文件操作控件的位置和像素。五处均保持原样。旧的菜单或按压在文档或阅读版本更换后不能提交。提交差距的 Git 测试核对共同祖先与两侧独有提交，行模型测试核对共同记录及共同连接淡化。

原生 QA 602 正常恢复已有比较标签和阅读位置。差距内共有 6 行，显示共同提交后为 10 行，收起差距后只剩两个端点。三种状态始终只有同一张原生历史表格，列为分支图、提交、作者、日期及 ID。核对完毕后恢复原差距模式，QA 窗口留在前台。

## 文件列表和 Diff 同帧切换

真实 Git 夹具由隔离 MyGo 窗口发起 `history.select` 并暂停读取回调。等待期间，对照文件列表与 Diff 的像素。恢复回调后，逐次记录绘制时的文件行版本、选中项与 Diff 文档身份，核对新旧内容成套显示。独立表格测试核对跨目标后的原生焦点、首次绘制的选中项和滚动锚点。正文测试核对冻结期间行内讨论的位置及更换文档时的阅读器范围。原文件点击、菜单、评论和恢复专项同时检查事件归属。

macOS arm64 QA 603 通过签名检查。原生窗口在真实夹具的两个提交之间往返，核对文件行从修改变为新增再恢复，Diff 两侧版本随选中提交更新。验收后返回原比较选择及文件树位置。逐帧证据取自隔离窗口。

文件树、文件正文、详情组件和 Git 读取包通过测试。应用回归覆盖历史选择、比较、文件切换、恢复、行内评论、工作区详情、Blame 与搜索阅读。两项命令边界检查、命令合同文档和改动包的 `go vet` 通过。

## 比较列表内查看单个提交

隔离测试以真实 Git 提交单击普通历史的比较项和固定比较的差距行，核对原标签、固定表格、两个比较端点和原文件筛选。通过同一命令返回比较后恢复原文件，工作区快照仅保存原比较。暂停读取并连续点击两个提交再返回，核对过期读取不能覆盖已恢复的比较。两项命令门禁、合同清单和组件专项通过。

macOS arm64 QA 610 核对普通历史的两项比较表格、单击标题与「返回比较」，再在固定比较中显示共同提交，单击其中一个较早的提交并返回。原生窗口显示「旧侧独有 0 · 新侧独有 1」，返回前后两侧端点、文件路径和计数一致。验收后恢复原历史选择，固定 QA 包通过深度签名检查。

## 提交列表搜索及文件版本起点

真实 Git 隔离窗口覆盖普通历史仅显示比较项和固定比较的搜索栏。输入文本后仅显示匹配提交，切换到定位会恢复全部原行并能移动到匹配项。核对原比较、Git 查询和普通历史的查找草稿各自保留。旧工作区快照兼容和比较搜索独立恢复通过。

Git 夹具在删除提交以后继续创建更新提交，从删除处打开文件历史，确认顶部仍为删除提交。选中上一个版本后刷新，文件历史保持原查询起点。Blame 核对删除前的具体文件版本与行数据。现有重命名旧侧路径、文件历史、Blame、CLI 查找和两项命令门禁通过。

macOS arm64 QA 611 在固定比较通过 Command-F 聚焦搜索，过滤到一条提交，再切定位并看到两条提交和 `1 / 1`。从非 HEAD 的提交菜单打开文件历史与 Blame，文件历史顶部为对应提交，Blame 标题显示同一文件版本。验收后关闭临时标签并恢复原选择。

## 交换按钮和 Diff 折叠行

真实 Git 夹具在独立比较页暂停 `file.select`，核对交换按钮的原边界、逐像素外观及读屏不可用状态。在按下后开始读文件，等读取完成再松手，核对该手势未提交命令。重新点击通过原 `comparison.swap` 命令。

macOS arm64 QA 604 通过签名检查，原生窗口在同一比较的两个文件之间往返，保持同一交换按钮和提交对，并更新 Diff 对应路径。验收后恢复原选中文件。逐帧外观和手势验证来自隔离界面，命令边界及合同检查通过。

隔离窗口在每次绘制完成时记录实际画出的折叠控件。修复前，换补丁和局部展开的首帧中折叠控件缺失。修复后，在同一窗口更换补丁、展开上下文，单栏和双栏分别在开启及关闭换行时检查首帧及之后各帧的折叠行位置。既有展开用例同时核对相邻代码位置和滚动锚点。

macOS arm64 QA 605 通过签名检查。原生窗口使用真实 Git 夹具展开和收起上下文，再切到另一提交的不同文件，核对补丁标题和对应文件。验收后恢复原提交和折叠状态。组件反复回归、应用阅读专项、两项命令边界、命令合同清单和改动包的 `go vet` 通过。

## 工作区标签、详情和列表悬停

真实 Git 隔离测试准备同时有已暂存和未暂存变化的目录。核对离开工作区标签再返回时原展开目录和滚动锚点均恢复，切到另一暂存范围后共同目录保持展开。工作区收起详情时只显示文件列表，恢复后原文件阅读区重新出现。

隔离界面从后台标签的原生右键入口执行关闭左侧及右侧，通过稳定命令执行关闭其他，核对主历史保留、原目标身份、当前标签选择和逐页撤销顺序。像素测试分别移动到保留与关闭悬停的原生表格，确认关闭后指针经过行不改变颜色，点击仍显示选中背景。设置回归通过已审查草稿命令检查各类型的独立保存、无效值拒绝、重启恢复、旧工作区线格式兼容及明确启用全部列表的草稿。

macOS arm64 QA 607 在原生窗口核对历史详情的收起和打开、空工作区的灰色详情按钮、主历史的灰色关闭键、后台标签的三个右键选项。设置中操作提交历史开关，文件列表开关保持原值，复原草稿后关闭。QA 608 复核原工作区恢复及 16 项列表悬停设置。最终固定 QA 609 通过严格签名校验，重新启动后复核后台标签菜单并返回原工作区。

QA 617 的列表悬停分类有一条共用说明和 16 个以列表名称标记的复选框。隔离界面点击「提交历史」，核对只编辑对应草稿，再以「鼠标经过 文件列表」搜索并定位到文件列表的开关，原草稿保留。

隔离窗口还验证了搜索保留列表并可恢复上下文分栏、Todo 新建草稿会显示详情并在编辑期间置灰开关。应用专项覆盖设置、工作区快照、菜单及阅读工具栏，两项命令门禁、合同清单和改动包的静态检查通过。扩大测试遇到磁盘空间不足，清理本轮过期构建缓存后对受影响用例逐项复测。

## 侧栏操作列

隔离交互测试在 180、235 和 300 点宽度下核对工作区与分支的选中列、各分支的收藏列，以及移入和移出时按钮与静态标记的矩形。分支三个按钮均为 18 × 18 点，间距一致。测试覆盖长分支名、列表滚动条留白和仅在鼠标经过时显示非活动操作。真实 Git 夹具通过原快捷按钮加入指定引用的历史范围，原收藏和侧栏菜单命令的回归通过。

macOS arm64 QA 612 中，当前工作区和两个已选分支的对勾在原生窗口对齐。原生无障碍树核对了分支行展示的三个操作和已有右键菜单。命令边界审计和合同清单通过。

QA 613 的原生窗口核对了收藏、隐藏、选中从左到右排列，三列靠右、图标颜色调淡，悬停另一行时所选条目仍有边框。隔离界面在三种侧栏宽度下核对右边距、按钮尺寸和隐藏图标的绘制高度。真实 Git 夹具逐个点击加入范围、收藏和隐藏，核对原命令生效且原选中行的边框和行键保留。

QA 614 原生窗口确认缩小后三个操作仍可显示。隔离界面在三种侧栏宽度下核对 16 × 16 点的按钮、2 点间距、原右侧留白和选中框。真实 Git 夹具中的三项快捷操作回归通过。

QA 615 原生无障碍树核对隐藏按钮仍在中间列。隔离窗口确认该按钮绘制图标，并通过真实 Git 夹具验证点击仍能隐藏对应引用。

QA 616 原生侧栏确认可见引用的快捷按钮提示为「隐藏此引用」。真实 Git 夹具点击隐藏，再切到「隐藏的」，核对划线眼睛与悬停恢复按钮共用位置，并点击恢复原引用。

隔离测试覆盖已保存选中行不可见的情况。状态查询仍返回有效的键盘导航起点，渲染只在实际选中该行后绘制选中框。查询未改写保存的行键，也未提交导航命令。

QA 618 原生窗口核对收窄后的睁眼图标居中排列在收藏和对勾之间。侧栏专项回归通过，覆盖三种侧栏宽度的按钮尺寸、选中框，以及真实 Git 夹具的隐藏和恢复操作。

隔离 MyGo 窗口通过真实 Git 夹具点击分支加号与隐藏按钮，依次检查历史读取期间、中间结果和详情就绪后的画面。当前提交留在结果中时，Diff 区域像素、尺寸和文档代次一致，详情没有启动第二次读取。提交切换时，旧 Diff 持续到新详情交付。另验证按下后改变投影再释放不会执行新动作。macOS QA 619 原生窗口点击加号、隐藏并恢复，确认范围变化后仍显示同一提交和选中文件。原生检查通过无障碍状态采样，逐帧像素检查使用隔离窗口。

## 异步阅读的画面交付

用真实 Git 夹具和隔离 MyGo 窗口分步放行后台结果。历史搜索、排序、添加和清除筛选及显式刷新保留原 Diff 和选中文件。同一目标的历史排序与文件读取并行时，原文件任务仍可交付。历史替换掉当前提交时，旧正文保留到新详情就绪。排序与刷新保留未提交的搜索草稿。

在两个文件之间切换代码搜索结果、重复查询或输入新查询时，旧上下文标题和正文保留到新上下文就绪，状态查询分别报告目标与实际显示项。界面测试核对文件统计提示出现和消失前后的行位置，以及详情收起后标题栏按钮仍有焦点。工具栏回归覆盖命令语义改变后释放旧按键，命令边界审计覆盖固定控件键误用投影令牌或可用性字段。

macOS arm64 QA 621 在原生窗口填写未提交的历史搜索草稿后切换排序并刷新。无障碍树核对原提交、选中文件、Diff 两侧及草稿均保留，历史列表仍使用已生效的搜索条件。QA 622 通过严格签名校验，复核重启和刷新后仍能恢复上述阅读状态，并核对更换代码搜索词和跳到下一条命中后上下文显示对应行。

QA 623 通过严格签名校验。原生历史搜索将 13 条历史收窄为 1 条再恢复，所选提交、文件及 Diff 两侧保持一致。分支图横向偏移重置由 `TestHistoryQueryResetAdvancesNativeGraphReadingVersion` 覆盖。

全仓 Go 回归仅发现上述横向偏移重置用例失败。恢复原有重置后，该用例、异步画面交付专项、两项命令边界检查、合同清单和全仓 `go vet` 通过。

### QA 623 原生操作复验

用包含两条分叉、一个共同祖先和 82 个文件的临时 Git 仓库验收。原生窗口点击侧栏加号、隐藏及恢复，右侧保留仍命中的提交、README 和 Diff 端点。仅显示比较项与固定比较保留历史表格的列。差距图默认省略共同祖先，显示共同提交后用暗色标出祖先。交换方向后，独有计数从旧侧 2、新侧 1 换为旧侧 1、新侧 2，Diff 两侧同步交换。完整详情显示两个提交标题。在固定比较中搜索、查看具体提交再返回，恢复原比较。

变更列表和文件树分别移到以 `example-059.txt` 开头的位置，依次点击 065、070、075 和 067。每次点击后观察到同一组可见行、正确文件正文和交换按钮。双栏 Diff 展开首段折叠后显示新增上下文。切回文件树和恢复标题栏详情后，原文件和文件树视口都保留。非 HEAD 提交的文件历史和 Blame 均从对应提交开始。固定比较重启后恢复文件、列表位置和差距计数。原生右键实际关闭右侧标签，保留比较和主历史。另用隔离帧复测文件切换、折叠控件首帧、侧栏范围和过期手势。

原生验收发现工作区有一条重启恢复问题。工作区有 30 个未暂存文件，展开 `docs/section/deep` 并选中 `example-020.txt`。工作区与比较标签往返，以及「未暂存 → 整体 → 未暂存」后，目录和选中项保留。退出后的工作区快照包含该目录的展开记录。重启到工作区，等 Diff 就绪后，正文恢复到同一文件，目录却变为折叠。重复启动得到相同结果。原生结果取自无障碍状态和画面抽查，首帧像素由隔离用例检查。

QA 623 对应源代码已完整运行 `./scripts/go.sh test -timeout=20m ./...`，78 个测试包通过，应用包 1641 个顶层用例通过、43 个按环境条件跳过。临时 Git 仓库已关闭并清理，QA 回到验收前打开的仓库和文件。

### QA 624 工作区重启复验

真实 Git 夹具从磁盘恢复当前工作区，先检查恢复完成时的目录展开、选中文件和 Diff，再放行首次工作区观测及后续详情读取。修复前，首次重验清空已恢复的目录展开。修复后，目录、文件和列表锚点跨这次重验保持一致，恢复期间没有提交用户命令。外部文件读取、模式和版本侧切换的专项测试通过。

macOS arm64 QA 624 通过严格签名校验。用三层目录和 30 个未暂存文件重复两次退出及重启，目录保持展开，`example-020.txt` 保持选中。修改磁盘上的文件再显式刷新，新的 Diff 正文可见，目录和选中项保持原位。自动重验的独立证据来自上述隔离测试及原生启动读取日志。

全仓 Go 回归通过，78 个测试包通过，应用包 1642 个顶层用例通过、43 个按环境条件跳过。两项命令边界检查、合同清单和全仓 `go vet` 通过。临时夹具已清理，QA 回到此前的仓库和文件。

## 分支图横向间距

隔离界面在默认 24 点、加宽到 40 点和缩小到 16 点时，核对相隔两道的节点点击区域分别相距 48、80、32 点。图幅缩小时回收横向滚动偏移。选中视口外的节点时按 40 点间距核对自动定位。设置测试通过数字控件输入间距，核对草稿与生效值、越界拒绝保存、重新启动后的应用偏好，以及旧版设置草稿继承已保存值而不重放命令。

真实 Git 分支夹具中，通过隔离窗口在图列右键选择 40 点，再逐点增减，核对正式命令回执、提交选择、原详情读取代次及重启恢复。菜单打开后间距变化，旧菜单的步进动作失效。命令测试核对未编辑的间距草稿随已保存值更新，正在编辑的间距文本及其他草稿保留，保存失败不发布新间距。

同一夹具中从图列右键打开自定义输入，键入 49 时提示范围并保留编辑，改为 37 后回车保存。另核对 Escape 丢弃输入，过期对话框拒绝覆盖新间距。右键显示列头时未产生业务命令，拖动「分支图」列头右边缘增加 30 点，松手时只发布一次 `history.columns`，并取得工作区保存回执。

## 界面尺寸与恢复

用真实 Git 仓库和隔离的 MyGo 窗口验证文件列表右键与「排列」共用列头。拖动只预览，松手时发布一次 `files.columns`。双栏 Diff 向右拖动 100 点，核对拖动期间仍返回已保存比例，松手后只发布一次 `layout.resize`，切换文件后分隔线保持调整的位置。再通过命令设为 42%，核对已挂载的分隔线同步更新，越界值不改状态。写入隔离工作区后读取快照，核对已有标签恢复为 42%、新标签默认 50%，恢复过程未重放命令。

工作区快照合同另覆盖分支间距草稿与 Diff 比例的编解码，以及旧版快照缺省字段的兼容。以上为隔离验证。

## 同类标签共享布局

在两个真实 Git 仓库的隔离工作区中，经正式命令调整普通历史的分支图列、文件列表列和双栏 Diff 左右比例。另一个仓库的普通历史标签立即查询到相同值，文件历史继续使用自己的默认布局。旧列宽令牌被拒绝。读取写入磁盘的工作区，确认布局只在顶层保存一份，新打开的普通历史标签可用同一份值。

隔离验证还覆盖旧工作区保留活动标签的自定义值，其他标签和关闭仓库补齐缺失类型，后续恢复不重放命令。拖动仍在松手时提交，搜索和 Blame 独立安装共享布局，Todo 标签共用分隔位置并分别恢复选择、筛选、滚动和草稿。

另复现一张未激活历史页仍持有旧阅读快照的场景。工作区保存后，未激活标签与已关闭仓库的页面记录均已省略旧列宽字段，原文件与图的横向位置、应用内等待恢复的数据及共享宽度保留。

## Option 调整列宽与提交详情高度

在真实 Git 夹具的隔离 MyGo 窗口中，保持列头收起，按住 Option 后分别在分支图列和文件名列的右边缘开始拖动。预览期间无业务提交，松手后各执行一次原列宽命令。分支图验证先松 Option 再松鼠标仍生效，文件列表验证取消后宽度和选中文件均保留。原有文件列表紧凑视图与右键列头模式回归通过。

展开提交详情后，拖动底部分隔线预览高度，松手后通过 `layout.resize` 保存并从 UI 状态查询。缩短窗口只改变可见高度。对照工作区快照，重新安装后另一仓库的普通历史沿用保存值，文件历史仍采用自动高度。

macOS 原生 QA 590 使用 342 的功能源码和两个临时 Git 仓库。通过系统事件把分支图从 60 拖到 134 点，文件名列从约 181 拖到 220 点，展开详情从约 197 拖到 251 点。另一仓库的普通历史使用相同尺寸。720 × 570 点窗口将详情临时收缩到约 157 点，回到宽窗恢复到约 251 点。拖动中把分支图预览到 195 点，再切到未提交标签并松手，回到历史仍是已保存的 134 点。重启后原生控件继续显示这三处保存值。测试使用合成的 macOS 输入，结束后核对并恢复固定 QA 原状态。

12 月 14 日用真实 Git 夹具在 MyGo 隔离窗口复测五个历史列。提交、作者、日期和 ID 列的新增用例验证把手随预览移动、取消恢复旧尺寸、先松 Option 再松鼠标时只运行一次 `history.columns`，以及重开工作区后恢复宽度。提交摘要用例验证悬停只展示按钮、从标题移到按钮可以展开、离开后右侧入口仍可见，以及悬停按钮可以再次收起。展开和收起均沿用 `layout.panel`。固定 macOS QA 769 已构建并通过严格签名验证，本次手势由隔离窗口验证。

标题旁入口改为 ⓘ 后，隔离测试核对展开和收起时的图标尺寸、无障碍名称及空提示，并复测原开关命令。固定 macOS QA 770 构建通过严格签名验证。

## 恢复此类标签的默认布局

隔离交互测试从右上角应用菜单发出一次 `layout.reset`，确认两仓库的普通历史共享默认布局，文件历史和 Todo 保留各自的分隔尺寸；选择、详情开关及侧栏宽度保留。另从工作区快照核对默认布局恢复时未重放命令。原生 QA 592 通过同一菜单把分支图从 134 恢复到 60 点，展开详情从约 251 恢复到约 197 点，工作区已清除该类型的自定义尺寸。

## 快速跳转打开耗时

Apple M2 Pro 上用 MyGo 测试窗口和隔离状态对照同一夹具。已载入 78,000 条提交、1,500 个引用和 2 条近期提交。每组 15 次，取三组均值的中位数。打开命令从 87.5 降至 5.0 ms，快捷键到可找到输入框的首帧从 124.9 降至 15.3 ms。打开命令的分配量约为 181.0 → 7.0 MB/次。首个普通查询命令从 214.4 降至 156.2 ms，返回同一个已载入提交。查询仍须同步排名，单次查询的分配量从 163.6 增至 183.8 MB，打开加查询的总分配量下降。该对照不包含 macOS 窗口合成和真实按键采样。

回归核对空查询首屏与完整候选集的排名一致，收藏与最近记录保留实时提交标题，首次普通查询和「提交」分类均能找到普通提交。快捷键打开、键盘选择、旧投影拒绝、恢复草稿与命令路径由导航专项测试覆盖。

输入优先布局另在固定 macOS QA 584 中通过实际按键打开 `⌘K`，按 `/` 筛选「提交」，从缩写哈希结果用方向键选择版本文件。核对版本草稿后显式加载，原生列表显示该提交的 4 个文件。退出后逐文件核对了原 QA 状态。真实 Git 测试另覆盖完整哈希命令、缩写哈希快捷键、旧工作区拒绝和恢复未加载草稿，过期事件静默分类及分支名中的字面 `/` 由隔离回归覆盖。

固定 macOS QA 585 对照了历史搜索与快速跳转的外框及框内 `/`，点击斜线筛选「本地分支」，输入查询后点击框内类型标记恢复全部。原生窗口保留查询，输入框重新聚焦。隔离窄窗测试核对 24 点输入控件和 22 点斜线入口，命令测试覆盖键盘、鼠标、字面斜线及清除分类后继续输入。验收退出后原 QA 状态逐文件一致。

```sh
./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkNavigatorOpen$' -benchtime=15x -count=3
```

## 本地开发升级

在 macOS arm64 上从已提交源码独立构建 0.1.0 (324)，复核 GUI、CLI 签名及嵌入的源码提交。在日常状态副本上用公开的本地升级命令从 323 安装 324，再运行该事务保留的恢复工具回到 323。两次均核对实际窗口、构建号、二进制摘要及事务阶段。设置、工作区页面和阅读位置、协作修订、分片及公开号账本均与升级前相符。[执行方式与回退](upgrades.md#本地开发与日常升级)

日常安装随后使用与演练相同的候选完成 323 → 324。已核对原安装路径上的新窗口、构建号、健康事务，以及 GUI 和 CLI 与候选的二进制摘要。保留的 323 包与安装前的二进制一致，设置、页面阅读位置和协作数据核对通过。

隔离测试另覆盖同一应用版本的旧进程误确认、磁盘包构建号不符、换成错误构建后的恢复，以及事务停在安装中时的回退。

## 菜单和 Diff 的验收范围

在 300 点宽的原生窗口中，通过标题栏仓库菜单切换两个仓库，确认当前仓库与侧栏同时更新。在历史列表分别右键两个提交，核对完整提交信息中的提交 ID 和正文。

历史 `HEAD` 标签的隔离测试覆盖同行分支、分支缺失、分支指向其他提交及分离 HEAD。真实 Git 工作区夹具在 MyGo 测试窗口点击缩短后的标签，刷新前后都能复制正确的工作区路径，也能从其他工作区切回原页并保留选中项和草稿。图列横移、高亮投影、相关分支标签页和命令门禁通过专项回归。本次检查未启动 macOS 原生 QA 窗口。

单栏和双栏 Diff 在可见范围与 Git 原始区块一致时显示函数名。改变范围后标题显示新的起止行，收起后恢复对应的原始标题。回归测试覆盖 0、3、20 行上下文和全文，并检查在标题、展开按钮和分隔区边缘滚动时视口移动。分隔区左右留白以正文内容区为基准，滚动条占用的空间单独计算。

长行横滚时，xggit 适配层将增删标记放在固定栏内。行号选择和评论继续使用编辑器的命中区域。[本次回归](#六项审查优化验收)

## 项目审查分支验收 · 2026-12-02

固定 QA 构建 464 在尾随空格的临时仓库中完成两次原生启动。通过导航和版本文件面板验证 51 项截断、输入后 50 项完整显示，以及重启后恢复查询、显式加载再得到同样结果。退出后逐文件核对了夹具 Git 元数据和原 QA 状态。文件树上一帧的可访问性回归现已纳入常规 Go 测试，也可单独运行 `python3 scripts/test-ui-frame-lifetime.py`。

[审查范围、优化清单、基准和未验场景](project-review-2026-12-02.md)

## 日常构建 325 升级与回退验收 · 2026-12-02

优化分支快进合并至 `main` 后，从干净提交 `1369856` 独立构建 macOS arm64 开发版 0.1.0（325）。GUI 和 CLI 的嵌入提交均与该提交一致，源码修改标记为 false。候选包通过严格签名与架构校验。该提交的全量回归覆盖 104 个 Go 包，2,128 个顶层用例通过，55 个按条件跳过。命令边界检查、合同一致性、模块校验、发布配置测试和 `go vet` 通过。

- **副本演练。** 在日常状态的一致副本上，以同一安装路径完成 324 → 325 → 324。325 原生启动后确认事务为 `healthy`，只在副本的快速跳转输入框输入测试词，正常退出，再运行该事务的 `Recover.command`。恢复后的 324 窗口可见，阶段为 `recovered`。测试词保存在 `after-state.json`，原工作区、目录和协作内容与升级前相符。
- **日常安装。** 完整备份关闭后的真实状态目录和已验签的 324 应用包。使用演练过的同一候选完成原子替换，确认健康后再正常退出并从原安装路径启动。两次 325 对应不同 PID，同一事务均为 `healthy`，两个实际窗口都显示了原仓库、选中提交与文件。安装包与演练候选一致，事务保留的旧包与升级前的 324 一致。
- **状态核对。** 4 个仓库、6 张页面的阅读位置、查询、选择、导航记录与草稿恢复。三个页面和一条导航记录的展开目录数组顺序发生变化，目录集合一致。设置、仓库目录、协作分片、实例与公开号账本保持字节一致。协作导出的修订为 42，含 1 个 Todo、2 条讨论、5 条评论、3 份草稿。

## 六项审查优化验收

全量 Go 回归覆盖 104 个包，2,136 个顶层用例通过，55 个按条件跳过，0 个失败。按名称核对了应用包的 1,613 个用例。命令审计、路由门禁、命令合同文档一致性、模块校验、`go vet`、发布配置和文件树换帧专项检查均通过。

**隔离与真实 Git 回归。** 在真实 Git 夹具中分别绑定有两个已选提交的历史页和空 Todo 页，核对 `comparison.pin` 表单的可用性。AI 接口夹具覆盖未注册作者、模态面板、仓库暂不可用、过期令牌和原生输入占用。另用独立编译的 xggitctl 进程，通过本机回环连接到应用处理器，以两个临时客户端上下文核对注册前后和打开导航面板时的动作列表。正文测试覆盖 A → B → A、更换文档版本、回收旧挂载、左右侧独立查找、查找范围和非法正则。单栏与双栏的像素测试同时检查横滚、行号选择、行内评论及窄窗跳行框对齐。Mermaid 组件回归覆盖 60 块文档、离屏释放并保留尺寸、两个在途请求、预算用尽再回收、以及切页后晚到的结果。

**原生窗口。** macOS arm64 固定 QA 包 `dev.xggit.qa` 构建 468 使用两次真实 Git 提交的长行夹具，分别在单栏和双栏拖动横向滚动条到中段和右端。同一组截图中，增删栏的比较区域均有 0 个像素变化，正文比较区域每次都有超过 7,000 个像素变化。文件内含 36 张不同的 Mermaid 图，在原生文档目录中每隔四节定位，从图 0 浏览到图 32，切出预览再返回并重启。另在隔离工作区预置第二张标签，实际执行 A → B → A，退出后两张页分别保存为预览和 Diff。原 QA 状态文件与夹具 Git 元数据逐文件核对一致。

| Apple M2 Pro 本机测量 | 对照 | 优化后 |
| --- | ---: | ---: |
| 8 张页，每张 10,000 行、查找均打开，重复查询完整 `ui.state` | 160.53 ms，43.58 MB/次 | 1.91 ms，3.15 MB/次 |
| 两张 10,000 行完整 Diff 交替重挂载，只计解析与控件初始化 | 每次重新解析 1.33 ms，3.28 MB/次 | 复用解析结果 24.9 µs，63.6 KB/次 |

两项 Go 基准均取三组中位数。状态查询使用同一夹具对比 325 的代码与本分支，挂载基准在同一实现上分别清空和保留缓存。测量范围均不含窗口绘制和输入延迟。

多图浏览的 QA 主进程 RSS 在打开预览前为 145.9 MiB，首屏为 204.3 MiB，八次目录跳转后的采样为 152.2–169.1 MiB，切出预览后为 153.3 MiB。这些离散采样只覆盖 GUI 进程。128 MiB 预算仅核算 RGBA 基础像素和在途预留，进程、纹理及外部渲染助手另计。

```sh
./scripts/go.sh test ./internal/app -run '^$' -bench BenchmarkOpenPageFindState -benchtime=5x -count=3
./scripts/go.sh test ./internal/filebodyui -run '^$' -bench BenchmarkAlternatingDocumentMount -benchtime=8x -count=3
```

## 日常构建 326 升级与回退验收 · 2026-12-02

本地 `main` 从 `962883e` 快进至优化提交 `edc2b18`。从该提交的干净检出构建 macOS arm64 日常版 0.1.0（326）。GUI 和 CLI 的嵌入提交均为 `edc2b18`，源码修改标记为 false，两个二进制和候选应用包通过签名、架构校验。全量 Go 回归覆盖 104 个包，2,136 个顶层用例通过，55 个按条件跳过，0 个失败。命令审计、路由门禁、合同文档一致性、模块校验、发布配置测试和 `go vet` 均通过。

- **回退演练。** 对日常状态做一致副本，在独立安装路径原生启动 325，安装候选 326 并确认事务为 `healthy`。仅在副本的快速跳转框输入测试词，然后正常退出并运行本次事务的 `Recover.command`。恢复后的 325 出现原生窗口，事务为 `recovered`，旧包与原 325 的文件摘要一致。回退后的工作区、设置和协作数据均通过核对，回退前输入的测试词保存在 `after-state.json`。
- **真实安装。** 正常退出日常 325，取得各状态写锁，完整备份真实状态及已验签的 325 应用包，并逐文件核对副本。将演练过的同一份 326 原子安装到日常路径。第一次确认健康后正常退出，核对退出时保存的现场，再从原路径启动。两次原生窗口均显示升级前的仓库、选中提交和文件，两个 PID 不同，同一事务均为 `healthy`。保留的 325 应用包已复核，当前恢复工具可执行。
- **数据核对。** 4 个仓库、6 张页面的阅读位置、选择、查询、导航与草稿均恢复。4 张页和 1 条导航记录的展开目录顺序发生变化，目录成员完全相同。设置、仓库目录、协作分片、实例和公开号账本逐字节一致。协作修订仍为 42，含 1 个 Todo、2 条讨论、5 条评论、3 份草稿。

## 标题栏主题菜单

隔离的界面测试逐项对照标题栏和设置的主题 ID、名称及排序，验证英文界面保留自定义名称，勾选生效主题。通过真实菜单回调选择跟随系统、内置深色和自定义主题，核对 `theme.select` 完成、已编辑的设置草稿保留、自定义选择在重新加载后恢复。自定义主题更名时，旧菜单动作被拒绝。命令审计、路由测试和命令合同检查通过。

## Diff 固定栏主题色

固定 QA 构建 469 在隔离状态下加载自定义深色主题，用蓝色表示新增（`#2348f0`）、紫色表示删除（`#b320ac`）。在真实 Git 长行夹具中分别拖动单栏和双栏的横向滚动条。经显示色彩配置转换后，截图内两种标记与配置色各通道的差值最多为 1。每种布局在起始、中段和右端的标记区域逐像素一致，正文随滚动移动。退出后逐文件核对了原 QA 状态。组件测试另覆盖默认深色、浅色、只覆盖新增色以及在同一控件内修改删除色。

## Diff 行级标记细线

在 MyGo 的 2× 隔离绘制测试中，单栏和双栏的旧侧、新侧均复现行号槽为底色而正文为蓝色。修复后，同一处细线从行号槽到正文逐像素同色，高度为 2 逻辑点，双栏对侧没有出现细线。CLI 标记测试验证了两位作者的独立标记、可见性和清除。固定 macOS QA 已重建为 589 并通过签名校验，像素结论来自隔离绘制测试。

## Diff 增删标记位置

固定 QA 构建 470 从缺少位置字段的隔离设置启动，以真实 Git 提交验证默认固定栏。在「设置 → 阅读与 Diff」选择「原生行首」并保存，原来的双栏 Diff 随即改为旧侧、新侧各自在行首显示符号。切为单栏后退出重启，设置仍为 `native`，同一文件的两种颜色及标记横坐标与重启前一致。再通过设置保存「固定栏」，单栏与双栏均回到独立栏，颜色与初始值一致。退出后逐文件核对了原 QA 状态和夹具 Git 元数据。自动回归另覆盖未保存草稿、取消、非法值、旧面板恢复，以及局部和全文 patch 在同一挂载中往返切换。

全量 Go 回归覆盖 104 个包，2,139 个顶层用例通过，55 个按条件跳过，0 个失败。命令审计、路由门禁、合同文档一致性和 `go vet` 通过。

## 日常构建 327 升级与回退验收 · 2026-12-02

本地 `main` 从 `ef7041d` 快进到 `ee00ccf`，合入增删标记主题色和位置选项。从该提交的干净检出构建 macOS arm64 日常版 0.1.0（327）。GUI 和 CLI 的嵌入提交均为 `ee00ccf`，源码修改标记为 false。候选通过签名与架构校验。合并后重新运行全量回归，覆盖 104 个包，2,139 项通过，55 项按条件跳过，0 项失败。命令审计、路由门禁、合同一致性、模块校验、发布配置测试和 `go vet` 通过。

- **副本回退。** 在日常状态的一致副本上从 326 升级至 327，确认实际窗口与 `healthy` 事务。通过副本的设置面板保存「原生行首」，在快速跳转框留下未提交的测试词，正常退出后运行该事务的 `Recover.command`。恢复后的 326 出现原生窗口，事务为 `recovered`，设置文件与旧版逐字节一致。回退前的新设置及输入草稿均可从 `after-state.json` 读出。
- **滚动位置对照。** 副本初次启动时，活动 Diff 的纵向偏移从 616.49 点变为 564.49 点。另用签名的原版 326 从相同初始快照和事务快照分别启动，复现了这 52 点变化及当前导航项随后与页面对齐的过程。在真实日常安装中，活动 Diff 升级前后均为 616.49 点，当前导航记录的旧偏移从 0 同步为该值。
- **真实安装。** 正常退出 326，取得写锁，完整备份真实状态和签名旧包并逐文件核对。使用与演练相同的候选升级，正常退出后从原日常路径启动第二次。两次是不同进程，同一事务均为 `healthy`，两个窗口均显示原仓库、提交和文件。日常包与候选的文件摘要一致，事务保留的旧包与 326 一致。
- **数据核对。** 4 个仓库、6 张页面的提交、选区和草稿均恢复。一个历史页多加载 2 行，行号随之增加 2，顶部提交、光标及选中提交相同。3 张页面与 1 条导航记录的展开目录仅次序改变。设置只补写 `DiffMarkerPosition=fixed`。仓库目录、协作数据及公开号账本逐字节一致，协作修订仍为 42，含 1 个 Todo、2 条讨论、5 条评论、3 份草稿。

## 327 真实 SSH 文件读取与取消后切页

2026-12-02，在与日常构建 327 相同的应用源码上，以隔离状态运行应用命令，通过 `ssh-native` 连接上次验收的外部主机。原 SSH 配置和主机密钥校验有效。旧临时仓库已不存在，在同一主机的专用临时目录内新建了含两次提交的仓库。以下结果覆盖应用命令、OpenSSH 和远端 Git；本次未操作 macOS 原生窗口。

- **读取文件。** 从版本文件列表筛选 `README.md`，分别打开固定提交的文件历史和 Blame。历史返回预期的两次提交；逐行核对三行正文，前两行归属首次提交，新增行归属 HEAD。
- **取消和切页。** 在远端进程进入受控延迟后取消文件列表读取，随即切到已打开的文件历史页。另在打开 Blame 的读取仍在途时直接切页。两次旧请求均以 `canceled` 结束，目标页的提交、文件和历史条目保留，标签页数量不变。另将一次真实读取的完成回调单独扣留到取消和切页之后再交付，确认旧文件列表未发布。重新显式打开 Blame 后，三行内容均可读取。
- **复核与清理。** 两个原有用例 `TestVersionFilesRealSSH` 和 `TestVersionFilesRealSSHCancelAndLateActivation` 均实际通过，跳过数为零。切页和逐行内容核对通过本次专项测试补验。被取消的受控远端进程均已退出。清理前复核 HEAD 及工作树、`.git` 内全部 32 个普通文件的 SHA-256，均与测试前一致。删除本次临时目录后，另建 SSH 连接确认目录已不存在。

## 按编辑器设置自动换行 · 2026-12-02

固定 macOS QA 包 `dev.xggit.qa` 构建 474 使用两次提交的真实 Git 仓库、长代码行及 Markdown 代码块。以旧格式 `Wrap=true` 启动，通过原生设置窗口逐项操作六个开关，保存后正常退出并重新启动。退出后验收前的 QA 状态与夹具 Git 元数据均通过逐文件核对。

- **Diff 和源码。** 先在设置关闭新页的 Diff 换行，保留源码换行。重启后原标签页继续使用原先的两项设置。在该页「本页查看选项」关闭 Diff 换行，切换到同一文件的源码，核对长行仍折排。再次退出并重启，工作区记录保留 Diff 关闭、源码开启。真实 Git 集成用例另沿菜单绑定的命令分别往返切换两项。
- **Blame 和搜索上下文。** 对同一长行分别截图。Blame 开启后代码列随内容增高，每条 Git 逻辑行仍显示一个行号；搜索上下文开启后命中高亮延续到折排后的多行，上方结果列表仍保留单行。组件回归切回关闭后核对相邻逻辑行恢复原高度。
- **Markdown 和命令结果。** 同一 Markdown 文件保持预览打开，在设置往返切换代码块开关，原生窗口中的长代码块在单行与多行间切换。命令面板实际执行 UI 状态查询；在使用长仓库路径的夹具中，分别截图核对 JSON 中的仓库路径和工作树路径，开启后两者都在同一逻辑行号内折排。组件回归核对换行开关保留原只读编辑器实例和正文，可编辑定义继续使用原有折行行为。
- **兼容与回归。** 覆盖旧设置、旧页面、独立默认值、后台标签页、设置取消、草稿与页面编解码、重新启动及原有命令；原有工作区格式和撤销回执测试通过。全量 Go 回归覆盖 104 个包，2,146 个顶层用例通过，55 个按条件跳过，0 个失败。两项命令边界门禁及 `go vet ./...` 通过。

## 历史过滤性能与跨标签峰值验收

### Diff 重开位置

macOS 固定 QA 构建 480 使用 327 验收时保留的同一份工作区副本，连续三次重开同一文件。保存值均为 616.48828125 点。在原来的 1440 × 867 窗口，两次都恢复为 616.48828125；使用 1512 × 919 的最大化窗口时恢复为 564.48828125。两者恰好相差 52 点。另在固定宽度的组件测试中仅增加 52 点高度，验证底部的最大滚动值减少 52 点，中间的滚动值保持原值。这次复现保留了原来的滚动语义。

### Mermaid 跨标签

以六个独立进程轮次比较原版与修改后版本，各三轮。每轮使用隔离状态、真实 Git 文件、三张预览页和每页 30 个流程图，进行 12 次切页和目录跳转。比较过程使用固定 QA 身份；原实现为构建 474 及从相同源码重建的 478，修改后为 479。按同一应用的 macOS 进程组归属采样 GUI、WebContent、GPU 和 Networking 进程，先取同一时刻的 RSS 之和，再取每轮最大值。

| RSS 指标，MiB | 原实现三轮 | 修改后三轮 |
| --- | --- | --- |
| GUI 主进程峰值 | 240.9、239.4、230.0 | 243.5、249.4、232.0 |
| GUI 与同组 WebKit 辅助进程合计峰值 | 483.2、473.5、454.4 | 469.1、477.6、455.7 |

合计峰值的中位数从 473.5 变为 469.1 MiB，两组范围重叠。采样间隔受进程枚举和调度影响，不能排除两次采样之间有更高峰值。RSS 包含共享页，不能据此推算独占物理内存或承诺同幅下降。组件验收单独验证跨标签只有一项在途、旧页收到取消信号、旧工作结算后前台继续，以及迟到位图不进入后台页。

### 分支过滤与基础操作

在真实 Git 夹具中核对分支条件图标和对应提交节点颜色。原生 QA 构建 481 从只显示一个分支的工作区启动，通过条件上的移除按钮关闭最后一个分支，验证另一分支的提交重新出现在历史列表，退出后保存范围为 `all`。另用真实合并提交核对单遍 Git 输出与原索引分页的日期顺序、拓扑顺序及父提交，验证引用变化使缓存失效。

性能对照使用同一台 Apple M2 Pro 及同一份只读大型仓库，全部历史共 78,226 条提交、1,562 个引用，当前分支历史有 57,415 条提交。两版均保留原默认自动加载策略。下表为三轮独立应用状态的中位数；每轮交替切换四次，首次和后三次分别统计。命令完成计时包含该命令等待的异步任务，提交计时截止于应用返回请求。

| 操作，毫秒 | 优化前 | 优化后 |
| --- | ---: | ---: |
| 打开仓库，命令完成 | 1,530 | 1,454 |
| 初次只看当前分支 / 再次切回此前访问的分支，命令完成 | 1,022 / 974 | 883 / 250 |
| 初次恢复全部历史 / 再次恢复全部，命令完成 | 1,351 / 1,371 | 1,263 / 324 |
| 只看当前分支 / 恢复全部，提交请求 | 19.6 / 18.1 | 11.9 / 11.4 |
| 选择另一条提交，提交请求 / 详情完成 | 26.3 / 108.9 | 25.5 / 113.3 |
| 展开或收起详情，命令完成 | 9.84 | 8.55 |
| 已加载状态查询，完整返回 | 2.65 | 2.20 |
| 读取后续 200 条提交记录 | 11.80 | 11.92 |
| 历史视图静态重复帧，组件基准 | 1.14 | 1.11 |

另在固定的 55,512 条提交链上移动图光标，祖先和后代计算从 12.17 ms 降至 0.10 ms，复用已建立的邻接表，未包含绘制。QA 480 在空白应用状态下原生打开大型仓库，约 3.86 秒后辅助功能树出现实际提交；六次从按下详情按钮到辅助功能标签改变为 22.8–51.1 ms，中位数约 26 ms。窗口测量含系统调用及观察开销。仓库 HEAD、索引及已打包引用文件在验收前后摘要一致。

低并发全量 Go 回归覆盖 104 个包，2,152 个顶层用例通过，56 个按条件跳过，0 个失败。此前一次运行因临时磁盘空间不足失败的 16 项已单独重跑通过。命令边界门禁、稳定命令映射和 `go vet ./...` 通过。

## SSH 历史分批加载

- 隔离测试用 Git 读取替身验证摘要超时缩批、索引按固定提交分页、只补取新增 ID、取消、截断和顺序错误。首批与完整索引的顺序不符时拒绝补齐，详情读取失败不写缓存，缓存命中时复制父提交切片。应用层检查已获授权的 CLI 视图能读取窗口和任务结果。
- 真实 Git 集成用临时仓库和本地 SSH 进程替身。2,101 条提交依次发布 200、2,000、2,101 条，检查选中详情、未选中行的完整信息与复制、刷新、提交者搜索和仅在正文命中的查询。关闭自动全量加载后，2,100 条身份搜索结果先显示 200 条，手动下一批显示 400 条，加载全部后显示 2,100 条。
- 本机大仓库以 `git log --all --date-order -n 200 -z` 比较两种格式，完整记录 413,698 字节，摘要 33,222 字节，未计入首批探测记录、索引或传输协议。按应用范围得到 84,629 条。将本地 SSH 替身每条命令的标准输出限制为 300 KiB/s，单轮从仓库发现开始，首批 200 条耗时 0.90 秒，全部历史 63.91 秒。相同范围刷新 11.40 秒，逐项核对提交 ID 和顺序。计时包括构图，未模拟网络往返、上行带宽和 SSH 压缩，未计入原生窗口呈现。
- macOS QA 633 构建和签名校验通过。此轮未在真实跨机 SSH 链路或原生界面验收。

## 命令面板执行上下文

**隔离验证。** 896 组新旧状态摘要、960 组命令库、40 个表单和 4,328 个跳转候选值对照一致。对照公开查询逐项检查动态命令字段、用户定义、查询及选集摘要、语言与后台页。等长选集替换、原地改查询末项、空集合与未设置的区别继续影响执行上下文，单独变更输出文字不改变目标。应用、预览、命令视图和界面专项竞态测试、命令边界、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/app -run '^$' -bench '^Benchmark(CommandExecutionContext|UIStateTokenPages|CommandListProjection)$/^(small|selection|search|pages=1|pages=8|panel)$' -benchmem -benchtime=310ms -cpu=4`，交替各三次的中位数。

| 场景 | 耗时 | 每次分配字节 |
| --- | ---: | ---: |
| 小历史的执行校验 | 2.24 → 0.42 ms | 745,109 → 116,162 |
| 10 万条精确提交与选择 | 14.05 → 0.56 ms | 3,953,860 → 115,862 |
| 10 万条代码搜索结果 | 2.04 → 0.39 ms | 741,103 → 114,854 |
| 含用户定义的面板投影 | 2.72 → 0.81 ms | 957,438 → 288,936 |
| 普通状态版本，1 页 | 285 → 284 µs | 102,329 → 102,339 |
| 普通状态版本，8 页 | 483 → 488 µs | 197,462 → 197,427 |

**临时 Git 与离屏交互。** 两版均用 MyGo 模拟按下和松开“执行”。目标不变只调用一次，期间切到其他页或更改后台查询均拦截旧手势。另在真实临时仓库里改动已跟踪文件，打开工作区与评论并选择该文件，核对复制目标、评论位置集合和仓库新鲜度。未在 macOS 原生窗口逐项点击。

## 命令列表和快速跳转

**隔离验证。** 上一轮命令定义改动后全量测试共 105 个包，2,392 项通过、59 项跳过。此轮在同一个应用实例中比较旧版和新版的 MyGo 离屏投影。简体中文和英文、用户定义与草稿、归档、无效选择、来源和类型过滤，共 960 组命令库、40 个面板和 4,328 个跳转候选。匹配标题、列表次序、字段提示、禁用原因、快捷键、归属和搜索词保持一致。面板、命令库、跳转、键盘与最近访问专项竞态测试、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro 上运行 `./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkCommandListProjection$' -benchmem -cpu=4 -benchtime=305ms`，两版交替各三次取中位数。每次构造一次投影，面板包含原执行上下文校验。跳转样本有 2,400 个引用，尚未输入提交搜索词。

| 场景 | 耗时 | 分配字节 |
| --- | ---: | ---: |
| 命令面板 | 3.16 → 2.83 ms | 1,603,688 → 963,147 |
| 命令库 | 775 → 145 µs | 1,171,970 → 90,578 |
| 命令库多词过滤 | 815 → 199 µs | 1,155,954 → 94,292 |
| 收集快速跳转候选 | 2.36 → 1.36 ms | 4,720,685 → 1,644,140 |

**真实 Git 和 macOS 原生。** 以上数字没有 Git 读取或原生窗口绘制。跳转与命令面板另用临时仓库测试旧选项失效、保存和恢复。

## 内置命令元数据和预设验证

**隔离验证。** 同实例比较新旧公开目录，中英文各 253 项。按命令分别检查空参数、未知参数和错误版本、空值，共 1,518 组校验结果一致。附加用例覆盖返回的选项和嵌套枚举被修改、重复步骤缺参及版本不同、用户参数类型变化、归档依赖、展开 64 步与超限。校验不调用其中的命令。命令定义、目录、表单和序列专项竞态测试、命令边界、路由、合同与 `go vet ./...` 通过。

Apple M2 Pro 上 `./scripts/go.sh test ./internal/app -run '^$' -bench '^Benchmark(CommandCatalogAccess|CommandObservationLibrary)$' -benchmem -cpu=4 -benchtime=305ms`，前后各三次取中位数。重复参数表另用 `BenchmarkRepeatedSchemas`、235ms，含未填必需参数时的诊断。

| 场景 | 耗时 | 分配字节 |
| --- | ---: | ---: |
| 公开命令目录 | 559 → 430 µs | 1,114,538 → 626,924 |
| 表单目标选项 | 131 → 4.3 µs | 357,569 → 4,096 |
| 校验一步 `ui.state` | 218 → 0.69 µs | 551,736 → 168 |
| 校验 32 步 `ui.state` | 235 → 11.8 µs | 560,354 → 6,788 |
| 校验 32 步 `settings.edit` | 261 → 15.2 µs | 620,841 → 12,953 |
| 含定义和草稿的状态校验 | 572 → 325 µs | 669,319 → 114,407 |

**真实 Git 和 macOS 原生。** 应用专项含临时仓库的 UI 队列查询。基准仅测 Go 进程内的命令路径，下节的原生对照截止到上一版。

## 合并界面后的五仓库原生对照

**范围。** 比较界面合并点 `094c286` 与 `a0c74e4`。固定 QA 727 和 729 以编译覆盖读取合并点源码，QA 728 使用优化后的源码。三包由同一 QA 构建脚本签名，使用同样的进程内测量代码和窗口设置。依次测合并版、优化版、优化版、合并版，每组两次正常运行和一次单列的剖析，共 12 次。每次用临时状态，启动与退出均检查工作区锁。全部结束后，原 QA 的 78 个文件和五仓库可用的 Git 元数据校验值一致。

**macOS 与真实本地 Git。** Apple M2 Pro，五个仓库合计 288,116 条历史，五页历史、五页代码搜索和十页 Diff。正常运行按稳定命令开页，切换仓库，再对每个仓库两次切到当前分支和全部引用。下表取回到首仓库、仍保留 20 个标签时各版本四次的均值。未由测试代码强制回收。

| 观察项 | 界面合并版 | 优化后 |
| --- | ---: | ---: |
| 进程 RSS，MiB | 451.8 | 440.4 |
| macOS 物理占用，工具显示 MB | 386.0 | 364.5 |
| 最近一次 GC 报告的存活堆，MiB | 160.5 | 152.8 |
| Go 运行时 Sys 减 HeapReleased，MiB | 263.3 | 250.0 |
| 启动以来 Go 累计分配，MiB | 2,499.0 | 2,021.5 |
| 进程用户与系统 CPU 合计，秒 | 16.08 | 13.08 |
| GC 次数 | 59.5 | 50.5 |
| 另测关完所有仓库 8 秒后物理占用，工具显示 MB | 265.0 | 219.0 |

每版合并 92 次仓库激活，命令发出至目标页面首次就绪，中位数 45.3 → 43.4 ms，P95 65.11 → 58.99 ms。切到当前分支各 40 次，中位数 208.8 → 146.6 ms，切回全部引用 165.7 → 150.8 ms。关闭仓库各 20 次，中位数 30.4 → 32.0 ms，P95 54.61 → 44.93 ms。原生后台采样包含窗口与本机负载波动，不能保证每次都更快。

**单列剖析。** 每版另起两个进程，加载完 20 页后分别连续回切 60 次，在两端做受控回收和剖析。此段平均分配 1,321.5 → 1,060 MiB，CPU 9.26 → 8.33 秒。普通运行关闭全部仓库 8 秒后，四次优化版均已释放原仓库和页面的弱引用，最近一次 GC 报告的存活堆为 27 MiB。RSS、macOS 物理占用、Go 管理内存和存活堆的统计范围不同，不能相加。专项采样使用临时编译覆盖，未升级日用版。

## 命令目录和状态校验

**隔离验证。** 在同一应用实例分别执行上一版和当前版观测逻辑，逐次核对 SHA-256 摘要、状态令牌、命令库筛选和公开定义。简体中文与英文，历史、精确提交集、代码搜索、Diff 四类页面，组合内置、用户、草稿、归档、无效记录、同 ID 覆盖、多词及空白搜索共 896 组，结果一致。回归测试还逐条核对内置命令四个动态字段、无用户命令时的空数组、不可见定义与草稿修改后的令牌变化。公开查询保留全部字段，草稿不会出现在可执行目录。

Apple M2 Pro 上运行 `./scripts/go.sh test ./internal/app -run '^$' -bench '^Benchmark(UIStateTokenPages|CommandObservationLibrary)$' -benchmem -cpu=4 -benchtime=310ms`，与前版交替各三次。下表按一次内部状态校验取中位数。

| 场景 | 耗时 | 分配字节 |
| --- | ---: | ---: |
| 1 页 | 322 → 284 µs | 230,959 → 102,364 |
| 8 页 | 518 → 482 µs | 326,001 → 197,487 |
| 32 页 | 1,186 → 1,147 µs | 647,896 → 519,280 |
| 含用户定义和草稿 | 725 → 552 µs | 1,342,869 → 669,182 |
| 同上并按两个词过滤 | 810 → 585 µs | 1,369,440 → 696,711 |

**真实 Git 和 macOS 原生。** 表内没有磁盘、Git 子进程或窗口绘制。应用专项测试另覆盖临时 Git 仓库中的命令路径和恢复。

## 历史徽标和行菜单

**隔离与临时 Git。** 覆盖同名引用、分支共用上游、上游移动、相同尾名的工作树、缺失 HEAD、比较窗口、返回值隔离、旧菜单失效及刷新后的工作树路径。应用专项与历史视图竞态测试、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkHistoryReferenceBadges$' -cpu=4 -benchmem -benchtime=330ms`，前后版本各三次取中位数。样本含 400 对本地与远端分支、1,600 个标签。以下只测收集及排序，不含绘制、跳转或 Git 读取。

| 徽标范围 | 耗时 | 每次分配字节 |
| --- | ---: | ---: |
| 全部 1,600 行 | 682 → 257 µs | 1,674,922 → 399,712 |
| 首批 200 行 | 674 → 106 µs | 1,674,923 → 85,048 |
| 单行菜单 | 671 → 34 µs | 1,674,923 → 848 |
| 连同新引用索引重建 | 1.61 → 1.17 ms | 2,057,368 → 781,029 |

**真实 Git。** 五个本地仓库，4,200 个引用，包含 79 个同提交的上游配对。按空窗口、前 200、前 5,000、倒序抽取、全量和部分引用构造 30 份文档。337,125 行、6,624 个徽标、286 组单行菜单目标，检查完整标识、顺序、标签和中英文提示，结果与前版一致。HEAD、索引及打包引用均未变。

**macOS 原生。** 本轮没有逐个点击原生引用菜单，以上数据不含窗口响应时间。

## 跨页侧栏与折叠分组

**隔离验证。** 覆盖页间规则不同、收藏与引用原地修改、过滤后折叠、最近八项上限、带冒号的光标键、旧光标回落、快照反向修改与查询写入门禁。侧栏、收藏、键盘及导航专项竞态测试和命令审查通过。上一轮图线改动后的全量测试共 105 个包，2,382 项通过，59 项跳过。

Apple M2 Pro 上 `./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkSidebarReferencePages$' -cpu=4 -benchmem -benchtime=320ms`，与上一版交替各三次。2,400 个引用的中位结果如下。分配为每次调用累计值。

| 场景 | 耗时 | 分配字节 | 分配次数 |
| --- | ---: | ---: | ---: |
| 八页重建及状态查询 | 6.20 → 2.32 ms | 13,237,311 → 836,056 | 30,537 → 5,467 |
| 重建折起的分组 | 284 → 84 µs | 1,036,538 → 14,324 | 94 → 69 |
| 全部展开，光标在末行 | 401 → 73 µs | 455,491 → 4,884 | 9,769 → 111 |

**真实 Git。** 五个本地仓库合计 4,200 个引用。640 组不同排序、收藏、范围、过滤与折叠状态，108,572 行及 984 个可展开分组的联合摘要保持一致。HEAD、索引及打包引用的校验值未变。

**macOS 原生。** 上述时间与分配是 Go 基准，未据此推算原生工作区 RSS。

## 最后一个仓库关闭后的堆回收

**隔离验证与临时 Git 仓库。** `TestDesktopHeap` 覆盖 31 和 32 MiB 边界、等待中先恢复默认增长目标、按空闲时重新测得的堆决定是否回收、每次关闭只消费一次请求、立即重开、外部 GC 配置及窗口退出。正式 `repo.close` 只在最后一个仓库关闭时安排回收。专项竞态、命令审查、路由、合同与 `go vet ./...` 通过。

**macOS 原生对照。** 五仓库切换完成后有一次空闲检查没有触发回收。固定 QA 735 先用默认策略复现，关闭单一大仓库约 10 秒后仍能读到最后一个仓库和页面的弱引用。采样结束后单独诊断 GC，两者均消失。按最近一次存活堆至少 48 MiB 且当前未归还堆至少 64 MiB 补充触发的草案仍漏掉多次单仓关闭，未采用。

QA 736 在同一包中切换 128 和 48 MiB。每次启动独立状态，通过正式命令关闭最后一个仓库，约 10 秒后记录，再单独进行诊断 GC。下表按每版各两次计，Go 运行时占用取 `Sys - HeapReleased`，`footprint` 为 macOS 物理记账，两者口径不同。采样之前未手动回收。

| 工作区 | Go 运行时占用，MiB | 物理记账，MB | 仍可访问的原仓库及页面 |
| --- | ---: | ---: | ---: |
| PostgreSQL 单仓 | 72–73 → 25 | 143–144 → 98–110 | 1 和 1 → 0 和 0 |
| 7.8 万提交单仓 | 62–65 → 27–28 | 133–136 → 102–105 | 1 和 1 → 0 和 0 |

两组单仓共四次，关闭至采样的进程 CPU 增量均值约 49 → 63 ms。主进程 RSS 的采样值仍在 183–194 MiB 之间。五仓库各两次，其中一次检查时未归还堆为 123 MiB，48 MiB 方案收回了原会话和页面。立即重开 PostgreSQL 未触发空闲回收，107,104 条历史仍可用。

QA 737 在相同代码中交替选用 48 和 32 MiB。SQLite 两轮的 Go 运行时占用从 43、47 降到 24、25 MiB，物理记账从 114、125 降到 100、104 MB。两次新增的后台回收分别耗时 3.9 和 8.5 ms。DuckDB 四次检查时为 47–49 MiB，32 MiB 覆盖了低于原候选门槛的一次。TiDB 的 25 MiB 未触发额外回收，仍会等待自然 GC。立即重开的 DuckDB 保留 57,263 条提交且未额外回收。32 MiB 下另测两次大仓库单独关闭，空闲后均没有原仓库和页面的存活弱引用。最终采用 32 MiB，仅改空工作区的一次性检查。样本中的回收在后台耗时 3.9–10.2 ms，不能据此保证所有机器的耗时或 RSS 降幅。

常规 QA 738 已去除测量代码，通过签名验证。临时 Git 仓库包含 132 个标签，原生窗口通过辅助功能触发刷新，核对替换后的提交、文件内容及重启后的阅读位置。复原并逐文件核对 QA 工作区后重新启动，验证两个原仓库、两个历史标签、当前仓库与选择均一致。

## 五仓性能目标和停止条件

**测试条件。** Apple M2 Pro，同一 Go 1.27.3 和 MyGo 版本。界面合并点 `094c286`、提供目标参照的 `c203135`、本轮产品代码 `e2c7795`。固定 QA 763–767 按合并版、中间版、当前版、当前版、中间版、合并版的顺序运行，后半组反转组内次序。当前版的两组共用 QA 765。另两版通过编译覆盖使用各自的源码。旧图按其原有键和 FNV 颜色规则计算相同观测量。临时窗口通过正式命令切换页面和范围，等列表、选择、详情和文件读取完成。每组 11 次独立启动，共 66 次。保持五个真实仓库不变，测试工作区全程隔离。

每版每个自动上限取四次自然运行的均值。五仓各一页历史、一页代码搜索和两页 Diff。默认上限下最大仓库只自动载入 200 条，全部五仓共 181,212 条。不限量共 288,116 条。20 页就绪后切换仓库，再对每仓做两次当前分支和全部引用的往返，共 20 次范围变化。回首仓时保留全部页面。各版活跃阶段均未强制回收。RSS 取 QA 主进程，物理记账为 `footprint` 的显示值。CPU 为该进程自启动以来用户与系统时间之和，不含 Git 子进程。

| 加载及阶段 | 主进程 RSS MiB，合并版 → 中间版 → 当前版 | 物理记账 MB，合并版 → 中间版 → 当前版 |
| --- | ---: | ---: |
| 默认，20 页就绪 | 368.4 → 311.0 → 302.6 | 351.0 → 292.0 → 282.3 |
| 默认，分支往返后 | 410.1 → 360.0 → 342.5 | 355.3 → 333.5 → 305.3 |
| 不限，20 页就绪 | 385.8 → 356.6 → 347.9 | 362.3 → 335.5 → 317.0 |
| 不限，分支往返后 | 440.9 → 409.0 → 389.9 | 387.0 → 346.3 → 335.8 |
| 不限，保留 20 页静置 17 秒，每版两次 | 434.8 → 403.5 → 389.9 | 349.5 → 292.5 → 288.0 |

当前版默认往返后的范围为 330.9–356.5 MiB 和 295–321 MB，不限量为 386.3–395.5 MiB 和 327–344 MB。用来提出目标的较早一次[同版本对照](#首读前台检查与图行的五仓原生复测)记录为 347.6 → 395.8 MiB、330.3 → 349.0 MB。本次中间版的实际均值更高。350 MiB 和 300 MB 在全量连续操作时均未达到，不能把默认、静置和全量的最好读数拼在一起。

| 计到分支往返后 | 合并版 | 中间版 | 当前版 |
| --- | ---: | ---: | ---: |
| 默认，Go 累计分配 MiB | 2,369.5 | 1,422.3 | 1,406.8 |
| 默认，CPU 秒 | 15.14 | 10.53 | 10.47 |
| 不限，Go 累计分配 MiB | 2,509.3 | 1,482.5 | 1,468.8 |
| 不限，CPU 秒 | 16.74 | 10.91 | 11.41 |
| 不限，激活仓库中位 / P95 ms | 44.1 / 59.7 | 32.1 / 43.9 | 31.1 / 38.4 |

每版每种上限各 92 次仓库激活。不限量 CPU 比合并版少约 32%，比中间版多约 4.7%。默认上限下，PostgreSQL 第二次从当前分支回到全部引用的中位时间 312.1 → 173.9 → 40.7 ms，不限量时为 93.2 → 70.9 → 77.9 ms。每格四次，单次耗时有波动。默认上限下，57,263 条记录的仓库从一次显示整段历史改为先交付 200 条，首批中位 1,105 → 527 → 466 ms，就绪中位 1,154 → 995 → 945 ms。

**快速跳转。** 每版另外独立启动十次，全部历史载入后依次切到五仓，测量首个查询 `fix` 的完成时间。各 50 次。峰值为进程自启动至跳转组结束的 RSS 采样峰值均值。

| 指标 | 合并版 | 中间版 | 当前版 |
| --- | ---: | ---: | ---: |
| 首次输入中位 ms | 118.82 | 43.98 | 36.31 |
| 首次输入 P95 ms | 227.26 | 67.06 | 44.95 |
| 超过 70 ms 的次数 | 40 | 0 | 0 |
| RSS 峰值 MiB | 636.6 | 369.4 | 335.6 |

**一致性和释放。** 正反两组共 1,170 组图形抽样，核对行号、标题、提交 ID、颜色、折叠、边界和连线。330 个选中提交及正文摘要、750 组跳转结果一致。各版四次关仓后额外等待约十秒。合并版有一次还可读到一个仓库和一个页面的弱引用，期间没有发生 GC。反向组同一阶段也看到一组弱引用，回收后失效。不能据此推断前一次有泄漏。中间版和当前版各四次均全部失效。当前版关仓后默认和全量物理记账分别为 189.5、215 MB，RSS 仍为 346.7、384.7 MiB，每项两次均值。

**单列回收诊断。** 66 次中的 12 次独立启动在检查点回收，未纳入自然运行表格。每版每种上限各两次。全量 20 页时堆对象均值 162.52 → 121.36 → 120.26 MiB，分支往返后 159.55 → 138.29 → 136.50 MiB。当前版默认加载时，20 页就绪和往返后分别为 92.34、115.38 MiB。堆对象、Go 运行时管理的内存、RSS 和物理记账不能相加。

另起四个当前版进程排查占用。三次读取分配来源，含不限量两次、默认一次。不限量往返后堆对象分别比打开 20 页时多 16.46、16.31 MiB，涉及遍历 ID、查询摘要、分支缓存的折叠表及原生控件。第四次不限量，先保持所有页打开。静置约 11 秒后记录 RSS 377.0 MiB、物理记账 296 MB、Go 运行时 `Sys - HeapReleased` 225 MiB。诊断程序随后主动回收，再单独调用 `FreeOSMemory`，该调用约 13 ms。约两秒后对应读数为 377.0 MiB、266 MB、184 MiB。没有把这套诊断步骤加入活动窗口的产品路径。

**回归及恢复。** 105 个包按隔离目录分组。先补齐两处配对存储的边界审查，再完整复跑，2,528 项顶级测试通过，59 项跳过。命令边界、路由、注册合同、`go vet ./...` 和改动范围的竞态检查通过。原生各组核对原 QA 的 78 个文件及五仓的 15 项 Git 元数据。本轮对照使用本地仓库。

恢复常规 QA 768 时核对签名与临时测量代码已移除。独立 132 标签仓库中用辅助功能触发刷新，确认替换后的历史、正文、文件及 Diff，重启后仍一致。还原原 QA 状态并逐文件核对，无参数重新打开，检查工作区锁、两个仓库标签、两个历史页、前台仓库和选中项。

## 长滚动与多仓阅读状态的重复基准

**隔离基准。** 两组基准用临时数据，不依赖测试机的仓库和用户工作区。可在项目根目录复测。

```sh
./scripts/go.sh test -p=1 -run='^$' -bench='^Benchmark(ListAnchorFrame|WorkspaceClosedReadings)$' -benchmem -benchtime=400ms -count=3 ./internal/stdwidgets ./internal/app
```

本机 Apple M2 Pro、Go 1.27.3。将同一份基准分别放在两版实现上，按旧新交替各三组取中位数。

- `ListAnchorFrame` 在新窗口或滚过 60,000 行后，回到行号 20，固定视口、鼠标位置和预渲染范围。只计重复绘制。相对 `c429784`，初始帧 15.35 → 14.84 微秒，长滚动后的帧 163.79 → 15.35 微秒。四组每帧均分配 56 字节。判断退化时对比同一次测试中两组的相对变化。
- `WorkspaceClosedReadings` 使用五个已关闭仓库，每仓保留 80 条访问，起点数分别为 1,000、1,200、600、50 和 100。工作区约 21 MB。相对 `ae55261` 的应用层代码，编码 21.43 → 20.64 ms，分配 30.92 → 23.53 MB。直接解码 47.31 → 46.97 ms，分配约 55.42 MB，没有明显变化。复制 1,200 个起点的单仓阅读状态 28.41 → 2.02 ms，分配 60.50 → 1.54 MB。未计文件读写或 Git 重建。

## 大工作区读取与设置配对文件的缓冲区

**隔离检查。** 覆盖零长度、上限前后、显著超限及不可预知大小的管道。配对记录用空值、重复键、无效 UTF-8、空白、数字和大量需转义的字符与原 JSON 逐字节比较。保存后修改调用方数据，恢复后改写返回缓冲并重复恢复，均不改变磁盘记录。另查旧设置、新设置、冲突、更新的工作区、文件损坏和目录同步失败。会话存储包三轮回归与竞态检查通过，应用层配对、目录和恢复相关竞态检查通过。

**QA 副本上的存储对照。** 26.94 MB 的五仓工作区，分别测试原实现、只调整缓冲所有权、再加流式编码。正反各一次独立进程，每次四遍，测试计时前诊断回收两次。每版八次中位数，原实现与最终版如下。打开包含获取单写者锁，配对准备包含校验、确认原工作区和原子写入。两版配对记录均为 26,944,052 字节且完整摘要一致。

| 存储操作 | 耗时 ms | 累计分配 MB |
| --- | ---: | ---: |
| 打开并读取工作区 | 4.24 → 3.79 | 56.10 → 26.95 |
| 准备配对文件 | 87.81 → 79.01 | 214.65 → 80.86 |
| 读取并核对配对恢复 | 70.45 → 69.58 | 110.00 → 53.91 |

**应用层合并对照。** 相对 `5ce3ed2`，同时包含工作区编解码修改。两版按旧、新、新、旧顺序在独立临时目录中运行，各六次。读取文件并安装五仓共 485 条访问的中位时间 104.80 → 74.99 ms，累计分配 127.92 → 98.77 MB。安装未执行打开仓库或用户命令，文件哈希未变。另测准备配对快照并写入设置，343.82 → 282.74 ms，累计分配 544.92 → 216.04 MB。各轮实际读取保存的设置并核对恢复字节。时间包含本机写入波动，累计分配与进程 RSS 含义不同。

## 工作区恢复和目录变更避免重复编解码

**隔离和临时 Git。** 使用带多行中英文与转义字符的大草稿执行 `repo.source.configure`，核对原页面、最终存盘草稿和目录关闭提案的完整编码。设置配对更新先注入无效浮点数，确认未产生待恢复记录，再保存有效候选。修改内存中的草稿后，恢复结果仍与保存时的完整字节相同。另查尾随内容、截断、字段类型错误和合法空白，解码失败保留原值。工作区、目录、收藏、配对恢复和相关撤销操作的专项与竞态检查通过。

**QA 副本上的隔离对照。** 以 `5ce3ed2` 为基线，取 QA 761 临时工作区中五仓、485 条访问的 26,943,634 字节副本。每次计时前在测试进程回收两次。相同记录分别作为关闭和打开的仓库，新旧交替各六次。关闭仓库的数据解码中位耗时 111.90 → 73.01 ms，编码 72.38 → 32.44 ms，编码累计分配 387.66 → 31.82 MB。打开仓库的数据解码 117.98 → 79.31 ms，编码 73.41 → 35.47 ms。解码分配仍约 71.77 MB。每次编码均逐字节核对。

另把同一组关闭仓库记录加入隔离目录。旧、新、新、旧四次启动，每次三遍。下表为每版六次中位数，累计分配包含过程中的临时对象，所有磁盘操作都在临时目录。

| 操作 | 耗时 ms | 累计分配 MB |
| --- | ---: | ---: |
| 生成目录关仓提案，未发布 | 213.33 → 132.08 | 491.06 → 135.24 |
| 准备配对快照并写入设置 | 314.12 → 266.48 | 544.92 → 349.86 |

提案与原编码逐字节相同。每次从实际写出的设置和原工作区恢复，核对完整候选后清理。恢复核对未计入表中。这些是应用方法和存储层的耗时，未计原生窗口调度。

## 重开时沿用导航记录中的相同查询起点

**隔离与临时 Git。** 2,100 条提交、151 个起点，使用 `repo.open`、`history.scope`、`history.select` 和 `repo.close`。复现中连续打开四次、最后保留 15 条访问，原实现有四份相同的长列表，改后只有一份。永久测试另查重启解码、前进、后退、未提交输入、选中详情、再次打开、请求与失败查询各自的顺序，以及修改原恢复数据不会改变已共享的记录。导航、目录、工作区和引用范围专项及竞态检查通过。

**本地引用与隔离模拟。** 从五个真实仓库取得 1,361、1,693、730、50、112 个查询起点，按每次重开创建新引用文本的方式构造 18 轮访问，合计保留 500 条。每种实现两个进程，各预热一次后计时四遍，取中位数。相对 `96a60f1`，去重后实际分配的 ID 槽位 72,173 → 27,064，回收后保留堆增量 7.32 → 2.23 MB。构造耗时 24.25 → 24.62 ms，累计分配 78.20 → 78.29 MB。把门槛进一步降低到 32 项时保留 1.61 MB，收益较小，保留原门槛。三版序列化长度均为 25,860,487 字节且哈希一致。15 项 Git 元数据复核一致。模拟不含 Git 等待时间，也不作为原生内存读数。

**macOS 原生。** QA 761 和 762 各进行 18 轮同窗五仓开关。每轮 20 页、288,116 条提交、20 次范围变化。末五轮均保留 485 条访问、250 条撤销或重做记录和 100 条命令结果，查询中逻辑 ID 数均为 561,148。三个大引用仓库末轮各从 11、14、14 份相同列表变为 1 份。计入小列表的实际分配槽位 71,517 → 26,408。关仓后堆采样中归于引用读取的存活估计 6,918 → 1,473 KiB。

末五轮各在关仓约十秒后观察，RSS 中位数 463.7 → 452.4 MiB，物理记账 301 → 272 MB，堆对象 75.93 → 70.48 MiB。各版只有一次连续运行，保存和 GC 时点不同，不把这些差值当作稳定收益。每轮关仓后旧会话和页面弱引用均已失效。两版各 360 组图形抽样和 90 次选中项及正文的完整序列相同，每版 85 次重开与前次关仓选中相符。无保存错误，原 QA 的 78 个文件及 15 项真实仓库元数据核对一致。

## 虚拟行的布局位置只在本轮绘制时读取

**隔离界面对照。** 在 MyGo 测试窗口对照 `c429784` 和本次实现。普通列表及带表头表格各 50,000 个可变高度行。覆盖小数滚动、大步跳转、恢复行内偏移、在顶端插入记录、隐藏后重挂、窗口尺寸、缩放、清空后重建和跟随末尾。每版各两次运行，每次 410 个检查点的完整图像、可见范围、行内偏移、跟随和等待状态一致。普通列表有一次大步跳转少构建一遍，最终位置完全相同。永久测试另查过期标记不可读取，连续滚动时标记数量等于本轮实际构建的行数。

另用 168 × 143 的简化列表，保留同一窗口，预热后每次滚动 220.75 像素，共 6,000 次，终点为行号 60,385 加 18.5 像素。旧新交替各三次，取中位数。每 2,000 次后在计时外诊断回收，再测原地重绘。

| 指标 | 原实现 | 本次 |
| --- | ---: | ---: |
| 首批 2,000 次滚动 ms | 221.48 | 110.21 |
| 末批 2,000 次滚动 ms | 629.24 | 110.60 |
| 末轮原地重绘 120 帧 ms | 20.29 | 2.08 |
| 全程累计分配 MB | 11.33 | 2.68 |
| 回收后存活堆增量 MB | 3.87 | 0.32 |

滚动耗时包含列表自身的布局与绘制。控件、历史、逐行追溯、导航、讨论列表和应用层滚动恢复专项及竞态检查通过。这组耗时与存活堆均来自隔离测试。

**macOS 原生。** 固定 QA 760、761 各用同一窗口完成 18 轮五仓 20 页，均加载 288,116 条提交，每轮切换范围 20 次，关闭附加标签和全部仓库再等约十秒。各 360 组图形抽样、90 次选中提交及正文的完整序列一致，85 次重开都与之前关仓时的选中项相符，每轮关仓后旧会话和页面弱引用都已失效。五仓到第 14 轮时各保留 97 条访问，合计 485 条，之后数量稳定。工作区按原格式保存成功，原 QA 78 个文件和 15 项仓库元数据复核一致。

两次诊断以 64 KiB 的间隔抽样堆。末次关仓后，窗口控件绑定的存活估计从 3,881 KiB 降至 155 KiB，原有 3,753 KiB 来自行定位标记的调用栈在新版未采到。两版间还包含工作区编码等调整。各取最后五轮关仓后的中位数，RSS 484.4 → 463.7 MiB，系统物理记账 272 → 301 MB。两者方向不同，保存和回收时点也有波动。这里只用调用栈定位保留原因，不能从单次长测推断整窗常驻节省。

## 大工作区首次保存和导航列表编码

**隔离测试。** 覆盖已关闭与运行中的仓库、不同的请求和实际查询、短列表、过小的容量预估、空与缺省切片、非 ASCII 及非法字节、HTML 转义和浮点编码错误。校验修改后续输入不会改变已提交的缓冲区，独立工作区转换仍可安全编辑。重启时仅使用已安装的 v2 输入长度。旧版保留迁移副本，不支持的版本仍受保护。

**隔离 QA 副本。** 使用同一份五仓、485 条访问的临时工作区。以 `b2c33af` 为基线，旧、新、新、旧四次独立进程，每次预热后计时四遍。先在临时目录实际读取工作区，取各版安装流程提供的首个容量预估。另把相同记录当作已打开仓库，按上一次输出长度准备后续保存。每轮编码前做两次诊断回收，避免把残留编码缓冲的复用当成稳定收益。每版各八次中位数如下。

| 编码路径 | 耗时 ms | 累计分配 MB | 字节数 |
| --- | ---: | ---: | ---: |
| 重启后首次保存已关闭仓库 | 40.68 → 29.78 | 199.96 → 31.82 | 26,943,634 |
| 运行中再次保存已打开仓库 | 32.42 → 29.56 | 40.90 → 31.82 | 26,943,207 |

各次完整字节和摘要与原编码一致。另一次后续保存对照中耗时差不到 1 ms，主要收益是减少重复分配。未将磁盘写入、窗口启动或 GC 计入编码时间。

## 重开仓库时复制长导航轨迹

**隔离与临时 Git。** 重复访问、相同内容的独立切片、仅中间顺序不同的 ID、缺失或不同的工作区及页面、请求与结果不同、失败信息、空与缺省数据、Unicode、非法 UTF-8 和独立字段的编码错误。与完整 JSON 往返逐字段比对，再修改新记录，确认原有页面和访问记录保持不变。仓库快照、目录激活、重开与导航的相关竞态检查通过。

**隔离 QA 工作区样本。** 使用 QA 759 第 16 轮关闭五仓后的副本，26,943,634 字节，485 条访问，实际查询共 280,574 个起点。测试进程对比 `ae55261` 和本次实现，按旧、新、新、旧运行，每次先预热，计时四次。每版八次的五仓合计中位数如下。

| 复制耗时 | 累计分配 | 分配次数 |
| ---: | ---: | ---: |
| 98.20 → 26.42 ms | 204.19 → 17.56 MB | 586,267 → 49,487 |

基线单次分配范围 151.92–204.20 MB，新版 17.56–20.80 MB。每次逐字段比较解码结果、逐字节比较完整回写结果，对新记录的修改均未影响源记录。计时不含 Git、读写磁盘或原生绘制。文件大小未改变，这些是累计分配，不能直接换算成 RSS 降幅。

## 历史表格焦点与退出后的面板释放

**macOS 原生定位。** QA 759 保持同一窗口，五仓每次打开 20 页，不限量读取 288,116 条提交，切换范围 20 次，关掉附加页及全部仓库，再等待约十秒，共 18 轮。各轮旧会话和页面弱引用都已失效。360 组图形抽样一致，85 次重开均与前次关仓时选中提交和正文相同。第 14 至 18 轮五仓合计保留 485 条访问、100 条命令结果、250 条撤销或重做记录，工作区文件 26.94–26.95 MB，保存成功。原 QA 状态 78 个文件和 15 项仓库元数据均未改变。

额外启用堆采样，记录第一轮和末轮关仓后仍有引用的分配。历史渲染入口的直接分配估计多 6,736 KiB，窗口控件绑定多 3,881 KiB。追踪发现旧的焦点注册持有每个历史面板的字段地址，直至整个窗口销毁。仓库或页面的弱引用失效不能证明所有原生组件都已释放。

**隔离测试。** 保持同一 MyGo 测试窗口，反复挂载和移除 80 个历史场景，清空显示并回收。两次对照均为 `80ed6d6` 存活 80 个旧面板，改后为 0 个。保留 32 个场景的回归测试。两版各五次检查同场景内替换表格后仍可用方向键选择、输入框焦点不被夺走、新场景不继承前一场景焦点。完全相同的控件身份重新出现时保留框架原行为。另测旧菜单不能访问替换行或已退场端口，组件审查拒绝重新引入面板焦点字段。

## 模糊匹配的大小写和词边界

**隔离测试。** 全部字节、非法编码、大小写、组合字符、两类数字、非拉丁文字、多个同分命中、跨 250 字符位置惩罚上限，以及前置非连续命中。通过独立遍历算法核对分数和原字符坐标。比较了额外为单字查询设置独立评分路径的方案，实测各词合计收益不明显，保留统一评分实现。

**本地实际数据。** 以 `6e7e841` 为基线，五仓全量 288,116 条历史，共生成 293,449 条候选。每组依次测 16 个查询，含单字、双词、大小写不同的缩写 ID、完整提交 ID、分类、空查询及无命中。新旧交替各启动三次，每次重复三遍。候选、80 组查询的命中数、行号、可见结果、分数及高亮摘要相同，15 项仓库元数据未变。

每个查询取五仓合计耗时的九次中位数，再将 16 项相加，1,075 → 743 ms。其中 `fix` 为 68.1 → 47.8 ms，`a` 为 75.4 → 48.8 ms，无匹配长词为 45.0 → 33.1 ms。累计分配中位数之和两版均约 3.13 MB。计时仅含准备完候选后的排名刷新，不代表用户在单个仓库的输入耗时。

## 快速跳转复用唯一的提交顺序

**隔离测试。** 检验同一提交数组的不同前缀、独立且重叠的页面、重复 ID、短布局、同内容的另一份布局、收藏和最近记录。用完整候选逐项对照多个类别的数量、排名、已选行和高亮。7、40、64 字节各逐位置遍历所有字节值，另查长度边界和输入空白。快速跳转、图和模糊匹配的竞态检查通过。

使用带已发布索引的 78,000 条合成历史，新旧交替各三次，`navigation.input` 首次查询中位 15.52 → 12.26 ms，分配 9.61 → 5.48 MB。8,000 行的 `BenchmarkNavigatorCommitSources/indexed` 为 0.85 → 0.56 ms，分配 1.06 → 0.56 MB。独立副本与互不相交的标签仍走多窗口算法。

**本地实际历史。** 以 `6fd8aec` 为基线，五仓 288,116 条提交，包含大小写哈希、普通文本、多词、分类和空查询。四种实现正反顺序各启动一次，每仓一次预热、三次计时，共六次。每次运行核对候选数 293,449、所有普通提交的 ID、作者和标题、收藏和最近提交，以及 60 组查询的总数、行号、可见结果、排序分数和高亮。摘要及 15 项仓库元数据一致。

| 生成候选 | 五仓耗时 ms | 五仓分配 MB | PostgreSQL 耗时 ms | PostgreSQL 分配 MB |
| --- | ---: | ---: | ---: | ---: |
| 原实现 | 55.40 | 33.06 | 20.23 | 10.38 |
| 仅复用索引 | 45.45 | 18.02 | 16.07 | 5.89 |
| 仅查表校验 | 22.92 | 32.98 | 7.78 | 10.33 |
| 两项合用 | 11.58 | 18.02 | 3.78 | 5.89 |

五仓列为各仓中位数之和。表内只计从已加载历史组装可搜索候选，未包含 Git、排名或原生绘制。

## 导航轨迹中的重复查询起点

**隔离测试和临时 Git。** 同一页面交替访问大范围与单分支，覆盖不同页面与工作区、只交换中间两个 ID、重复的 ID、空与缺省列表、请求与实际查询不同、可改写的工作区结构及再次编辑活动查询。临时仓库含 2,100 条提交和 151 个标签，通过 `repo.open`、`history.scope`、`history.select` 创建访问记录。工作区序列化和解码后，重新安装导航轨迹，执行 `navigation.back` 及 `navigation.forward`。原选中详情、查询顺序、导航光标和未提交草稿保持。导航、工作区、目录、查询及范围相关的应用测试和竞态检查通过。

**实际 Git 数据和受控快照。** 从五仓读取引用及工作区，按实际顺序共 3,946 个查询起点。每仓在当前分支和全部引用间交替构造 100 条访问，合计 500 条。以 `a64df55` 的导航实现为基线，旧新交替各三次。捕获并保留运行中的导航轨迹及工作区，单独测量重新解码。两版生成和回写的 18,292,185 字节完全相同，应用数据与临时仓库状态独立，15 项 Git 元数据未变。

| 阶段 | 耗时中位 ms | 累计分配 MB | 回收后堆对象增量 MB |
| --- | ---: | ---: | ---: |
| 生成并捕获 500 条访问 | 5.85 → 6.11 | 19.86 → 19.86 | 12.40 → 2.85 |
| 解码工作区 | 42.71 → 45.12 | 49.43 → 49.43 | 26.56 → 2.49 |

两阶段均从各自基线计量，不相加。磁盘体积和编码器的临时分配没有缩小。这里没有测量原生 RSS。

**macOS 原生开关对照。** 固定 QA 757 采用原增长门槛和原导航轨迹，758 同时包含较早调档和冻结列表复用。每版启动两个进程，不限量的持续六轮，默认上限的持续五轮。每轮打开五仓 20 页、切换 20 次历史范围、关闭其余页和所有仓库，等约十秒再重开。活跃期没有测试程序触发的 GC。下表给出每轮关仓静置后最近一次 GC 的存活堆，按 MiB 取整。

| 每次打开的范围 | 原版 | 新版 |
| --- | --- | --- |
| 288,116 条 | 27、34、38、43、48、49 | 26、32、35、38、41、43 |
| 181,212 条 | 27、34、38、43、46 | 26、32、35、39、41 |

两版每轮静置后旧仓库和页面的弱引用都失效。220 组图形抽样与 55 次打开选中结果逐版本对应。两仓初次打开选中全部引用中的最新提交，切过分支后选中当前分支的 HEAD。新版另外在关闭前记录提交及正文，逐次比对 45 次重开，全部保持关闭前的选择。每组核对原 QA 状态及真实 Git 元数据。两项优化一同生效，轮次间仍有其他数据增长，不能把这里的全部变化归于查询列表。

## 大工作区堆增长档位与持续切换

**隔离与临时 Git。** 堆策略测试覆盖实际存活量经过 94、96、121、139、81、80、48 MiB 的过程。临时已分配空间保持较大时也只能根据存活量调档。显式设置 `GOGC` 或 `GOMEMLIMIT`、短时间重开、关闭后台仓库、最后一个仓库和窗口退出均保留原规则。

**macOS 原生。** 在固定 QA 757 中临时覆盖策略参数，使用同一份 `9e25c7c` 代码和同一套五仓命令。工作区保持打开时未主动回收。不限量 288,116 条，各方案交替三次独立启动，下表为均值。CPU 为进程累计用户与系统时间，计到完成 20 次范围切换并切回首仓。

| 进入 / 退出 MiB | 两档增长目标 | 20 页 RSS MiB | 往返后 RSS MiB | 往返后物理记账 MB | CPU 秒 |
| --- | --- | ---: | ---: | ---: | ---: |
| 128 / 112 | 75% 和 45% | 349.8 | 409.5 | 352.3 | 10.98 |
| 96 / 80 | 75% 和 45% | 332.7 | 376.6 | 330.7 | 11.65 |
| 96 / 80 | 75% 和 35% | 332.9 | 373.8 | 325.7 | 12.24 |
| 112 / 96 | 50% 和 35% | 343.3 | 383.5 | 323.0 | 12.19 |

选用 96 / 80 MiB，保留 75% 和 45% 两档。不限量仓库激活中位数 31.8 → 32.1 ms，P95 为 38.8 → 44.9 ms。另用默认上限 181,212 条交替各四次，往返后 RSS 359.2 → 358.1 MiB，物理记账 332.5 → 312.3 MB，累计 CPU 10.43 → 10.76 秒。

**持续切换。** 原、新、新、原四次单独启动，每次全量打开 20 页后连续六轮，每轮 20 次切换，直到末轮才关闭页面和仓库。末轮均值 RSS 445.0 → 417.1 MiB，物理记账 369.5 → 373.5 MB，累计 CPU 34.91 → 35.48 秒。120 组回首仓图行抽样均相同。全部关闭约十秒后，四次检查的仓库与页面弱引用都已失效。活跃期间的存活量仍受导航轨迹、操作记录和不同读取窗口影响，不能把短测中的物理记账降幅外推到长时间使用。

**快速跳转。** 新旧策略各十次启动，每次五仓各输入一次，每组 50 次。首次输入中位 44.4 → 44.2 ms，P95 为 66.8 → 69.5 ms，最慢 68.4 → 76.9 ms。新策略两次超过 70 ms。到跳转结束为止的 RSS 峰值均值 368.0 → 344.9 MiB，跳转阶段累计 CPU 均值 2.11 → 2.26 秒。以上短测和跳转共 40 次启动，700 组图行抽样、200 次选中详情和 500 次跳转结果一致。每组结束后逐一核对原 QA 的 78 个文件及仓库 15 项元数据。

## 图形绘制和分页缓存的五仓原生对照

**回归。** 生产代码至 `9e25c7c`。105 个包按隔离状态分组执行，2,507 项顶级测试通过、59 项跳过。另跑历史读取、对象、摘要、图形、分页和定位相关的竞态检查。

**macOS 原生。** 同一台 Apple M2 Pro，固定 QA 754、756 为 `c203135`，755 为本次版本。旧、新、新、旧各七次独立进程，沿用[五仓首读对照](#首读前台检查与图行的五仓原生复测)的仓库、页面、分支切换和计时方式。28 次启动共核对 540 组图行抽样、140 次选中提交及正文、100 次跳转结果，摘要均一致。每组还核对原 QA 工作区 78 个文件和真实仓库 15 项元数据。

| 加载策略 | 建好 20 页 RSS MiB | 建好 20 页物理记账 MB | 往返后 RSS MiB | 往返后物理记账 MB | 往返后累计分配 MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| 默认 181,212 条 | 311.8 → 307.9 | 290.5 → 283.0 | 361.6 → 360.7 | 339.5 → 326.0 | 1,406 → 1,401 |
| 不限量 288,116 条 | 347.2 → 350.4 | 328.8 → 329.5 | 397.1 → 401.6 | 344.0 → 361.3 | 1,452 → 1,435 |

上表为自然回收，每版每种上限四轮均值。不限量往返后的 RSS 范围 391.0–403.2 → 398.6–408.8 MiB，物理记账 331–353 → 339–381 MB。另测每版两轮全部关闭，约十秒后原仓库与页面弱引用均已失效，物理记账均值 195 → 188.5 MB，进程 RSS 仍约 397 MiB。不可把驻留页全部计为存活的提交数据。

默认上限下，PostgreSQL 第一次从当前分支回全部引用的命令耗时中位 199 → 191 ms，第二次 203 → 44 ms。不限制条数时对应的第二次为 72 → 71 ms。每版不限量仓库激活 92 次，中位 26.2 → 23.4 ms，P95 为 39.3 → 32.1 ms。默认上限下为 24.0 → 28.1 ms 和 37.4 → 42.1 ms。另测快速跳转第一项输入，各 10 次中位 39.5 → 41.2 ms，P95 为 63.2 → 63.1 ms，样本量较小。

**独立回收诊断。** 每版每种上限各两轮，触发 GC 后对照堆对象均值。默认上限建好 20 页为 96.91 → 93.20 MiB，分支往返后 125.38 → 117.08 MiB。不限量分别为 121.14 → 121.19 和 138.20 → 138.13 MiB。只有分页场景的存活数据有明确下降。

## 分页历史的固定 ID 与首页复用

**隔离与临时 Git。** 两种对象名逐位置遍历所有字节，另测跨块、末尾、重复 ID、非对齐拼接、无效及混合宽度、取消与不适用的索引。临时合并仓库的引用前进后，原索引仍能按原顺序读取摘要和全文、补齐不连续记录并搜索正文。覆盖分页缓存的来源变化、绑定更新、请求长度、可写副本、会话隔离、深处锚点与关闭。应用测试由 `repo.open` 开始，读取下一页，定位到第 1,544 条并刷新，窗口、正文和选择保持。相关竞态测试通过。

**实际 PostgreSQL。** 与 `33d6f0b` 交替各三次，应用命令在当前分支 66,007 条与全部引用 107,104 条的 200 条首页之间往返。首回首页中位耗时 151 → 157 ms，仍调用两次 `git log`。每版六次热回首页的中位耗时 148.6 → 19.1 ms，区间内 `log` 两次降至零，分配 11.37 → 4.50 MB。完整分支热切回 29.3 → 29.6 ms。末次首页 GC 后堆对象 24.96 → 20.92 MB，浏览完整分支时热样本 27.66 → 29.83 MB。

另各两次追加读取到 400 条、显式加载全部、再往返、定位到 51,553 行偏移的窗口并刷新。显式加载全部中位 831 → 834 ms，累计分配 38.49 → 44.49 MB，包含还原整段 ID 的成本。两组对照的条数、选中详情、提交记录、父序、分页和图行校验一致，15 项 Git 元数据未变。以上是命令层与回收诊断，未计原生 RSS。

## 历史对象 ID 的逐字节校验

**隔离测试。** 40、64 两种长度的每个位置分别遍历 256 种字节，核对字符串和字节片段的判定与原字母表一致。Git 读取包全测、对象和历史流相关竞态测试、历史读取包竞态测试通过。

**实际 Git 输出。** 五个本地仓库各取日期序和拓扑序，共 576,236 个 ID。预先读出 Git 输出，再以 `a130313` 和本次实现各做六次解析。中位耗时 93.57 → 26.11 ms，两版均分配 34,006,280 字节、11,915 次。条数、顺序与全部 ID 摘要一致，15 项仓库元数据未变。此处只计内存中的流解析，未测 Git 遍历、原生界面耗时或 RSS。

## 退回分页范围后的大分支摘要缓存

**隔离与临时 Git。** 覆盖两种 ID 长度、跨块单父、根提交、多父顺序、不在窗口内的父提交、空与非空切片、完整时间范围、取消和不同来源。临时仓库从全部切到分页再带深处光标切回，核对相邻会话隔离、绑定更新、来源变更、可写命中、聚合计费以及并发关闭。Git 与历史读取包全测、相关应用命令的竞态检查和五轮并发缓存测试通过。审查约束按私有字段登记，另测回调、页面指针、额外字段和对外暴露均被拒绝。

**实际 PostgreSQL。** 当前分支有 66,007 条提交。先在独立测试中比较仅留 ID、保留紧凑记录和压缩标题。三轮中位数，重新读取摘要约 559 ms，紧凑记录展开约 0.72 ms，压缩标题展开约 32 ms。后者比紧凑记录再少占约 3.2 MB，另需约 37 ms 来压缩，未采用。

再以 `061ad02` 为基线，旧新交替各三次，通过 `repo.open` 和 `history.scope` 各做三次往返，核对选中正文、文件、完整提交字段、父关系、图行、分页与首批条数。回到 200 条首页后的最终 GC 后堆对象中位数 29.70 → 24.95 MB。六次热切回完整分支中位 30.1 → 33.8 ms，无新 `log` 调用，每次累计分配 6.67 → 14.07 MB。重复回首页仍有两次 `log`，158 → 169 ms，分配 8.73 → 11.37 MB。用保留较少的常驻数据换取重建成本。15 项 Git 元数据未变。此处是应用命令层，未测原生 RSS。

## 分支图可见线段绘制

**隔离界面测试。** 比较 `cef4891` 与新实现，使用 MyGo 测试窗口分别核对 840 组宽度、车道、间距、滚动和高亮组合，以及 1,728 组深浅主题和控件间距组合。每组画面像素、节点位置与横向偏移一致。最初仅按内容框裁剪会丢失留白里的连线，专门测试在该方案上可同时检出左右两侧缺线。两侧留白、双向斜跨和完全移出视口的用例在原版与最终版均通过。切换令牌及比较视图后点击图节点，分别核对选择、折叠与比较提交的命令目标。

**绘制基准。** 1,050 × 940 测试窗口，96 条合成记录，历史表格预热两帧，旧新交替各六组取中位。单线、24 线、96 线的每帧耗时为 0.603 → 0.597、0.791 → 0.651、1.479 → 0.665 ms。每帧分配分别 138 → 54、255 → 107、654 → 306 kB，分配次数 846 → 784、2,182 → 786、6,358 → 786。耗时有波动，单线未见明显提速。这里是隔离界面帧，未计真实 Git 读取或 macOS 原生输入到显示的总耗时。

## 首读、前台检查与图行的五仓原生复测

**回归。** 生产代码到 `c203135`。105 个包隔离分组执行，2,496 项顶级测试通过、59 项跳过。图、历史读取、历史展示、选中、折叠和引用范围等相关用例的竞态检查通过。

**macOS 原生验收。** 在同一台 Apple M2 Pro 上，固定 QA 749、751 运行 `20d6eed`，750 运行 `c203135`。旧、新、新、旧四组，组内改变启动顺序。每组七次单独启动，默认上限 100,000 和不限量各两次自然回收、一次回收诊断，另一次快速跳转。五仓各含一个历史页、一个代码搜索页与两个 Diff 页。每轮切回每个仓库，两次切到当前分支并恢复全部引用。首批记录于原生历史列表首次挂载且含数据时，完成记录需等命令、列表、选中详情等任务就绪。计时含 UI 帧调度。对照 28 次启动的 540 组图形抽样、140 次选中提交及正文和 100 次跳转结果，摘要一致。

**正常运行。** 每版本、每种上限各四次的均值。默认上限下 PostgreSQL 的 107,104 条只自动读取 200 条，五仓合计 181,212 条。不限量为全部 288,116 条。两个少引用仓库在新版本首次打开后均改为摘要，消除了原有 69,122 条全文常驻。

| 上限 | 时点 | RSS MiB | 物理记账 MB | 累计分配 MiB |
| --- | --- | ---: | ---: | ---: |
| 默认 | 建好 20 页 | 318.2 → 307.4 | 299.3 → 297.5 | 682 → 670 |
| 默认 | 分支往返 | 369.9 → 359.7 | 340.5 → 344.5 | 1,457 → 1,394 |
| 不限 | 建好 20 页 | 364.9 → 347.6 | 338.5 → 330.3 | 723 → 700 |
| 不限 | 分支往返 | 408.6 → 395.8 | 346.8 → 349.0 | 1,512 → 1,455 |

不限量分支往返后 RSS 范围 389.4–416.8 → 392.0–397.8 MiB，物理记账 341–359 → 331–364 MB。区间重叠。每版 92 次仓库激活中位数 28.8 → 24.6 ms，最长 54.0 → 72.5 ms。默认上限下 DuckDB 首批从整页改为 200 条，中位 1,011 → 475 ms，全部就绪 1,060 → 962 ms。TiDB 首批 323 → 280 ms，全部就绪 366 → 411 ms。另测快速跳转第一项输入中位 36.5 → 46.0 ms，P95 为 63.5 → 65.3 ms。首屏和最终就绪不保证同步提速。关闭所有仓库后另等约十秒的四次检查中，原仓库与页的弱引用均已失效。

**分开的回收诊断。** 每版、每种上限各两次，测量专用程序在检查点触发 GC。不限量组 20 页的堆对象均值 127.44 → 121.05 MiB，分支往返后 140.71 → 138.08 MiB。默认上限分别为 102.83 → 97.00 和 126.78 → 126.94 MiB。诊断值没有计入上表。

另用 QA 752 保留全部页面，每种上限一次，回首仓约 10 秒后在相同回收条件下比较移除临时分支缓存的影响。不限量 137.70 → 132.89 MiB，多数缓存条目与当前页共用提交数组。默认上限 124.92 → 103.78 MiB，其中当前窗口之外还缓存一份 66,007 条的 PostgreSQL 分支遍历，与当前显示的 200 条只重叠 32 条。缓存计费与实际独占字节不同。移除缓存仅为这次诊断，未在产品中丢弃已加载记录或新增主动回收。

每组检查 15 项真实仓库元数据及原 QA 的 78 个文件。恢复常规包时移除所有临时观测代码，使用正式 QA 脚本构建、验签 QA 753。临时 132 标签仓库经原生辅助功能验证替换提交后的刷新、正文、文件和 Diff，重启后保持。原状态逐文件一致，无参数打开后再次核对工作区锁、两个仓库和两个历史页的选中项。

## 历史图行的颜色标识

**隔离测试。** 同时验证索引布局和普通布局。259 条交错路径跨过颜色候选表宽度，复制后重新绑定提交并清空原记录，全部节点和边仍保留原键。单行覆写不会改动同一父线的其它行。覆盖重复 ID、乱序、折叠、主题切换、宽窄索引和可写缓存副本。32,768 行构图中，孤立、每四行一个起点和长链三组均少约 262 kB，不增加分配次数。直接给每条线另建独立字符串头的候选在孤立图多出 32,768 次分配，未采用。

相同行数的可写副本，单线、8 条并行线、120 条并行线与全部孤立四组，分配从约 1.31 MB 降至 1.05 MB。120 线复制中位耗时 242 → 276 µs，遍历 50 行的连线从 67 → 69 µs，单线与 24 线滚动接近原来。32,768 行长链构图 2.14 → 2.06 ms。位置表另测两种非二次幂容量，57,263 行缩至原来约三分之二时，整表命中 0.94 → 1.16 ms、未命中 1.20 → 1.54 ms，保留原容量策略。

**本地实际仓库。** 与 `3f8e276` 交替，旧新各两次。五仓日期与拓扑顺序、前 200 条、完整窗口及可折叠窗口共 28 组，936,928 行、23,133,498 段连线、220 组高亮。逐项核对 ID、位置、颜色键、调色序号、各边几何和端点、父子联系及高亮，摘要一致，15 项 Git 元数据不变。五个完整日期顺序布局和已有位置表，GC 后存活堆增量合计 22.33 → 20.04 MB，累计分配 25.13 → 22.84 MB，构建均值 20.83 → 20.05 ms。输入提交数组不计入增量，未由此推断进程 RSS。

## 流式计算引用指纹

**隔离测试。** 用单字节读取和包含中文、空字节及换行的输入逐字节核对，另测正好 32 MiB、超出一字节、读取中断和并发任务退出。临时真实仓库覆盖分支切换、浅克隆加深、外部文件变化与命令取消。

**本地真实 Git。** 对比 `80be81c`、默认 32 KiB 缓冲及 8 KiB 缓冲。五个实际仓库共 720 次检查，三种实现、四条读取路径各四组，每组三遍。校验值完全一致，15 项 Git 元数据未变。下面是组内单次均值的中位数，最终保留 8 KiB。

| 检查 | 原分配 kB | 32 KiB 缓冲 kB | 8 KiB 缓冲 kB | 原耗时 → 最终 ms |
| --- | ---: | ---: | ---: | ---: |
| 前台观察 | 361 | 185 | 160 | 16.59 → 15.30 |
| 分支 | 361 | 186 | 161 | 10.06 → 9.22 |
| 提交信息 | 460 | 286 | 262 | 10.33 → 9.23 |
| 全文来源 | 462 | 289 | 264 | 10.58 → 9.67 |

临时裸仓库合成 40,000 个打包标签，真实 Git 输出 6,240,058 字节。旧新各三组、每组三遍，前台观察每次分配 16.95 → 0.16 MB，55.27 → 52.42 ms。提交信息来源 17.04 → 0.26 MB，48.25 → 46.86 ms。分配为客户端本次操作累计分配，不等同于峰值、常驻堆或进程 RSS。

**跨机 SSH。** 沿用前台检查的临时浅克隆流程，在新副本内增加 4,096 个测试标签。旧、新、新、旧分别验证两种实际传输。每组五次取中位，再取同版本两组的平均。每次保留两条 Git 命令和浅边界读取。`ssh-helper` 单次分配 1,412 → 439 kB，522 → 524 ms。`ssh-native` 1,427 → 373 kB，578 → 585 ms。未测到远程提速。指纹与远端独立查询一致，取消后恢复正常，原仓库元数据和临时副本 8 个文件核验通过，两端临时文件均已清理。

## 前台仓库的引用检查

**隔离与本地真实 Git。** 验证 40 和 64 位 ID、换行目录、截断及传输失败。临时仓库比较单次与分步读取，覆盖初始无提交、相同提交切换分支、分离 HEAD、嵌套符号引用、回到无提交分支及同名 HEAD 引用。另测抓取、打包引用、关联工作树、浅克隆加深、同大小修改与取消。五个真实本地仓库，两个版本各四组，每组每仓三次。组内平均、组间取中位数，普通引用检查 25.78 → 13.91 ms，分配 611 → 361 kB、487 → 247 次。120 次结果一致，15 项 Git 元数据校验未变。

**跨机 SSH。** 从本地 PostgreSQL 与上游跟踪分支一致的 master 制作深度为二的裸仓库，仅复制对象包与浅边界至远端私有临时目录。验证包哈希和对象连通性后，用两种真实 SSH 传输分别执行旧、新、新、旧四组检查。每组预热一次、计时五次，另验取消和恢复。下表为两组中位数的平均值。每次均与远端独立 Git 查询的引用、HEAD 和浅边界指纹比较。浅边界仍需一次文件读取。此处计时只包含变化检查，不包含历史加载和原生界面。

| 传输 | 每次 Git 命令 | 时间 ms | 每次分配 kB |
| --- | ---: | ---: | ---: |
| `ssh-helper` | 4 → 2 | 849 → 519 | 777 → 464 |
| `ssh-native` | 4 → 2 | 843 → 567 | 691 → 399 |

原仓库三项元数据无变化。对照前后远端 7 个文件的清单、大小与修改时间未变，小文件另比对内容。远端临时目录确认已移除，本地临时副本和对照程序一并清理。

## 并行校验本地历史来源

**隔离测试和临时 Git。** 用阻塞读取验证三项重叠执行，分别注入失败与取消，检查相同绑定、调用项目、返回值及退出时的已完成数。用临时仓库改动编码、注释与环境设置，核对提交信息来源按配置失效，全文缓存只允许普通配置，删除设置后恢复。临时首批和本轮并行检查的 Git 读取、历史窗口及相关应用用例均通过竞态检查。

**本地实际仓库。** 五仓每个版本每组轮换三遍，旧新交替各四组，共 360 次检查。取各组单次均值的中位数。仅检查分支 8.57 → 8.27 ms，提交信息来源 14.41 → 8.42 ms，全文来源 14.47 → 8.45 ms。三类校验值逐一相等，15 项 Git 元数据未变。全文来源单次分配约 471 → 465 kB，分配次数约 369 → 375。此处主要收益是等待时间。

在上一节三版本对照中，临时首批加并行检查后，DuckDB 首批 343.1 ms、整次 799.6 ms，TiDB 首批 88.6 ms、整次 181.2 ms。均为默认上限的读取层测量。

## 临时历史首批的读取

**隔离与临时真实 Git。** 上一轮 `2e5a320` 的 105 个包分组全测，2,487 项顶级用例通过、59 项跳过。此轮验证临时首批与正式结果逐行一致，首批按 ID 读取只发生一次 `git log`，可补读正文，修改临时内容也不能污染最终窗口。缓存搜索测试使用 Git 解析后的仓库路径，先确认看到了来源检查，再断言没有再次执行 `log`。覆盖取消、跨执行绑定、分页、搜索、切换范围和原选择恢复。

**本地实际仓库。** 默认上限，三版本六种顺序各一次，每个版本取六次中位数。单独应用临时首批优化，每仓整次读取的 Git 调用从 10 次减至 8 次。DuckDB 首批 359.0 → 351.8 ms，完整读取 805.8 → 798.8 ms。TiDB 首批 106.8 → 95.1 ms，完整读取 201.4 → 189.3 ms。全部窗口、图字段与提交摘要一致，15 项 Git 元数据不变。读取层计时不含原生渲染。

## 本地仓库首次读取大历史

**隔离测试。** 模拟 40 与 64 位十六进制 ID、单字节读取、512 行分块边界、空标题、多父提交、截断和超限正文。逐项核对命令审查中的读取入口、窗口判断与全文缓存，未增加稳定命令。Git 读取、历史窗口两个包及应用层相关历史、选择和范围用例通过竞态测试。命令审查、路由、合同和静态检查通过。

**临时真实 Git 仓库。** 测试 1,999、2,000、2,100 条历史，在默认上限、不限量、低上限与关闭自动全量四种设置中覆盖首批、补全、选中详情、未选中行信息与复制、刷新与正文搜索。固定索引下验证取消、绑定变化、深处锚点和显式全文请求。编码设置、临时父关系和替换引用均会阻止复用。在改动前的版本也复现了关闭自动全量、先读 200 条再加载全部时的漏搜。修复后，搜索仅存在于第 23 条正文的字符串准确命中，一般小窗口保留全文缓存。

**本地实际仓库。** 与 `bb028c4` 交替，旧新各三次取中位数。读取包括来源校验、Git、布局及搜索缓存判定，首批为读取层返回时间，未计原生绘制。各次提交 ID、父序、标题、作者、时间、浅边界、泳道、隐藏计数和范围校验一致。15 项 Git 元数据未变化。

| 仓库和提交数 | 自动上限 | 首批条数 | 首批 ms | 完整读取 ms |
| --- | ---: | ---: | ---: | ---: |
| DuckDB 57,263 | 100,000 | 57,263 → 200 | 770 → 349 | 786 → 786 |
| TiDB 11,859 | 100,000 | 11,859 → 200 | 167 → 104 | 181 → 198 |
| DuckDB 57,263 | 不限 | 57,263 | 452 → 470 | 467 → 470 |
| TiDB 11,859 | 不限 | 11,859 | 98 → 112 | 113 → 112 |

两仓各自的 GC 后存活堆增量中位数相加，默认上限 26.35 → 21.73 MiB，不限量 25.59 → 21.40 MiB。默认上限累计分配 31.73 → 26.46 MiB。较小仓库分批补全多用约 17 ms。另测上限 2,000 和 0 均只展示 200 条，保留继续读取状态。这些为读取层测量，进程 RSS 与物理占用需另作原生对照。

## 多仓库侧栏与常驻内存复测

**全量测试。** 本轮生产代码覆盖至 `20d6eed`。分组执行 105 个包，顶级测试 2,482 项通过、59 项跳过。相关竞态按改动分别验证，另运行命令审查、路由、合同和 `go vet ./...`。

**macOS 原生对照。** Apple M2 Pro，同一固定 QA 和隔离工作区，五个真实本地仓库，全部范围 288,116 条提交、4,200 个引用，自动上限设为全部。每仓历史、代码搜索和两个临时 Diff 页。QA 744、746 为 `950da44`，QA 745 为 `20d6eed`。旧、新、新、旧交替，每组六次独立启动，包括侧栏、文件及表单、快速跳转、切仓采样以及两趟分支测试。新版本两组顺序相反，末组旧版也反序。共 24 次启动。临时观测代码在原生帧完成时核对正式命令结果。常规分支往返使用自然回收，单独的 60 次切仓剖析在采样边界执行 GC。

| 项目 | 旧 | 新 |
| --- | ---: | ---: |
| 分支往返回首仓 RSS，每版四趟均值，MiB | 420.1 | 407.0 |
| 同次 macOS 物理记账，MB | 354.3 | 343.8 |
| 同次 Go 最近一次 GC 存活堆，MiB | 142.5 | 144.0 |
| 启动至回首仓累计分配，MiB | 1,599.3 | 1,528.8 |
| 启动至回首仓主进程累计 CPU，秒 | 11.85 | 11.69 |
| 普通切仓中位数 / P95，每版 92 次，ms | 34.5 / 48.9 | 32.4 / 49.7 |
| 仅当前分支首次 / 重复中位数，各 20 次，ms | 255.7 / 72.6 | 261.2 / 67.4 |
| 返回全部首次 / 重复中位数，各 20 次，ms | 415.1 / 73.7 | 431.9 / 70.4 |
| 独立 60 次切仓的累计分配，MiB | 953.5 | 924.5 |
| 侧栏阶段的累计分配，MiB | 705.0 | 560.5 |
| 侧栏展开 / 下一行中位数，ms | 36.3 / 26.7 | 31.8 / 25.2 |
| 版本文件和表单阶段的累计分配，MiB | 460.5 | 422.5 |
| 快速跳转阶段的累计分配，MiB | 313.5 | 295.0 |

分支回首仓 RSS 范围分别是 415.3–426.1 和 396.3–416.8 MiB。混合首次和重复各 40 次后，仅当前分支中位数 141.9 → 181.4 ms、返回全部 148.7 → 177.6 ms。两组耗时分层，混合中位数位于最慢的重复与最快的首次之间。分支操作的均值分别为 226.6 → 227.0 ms、246.9 → 249.3 ms。首次切换未见提速，内存样本区间也有重叠。关闭全部仓库约十秒后没有存活的原会话或页面弱引用。

侧栏每仓展开、连续八次下移、筛选、清空、折起，核对可见行或目标行、数量、索引和请求行键。各专项区间包含仓库切换。四组共 240 步侧栏、240 步版本文件和表单、100 次跳转输入，对照摘要一致。

**另行诊断与恢复。** QA 747 在五仓打开、20 页建立和普通切仓后检查记录类型。54 个引用的仓库有 57,263 条完整记录，117 个引用的仓库有 11,859 条，正文合计 5,279,293 字节，尚不含独立身份字段。两次分支往返后两个仓库均为摘要，标题合计 3,156,371 字节。各批核对 15 项 Git 元数据及原 QA 78 个文件。移除临时观测代码，由正式 QA 脚本构建并校验 QA 748 签名。用临时 132 标签仓库验证刷新替换后的历史与正文及重启。原文件校验一致后无参数打开 QA，用工作区锁、辅助功能和会话记录确认两个原仓库、两个历史页及原选中项。

## 主题配色读取

**隔离验证。** 对六位和八位颜色含前缀的每个位置逐一替换 256 种字节，以独立十六进制解码校验。覆盖预览启停、无效版本或基础主题、部分角色、原地改色和独立安全调色板。十种基础主题共 140 个场景，与旧读取对照 16,520 次颜色及 2,800 次控件装饰判断，结果一致。关联竞态、命令边界、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkThemeReads`，交替各三次，`-benchmem -cpu=4 -benchtime=205ms` 中位数。单次内置和自定义主题取色均从 64 字节、1 次分配降为零，内置 26.4 → 5.3 ns，自定义 72.3 → 38.8 ns。完整图标和装饰遍历 7,808 字节、122 次分配降为零。MyGo 320 × 640 折起侧栏每帧，内置及完整自定义主题约 27.3 → 19.0 KB，部分角色主题 29.4 → 19.0 KB，预览本来已不复制主题，约 19.0 KB 持平。

## 活动侧栏跨帧复用

**隔离验证。** 将复用帧与同一时刻强制重建的帧逐值对照，包括光标回退、重复键、读位、包含与隐藏标记、收藏、排序、折叠、原地更新引用、另一工作树、语言及切页。核对跨帧仅共享不可变行，原帧元数据不泄漏，隐藏时释放。相关竞态、命令边界、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSidebarChanges`，MyGo 340 × 690，`-benchmem -cpu=4 -benchtime=205ms`，交替各三次中位数。4,000 个分支移动光标 3.55 MB → 49.5 KB、1.26 → 0.35 ms。改变读位版本和定位行 9.53 MB → 704 KB、3.86 → 1.40 ms。2,400 条引用平铺连续绘制 1.85 MB → 49.5 KB、0.77 → 0.31 ms。交替更换分支或筛选时重建，耗时变化在 3% 内。

**真实 Git 与隔离绘制。** 延续五仓 4,200 个引用的隔离帧对照，旧、新、新、旧，每组每种模式 65 轮，每轮各仓一帧。展开 4,330 行，合计均值 3.74 MB → 313 KB、2.90 → 1.91 ms。筛选 2,098 行，1.98 MB → 285 KB、2.17 → 1.75 ms。折起 39 行，186 → 154 KB。四种模式的投影、行键关系和滚动摘要一致，15 项 Git 元数据不变。仅报告本次重绘工作，不据此推算进程常驻内存。

## 导航快照按行读取

**隔离验证。** 修改原始输入、返回的单行标记、排序、模式、错误列表和样式，验证快照及完整查询隔离。MyGo 2,048 行滚动、点击、缩至一行和行键更替连续三次通过。审查反例覆盖返回原数组、写行或样式、可写字段和缺少画面前缀的列表键。相关竞态、命令边界、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSidebarFrame`，沿用上节尺寸，`render=true`，`-benchmem -cpu=4 -benchtime=300ms`，交替各三次中位数。对照已预留容量的实现，平铺每帧 3.25 → 1.82 MB、0.99 → 0.79 ms，长名称 3.54 → 2.11 MB，目录树 6.15 → 3.55 MB、1.58 → 1.29 ms。默认折起 33.2 → 30.4 KB。

**真实 Git 与隔离绘制。** 合并上节容量和名称改动对照，五仓 4,200 个引用。每组每种模式连续 65 轮，每轮五仓各一帧，旧、新、新、旧。展开 4,330 行，单轮均值 9.22 → 3.74 MB、3.69 → 3.00 ms。筛选 2,098 行，4.54 → 1.98 MB、2.73 → 2.36 ms。默认折起 39 行，256 → 186 KB。核对每行原生键与画面关系，去除实例身份后，四种模式的投影与滚动摘要一致，15 项 Git 元数据不变。此处未测原生 RSS。

## 导航列表容量与名称切分

**隔离验证。** 包括 ASCII、混合宽度、中日韩字符、组合字符、补充平面、无效 UTF-8、同后缀及筛选锚点。相关界面、命令、快照、版本文件竞态测试、边界、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSidebarFrame`，MyGo 测试器 340 × 690，`render=true`，`-benchmem -cpu=4 -benchtime=255ms`，交替各三次中位数。每帧含投影、虚拟列表和可见行绘制，默认折起 39.3 → 33.2 KB，2,400 条引用平铺 5.01 → 3.27 MB、1.26 → 1.00 ms，长名称 5.92 → 3.54 MB、2.22 → 1.38 ms，4,000 个分支的树形列表 9.70 → 6.15 MB、2.10 → 1.58 ms。另测 2,400 个同后缀名称，`BenchmarkFocusSuffix` 的分配从 2.97 MB 降到 148 KB。均为隔离绘制，不含原生合成。

**真实 Git 与隔离投影。** 五仓 40,369 个候选路径与 4,200 个引用，另加 9,500 个随机字节及 UTF-8 样本，54,069 次切分对照一致。35 组投影逐值比较 7,533 个侧栏项、1,234 个文件项和 988 个分类导航结果，其中 643 个引用菜单。核对匹配高亮、目标、完整文字、样式和 15 项 Git 元数据。

## 侧栏分支与标签行构造

**隔离验证。** 覆盖多远端、重复引用、嵌套目录、展开后恢复、包含与隐藏标记、筛选独立折叠和按时间排序。另对照 680 组合成配置、113,347 行，包括混合文字、重名、空路径段与目录冲突。关联竞态、命令边界、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSidebarRebuild`，引用顺序已缓存，每次重建可见行。交替各三次，`-benchmem -cpu=4 -benchtime=350ms` 中位数。

| 输入 | 时间，µs | 分配，KB | 分配次数 |
| --- | ---: | ---: | ---: |
| 2,400 条引用，默认折起 | 86 → 62 | 14.9 → 14.2 | 67 → 61 |
| 2,400 条引用，平铺 | 603 → 200 | 2,076 → 399 | 4,149 → 70 |
| 8,000 个标签 | 1,438 → 461 | 6,452 → 784 | 102 → 58 |
| 4,000 个分支，目录优先 | 2,198 → 1,005 | 5,553 → 1,591 | 35,553 → 4,830 |
| 4,000 个分支，折起目录 | 1,848 → 435 | 4,005 → 632 | 34,228 → 370 |
| 4,000 个分支，深层目录 | 3,495 → 1,254 | 7,841 → 1,621 | 42,662 → 2,404 |

**真实 Git 与隔离状态观测。** 五仓 4,200 个引用，四种显示范围、四种排序、五种筛选及展开层次共 800 组，103,120 行。逐行和折叠结果一致，原引用及 15 项 Git 元数据未变。另作五仓 20 页对照，默认、展开、筛选及目录优先按时间四种模式的行、焦点和目录摘要一致。展开 17,320 行，数组总容量 23,200 → 17,408，筛选 8,392 行，容量 9,756 → 8,484。旧、新、新、旧各 80 轮，每轮重建五仓当前页，展开 4.17 → 2.01 MB，筛选 1.98 → 1.26 MB。数组容量、临时分配和进程 RSS 是不同指标。

## 按页面引用范围校验侧栏行

**隔离验证。** 在原有的“选定引用”侧栏内，只切换动态范围标志，保持包含和隐藏映射不变。旧实现复用了 2,400 行和原令牌。修复后按有效范围返回行，固定文件页、动态历史页及普通未过滤列表分别检查。空选区是隔离构造的边界输入，常规移除最后一项会恢复全部。关联竞态测试、命令边界、路由、合同和 `go vet ./...` 通过。

**真实 Git 集成。** 在临时仓库经 `sidebar.configure`、`tree.expand` 和 `history.scope` 只保留一个分支，确认拒绝先前的展开请求。移除最后一项恢复全部分支，仓库指纹不变。

## 多页侧栏引用核对

**隔离验证。** 覆盖原地修改末条引用、跟踪分支及工作树、后台筛选、远端覆盖、旧令牌拒绝、空页仓库和恢复隔离。关联测试与竞态、命令边界、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSidebarObservation`，`-benchmem -cpu=4 -benchtime=300ms`。行已生成，交替各三次，完整状态校验中位数如下，临时分配基本持平。

| 引用数 | 1 页，ms | 8 页，ms | 20 页，ms |
| --- | ---: | ---: | ---: |
| 2,400 | 0.41 → 0.34 | 1.00 → 0.56 | 1.91 → 0.89 |
| 12,000 | 0.87 → 0.44 | 3.03 → 0.62 | 6.29 → 1.00 |

**真实 Git 与隔离状态观测。** 五仓 20 页，4,200 个引用、220,674 条分支头提交。切换前后台页、修改页级筛选排序和范围，另在内存修改末条引用、工作树分支和裸仓标记。交替先跑新旧实现，冷态独立清空投影，三种模式共 207 次完整值、JSON 及指纹一致，15 项 Git 元数据不变。末态旧、新、新、旧，每组每种模式 40 次，校验 1.65 → 1.30 ms，表单 1.64 → 1.30 ms，公开查询 2.03 → 1.73 ms。未测原生帧耗时。

## 活动文件的阅读状态查询

**隔离验证。** 覆盖源码、双栏与单栏 Diff、加载中、预览、临时文件、重复页面 ID 和过期文档，核对折叠、多选、查找范围、无效正则、跳行草稿及返回值隔离。关联竞态、命令边界、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkObservedFileReaders`，`-benchmem -cpu=4 -benchtime=260ms`，交替各三次中位数。单选双栏 161 → 127 KB，源码 127 → 106 KB。每侧 512 个选区时，双栏 383 → 250 KB，927 → 820 次分配，760 → 564 µs，源码 274 → 205 KB，516 → 473 µs。耗时有波动，以上为单次命令状态校验的临时分配和耗时。

**真实 Git 与隔离状态观测。** 五个本地仓库、20 页、4,200 个引用、220,674 条提交。每仓读取三份已提交正文和完整补丁，共 446,693 和 463,644 字节。三种模式共 372 次完整值、JSON 和指纹对照一致。1,800 次挂载对照覆盖错误文本侧、过期来源、页面、版本和仓库，结果及错误一致，15 项 Git 元数据不变。最后工作区重复查询时，命令校验约 491 → 468 KB。未据此推算进程 RSS。

## 多页界面状态的临时分配

**隔离验证。** 逐字段修改历史查询，区分空切片与未设置、原地修改尾项及同长度选择替换。核对旧命令拒绝、后台页变化、零仓库、重复或过期远端分组、219 组的显示上限和返回值隔离。关联测试与竞态、命令边界、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkUIObservationWorkspace`，五仓各四页，每仓 12 个远端分组，`-benchmem -cpu=4 -benchtime=220ms`，交替各三次中位数。命令校验 607 → 396 KB，5,084 → 3,696 次分配，1.36 → 1.24 ms。表单 610 → 398 KB，公开查询 1.25 → 1.03 MB。另用 `BenchmarkUIStateTokenPages` 测单仓 8 页，198 → 173 KB，用时 498 → 512 µs。

**真实 Git 与隔离状态观测。** 五个本地仓库的分支头共 220,674 条提交、4,200 个引用，构造 20 页工作区。同进程对照原状态组装与新实现，依次打开、逐仓切换、修改查询和筛选末项、修改排序覆盖、打开与关闭命令输出以及更换语言。三种模式合计 57 次完整值、JSON 字节和指纹均一致，15 项 Git 元数据一致。旧、新、新、旧每组每种模式 40 次，命令校验 428 → 355 KB，表单 431 → 357 KB，公开查询 1,066 → 992 KB。各模式平均耗时变化均在 3% 内，不能据此认定原生交互提速。

## 分支图按需保留折叠数量

**隔离验证。** 覆盖空图、无效折叠、嵌套与共享历史、稀疏和密集分界、最大整数、可写行副本、完整展开与重建。独立布局算法逐行核对可见提交和连线。图、历史读取、列表与应用关联竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkFoldCounts`，36,001 行、12,000 个可折叠合并，`-benchmem -cpu=4 -benchtime=195ms`，交替各三次中位数。未折叠时构建分配 3.70 → 3.42 MB。只折叠一条时 7.83 → 7.55 MB，用时 5.78 → 6.05 ms。全部折叠时 11.31 → 8.25 MB，约 24,300 → 310 次分配，8.42 → 6.92 ms。另用 `BenchmarkIndexedCommitFocusWindow` 对 96 条线、40 行的已挂载投影复测，每组 700 ms，各四次中位数 174.8 → 176.0 µs，约 336 KB、242 次分配不变。

**真实 Git 与隔离构图。** 五仓库日期序和拓扑序，旧、新、新、旧重建 28 个窗口，936,928 行、23,133,498 条线段、220 组祖先标记和 6,360,596 次相关子行检查摘要相同，15 项 Git 元数据一致。五张完整日期序图的平均累计分配 27.45 → 25.13 MB，存活堆增量 24.65 → 22.33 MB。另对有可折叠合并的仓库，各取前 12 个合格项，日期序折叠布局存活堆合计 15.45 → 14.03 MB。父列表分组试验虽然减少分配次数，完整摘要存活堆几乎不变，间隔四条保留一条时从 14.15 升至 18.10 MB，未采用。

## 历史摘要的重复标题

**隔离验证。** 覆盖有无索引、空标题、同长度不同内容、大小写、非 ASCII、无效 UTF-8、127 与 128 字节边界及跨越 64 KiB 扫描缓冲的标题。逐字节送入，清空原始输入后仍逐条相同。摘要、历史读取和关联应用竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSummarySubjectStream`，每组 40,000 条，`-benchmem -cpu=4 -benchtime=215ms`，交替各三次中位数。相邻三条同标题 1.03 → 0.39 MB，交错重复 1.27 → 0.47 MB。均从约 40,000 降到约 13,300 次分配。互异短标题 3.56 → 3.68 ms，互异长标题 4.14 → 4.24 ms，分配不变。

**真实 Git 输出与隔离解码。** 五仓库直接用 `git log --all --date-order` 固定提交 ID 和摘要字节，共 288,118 条，范围与原生应用选用的引用有两条差异。旧、新、新、旧核对所有提交、作者、时间、标题、父项顺序及 15 项 Git 元数据。预先保留原始输入和 ID 索引，按库测量后相加。两次均值解码累计分配 57.90 → 54.01 MB，619,605 → 564,404 次。完整结果存活堆增量 57.38 → 53.49 MB，每四条保留一条 14.39 → 14.15 MB，每百条一条约 0.62 MB 不变。每仓保留前 200 条合计 0.20 → 0.19 MB。每轮再重复解码共四遍取均值，单遍约 66 → 65 ms。试验中 2 KiB 合并标题块会把四分之一保留样本推到 29.07 MB，未采用。这些是读取器成本，未换算为进程 RSS。

## 五仓二十页的历史与表单复测

**自动测试。** 代码截至 `950da44`，隔离工作区全量分片覆盖 105 个包，2,462 个顶层测试通过，59 个跳过。各变更另跑关联竞态、命令边界、路由、合同和静态检查。

**macOS 原生对照。** Apple M2 Pro，固定 QA 739、741 临时编译覆盖到 `a7a2872`，740 为 `950da44`。旧、新、新、旧每批分别从独立状态启动版本文件与表单、快速跳转、切仓采样各一次及分支往返两次，交替正反顺序，共 20 个进程。五个本地仓库各建历史、代码搜索、两个差异标签，共 20 页、288,116 条历史记录和 4,200 个引用。由命令驱动原生窗口，计到命令完成且帧具备目标数据。普通操作用自动 GC，切仓性能剖析另在区间外采集堆快照。

| 操作与观察口径 | 旧版 | 新版 |
| --- | ---: | ---: |
| 分支往返后回首仓 RSS，四次均值与范围，MiB | 421.3（403.8–438.2） | 427.9（417.7–434.2） |
| 同时刻 `footprint` 均值，MB | 358.3 | 358.8 |
| 最近一次 GC 存活堆均值，MiB | 148.5 | 144.0 |
| 从启动到回首仓的 Go 累计分配均值，MiB | 1,727.8 | 1,602.3 |
| 主进程累计 CPU 均值，秒 | 12.28 | 11.72 |
| 普通切仓中位数 / P95，各 92 次，ms | 40.9 / 56.0 | 35.3 / 54.0 |
| 仅当前分支中位数 / P95，各 40 次，ms | 149.9 / 911.1 | 148.1 / 917.2 |
| 回全部范围中位数 / P95，各 40 次，ms | 156.4 / 571.3 | 150.8 / 571.2 |
| 版本文件和表单一趟的累计分配，MiB | 559 | 457.5 |
| 版本文件加载中位数，各 10 次，ms | 65.5 | 60.4 |
| 切到折叠表单中位数，各 10 次，ms | 32.0 | 25.6 |
| 快速跳转一趟的累计分配，MiB | 340 | 310 |
| 首次跳转输入中位数，各 10 次，ms | 48.6 | 49.0 |
| 单独剖析每趟 60 次切仓的累计分配，MiB | 995 | 949.5 |

版本文件一趟共 40,369 个可选路径，核对加载、五种查询状态、当前选择、分数和高亮。命令面板编辑范围及折叠草稿，额外读取目标候选作有序摘要，不执行草稿。面板 240 步及快速跳转 100 次输入的各自对照摘要相同。面板与跳转的区间增量都含切仓，每版两趟平均。样本支持分配下降，分支往返的 RSS 未见下降。

**独立内存诊断。** QA 742 保持这 20 页，往返分支后 288,116 条均为摘要，标题共 20,782,223 字节，父列表 306,980 个元素。单次回首仓及空闲约 11 秒后 RSS 为 418.1、415.8 MiB，物理记账为 348、298 MB。期间没有强制回收，Go 运行时 `Sys - HeapReleased` 为 234、238 MiB。只在这次诊断中先 GC 再归还空闲页，约两秒后运行时占用 200 MiB、最近存活堆 143 MiB、物理记账 268 MB、RSS 416.5 MiB。几种口径不能相加。关闭所有仓库约十秒后没有存活的原会话或页面弱引用。

**恢复。** 每批核对 15 项 Git 元数据与 78 个原 QA 文件。移除临时测量代码，以常规脚本构建 QA 743 并核验签名。在临时 132 标签仓库通过辅助功能刷新并验证替换后的历史、正文及重启。核对原工作区文件一致后无参数恢复两个原仓库、两个历史页和原选择，再以工作区锁和辅助功能确认。

## 文件阅读值的独立副本

**隔离验证。** 对旧实现分别修改 `ReaderView` 与 `PlanReader` 的返回值，能改到输入的查找范围和折叠。修复后验证源码、两侧差异、成功跳转与无效草稿、有效及越界改动块、安装、克隆和空值规范化。改动返回值不再影响原值和已安装模型。文档、阅读模型、控件、关联应用及竞态、复制边界审查、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkDetachedFileReading`，`-benchmem -cpu=4 -benchtime=175ms`，交替各三次中位数。单选读取 429 → 97 ns，32 → 16 B。源码和左右侧各 8 个选区及范围的读取 740 → 279 ns，1,120 → 560 B，26 → 13 次分配。各 4,096 个选区时，读取 42.6 → 21.2 µs，规划改动块跳转 45.9 → 14.6 µs，后者分配 394 → 131 KB。

**真实 Git 与隔离阅读计划。** 五仓库 70 个修改文件，分别加载完整和紧凑补丁共 140 份文档。旧、新、新、旧对照 6,720 次安装、6,720 次只读查询和 13,440 个阅读或改动块计划，含 1,690 个错误结果。输出和错误摘要以及 15 项 Git 元数据相同。仅计安装、取值和计划的两次均值，分配 310.81 → 305.46 MB，约 124 万 → 100 万次，1.17 → 1.16 秒。未计文件解码、结果序列化和原生渲染。

## 折叠目标菜单的成员校验

**隔离验证。** 以完整图、隐藏子分支、复制、空图、无索引、替换记录和过期候选对照完整排序。覆盖两个集合重叠、禁用项和输入精确匹配。图、表单、导航、关联竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkFoldParameterSuggestions`，50,000 行，`-benchmem -cpu=4 -benchtime=180ms`，交替各三次中位数。空输入下无候选从 267 µs 降到约 0.28 µs，有 500、5,000、25,000 条候选分别从 564、897、1,156 µs 降到 38、221、917 µs。全体都是候选的压力组维持约 1 ms。各组没有增加分配。

**真实 Git 与隔离表单。** 五仓库共 220,674 条提交、17,580 个双父合并、9,086 个可折叠项。完整图和实际隐藏共 42 行的布局，旧、新、新、旧对照 80 组查询、6,478 条有序提示以及 15 项仓库元数据，摘要一致。各组重复四遍，两次平均完整图 132.46 → 42.60 ms，折叠布局 178.05 → 151.65 ms，均分配约 0.58 MB。初版精确输入可能因集合顺序而多分配评分表。预先校验精确成员后消除了差异。

## 命令表单的候选排序和去重

**隔离验证。** 以完整排序、去重并计算高亮的旧算法逐项比较，覆盖 0、1、12、199、200、201、202、500、5,000 条输入及其重复、倒序、乱序、超长查询、非 ASCII 和无效 UTF-8。验证精确命中在最后一条、引用多来源与关闭页面、空字符串过滤、同分顺序和返回值隔离。表单、命令目录、折叠、导航、剪贴板与相关竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkCommandParameterSuggestions`，`-benchmem -cpu=4 -benchtime=185ms`，交替各三次中位数。12 条空输入 432 → 340 ns，精确输入 425 → 345 ns，均从 688 降到 192 B。50,000 条高命中输入 14.06 → 5.62 ms，17.01 MB → 8.48 KB，50,079 → 4 次分配。初版对小列表也预建匹配缓冲，空输入与精确输入均变慢，未采用。

**真实 Git 与隔离候选投影。** 五仓库 220,674 条提交、4,200 个引用、40,370 条路径，17,580 个双父合并中 9,086 个可折叠。旧、新、新、旧对照 170 组查询、18,649 条候选，完整有序输出摘要相同。各查询重复四遍，两次均值按五仓合计。引用类 29.96 → 19.18 ms，分配 33.46 → 2.06 MB。文件路径 277.31 → 158.57 ms，318.70 → 2.09 MB。折叠 143.75 → 102.83 ms，39.53 → 0.48 MB。15 项 Git 元数据一致。数据加载、原生控件和进程 RSS 未计入。

## 旧分支位置表与新历史遍历

**隔离验证。** 检查借用位置表时释放图行引用，拒绝折叠、重复、换序、裁剪和替换切片。注入错位、越界、缺失、非摘要和非原始来源的候选，核对交给 Git 的缺项与父列表隔离。确认备用查找仍取最后一条可用记录。命令审查另拒绝位置字段使用指针、接口或附加回调。Git、图、历史读取、应用关联测试和竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkSummaryPositionReuse`，`-benchmem -cpu=4 -benchtime=245ms`，各三次中位数。隔离 40,000 行逆序复用，用预建测试位置表排除构建成本。200 行窗口 676 → 6.6 µs，40,000 行 1.69 → 1.11 ms，后者分配 5.59 → 3.84 MB。此项只比较读取器内的查找与装配。

**真实 Git。** 五仓库共 220,674 条，旧、新、新、旧。预先建好旧图和新查询索引，再测窗口读取，保留 Git 配置、替换对象检查和缺失提交读取。首屏与中段各 1,000 行，另核对拓扑顺序、头部新增一条、离散缺四分之一、相同只读及可写窗口各 220,674 行，提交字段与父列表摘要一致，15 项 Git 元数据未变。两次平均累计分配按五库合计，切换拓扑顺序 28.28 → 19.35 MB，头部多一条 39.08 → 26.47 MB，离散缺项 39.35 → 32.80 MB，可写 38.50 → 25.95 MB。完全相同的只读发布维持约 4.5 MB。头部多一条的读取 120.0 → 113.1 ms，首屏 76.9 → 72.6 ms。未计建图、索引遍历和原生绘制。

## 历史摘要的连续区间与离散缺项

**隔离验证。** 非零起点、两端已有缓存及中间有缺口的窗口逐字节读写。模拟 SSH 前两批在解析完整批次后超时，检查 1,000 → 500 → 250 的重试序列、旧结果覆盖、父项顺序及可写副本隔离。另覆盖错序、少行、多行、截断、取消与替换对象。Git 读取与历史窗口测试、关联竞态、命令审查、路由、合同及 `go vet ./...` 通过。此前截至分支图颜色优化的全量分片测试覆盖 105 个包，2,453 个顶层测试通过，59 个跳过。

Apple M2 Pro，`BenchmarkSummaryWindows` 使用 40,000 行隔离输入，`-benchmem -cpu=4 -benchtime=225ms`，交替各三次中位数。冷读分配 5.68 → 5.36 MB，首屏 200 条后补全 6.87 → 5.36 MB，间隔缺四分之一 6.91 → 6.63 MB。全部复用可写记录仍为 6.23 MB。

**真实 Git。** 五个本地仓库按当前分支头共读取 220,674 条。旧、新、新、旧对照冷读、200 条首屏后补全、离散缺项、可写复用、头部多一条及完全相同的只读发布。六种结果的顺序、来源、父列表和内容摘要相同，15 项仓库元数据一致。两次平均冷读累计分配 47.80 → 46.02 MB，首屏后补全 58.56 → 49.51 MB，离散缺项 40.84 → 39.35 MB。首屏后补全均约 1.69 秒。这里统计 Go 累计分配，未测进程 RSS 或真实跨机重试。

## 分支图连线的颜色编号

**隔离验证。** 独立用原 FNV-1a 算法核对两套主题下的节点与连线，覆盖未知父项、折叠、共享索引、替换行表和可写副本修改颜色键。保留分支窗口的严格相等测试。图、历史读取和投影、关联应用竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`-benchmem -cpu=4` 交替各三次中位数。`BenchmarkIndexedCommitFocusWindow` 16,384 行、已挂载高亮、每次投影 40 行，每组 215 ms。1、24、96 条线分别为 29.4 → 28.6、103.4 → 59.3、336.6 → 166.9 µs。无索引的 `BenchmarkCommitFocusWindow` 在 96 条线下为 337.1 → 278.9 µs。各组分配保持不变。另用 `BenchmarkColorConstruction` 每组 230 ms，32,768 行的孤立节点、多分支头及单链构建时间增加约 0.4% 至 1.6%。

**真实 Git 与隔离投影。** 五仓库共 220,674 条提交，旧、新、新、旧分别建图。每仓等距取 24 个窗口，每窗 40 行，两套主题共 9,600 行、130,272 条线段，完整行摘要一致。重复投影四遍合计 38,400 行，两次均值 83.85 → 62.70 ms，约少 25%。相应建图 16.48 → 17.73 ms，分配保持 21.10 MB，投影保持 57.25 MB。15 项 Git 元数据一致。计时不含原生绘制。

## 分支图的行位置和跨行连线

**隔离验证。** 比较紧凑与原生整数的检查点、位置、连线、父子关系和高亮。31、32、33、65、127、128、141 条并行线分别用独立完整布局逐项核对，覆盖共槽、移位、孤立节点和超出单字节的插入。图、历史读取、列表、投影及关联应用竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`-benchmem -cpu=4`，交替各三次中位数，图每组 220 ms，历史视图每组 230 ms。`BenchmarkWideHistoryLayout` 构建 16,384 行累计分配 1.70 → 1.51 MB，时间约 1.02 ms。`BenchmarkScrollGraph` 连读 50 行，单线 0.99 → 1.02 µs，24 条线 16.57 → 14.48 µs，120 条线 90.46 → 66.51 µs，全程无堆分配。96 条线的完整 40 行投影仍约 338 µs，图遍历收益不能直接当作完整界面提速。

**真实 Git 与隔离构图。** 五仓库按日期和拓扑顺序，旧、新、新、旧重建 28 个窗口，936,928 行、23,133,498 条展开线段、220 组祖先标记和 6,360,596 次相关子行检查的摘要相同。五个完整日期序窗口含位置索引，构建分配合计 30.87 → 27.45 MB，GC 后存活堆增量 25.77 → 24.65 MB，含辅助表。另固定每仓输入，三次中位数按仓相加，遍历所有日期序线段 131.42 → 97.04 ms。15 项仓库元数据校验一致。仅合并连续直线的试验在规则输入上较快，在真实合并历史上变慢，未采用。

## 版本文件的候选标识

**隔离验证。** 名称覆盖每个非零字节、长路径、非 ASCII、引号、反斜杠、HTML 转义字符和无效 UTF-8。逐项与完整数组的 `json.Marshal` 比较，并按原输入顺序另算路径摘要。覆盖目录、子模块、重复路径和超限整表拒绝。两处纯函数审查、版本文件及相关应用竞态、命令路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkBuildVersionCandidates`，`-benchmem -cpu=4 -benchtime=260ms`，交替各三次中位数。5 万个普通文件 25.66 → 8.78 ms，32.81 → 12.01 MB，350,023 → 50,019 次分配。8,000 个含中文和转义字符的文件 4.62 → 2.94 ms，6.02 → 3.59 MB。三条记录 1.52 → 0.91 µs。

**真实 Git 与隔离选择器。** 五仓库 40,369 个候选，旧、新、新、旧比较。建表合计 24.07–24.55 → 9.27–9.59 ms，累计分配约 27.04 → 10.01 MB，分仓 GC 后存活堆增量合计 12.06 → 9.99 MB。所有标识、原始路径、固定版本、摘要、90 个查询和 15 项仓库元数据校验一致。另对照筛选、末行选择、按路径恢复与空结果清除。

## Git 文件树的逐条解析

**隔离验证。** 对照旧解析器核对 10,000 组正常及异常输入，覆盖 SHA-1 与 SHA-256 宽度、不同空白、分隔符、非 UTF-8 名称、子模块、符号链接、目录和短行。改写输入缓冲后输出不受影响。真实临时仓库核对完整树与逐级展开，覆盖取消和非法目录。Git 读取及相关界面竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkVersionTree`，`-benchmem -cpu=4 -benchtime=280ms`，交替各三次中位数。5 万项解析 10.57 → 7.85 ms，34.28 → 8.81 MB，150,027 → 101,537 次分配。128 项无前缀 22.31 → 20.88 µs，55.71 → 23.86 KB。单项约多 10 ns，少 120 B。

**真实 Git。** 五仓库当前版本，旧、新、新、旧比较全树记录及其后的 90 个路径查询。40,370 条记录和全部结果摘要相同。含子进程收集和解析的 Go 累计分配 38.66–38.67 → 19.55–19.56 MB，分仓测量的 GC 后存活堆增量合计 9.10–9.11 → 7.79 MB。另取 85 个目录直接读取，共 2,389 个子项，含前缀的路径、对象名、模式、大小和状态一致。15 项 Git 元数据校验一致。初次 Git 读取明显更慢，未据此推算端到端时间。

## 版本文件的路径排名

**隔离验证。** 与原实现逐项比较 1,458 组排序，检查长路径、重复 ID、中文与异常编码、末端入选、相同得分、高亮合并与可写切片隔离。将原评分和比较两处审查合并至 `Rank`。版本文件、模糊匹配及关联应用竞态、命令审查、路由、合同和 `go vet ./...` 通过。上一轮文件阅读优化完成后，105 个包全量回归，2,445 项顶层测试通过，59 项按条件跳过。

Apple M2 Pro，`-benchmem -cpu=4 -benchtime=275ms`，交替各三次中位数。`BenchmarkPicker50000Paths` 空查询 0.66 → 0.23 ms，`源f` 5.10 → 3.65 ms，无匹配 4.00 → 2.34 ms。选择已有行约 0.83 µs。`BenchmarkPickerLongPaths` 使用 8,000 条长路径，三词命中 25.15 → 11.16 ms，37.12 MB → 26.2 KB。无匹配 6.70 → 2.88 ms，12.29 MB → 64 B。

**真实 Git 与隔离选择器。** 读取五仓库当前版本共 40,370 条树记录，过滤后 40,369 个文件。旧、新、新、旧核对 90 次查询，194,647 次命中与 2,845 条可见记录的身份、得分和高亮摘要相同。排名合计 94.73–95.19 → 68.94–69.10 ms，累计分配 871,392 → 477,664 B。另对照筛选、选择每次末个可见路径、按路径重装恢复及空结果清除选择。15 项 Git 元数据校验一致。计时不含 Git 与建表。

## 文件阅读位置和查找摘要

**隔离验证。** 9,000 个源码及差异阅读状态与原编辑器结果逐字段相同。覆盖默认光标、多选、反向选区、越界、空文本、中文、无效字节、折叠、查找范围、选项、正则错误和跳行。检查冷读取和缓存命中、滚动不重算、修改返回值不影响输入。逐项复核五处读取函数。文件组件、标准阅读器及应用相关竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`-benchmem -cpu=4`，交替各三次中位数。`BenchmarkReaderObservation` 每组 200 ms，合法单光标约 14.97 µs → 124 ns，已有查找 14.99 µs → 118 ns，两者每次由约 15.8 KB 降到 16 B。多选仍约 15.2 µs。`BenchmarkOpenPageFindState` 每组 250 ms，8 个一万行的页面完整 `UIState` 在关闭查找时 988 → 814 µs，全部开启并已完成首次查找时 991 → 821 µs。每次累计分配约 988 → 846 KB。

**真实 Git 与隔离阅读。** 五仓库各 14 个修改文件，每个文件分别建立完整和紧凑差异文档，旧、新、新、旧核对 13,860 次阅读和 2,100 次差异块定位、15 项 Git 元数据。结果摘要一致。其中 9,240 次普通位置观察合计 211–218 → 11 ms，累计分配 146.95–146.96 → 0.15 MB。计时不含 Git、文档建立、结果编码和原生窗口。

## 快速跳转的提交预筛选

**隔离验证。** 4,096 组随机标题、作者、仓库前缀和长短对象名逐项对照格式化后的完整字段评分。另核对长字符串、大小写、无效编码与字符位置。相关应用、模糊匹配和版本文件竞态、三处纯函数审查、命令路由、合同及 `go vet ./...` 通过。Apple M2 Pro，`BenchmarkNavigatorOpen/first-query`，7.8 万条，`-benchmem -cpu=4 -benchtime=350ms`，交替各三次中位数 31.49 → 14.94 ms，两版约 9.67 MB。

**真实 Git 与隔离投影。** 五仓库依次构建相同的 226,009 个候选，旧、新、新、旧比较 85 次查询与 15 项仓库元数据。候选、总命中、可见结果、分数、高亮和选择摘要相同。排名合计 924–926 → 494 ms，累计分配约 2.50 → 2.23 MB。每词合计五仓库再取两次平均，`fix` 83.8 → 49.5 ms，`a` 55.6 → 55.3 ms，12 位对象名 97.3 → 46.4 ms，完整对象名 92.3 → 46.2 ms，`修复` 93.1 → 30.6 ms。

### 五仓库的原生对照

Apple M2 Pro，固定 QA 732、734 临时编译覆盖到 `cd80743`，QA 733 使用 `f95ceb4`。按旧、新、新、旧独立启动。五个真实本地仓库各建历史、代码搜索和两个差异标签，共 20 页、288,116 条历史记录。通过正式命令操作窗口，计到命令完成且原生帧具备目标数据，不含探针安排下一步的延迟。快速跳转和分支组使用自动 GC，采样时不强制回收。每批退出核对 78 个原 QA 文件及 15 项 Git 元数据。先前 QA 731 的临时流程完成跳转后从末仓开始重复关闭标签，批次作废。改为先切回首仓再收尾。

**快速跳转。** 保留这 20 页，每仓打开面板、查 `fix`、`a`、一个无匹配词、完整对象名，再清空查询改选提交分类并关闭。每版两趟，每趟 25 次输入的总命中、可见数量、选中行及标题、目标、命令、路径、分数和高亮摘要逐项相同。内存取每趟五次首次输入后约 160 ms 采样值中的最大值。Go 累计分配和主进程 CPU 是从前一组切换结束到最后一个面板关闭的增量，包括期间的仓库切换。

| 观察量 | 旧版 | 新版 |
| --- | ---: | ---: |
| 两趟的最高采样 RSS | 628.6、658.1 MiB | 372.1、385.7 MiB |
| 两趟的最高采样 `footprint` | 497、505 MB | 341、330 MB |
| 每趟平均 Go 累计分配 | 2,513.5 MiB | 335 MiB |
| 每趟平均进程 CPU | 5.71 秒 | 2.44 秒 |
| 每趟平均 GC 次数 | 32 | 7 |
| 面板打开中位数 | 30.1 ms | 28.9 ms |
| 第一次输入中位数 | 112.8 ms | 48.1 ms |
| 单字母输入中位数 | 85.3 ms | 55.6 ms |
| 无匹配输入中位数 | 130.3 ms | 26.6 ms |
| 完整对象名输入中位数 | 94.1 ms | 29.7 ms |
| 提交分类中位数 | 42.3 ms | 22.8 ms |
| 关闭面板中位数 | 18.0 ms | 19.9 ms |

**分支切换。** 不打开跳转，依次在五个仓库反复切换当前分支和全部范围，再回首仓。每版独立启动四次，回到首仓平均 RSS 438.8 → 432.8 MiB，单次分别为 417.7–448.7 和 425.7–441.9 MiB。平均物理内存记账 369 → 358.3 MB，Go 运行时占用 252 → 238.3 MiB，启动以来累计分配 2,028 → 1,730.8 MiB，主进程 CPU 13.36 → 12.21 秒。单分支与恢复全部各 40 次，中位数 171.4 → 148.9 ms 与 176.6 → 149.5 ms。关闭全部仓库约 10 秒后，旧版四次、新版三次都没有存活的仓库和页面，新版一次仍有一个仓库和一个页面，该次从关闭到采样未发生 GC。内存采样不保证捕获瞬时峰值，RSS 与物理记账不相加。

**切换采样。** 另起带 CPU 和堆采样的两组，每组各切换仓库 60 次，起止分别强制回收。每组切换阶段平均累计分配 1,061 → 992.5 MiB，进程 CPU 8.26 → 7.65 秒，120 次切换的 P95 为 59.8 → 55.8 ms。该组不计入自动回收下的内存均值。

## 快速跳转的普通提交快照

**隔离验证。** 对照完整候选，检查单窗口重复、短号长度、非标准目标、中文与无效字节、同分边界、收藏和最近合并、命令分类、版本文件入口与选择。覆盖正式打开、输入、令牌、状态查询、激活描述、工作区变化和关闭释放。另以原全量排序核对 6,720 组查询。命令审查拒绝直接改动快照内的主题与仓库路径，逐项复核六处入口。相关竞态、路由、合同与 `go vet ./...` 通过。

Apple M2 Pro，`-benchmem -cpu=4 -benchtime=250ms`，交替各三次取中位数。7.8 万提交与 1,500 个引用的 `BenchmarkNavigatorOpen/first-query` 从 67.15 降到 31.57 ms，单次 60.78 → 9.67 MB，561,265 → 15,268 次分配。打开命令两版约 3.67 ms。每标签 8,000 条的 `BenchmarkNavigatorCommitSources` 现在测实际搜索来源，单窗口 4.35 → 0.93 ms，四个共享窗口 4.29 → 0.92 ms，四份相同副本 4.85 → 1.15 ms，互不相交的四个窗口 19.33 → 4.26 ms。

**真实 Git 与隔离投影。** 五个本地仓库 220,674 条提交、4,200 个引用。独立将 226,009 个候选逐字段与完整投影核对，含不可见行。旧、新、新、旧复测，候选数、85 个查询、677,482 次命中、2,355 个可见结果与选择摘要一致，15 项仓库元数据校验一致。五仓库分开收集再累加，耗时 153–163 → 48 ms，累计分配 215.58–215.63 → 29.37–29.48 MB，GC 后额外存活堆约 126.92 → 13.13 MB。可见行改成按次生成，排名与展示阶段的累计分配 1.63 → 2.50 MB。各仓库的 Go 堆增量之和不能直接当作原生进程 RSS。

## 多个标签的提交候选

**隔离验证。** 覆盖长度不同的共享前缀、相同 ID 的独立副本、局部重叠、最先标签的显示优先级、收藏和最近标记合并、空查询与首次输入。按原边界核对 `collectNavigatorSources`。相关应用、模糊搜索和版本文件竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkNavigatorCommitSources`，每个标签 8,000 条，`-benchmem -cpu=4 -benchtime=250ms`，交替各三次取中位数。四个共享窗口 16.54 → 4.40 ms，16.60 → 6.10 MB。四份相同内容的独立副本 15.81 → 4.76 ms，16.60 → 6.54 MB。四个不相交窗口 23.19 → 19.00 ms，48.68 → 27.82 MB。单窗口 4.44 → 4.41 ms，暂存指针增加约 66 KB。

**真实 Git 与隔离投影。** 五仓库各三个完整窗口加一个重叠后缀，旧、新、新、旧核对候选和 85 个查询。226,009 个候选、677,482 次命中、2,355 个可见结果和选择摘要一致。仅收集阶段合计 464–502 → 152–155 ms，累计分配 531.57 → 215.41–215.52 MB。保留完整候选时的存活堆约 127 MB，本轮未改变其表示。

## 快速跳转的字符复用

**隔离验证。** 原独立评分对照和 6,720 组动态建议对照继续通过。另测逐段字符与一次拼接等价、精确匹配尾空格、64 与 65 字符、混合语言、异常编码和后续覆盖不影响旧高亮。三项新的字符操作和三个已有入口分别审查，原内部转换与匹配帮助函数合并进字符方法。模糊搜索、版本文件和导航专项竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkNavigatorQueryRefresh`，78,000 条，`-benchmem -cpu=4 -benchtime=280ms`，交替各三次取中位数。未命中 21.80 → 19.74 ms，4,994,233 → 2,506 字节，短号 22.32 → 19.95 ms，4,993,989 → 2,324 字节。全部命中 7.35 → 6.26 ms，16,752 → 16,976 字节。

**真实 Git 与隔离投影。** 五仓库 85 个查询按旧、新、新、旧运行，结果摘要不变。候选已就绪后，累计排名耗时 1.29 → 0.97 秒，分配 660.38 → 1.63 MB，分配次数约 298.4 万 → 3,600 次。上述数据不含候选生成、Git 读取与原生绘制。

## 快速跳转的动态建议

**隔离验证。** 6,720 组旧版与新版完整排名比较，覆盖中英文、无仓库、分类、禁用、短号与完整提交号。检查搜索建议的作用仓库、隐藏命中、版本文件顺序和默认回车目标。审查 `navigatorState.refresh` 的原有执行边界。相关应用及版本文件竞态测试、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkNavigatorQueryRefresh`，78,000 个提交候选，`-benchmem -cpu=4 -benchtime=275ms`，交替各三次取中位数。普通词未命中 47.83 → 21.98 ms，28.71 → 4.99 MB。短提交号 26.16 → 22.35 ms，23.72 → 4.99 MB。标题全部命中均约 7.2 ms。

**真实 Git 与隔离投影。** 五仓库原 85 个查询按旧、新、新、旧运行，命中总数、显示顺序、高亮、禁用状态与选中摘要一致。累计排名耗时 1.65 → 1.29–1.30 秒，分配 958.87 → 660.38 MB。未计候选构造和原生绘制。

## 快速跳转的可见排名

**隔离验证。** 在上一轮模糊匹配后全量跑过 105 个包，2,434 项通过，59 项按条件跳过。排名新旧实现另对照 13,824 组分类、输入、禁用、默认项、收藏与最近标记，完整结果及总数一致。新增逆序同分候选、末行获胜、多词重叠、次字段命中、空结果容量与发现页名额测试。导航与版本文件专项竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkNavigator(Open)?$' -benchmem -cpu=4 -benchtime=300ms`，交替各三次取中位数。10,000 个分支的双词查询 8.92 → 1.78 ms，8,088,330 → 24,768 字节。78,000 条提交的首查 102.60 → 100.33 ms，92.03 → 70.34 MB。

**真实 Git 与隔离投影。** 沿用五仓库重叠窗口的 85 个查询，旧、新、新、旧的 677,482 个总命中及 2,355 条可见结果摘要相符。累计结果计算 1.93–1.94 → 1.65–1.66 秒，2.02 GB → 959 MB。五个仓库各自最后一次查询在候选来源之上的存活增量合计约 63 MB → 63–68 KB。候选来源约 127 MB，另计。未测原生面板或进程 RSS。

## 模糊搜索的临时字符

**隔离验证。** 除原有 4,000 组独立贪心对照，增加 1,536 组长字段、跨缓冲区、大小写、Emoji 与异常字节，核对得分、是否命中和字符坐标。模糊搜索、版本文件和应用相关竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`BenchmarkFuzzyHistoryFields` 和 `BenchmarkNavigatorOpen`，分别用 180 和 300 ms，`-benchmem -cpu=4`，交替各三次取中位数。英文标题单次评分 238 → 132 ns，304 → 0 字节，中英文混排说明 371 → 181 ns，368 → 0 字节。78,000 条提交和 1,500 个引用的首个关键词命令 144.83 → 101.55 ms，180.10 → 92.03 MB。空面板快捷键到挂载输入框约 13.9 ms，两版相近。

**真实 Git 与隔离投影。** 读取五仓库 HEAD 共 220,674 条摘要和 4,200 个引用，每个仓库挂载三个相同窗口和一个重叠窗口。每个版本各一次，85 个查询总命中数 677,482、可见 2,355 条，标题、详情、命令、状态、分数、高亮和选中项摘要一致。累计评分与结果构建 3.25 → 2.00 秒，4.32 → 2.02 GB，不含候选收集、Git 命令或原生界面。

## 命令参数临时存储

**隔离验证。** 逐个覆盖命令参数的可编码字段，以及未给出的值、显式空行号、空查询、false 指针、嵌套列表、错误编码与特殊字符。8 个并行调用者各轮换 128 次，比较原 JSON 和控件键，修改返回字节并检查先前保存的请求不变。另检查归还的结构体没有残留引用。相关应用竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkFrameCommandEncoding$' -benchmem -cpu=4 -benchtime=350ms`，交替各三次取中位数。一次历史页快捷键投影 30.48 → 26.05 µs，27,390 → 11,886 字节。单个带目标的控件 1,632 → 224 字节，嵌套选择 1,889 → 480 字节，显式清空行号时 7,350 → 304 字节。本轮未运行真实 Git 或原生界面对照。

## 固定对象顺序的完整记录

**隔离验证。** 覆盖混合对象名宽度、单字节输入、补白、重复父、错序、短流、额外行、命令错误优先及父列表独立修改。Git 读取、历史协调和应用历史专项竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/gitread -run '^$' -bench '^Benchmark(IndexedHistoryObjects|FullHistoryStream)$' -benchmem -cpu=4 -benchtime=280ms`，交替各三次取中位数。每次读取 10,000 条，直线历史 3.45 → 2.89 ms、1.84 → 1.35 MB，交错带合并 3.62 → 3.10 ms、2.11 → 1.46 MB。父提交相距 100 行时 3.52 → 3.55 ms、2.21 → 1.84 MB。曾试过查完整分组，持续未命中时变慢，改为最多四行。普通无索引解析约 3.86 → 3.98 ms。

**真实 Git。** 五仓库 HEAD 的 220,674 条完整记录按旧、新、新、旧对照。输出及后续搜索摘要一致，完整对象读取分配 94.39 → 85.23 MB，约 75.1 万 → 56.0 万次分配，耗时均在 1.63–1.65 秒内。另以全部引用的 288,118 条记录检查普通流式解析，分配不变，解析时间约 154.4 → 156.6–157.7 ms。未测原生 RSS 或跨机耗时。

## 未知长度的完整历史流

**隔离验证。** 0–4,113 条覆盖块边界、读到块中途失败、碰撞、同前缀的不同长度、特殊空白、未纳入窗口的父提交与可写父列表隔离。分页和流式的 10,000 组对照摘要一致。历史、身份和工作区专项竞态、命令审查、路由、合同及 `go vet ./...` 通过。沿用完整提交基准，交替各三次。10,000 条流式解析的中位数为 4.09 → 3.78 ms，5.67 → 2.95 MB。单条分页分配不变，耗时 401 → 416 ns。200 条分页 78,920 → 69,368 字节，72.4 → 70.8 µs。

**真实 Git。** 五仓库全部引用、288,118 条的原始输入前后各跑两次，记录摘要完全相同。解析累计分配 269.34 → 168.91–168.92 MB，GC 后存活增量 145.18–145.19 → 137.56 MB，耗时 167–170 → 159–162 ms。每 257 条只留一条时均约 0.64 MB。

另以真实管道流式读取，每 512 KiB 与返回时采样 Go 堆，按仓库独立测量相对读取前的峰值。只分块的早期版本在较紧回收配置下曾出现额外峰值，未采用。加入短父字段复用后，两版交替各三次，最大窗口 PostgreSQL 在 `GOGC=45` 下的采样峰值约 92.02 → 71.78–82.24 MB，在 `GOGC=100` 下约 97.35 → 82.32 MB。采样点可能错过瞬时峰值，未测原生 RSS。

## 完整提交的只读身份

**隔离验证。** 64 位环境下每条提交仍为 96 字节。核对相同邮箱不同提交者、不同提交者邮箱、覆盖已有身份、负时间、32 位与 64 位边界、JSON 往返和超出缓存上限的值。分页和流式各 5,000 组输入，前后输出、错误和 JSON 摘要一致。历史、身份和工作区专项竞态、命令审查、路由、合同与 `go vet ./...` 通过。沿用 `BenchmarkFullHistoryStream`，10,000 条记录交替各三次取中位数，4.16 → 4.05 ms，6.30 → 5.67 MB，50,434 → 40,543 次分配。

**真实 Git。** 五仓库全部引用、288,118 条完整记录的时间、身份、正文和父提交摘要相同。按旧、新、新、旧运行，解析累计分配 286.34 → 269.34 MB，GC 后保留增量 163.29 → 145.18 MB，每 257 条只留一条时约 0.68 → 0.63 MB。解析耗时两版在 166–173 ms 内。另试 256、512、1,024 和 2,048 组的上限，最后两者的保留量差异不到 0.02 MB。这里测量的是完整记录的 Go 堆，摘要窗口不含这部分身份，不能直接折算原生 RSS。

## 完整提交的字段读取

**隔离验证。** 上一轮分页后的全量回归覆盖 105 个包，2,423 项通过，59 项按条件跳过。两版对照 5,000 组生成输入，分别走有界和流式解析，10,000 组输出、错误与 JSON 摘要一致。覆盖单字节输入、时间戳上下界与溢出、缺分隔符、特殊空白、多父、非法编码、正文尾部换行和源缓冲被覆盖。Git 读取和应用历史专项竞态、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/gitread -run '^$' -bench '^Benchmark(HistoryPageRecords|FullHistoryStream)$' -benchmem -cpu=4 -benchtime=300ms`，交替各三次取中位数。200 条完整分页 78.1 → 72.6 µs，165,152 → 78,920 字节。1,000 条分页 384 → 321 µs，714,017 → 310,345 字节。10,000 条流式记录约 4.22 ms，70,434 → 50,434 次分配。

**真实 Git。** 五仓库全部引用按日期顺序读取 288,118 条完整记录，共 131.27 MB 原始输出、82.14 MB 正文。旧、新、新、旧的所有 ID、父顺序、原始身份、时间与正文摘要一致。解析累计分配 295.78 → 286.33 MB，分配次数约 209.6 万 → 152.0 万，耗时均在 167–174 ms 内。不含 Git 子进程与原始输出的成本，未做实机 SSH 或原生 RSS 对照。

## 已加载正文筛选的分页

**隔离验证。** 503 行中隔行命中，核对临界上限、直接全部读取、批量大于结果数、无效批量归一到 200、尾部定位及清空后的追加隔离。临时 Git 覆盖正文、身份、标签、合并、后续分页与一次性读取一致、引用变化失效。历史和应用相关竞态、命令审查、路由、合同和 `go vet ./...` 通过。审查记录只修改 `LoadedFilter.Read`，未增加命令。

**真实 Git。** 五仓库分别选择能通过现有 24 MiB 预算检查的历史，共 81,517 条。经真实 `LoadedFilter.Read` 与构图读取 `a`、`fix` 和一个无命中词，自动上限 100，批大小 200。按旧、新、新、旧运行，15 个窗口合计显示 2,000 条，10 个可继续翻页，完整索引共 94,553 条。再从这些索引读取所有命中，核对顺序和内容摘要。结果数组总容量 94,553 → 2,000。15 次读取累计分配 19.18 → 10.25–10.26 MB，各次 GC 后相对原缓存的存活增量之和约 10.84 → 1.93 MB。测量不含初次加载和后续全量核对，未测原生 RSS。

## 按命中行数分配历史结果

**隔离验证。** 覆盖 0–257 行不同长度、64 位边界、不同命中比例、重复 ID、身份重合、范围外引用、独立结果数组和未命中时的空值。Git 历史、协调与应用搜索专项竞态、命令审查、路由、合同和 `go vet ./...` 通过。沿用 `BenchmarkLoadedMessageFilter`，每组 16,384 条，交替各三次取中位数。全部命中 2.01 → 0.32 ms，10.23 → 1.84 MB。命中八分之一 3.69 → 3.51 ms，925,475 → 341,736 字节。无命中保持 1,192 字节。

**真实 Git。** 五仓库 220,674 条完整正文，13 组关键词按旧、新、新、旧核对。命中与顺序不变。`a` 命中 209,838 条，完整结果筛选分配 137.99–138.05 → 23.99–24.04 MB，耗时 43–45 → 11–12 ms。`fix` 的正文查询 35.73–35.79 → 9.15 MB，综合搜索 53.50–53.54 → 17.21–17.29 MB。极稀疏时有位表成本，只有一条中文命中的查询增加约 8 KiB。累计分配不等于进程 RSS。

## 已载入正文的文字匹配

**隔离验证。** 对照原有表达式，覆盖全部 ASCII 单字节、混合语言、字符替换符、错误编码、控制字符、重复前缀及长查询。另以 2,000 组生成的输入核对 ASCII 字面匹配。临时 Git 仓库的 12 个查询与 Git 固定字符串搜索的命中和顺序一致。历史读取、协调和应用搜索专项竞态、命令审查、路由、合同和 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/gitread -run '^$' -bench '^BenchmarkLoadedMessageFilter$' -benchmem -cpu=4 -benchtime=310ms`，16,384 条正文，交替各三次的中位数。英文混合大小写命中八分之一 63.93 → 3.67 ms，无命中 65.95 → 3.51 ms，81 字节查询 81.00 → 5.35 ms。中文查询保持约 1 ms。

**真实 Git。** 五仓库 HEAD 共有 220,674 条完整正文，合计 49,543,168 字节，按旧、新、新、旧运行。13 个关键词的结果顺序与 ID 摘要一致。对已加载正文调用筛选函数，`fix` 的 56,642 条命中耗时 469–475 → 44 ms，英文无命中 649–651 → 44–45 ms，中文开头的混合词 13 → 12 ms。另测带身份等字段的综合搜索，包含 Git 子进程，`fix` 的 56,693 条命中耗时 1.53–1.54 → 1.09–1.10 秒。未计入初次加载和原生界面构图。

## 综合搜索的对象范围

**隔离验证。** 分别检查完整遍历和已加载正文的读取命令数。覆盖普通词、中文、大小写混合的 ID 片段、范围外 ID、分支、HEAD、数字、连字符、正则和取消。元数据扫描基准的无命中用例改用正则以确保仍经过扫描器。历史读取、协调和应用专项竞态、命令审查、路由、合同和 `go vet ./...` 通过。

**真实 Git。** 五仓库各选一个历史范围，合计 7,399 条。15 个文字查询分别走普通索引和已加载正文，另有 5 个正则查询，合计 175 次。每次核对结果顺序，同一文字查询的两条路径相符。前后一次整组对照，元数据流命令 173 → 66，总流命令 729 → 622。另对五仓库 HEAD 的 220,674 条提交按旧、新、新、旧运行，综合搜索 `fix` 仍命中 56,693 条，耗时 1.73–1.76 → 1.53–1.54 秒。未做跨机或原生界面计时。

## 综合搜索的元数据解析

**隔离验证。** 用旧版与当前实现比较 5,508 组文字和正则输入，覆盖整数边界、无效日期戳、截断、错误字段数、非法编码和超长输入，命中集合及错误摘要一致。另测 SHA-1、SHA-256、短号锚点、提交原日期、本地日期、单字节读取及取消。Git 历史、协调和应用搜索专项竞态测试、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/gitread -run '^$' -bench '^BenchmarkHistoryMetadataStream$' -benchmem -cpu=4 -benchtime=300ms`，模拟 Git 返回 40,000 条元数据，交替各三次取中位数。无命中 73.42 → 67.94 ms，13,503,492 → 9,681 字节，200,038 → 27 次分配。按日期全部命中 23.17 → 14.64 ms，17.01 → 5.44 MB。短号正则全部命中 39.82 → 31.72 ms，17.00 → 5.45 MB。

**真实 Git。** 五仓库 HEAD 的 220,674 条提交按旧、新、新、旧读取，综合搜索 `fix` 命中 56,693 条，顺序和内容摘要一致。单轮综合搜索累计分配 109.21–109.38 → 54.06–54.32 MB，分配次数约 83.2 万 → 1.2 万。耗时 1.75–1.78 → 1.72–1.73 秒。计入真实 Git 子进程耗时，分配只计 Go 进程。未做实机 SSH 与原生 RSS 对照。

## 逐段发送历史对象清单

**隔离验证。** 同一组 SHA-1 与 SHA-256 按 1–131,072 字节分段，核对 ID 和换行边界、空输入、乱序缺行、重复 ID、部分消费后独立重试及 EOF。模拟 SSH 覆盖中途超时再缩批。首次竞态测试中，临时大合并仓库的 `git add` 创建临时文件失败。原样单测连跑两次和整组复测均通过。Git 读取、历史协调和应用历史专项竞态测试、命令审查、路由、合同与 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/gitread -run '^$' -bench '^BenchmarkHistoryLogInput$' -benchmem -cpu=4 -benchtime=320ms`，交替各三次取中位数。78,228 个 ID 的一次身份筛选，模拟执行器只消费输入，耗时 804 → 255 µs，分配 6,430,213 → 5,101 字节。相同数量的摘要读写含解析和结果数组，9.53 → 9.24 ms，13.30 → 10.09 MB。200 条摘要为 30.2 → 29.1 µs，102,609 → 93,153 字节。

**真实 Git。** 五仓库各自 HEAD 的完整历史，旧、新、新、旧各一轮。每轮核对 220,674 条摘要、同数量完整提交及综合搜索 `fix` 的 56,693 条结果，顺序和内容一致。Go 累计分配分别为 56.89 → 47.82 MB、142.75 → 124.61 MB 和约 149.70 → 109.28 MB。完整提交耗时两版均约 1.6 秒，综合搜索均约 1.7–1.8 秒。未据此推算进程 RSS，未重跑实机 SSH。

## 历史摘要的父提交 ID

**隔离验证。** 覆盖 SHA-1 与 SHA-256、单字节分段、无索引首屏、跨组读取、带空洞的局部窗口、重复父提交、Unicode 空白、非法字符及父列表的可写性。模拟 SSH 校验了缺行补读、超时缩批及重试。Git 读取、历史协调及应用历史专项的竞态测试、命令审查、路由、合同和 `go vet ./...` 通过。上一轮折叠优化后的全量回归共 105 个包，2,409 项通过，59 项跳过。

Apple M2 Pro，`./scripts/go.sh test ./internal/gitread -run '^$' -bench '^BenchmarkSummaryParentStream$' -benchmem -cpu=4 -benchtime=300ms`，每组 40,000 条，交替各三次取中位数。直线历史 4.23 → 4.17 ms，分配均为 0.92 MB。交错分支带合并 6.42 → 5.51 ms，1.78 → 1.02 MB。父提交相距 100 行的持续未命中 8.91 → 8.53 ms，分配均为 2.83 MB。

**真实 Git。** 五个仓库各读一次完整日期序数据作为每次解析输入，按旧、新、新、旧运行。288,118 条摘要、306,983 条父关系、18,859 个多父提交，逐字段和父顺序摘要相同。单轮解析含结果数组，不计 Git 进程、原始输出、位置与 ID 索引。合计分配 63.21 → 57.90 MB，GC 后保留 62.69 → 57.38 MB，解析耗时 70–71 → 67–68 ms。另从每个仓库每 257 行留一条并释放索引、其余行和位置，存活增量合计 2.59 → 2.57–2.58 MB。这里测量 Go 堆，本轮未做跨机 SSH 或原生 RSS 对照。

## 折叠资格与父子关系

**隔离验证。** 72 组额外随机 DAG 与独立集合算法比较两轮，覆盖完整、乱序、浅边界、多父合并、标记回绕及重复查询。还覆盖相同 ID 改父关系、重复行、可见子集、复制后重建、整数堆混合进出、无合并和取消。图、历史读取、视图和应用专项竞态测试以及命令审查、路由、合同与 `go vet ./...` 通过。

Apple M2 Pro，`./scripts/go.sh test ./internal/graph -run '^$' -bench '^Benchmark(FoldIndex|LayoutFoldEligibility)$' -benchmem -cpu=4 -benchtime=350ms`，交替各三次取中位数。65,536 行窗口，不计已完成的构图。

| 场景 | 耗时 | 分配字节 |
| --- | ---: | ---: |
| 无合并 | 1.82 → 0.15 ms | 5,076,624 → 416 |
| 512 个合并，完整有序 | 3.61 → 0.38 ms | 8,508,848 → 786,864 |
| 窗口缺少父节点 | 3.75 → 1.05 ms | 9,205,168 → 2,987,320 |
| 乱序 | 3.60 → 1.17 ms | 8,508,849 → 3,965,360 |

**真实 Git。** 五个本地仓库按日期序和拓扑序读取前 200、前 5,000、全量和有折叠的窗口。正反各一次，38 份窗口合计 990,264 行、79,871 个双父合并。38,615 项可折叠，展开各自隐藏集合共 227,954 项，逐项摘要与旧版相同。五个完整日期序窗口判断资格合计 115.65–116.23 → 49.34–50.14 ms，累计分配 53.05–53.22 → 2.75 MB。Git 元数据未变。

临时仓库的 `TestHistoryLoadCommandReconcilesFoldChangedDuringRead` 在上一轮引入可选位置表后，原断言会把带内部哈希表的布局与不保留表的布局直接比较。分别在索引改动前后及当前版各验证两次，实际布局、选择和行号正确。现比较完整布局及每条原提交的可见性和索引位置，独立检查确有隐藏项。

**macOS 原生。** 上述结果不含窗口渲染时间。

## 复用构图时的提交位置

**隔离验证。** 位置索引测试覆盖相同内容重新排序、任务代数变化、重复 ID、截短或替换行、折叠后重新定位、索引描述被调用方清零及可写副本修改。原窗口保留原查找结果。应用、图、历史读取、表格相关竞态测试通过。

Apple M2 Pro 上 `./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkPublishedHistoryProjection$' -cpu=4 -benchmem -benchtime=335ms`，两版交替各三次取中位数。只测页面取得索引并查最后一行时，78,228 行窗口从 1.405 ms、524,384 字节降至 42 ns、96 字节。包含构图后为 6.69 → 5.35 ms、8.33 → 7.81 MB。200 行包含构图为 15.3 → 13.0 µs。

**真实 Git。** 临时合并仓库验证共享缓存命中、可写命中后的副本修改、关闭缓存后继续读旧表。五个本地仓库正反次序各比较一次，共用上轮 28 个窗口，936,928 行、23,133,498 段连线及 220 份高亮摘要一致。五份完整日期序布局连同位置索引合计构建 25.98–26.30 → 20.26–21.01 ms，累计分配 33.36 → 30.87 MB，保留量均约 25.76 MB。Git 元数据校验一致。

**macOS 原生。** 这组读数仅覆盖构图和索引移交，未包含 Git 遍历、窗口绘制或进程 RSS。

## 按可见连线计算高亮

**隔离验证。** 随机图、乱序、折叠、重复 ID 和重复父节点分别按完整或部分标记比较。检查每个目标行号和首个高亮子节点，覆盖大量子节点汇入、全图额外链接超限、显式覆盖和旧快照。图布局、历史读取、历史界面和应用专项竞态测试、命令审查、路由、合同及 `go vet ./...` 通过。

Apple M2 Pro 上 `./scripts/go.sh test ./internal/historyview -run '^$' -bench '^BenchmarkCommitFocus(Remount|Window)$' -benchmem -cpu=4 -benchtime=310ms`，两版交替各三次取中位数。重新挂载只测已计算的标记交给表格，未计入祖先遍历。

| 场景 | 耗时 | 每次分配字节 |
| --- | ---: | ---: |
| 55,512 行重新挂载高亮 | 115.4 → 3.6 µs | 507,904 → 57,344 |
| 1 列读取 40 行 | 40.7 → 31.1 µs | 14,080 → 14,080 |
| 24 列读取 40 行 | 182.1 → 102.5 µs | 90,616 → 90,616 |
| 96 列读取 40 行 | 639.7 → 337.1 µs | 336,376 → 336,376 |
| 96 列同时更新高亮及读取 40 行 | 687.2 → 341.6 µs | 483,832 → 352,760 |

图布局另测 16,384 行。24 列构图 1.018 → 1.032 ms，长并行分支构图 1.096 → 1.061 ms。单独读取 120 列连线 92.3 → 92.0 µs，仍无分配。

**真实 Git。** 五仓库日期序和拓扑序的 28 个窗口，含前 200 行、全量与可折叠的合并。936,928 行、23,133,498 段连线的几何、颜色、父子关系和 220 组血缘标记未变。364 组焦点共核对 11,711,595 个高亮起点，抽取 33,852 行和 608,337 段显示连线，摘要一致。五份完整日期序布局与位置索引合计多保留约 0.19 MB，高亮快照合计从 2.63 降至 0.31 MB。ARM64 每行仍为 64 字节，Git 元数据未变。

**macOS 原生。** 本轮未用上述 Go 基准推算原生帧时或 RSS。上一轮截至 `cd80743` 的正常 QA 730 独立通过签名与测量代码排除检查。临时仓库含 132 个标签，经系统辅助功能确认历史、替换提交后刷新及重启恢复同一文件正文。启动原 QA 工作区前核对 78 个文件一致，启动后确认两个仓库标签、活动项及原阅读目标。

## 图线路径和记录点

**隔离验证。** 与 `f54cdc3` 对照。`TestGraphPathWidthsPreserveGeometryAndLineage` 用同一输入分别构造 32 位和原生整数的路径，在 1、23、259、1,100 列的图里核对记录点、容量边界、逆序读取、父子链接、列号和高亮。直接测试两种表示，未构造超过 2³² 条记录的仓库。

在 Apple M2 Pro 上，`./scripts/go.sh test ./internal/graph -run '^$' -bench '^Benchmark(ScrollGraph|WideHistoryLayout|LongParallelHistoryLayout|OrderedHierarchy)$' -benchmem -cpu=4 -benchtime=400ms` 各三轮取中位数。24 列构图的分配次数 522 → 24，长主线旁有 47 条分支时为 523 → 37。读取 50 行的全部连线，1、24、120 列分别为 1.40 → 1.02、21.60 → 16.82、110.81 → 93.40 µs。`internal/historyview` 的 `BenchmarkCommitFocusRemount` 单独测 55,512 行表格快照和高亮安装，300 ms 各三轮的中位耗时 204.39 → 116.75 µs。

**真实 Git。** 复用[位置索引和车道布局](#历史位置索引和车道布局)的五仓库 28 个窗口。两版各跑两次，23,133,498 段图线、220 份高亮及节点、位置、父子关系的联合摘要一致。五个完整日期序窗口的构图与索引累计分配合计 37.08 → 32.70 MB，GC 后存活增量合计 29.96 → 25.57 MB，两版构图总耗时均约 25 ms。未计入原生绘制。

## 历史位置索引和车道布局

**隔离验证。** 与 `18634f6` 对照。位置索引测试覆盖两种宽度、哈希冲突、回绕、空输入与重复 ID。构图测试用独立的车道列表核对重复提交、乱序父节点、跨记录点汇入、浅边界、多父合并和嵌套折叠。另有 120 组从随机有向无环图中重复抽取的窗口。用 78,228 条记录测试建索引和逐项查找，中位分配从约 1 MiB 降至 512 KiB，耗时 2.98 → 2.86 ms。

在 Apple M2 Pro 上运行 `./scripts/go.sh test ./internal/graph -run '^$' -bench '^Benchmark(VisibleCommitIndex|WideHistoryLayout|LongParallelHistoryLayout|ScrollGraph)$' -benchmem -cpu=4 -benchtime=380ms`。两版交替各三次。16,384 行、24 列构图中位耗时 1.57 → 1.06 ms，累计分配 2.47 → 1.95 MB。长主线旁有 47 条分支时，中位耗时 1.64 → 1.14 ms，累计分配 2.57 → 2.05 MB。读取连续 50 行的全部连线，24 列时 23.13 → 21.36 µs，120 列时 115.06 → 112.10 µs，均无额外分配。

**真实 Git。** 五仓库的全部引用按日期序和拓扑序分别读取，检查 200 行、完整窗口以及可用时最多折叠 12 处合并。28 个窗口共 936,928 行、23,133,498 段图线。索引、节点列、颜色、折叠数、边界、图线几何、来源与目标、父子行号和 220 份高亮标记的联合摘要与基线一致。HEAD、索引和打包引用校验值未变。

只统计五仓库完整日期序的构图与可见索引，三轮中位用时合计 34.73 → 26.96 ms，累计分配 48.99 → 37.08 MB。保留输入，经过 GC 后的图与索引存活增量合计 34.76 → 29.96 MB。此处衡量 Go 对象占用，原生主进程 RSS 另测。

## 提交 ID 流式读取

以 `2e0f278` 为基线。测试过直接把每次读取当成一个存储块。真实 Git 经常只写一条记录，导致五仓库累计分配从约 75.5 增至 100 MB，已舍弃这种实现。最终实现按数据量独立分块。

**隔离验证。** 覆盖 SHA-1、SHA-256、所有字节的大小写及格式边界、单字节短读、截断、带错误的部分返回、超长字段、大于整次输出预算的索引，以及局部子进程设置。用 `./scripts/go.sh test -run '^$' -bench '^BenchmarkHistoryIDStream$' -benchmem -benchtime=400ms -cpu=4 ./internal/gitread` 测解析器。Apple M2 Pro，两版交替各三次。对 78,228 条内存中的 ID，中位耗时 5.59 → 4.39 ms，累计分配 10,794,441 → 4,629,209 B，分配次数 78,256 → 1,614。4 条时因缓冲开销从约 0.32 增至 1.12 µs，440 增至 6,632 B。

另保留输入和索引，分别按一条一读和批量读取，在 GC 前后比较堆。78,228 条的存活增量约 5.25 → 4.52 MB，新增存活对象约 78,224 → 1,593。此数值衡量索引自身，不包含完整历史和界面。

**真实 Git。** 用应用的本地流式执行器对五个仓库各读全部引用日期序和拓扑序，共 576,236 个 ID。逐条校验并按查询边界和 Git 顺序计算联合摘要。各三轮中位耗时 1.874 → 1.506 秒，累计分配约 75.96 → 34.62 MB，管道读取调用 474,768 → 5,784 次。只替换解析器的两轮约 34.61 MB，读取仍超过 47 万次。三种方案输出摘要相同，五个仓库的 HEAD、索引及打包引用均未变。

**真实跨机 SSH。** 使用 PostgreSQL 主分支和 700 个发布标签的临时副本。两种适配器各跑新旧版本一次，测量从已发现的仓库开始，包含分批读取和构图。每批可见条数依次为 200、2,000、4,000、8,000、16,000、32,000、64,000 和 106,819。每个前缀的提交顺序和图中提交位置逐项对照本地 Git，全部摘要及六处完整提交的联合校验值在四轮完全一致。

| 适配器 | 首批耗时 | 全部耗时 | 全部累计分配 |
| --- | ---: | ---: | ---: |
| ssh-helper | 932 → 1,015 ms | 11.018 → 9.994 秒 | 128.04 → 119.99 MB |
| ssh-native | 852 → 880 ms | 7.530 → 7.708 秒 | 163.41 → 155.41 MB |

单轮数据未证明跨机提速。远端工作区干净，远端及本地的 HEAD、配置、索引和打包引用校验一致。临时副本与两端传输包已清理。未将本轮数据计作 macOS 窗口验收。

## Diff 首帧离屏测量

以 `e69c68e` 为基线。QA 723 比较过跨文档复用离屏排版环境的原型。五仓库、二十标签正常回收流程各三次，回到首仓平均 RSS 从 451.3 增至 461.5 MiB，平均物理内存记账从 383.7 增至 399 MB。QA 724 进一步复测仍有类似代价，最终实现不保留该缓存。

**隔离验证。** `TestDiffFirstPaintKeepsVisibleHeaderGeometry` 核对整文件新增、整文件删除及多段修改的首帧与稳定帧标题位置。另用编译覆盖生成 576 组单栏和双栏、等宽和非等宽、折行和不折行、四种宽度与三种缩放的对照。相同的选择、滚动、切文件与相邻区间展开下，逐帧标题坐标、行顶和视口高度等共 2,016 项摘要与基线一致。

Apple M2 Pro，`./scripts/go.sh test -run '^$' -bench '^BenchmarkOneSidedDiffFirstPaint$' -benchmem -cpu=4 -benchtime=400ms ./internal/stdreader`。两版交替各三次，中位数如下。每次重新挂载 98 行文件，包含预布局和第一帧完整绘制。

| 场景 | 基线耗时 | 本次耗时 | 基线分配 | 本次分配 |
| --- | ---: | ---: | ---: | ---: |
| 新增文件 | 5.09 ms | 1.68 ms | 11,279,972 B | 742,634 B |
| 删除文件 | 5.05 ms | 1.62 ms | 11,392,262 B | 714,958 B |

**真实 Git 与 macOS。** 固定 QA 725 用临时编译覆盖在同一包内交替执行新旧两种测量。五个本地仓库、20 个标签和 288,116 条主历史就绪后，带剖面的 60 次切换各做两轮。平均累计分配 1,259 → 1,126 MiB，平均 CPU 时间 8.83 → 8.67 秒，激活中位数 / P95 由 41.81 / 60.77 变为 44.16 / 66.91 ms。此组包含阶段边界采样和主动 GC。

正常回收的仓库和分支切换各独立启动三次，回到首仓时平均累计分配 2,421.3 → 2,323.7 MiB，Go 运行时占用 265.3 → 258.7 MiB，RSS 443.9 → 442.8 MiB，物理内存记账 377.7 → 381.7 MB。每版各 69 个仓库激活样本，中位数 / P95 为 41.99 / 61.98 → 40.24 / 54.75 ms。结果支持降低短期分配，两种测量中的耗时变化方向不同，未证明常驻内存降低或切换稳定提速。所有仓库关闭约 10 秒后，六轮的会话及页面弱引用均已失效。原 QA 状态 78 个文件及 Git 元数据校验通过。

## Diff 阅读范围和导航

**隔离验证。** `internal/filereading` 覆盖完整和紧凑补丁、空行增删、末尾空侧、两侧布局与多光标、越界跳转、同长度区间的内容变化，以及返回值、相邻边界与页面快照之间的隔离。合并界面更新后，另在 `094c286` 复现了旧用例对 500 点宽窗口仍显示菜单的错误假设。`TestCompactPageSelectionAndCloseCancelWorktreeSwitch` 分别走 500 点双标签直接点击和 185 点紧凑菜单。仅打开菜单保持任务，选择与关闭各取消一次。

在 Apple M2 Pro 上用 `./scripts/go.sh test -run '^$' -bench '^BenchmarkDiffReading$' -benchmem -benchtime=300ms -cpu=4 ./internal/filereading`，与 `6b203bb` 交替运行，各三次取中位数。输入为 10,000 行、250 处变更的固定完整补丁。

| 操作 | 基线耗时 | 本次耗时 | 基线分配 | 本次分配 | 分配次数 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 同范围查询 | 10.80 µs | 8.71 µs | 42,705 B | 43,009 B | 504 → 4 |
| 上下文 3 行和 10 行交替 | 693.35 µs | 22.39 µs | 1,792,259 B | 100,144 B | 2,328 → 23 |
| 生成最后一个变更的阅读位置 | 602.49 µs | 1.99 µs | 1,596,704 B | 16 B | 292 → 1 |

同范围查询仍需返回完整副本，集中分配边界后每次多用约 300 B。以上只计阅读模型，不能推算窗口切换时间或常驻内存。

**真实 Git。** 五个仓库各取 14 个修改文件，分别使用完整与紧凑补丁。140 份文档含 404 处变更。交替改变上下文、展开区间、布局、活动侧和光标，比较 11,200 次状态查询与 8,960 次导航准备。包含原始变更、可见范围、标题、选区、当前序号和命中状态的序列化结果与基线摘要一致。核对各仓库的 HEAD、索引和打包引用未变。

## 完整补丁准备和可见分段

以合入七轮界面调整的 `094c286` 为基线，保留详情最大化、窄窗文件栏和 Diff 的原有交互。

**隔离验证。** `TestFullPatchFastPathMatchesApply` 对照 1,500 个生成的补丁与原来的重建校验，覆盖增删、空行、CR、缺末尾换行、异常起始位置与行数。另测空侧坐标、重复标题、改动后重新匹配、行号与 EOF 坐标。动态上下文、展开、滚轮与复制命令、恢复、原生分隔器和阅读器组件的专项用例通过。

Apple M2 Pro，`./scripts/go.sh test -run '^$' -bench '^(BenchmarkFullDiffPreparation|BenchmarkManyDiffSections|BenchmarkAlternatingDocumentMount)$' -benchmem -benchtime=450ms -count=3 ./internal/stdreader ./internal/filebodyui`。取三次中位数，每项只计对应的准备工作。

| 场景 | 基线耗时 | 本次耗时 | 基线分配 | 本次分配 |
| --- | ---: | ---: | ---: | ---: |
| 10,000 行，250 个变更，准备补丁 | 1.343 ms | 0.551 ms | 3,529,977 B | 1,407,877 B |
| 40,000 行，生成 2,000 个可见段 | 3.653 ms | 2.045 ms | 6,497,991 B | 4,917,454 B |
| 10,000 行，重新挂载未缓存的文档 | 1.393 ms | 0.673 ms | 3,280,883 B | 1,518,154 B |

**真实 Git。** 五个本地仓库各取 14 个修改文件，用 Git 读取原始两侧内容、完整与紧凑补丁。先核对应用完整补丁与新侧字节一致，再对比基线和当前代码。70 个文件共 107,061 条补丁行、134 个紧凑分段，六种上下文共 420 组。完整与可见文本、变更区间、两侧行号、折叠范围和分段标题的联合校验值一致。五个仓库的 HEAD、索引和打包引用校验值不变。

**原生采样。** 固定 QA 720、721 各一次，在五个仓库、二十个标签就绪后连续切换 60 次，边界用临时探针采集剖面。补丁准备的累计分配采样从约 154 降至 60 MiB，整个切换阶段 Go 累计分配从 1,367 降至 1,290 MiB。阶段 CPU 时间从 3.79 到 3.67 秒。激活中位数 24.7 → 26.7 ms，P95 为 31.6 → 32.5 ms。单轮数据只说明分配减少，未证明整体切换提速。

## 仓库切换分配与延迟

以 `322b548` 为基线，沿用[五仓库与二十个标签](#折叠索引与大工作区内存)的工作负载。五个仓库的主历史共 288,116 行，另有 5 个搜索页和 10 个 Diff。两版使用相同的缓存预算和堆增长策略。正常回收与主动采样分开运行，本轮未复测跨机 SSH。

### 隔离测试与真实 Git

- 随机提交图将已发布的有序图线与完整邻接表逐个光标比较，另覆盖相同 ID 但父关系改变、重复 ID、乱序、折叠和窗口外父节点。对照虚拟表格和原始行快照的首个高亮子行与每条可见连线，覆盖空标记、局部标记和完整标记。文件末尾坐标覆盖旧侧、新侧、共同上下文、输入与返回切片改写、真实 Git 文件切换及恢复。诊断详情覆盖同时位于可见记录和活动任务中的条目，以及已被挤出可见记录的活动任务。
- Apple M2 Pro 上运行 `./scripts/go.sh test ./internal/historyview -run '^$' -bench '^BenchmarkCommitFocusRemount$' -benchmem -benchtime=500ms -count=3`。固定 55,512 行，复用已构建的图、索引和高亮标记，只测重新创建虚拟表格快照和安装高亮，不含原生绘制。基线用相同基准覆盖旧版对应源码。三次中位耗时从 20.51 降到 0.163 ms，分配从 1,400,832 降到 507,905 字节。
- `BenchmarkGraphFocus55k` 单测已挂载后更换光标所需的关系计算。同一条链上，已有邻接表的中位耗时为 0.111 ms，直接扫描有序图线为 0.135 ms，均只分配一份标记数组。有序路径省去了重建邻接表的开销，每次计算会扫过所有父子关系，单独移动光标时有额外成本。
- 在五个真实 Git 仓库分别比较日期序和拓扑序的前 200 条及全部引用历史。存在可折叠合并时再折叠最多 12 个。共 32 个窗口，每个取 11 个光标位置，与基线算法逐字节对照祖先和后代标记，352 次全部一致。20 个展开窗口使用图线，12 个折叠窗口沿完整邻接表计算。五仓库的 HEAD、索引和打包引用文件均未变化。

### macOS 切换专项采样

在二十个标签全部就绪后，按五个仓库的固定顺序连续激活 60 次。QA 714 与 716 各一次。阶段边界使用主动 GC 和 Go 剖面，下面的累计计数差包含采样开销。基线父行索引解析在 CPU 剖面中累计约占 12.4%，这一部分改用图中已有的行号。阶段累计分配从 1,672 降到 1,357 MiB，主进程 CPU 时间从 10.87 降到 3.85 秒。

### macOS 正常回收对照

QA 714 和 716 各独立启动两次，通过临时编译覆盖调用正式命令。切换仓库和分支后回到首仓前不主动 GC。各轮保持 20 个标签、57 条访问和相同提交总数。激活耗时按每版两轮的 46 个未标记命令样本汇总，计至窗口确认目标页和相关读取已就绪。其余累计指标在回到首仓时记录。

| 指标 | 基线 | 本次 |
| --- | ---: | ---: |
| 激活仓库中位耗时 / P95 | 72.1 / 109.7 ms | 27.4 / 45.0 ms |
| 平均主进程 CPU 时间 | 17.41 秒 | 12.54 秒 |
| 平均 Go 累计分配 | 2,816.5 MiB | 2,457.5 MiB |
| 平均 GC 次数 | 62 | 57.5 |
| 平均 Go 运行时占用 | 266 MiB | 256.5 MiB |
| 回到首仓 RSS，两次 | 439.6、439.3 MiB | 447.1、433.0 MiB |
| 平均物理内存记账 | 387 MB | 369.5 MB |

两版平均 RSS 差约 0.6 MiB。主进程累计 CPU 时间减少约 28%，累计分配减少约 12.7%。随后通过 QA 717 重新覆盖基线源码复测一轮，23 次仓库激活的中位耗时 / P95 为 69.2 / 97.8 ms，回到首仓时 CPU 时间 17.58 秒、RSS 442.3 MiB。以上为同一台机器的有限样本。

全量回归覆盖 105 个包，应用层分三组，2,322 项顶层测试通过，59 项按条件跳过。图布局、历史表格、文件文档与原生阅读界面、诊断记录和相关应用层用例通过竞态检测。命令边界、路由、合同清单与 `go vet ./...` 通过。常规 QA 718 已移除测量代码，通过签名检查。在有 132 个标签的临时仓库通过辅助功能触发刷新，核对替换后的提交标题、文件名、Diff 和重启后的阅读目标。原有 QA 状态的 78 个文件已还原并校验。

## 折叠索引与大工作区内存

以 `90aa2d9` 为基线。仍使用五个本地 Git 仓库，允许加载完整历史。5 个历史页共 288,116 条提交，另有 5 个代码搜索和 10 个 Diff。按[同一操作流程](#大仓库回访与按行恢复分支图)反复切换仓库及分支范围，回到首仓时保留 20 个标签和 57 条访问。本轮未复测跨机 SSH。

### 内存归属

QA 707 加入临时测量代码，在各阶段同时读取 Go 指标及 macOS 的 `ps`、`footprint` 和 `vmmap -summary`。首仓观察点之前没有主动 GC。以下为单轮诊断，各列分别观测，口径有重叠，不能相加。Go 运行时占用取 `Sys - HeapReleased`，空闲页取 `HeapIdle - HeapReleased`。存活堆与当前已分配对象的区别见[运行时测量口径](#工作区堆增长与关闭后回收)。

| 观察点 | 主进程 RSS | 物理内存记账 | Go 运行时 | Go 空闲页 | IOSurface |
| --- | ---: | ---: | ---: | ---: | ---: |
| 切回首仓 | 507.7 MiB | 441 MB | 322 MiB | 80 MiB | 59 MB |
| 保持打开约 11 秒 | 503.7 MiB | 391 MB | 325 MiB | 55 MiB | 20 MB |
| 探针执行 GC 后 | 507.0 MiB | 417 MB | 322 MiB | 104 MiB | 40 MB |
| 探针执行 FreeOSMemory 后 | 505.1 MiB | 348 MB | 235 MiB | 17 MiB | 40 MB |

回到首仓时，Go 已分配对象约 202 MiB，其中最近一次标记的存活堆为 157 MiB。已用页内的空余空间约 23 MiB，另外约 17 MiB 来自堆外的 Go 运行时开销。图形缓冲在静置期间有变化，回收后仍有可复用的驻留页。两次主动回收只用于诊断。另一次 QA 709 在回到首仓时强制回收并采集堆剖面，存活堆 163 MiB。按直接分配函数统计，MyGo 的文本和场景包分别约 4.5 和 1.7 MiB。采样不包含系统字体、图形驱动等全部原生资源。保留原文字与渲染缓存策略。

### 隔离测试与真实 Git

- 随机有向无环图用独立集合算法对照每条提交，同时检查 `CanFold` 和 `Foldable`。覆盖窗口外的共同父节点、重复记录间的父提交顺序、额外子节点、标记回绕、无双亲合并的窗口和返回集合的独立性。堆策略测试覆盖跨档、阈值来回变化、空窗口、重开及显式运行时参数。
- `./scripts/go.sh test ./internal/graph -run '^$' -bench '^BenchmarkFoldIndex$' -benchmem -benchtime=500ms -count=3` 使用 65,536 条记录和 512 个合并。基线用原来的集合长度判定。三轮中位耗时 8.94 → 3.60 ms，累计分配 30,449,272 → 8,508,883 字节，分配次数 133,504 → 270。
- 对真实仓库的 78,228 行全部引用历史建立折叠索引，单次累计分配 36,578 → 9,261 KiB，分配次数 157,484 → 268。日期序和拓扑序均有 355 次双亲合并，70 个可折叠，涉及的隐藏提交数按合并累加为 5,268。逐合并排序隐藏 ID 后计算的摘要与基线一致。当前分支和两种全部引用顺序的展开、折叠共六组提交与图线几何校验值均保持一致。
- 五个仓库各取前 200 行、前一半和全部引用历史，在相同输入上逐个比较新旧算法的可折叠标志和隐藏 ID 集合。15 个窗口均一致。仅统计完整窗口，18,840 个双亲合并中有 9,072 个可折叠。五仓库的 HEAD、索引和打包引用文件共 15 处校验值保持一致。

### macOS 正常回收对照

固定 QA 包使用临时编译覆盖调用正式命令，各版本独立启动两次。切回首仓前均未主动回收，最后一个仓库关闭后仍沿用原有的一次空闲清理。两个候选采用相同的折叠索引，仅改变存活堆达到 128 MiB 后的增长目标。

| 指标 | QA 710 基线 | QA 711 大堆目标 55% | QA 712 大堆目标 45% |
| --- | ---: | ---: | ---: |
| 二十个标签 RSS，两次 | 431.7、424.4 MiB | 425.7、416.3 MiB | 391.4、407.3 MiB |
| 切换分支后回到首仓 RSS，两次 | 500.2、509.4 MiB | 471.8、453.9 MiB | 436.8、449.5 MiB |
| 回到首仓平均 RSS | 504.8 MiB | 462.9 MiB | 443.2 MiB |
| 此时平均物理内存记账 | 449 MB | 396 MB | 374 MB |
| 此时平均 Go 运行时占用 | 307 MiB | 282 MiB | 261 MiB |
| 此时平均 Go 空闲页 | 68 MiB | 54 MiB | 34.5 MiB |
| 截至此时平均累计分配 | 3,118 MiB | 2,832.5 MiB | 2,831 MiB |
| 平均 GC 次数 | 50 | 53.5 | 62.5 |
| 平均 GC CPU 时间 | 2.41 秒 | 3.01 秒 | 3.55 秒 |
| 平均主进程 CPU 时间 | 16.42 秒 | 16.94 秒 | 17.48 秒 |
| 46 次仓库激活中位耗时 / P95 | 72.2 / 104.1 ms | 69.3 / 107.3 ms | 69.1 / 118.1 ms |

选用 QA 712 的 45% 档。切换分支后平均 RSS 减少约 12.2%，平均物理内存记账减少约 16.7%。累计 CPU 时间增加约 6.5%，仓库激活 P95 增加约 14 ms。两轮样本不足以保证 RSS 上限或稳定的响应耗时。关闭全部仓库后约 10 秒，两轮原仓库和页面的弱引用都已失效，堆增长目标恢复为 100%。显式设置 `GOGC` 或 `GOMEMLIMIT` 时不启用应用调节。

另用双仓库、13 个标签执行 190 次操作，QA 712 结束时存活堆 80 MiB，增长目标仍为 75%，RSS 为 319.8 MiB。各采样点只出现默认档与 75% 档。常规 QA 713 已移除临时探针并通过签名验证。在含 132 个标签的临时仓库执行原生刷新，核对替换后的提交标题、文件名、Diff 内容与重启恢复。原有 QA 状态的 78 个文件已还原并核对。

全量回归覆盖 105 个包，应用层分三组，2,317 项顶层测试通过，59 项按条件跳过。图布局、历史窗口、历史表格及应用中的折叠、内存和仓库生命周期相关用例通过竞态检测。命令边界、路由、合同清单与 `go vet ./...` 均通过。

## 跨分支摘要与完整记录

以 `5a924d3` 为基线。只改变运行时的提交存储、流式解析和只读窗口复用，保留原有历史加载上限、分支缓存预算和 Go 回收策略。

### 隔离测试与解析基准

- 核对摘要与完整记录的 JSON 字段、顺序、空值、HTML 转义、工作区恢复及 CSV 导出。逐字段修改身份信息检查窗口比较，复制后改写父列表不得影响已发布页面。替身覆盖 SSH 超时前已返回部分记录、缩批重试、取消、截断、多行和乱序。完整性检查放在命令成功之后，避免把超时误判成缺行。
- 在 macOS arm64 上，`gitread.Commit` 数组每行从 144 降至 96 字节，完整记录另持有身份信息。这个数不含字符串、父列表及可选身份对象。用 `./scripts/go.sh test ./internal/gitread -run '^$' -bench '^BenchmarkFullHistoryStream$' -benchmem -benchtime=600ms -count=3` 对照解析 10,000 条完整记录，100 组重复身份。三次中位数的累计分配从 8,296,241 降至 6,616,202 字节，分配次数从 100,021 降至 70,434，耗时从 4.41 到 4.51 ms。该基准没有 Git 进程或 UI。

### 真实 Git 对照

- 临时合并仓库验证不同范围但相同顺序的只读窗口共用提交数组，新索引仍匹配本次查询和执行绑定。可写读取独立复制父列表。另覆盖只重叠部分提交、顺序改变、浅边界改变、丢失来源标记、添加和撤销替换引用。
- 五个既有本地仓库分别查询当前分支和全部引用，合计 220,674 与 288,116 行。重叠的 220,674 行在基线就已共享 ID、标题和非空父列表。新版本进一步让最终索引使用已核对的行内 ID，其中一个仓库的两个范围完全相同，57,263 行直接共用数组。另四个仓库独立排列。每仓立即重复两种查询共命中十次，缓存估算峰值仍为 124.04 MiB。关闭会话后条目清零。
- 同一仓库的日期序和拓扑序、展开与折叠共六组，提交摘要及图线几何校验值与[上一轮](#大仓库回访与按行恢复分支图)相同。另用 66,007 行完整分支历史按 Git 顺序逐条编码为 JSON，新旧版本的 SHA-256 一致。连同索引在回收后保留的 Go 堆增量从 48.95 降至约 40.5 MiB。测量在编码前完成。仓库的 HEAD、索引和打包引用文件摘要前后一致。

### macOS 原生对照

沿用[五仓库、二十个标签的操作流程](#大仓库回访与按行恢复分支图)，固定 QA 包临时加入测量代码，通过正式命令打开 5 个历史页、5 个搜索页和 10 个 Diff，反复切换仓库与分支范围后回到首仓。未重测跨机 SSH。

**回收后存活堆。** QA 702 与 704 各一次，每个采样点主动 GC。回到首仓时两版都保留 57 条访问和 6 份独立的导航提交数组。

| 观察点 | 基线 | 本次 |
| --- | ---: | ---: |
| 五个主历史页 | 156 MiB | 141 MiB |
| 二十个标签 | 180 MiB | 166 MiB |
| 切换分支后回到首仓 | 195 MiB | 163 MiB |
| 关闭十五个附加标签 | 185 MiB | 153 MiB |
| 关闭全部仓库 | 28 MiB | 28 MiB |

**正常回收。** 对照使用 QA 700、702 各一轮和 QA 704 两轮。在回到首仓前均未强制 GC。RSS 取自 `ps`，物理内存记账取自 `footprint`，两者分别观察。

| 观察点 | 基线两次 | 本次两次 |
| --- | ---: | ---: |
| 二十个标签 RSS | 458.7、449.7 MiB | 433.2、438.2 MiB |
| 切换分支后回到首仓 RSS | 523.6、516.6 MiB | 489.8、514.3 MiB |
| 回到首仓时物理内存记账 | 474、494 MB | 440、450 MB |

切换分支后平均 RSS 从 520.1 降至 502.1 MiB，物理内存记账平均从 484 降至 445 MB。中间版 QA 703 只压缩摘要和共享数组，回到首仓 RSS 为 527.3、528.9 MiB。存活堆的降幅不能直接套用到 RSS。QA 704 的 46 次仓库激活中位耗时 63.3 ms，P95 为 99.6 ms。关闭全部仓库约 10 秒后，两轮的原仓库和页面弱引用均已失效。双仓库、13 个标签、190 次操作用 QA 702、704 各跑一次，结束时 RSS 为 336.9、326.8 MiB。各轮样本有限。

全量回归覆盖 105 个包，2,315 项顶层测试通过，59 项按条件跳过。Git 读取、历史窗口、分支图、历史表格与应用相关路径通过竞态检测。随后补充完整记录的命令失败用例，先保留 Git 错误，再检查条数与顺序。重新运行 Git 读取和历史窗口两个包及应用相关用例的竞态检测，命令边界、命令路由、合同清单与 `go vet ./...` 也都通过。

普通 QA 705 和 706 已移除测量代码并通过签名验证。在有 132 个标签的临时仓库，通过辅助功能触发刷新，观察到替换后的提交标题、文件名和 Diff 内容，重启后仍显示相同目标。原有 QA 状态的 78 个文件已还原并逐一核对。

## 大仓库回访与按行恢复分支图

### 隔离测试

跨查询释放旧数组前，核对页面、已加载数、路径、提交 ID 和比较端点与原快照一致。同查询窗口和 SSH 仍可直接复用，空搜索结果也可以触发清理。检查释放前后的工作区导航快照、索引、历史光标与顶部偏移。后台仓库释放大型表格显示缓存后，原有行标识和命令令牌保持不变。活动仓库内切往非历史页面仍可复用符合预算的表格。

随机提交图与原布局逐边对照，包括折叠、浅边界、多父合并、经过同一车道的连续节点与汇入已有车道。另对跨越多个 32 行记录点的图逆序读取所有线段，检查来源、目标、颜色、坐标与出线索引。对外返回的行与父列表保持隔离。

额外的随机顺序测试暴露了参考实现对浅边界的遗漏。`8b52cb8` 与本次生产代码均比该参考实现多标出相同的 2,076 个浅边界。参考算法补入提交的 `Shallow` 标记后，将这项对照纳入 `TestCheckpointShuffledHistoryAndShallowBoundaries`，固定种子构造 250 张图，覆盖重复父节点、窗口外父节点和乱序访问，共核对 754,245 段线。

### 真实 Git

临时仓库通过 `git fast-import` 创建 2,100 条提交，每条修改两个文件。通过正式命令选择提交和第二个文件，记录顶部行与偏移，再搜索至只剩一个结果。旧访问释放提交数组。后退恢复 2,100 条提交、原光标、选择、文件和滚动位置。前进保留新查询的未提交草稿，再后退复用已打开页面。

以 `8b52cb8` 为基线。另在已有大仓库比较当前分支、全部引用日期序、全部引用拓扑序，分别展开和折叠前 20 个双亲合并。六组提交摘要与几何校验值一致，合计检查 9,787,592 段图线。以下为提交数组已就绪时的单次构图累计分配。

| 范围 | 展开，基线 → 本次 | 折叠，基线 → 本次 |
| --- | ---: | ---: |
| 当前分支，57,415 条 | 14,779 → 8,658 KiB | 41,262 → 35,222 KiB |
| 全部引用日期序，78,228 条 | 23,070 → 11,487 KiB | 60,567 → 49,028 KiB |
| 全部引用拓扑序，78,228 条 | 17,382 → 11,110 KiB | 54,026 → 47,748 KiB |

### macOS 原生对照

沿用[五仓库与二十个标签](#多仓库分支缓存与分支图)的流程。固定 QA 通过临时编译覆盖调用正式命令。5 个本地仓库完全加载，共 288,116 条提交。增加 5 个代码搜索和 10 个 Diff，切换仓库十次，再在各仓库反复切换当前分支和全部引用，最后回到首仓。本轮未复测跨机 SSH。

**对象持有关系。** QA 696 对照 QA 700，每个观察点等待 160 ms 后主动 GC。以下是回收后的存活 Go 堆。

| 观察点 | 基线 | 本次 |
| --- | ---: | ---: |
| 五个主历史页 | 198 MiB | 156 MiB |
| 二十个标签 | 223 MiB | 180 MiB |
| 切换分支后回到首仓 | 311 MiB | 195 MiB |
| 关闭十五个附加标签 | 301 MiB | 185 MiB |
| 关闭全部仓库 | 28 MiB | 28 MiB |

回到首仓时均保留 57 条访问。按首元素地址去重后，访问引用的独立提交数组由 13 份减至 6 份，合计行数从 627,953 降到 288,316。此项只统计导航记录持有的数组，不代表仓库的唯一提交数。中间版本 QA 697 在切回仓库时重建整张图，回到首仓存活堆为 198 MiB，但累计分配达 3,716 MiB。QA 700 仅按需恢复可见边，累计分配为 3,248 MiB，基线为 3,347 MiB。

**正常回收。** 基线 QA 696 和 699 各一次，QA 698 两次，在首仓观察点之前均未强制 GC。原生主进程 RSS 用 `ps` 测量，物理内存记账取 `footprint`，各自独立，不相加。

| 指标 | 基线 | 本次 |
| --- | ---: | ---: |
| 二十个标签时平均 RSS | 526.9 MiB | 454.4 MiB |
| 切换分支后回到首仓的两次 RSS | 658.4、640.2 MiB | 536.7、536.9 MiB |
| 回到首仓时平均 RSS | 649.3 MiB | 536.8 MiB |
| 回到首仓时平均物理内存记账 | 621 MB | 497.5 MB |
| 46 次仓库激活的中位耗时 / P95 | 63.8 / 116.1 ms | 59.2 / 82.6 ms |

最后收紧旧访问与快照的匹配条件并覆盖空结果路径。QA 700 追加一轮，回到首仓时 RSS 为 523.6 MiB，物理内存记账 474 MB，23 次激活的中位耗时 / P95 为 70.5 / 102.2 ms。三次优化后的测试在关闭全部仓库约 10 秒后，原仓库与页面的弱引用均已失效。双仓库、13 标签、190 次操作另各跑一轮，QA 699 → 698 结束时 RSS 为 408.6 → 338.8 MiB。操作耗时有波动，以上样本不能证明切换普遍提速。

全量回归覆盖 105 个包，应用层分三组，2,310 项顶层测试通过，59 项按条件跳过。加入乱序浅边界用例后再次运行整个图包测试及竞态检测。历史读取、表格、回访、工作树与恢复相关路径的专项竞态检测通过。命令边界、路由、合同清单和 `go vet ./...` 通过。常规 QA 701 已移除临时测量代码并通过签名验证。在含 132 个标签的临时仓库通过辅助功能触发刷新，核对替换后的提交标题、文件内容和重启后的阅读位置。原有 QA 状态的 78 个文件及五个大仓库的 HEAD、索引与打包引用通过前后校验。

## 工作区堆增长与关闭后回收

### 隔离验证和临时 Git 仓库

`TestDesktopHeap` 系列检查存活堆在 64 MiB 与 48 MiB 上下变化时仅在跨过阈值后调整目标，空工作区不会自行反复回收。模拟关闭后短时间内重开、任务未结束、未达到 128 MiB、消费请求后继续空闲、窗口退出，以及显式设置 `GOGC` 或 `GOMEMLIMIT`。另用临时 Git 仓库通过正式 `repo.close` 路径先关闭后台仓库，再关闭最后一个仓库。核对只有后者安排回收，有打开任务时保留等待中的请求。

### macOS 原生试验

Apple M2 Pro、Go 1.27.3。固定 QA 使用临时编译覆盖记录运行时指标，不改日常应用。主进程 RSS 用 `ps`，物理内存记账用 `footprint`，物理内存峰值用 `vmmap -summary`。Go 运行时占用取 `Sys - HeapReleased`。存活堆取 `/gc/heap/live:bytes`，对应最近一次完成标记的堆，和当前 `HeapAlloc` 口径不同。页内空余取 `HeapInuse - HeapAlloc`，只代表碎片的上界。空闲页取 `HeapIdle - HeapReleased`。系统与 Go 的口径有重叠，不能相加。

QA 692 在同一双仓库流程试跑固定增长目标。默认两次结束时 RSS 为 440.5、427.6 MiB。固定 80%、75%、70%、50% 各一次为 417.3、382.8、384.1、360.7 MiB，GC 次数依次为 75、82、94、122。单独把 Go 软限制设为 220 MiB 时为 364.7 MiB，但五仓库仅存活数据就可能超过 300 MiB。最终只在大工作区将增长目标调到 75%，保留启动和小工作区的默认目标。单次试跑仅用于选择候选值。

### 双仓库、13 个标签、190 次操作

QA 693 按「自动、默认、自动、默认」独立启动四次。默认组显式设置 `GOGC=100`，关闭应用调节。期间两组都没有额外触发 GC，结束时仓库仍开着。下表为各两轮均值，堆指标单次按 MiB 取整。

| 指标 | 默认 | 自动 |
| --- | ---: | ---: |
| 结束时主进程 RSS | 427.3 MiB | 399.5 MiB |
| 静置 6 秒后主进程 RSS | 428.8 MiB | 399.3 MiB |
| 静置 6 秒后物理内存记账 | 288 MB | 254.5 MB |
| 物理内存峰值 | 374.9 MB | 352.4 MB |
| 结束时 Go 运行时占用 | 252 MiB | 217 MiB |
| 最近一次标记的存活堆 | 104.5 MiB | 103.5 MiB |
| 已用页内空余 | 22.5 MiB | 21.5 MiB |
| 尚未交还的空闲页 | 60.5 MiB | 42 MiB |
| GC 次数 | 57 | 68 |
| GC CPU 时间 | 2.63 秒 | 2.82 秒 |
| 主进程总 CPU 时间 | 14.82 秒 | 14.77 秒 |

自动组结束时 RSS 为 392.2、406.7 MiB，默认组为 419.4、435.1 MiB。均值降低约 6.5%，单次仍可能超过 400 MiB。存活堆及页内空余变化很小，减少的主要是暂未回收的分配和空闲页。每组 110 次切回历史的中位耗时为 25.7 → 24.6 ms，P95 为 33.2 → 30.7 ms。24 次切换提交的中位耗时为 79.5 → 85.1 ms，6 次搜索 `fix` 为 142.4 → 154.1 ms。样本量和后台负载限制了耗时比较。

### 五仓库、20 个标签和关闭后空闲

沿用[五仓库与分支切换](#多仓库分支缓存与分支图)的 288,116 条提交和 20 次范围切换。QA 694 一组先默认后自动，另一组先自动后默认。每组均在同一个包内以显式 `GOGC=100` 作为对照。各观察点等待 160 ms 后记录，测量程序不主动回收。关闭最后一个仓库后再等 2 秒和 8 秒，累计约 10 秒。以下为两轮均值。

| 观察点 | 默认 | 自动 |
| --- | ---: | ---: |
| 切换分支后回到首仓，主进程 RSS | 702.0 MiB | 659.7 MiB |
| 此时 Go 运行时占用 | 580.5 MiB | 532.5 MiB |
| 此时物理内存记账 | 685 MB | 636 MB |
| 关闭后约 10 秒，主进程 RSS | 724.8 MiB | 623.9 MiB |
| 此时 Go 运行时占用 | 604 MiB | 118.5 MiB |
| 此时物理内存记账 | 674 MB | 233 MB |
| 此时每轮额外触发的 GC 次数 | 0 | 1 |

到达首仓观察点时，46 次仓库切换的中位耗时为 58.8 → 66.2 ms，P95 为 83.5 → 102.1 ms。进程累计 CPU 时间平均为 14.55 → 16.32 秒。先默认后自动的一组中，切换中位数为 57.9 → 71.3 ms，CPU 时间为 13.91 → 18.43 秒。倒序一组按同样的默认 → 自动口径分别为 62.1 → 59.6 ms、15.19 → 14.21 秒。两组方向不同，保留多仓库下回收更频繁可能增加 CPU 成本和切换延迟的风险。

自动组空闲后两轮的 `HeapAlloc` 为 31、36 MiB，仓库会话和页面弱引用均已清空。此时 `HeapReleased` 为 431、446 MiB，已交还的页仍可能计入 RSS。默认组这段时间没有新的 GC，弱引用仍可读，不能据此认定存在泄漏。另一次流程在最后一次关闭后约 190 ms 发起重开。原仓库恢复到 78,228 条提交，静置 10 秒后强制 GC 计数仍为 0，只有重开的会话和页面存活。上述大仓库均为本地 Git，本轮未复测跨机 SSH。

全量回归覆盖 105 个包，应用层分三组，2,307 项顶层测试通过，59 项按条件跳过。内存策略、外部监测、关闭仓库及重启相关路径的竞态检测通过。命令边界、路由、合同清单与 `go vet ./...` 通过。常规 QA 695 已移除临时探针并通过签名验证。用带 132 个标签的临时仓库通过辅助功能触发刷新，确认替换后的提交标题、文件内容与重启后恢复的选择。原 QA 状态的 78 个文件以及五个大仓库的 HEAD、索引、打包引用均通过前后校验。

## 原生切页分配与历史行索引

### 隔离验证

分别检查不可用来源、公共目录、工作树位置和关联页面的解析顺序。新登记的路径优先于会话回退。控件键和请求参数对照原编码，包含显式清空行号、空查询、布尔假值、转义字符、空集合及部分编码后失败。索引测试覆盖空输入、重复和非标准 ID、冲突探测回绕、哈希前缀相同但完整 ID 不同，以及折叠、错序和图替换后旧文档独立读取。

在 Apple M2 Pro 上用 `BenchmarkFrameCatalogReference`、`BenchmarkFrameHistoryToken` 和 `BenchmarkVisibleCommitIndex` 各跑三次，取中位数。前两项对照 `b0e999e`，第三项在同一个进程分别建表并逐行查找。行和输入字符串在开始计量前准备。

| 场景 | 每次累计分配，基线 → 本次 |
| --- | ---: |
| 2 个登记仓库，按会话解析引用 | 5,120 → 0 B |
| 100 个登记仓库，按会话解析引用 | 147,408 → 0 B |
| 历史页校验值，两个搜索记录各含 1,563 个引用 | 175,517 → 1,914 B |
| 78,228 个可见行的索引 | 3,495,042 → 1,048,576 B |

索引建表并查找全部行的耗时为 3.45 → 3.51 ms。较小的索引减少常驻数据，这个基准没有显示查找提速。

### 真实 Git 对照

同一仓库按当前分支、全部引用日期序、全部引用拓扑序，分别测展开和折叠前 20 个双亲合并。六组提交摘要与图形校验值均一致，合计检查 9,787,592 段图线。全部引用日期序的 78,228 行展开布局，单次构图累计分配从 25,459 降至 23,070 KiB，折叠从 62,956 降至 60,567 KiB。本轮未复测跨机 SSH。

### macOS 原生对照

固定 QA 687 使用临时编译覆盖记录 `footprint` 与 Go 分配采样。一次双仓库流程中，首次打开、增加标签、切换仓库、反复切页各阶段的 IOSurface 均为 59 MB，静置 6 秒后为 20 MB。最后 105 次切页期间，Go 分配采样中反复出现校验值编码、目录复制与原生控件构建。图形缓冲未随切页次数持续升高。保留现有渲染、辅助功能和 GC 策略。

另用 QA 689 装入 `b0e999e` 的生产代码，与 QA 690 各独立启动两次。执行同样的双仓库、13 标签、190 次操作。无额外堆剖析、手动 GC 或工作区编码。以下为两次平均值，RSS 是 `ps` 读取的 QA 主进程驻留内存，累计分配取 Go 的 `TotalAlloc` 增量，包含已经释放的内存。

| 指标 | 基线 | 本次 |
| --- | ---: | ---: |
| 全程 Go 累计分配 | 4,480 MiB | 3,467 MiB |
| 最后 35 轮切换 Todo、代码搜索和历史的累计分配 | 1,940 MiB | 1,347.5 MiB |
| 流程结束前的自动 GC 次数 | 71 | 57 |
| 结束时主进程 RSS | 439.7 MiB | 432.5 MiB |

全程累计分配减少 22.6%，最后 105 次切页减少 30.5%。结束时 RSS 分别为 444.2 → 433.0、435.2 → 432.0 MiB，平均降低 1.6%，仍高于 350–400 MiB 的目标。每版 110 次历史页切换的中位耗时为 24.1 → 24.2 ms，P95 为 32.7 → 37.4 ms。Todo 和代码搜索各切换 86 次，中位耗时分别为 12.3 → 12.0、22.1 → 23.1 ms。

静置 6 秒后基线 RSS 为 441.7、434.9 MiB，本次为 378.8、253.0 MiB。此时 `footprint` 的 Untagged 类别中，基线换出量均为 0，本次分别为 13、146 MB。总物理内存占用为 294、297 → 299、353 MB。另一次带堆剖析的 QA 690 流程在静置后记录到 439.5 MiB RSS。静置时系统回收和换出差异很大，这几组记录无法证明物理内存占用下降。

QA 690 另做一次[五仓库、20 个标签的压力流程](#多仓库分支缓存与分支图)。与上轮同样的主动 GC 观察点比较，五个主历史页的存活堆为 205 → 198 MiB，打开 20 个标签为 230 → 223 MiB，各仓库都切过分支再回到首仓为 318 → 312 MiB。此时 RSS 为 701.2 MiB，在上轮两次采样区间内。关闭全部仓库后，存活会话和页面均为零。

全量回归覆盖 105 个包，应用层分三组，2,303 项顶层测试通过，59 项按条件跳过。索引碰撞与重复 ID 测试另重复 100 次。图、历史读取、表格、仓库目录及相关应用路径的竞态检测通过。命令边界、路由、合同清单及 `go vet ./...` 通过。常规 QA 691 已移除测量代码并通过签名检查。在含 132 个标签的临时仓库通过辅助功能触发刷新，确认替换后的标题和文件内容，重启后回到同一提交与文件。原有 QA 状态的 78 个文件和五个大仓库的 HEAD、索引、打包引用均通过前后校验。

## 多仓库分支缓存与分支图

### 隔离验证

按会话最多两份、整个应用估算 128 MiB 验证两级淘汰。覆盖一次移除多份、超大结果不挤掉旧条目、同一仓库实例在不同会话间隔离、命中后调整使用顺序、关闭与迟到写入并发。分支图测试核对折叠后每个可见行对应的原始提交。可修改的表格输入和独立读取结果分别改写提交内容与父列表，均不能影响已发布的页面。

### 真实 Git 对照

在同一个本地仓库按当前分支、全部引用的日期序和全部引用的拓扑序各读一次。每种顺序分别展开、折叠前 20 个双亲合并，比较 `4f61022` 和本次实现。六组的提交摘要、节点和合计 9,787,592 段图线的校验值一致。下表取单次构图的 Go 累计分配增量，提交数组已在计量前读入。

| 范围 | 输入提交数 | 展开，基线 → 本次 | 折叠，基线 → 本次 |
| --- | ---: | ---: | ---: |
| 当前分支 | 57,415 | 24,634 → 17,189 KiB | 50,345 → 42,905 KiB |
| 全部引用，日期序 | 78,228 | 35,851 → 25,459 KiB | 73,324 → 62,956 KiB |
| 全部引用，拓扑序 | 78,228 | 30,163 → 19,771 KiB | 66,783 → 56,415 KiB |

在临时 Git 仓库另测查询缓存。命中时沿用新请求的执行配置，只读请求复用提交和图行，折叠判断表彼此独立。可修改的请求仍获得副本。更改 Git 输出编码或新建分支后，旧结果失效。

另用下述五个本地大仓库直接调用 `BranchWindows.First` 与 `PendingWindow.Complete`，按当前分支和全部引用交替读取两轮。各仓库内的第二轮合计 10 次全部命中。所有仓库读完后，再按原查询检查缓存，最早五份已淘汰，最近五份仍在。预算估算最高 124.04 MiB，结束时 117.03 MiB，关闭全部句柄后条目为零。这个单独的读取测试记录缓存行为，未给原生窗口计时归因。

### macOS 原生对照

固定 QA 包用临时编译覆盖调用正式命令。沿用[五仓库与二十个标签的流程](#多仓库与重复切换)，共 288,116 条提交，`AutoHistoryLimit=-1`。切换仓库十次后，在每个仓库按「仅当前分支、全部引用」各切两轮，共 20 次范围切换，回到第一个仓库再关闭标签和仓库。每个观察点等待 160 ms 后主动执行一次 GC，RSS 取 `ps` 读到的 QA 主进程驻留内存。基线 QA 681、684 与本次 QA 683、685 交替测试。

两次的存活堆读数相同，RSS 取两次平均。

| 观察点 | 存活 Go 堆，基线 → 本次 | 主进程 RSS，基线 → 本次 |
| --- | ---: | ---: |
| 五个主历史页 | 242 → 205 MiB | 511.8 → 456.4 MiB |
| 二十个标签 | 267 → 230 MiB | 639.1 → 596.0 MiB |
| 切换范围后回到首仓 | 459 → 318 MiB | 931.4 → 706.8 MiB |
| 刚关闭全部仓库 | 28 → 28 MiB | 932.0 → 705.7 MiB |

回到首仓时存活堆降低 30.7%，RSS 平均降低 24.1%。两组 RSS 分别为 923.4 → 714.8、939.3 → 698.8 MiB。同期 `footprint` 为 612 → 539、651 → 497 MB。中间版本 QA 682 只改为图行引用页面提交、限制全应用缓存时，回到首仓的存活堆为 368 MiB。让只读页面和查询缓存共用同一批记录后又减少约 50 MiB。四次完整对照在关闭后均未发现存活的仓库会话或页面，RSS 的回落晚于对象释放。

每次流程中 23 次仓库激活的中位耗时为 54.1 → 58.6、57.5 → 59.2 ms。10 次切到当前分支的中位耗时为 252 → 251、228.9 → 299.3 ms，10 次切到全部引用为 215.7 → 227.1、213.1 → 257.1 ms。样本较少，后一组范围切换偏慢。全局淘汰可能使再次查询需要重读，切回已打开页面仍使用原来的历史和布局。

**双仓库、13 个标签、190 次操作。** 此流程不主动触发 GC。QA 684 两次结束时 RSS 为 472.5、467.5 MiB，QA 683 为 437.5、437.7 MiB，平均从 470.0 降至 437.6 MiB。静置 6 秒后分别平均 467.6、436.7 MiB。结束时自动 GC 次数从 62、63 增至 70、71。每版合计 110 次历史页切换，中位耗时均为 26.3 ms，P95 从 34.7 增至 65.5 ms。QA 685 追加一轮结束时为 438.8 MiB，55 次历史页切换中位耗时 24.7 ms，P95 为 32.5 ms。慢操作有波动，未达到 350–400 MiB 的 RSS 目标。产品的 GC 策略保持原样。本轮未复测跨机 SSH。

全量回归覆盖 105 个包，应用层分三组运行。2,297 项顶层测试通过，59 项按条件跳过。分支图、历史读取、表格和应用相关路径的专项竞态检测通过。命令边界、路由、合同清单和 `go vet ./...` 通过。常规 QA 686 已移除临时测量代码并通过签名校验。在带 132 个标签的临时仓库中通过辅助功能触发刷新，核对替换后的提交标题与 Diff，重启恢复到同一提交与文件。原有 QA 状态的 78 个文件和五个大仓库的 HEAD、索引及打包引用均与测试前一致。

## 多仓库与重复切换

### 隔离测试

先在改动前复现两处问题。窗口失焦后，移除仓库的两种安装路径都保留了旧监测对象。分批补齐时只改写当前访问，同页此前相同的列表仍独立占用内存。回归测试验证失焦时移除仓库会取消仍在进行的检查，保留实例时不会误取消。另测 150 次交替写入摘要和完整记录、不同内容不能合并、首屏补齐保留原光标和各自阅读位置，以及快速跳转的直接关闭、协调关闭和重启恢复。

### 真实 Git 与原生压力测试

固定 QA 676 以 `bcc1842` 为基线。通过临时编译覆盖在原生窗口中调用正式命令，等上一次命令与相关读取完成再继续。各阶段等待 160 ms 后主动执行一次 GC，读取存活堆和弱引用。RSS 用 `ps` 采样 QA 主进程，包含系统可回收的驻留页。每个场景各运行一次，结果只代表这批仓库和操作。最后一次关闭后静置 60 秒，再主动回收两次检查持有关系。产品没有测量探针或强制 GC。

**反复切换分支和搜索。** 在含 11,859 条提交的本地仓库中，依次执行仅当前分支、全部引用、提交信息搜索 `fix`、搜索 `test`、清空搜索。前两项使用 `history.scope`，后三项使用 `history.search`，重复 100 轮。每轮最后均回到全部引用。QA 677 的独立短流程确认，同样长度的完整记录与摘要交替出现，每次都错过了可以共享的旧数组。QA 678 使用改进的窗口复用与关闭逻辑复测。

| 指标 | 基线 | 本次 |
| --- | ---: | ---: |
| 第 100 次切换后存活 Go 堆 | 191 MiB | 37 MiB |
| 第 500 次切换后存活 Go 堆 | 195 MiB | 41 MiB |
| 同一观察点的 100 条访问所引用的独立数组 | 43 | 5 |
| 独立数组合计提交行数 | 488,013 | 37,371 |
| 第 500 次切换后 RSS | 565.4 MiB | 248.0 MiB |
| 关闭后静置一分钟再回收的存活 Go 堆 | 190 MiB | 20 MiB |
| 此时 RSS | 491.5 MiB | 169.9 MiB |
| 此时存活的仓库会话与页面 | 各 1 个 | 均为 0 |

基线在约 100 次切换后趋于稳定。优化减少了在访问上限内同时保留的重复数据。第 500 次切换时 RSS 降低 56.1%，存活堆降低约 79%。这段时间的 Go 累计分配仍约 21.3 GiB，GC 次数从 176 增到 595，含相同的采样回收。五项命令的完成时间中位数依次为 283 → 275、241 → 236、314 → 311、308 → 296、179 → 183 ms。清空搜索略慢，`fix` 的 P95 为 395 → 419 ms。

**五仓库与二十个标签。** 五个本地仓库合计 288,116 条提交。QA 将 `AutoHistoryLimit` 设为 -1，确保载入包括超过十万条提交的完整历史。每个仓库打开历史、一个代码搜索、两个不同提交的 Diff，共 20 个标签。切换仓库 10 次，通过 `page.close` 关闭主历史以外的标签，再逐个执行 `repo.close`。

QA 676 和 679 的阶段数据如下。Go 堆取采样回收后的数值。最后一行的弱引用检查显示，原来仍有一个仓库会话和它的主历史页存活，本次已全部释放。

| 观察点 | Go 存活堆，基线 → 本次 | 主进程 RSS，基线 → 本次 |
| --- | ---: | ---: |
| 五个主历史页 | 242 → 242 MiB | 490.7 → 515.5 MiB |
| 二十个标签 | 267 → 267 MiB | 653.3 → 673.1 MiB |
| 关闭十五个附加标签 | 253 → 253 MiB | 659.2 → 673.4 MiB |
| 刚关闭全部仓库 | 81 → 23 MiB | 659.7 → 673.6 MiB |
| 静置一分钟后 | 80 → 21 MiB | 606.4 → 272.3 MiB |

刚关闭时应用已释放仓库对象，RSS 的下降有延迟。静置后 `footprint` 报告的物理内存占用为 244 → 152 MB。RSS 受系统回收和共享映射影响，这一组变化不能等同于独占内存降幅。打开五个仓库时的存活堆没有降低。

**原有双仓库流程。** QA 679 另跑一次 13 标签、190 次操作，期间不主动回收。流程结束时 RSS 为 455.5 MiB，静置 6 秒后为 457.8 MiB，物理内存占用为 311 MB。与上一轮结束时的平均 RSS 455.8 MiB 接近，未达到 350–400 MiB 的 RSS 目标。保留默认 GC 策略、原有的访问记录和缓存容量。本轮未测跨机 SSH。

全量回归覆盖 105 个包，应用层分三组运行，2,293 项顶层测试通过，59 项按条件跳过。常规 QA 680 已移除测量代码并通过签名检查。带 132 个标签的临时仓库通过辅助功能触发刷新，替换提交的标题和文件内容均可见，重启恢复到同一提交与文件。原有 QA 状态的 78 个文件与五个大型仓库的 HEAD、索引和打包引用校验一致。专项竞态检测、命令边界、路由、合同清单和 `go vet ./...` 通过。

## 大仓库常驻内存

### 隔离验证

随机图逐边对照原始布局，另测同列的连续提交、汇合到既有列、单次合并 300 个父提交、窗口边界和折叠。表格测试验证替换图后新旧行与索引独立、读出的父列表不影响原图、折叠与错序时高亮仍按完整提交关系计算。模拟 SSH 流在读出 600 条后超时，缩小批次重试，确认旧前缀全部被覆盖。另测乱序、多读、截断、首屏预读记录释放，以及重复、超长和非 UTF-8 作者名。

Apple M2 Pro、Go 1.27.3，每项运行三次，每次 600 ms，取中位数。两个基准均为 16,384 条提交。

| 构图基准 | 每次累计分配 | 每次耗时 | 分配次数 |
| --- | ---: | ---: | ---: |
| `BenchmarkLongParallelHistoryLayout`，主线连续，旁边有长期未合入的分支 | 12.91 → 6.53 MB | 4.87 → 2.00 ms | 16,523 → 234 |
| `BenchmarkWideHistoryLayout`，24 个分支轮流前进 | 9.52 → 9.65 MB | 3.56 → 3.37 ms | 16,521 → 16,520 |

连续提交可共用相邻行的车道数组。频繁换列时很少能共用，图行多出的字段使第二项累计分配略升。

### 真实 Git 对照

同一大型本地仓库按当前分支日期顺序、全部引用日期顺序和全部引用拓扑顺序生成历史，分别测试展开和请求折叠前 20 个双父合并。与 `936ea96` 比较，提交摘要字节的 SHA-256 前缀和图布局摘要一致。布局摘要覆盖行序、节点列、颜色、折叠数、边界以及 9,787,592 条图线的坐标、颜色键和两端提交。全部引用日期顺序的 78,228 行展开图，构图分配从约 46.6 降到 35.0 MiB。真实跨机 SSH 未在本轮重测。

### macOS 原生对照

各独立启动两次，沿用[双仓库、13 标签的 190 次操作](#历史列表与导航内存)。固定 QA 668 测本轮实现，669 通过临时编译覆盖加载 `936ea96` 的生产代码。两组均使用默认 GC 策略，运行期间没有手动回收，结束后静置 6 秒。RSS 通过 `ps` 读取主进程，物理内存占用通过 `footprint` 读取，峰值取 `vmmap -summary`。各项统计口径不同，不能直接相加。仅在完成上述测量后调用一次 `debug.FreeOSMemory` 估算回收后仍存活的 Go 堆。

下表为两次的算术平均数。Go 堆的原始采样按 MiB 取整，物理内存占用和峰值沿用系统工具输出的单位。

| 指标 | 基线 | 本次 |
| --- | ---: | ---: |
| 双仓库、13 标签时 RSS | 524.2 MiB | 437.9 MiB |
| 再轮换 35 组后 RSS | 566.1 MiB | 455.8 MiB |
| 静置 6 秒后 RSS | 562.4 MiB | 447.4 MiB |
| 静置 6 秒后 macOS 物理内存占用 | 377 MB | 314.5 MB |
| macOS 物理内存占用峰值 | 479.8 MB | 402.3 MB |
| 额外回收后的存活 Go 堆 | 170 MiB | 121.5 MiB |
| 全程 Go 累计分配 | 5,149 MiB | 4,568 MiB |
| 结束前 GC 次数 | 58.5 | 63 |

静置后的 RSS 下降 20.4%，物理内存占用下降 16.6%，额外回收后的存活堆下降 28.5%。两组均未更改字体和图形设置。基线堆采样中 `graph.Build` 和图行复制占用明显，字体和图集在 Go 堆中的占比较小，原生字体缓存无法单独精确计量。中间版本 QA 667 曾用 `GOGC=65` 复测，流程内 GC 次数从 59 增到 98，产品沿用默认策略，没有添加强制回收。

两轮合计 110 次切回历史，中位数 23.9 → 23.4 ms，P95 为 38.9 → 35.4 ms。切换 Todo 的中位数 11.9 → 10.3 ms，代码搜索为 21.8 → 22.1 ms。长流程中，每个版本只有两次启动样本，完整就绪时间为 2.01 → 2.46 秒，因此又单独复测启动。

全量回归结束后，用同一个 78,228 条提交的本地仓库，按基线、本次、本次、基线顺序构建 QA 671–674，每组启动四次。每次都使用空白 QA 状态，保留系统文件缓存。计时从进程启动到可操作的历史列表挂载，以及到历史与详情等任务全部就绪。每次重新构建后第一次启动都慢于同组后续启动。下表取中位数，未复现稳定的启动变慢。

| 启动样本 | 首屏可用 | 完整就绪 |
| --- | ---: | ---: |
| 每版全部 8 次 | 683 → 623 ms | 1,594 → 1,474 ms |
| 每版去掉每组首次后的 6 次 | 635 → 623 ms | 1,522 → 1,465 ms |

常规 QA 675 已校验签名并确认移除临时测量代码。使用带 132 个标签的临时 Git 仓库，通过辅助功能触发刷新，核对替换提交的标题和文件内容，重启恢复到同一提交和文件。原有 QA 状态 78 个文件逐一校验一致。大型仓库的 HEAD、索引与打包引用未变。

全量回归覆盖 105 个包，应用测试分三组执行，2,289 项顶层测试通过，59 项按条件跳过。构图、历史读取与视图，以及应用层的摘要、选择、旧快照、比较和高亮专项竞态检测通过。命令边界、路由、合同清单和 `go vet ./...` 通过。

## 操作历史与工作区保存

### 隔离验证

以 `c4f1f27` 为基线，在同一台 Apple M2 Pro、Go 1.27.3 上对两端各跑三次，每项 800 ms，取中位数。下表的分配量是每次调用累计申请的字节数。

| 基准 | 分配量，基线 → 本次 | 耗时，基线 → 本次 |
| --- | ---: | ---: |
| `BenchmarkHistoryUpdateQueued`，150 条记录各含前后约 4 KiB 状态，只更新一条并替换待写项 | 1,515,959 → 14,286 B | 158.9 → 12.0 µs |
| `BenchmarkWorkspaceSnapshotLargeTrail`，75 条访问记录，每次查询含 1,500 个提交 ID | 19,760,072 → 7,480,268 B | 5.91 → 5.32 ms |

首项在持锁状态测量生成待写版本的成本，不计后台写盘耗时。后者先生成一次快照，计时覆盖后续完整捕获和编码。测试逐字节核对旧编码与新输出，覆盖 HTML 字符、空记录、连续更新、清空、缓冲区增长及编码失败。另测过期记录释放、损坏文件保护、重启时中断状态、父子收据归属、提交后修改原数据、队列合并和同步保存顺序。

单独运行 `BenchmarkUIStateTokenPages`，每组两次各 500 ms。8 个标签的命令状态检查平均分配 814 → 338 KB，耗时 0.67 → 0.58 ms。64 个标签为 3.60 → 1.14 MB 和 2.70 → 2.40 ms。逐项核对新旧 JSON 摘要，覆盖完整和内部状态、空值、转义、编码中断。后台页末尾变化、同数量选中项替换、过期命令拒绝、公开查询返回值隔离均有专项测试。

### 真实 Git 与 macOS 原生对照

固定 QA 659 为基线，663 为最终实现。两组各独立启动两次，在同样的两个本地仓库执行[历史列表与导航内存](#历史列表与导航内存)中的 190 次操作。首仓 78,228 条提交、1,563 个引用。取两次平均数，五个观察点均主动执行 GC，并额外编码一次工作区。下表的累计分配取 `runtime.MemStats.TotalAlloc`，包括已回收的空间。RSS 使用 macOS `ps` 采样主进程，不包括 Git 子进程。

| 指标 | 基线 | 本次 |
| --- | ---: | ---: |
| 全程 Go 累计分配 | 9,178.5 MiB | 5,176 MiB |
| 双仓库、13 个标签后再轮换 35 组的增量 | 4,551 MiB | 1,934 MiB |
| 全程 GC 次数，含主动回收 | 93.5 | 62 |
| 结束时 GC 后仍在用的 Go 堆 | 170.0 MiB | 170.6 MiB |
| 结束时进程 RSS | 599.9 MiB | 581.2 MiB |

工作区各阶段的字节数一致，双仓库阶段为 6,095,441 字节，结束时为 4,709,219 字节。按分配采样估算，工作区捕获与编码调用栈累计约 1,126 → 299 MiB，界面状态观测约 2,147 → 817 MiB。全程累计分配减少 43.6%，最后 35 组轮换减少 57.5%。结束时 RSS 平均减少 3.1%，回收后的存活堆略增。

只处理操作历史与工作区的中间版本 QA 660 全程分配为 6,542.5 MiB，切回历史的中位耗时为 27.5 ms。加入界面状态摘要优化后，两轮共 110 次切回历史，基线与最终版中位数为 24.0 → 25.1 ms，P95 为 36.0 → 33.9 ms。Todo 切换中位数均为 12.4 ms，代码搜索切换为 21.6 → 23.5 ms。不同页面和统计量变化方向不一，不能据此断言切页普遍提速。

关闭主动 GC、额外快照编码和堆剖析之后，另做一次原生对照。QA 662 通过临时编译覆盖加载 `c4f1f27` 的实现，664 使用最终实现。全程累计分配 8,879 → 5,158 MiB，GC 87 → 59 次，结束时 RSS 为 595.2 → 564.7 MiB，静置 6 秒为 592.3 → 562.3 MiB。切回历史的中位数为 22.2 → 25.1 ms，P95 为 31.8 → 33.9 ms。原生时间包含窗口调度，样本有限。两仓库的 HEAD、索引与打包引用校验一致。

常规 QA 665 通过签名及测量代码移除检查。在带有 132 个标签的临时 Git 仓库中，辅助功能触发刷新后能看到替换提交的标题和文件内容，退出重启恢复到同一提交和文件。原有 QA 状态的 78 个文件逐一校验一致。

全量回归覆盖 105 个包，应用测试分三组运行，2,284 项顶层测试通过，59 项按条件跳过。操作历史、会话存储及应用层的工作区、检查点与收据测试通过竞态检测。并发合并、队列所有权、晚到通知、逐出、清空和失败保护在竞态检测下打乱顺序再跑 20 次，全部通过。命令边界、路由、合同清单与 `go vet ./...` 通过。

## 历史列表与导航内存

### 隔离和真实 Git 验证

MyGo Tester 在表格替换行集合后调用旧菜单，修复前会查到新菜单。修复后旧回调失效，新列表仍使用新键。卸载时释放原生列表、选择、快照和命令客户端，重新挂载能读到当前行。导航测试覆盖同页相同列表共享、跨页隔离、同一提交 ID 对应不同内容、选择和阅读位置独立。逐字段测试包括摘要来源、父列表和浅边界。

在同一真实仓库中按固定顺序对比 `1d7b4d3` 和本次图布局。当前分支 57,415 条、全部引用 78,228 条，分别展开和请求折叠前 20 个双父合并。逐行对节点、列、边界、颜色、折叠计数及全部边的坐标和身份计算摘要，四组结果完全一致，共覆盖 7,932,673 条线段。Git 元数据复核一致。

按基线、本次、本次、基线交替执行 `BenchmarkWideHistoryLayout`，每组两次。16,384 条提交、24 条并行分支的构图耗时中位数 4.38 → 3.64 ms，单次分配 12.61 → 9.52 MB，分配次数均为 16,521。另用临时基准模拟 100 条访问记录，逐项核对两份独立分配、内容相同的 80,000 条提交并更新旧记录的引用。三次中位数 1.66 ms，已经共用数组时约 11 ns，两条路径均无新增堆分配。

### macOS 原生对照

固定 QA 649 为基线，655 为本次改动。两组各独立启动两次，使用相同的临时编译覆盖，执行 190 次操作。首仓有 78,228 条提交、1,563 个引用。先切换提交和文件，创建 Todo 与代码搜索，交替切换标签、分支和搜索条件。再增加 10 个 Todo 标签，打开第二个仓库，返回首仓，继续轮换 Todo、代码搜索和历史 35 组。

下表为两个样本的算术平均值，单位 MiB。Go 堆取各阶段主动 GC 后的 `HeapAlloc`。RSS 用 macOS `ps` 读取 QA 主进程的常驻集，包含 Go、窗口与图形等内存，不包括 Git 子进程。两种口径有重叠，不可相加。测试用的主动回收和采样均未加入生产逻辑。

| 观察点 | Go 堆，基线 → 本次 | 进程 RSS，基线 → 本次 |
| --- | ---: | ---: |
| 首仓打开 | 141 → 123 | 311 → 296 |
| 3 个标签，完成分支和搜索切换 | 336 → 169 | 752 → 534 |
| 首仓 9 个标签 | 353 → 174 | 773 → 535 |
| 双仓库，首仓 13 个标签 | 426 → 211 | 854 → 538 |
| 再轮换 35 组后 | 328 → 172 | 1,016 → 594 |

临时弱引用探针显示，长流程结束时仍存活的大列表显示快照由 4–5 份降到 1 份。双仓库阶段共有 78 条访问记录，引用的独立提交数组由 18 份降到 6 份，累计行数从 665,099 降至 191,989。两个版本的该阶段工作区快照均为 6,095,441 字节。切回历史的 110 次操作中，完成时间中位数 26.1 → 25.1 ms，P95 为 39.2 → 34.5 ms。

再用 QA 656 与 657 各跑一次同样的长流程，不做主动 GC、额外快照编码或堆剖析。基线以编译覆盖加载 `1d7b4d3` 的原实现。双仓库阶段主进程 RSS 为 832.5 → 545.1 MiB，流程结束为 1,025.7 → 607.0 MiB，静置 6 秒后为 1,024.9 → 608.9 MiB。该组与回归测试同时运行，只用来复核趋势。RSS 随堆分配、系统回收和原生组件变化，不能据此推算其他仓库的占用上限。

常规 QA 658 无测量探针，签名校验通过。原生刷新后显示替换提交的标题与新增文件内容，退出重开恢复同一提交与文件。原 QA 状态的 78 个文件逐一校验一致。全量回归覆盖 105 个包，2,278 项顶层测试通过，59 项按条件跳过。专项竞态检测、命令边界与路由、合同清单和 `go vet` 通过。

## 首次切分支与分支图内存

### 隔离与真实 Git

- 以冻结的图布局算法为对照，固定随机种子生成 80 组含交叉、汇合和多父提交的图。各取 70 行和 180 行两种窗口，分别折叠和展开。逐行比较节点、列、边界、隐藏数量及每条边的列、纵向起止、颜色键和来源、目标 ID。
- 另将基线和本次构图代码分别用于同一个真实仓库。当前分支 57,415 条、全部引用 78,228 条，分别展开和请求折叠前 20 个双父合并。按行对提交 ID、颜色、列号、隐藏数、边界和每条边的全部输出计算 SHA-256，4 组摘要完全一致，共覆盖 7,932,673 条线段。仓库 HEAD、索引和打包引用未变。
- 在 2,100 条真实提交的临时仓库中，从首次打开跨过启动 Git 校验，再切换到 2,090 条的子分支。跟踪 `git log --no-walk` 的摘要输入，原先补全会重复发送 2,090 个 ID。修复后不再发送已知 ID，保留深层光标切回主分支只补 10 条。仍验证首批 200 条、滚动锚点、过期读取取消和单次撤销。
- 校验 Git 实际探测结果。相同程序完成启动验证或后台重新发现同一仓库时可以复用已验证的摘要。更换执行程序、版本、端点、工作树或公共目录时拒绝跨配置复用。临时改变输出编码、父关系和替换引用，再逐项恢复，检查同一 ID 下的正文标题和父提交。完整分支窗口也随 Git 配置变化失效。
- `BenchmarkWideHistoryLayout` 使用 16,384 条提交和 24 条并行分支，按基线、本次、本次、基线顺序交替运行，每组两次。各版本四次样本的中位数为 10.35 → 4.43 ms，单次分配 38.48 → 12.61 MB，分配次数 16,480 → 16,521。MB 使用十进制。
- 全量 Go 回归覆盖 105 个包，2,275 项顶层用例通过，59 项按条件跳过。分支、摘要、图布局、跨页切换和取消的专项竞态检测通过。命令边界、命令路由、合同清单与 `go vet` 通过。

### macOS 大仓库

macOS arm64，M2 Pro，Go 1.27.3。本地仓库 78,228 条提交、1,563 个引用。对照为 `8da52d8` 的 QA 641，本次为 QA 647，使用相同的临时编译覆盖记录原生视图、命令完成与 Go 堆。每组启动 3 次，每次执行切提交、切文件、创建 Todo 与代码搜索、切回历史，再往返切换分支范围 3 轮。首批时间截至新范围可选，完成时间截至相关任务结束且新窗口已挂载。单位为毫秒，按同类操作取中位数。

| 操作 | 每组次数 | 首批可选，基线 → 本次 | 全部完成，基线 → 本次 |
| --- | ---: | ---: | ---: |
| 首次只看当前分支 | 3 | 206 → 191 | 996 → 344 |
| 首次恢复全部引用 | 3 | 249 → 239 | 1,218 → 609 |
| 再次只看当前分支 | 6 | 48 → 58 | 145 → 131 |
| 再次恢复全部引用 | 6 | 46 → 62 | 192 → 156 |

两种范围的 9 次完成时间 P95 分别为 1,093 → 371 ms、1,384 → 616 ms。按样本序号上取整，这里 P95 等于最大值。已缓存窗口的首批可选时间增加约 10–16 ms，完整交付更快。三次启动的完整加载中位数 1,563 → 1,436 ms，最大值 1,817 → 2,412 ms。启动耗时波动较大，未确认有稳定提速。

用临时探针分别检查启动后立即切分支与先切换标签再操作。初版只核对当前仓库对象，后台元数据刷新后会丢失原绑定证明，导致首次切换重读 57,415 条。最终由索引记录原探测路径与版本，再核对当前仓库和新执行配置。单独的命令层计时不能覆盖这一启动时序。

下表取强制 GC 后的 `runtime.MemStats.HeapAlloc`，单位 MiB。前两行各取 3 次的中位数，后两行各为一次长流程的观测。数据仅表示当时仍在使用的 Go 堆，进程总内存还包括原生窗口、图形资源及其他分配。

| 场景 | 基线 | 本次 | 降幅 |
| --- | ---: | ---: | ---: |
| 首仓历史打开完成 | 276.0 | 141.0 | 48.9% |
| 3 个标签，完成分支和搜索切换 | 630.4 | 335.2 | 46.8% |
| 2 个仓库，首仓 13 个标签 | 730.3 | 415.5 | 43.1% |
| 再轮换 Todo、代码搜索和历史 35 组 | 610.4 | 339.6 | 44.4% |

双仓库阶段的 Go 堆采样中，`graph.Build` 直接分配且仍存活的内存估算从 416 MiB 降至 114 MiB。临时探针仅用于上述测量。常规构建脚本生成的 QA 648 已检查签名和探针移除情况，原生窗口通过辅助功能执行刷新，核对替换提交后的标题、文件内容及退出重启恢复。原 QA 状态的 78 个文件校验一致。

## 分批历史与跨机读取

### 交付顺序与隔离回归

在大仓库原生窗口中，切分支后先显示 200 条，首个文件加载成功，后续历史却被取消。真实临时 Git 仓库的 `TestHistoryLoadAfterChangedDisplayedRevision` 固定回调顺序，先交付另一提交的详情，再交付下一批历史。修复前窗口停在 2 条，修复后补齐 3 条并保留新文件。直接使用 `66ecc55` 跨机打开时也遇到过取消。以下性能对照均在基线中保留这一修复，取消的样本不计时。

Git 读取替身验证元数据三项并行、全部结束后交付、通道受限时串行重读、Git 错误和取消不重试。摘要测试验证较短的尾批不会增加下一批大小，超时按相同 ID 范围缩批，独立请求重新起算。导航测试检查前进记录被截断或超过 100 条后，底层数组不再引用丢弃的页面、历史和保存状态。工作区 v2 编码在空值、完整值和特殊字符下保持逐字节一致。

真实临时仓库配合本地 SSH 进程替身，核对两种适配器的重命名、制表符、换行文件名、二进制、缺末尾换行、旧侧与新侧内容及两侧大小限制。注入不支持批量元数据、拒绝补丁通道和普通 Git 错误，分别验证单项读取、一次串行重试和直接失败。4,301 条历史、每次 SSH 调用增加 35 ms 的夹具中，各切换 4 次，选提交中位数 949 → 581 ms，切文件 560 → 284 ms。

### 真实跨机 SSH

使用本机 PostgreSQL 的 master 和发布标签建立临时副本。主分支可达 66,007 条，包含标签后共 106,819 条、702 个引用。为测完整加载，仅在测试实例将自动上限设为 150,000，首批仍为 200。通过应用命令执行仓库打开、选提交、切文件和刷新，核对列表总数、完整详情、选中文件、Diff，以及正文与本地 Git 的字节一致性。远端工作区干净，HEAD、索引和打包引用校验值一致，已清理副本与传输包。

每轮先单独执行仓库发现，再复用连接打开。计时覆盖命令交付，不含原生窗口绘制。每轮在五个不同提交各选一次提交、切一次文件。表中为每组中位数，单位为毫秒。ssh-helper 两个版本各两轮，ssh-native 各一轮。调用数按本机 SSH 进程启动次数记录。网络、缓存和本机负载有波动，单轮结果仅供定位。

| 操作 | SSH 调用次数 | ssh-helper 基线 → 本次 | ssh-native 基线 → 本次 |
| --- | ---: | ---: | ---: |
| 仓库发现 | 11 → 9 | 2,777 → 2,065 | 1,981 → 1,759 |
| 打开至首批可选 | — | 2,901 → 2,134 | 2,359 → 1,909 |
| 打开至首个详情就绪 | — | 4,857 → 3,430 | 3,695 → 2,579 |
| 打开至全部历史完成 | 67 → 53 | 13,240 → 11,122 | 10,711 → 10,310 |
| 选择提交 | 10 → 7 | 1,818 → 1,040 | 1,219 → 788 |
| 同一提交切换文件 | 6 → 4 | 1,045 → 503 | 735 → 386 |
| 刷新 | 24 → 19 | 5,477 → 3,658 | 4,026 → 2,944 |

### macOS 原生窗口和快照

本地大仓库有 78,228 条提交和 1,563 个引用。固定 QA 638 和 639 分别使用临时编译覆盖记录原生视图完成时间，分别启动 3 次。稳定命令经 UI 线程提交。下表显示到达目标且相关任务结束时的中位数和 P95，单位为毫秒。按最接近的上取整序号取 P95，小样本相当于最大值。启动计时从进程启动算起，另测得本次首批可选的中位数为 578 ms。

| 目标 | 每组次数 | 基线中位数 → 本次 | 基线 P95 → 本次 |
| --- | ---: | ---: | ---: |
| 打开并补齐历史 | 3 | 1,432 → 1,468 | 2,103 → 3,031 |
| 选提交 | 36 | 84 → 76 | 119 → 118 |
| 切文件 | 30 | 34 → 32 | 49 → 47 |
| 切回历史 | 75 | 20 → 21 | 27 → 32 |
| 切回代码搜索 | 59 | 19 → 20 | 24 → 41 |
| 切回 Todo | 59 | 10 → 10 | 17 → 15 |
| 只看当前分支 | 9 | 139 → 132 | 983 → 1,569 |
| 恢复全部引用 | 9 | 202 → 177 | 1,271 → 1,492 |
| 搜索提交信息 fix | 9 | 177 → 174 | 929 → 937 |
| 搜索提交信息 merge | 9 | 136 → 115 | 857 → 902 |

原生启动和切分支有慢样本，未证实尾延迟改善。另用 `TestMeasureBranchOperations` 交替运行基线、本次、本次、基线，各轮在同一仓库往返 4 次。去掉窗口绘制，首次只看当前分支约 743–761 ms，首次恢复全部约 1,008–1,054 ms，之后两者均低于 110 ms。仍需关注首次遍历和构图。

在上述四轮中运行 `BenchmarkWorkspaceSnapshotLargeTrail`，75 条访问记录各带 1,500 个引用端点。约 5 MB 的快照耗时中位数 9.28 → 6.08 ms，单次分配 23.32 → 17.84 MB。原生长轮在 2 个仓库、首仓 13 个标签时，同一大小的 6,095,441 字节快照捕获耗时 15.63 → 9.45 ms。此处只测捕获与编码。强制 GC 后 Go 堆为 737 → 731 MiB，再轮换页面 35 组后为 614 → 613 MiB。没有观察到明显的常驻堆下降。

常规构建脚本重新生成 QA 640，确认无测量探针且通过签名校验。真实临时仓库有 132 个标签，原生窗口通过辅助功能点击刷新，替换提交后显示新标题和新增文件内容，退出重启恢复同一提交和文件。原 QA 状态的 78 个文件逐一复核一致。全量 Go 回归覆盖 105 个包，2,273 个顶层用例通过，59 个按条件跳过。新增故障注入子用例另行复测。专项竞态检测、命令边界、命令路由、合同文档一致性与 `go vet` 通过。

## 历史刷新与多标签状态观测

### 隔离回归

Git 读取替身检查替换引用出现、探测失败和恢复正常后都能放弃不可信摘要及完整信息，正常增量读取仍只补缺少的提交。保留首批前缀、顺序、截断和超时缩批的检查。标题测试覆盖多行首段、前导空行、行尾空白与 CRLF。历史表格显示合并后的首段，提示保留原始换行。

详情快照测试检查选择、目录、阅读选项和正文，确认不会带入历史索引、图、搜索结果、恢复指针与在途任务。刷新期间保留原完整提交信息。授权 CLI 仅可观察允许的任务，目录浏览专用请求继续拒绝未知字段、错误类型和过期窗口。

### 真实 Git 集成与 MyGo Tester

真实临时仓库经本地 SSH 进程替身打开。先在 A 添加 `notes.txt`，B 与 C 沿用文件树。把 B 替换为同树、无父提交的新对象。修复前，`page.refresh` 后仍能看到旧标题和父提交。修复后，选择 B 与空树比较，显示新增的文件。继续改指同标题、不同正文的替换对象，再删除替换，逐次核对列表、选中提交、复制结果和 Diff。两个端点都可达时，替换其中一端仍保留显式比较。

在另一个临时仓库中，按住未选中行的完整提交读取回调。MyGo Tester 核对 250 毫秒前无进度，达到阈值后活动任务和进度使用同一个身份。点击取消后再次读取，旧回调不显示信息，旧取消请求不能取消新任务，完成后仍选中原提交。

### 状态版本基准

macOS arm64，M2 Pro，Go 1.27.3。将同一个新增基准分别用于 `095eb0e` 和本次改动。用 Go 编译覆盖还原基线，按基线、新版、新版、基线顺序执行，每组每种规模两次。表中为四次样本的中位数，MB 使用十进制。夹具在一个仓库中打开多页，每页共用同一条提交，预热后反复执行 `uiStateToken` 并校验版本稳定。

| 页数 | 每次耗时，基线 → 新版 | 每次分配，基线 → 新版 | 分配下降 |
| ---: | ---: | ---: | ---: |
| 1 | 0.493 → 0.431 ms | 0.718 → 0.494 MB | 31.1% |
| 8 | 0.872 → 0.700 ms | 1.225 → 0.814 MB | 33.6% |
| 32 | 2.060 → 1.702 ms | 2.787 → 1.850 MB | 33.6% |
| 64 | 3.738 → 2.803 ms | 5.590 → 3.604 MB | 35.5% |

```sh
./scripts/go.sh test ./internal/app -run '^$' -bench '^BenchmarkUIStateTokenPages$' -benchtime=350ms -benchmem -count=2
```

这组数据只度量一次状态版本计算。分配量不等于常驻堆，耗时不包含 Git 读取、原生绘制或屏幕合成。

### macOS 原生窗口

固定 QA 构建 635 通过严格签名检查。临时本地仓库有 132 个标签，触发摘要读取。在原生窗口辅助功能树中核对首段标题，随后把 HEAD 替换为同树的根提交，点击刷新。标题、文件名 `archcheck.txt` 与新增文件正文均可读，工作区记录的已加载提交数从 2 变为 1。正常退出后不传路径重开，仍可读到新标题、文件名与正文。两次退出码均为 0，原有 QA 状态 78 个文件的摘要逐一核对一致。没有在真实跨机 SSH 链路上测量额外查询延迟。

### 回归范围

全量回归覆盖 105 个包，应用包的 1,700 个顶层测试按名称清单分三组运行，各组使用独立的临时状态目录。合计 2,268 个顶层测试通过，59 个按条件跳过，失败为零。摘要、刷新、任务取消、详情快照、状态观测与浏览命令的专项竞态检测通过。`internal/commandaudit`、命令路由与导航映射门禁、命令合同文档一致性检查、`go vet ./...` 均通过。

## 大仓库历史首屏与基础操作

在同一台 Apple M2 Pro 上对照 `b861a5d` 与候选实现。只读 Git 仓库有 78,226 个提交和 1,562 个引用，当前分支含 57,415 个提交。使用固定 QA 包及临时换入的空白 QA 状态，每轮结束后按文件摘要校验恢复。另校验仓库 HEAD、索引和 packed-refs 摘要。诊断计时仅在 QA 构建时注入；试验窗口使用辅助应用模式，置于屏幕边缘并透传鼠标，保留一小段可见区域让 macOS 继续原生绘制。

### 首屏与分支范围

首屏对照使用 QA 486（原版）和 QA 488（候选）。每版四次独立启动，每次交替切到当前分支并移除最后一个分支条件六轮。首次分别统计；重复操作各有 20 个样本，P95 取排序后的第 19 个。首屏计到原生历史表格构建出符合新范围、带选择命令绑定的帧；完整就绪计到精确总数全部安装、关联读取完成并被窗口观察到。每轮退出前再用 macOS 辅助功能确认历史表格及真实提交行。该计时覆盖应用的命令和原生帧构建，屏幕合成、鼠标和显示器延迟在计时范围之外。

| 操作 | 原版首屏中位数 | 候选首屏中位数 | 原版 / 候选首屏 P95 | 原版 / 候选完整就绪中位数 |
| --- | ---: | ---: | ---: | ---: |
| 空白状态打开 | 2,259 ms | 655 ms | — | 2,289 / 1,863 ms |
| 首次只看当前分支 | 1,445 ms | 174 ms | — | 1,470 / 1,068 ms |
| 首次清除过滤 | 2,698 ms | 281 ms | — | 2,717 / 1,515 ms |
| 重复只看当前分支 | 1,010 ms | 48 ms | 1,348 / 91 ms | 1,041 / 311 ms |
| 重复清除过滤 | 1,111 ms | 48 ms | 1,937 / 99 ms | 1,131 / 437 ms |

原版后台分段基准三轮的中位数为 Git 读取 771 ms、构图 214 ms、折叠判断 23 ms。另在 2,100 个真实 Git 提交和多引用夹具中暂停 UI 回调，在首批 200 行里改选、滚动或再次切分支，再放行后台任务，核对最终的光标、顶行、偏移、范围及回执。此外选取超过第 1,100 行的提交验证首批围绕旧光标加载，并用一次撤销恢复上一分支。

### 选择、阅读、搜索与切页

`TestMeasureHistoryInteractions` 通过 `XGGIT_BENCH_REPO` 和 `XGGIT_MEASURE_BRANCH_OPERATIONS=1` 启用。两次独立应用状态，各操作共 20 个样本。普通提交与大合并交替选择；大合并是前 12 个合并中相对第一父提交改动文件最多的一条，包含 6,657 个路径。文件 Diff 在其两个文件间切换；历史搜索交替使用两个非空提交信息条件。滚动使用离屏 SDK 窗口发送精确触控板事件并完成一帧，验证阅读位置已移动。其他行从执行稳定命令计到回执和从属读取全部完成。

| 操作 | 原版中位数 / P95 | 候选中位数 / P95 |
| --- | ---: | ---: |
| 选择普通提交，详情就绪 | 75 / 118 ms | 55 / 61 ms |
| 选择大合并，详情就绪 | 1,355 / 1,495 ms | 1,033 / 1,076 ms |
| 选择文件 Diff | 33 / 65 ms | 31 / 71 ms |
| 从 Todo 切回历史 | 14 / 20 ms | 12 / 13 ms |
| 从历史切到 Todo | 7 / 8 ms | 6 / 6 ms |
| 精确滚动并完成组件帧 | 13 / 16 ms | 9 / 13 ms |
| 历史提交信息过滤 | 880 / 1,015 ms | 802 / 971 ms |

另用修复浅克隆选择后的 QA 490 原生窗口做两次独立运行。在首批提交已经出现、完整历史仍在读取时选择第三条提交，补齐后两轮都保留了所选提交。随后在窗口事件循环提交同一稳定命令，并观察选中行、目标页或文件以及从属读取回执。去掉每种操作每轮的首次样本，得到下表。首个正确帧与完整就绪可以出现在同一帧。样本数较小的项目同时列出数量，P95 使用最近秩。

| 原生操作 | 样本数 | 首个正确帧中位数 / P95 | 完整就绪中位数 / P95 |
| --- | ---: | ---: | ---: |
| 普通提交选中高亮 / 详情 | 14 | 69 / 80 ms | 79 / 90 ms |
| 大合并选中高亮 / 详情 | 14 | 65 / 85 ms | 1,070 / 1,094 ms |
| 文件 Diff | 14 | 36 / 83 ms | 36 / 83 ms |
| 从 Todo 切回大历史 | 8 | 175 / 390 ms | 175 / 390 ms |
| 从历史切到 Todo | 6 | 9 / 16 ms | 9 / 16 ms |
| 历史提交信息过滤 | 12 | 811 / 1,130 ms | 921 / 1,286 ms |

### Mermaid 长时间切页

在隔离 QA 中做三轮原生运行。每轮在三个各含 30 张图的 Markdown 标签间切换 36 次，并通过目录跳转到不同图。退出最后一个活动预览、改看源码后继续采样 12 秒。按 macOS 资源进程组采集应用与 WebKit WebContent、GPU、Networking 的同时刻 RSS 之和。

| 轮次 | 切页期间峰值 | 退出后约 1 秒 | 退出后约 10 秒 |
| --- | ---: | ---: | ---: |
| 1 | 477 MiB | 417 MiB | 306 MiB |
| 2 | 493 MiB | 288 MiB | 185 MiB |
| 3 | 487 MiB | 435 MiB | 207 MiB |

三轮在退出预览后均有回落。采样无法捕获间隔内的瞬时峰值，RSS 包含共享页，本组数字只描述这三轮切换及退出后的表现。

常规 QA 包按固定路径重建为 491，深度签名校验通过，并核对可执行文件已移除计时探针。日常包构建号为 327。

最终低并发全量回归覆盖 105 个包，2,155 个顶层用例通过，57 个按条件跳过，0 个失败。单独复核浅克隆边界、分批选择和撤销、两项命令门禁、命令合同文档及 `go vet ./...`。

## 大合并详情与提交信息搜索

在同一台 Mac、同一份含 78,226 个历史提交的本地 Git 仓库上对照基线 `4df0c38`（QA 492）和优化版（QA 496）。每版独立启动四次，使用固定隔离 QA 包和状态，在后台窗口提交真实的 `history.select` 和 `history.search`。每次按相同顺序交替选择一个普通提交和一个大合并，再交替搜索 `merge` 和 `fix`。这里的首次指本次启动后首次执行该操作，系统文件缓存沿用当时状态。

大合并按应用的第一父提交比较得到 6,651 个文件。搜索在应用的全部历史范围内分别命中 1,800 和 20,683 条。首个可读帧要求合并的首个文件正文已经出现，或新查询的命中行已经出现。完整就绪要求原命令及从属读取已完成并有原生窗口帧可观察。每轮退出前另外用 macOS 辅助功能确认历史表格和提交行，退出后核对隔离状态全部文件以及测试仓库的 HEAD、索引和 packed-refs。计时从应用收取命令开始，屏幕合成和输入设备延迟在测量范围之外。

| 操作 | 每版样本 | 首个可读帧中位数，原版 → 优化版 | 完整就绪中位数，原版 → 优化版 | 优化版 P95，可读 / 完整 |
| --- | ---: | ---: | ---: | ---: |
| 首次选择大合并 | 4 | 1,209 → 487 ms | 1,209 → 1,005 ms | 529 / 1,043 ms |
| 再次选择同一大合并 | 12 | 1,210 → 128 ms | 1,210 → 128 ms | 141 / 141 ms |
| 首次搜索一个词 | 8 | 848 → 224 ms | 1,654 → 1,075 ms | 241 / 1,219 ms |
| 再次搜索相同的词 | 24 | 898 → 98 ms | 931 → 178 ms | 129 / 201 ms |
| 选择普通提交 | 12 | 80 → 94 ms | 80 → 94 ms | 114 / 114 ms |

P95 按最近秩计算，四次启动的首次合并 P95 即四次中的最大值。首次搜索分词看，`merge` 的首批命中从 631 降至 239 ms，完整就绪从 1,705 降至 1,041 ms。`fix` 首批从 938 降至 188 ms，完整就绪从 1,039 增至 1,097 ms。普通提交的详情也有小幅变慢。首次大合并统计和首次搜索补全仍各需约一秒。

另以 `XGGIT_BENCH_REPO`、`XGGIT_BENCH_MERGE` 启用 `TestMeasureLargeMergeStatistics`，三次将全部 6,651 条结果与原版整次 Git diff 逐项比较。读取路径的中位数为 320 ms，原整次读取为 1,150 ms，分组统计为 426 ms，来源核验为 74 ms。分段计时独立进行。真实 Git 夹具另覆盖重命名、二进制、特殊文件名、Git 属性、配置变更及替换引用，并验证在首批搜索后取消、切换查询和全量导出的结果。

最终低并发全量回归覆盖 105 个包，2,159 个顶层用例通过，58 个按条件跳过，0 个失败。四个专项回归用例在 `-race -count=3` 下通过，两项命令门禁、合同文档检查和 `go vet ./...` 通过。计时结束后按固定流程重建标准 QA 497，通过深度签名校验，并核对可执行文件中已移除计时探针。

## 日常构建 328 升级与回退验收 · 2026-12-02

本地 `main` 从 `9f0e4ff` 快进到 `339b056`，合入六个阅读器独立换行、Mermaid 跨标签内存控制，以及历史过滤、合并详情和搜索性能优化，并包含 Diff 重开位置的回归验证。从该提交的干净检出构建 macOS arm64 日常版 0.1.0（328）。GUI 和 CLI 的嵌入修订均等于该提交，修改标记均为 false，候选包通过签名和架构校验。

- **副本升级与回退。** 将日常 327 的状态复制到隔离目录，逐文件核对后打开旧版，安装候选 328，事务进入 `healthy`。在副本的设置里找到六个换行选项，更改源码自动换行，并在快速跳转框留下未提交草稿。正常退出后执行该副本事务的 `Recover.command`，原生 327 窗口重新打开，事务进入 `recovered`。恢复后的旧包与原包摘要相同，设置、工作区和协作数据通过核对。`after-state.json` 保留了回退前的换行设置和草稿。
- **真实日常安装。** 原日常应用处于关闭状态。持有状态写锁时完整备份真实状态与签名旧包，随后将同一份候选安装到日常路径。两个不同 PID 均显示原仓库、提交和文件，同一事务两次均为 `healthy`。4 个仓库、6 个页面和协作修订 42 通过核对，设置文件与升级前一致。首次退出保存时，两处表格的空列宽映射从 `null` 写成 `{}`，当前导航记录同步了活动页的文件树锚点。在同一份升级前状态上单独运行签名 327，复现了相同变化。第二次启动的 328 留在日常路径运行。
- **空间清理。** 验收后删除 71 个单独核对的旧包或重复包、12 个演练目录，以及测试日志、测试二进制和项目编译缓存。清单中各项合计占用 18.43 GiB。保留验收摘要、升级前完整状态、当前事务的签名 327 回退包和恢复工具，以及固定 QA 497。四个来自源码有改动或无法核实的旧测试包留在原检出。

## 常用流程性能对照

以日常 328 对应的代码为基线，在同一台 M2 Pro 上只读打开同一份仓库，共 78,226 条历史和 1,562 个引用。原生对照使用 QA 498 和 501，各三次独立启动。窗口位于屏幕边缘，透传鼠标。每轮通过稳定命令操作，退出前用 macOS 辅助功能核对历史表格和提交行，退出后逐文件核对 QA 状态，并复核仓库 HEAD、索引和打包引用的摘要。

下表从提交命令计到原生帧显示正确结果且命令完成。大合并须完成全部行数统计，消息搜索须得到完整结果。时间单位为毫秒，P95 取最近秩。

| 使用流程 | 每版次数 | 328 中位数 → 优化后 | 328 P95 → 优化后 |
| --- | ---: | ---: | ---: |
| 首次只看当前分支 | 3 | 1,024 → 948 | 1,092 → 992 |
| 首次清除分支过滤，回到全部历史 | 3 | 1,452 → 1,220 | 1,556 → 1,472 |
| 再次筛选分支 / 再次清除过滤 | 各 6 | 291 → 204 / 440 → 244 | 303 → 280 / 463 → 417 |
| 选择普通提交并看详情 | 21 | 88 → 68 | 115 → 183 |
| 首次 / 再次打开同一大合并 | 3 / 21 | 1,072 → 1,023 / 130 → 124 | 1,365 → 1,435 / 188 → 311 |
| 在同一提交的两个文件间切换 Diff | 24 | 42 → 39 | 94 → 179 |
| 从大历史切到已开的 Todo / 切回历史 | 12 / 15 | 11 → 9 / 143 → 31 | 42 → 16 / 193 → 55 |
| 首次 / 重复按消息过滤提交 | 6 / 15 | 1,086 → 1,102 / 200 → 165 | 1,350 → 1,229 / 604 → 292 |

**何时可以开始操作。** 再次筛选分支时，可选首屏中位数为 43 → 46 ms，清除过滤为 44 → 41 ms。首次大合并的首个文件为 503 → 499 ms。首次消息搜索的首批结果为 241 → 251 ms，重复搜索为 118 → 87 ms。普通提交与文件 Diff 的中位数较短，尾部样本反而变慢，仍需单独关注。

**打开仓库。** 在专门的启动对照中，QA 502 和 503 各从空白状态启动六次。包含每版刚构建后的第一次启动，进程启动到首个可选帧的中位数为 661 → 715 ms，完整历史为 1,857 → 1,803 ms。把刚构建后的首次启动单列，其余五次的中位数分别为 620 → 608 ms 和 1,857 → 1,659 ms。首屏没有稳定提速。相同数据的分段基准中，分支图布局由约 202–205 ms 降至 58–61 ms。整次历史读取仍以 Git 用时为主。

**逐字定位。** `TestMeasureHistoryLocateTyping` 使用已加载的真实仓库，依次执行每个字符的 `history.find` 命令并完成一帧离屏表格绘制。三轮中，输入完整的 `storage` 由 595 降至 189 ms（700 个命中），`planner` 由 526 降至 165 ms（886 个命中）。这两个数值均为多个按键的累计中位数。最终命中的 OID 与顺序对照全表匹配。精准滚动另用 20 个离屏表格帧测得中位数 9.3 → 8.9 ms。

**切页内存。** 在独立的原生进程中重复两轮，每次停在同一目标约 0.8 秒，然后执行 Go GC 并采集存活堆。在大合并详情首次切到 Todo 后，基线为 458–461 MiB，优化后为 298–299 MiB。第二次返回历史后，基线为 853–854 MiB，优化后两轮均约 306 MiB。该测量覆盖这段切换过程中的 Go 堆。应用总 RSS、GPU 和 WebKit 内存另计。

所有交互计时止于组件或原生帧构建，均不包含输入设备和显示器合成延迟。常规 QA 验收包已重建为 504，核对了签名并确认计时探针已移除。

另将优化前的 328 构图实现作为对照，逐行核对提交、车道、颜色键、边界和每一段图线的端点。全部历史的 78,226 行和 2,413,703 段图线、当前分支的 57,415 行和 1,562,682 段图线，以及消息搜索的 20,683 行和 42,955 段图线均一致。随机多分支、折叠和分页边界另由图布局回归覆盖。

以下命令可在真实仓库复测后台命令和组件流程。

```sh
XGGIT_BENCH_REPO=/path/to/repository XGGIT_MEASURE_BRANCH_OPERATIONS=1 \
  ./scripts/go.sh test ./internal/app -run '^TestMeasure(BranchOperations|HistoryInteractions|HistoryLocateTyping)$' -count=3 -v
```

最终全量回归覆盖 105 个包，2,162 个顶层用例通过，59 个按条件跳过，0 个失败。图线、焦点、历史缓存和定位的专项竞态检测通过，两项命令门禁、合同文档校验和 `go vet ./...` 通过。

## 普通提交详情与文件 Diff 慢帧

以 `d41d794` 为基线，在同一台 M2 Pro 和同一份 78,226 条提交的真实本地仓库上测量。每次独立启动固定隔离 QA，等待完整历史就绪，然后在四个各有多个改动文件的普通提交之间切换，在普通提交内切文件，再交替选择大合并与普通提交，最后在大合并内切文件。统计剔除每轮两次对已显示目标的重复选择，分别是初始提交和普通提交里已显示的文件。每次选择都经 `history.select` 或 `file.select`，等原命令完成且原生帧中出现目标内容再计为就绪。退出前用辅助功能核对历史表格和提交行，退出后核对 QA 状态与测试仓库摘要。

首轮定位用四个新进程。连续选择普通提交时，文件数据读取的 P95 为 113 ms，取得数据后准备正文的 P95 为 1.3 ms。另在 84 次普通提交选择的后台 CPU 采样中，状态观测占进程 CPU 样本约 47%，包括命令执行前后生成状态版本。Git 等待时间、窗口更新和后台任务有重叠，各阶段耗时不能相加。

进行了两组独立的交错对照。每组中，新版启动两次、原版启动四次、新版再启动两次。下表列最终源码对照（QA 512 至 515），时间单位为毫秒。P95 取最近秩，计时到应用窗口构建出正确帧，输入设备和系统合成延迟在测量范围之外。最终组还逐次核对了显示文件所属的修订和路径。

| 流程 | 每版有效次数 | 中位数，基线 → 优化后 | P95，基线 → 优化后 |
| --- | ---: | ---: | ---: |
| 连续选择普通提交，读到详情 | 60 | 79 → 67 | 142 → 101 |
| 从大合并切回普通提交 | 48 | 73 → 64 | 91 → 79 |
| 在普通提交内切换两个文件 Diff | 28 | 41 → 27 | 98 → 74 |
| 在大合并内切换两个文件 Diff | 96 | 42 → 30 | 84 → 67 |

普通提交的 60 次选择中，每版各有 16 次文件缓存未命中，这些操作的中位数为 134 → 98 ms。其余 44 次命中的中位数为 76 → 65 ms。整组普通提交的文件数据读取 P95 为 87 → 55 ms，累计状态观测 P95 为 27 → 17 ms。首次交错对照中，四项就绪 P95 分别为 133 → 100、109 → 90、90 → 76、71 → 55 ms。两组均有改善，尾部数值随轮次波动。

在真实仓库的新增、删除和修改文件上，对 56 次旧侧或新侧读取和原实现逐项比较。文件身份、两侧大小、延迟加载标志和错误语义一致，正文、完整补丁、紧凑补丁合计 794,535 字节相同。独立 Git 夹具覆盖重命名、文件名含制表符或换行符、可执行位、Git 属性与替换引用、大文件另一侧、批量模式不受支持时回退、补丁失败和并发取消。

最终全量回归覆盖 105 个包，2,166 个顶层用例通过，59 个按条件跳过，0 个失败。读取、缓存、取消与状态版本的专项竞态检测运行两轮，两项命令门禁、合同文档一致性和 `go vet ./...` 均通过。标准 QA 包已重建为 516，签名通过深度校验，计时探针已移除。

## 首次打开大合并的首个文件与完整统计

同一台 M2 Pro、同一份真实本地仓库、同一合并与第一父提交。以 `e3ab08f` 为基线，用固定的隔离 QA 原生窗口按优化版、基线、基线、优化版各运行四次，共 16 次独立启动。每次等待历史加载，先选择普通提交，再通过 `history.select` 首次打开大合并。每轮使用新的应用会话，沿用系统文件缓存。

| 从选择命令到原生窗口观察点 | 基线中位数 | 优化后中位数 | 基线 P95 | 优化后 P95 |
| --- | ---: | ---: | ---: | ---: |
| 首个文件的正确正文和 Diff 可读 | 451 ms | 176 ms | 488 ms | 231 ms |
| 完整文件清单可用 | 451 ms | 669 ms | 488 ms | 780 ms |
| 全部行数就绪且原命令完成 | 933 ms | 772 ms | 1,014 ms | 863 ms |

Git 的初步扫描返回 6,699 个未配对条目，首项显示前仍需读取这批元数据并核验来源。基线首个可读帧已装入完整配对的 6,651 项，优化版的八次首个可读帧均只装入 1 项。首个文件提前约 275 ms，完整统计提前约 161 ms。其余文件要等全局重命名清单及来源核验，且此阶段同时预计算行数，完整清单比基线晚约 218 ms。P95 取最近秩，每版八次中的最大值。

每轮核对当前提交、所选路径、来源版本、正文与 Diff，退出前用 macOS 辅助功能核对历史表格与提交行。每轮的正文字节摘要，以及全部 6,651 项的顺序、旧名、新名、状态、二进制标志和增删行数摘要，均与另一次独立的完整 Git 比较一致。退出后核对隔离状态所有文件，以及测试仓库的 HEAD、索引和 packed-refs。计时止于应用原生帧，未测物理屏幕呈现。QA 构建 520、523 对照 521、522。

另在同一真实仓库抽查 10 个合并，每次将首项和完整统计与独立的整次 Git diff 比对，均一致。6 个比较的初步清单达到 1,024 项，其中 5 个走提前显示。真实 Git 回归覆盖带换行的近似重命名、自定义排序、替换引用、属性及配置变化。命令回归在首项可读后取消补全并处理迟到回调，也覆盖打开第二个文件和切换提交。可设置 `XGGIT_BENCH_REPO` 和 `XGGIT_BENCH_MERGE` 运行 `TestMeasureLargeMergeStatistics`，复查 Git 读取阶段与独立完整比较的一致性。

全量回归覆盖 105 个包。首轮有一次本机自动化传输连接失败，该包单独连续运行五次通过，再完整重跑全部非界面包也通过。与已通过的全部界面用例合计，2,167 个顶层用例通过，59 个按条件跳过。专项竞态检测、两项命令门禁、合同文档校验和 `go vet ./...` 通过。常规隔离 QA 已重建为 524，签名通过深度校验。

## 大合并完整清单与中部文件 Diff

在同一份真实本地仓库、同一个第一父提交比较上，复核上轮完整清单从 451 ms 增至 669 ms 的原因。隔离原生计时显示，早先的 `e3ab08f` 在选择后约 16 ms 启动全局重命名读取（四次中位数）。`9a4e7cf` 先发布首个文件，约 153 ms 才启动这项读取（五次中位数）。全局路径读取本身为 344 ms，随后来源核验为 42 ms。即使核验完成，清单还要等普通行数分片约 105 ms 才能交付。构建文件树及记录阅读快照只需约 5 ms。各阶段来自独立样本及并行任务。

新实现用同一份原始树记录取得初步路径和树指纹，封存来源后即可开始全局重命名读取。权威原始记录同时校验旧新路径、模式及完整对象 ID。清单交付只依赖这些核验。统计按目录分片，此比较的原分组三组分别有 3,312、1,670、1,669 项。只读 Git 实验把过大的目录再拆一级，让四个工作线程陆续领取任务，六个普通分组与重命名组的整轮耗时约 269–293 ms。原生流程仅预读一个合适的子目录，最终仍按全局清单核对每项统计。

固定的隔离 QA 571 在同一个签名包内编入 `9a4e7cf` 及候选读取实现，启动时择一使用。每版独立启动十次，邻近两次组成一对，每对轮换先后顺序。各次启动前固定间隔五秒，并单独记录同一 Git 路径比较的耗时。基线组的 Git 对照中位数为 294 ms，候选组为 322 ms。应用会话冷启动，系统文件缓存沿用当时状态。

| 从选择合并到原生帧，中位数 / P95 | 基线 | 优化后 |
| --- | ---: | ---: |
| 首个文件正文和 Diff 可读 | 176.4 / 260.2 ms | 170.1 / 305.8 ms |
| 完整清单可选择任意文件 | 681.9 / 956.3 ms | 489.5 / 646.6 ms |
| 中部文件的正确 Diff 可读 | 772.6 / 1,060.6 ms | 617.6 / 803.0 ms |
| 全部统计及原选择命令完成 | 769.4 / 1,041.3 ms | 803.9 / 1,080.5 ms |

完整清单比基线提前约 192 ms，距 450 ms 的参考目标约 40 ms。清单出现的第一个可操作帧立即通过 `file.select` 选择第 3,326 项。若单独从选中该文件算起，Diff 的中位数为 91 → 115 ms。完整统计中位数增加约 35 ms。每组十次的最近秩 P95 即该组最大值。

全部 20 次选择都发生在清单完整、统计尚在进行时。新版十次中部 Diff 均先于完整统计出现，最终仍显示同一文件。逐轮核对当前比较、文件路径、来源版本、正文字节与补丁实际增删行。中部文件的补丁为一行新增、一行删除。全部 6,651 项的顺序、旧名、新名、状态、增删行数和二进制标志均与独立的完整 Git 输出一致。每轮用 macOS 辅助功能确认原生窗口，并在退出后核对隔离状态和测试仓库元数据。计时止于应用构建正确帧，未测显示器合成延迟。

另在同一真实仓库抽查十个合并，最终文件与整次 Git diff 逐项一致。包含六个至少 1,024 项的比较，其中五个提前显示首项。在 6,651 项的比较中，实际同时运行的统计 Git 进程峰值为四个，完成时为零。测试还分别取消读取阶段和原选择，核对阶段交接后能接收清单、取消后计数线程退出、迟到结果无法写入缓存。两轮专项竞态检查、命令门禁、合同文档校验和 `go vet ./...` 通过。常规隔离 QA 573 已移除探针并通过深度签名校验。

全量回归覆盖 105 个包，2,171 个顶层用例通过，59 个按条件跳过，0 个失败。

## 大合并清单交付后的文件选择与统计

先用五组交替原生启动复核上轮差异。清单等待普通行数的旧流程在选择中部文件时还剩一个活跃统计分组，提前交付清单的流程通常有四个。此时文件读取任务的中位耗时由 61 增至 85 ms，完整补丁结束后再等紧凑补丁约 21 ms。两版最终来源核验约为 46 和 44 ms。统计的额外等待集中在最后一批普通文件计数。

在同一个隔离签名 QA 582 中，对照上一版 `53bd133` 和最终实现，各独立启动 12 次，成对交替先后顺序。每轮从普通提交切到同一真实本地第一父合并。完整清单出现的首个可操作帧即选择第 3,326 项。下表单位为毫秒，每格为中位数 / 最近秩 P95。每组 12 次时该 P95 为最大值。

| 原生帧观察点 | 上一版 | 本次 |
| --- | ---: | ---: |
| 首个文件正文及 Diff | 155.0 / 211.4 | 156.9 / 315.5 |
| 完整清单可选择 | 473.1 / 590.8 | 479.4 / 731.1 |
| 从选择中部文件到其 Diff 可读 | 96.0 / 321.9 | 71.5 / 95.7 |
| 从选择合并到中部文件 Diff 可读 | 576.9 / 823.6 | 546.9 / 826.8 |
| 所有统计与原命令完成 | 750.5 / 961.1 | 754.2 / 1,229.7 |

文件读取任务中位数由 70.9 降至 39.1 ms，点击时活跃的统计分组由四个降至三个。最后一组统计相对点击的耗时由 205.1 降至 192.1 ms。从清单交付到全部统计完成的中位数由 279.7 降至 274.4 ms。完整统计的端到端中位数相差 3.7 ms，本轮未观察到整体提速。首个文件、清单与完整统计的慢样本均高于对照。系统文件缓存和同机负载沿用运行时状态，计时止于正确原生帧。

24 次选择均在统计未完成时发出，中部文件的正确 Diff 均先于统计完成显示。核对首项和中部文件的正文、中部 Diff 的实际增删行、最终所选路径，以及全部 6,651 行的顺序、状态、旧新名、行数和二进制标志。每次退出后检查隔离状态和测试仓库的 HEAD、索引及 packed-refs。

真实 Git 另抽查十个合并，最终清单和计数均与整次比较一致。目标合并同时运行的统计 Git 进程最多四个，结束后为零。56 次文件侧别读取的正文和两种补丁合计 794,535 字节，与参考实现逐字节一致。取消、替换引用、空闲元数据进程及正文对象校验通过两轮竞态检测。两项命令门禁、命令合同校验和 Go 静态检查通过。移除计时探针后的标准隔离 QA 583 已通过深度签名校验。

全量回归覆盖 105 个包，2,175 个顶层用例通过，59 个按条件跳过，0 个失败。

### 日常版 342 复测

用 342 源码构建隔离 QA 591，沿用同一真实合并、原生帧探针和 Git 参照，另起 12 个独立进程。完整清单出现后选择第 3,326 项。下表单位为毫秒，每格为中位数 / P95。12 个样本的最近秩 P95 是该组最大值。两组来自不同日期的运行。

| 原生帧观察点 | 上次 QA 582 | 342 源码 |
| --- | ---: | ---: |
| 首个文件正文及 Diff | 156.9 / 315.5 | 162.7 / 248.1 |
| 完整清单可选择 | 479.4 / 731.1 | 500.4 / 602.0 |
| 从选择中部文件到其 Diff 可读 | 71.5 / 95.7 | 69.7 / 140.7 |
| 从选择合并到中部文件 Diff 可读 | 546.9 / 826.8 | 575.2 / 680.2 |
| 所有统计与原命令完成 | 754.2 / 1,229.7 | 791.5 / 1,005.4 |

每轮中部文件都在统计完成前可读，6,651 项的最终清单、计数及所选文件的正文和 Diff 均与 Git 对照一致。另以同一抽样规则复查 10 个真实合并，核对 56 次文件侧读取的正文及补丁。以上原生帧耗时从提交选择命令开始计时。真实 Git 的单阶段计时另行运行。复测后以无探针的标准 QA 592 取代计时包。

## 日常版 328 升至 329

从本地 main 的已提交源码 `edb7378` 构建 329，核对 GUI、CLI 的源码版本、arm64 架构和签名。先在日常状态副本演练 328 → 329 → 328，事务依次达到 healthy 和 recovered，回退快照保留演练草稿及换行设置。随后使用同一签名包升级真实日常版。两次独立启动均恢复 4 个仓库、5 张页面，原生窗口显示保存的仓库、提交及文件。仓库目录、协作数据和命令定义一致，协作修订为 42。已保留签名的 328、升级前状态与事务恢复工具。

## 日常版 329 升至 330 · 2026-12-04

从本地 `main` 的 `c53905c` 构建 0.1.0（330）。GUI 与 CLI 都报告相同的源码提交及未修改标记，arm64 架构和嵌套签名已复核。

在日常状态副本上先完成 329 → 330 → 329，事务先后为 `healthy` 和 `recovered`。回退后旧包的两份二进制摘要、设置和仓库目录相符，4 个仓库、6 个页面及保存的选择一致。

使用同一候选完成日常替换，事务达到 `healthy`。原生窗口恢复了当前仓库、历史提交和 Diff，并显示缩短后的 `HEAD` 标签。升级事务与保存现场的仓库、页面和选择相符，设置、仓库目录、协作数据和命令定义一致。日常包的二进制摘要与候选相符，保留了签名的 329、升级前状态及恢复工具。

命令边界、`go vet ./...` 和发布配置检查通过。全量 Go 回归的应用包在第 1,619 个顶层用例开始时达到 20 分钟上限，其余包通过。超时处的用例单跑通过，从该用例起最后 16 项分段复跑全部通过。

## 日常版 330 升至 331 · 2026-12-04

从本地 `main` 的 `43e40b8` 构建并签名 0.1.0（331）。GUI 与 CLI 的源码提交、arm64 架构和嵌套签名相符。快速跳转与历史搜索的专项测试、命令边界、合同清单和独立 macOS QA 585 通过。

先在日常状态副本上验证 330 → 331 → 330，再用同一候选更新日常安装。日常事务为 `healthy`，原生窗口恢复当前仓库、历史与 Diff。核对 4 个仓库、6 张页和选中位置，设置、仓库目录、协作数据和命令定义均相符。已保留签名的 330、升级前状态及恢复工具。

## 历史过滤、展开高亮和标签回顶

- 真实 Git 集成以含分支、合并、标签和 mailmap 的本地夹具对照原查询。核对提交顺序、零匹配、结果分页、已读全后的复用、引用更新与路径或正则回退。普通提交信息复用期间，读取记录中没有再次执行 `git log`。
- 8,000 条提交的本地夹具命中 471 条。交替执行各九次，包含来源校验、读取与构图。提交信息查询中位数从 51.69 ms 降至 19.88 ms，综合查询从 260.75 ms 降至 109.62 ms。统计范围为读取任务，没有计入窗口输入和绘制。
- 隔离的 macOS QA 588 中，滚离顶部后双击历史与 Todo 标签均回到首行，且保留原选择。历史过滤的两条结果和展开正文使用同一高亮色，展开正文使用代码字体，父提交显示为可定位的原生链接。定位模式的实际查询和命中数已检查，其正文命中跨度覆盖由交互测试验证。另以命令测试检查代码搜索、Blame、工作区、固定比较和标签详情的阅读位置。验收结束后按备份恢复 QA 状态并核对文件内容。
- 命令边界、注册合同清单、历史与页面专项测试以及 `go vet ./...` 通过。

## 日常版 331 升至 332 · 2026-12-04

从本地 `main` 的 `9cd21ba` 构建并签名 0.1.0（332）。GUI 与 CLI 均核对为同一源码提交、arm64 架构及未修改构建。嵌套签名、发布配置、命令合同、历史与页面专项回归、独立 macOS QA 588 均通过。

使用同一签名候选完成状态副本上的 331 → 332 → 331。事务达到 `healthy` 和 `recovered`，两版均显示原历史与 Diff。以原生退出后的快照核对第 109 行历史阅读位置和选中项。旧包二进制摘要、设置、仓库目录、协作数据、草稿及工作区一致。

日常安装以事务达到 `healthy`，两次原生启动均恢复 4 个仓库、6 张页面、完整提交和原选中的 Diff 文件。验收期间有一笔成功的 `page.top` 将历史列表从第 109 行移到顶部，随后重启恢复顶部。提交、文件、草稿、设置、仓库目录和协作数据均核对一致。已验签并保留 331 回退包、升级前状态与恢复工具。

## 日常版 332 升至 333 · 2026-12-04

从本地 `main` 的 `ee15955` 构建 0.1.0（333）。GUI 与 CLI 均为该提交的 arm64 干净构建。安装后二进制与已签名候选逐字节相同，两项命令边界与任务进度专项通过。

日常安装事务为 `healthy`，按原安装路径核对新版进程仍在运行。升级前后保存的 4 个仓库、6 张页面及当前选择和输入草稿相符，设置与仓库目录逐字节一致。已验签并保留 332 回退包、升级前状态、协作备份和恢复工具。浮层的具体位置和交互采用[专项验证](#右下角任务进度)的证据。

## 日常版 333 升至 334 · 2026-12-04

从本地 `main` 的 `e50b942` 构建并签名 0.1.0（334）。GUI 与 CLI 都是该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。Diff 行级标记的像素回归、CLI 标记测试和两项命令门禁通过。[验证范围](#diff-行级标记细线)

日常安装事务为 `healthy`，新版进程在原安装路径运行。4 个仓库、6 张页面的选中项与输入草稿相符，设置与仓库目录逐字节一致。333 回退包和旧安装的 GUI 与 CLI 摘要相符，嵌套签名通过，保留升级前状态、协作备份与恢复工具。

## 日常版 334 升至 335 · 2026-12-04

从本地 `main` 的 `a12488e` 构建并签名 0.1.0（335）。GUI 与 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。主题菜单、设置、标题栏和命令门禁回归通过。[主题菜单验证](#标题栏主题菜单)

日常安装事务为 `healthy`，新版进程在原安装路径运行。对照升级前的离线备份，4 个仓库、6 张页面的选中项与输入草稿相符，设置与仓库目录逐字节一致。保存后的快照中，一张历史页的已加载条数和滚动行各增加 2，一条导航历史的 Diff 偏移更新。已验签并保留 334 回退包、升级前状态、协作备份与恢复工具。

## 日常版 335 升至 336 · 2026-12-04

从本地 `main` 的 `db4ff4c` 构建并签名 0.1.0（336）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。提交切换、详情组件、CLI 状态和命令门禁通过。[切换提交验证](#切换提交时保留详情)

日常安装事务为 `healthy`，新版进程在原安装路径运行。对照升级前的离线备份，4 个仓库、6 张页面的选中项与输入草稿相符，设置、仓库目录和协作文件逐字节一致。一张历史页的加载计数和滚动行各增加 1。已验签并保留 335 回退包、升级前状态、协作备份与恢复工具。

## 日常版 336 升至 337 · 2026-12-04

从本地 `main` 的 `bbd817a` 构建并签名 0.1.0（337）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。分支图间距、历史、设置和命令门禁通过。[分支图间距验证](#分支图横向间距)

日常安装事务为 `healthy`，新版进程在原安装路径运行。核对了 4 个仓库、6 张页面的选择、阅读位置和原输入草稿。新增的间距数字草稿按默认值恢复为 24 点，设置、仓库目录和协作文件逐字节一致。已验签并保留 336 回退包、升级前状态、协作备份与恢复工具。

## 日常版 337 升至 338 · 2026-12-04

从本地 `main` 的 `d4c7d36` 构建并签名 0.1.0（338）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。分支图右键菜单、间距保存与恢复、历史和命令门禁通过。[分支图间距验证](#分支图横向间距)

日常安装事务为 `healthy`，新版进程在原安装路径运行。4 个仓库、6 张页面的选中项与输入草稿相符，设置、仓库目录与协作文件逐字节一致，保存的间距为 24 点。一张历史页的加载计数和滚动行各增加 1。已验签并保留 337 回退包、升级前状态、协作备份与恢复工具。

## 日常版 338 升至 339 · 2026-12-04

从本地 `main` 的 `0db6230` 构建并签名 0.1.0（339）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。分支图间距、文件列宽、双栏 Diff 比例、工作区编解码及两项命令边界检查通过。[界面尺寸验证](#界面尺寸与恢复)

日常安装事务为 `healthy`，新版进程在原安装路径运行。对照升级前快照，4 个仓库、8 张页面的选中项相符，应用设置和仓库目录逐字节一致。338 回退包通过签名校验，GUI 和 CLI 摘要与原安装一致。升级前状态、协作备份和恢复工具均已保留。

## 日常版 339 升至 340 · 2026-12-05

从本地 `main` 的 `0d9821a` 构建并签名 0.1.0（340）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。[共享布局验证](#同类标签共享布局)

日常事务为 `healthy`。4 个仓库、8 张页面的选中项相符，设置与仓库目录逐字节一致。旧版的分支图列宽 93 点、文件名列宽约 154.2 点均迁入普通历史的共享布局。一次落盘核对发现，未激活标签的旧快照也保留了一份列宽，后续构建补齐这一路径。340 安装时已核对签名 339 回退包和升级前状态。

## 日常版 340 升至 341 · 2026-12-05

从本地 `main` 的 `7ed49be` 构建并签名 0.1.0（341）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。未激活标签的布局迁移回归、工作区快照兼容、两项命令门禁和 `go vet ./...` 通过。

日常事务为 `healthy`，新版从原安装路径运行。4 个仓库、8 张页面的选中项相符，设置与仓库目录逐字节一致。普通历史保留共享的分支图列宽和文件名列宽，已打开标签及已关闭仓库的页面记录均省略旧布局字段。升级程序按现有策略将最新回退点更新为签名 340，保留升级前状态、协作备份和恢复工具。

## 日常版 341 升至 342 · 2026-12-07

从本地 `main` 的 `499214c` 构建并签名 0.1.0（342）。GUI 和 CLI 均为该提交的 arm64 干净构建，安装后二进制与候选逐字节相同。Option 拖动、提交详情高度及工作区快照通过真实 Git 夹具的隔离回归，两项命令门禁、合同清单和 `go vet ./...` 通过。[布局操作验证](#option-调整列宽与提交详情高度)

日常事务为 `healthy`，新版从原安装路径运行。4 个仓库、8 张标签页的选中项以及原共享布局相符，设置与仓库目录逐字节一致。签名 341 回退包与原安装二进制相符，升级前状态、协作备份和恢复工具均已保留。

## 日常版 342 升至 343 · 2026-12-07

从本地 `main` 的 `829fa2a` 构建并签名 0.1.0（343）。GUI 和随包 CLI 都是该提交的 arm64 干净构建。恢复默认布局、查询首批结果、保留等待中的旧详情和旧版工作区兼容专项通过，命令边界及合同清单检查通过。[布局验证](#恢复此类标签的默认布局) · [CLI 文档盲测](#cli-文档盲测)

在日常状态副本上完成 342 → 343 → 342。新版原生应用菜单显示「恢复此类标签的默认布局」。事务依次达到 `healthy` 和 `recovered`，回退包和原版两份二进制的摘要相同，原页面选择、共享布局及协作数据恢复。

使用同一份候选更新日常安装，事务为 `healthy`。两次独立原生启动均在原路径恢复阅读目标。核对 4 个仓库、6 张标签页、共享布局、设置、仓库目录和协作修订 42。日常安装两份二进制均与候选相符，保留签名 342、升级前状态、协作备份和恢复工具。

## 评论界面中英文切换

使用隔离窗口和真实 Git 夹具验证提交评论及 Diff 行内评论。切换语言会更新面板标题、状态、按钮和本机作者标签，中文评论正文和自定义作者名保持原值。核对评论存储、提交评论开关及行内展开状态在语言切换前后的值。行内长短讨论回归覆盖单栏和双栏、回复草稿、滚动及切换文件。命令边界、路由校验和合同清单通过。

macOS arm64 固定 QA 包 595 使用公开 PostgreSQL 提交 `2656f6646`。启动后核对英文提交评论和对应的新侧第 631 行讨论，关闭并重开应用后核对原提交、文件、行内展开和英文界面，分别在单栏和双栏查看同一条评论。结束后逐字节核对原 QA 状态的 77 个文件。截图中的两条评论是本轮写入独立夹具的示例。

全量 Go 回归覆盖 105 个包，2,207 个顶层用例通过，59 个按条件跳过。原生检查补齐本机作者标签后，重跑了双语界面、讨论草稿、行内视图、相关组件、命令门禁及静态检查，均通过。

正式版 0.1.1（构建 2）从干净提交 `341e264` 构建。核对 GUI 与随包 CLI 的源码提交、arm64 架构及 macOS 嵌套签名。解包安装 ZIP 和更新归档后比对两个可执行文件。GitHub 发布附件的摘要与本地文件一致，并从公开最新更新源重新下载清单及归档，验证大小和既有渠道公钥的 Ed25519 签名。

## 阅读工具栏和标签复用

以 706c64e 和修改后的工作区运行 `TestUIAcceptanceMatrix`。每版覆盖 17 个场景、深浅主题和普通、窄窗、150% 缩放三种尺寸，共 102 张离屏图。修改后对历史、最大化详情、未提交、固定比较和文件预览的文件过滤框与正文操作增加中心线断言，允许 1 像素舍入差。额外使用重复打开 README.md 与同名路径示例查看标签，核对中英文标题及原始查询路径。

本地 Git 测试验证重复打开文件历史、Blame、工作区、Stash、子模块、比较和产物时返回同一页，固定比较交换方向后分别保留。搜索结果第二次定位同文件另一行时复用原页，并能返回搜索草稿。以上截图来自 MyGo Tester，未做本轮 macOS 原生窗口交互验收。

## 行内讨论布局

MyGo Tester 分别测量完整渲染和虚拟列表渲染，核对折叠卡片的上下留白相等、标题到首条评论和各级回复均缩进 20 点、正文与作者对齐，以及回复线从父评论按钮下方经过正文左侧，在最后一条回复处收尾。2 倍渲染下按箭头可见边缘测量，完整树与虚拟列表的上方和右侧间距均为 16 像素。另在 Diff 编辑器中用示例补丁离屏渲染展开和折叠两种状态，检查代码行与卡片的留白及多层回复的对齐。

本地真实 Git 夹具通过长短讨论、单栏与双栏 Diff、回复草稿、滚动和文件切换回归。核对从 Todo 定位提交和 Diff 行时回到原页面并选中目标行，比较与工作区评论复用原标签，工作树改名和过期位置走核验流程。切回历史后和工作区已激活时重复执行 workspace.open，核对页数与页面身份。命令边界、稳定路由和合同清单检查通过。第二轮对齐使用三条示例评论做 2 倍离屏渲染检查。macOS QA 771 正常退出后替换为 772，通过严格签名验证，重开后确认进程持有 QA 工作区锁。尚未做原生窗口交互验收。

## 发布说明滚动框与发布演练

组件测试使用长 Markdown 验证说明框的高度上限、从首项滚动到末项和变更候选后回顶。检查和安装按钮在框外，滚动前后所在位置一致。另验证原更新命令仍从真实候选返回、标题和列表按 Markdown 渲染、说明正文中的链接点击不提交命令。命令边界、稳定路线、合同清单和相关 Go 静态检查通过。

发布脚本的离线测试覆盖 ZIP 与签名归档不符、准备提交中断、草稿附件中断、发布前最新版本变化及 cask 版本和校验值检查。macOS arm64 从干净临时提交分别构建 0.1.1 和 0.1.2 测试包。通过回环源在原生「版本与更新」窗口核对标题、列表、代码示例及独立的滚动框。下载使用临时 Ed25519 签名的归档，旧包退出后新进程从相同安装路径打开，事务达到 `healthy`。隔离 Homebrew 从同一个测试源安装 0.1.2 并验证 ZIP 校验和、应用签名和 `xggitctl` 链接。

tap 重试使用真实的本地 Git 远端验证。分别在首次推送前和服务器接收推送时推进 `master`，核对重试提交以新 `master` 为父提交，只更新 xggit 的 cask，并保留 `ccsessions` 及其他 cask 字段的并发变动。另验证同版本同校验值时结束、持续冲突达到三次后退出，以及服务器钩子拒绝时立即报错。这里用测试替身替代 Homebrew 安装和 GitHub API。

## 自动检查与更新提醒

隔离测试用受控时间核对启动等待、24 小时周期、关闭后的手动检查、失败保留候选和按版本去重。在简体中文和英文窗口中分别通过设置控件编辑草稿，从新提示及恢复后的通知历史点击「查看更新」，确认使用 `app.updates` 且只打开更新面板。

扩展检查间隔后，隔离测试核对设置草稿和旧设置兼容、保存后重新排程、缩短间隔触发到期检查，以及重启保留间隔与最近结果。界面测试覆盖未检查、已是最新、发现新版和检查失败，并用已持有新版候选的同一窗口从活动菜单打开更新面板，再手动检查。macOS QA 构建 625 原生核对了默认 24 小时、所有下拉选项、选择 6 小时后的草稿和左上角入口打开面板。该常规 QA 包未接更新源，检查结果使用隔离测试数据。

设置页的「立即检查」用隔离的检查替身验证。关闭自动检查时可点击，提交同一更新命令，检查中拒绝第二次点击，完成后原地显示成功或失败，并保留未保存的间隔值。macOS QA 构建 626 原生核对按钮与最近结果同一行，以及更新源未配置时的禁用提示。

macOS arm64 的独立测试包使用回环源和临时 Ed25519 签名。默认启动后只请求一次清单，磁盘记录一个可用版本和一条通知，服务端未收到归档请求。退出后让检查再次到期，重开读到同一新版，磁盘通知仍只有一条。另用关闭自动检查的独立状态启动，超过首次调度时间后无清单请求。

更新角标在 360、480 和 1100 点的隔离窗口中覆盖无新版、有新版、待重启及清除候选。比较活动按钮、品牌文字、侧栏控件及粒子画布的原边界，逐像素确认按钮外的标题栏保持一致。待重启时普通宽度的图形发生变化，清除候选后恢复初始画面。另在 macOS 独立测试包关闭活动动画并恢复已知新版，核对金色上箭头仍显示。
