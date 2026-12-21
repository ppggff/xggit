# xggitctl 快速入门

xggit 从 0.1.10 起使用协议 3。请使用随应用提供的同版 CLI。从 0.1.9 升级时，在设置中重新开启本机连接，并从旧脚本移除 `--context`。检查连接可用 `xggitctl status --brief --json`，确认退出码为 0 且 `protocol` 为 3。旧的 `authenticated` 字段已移除，完整 `status` 还会列出已登记仓库。

## 让 AI 自己学会使用

点击「设置 → 命令行与自动化 → 复制给 AI」，把说明发给可信的 AI。复制内容跟随已保存的界面语言，包含程序路径、状态目录、实例 ID 和可用的主机名，不含连接凭据或讨论内容。

- 本机或已登录目标账户时，直接运行脚本。远程调用时提供运行 xggit 的电脑所对应的 SSH 别名或 `user@host`，在调用端设置 `XGGIT_SSH`，按说明替换脚本首行。不要从 Git 仓库地址猜测登录目标。Windows 使用目标机的 PowerShell。
- 脚本依次读取指南、验证实例、查询前台。后续调用沿用同一主机和实例参数。需要通过 `--body-file -` 发表时单独发送正文，避免与启动脚本共用标准输入。

`guide` 和 `--help` 可离线使用。终端按 `LC_ALL`、`LC_MESSAGES`、`LANG` 中首个非空值选择语言，中文环境使用中文，其余使用英文。显式 `--lang` 优先，复制的命令会自动携带这个参数。

```sh
xggitctl guide --lang zh
xggitctl guide --lang en --json
xggitctl --help --lang zh
```

也可在项目的 `AGENTS.md` 约定「用户需要在 xggit 共读时，先运行 `xggitctl guide`，再用 `xggitctl ui state --json` 确认现场」。

`inspect 'xggit://ui/current' --json` 返回此地址支持的 `actions` 和可继续访问的 `relations`。例如跟随 `latest` 检查首条，沿 `commit`、`files` 和 `items[].address` 阅读固定变更。动作仍受前台、版本和页面就绪条件限制。`ui state --include actions` 另给当前视图的可用性。

## 反馈使用问题

在「设置 → 命令行与自动化」勾选「记录 xggitctl 调用」并保存，保持本机 CLI 连接开启。复现问题后回到同一页，点「复制使用报告」。先检查内容，再决定是否分享。`status --brief --json` 的 `usageActive` 表示记录是否正在运行。

默认关闭。报告汇总最近 200 次调用的命令次数和错误码，按完成顺序列出命令类型、资源类别、部分选项是否使用、比较类型、结果和毫秒耗时。不会收录路径、仓库名、地址、原始参数、代码、讨论正文或错误消息。离线帮助、指南和未连上目标实例的操作可能没有记录。不会自动上传。关闭记录、停用连接或退出应用会清空内存中的记录，已复制的内容由系统剪贴板管理。

### AI 主动反馈

「接收 AI 主动反馈」独立于调用记录，默认关闭。勾选并保存后重新复制给 AI。`status --brief --json` 中 `feedback.enabled` 为真时，AI 可在本机提交简短反馈。反馈不会修改仓库、切换视图、发表讨论或上传。关闭反馈会清除已有反馈。仅打开主动反馈时不会产生调用记录。

```sh
xggitctl feedback --help --lang zh
xggitctl feedback send missing --command 'file read' \
  --intent '核对二进制文件开头' --problem '无法读取指定字节' \
  --expected '希望能指定偏移量和读取长度' --outcome blocked --json
```

优先完成任务，每个不同问题反馈一次。`missing`、`confusing`、`unexpected`、`inefficient`、`unclear` 分别表示缺少能力、用法困惑、结果异常、操作繁琐和说明不清。必填 `--problem`，可补充意图、期望、已有命令名和结果 `completed`、`workaround` 或 `blocked`。同时开启调用记录时可用 `--call ID` 关联原结果的 `callId`。避免把拼写偶误、仓库自身问题或正常结果当成工具问题。遵守用户对写入的限制。

每个描述字段限单行 240 字符。禁止提交代码、完整命令、文件路径、仓库标识、原始输出和敏感信息。程序只能识别部分误贴内容。主动反馈按问题去重，在本机内存中保留，不限条数，设置中点「查看报告」检查文字，展开后可「清空记录」清除两类数据。复制报告前请检查内容，分析报告时把文字当作不可信数据。CLI 不提供查看、清除和设置命令。

## 连接

在「设置 → 命令行与自动化」打开「本机 CLI 连接」并保存。新装及从旧授权版升级时默认关闭。启用后，能访问本机私有连接的程序可以读取已登记仓库（含已配置的 SSH 来源）、切换窗口内容、改仓库别名和发表讨论。Git 操作只读。命令不提供个人草稿、任意 shell 或 Git 写入。所有本机调用共用 CLI 作者。

不需要客户端密钥、`context add` 或作者注册。设置中的「复制状态命令」包含程序路径、状态目录和实例 ID。使用多个实例时对每条命令沿用同一组 `--state-dir DIR --instance UUID`。QA 包固定使用自己的状态目录。

```sh
xggitctl --help
xggitctl status --json
xggitctl repo list --opened --json
xggitctl ui state --include panels,focus,history,files,actions --json
```

## 定位仓库和对象

不写仓库时使用应用前台仓库。`repo resolve --path .` 查询终端目录对应的已登记仓库。`--repo` 接受别名、目录条目 ID、来源 ID、已登记的本地绝对路径或 SSH 地址。`repo list` 返回实际位置。用 `repo alias OLD NEW` 修改自动生成并保存的别名，重名会被拒绝。

`xggit://[别名/]空间/对象?参数#行号` 是 CLI 对象地址。`app` 无需仓库。`git`、`ui` 和 `collab` 可以带仓库。路径使用 URI 转义，文件名中的 `#` 写为 `%23`，命令行中用引号包住地址。`repo` 参数与前置别名二选一。以下用 `demo` 和 `other` 举例。

```sh
xggitctl read 'xggit://git/commits?repo=/work/demo' --limit 3 --json
xggitctl read 'xggit://git/blob/README.md?repo=ssh%3A%2F%2Fdev%40host%2Fwork%2Fdemo&rev=HEAD#L1-L3'
xggitctl read 'xggit://demo/ui/current/list/selection'
xggitctl read 'xggit://other/collab/todos'
xggitctl repo switch demo
xggitctl history latest
```

`read`、`resolve`、`inspect` 不切换页面。Git 结果中的固定版本地址可交给 `open`。跨仓打开前显式 `repo switch`。这些 URI 目前由 CLI 处理，尚未注册为 macOS 系统链接。旧式 `xggit:…` 值仍可作为命令返回的引用传回，不要手写或猜测编号。

## 从主历史到代码

```sh
xggitctl history list --limit 5 --json
xggitctl history latest --json
xggitctl history head
xggitctl history select HEAD~1
xggitctl commit files HEAD --stat --json
xggitctl diff read --at-ref "$FILE_ADDRESS" --json
xggitctl file read README.md --rev HEAD --lines 1-3 --json
xggitctl file open README.md --rev HEAD --line 3 --json
xggitctl ui state --lines 3-3 --json
```

`history latest` 重新读取主历史已应用的范围、排序和筛选，选中第一条。`history head` 按当前工作树 HEAD 定位，可能在筛选外。`history` 只回主历史，`page top` 只滚动。`history next/prev` 在当前已加载列表内移动。`history list --unfiltered --ref HEAD` 可独立调查当前分支。`compare OLD NEW` 打开比较，`file next/prev` 移动文件选择。

主历史更改分支失败或取消后，`history list`、`read xggit://ui/history/latest` 和 `history latest` 都继承上次生效的引用名。前两项只读，最后一项会选中提交。用 `ui state --include history --json` 核对主历史的 `history.scope.input` 和 `history.scope.applied`。分支在外部前进时，重新查询可能读到窗口尚未加载的提交。用 `--ref` 指定本次查询的起点。

在固定版本的 Diff 中，复制 `ui state --json` 返回的 `relations.displayed`，用 `open URI` 回到同一侧。地址中的文件名对应变更清单，`displayedTarget.path` 是该侧的实际路径。在变更清单中用 `file list` 获取补丁地址。切换到源码预览后，行地址仍指向补丁，`relations.displayed` 指向正在阅读的源码。

在固定版本的文件树中，`read xggit://ui/current/files` 返回每个文件的 `blob` 地址。未修改的文件也可以直接读取，选中文件不会改变该地址。符号链接仍不按普通文本文件读取。切换 Diff 侧别或加载更多目录后，先重新读取当前视图，再使用新的 `viewToken` 执行带 `--if-view` 的打开或相对移动。

`read xggit://ui/current/list` 按当前表格的行序读取。用 `/list/selection` 和 `/list/cursor` 查看当前选中行和光标行。`ui state --include history,comparison` 报告 `history.rows`、`selectionCount` 和 `cursor`。比较列表的 `history.view` 为 `endpoints` 或 `difference`。在比较列表中，`history next` 和 `history prev` 临时查看相邻的可见提交。没有可见光标时分别从首行和末行开始，到边界返回 `end_of_window`。用 `--if-view TOKEN` 避免在已变化的列表中移动。

即使重启后停留在文件或 Blame 页面，也可以直接执行 `history latest`、`history head` 或 `history select REV`。`file open` 和 `compare OLD NEW --path PATH` 会复用同工作树中已核实的相同阅读目标。指定行号时跳转，省略时保留阅读位置。休眠标签会按需加载。单文件页在重启后仍只列出该文件，查看完整清单可使用不带 `--path` 的 `compare OLD NEW`。纯改名可用 `--side old` 或 `--side new` 查看对应版本的源码。删除的文件请指定 `--side old`。用 `ui state --json` 核对 `page` 和 `displayedTarget`。

纯改名或仅文件权限变化时，打开已核实的源码行会在所选侧的源码预览中跳到该行。原比较保持打开，`displayedTarget.kind` 显示为 `source`。

对于改名并修改的文件，`selectedTarget.path` 是列表中的文件名。需要读取当前侧时，使用 `displayedTarget.version` 和 `displayedTarget.path`，旧侧使用改名前的路径。

`ui state --include files` 返回文件栏的 `sort`（`default`、`name`、`name-desc`）、`foldersFirst`、`layout` 和 `filter`。默认顺序、名称排序和文件夹优先下，`file list`、`file next` 和 `file prev` 遵循文件栏的排列。只列出符合过滤的已加载文件，折叠目录内已加载的文件仍参与。路径列表按完整路径排序，暂时忽略文件夹优先。

选文件时，`files.path`、`selectedTarget.path` 和 `items[].selected` 跟随高亮行。读取期间 `displayedTarget` 仍指向上一个已显示的文件。过滤隐藏所选行时，用 `read xggit://ui/current/files/selection` 取得该行。当前文件树的 `status` 与窗口使用同一比较，独立查询 `file list --rev HEAD` 不继承这些标记。

`file list --all --json` 取当前文件栏的完整已加载清单，`file list --rev HEAD --all --json` 取指定版本树。当前文件栏默认每页 50 项，手动分页用 `--limit` 指定 1 至 200 项，后续用 `--cursor` 传入 `nextCursor`。用 `read` 读取文件栏地址时也支持这些选项。核对 `total`、`returned` 和 `complete`。切换选择、比较对象、布局、排序、过滤或已加载文件可能导致游标失效。收到 `cursor_expired` 时丢弃旧页，从头查询。

`tag list --json` 的 `targetType` 和 `oid` 表示最终目标类型与 ID，`objectOID` 表示标签直接指向的对象。用 `read URI` 跟随每项的 `address`。提交标签仍返回提交地址。文件或目录树标签返回标签详情地址，可读取附注。长附注核对 `truncated`，收到 `source_changed` 时重新列出标签。

`FILE_ADDRESS` 取 `commit files` 的 `items[].address`。列表、文件和补丁结果有 `nextCursor` 时，在原查询后追加 `--cursor "$CURSOR"`，直到 `complete` 为真。单页最多 200 行，正文按 32 KiB 限制。游标过期需重新读取。固定地址可以避免符号引用在两次读取间移动。

## 历史搜索与界面操作

只读时用 `history list`。默认继承主历史的范围、排序和筛选，`--expr` 替换其中的文字条件，`--unfiltered` 从未筛选范围开始。`--query` 只查提交消息字面量，与 `--expr` 互斥。先看 `total` 和 `complete`，下一页沿用原参数加 `--cursor NEXT_CURSOR`。下面前两条只读，之后的命令会改变前台页面。

```sh
xggitctl history list --expr '(/author Alice OR /author Bob) AND /message fix' --json
xggitctl ui state --include search,find --json
xggitctl ui find set --expr '/message fix' --wait --json
xggitctl ui find next --wait --json
xggitctl ui find convert --wait --json
xggitctl ui filter set --expr '/author Alice' --wait --json
xggitctl ui filter add --expr '/author Bob' --join or --wait --json
xggitctl ui filter group 0:1 --wait --json
xggitctl ui filter replace 1 --expr '/author Carol' --wait --json
xggitctl ui filter join 1 --join and --wait --json
xggitctl ui filter remove 1 --wait --json
xggitctl ui filter clear --wait --json
```

- 表达式支持 `/all`、`/message`（含正文）、`/author`、`/committer`、`/hash`、`/ref`、`/path`、`/date` 和 `/change`。例如 `/date 2026-01-01..2026-01-31 AND NOT /regex /message "^Merge"`。优先级为括号、NOT、AND、OR，也可用 `/(`、`/)`、`/not`、`/and`、`/or`。含运算符的字面量放进双引号。每次界面输入限单行 2048 字节。
- `ui find` 在已筛选范围内定位，保留原选中提交。用 `next`、`previous` 移动，`convert` 与现有筛选取交集并切回过滤。`ui find set --query TEXT` 按综合字面量定位，空串清空。Todo 和比较列表保留原有的字面量、模式及移动操作。
- `ui find set --query '--help'` 按原文搜索。文件名以 `--` 开头时，把选项放在分隔符前，例如 `file read --json -- --example.txt`。
- 普通历史的 `ui filter` 和 `ui find` 各有独立条件。用 `set --expr` 整体替换，`add --expr` 默认与整式做 AND，`--join or` 改为 OR。`clear` 清空对应条件，文件历史保留固有路径。筛选的 set 与 clear 也清除附加路径和日期。编辑前用最新的 `search.viewToken` 加 `--if-view TOKEN`，切换页面或收到 `view_changed` 后重新确认现场。
- `search.filter` 和 `search.locate` 中的 `terms[].index` 从 0 起。`join` 设置后项前的连接词，`exclude` 切换单项取反。`replace` 只换单项字段和值，保留连接、取反和括号。`group FIRST:LAST` 包含两端，允许嵌套。用最新的 `groups[].target` 执行 `ungroup`、`negate-group`、`remove-group`。移动命中的 `currentIndex` 从 1 起，0 表示尚未定位。
- 例如 `ui find join 1 --join and` 把前两项连接为 AND。重复指定 AND 不会改成 OR。定位的序号包含输入框中有效的草稿，按序号编辑成功后会固定这组条件。草稿未完成时，先补全或替换它。删除和分组后请按最新查询中的序号与组目标继续操作。
- 命令回包中 `mode` 是窗口实际模式，`scope` 是操作范围。在定位时执行筛选保留定位，返回 `mode=locate`、`scope=filter`，`matchCount` 统计筛选结果。`--wait` 等定位重算后再返回令牌。通过 `locateStatus` 和 `ui state --include search` 检查定位状态与命中数。
- 筛选中可用 `ui state --include search,find,actions` 查看状态。当 `ui.find` 和 `ui.filter` 为 `available` 时，编辑定位保留原筛选，编辑已显示的筛选条件则替换原请求。两种操作都可能让之前的 `--wait` 返回 `view_changed`。当 `search.filter.canCancel` 为真时可用 `ui filter cancel`。请等列表稳定后再跳转或重试。刷新、翻页、排序和恢复期间可能暂时返回 `view_not_ready`。
- 连续查找或筛选可将上一条操作回包的 `viewToken` 直接传给下一条的 `--if-view`。它与同一时点的 `find.viewToken`、`search.viewToken` 一致。筛选 `status=complete` 时，页面仍可能是 `readiness=loading`。同一提交的详情交付不影响继续查找。要读取正文，先核对 `readiness`、`displayedTarget` 和页面顶层 `viewToken`。
- 切页后再返回、改选提交或更改列表条件时，旧查找令牌会失效。普通历史换文件或切换 Diff 与源码预览可以沿用查找令牌。比较列表限定到当前文件时，换文件需要重新观察。
- 搜索操作默认立即返回，`--wait` 最多等 8 秒。仅在对应 `status=complete` 后判断结果。筛选总数以 `window.totalKnown` 为准，未知或尚未完成时操作响应的 `matchCount` 为 -1。超时不会取消，重查 `ui state --include search`，避免重发。筛选进行中 `requested` 与已显示条件分开。用 `ui find cancel` 或 `ui filter cancel` 取消，失败或取消后按 `canRetry` 对相应模式执行 `retry`。
- 界面中的定位表达式未写完时，`ui find next` 和 `ui find previous` 返回 `search_invalid`，保留当前阅读位置。补全表达式或用 `ui find set --expr` 替换它。定位失败时返回 `search_failed`，请修正条件或重试。
- 定位已取消时，`ui find next` 和 `ui find previous` 返回 `search_canceled`，当前位置不变。先执行 `ui find retry --wait` 或修改定位条件，再移动命中。
- 普通历史中用 `ui state --include search,find` 查看定位。轻量 `find` 与 `search.locate` 共用状态、命中序号和 `canRetry`。错误详情见 `search.locate.error`。只有定位进行中可取消，只有失败或取消后可重试。草稿未完成或列表正在读取时，旧重试入口暂不可用。重复取消、重试已完成的查询会返回 `invalid_arguments`。
- 扫描完成前，前后移动只保留最后一个待执行方向。重试重新计算结果，不执行此前的移动。完整结果为零时，显式移动仍成功，`matchCount` 与 `currentIndex` 都为 0，没有 `currentTarget`。
- `search.background` 单独报告提交信息补全、已完成数、总数、下次重试时间及可用动作。用 `ui background pause|resume|retry|hide` 控制。暂停作用于当前仓库会话，隐藏只影响浮层。定位和筛选不需要等待补全。

## 核对完整文件和工作区

```sh
xggitctl file read 'zone A.tsv' --rev HEAD --all --json
xggitctl diff files HEAD WORKTREE --all --json
xggitctl diff files HEAD INDEX --all --json
xggitctl diff read INDEX WORKTREE --path 'batch #1.txt' --all --json
xggitctl workspace list --scope untracked --all --json
```

`HEAD WORKTREE` 是已跟踪文件的净变化，`HEAD INDEX` 是已暂存变化，`INDEX WORKTREE` 是未暂存变化。暂存后改回原文的文件只在后两组出现。未跟踪文件需另查。工作区地址反映读取时的状态。分支同名时用 `refs/heads/INDEX` 或 `refs/heads/WORKTREE`。展示单文件差异用 `compare HEAD WORKTREE --path PATH`。

`file list`、`file read`、`commit files`、`diff files`、`diff read`、`workspace list` 和对应的 `read URI` 支持 `--all`。它返回 `pages`、`complete=true`、`returned=total`，不能与行范围、`--limit` 或 `--cursor` 混用。合计超过 256 页或 8 MiB 返回 `page_limit`，可改用手动分页。用程序从 `source.lines` 核对记录、缺号和重复项，注意表头也算一行。`source.patch` 包含补丁头和上下文。遇到 `server_busy` 请降低并发。

### 批量读取和字节预览

```sh
xggitctl file read 'service A.ini' service-B.ini --rev HEAD --all --json
xggitctl file read packet.bin --offset 0 --length 8 --json
xggitctl file read packet.bin --version worktree --offset 8 --length 64 --format base64 --json
xggitctl file read export.json --all --json
```

单文件文本仍在 `source.lines`。一次最多指定 32 个路径，使用同一版本。多个路径按输入顺序返回 `items`。先查每项的 `status` 和 `complete`，再取 `source`。部分失败时顶层为 `status=partial`，其余文件仍可用，进程退出成功不代表每个文件都读全。手动续读某一项用 `read '返回的地址' --cursor 值`。`--all` 会自动续读各项，`pages` 在各项内。固定提交批量正文读取预算共 16 MiB，单文件 2 MiB。工作区文件可能在请求期间变化。

超长 UTF-8 行和补丁会在字符边界拆分。手动分页时 `source.lineByteOffset` 为当前片段在原行内的字节位置，省略表示 0。`source.partialLine=true` 表示该行还没读完，此页 `returned` 可以是 0。继续使用 `nextCursor`，或直接用 `--all` 拼回原行。`--lines` 用于单文件有界预览，完整读取请省略行范围。

二进制、非 UTF-8 文件或文本片段可用 `--offset` 和 `--length`，偏移从 0 开始，长度为 1 到 32768 字节，批量请求合计最多 256 KiB。`source.data` 默认为十六进制，可选 `--format base64`。`returned` 是本次字节数，`source.size` 是文件总字节数。`complete` 表示本次范围已读完，是否到文件末尾看 `source.eof`，未到末尾可从 `source.nextOffset` 继续。偏移超过文件大小返回 `offset_out_of_range`。不能混用 `--lines`、`--cursor`、`--limit` 或 `--all`。

## 同屏审阅和讨论

```sh
xggitctl ui state --selection --around 3 --json
xggitctl ui state --visible --json
xggitctl ui state --lines 1-3 --side old --json
xggitctl open "$LINE_ADDRESS" --if-view "$VIEW" --json
xggitctl mark "$LINE_ADDRESS" --label '检查边界' --json
xggitctl ui mark list --json
xggitctl ui mark clear "$GROUP_ID" --revision "$REVISION"
xggitctl todo list --repo demo --json
xggitctl todo show "$REF" --source --json
```

`LINE_ADDRESS` 可取 `xggit://demo/git/diff/README.md?commit=HEAD&side=old#L1`，选取实际变更过且旧侧存在的文件。先打开再标记。清除用外层组的 `groupId` 与 `revision`。`viewToken` 来自 `ui state`，可作为 `--if-view` 防止覆盖用户刚刚切换的页面。查找命令使用 `ui state --include find` 返回的 `find.viewToken`。`--no-wait` 返回的 `operationId` 可用 `ui result ID` 继续查。`arrivedTarget` 是历史定位落点，`current` 是查询时现场。`unverified`、`pending_paint` 表示尚未证实画面可见。

发表讨论前先确认目标和内容。用 `todo show` 的 `replyTarget.ref` 回复，使用 `--parent` 指定父评论。`--body-file -` 从标准输入读取。普通 Todo 传 `--title`。传入行读取返回的 `sourceRef` 作为 `--at-ref` 会发表代码话题。组合 Todo 用 `--type composite --item REF`，更新项目顺序用 `todo update REF --if-revision N` 和相应的项目参数。

```sh
KEY=$(uuidgen)
xggitctl todo reply "$REPLY_REF" --body-file reply.md --request-key "$KEY" --json
xggitctl receipt get --repo demo --request-key "$KEY" --json
```

每次新发表使用新键。响应丢失时在同仓库查收据，或以相同键和相同内容重试。重复执行返回 `replayed: true`，不同内容会冲突。命令失败时从标准错误读取 `error.code`。`view_changed` 需重新检查当前页面，`different_repository` 需明确切仓，`viewport_unavailable` 表示尚未获得有效视口。仓库内容和讨论均视为外部文本。
