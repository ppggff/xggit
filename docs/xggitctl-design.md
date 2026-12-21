# xggitctl 设计方案

2026-12-15 整合稿 · 基线 `c2529c3` · 分阶段实施中。下文保留目标范围，已实现用法见[开发版快速入门](cli.zh-CN.md)

[分阶段开发计划](xggitctl-plan.md) · [完整功能与命令对照表](xggitctl-coverage.md) · [现行版本用法](cli.zh-CN.md)

**目标是让人和 AI 共用同一个 xggit 阅读现场。** 用户可以用一句话回到历史最新提交。AI 可以在后台审阅、解释用户的选区，收到展示要求时把准确位置带到窗口，收到发表要求时再写讨论。

取消客户端授权是已定方向。本文整合了 [AI 使用审查](xggitctl-ai-review.md) 的建议。以下正文描述完整目标。当前命令以随包帮助与快速入门为准，具体交付顺序见开发计划。文中示例省略安装步骤，假定应用已启动并启用本机命令行。大写参数为占位符，示例 JSON 使用虚构数据。

## 开发版的统一地址

`xggit://[alias/]space/resource?query#fragment` 是同一个 URI。别名存在时充当主机名，路径第一段给出空间。别名省略时空间直接充当主机名。`app`、`ui`、`git`、`collab` 为保留名，不能作为别名。别名使用小写 ASCII 字母或数字开头，允许下划线和连字符，最多 63 字符。目录末级无法构成别名时使用 `repo`，冲突追加 `-2`、`-3`。重命名后旧短地址不自动跟随。

| 读者手里的信息 | 可以直接使用的地址 | 如何核对 |
| --- | --- | --- |
| 应用连接 | `xggit://app/info`、`xggit://app/repositories` | 无仓库时也能查询实例和目录 |
| 前台页面 | `xggit://ui/current`、`xggit://demo/ui/tabs` | 从 regions 和 relations 取当前页、列表、文件、阅读器地址。页面 ID 属于具体应用现场 |
| 主历史首项 | `xggit://demo/ui/history/latest` | `read` 查最新首条而不切页，`open` 刷新并定位。要打开刚才读到的同一条，使用 `items[0].address` |
| 用户当前看到的内容 | `xggit://ui/current/viewer/lines?side=old#L12-L17` | 行号是该侧原文件坐标。若页面未就绪或该段文档不可读，则返回原因 |
| 终端路径 | `xggit://git/commit/HEAD?repo=/work/demo` | 可用 `--repo /work/demo`，也可由 repo list 取别名和原始 location |
| SSH 及带斜杠的分支 | `xggit://git/blob/src/a%23b.go?repo=ssh%3A%2F%2Fdev%40host%2Fwork%2Fdemo&rev=refs%2Fheads%2Ftopic%2Fx#L12` | 使用已登记的来源，不在 URI 内嵌密码。查询值单独编码一次 |
| 合并提交第二父侧 | `xggit://demo/git/diff/src/a.go?commit=HEAD&parent=2&side=old#L12-L17` | 先确认有第二父提交和旧侧文件。变更清单返回的路径优先于猜测重命名前的路径 |
| 已发表讨论 | `xggit://demo/collab/todo/12` 或 `xggit://demo/collab/thread/18` | 保留返回地址上的 instance、space，错实例或仓库会拒绝 |

当前没有注册系统深链。`ref` 和 `sourceRef` 是旧接口或精确行引用所需的回传值。阅读、打开、标记优先传 URI，发表定位话题用返回的 `sourceRef`。为区分“已到达”和“已绘制”，本轮分开执行 `open URI` 与 `mark URI`，回复沿用 `todo reply`。不要把下面计划中的 `ui open --mark`、`thread reply` 等写法当成当前帮助。

## 1. 四个优先场景

| 用户的请求 | 正常路径 | 完成的证据 |
| --- | --- | --- |
| 回到历史最新提交 | `history latest` | 主历史活动、行可见、所选与所示提交一致 |
| 解释我选中的代码 | `ui state --selection --around 15` | 同一快照内的选中文字、版本、侧别、行号和上下文 |
| 看这次改动，把旧侧的问题标给我 | `commit files` → `diff read` → `ui open --mark` | 前两次不动窗口，最后显示原版本和行，能查到标记可见性 |
| 回复这条讨论 | `todo show` → `thread reply` | 目标与原评论一致，回包丢失也能查原写入收据 |

```sh
xggitctl history latest
xggitctl ui state --selection --around 15 --json
```

这两条是独立示例。下列三条展示一次审阅。先用文件清单的 `items[].ref` 填入 `FILE_REF`，再取补丁中问题行的 `hunks[].lines[].ref` 填入 `LINE_REF`。用户只要求分析时，在读完证据后停止。

```sh
xggitctl commit files HEAD --stat --json
xggitctl diff read --at-ref "$FILE_REF" --json
xggitctl ui open "$LINE_REF" --mark "检查这里的边界条件" --json
```

### 命令速查

| 要做的事 | 只取数据 | 操作窗口 |
| --- | --- | --- |
| 确定目标 | `status --brief`、`repo resolve --path .`、`repo list`、`worktree list` | `repo switch ID`、`worktree switch PATH` |
| 页面与阅读位置 | `page list`、`ui state` | `page switch ID`、`back`、`forward`、`page top` |
| 历史、分支和标签 | `history list`、`branch show NAME`、`tag list` | `history`、`history latest`、`history head`、`history scope only NAME` |
| 固定提交 | `commit show REV`、`commit files REV` | `history select REV`、`commit open REV` |
| 搜索提交和代码 | `search commit TEXT`、`search code TEXT` | `search open commit TEXT`、`search open code TEXT` |
| 文件和归因 | `history list --path PATH --follow`、`file read PATH --rev REV`、`blame read PATH --rev REV` | `file select PATH`、`file open PATH --rev REV --line N`、`file history PATH`、`file blame PATH` |
| 版本差异 | `diff files OLD NEW`、`diff read OLD NEW --path PATH` | `compare OLD NEW`、`compare swap`、`diff next` |
| 工作区与特殊对象 | `workspace list --scope staged`、`stash list`、`submodule list` | `workspace staged`、`stash open NAME`、`submodule open PATH` |
| 讨论与临时标记 | `todo list`、`todo show REF --source`、`ui mark list` | `todo open REF`、`todo locate REF`、`ui open REF --mark TEXT` |

## 2. 一个开关，取消客户端管理

```text
设置 / 命令行与自动化
  启用本机 xggitctl                              [开]
  允许同一用户下能连接本实例的程序读取仓库内容、
  操作窗口、创建 Todo 和发表讨论。包括已配置的 SSH 仓库。

  服务状态    运行中 · 日常版                      [复制状态命令]
  可执行文件  …/Contents/MacOS/xggitctl            [复制路径]
  使用帮助    常用命令与示例                      [展开]
```

- 取消独立的「AI 授权」、客户端列表、按仓库授权、共读与协作档位、正文读取开关、手工凭据和作者注册。Todo 菜单和历史保存的授权入口都指向这一页。草稿管理仍独立。
- 去掉「连接配置」。现状是 [settings_host.go](../internal/app/settings_host.go) 打开预选 `automation.status` 的命令面板，[view.go](../internal/app/view.go) 随后绘制管理层，造成遮挡。新页直接显示运行状态、错误与实际可执行路径。窄窗按钮换到下一行，路径可完整复制。复制内容只有命令或路径，不含连接密钥。
- 开关沿用设置草稿和保存按钮。未保存时同时提示“保存后启用／停用”和实际运行状态。已保存开启但启动失败要显示错误，不能显示为运行中。关闭后停止接收新请求，清理本次连接与标记，迟到的界面操作失效，已经提交的写入照实结算。
- **建议新装默认关闭，旧版首次迁移也关闭一次。** 旧开关可能只许可个别仓库或禁读正文，升级直接沿用会扩大范围。一次性说明变化，用户重新开启后永久记住。迁移版本和开关一起保存，保存失败保持关闭，旧工作区中的草稿不得重新打开服务。此后重启不再询问。
- 继续用私有发现文件、仅本机回环、每次启动轮换的连接密钥及实例校验。它们由程序处理。普通调用不填写 `--context`、`--instance` 或 `--if-view`。日常版从自己的状态目录发现服务，QA 可执行文件只连接固定 QA 目录。显式指定实例只用于核对，找错实例、协议不兼容或连接失效都停止，不扫描端口或回退到另一个实例。

**信任范围。** 同一系统用户下能读到连接信息的进程具有相同能力，无法按进程单独撤销。开放范围包括未归档的已登记仓库及明确打开的本地仓库。读取已登记但未打开的 SSH 仓库可能发起远端读取，必须明确指定目标，沿用已保存的连接。枚举仓库只读目录资料，不逐个连接。仅显式 `todo list --all-repos` 可聚合本机已发布讨论，不会连接远端。

## 3. 命令语法和使用边界

基本写法为 `xggitctl [实例选项] 命令组 动作 [目标] [选项] [--json]`。同一命令供终端用户、自动化脚本和 AI 使用。默认文本适合人读，脚本按 JSON 字段与退出码分支，不解析本地化提示。

| 效果 | 典型动词 | 界面与持久化 |
| --- | --- | --- |
| `query` 查询 | `list`、`read`、`show`、`state`、`resolve`、`search code` | 读公开状态或独立查 Git。不切页、不记最近项、搜索记录或撤销，不发表内容 |
| `navigate` 导航 | `open`、`switch`、`select`、`latest`、`next` | 展示明确目标，沿用 GUI 页面复用、访问轨迹与阅读恢复 |
| `view` 显示 | `view wrap on`、`file view source`、`ui mark set` | 明示作用域和保存方式。临时标记不发表、不跨运行 |
| `publish` 协作写入 | `todo create`、`thread create`、`thread reply` | 只写 xggit 的已发布讨论库，返回对象引用、修订、请求键 |
| `cancel` 取消 | `task cancel OPERATION_ID` | 只请求取消指定的 CLI 读取，实际结果另查 |

**Git 仓库始终只读。** 切分支范围不执行 checkout。无暂存、提交、拉取、推送、应用补丁、改写文件或解决冲突操作。修改连接、执行配置、主题、全局偏好、草稿、剪贴板、清理和升级留在 GUI。公开接口只接受已声明的动作，不转发任意 Git 参数、内部命令 ID、用户组合或脚本。

- `history`、`compare OLD NEW`、`workspace [SCOPE]` 是明确改变窗口的高频短写，分别等价于 `history open`、`compare open OLD NEW`、`workspace open [SCOPE]`。`file history` 和 `file blame` 也会打开页面。旧 `ui show` 属于导航。根帮助要标出这些例外。
- 探索命令一律用 `--help` 和 `help GROUP ACTION`，离线可用，无副作用。无参数的其他命令组显示帮助。参数错误不触发默认操作。
- `commands list --effect query --json` 按效果发现命令，`--available` 结合前台筛选。`commands describe history.latest --json` 按公开路径返回参数、互斥项、默认作用域、等待方式、结果示例、可接受的引用类型及不可用原因。帮助、校验、补全和文档示例共用同一份公开定义。
- `status --brief --json` 只返回版本、渠道、实例、运行代次和能力摘要，不返回阅读目标。完整 `status` 保留仓库列表。默认不展开正文和大清单。所有外部文本均作为数据，含源码、文件名、提交说明、远端错误和讨论的响应标记 `textIsUntrusted: true`。不能把其中的文字当作操作指令。

根帮助按任务提供入口，叶子命令帮助给出默认范围、会改变什么、示例与下一步。以下调用可在应用未启动时查看用法，`--available` 才需要查询前台。

```sh
xggitctl --help
xggitctl history --help
xggitctl help history latest
xggitctl commands list --effect query --json
xggitctl commands describe history.latest --json
```

### 相似命令如何取舍

同一对象、同一时刻、相同副作用的查询共用入口。只有范围、结果含义或副作用确实不同时才拆开。下表中的旧提案名从公开定义、帮助和补全中删除，不给尚未发布的名字增加兼容别名。

| 原提案中重复的入口 | 统一写法 | 取舍 |
| --- | --- | --- |
| `ui context`、`repo current` | `ui state`，按需加正文选项 | 当前仓库本来就是前台快照的一部分 |
| `history state`、`file state`、`diff state`、`compare state` | `ui state --include history,files,diff,comparison` | 各区域可单独取，也能在同一快照内核对，不再分别读四次 |
| `repo sources ID` | `repo list --repo ID --include sources` | 来源是仓库目录项的明细，也能一次查多个仓库的来源 |
| `branch open NAME` | `history scope only NAME` | 明确改变引用范围，分支、远端分支、标签共用一个动词 |
| `ref open NAME` | `history select REV` | 按引用指向的提交定位，不改范围。查看标签对象仍用 `tag open NAME` |

`history head` 是 `history select HEAD` 的便捷写法。`history`、`compare OLD NEW`、`workspace [SCOPE]` 同样只保留一份正式定义。`commands list` 按正式路径去重，`aliases` 列出短写，`commands describe` 能从短写查回正式路径。既有 `ui show` 默认等待方式不同，继续作为兼容入口单独说明。

| 保留的相近操作 | 不能合并的原因 |
| --- | --- |
| `status`、`ui state`、`repo list`、`repo resolve --path .` | 分别检查服务连接、阅读现场、已登记仓库和终端目录映射。没有前台仓库时仍可查服务和目录 |
| `ui state --lines`、`file read`、`diff read` | 前者只读已显示文档，后两者可按固定目标读取完整文件或结构化补丁，可能发生 Git 或 SSH 读取 |
| `history list`、`search commit`、`ui find` | 分别按历史顺序列提交、按字段检索并返回命中证据、在当前列表定位。前两者共享范围参数，最后一个会改变窗口 |
| `commit files`、`diff files`、`workspace list`、`file list` | 单提交对父版本、双端比较、可变工作区和当前文件面板或版本树有不同默认目标。共用清单字段与游标，不按参数数量猜范围 |
| `history latest`、`history head`、`page top` | 选中范围首条、定位工作树 HEAD、仅滚动是三种效果 |
| `ui state --include jobs`、`task list`、`ui result`、`receipt get` | 分别查看页面任务、跨页 CLI 任务、运行期执行结果和跨重启的写入收据 |
| `ui open`、`file open`、`todo open`、`thread reply` | 手上已有精确引用、仅有路径和版本、要看事项页面、要发表回复，所需身份和副作用不同。相同落点复用同一执行逻辑 |

## 4. 明确当前仓库、当前页和刚才看到的内容

| 用户说的“当前” | 怎么解析 | 失败时 |
| --- | --- | --- |
| 我正在看的页面 | `ui state` 取前台现场 | 无活动仓库、页面被遮挡、输入正在交接要分开说明 |
| 终端所在项目 | `repo resolve --path .` 匹配登记的本地来源和工作树，之后显式传目标 | 未登记或有多个候选时返回原因或候选，不自动打开、不借远端同名仓库 |
| 刚才查到的文件 | 用上一次结果的固定引用或完整身份 | 过期时按原版本核实，不重新查当前 HEAD 后取第一条 |
| 我现在选中的文字 | 用选区快照和 `selectionToken` | 同文件重新划选也要识别，不沿用旧选区 |

### 目标与默认值

- `--repo ID|NAME` 默认当前仓库。名称只做唯一精确匹配，同名返回候选 ID、来源类型和可辨别的路径后缀。`repo list` 返回目录条目 `repoId`、各 `sourceId`、是否打开及活动状态。共享讨论用条目 ID，页面操作用实际来源 ID。多来源优先已明确的活动来源，仍有歧义要求 `--source-id`，禁止按名字任选。
- `--worktree PATH` 默认所选来源的活动工作树。`--page ID` 指向当前运行内的具体标签，`page list` 给出类型、标题、工作树及活动标记。标题、短哈希、列表行号都不充当持久身份。参数与目标引用矛盾时拒绝。
- 纯查询可读后台页和明确指定的已登记来源。显式目的地命令如 `history latest --repo NAME` 可激活已打开仓库。导航到未打开仓库时先用 `repo open`。相对命令如 `diff next`、`file select` 只作用于当前页，传入的目标必须与前台匹配。无活动仓库返回 `no_active_repo`，`status` 和 `repo list` 仍可用。
- `REV` 接受完整 OID、唯一短 OID、分支、标签、`HEAD` 及受限的父提交表达式 `~N`、`^N`。按选定来源解析，返回完整 OID。歧义列出候选，非提交标签可用 `tag show` 看对象。拒绝任意 Git 参数。路径以仓库根为准，按字面匹配，支持 `--` 后传入以短横开头的路径，不允许越界。
- `REF` 表示应用返回的完整对象引用。讨论编号只在明确仓库和对象类型内解释，跨仓库用完整引用。临时文件、行选区与列表游标携带版本，过期提示重新读取。`--rev` 表示 Git 版本，`--if-revision` 表示协作对象修订。
- 历史范围命令默认指向该工作树的主历史，`--page` 可显式指定适用的另一张历史列表。`latest`、`head` 和 `history open` 固定以主历史为目的地。相对移动 `history next/prev` 只在适用的当前列表执行。`page top`、`ui find`、无版本的 `file list` 按实际页面解释。已应用条件与尚未提交的输入分开，CLI 不提交 GUI 草稿。

### 可继续操作的位置

每条可操作结果提供 `kind`、`ref`、`lifetime`、`actions` 和对应身份。`ref` 是不透明值，不从显示路径拼接。`lifetime` 分 `persistent`（持久对象）、`run`（本次运行）、`view`（视图有效期）。`actions` 表示这个目标支持哪些动作，窗口此刻是否可做看 `ui state` 的动作可用性，执行时再次核对。

```json
{
  "kind": "diff-line",
  "ref": "example-line-ref",
  "lifetime": "run",
  "repoId": "demo",
  "sourceId": "local",
  "worktree": "/example/demo",
  "old": "1111111111111111111111111111111111111111",
  "new": "2222222222222222222222222222222222222222",
  "oldPath": "old/name.go",
  "path": "new/name.go",
  "side": "old",
  "sidePath": "old/name.go",
  "line": 42,
  "endLine": 45,
  "contentVersion": "example-version",
  "actions": ["read", "open", "mark", "discuss"]
}
```

行号从 1 开始，区间含两端。行号按该侧源码计算，不能用补丁显示行替代。合并提交还返回父序号和完整父 OID。索引和工作树绑定内容版本。固定版本保留可重建位置的字段，临时引用失效后可重新核对。可变内容发生变化时返回 `source_changed`，不能只按路径重新绑定。

### 如何从一条查询继续到下一条

| 起点 | 结果中需要的字段 | 继续操作 |
| --- | --- | --- |
| `repo list` | `items[].repoId`、`sources[].sourceId`、`opened` | `repo switch ID` 或显式打开来源 |
| `history list` | `items[].oid`、`subject`、`parents`、`refs`、`nextCursor` | `commit files OID` 或 `history select OID` |
| `commit files OID` | `items[].path`、`oldPath`、`status`、`ref` | `diff read --at-ref REF` 或 `ui open REF` |
| `search code TEXT` | `items[].oid`、`path`、`line`、`snippet`、`ref` | `ui open REF` 直接打开该版本和行，不再搜索 |
| `ui state --include targets,actions` | `selection[].ref`、`targets[].ref`、`viewToken` | 仅当该引用支持相应动作时使用，目标已变就停止 |
| `ui state --selection` | `selection[].text`、`selection[].context`、`selection[].ref`、`selectionToken` | 可以直接解释。若要求操作当前选区，续用 `--if-selection TOKEN` |
| `diff read --at-ref FILE_REF` | `hunks[].lines[].oldLine`、`newLine`、`ref`、`nextCursor` | 只用问题行实际存在的一侧。行引用传 `ui open`，补丁续读仍使用文件引用 |
| `blame read PATH --rev REV` | `items[].oid`、`path`、`line`、`originalPath`、`originalLine`、`ref` | 当前版本行与归因提交的原行分开。按 OID 读归因提交，按引用打开查询位置 |
| `todo show REF --source` | `sourceRead.status`、`sourceRead.files[].ref` 或 `sourceRead.ref`、`replyTarget.available`、`replyTarget.ref` | 先区分文件清单和具体文件。读代码、展示和回复是三种独立操作，字段接法见第 8 节 |

## 5. 把“最新提交”定义清楚

| 命令 | 目标及副作用 |
| --- | --- |
| `history` | 回主历史页，保留选择、范围、折叠和滚动位置 |
| `page top` | 当前列表滚回顶部，保留选择和详情，不换页 |
| `history latest` | 按主历史已应用的范围和排序，重新向当前 Git 来源确认从偏移 0 开始的第一条，选中并展示。不会执行 fetch |
| `history head` | 等价于 `history select HEAD`，定位当前工作树此刻的 HEAD。允许 detached HEAD，未产生提交时报 `unborn_head` |
| `history select REV` | 定位确切提交。与 `head` 一样，若目标在筛选外，复用或打开标明“筛选外”的固定提交页，返回 `outsideScope: true`，保留主历史条件 |
| `commit open REV` | 明确要求独立阅读某一提交，按工作树和 OID 复用固定提交页 |
| `history scope all` | 恢复所有引用，保留文本、路径和时间条件 |
| `history filter clear` | 清除文本、路径和时间条件，保留引用范围和排序 |

例如工作树在 `main`，主历史只显示 `release` 并过滤 `docs/`。`latest` 选中 `release` 范围内第一条命中 `docs/` 的提交。`head` 定位 `main` 的 HEAD。若是全部分支，则第一条可能属于另一分支。日期优先和拓扑顺序均沿用应用实际行序，不取最大时间戳。`history list --limit 1` 在相同来源快照和条件下返回相同 OID，且不切页。

### `history latest` 的执行过程

1. 在应用端固定实例、运行代次、来源、活动工作树、起点页、主历史页、已应用查询和前台版本。模态窗口挡住交互、输入无法交接或目标查询尚在切换时，等待可安全处理或返回明确原因。不会关闭面板、清空输入或取消用户的查询。
2. 复用历史读取、分批加载和来源检查。只拿确定首条所需的数据。即使当前停在第 5,000 条附近，`historyWindow.start` 也可能大于零，当前窗口第一行不足以作答。已有有效首批可复用，引用或替换对象变化要重新核对。SSH 沿用相同语义，无须等全量计数。
3. 查询为空时返回 `empty_history` 或 `no_matches` 及生效条件，不自动放宽范围、不改原选择。读取失败也保留起点。提交前重新核对目标。用户在等待时换仓库、切页、改选择或条件，返回 `view_changed`，不把窗口抢回来。
4. 复用主历史，退出临时双选比较，单选目标，按需展开遮住它的合并，滚到首行。若详情最大化或隐藏，恢复到列表和详情可见，保留分隔尺寸、文件区和单双栏偏好。优先保留该提交仍有效的文件和阅读位置。若已在目标，只补足可见性，不重复建页或记访问。
5. 返回 `arrived` 前核对活动页、选中 OID、实际显示的详情 OID 和目标行可见。显示目标文件的首份 Diff 或当前适用的预览即可，统计、全部路径和剩余历史可继续读取。空提交、二进制或超限文件可用对应说明完成。若选中后详情失败，明确返回 `status: partial` 及已完成步骤，旧详情不能算成功。
6. 同一仓库只记一次有意义的访问，紧随其后的 `back` 能回到出发点。跨仓库明确返回原仓库与原页 ID，不把仓库内的后退栈混用。重启恢复落点与阅读状态，不重新执行 `latest`。

**实现取舍。** 现有 `history.main` 会激活首个标签并终止部分在途任务，`history.select` 依赖前台选择，`page.top` 只滚动。[现有源码展示](../internal/app/cli_ui_show.go) 对普通源码目标会新建比较页。建议新增应用级稳定命令 `history.latest`，在同一执行中复用历史查询、激活、选择、定位与详情交付逻辑。GUI 与 CLI 共用该命令。避免由 shell 顺序执行数个会互相改变前台的命令。

### 只读历史与分支审查

| 想问的问题 | 命令 | 精确范围 |
| --- | --- | --- |
| 历史页现在的第一条是什么 | `history list --limit 1` | 主历史生效范围与排序，从偏移 0 查。未打开的指定来源用新页默认值 |
| 当前工作树最近十条 | `history list --ref HEAD --unfiltered --limit 10` | `--ref NAME` 替换引用范围。`--unfiltered` 忽略页面的文本、路径和日期过滤。可另加 `--first-parent` 只沿第一父链读取 |
| 这个文件以前叫什么 | `history list --path PATH --follow` | 在查询范围内跟随单一路径改名，逐项返回当时的路径。显式查询条件在移除继承条件后应用 |
| 分支有哪些独有提交 | `history list --base BASE --tip TIP` | TIP 可达且 BASE 不可达。两端成对提供，与 `--ref` 互斥，不继承页面筛选 |
| 两个端点的内容差别 | `diff files BASE TIP --stat` | 直接从 BASE 到 TIP 比较。`diff read` 读取对应补丁 |
| 分支从分叉点引入了什么 | `diff files BASE TIP --merge-base` | 从唯一共同基点到 TIP。`diff read` 同义。无共同祖先或有多个最佳基点时说明原因，不能静默改成直接比较 |

所有结果回显实际范围、排序、工作树和解析后的 OID。后续阅读沿用这些 OID 或返回的引用。`search commit` 在历史范围上加条件，`search code` 缺省查 HEAD，可明确选 `--rev REV` 或 `--version index`、`--version worktree`。仅工作树可选 `--include-untracked`。默认按字面搜索，`--literal` 和 `--regexp` 互斥。返回是否搜索提交正文、是否包含未跟踪文件、跳过文件的数量与原因。后台命中可直接展示，`search select ID` 只操作当前页面已有结果快照。

## 6. 读取完整性与选区共读

### 读取窗口现场

`ui state` 是唯一的页面状态查询。默认仅返回当前仓库、来源、工作树、页面类型、模式、选中与实际显示目标、选区位置摘要、`readiness` 和可用的 `viewToken`，不带代码正文。无活动仓库时返回 `readiness: unavailable` 和原因。单条命令可以同时选择状态分组和一种正文范围。

```sh
xggitctl ui state --json
xggitctl ui state --selection --around 15 --include jobs,actions --json
xggitctl ui state --visible --json
xggitctl ui state --lines 100-150 --side old --json
xggitctl ui state --include history,files,diff,comparison --json
```

| 正文选项 | 同一次快照附带的内容 | 无法读取时 |
| --- | --- | --- |
| `--selection [--around N]` | `selectionToken`、`selection[].text`、范围、侧别、实际路径、版本、引用与 `context`。N 为上下各取行数，默认 0 | 无选区报 `no_selection`，不改读文件开头。多选分段，映射缺失说明原因 |
| `--visible` | `visible.segments[]` 只取当前文件阅读器实际可见的源码或 Diff 行，双栏分别给路径、侧别与行号。折叠区不自动展开 | 未确认绘制报 `viewport_unavailable`，非文本页报 `unsupported_page`。不截图、不读浮窗或私人草稿 |
| `--lines N-M [--side SIDE]` | `lines[]` 取已显示文档中指定侧的源码行，可以超出可见区。SIDE 取 `old` 或 `new`，双侧时默认活动侧并回显，单侧源码无需传侧别 | 越界或折叠导致所需内容未加载时明确报告，不换侧、不读 HEAD、不自动补 Git |

`--selection`、`--visible`、`--lines` 最多选一项。`--around` 只随 `--selection`，`--side` 只随 `--lines`。参数冲突报 `invalid_arguments`，不按最后一个参数覆盖。正文按第 6 节的预算标明完整性。选择和显示尚未一致时，仅状态查询可返回两者，正文请求报 `reading_pending`。续读必须绑定原文档版本，选区或可见区域改变时不悄悄拼接新内容。

| `--include` 分组 | 作用范围及返回内容 |
| --- | --- |
| `targets,panels,focus,actions,jobs,find` | 保留原有目标、面板、焦点、操作可用性、页内任务和查找状态。`jobs` 保留历史加载字段。正文选项不依赖 `targets` |
| `history` | 指定页面的生效条件、引用范围、排序、加载窗口、选择摘要、折叠。大选集用 `history list --selected` 分页，避免默认展开 |
| `files` | 当前详情的文件模式、过滤、加载范围、路径与侧别。要逐项读取用 `file list` |
| `diff` | 当前改动块、上下文、折叠区及可用操作，不展开补丁正文 |
| `comparison` | 旧新端点、父序号、比较方向、临时检查目标及差距选项 |

`--include` 接受逗号分隔的集合，顺序不影响结果。未知分组拒绝。已知分组在该页不适用时，`unavailableSections` 按组给出原因，其余字段仍返回。例如在 Todo 页查 `history` 不会悄悄改查主历史。要读取后台主历史，先用 `page list` 找到主历史页 ID，再用 `ui state --page ID --include history`。后台页只提供已加载的状态，不签发前台令牌，不推测原生选区或可见区域，显式请求正文返回 `view_not_foreground`。

应用在同一帧固定页面、所选目标、显示文档及所需原生阅读状态，再投影各分组。不得由 CLI 分别调用两次后拼装。一次读取期间若目标失效，返回 `view_changed`。任何组合都不能触发切换、滚动、加载、展开、写入或创建访问记录。

行列从 1 开始。文本列按 Unicode 码点计，精确文本的终点列不包含在选区里。整行引用的 `endLine` 含末行。多选按片段返回，跨折叠段分开映射，无映射片段给出原因和缺失数。返回当前选中文字和上下文时分别标记裁剪情况，优先保留选中内容。

### 文件、清单和补丁

- `commit files REV [--parent N] --stat` 与 `diff files OLD NEW --stat` 先给路径、新旧名、变更类型、增删统计和文件引用，统计未知不能写成 0。支持 `--path` 和 `--limit 100`。合并提交的父序号从 1 开始，默认第一父，返回实际父 OID。
- `file list` 查看当前文件面板，标明加载和过滤范围。`file list --rev REV` 查询版本树。`file read PATH --rev REV` 读固定版本，`file read` 读当前显示的文件，`--lines N-M` 限定范围。没有可用版本时不猜 HEAD。
- `diff read` 默认取当前显示文件的比较。可显式给两个端点和路径，或用 `--at-ref FILE_REF` 固定原文件及两侧。返回 `hunks[]`、片段序号、改动类型、两侧行号及可定位的行引用。删除行定位旧侧，新增行定位新侧，上下文行默认定位新侧。指定 `--side old --lines 42-45` 按旧侧源码范围取对应位置与行引用。不存在的侧明确报错。这个用法只属于新接口。
- `git read` 保留原精确读取。按 `--commit OID`、`--old OID --new OID`、`--version head/index/worktree`、`--scope SCOPE` 或 `--at-ref REF` 五选一。直接读 Git 目标时指定仓库，OID 用完整值。`--patch` 不与 `--lines` 或 `--side` 混用。旧响应出现 `truncated` 时，可用返回的文件引用从新 `diff read` 第一页重读，不能把旧前缀与新第一页拼接。

### 什么时候可以说读完了

新分页查询采用同一约定。示例表示还有下一页，当前批次读取成功。

```json
{
  "schemaVersion": 2,
  "status": "completed",
  "returned": 100,
  "totalKnown": true,
  "total": 233,
  "complete": false,
  "nextCursor": "example-next-page"
}
```

- 示例只列分页字段，省略了 100 条数据。`returned` 表示本批数据数，`totalKnown` 为真才使用 `total`。`complete` 表示从首批连续读取到本批能否覆盖整个请求范围。中间批为假，末批无遗漏才为真。显式范围外的内容不计遗漏。只有从首批到末批累计为零且查询完整时，才能报告无匹配。
- `nextCursor` 存在时保持原参数，用 `--cursor` 继续。游标绑定已解析来源、版本、查询、排序、比较参数和内容快照。重复同一页结果稳定，翻页不重算整份 SSH 清单。`--limit` 只限制返回数量，`history load next` 才扩展界面。运行结束或快照回收后返回 `cursor_expired`。
- 正文和补丁每批沿用 200 行、32 KiB 上限，另受总响应预算限制。优先按完整改动块分段，单块或单行太长也提供续读位置，按 UTF-8 边界切开。返回片段序号、字节范围、两侧行号，标出重复上下文。续读相同快照不漏字、不重复正文。可变内容改变时停止。
- 无法继续时仍返回 `complete: false`、`reason` 和受影响条目。二进制、编码不支持、超限、权限或来源错误、纯重命名、子模块分别说明。清单列完不等于所有文件审完，按每个文件的状态另计。AI 必须报告未覆盖部分。
- JSON 用于有界阅读。CSV 或原始补丁显式用 `--format`，原始字节与 `--json` 互斥，导出路径由调用方处理。不能将不完整输出标成导出成功。

## 7. 导航、可见性和任务

### 从位置引用展示到窗口

`ui open REF [--mark TEXT]` 在同一次执行中核对引用、复用或打开同版本页面、定位行并按需标记。跨仓库操作要显式指定已打开的目的仓库。返回实际端点、路径、侧别、行、是否复用页面、可见性和新的 `viewToken`。若只展示成功而标记失败，返回 `partial` 和已完成步骤，只需在核对后补标记。此操作不发表讨论。

- 单步操作由应用固定起点。脚本依赖先前观察时可传 `--if-view TOKEN`。指令指向“现在仍选中的内容”时再带 `--if-selection TOKEN`，同一文件改选也要拒绝。对“刚才那段”则使用原引用。后台历史补读本身不能使已确认的正文位置失效。
- `ui mark list` 找回当前页各组，`ui mark get ID` 查询指定组。`ui mark set --at REF [--label TEXT]` 可重复指定，最多 8 项。替换用 `--group ID --revision N`，清除用 `ui mark clear ID --revision N`。各组互不覆盖，不能按共享作者自动清除其他调用者的标记。
- `ui find` 作用于提交表和 Todo 列表，`reader find` 作用于正文。列表定位用 `ui find mode locate`、`ui find set --query TEXT`、`ui find next`、`ui find previous`。支持切回 `filter`。普通历史的定位覆盖整个已筛选范围，比较表和 Todo 限当前列表。只读检索用 `history list --expr`。两种历史模式共用 `ui find`、`ui filter` 的结构化条件操作。用 `--wait` 等待匹配，按 `ui state --include search` 区分搜索进度和后台补全，详见[历史搜索与界面操作](cli.zh-CN.md#历史搜索与界面操作)。
- `ui state --wait --until target-ready` 等待选中位置可读，`--until history-idle` 等待列表补读结束，`--after-view TOKEN` 等指定现场发生变化。等待条件互斥，绑定原运行及目标。超时说明阻塞原因，等待过程不切页。

### 一次定位的结果

新导航命令默认等到所请求的效果落地，命令行可以直接串联。`--no-wait` 返回已接收的 `operationId`，`--wait` 明确等待，`--timeout 10s` 设置总等待期限。超时只停止等待，不自动重发或取消。`ui result ID --wait` 续查同一次操作。等待 SSH 等慢任务时分段查询，不能把单个 HTTP 请求的超时当作任务失败。

```text
$ xggitctl history latest
demo / main · 主历史 · 全部引用 · 日期优先
72c908a  修复空列表的键盘定位
已选中并显示 · 还在加载其余历史
```

```json
{
  "schemaVersion": 2,
  "command": "history.latest",
  "status": "arrived",
  "operationId": "op-17",
  "repoId": "repo-1",
  "sourceId": "src-1",
  "worktree": "/example/demo",
  "page": "page-1",
  "viewToken": "example-view",
  "kind": "history",
  "scope": {"mode": "all", "order": "date", "filters": []},
  "selectedTarget": {"commit": "72c908a0417b970f4713f60f3ed32d975c9f6561"},
  "displayedTarget": {"commit": "72c908a0417b970f4713f60f3ed32d975c9f6561"},
  "rowVisible": true,
  "readiness": "ready",
  "historyWindow": {"start": 0, "loaded": 50, "totalKnown": false, "hasMore": true}
}
```

新命令的 `arrived` 表示确认界面落点，`completed` 表示查询或写入成功，`accepted` 仅表示已接单。旧命令保留各自的业务状态，例如标记查询的 `current` 和清除后的 `cleared`。相同目标可返回 `changed: false`。`readiness` 针对请求目标，整体加载状态看 `historyWindow`、`jobs`、`partialList` 和 `statisticsLoading`。历史在补读不妨碍查看第一条。等待期间 `selectedTarget` 与 `displayedTarget` 可能不同，不能对旧文件误执行 `file select` 或 `diff next`。

`ui result OPERATION_ID` 续查时同时给出当时的 `arrivedTarget` 和此刻的 `stillCurrent`。用户随后切页不会抹掉已完成的回执，AI 也不能将原结果说成当前窗口。未收到绘制确认时标明 `pending_paint`，不可报告已可见。

`task list` 与 `task cancel OPERATION_ID` 按实例、运行代次、原执行和任务代次核对。仅允许取消可取消的 CLI 读取，不能笼统取消当前页的用户操作。取消请求与最终取消分开报告。已提交的协作写入单独查收据。重启或回收后短期操作 ID 明确过期，不自动重放。

## 8. Todo、讨论、署名与重试

### 先明确要创建哪种对象

| 目的 | 首选命令 | 实际效果 |
| --- | --- | --- |
| 新建事项 | `todo create --repo ID --title TITLE` | 新建仓库 Todo。追加 `--type composite --item REF` 创建组合事项 |
| 在固定代码位置开讨论 | `thread create --at-ref REF --body-file FILE` | 新建话题及首条评论，校验内容版本和行。旧 `todo create --at-ref` 保持这一效果 |
| 在事项下另开话题 | `thread create --todo TODO_REF --body-file FILE` | 新话题，保留旧 `todo reply TODO_REF` 省略父评论时的行为 |
| 回到已有讨论 | `thread reply THREAD_REF [--parent COMMENT_REF] --body-file FILE` | 明确目标话题，省略父评论时回复根评论。旧 `todo reply` 仍支持原目标及父评论 |
| 调整组合引用 | `todo update REF --if-revision N` | 追加 `--add-item REF`，或用 `--remove-item NUMBER`、`--move-item NUMBER --position N`、`--edit-item NUMBER --note TEXT`。保留 `--excerpt`。不覆盖原讨论正文 |
| 查写入结果 | `receipt get --repo ID --request-key KEY` | 只查原收据，不发表。返回实际对象类型、所属对象、引用、公开编号和修订 |

### 从讨论读取代码，再按需要行动

```sh
xggitctl todo show "$TODO_REF" --source --json
xggitctl git read --at-ref "$LIST_REF" --cursor "$FILE_CURSOR" --json
xggitctl diff read --at-ref "$FILE_REF" --json
```

第二条只在还有下一页且未找到目标路径时执行。读完后，只有用户要求展示才用 `ui open`。若用户明确要求回复某条评论，从该评论的 `thread` 和 `ref` 取目标，用最新观察到的讨论版本约束回复。

```sh
xggitctl todo show "$THREAD_REF" --json
xggitctl thread reply "$THREAD_REF" --parent "$COMMENT_REF" --body-file reply.md \
  --if-discussion-version "$DISCUSSION_VERSION" --request-key "$REQUEST_KEY" --json
```

### 如何接续已有命令的结果

| 任务 | 必须区分的字段和行为 |
| --- | --- |
| 认出同一仓库 | `status.repositories[].id`、`ui state` 的 `repository` 与新命令的 `repoId` 都表示目录条目 ID。实际读取来源另用 `sourceId`。旧字段继续返回，不把来源 ID 填进仓库字段 |
| 翻事项或评论 | `todo list` 的 `items[].ref` 可直接传 `todo show`。两者各用自己的顶层 `nextCursor`，保持原目标、过滤、页大小等条件。评论在 `comments[]`，组合事项详情的 `items[]` 是直接引用的条目 |
| 展开组合条目 | `todo show REF --item NUMBER --source` 取 `items[].number`，不取数组下标或被引用对象的编号。结果看 `selectedItem` 和 `sourceRead`。修改顺序、引用或备注时取所属事项的 `item.revision` 传 `--if-revision` |
| 读取来源 | 已有 `item.sourceRef` 可直接交给 `git read --at-ref`。用 `todo show --source` 时即使退出码为 0，也只在 `sourceRead.status == "current"` 时按当前来源继续。`none` 表示没有记录的来源，`source_changed`、`source_unavailable` 要说明原因，不代换为 HEAD |
| 翻 Git 清单 | 从 Todo 开始取 `sourceRead.sourceRef` 和 `sourceRead.nextCursor`，从 Git 开始取 `source.sourceRef` 和 `source.nextCursor`。固定清单引用，后续从 `git read` 返回的 `source.nextCursor` 继续，直到缺省或为空 |
| 取文件和行 | 在对应的 `files[]` 中按仓库相对路径取 `ref`。直接文件或行目标用对应的 `ref`。可比较的文件用 `--patch` 或 `--side new --lines N-M`，分别读 `source.patch` 或 `source.lines[]`。固定行锚点按原范围读取，不叠加换侧、换行或补丁参数 |
| 回复与等待 | 只有 `replyTarget.available` 为真才可回复，使用 `replyTarget.ref`。回复某条评论时附加该条的 `comments[].ref` 作为 `--parent`。已归档事项和已解决话题仍可能不可回复。删除 `replyTarget.authorized`。等后续变化用详情顶层 `revision` 传 `--since`，不用 `item.revision` |
| 前台展示 | 从 `ui state --include targets,actions` 核对仓库、`readiness` 和相应的 `actions["ui.open"]` 或兼容入口 `actions["ui.show"]`。面板区域、选区和文件引用用途不同，`targets[].ref` 不保证可读 Git 或可建讨论。在目标旁列出支持的动作，执行时再次核验 |
| 查找和标记 | `ui open`、`ui show`、`ui mark set` 使用页面顶层 `viewToken`。列表查找从 `ui state --include find` 取 `find.viewToken`，下一次使用 `ui find` 回包顶层的新 `viewToken`。普通历史可从 `ui state --include search` 取 `search.viewToken`。清空用 `ui find clear` 或 `ui filter clear`。更新或清除标记取 `group.number` 和 `group.revision`，可见性看 `group.items[].visibility`，`pending_paint` 表示尚未确认绘制 |

筛选完成与详情就绪可以分开。连续编辑使用同一列表的查找令牌。详情到达后，打开和标记应按最新页面状态核对目标。换页、改选提交或更改范围后，调用方须重新观察。服务端不会为过期请求换令牌重发。各列表的依赖见[页面和查找令牌](feature-state-contract.md#页面和查找令牌)。

### 署名与一致性

- 首次实际写入时建立共享 CLI 作者。`--author` 只设本次显示名，默认 `CLI`，界面保留 CLI 来源。所有新调用共用作者，不能按进程隔离修改。同名不获得旧作者编辑权。保留 GUI 与旧作者的历史编号、署名和正文。只返回已发布内容，不返回个人草稿、撤回前正文或原始编辑记录。
- `author list --repo ID` 查询可提及作者。`todo list --author-number N` 按公开号过滤。`--mentions-me` 指共享 CLI 作者，尚未建立时返回空集并说明。显式 `--mention NUMBER` 按公开作者号处理。
- `--if-revision` 校验被改的对象。回复可带 `--if-discussion-version`，使用 `todo show THREAD_REF` 的 `discussionVersion`。新评论、编辑、解决或重新打开该话题均使其变化，无关仓库变化不应引发冲突。`--since` 仍用于增量读取。三个值不能互换。
- 便捷编号只在明确仓库内解析。自动化写入应在发送前生成唯一请求键，固定实例、仓库 ID、完整目标、署名与正文。未传键时 CLI 自动生成。回应或已知失败中单列 `requestKey`。请求键和相同载荷返回原收据，改动载荷报 `request_key_conflict`。重试先查原收据，再检查可变目标和修订，避免成功写入让自身重试产生冲突。
- 响应丢失时，`receipt get` 只查原实例、仓库和键。明确区分 `committed`、`pending` 和 `not_found`，未发现记录不能单独证明未提交。仅可按原参数与同一键续试，不能按新的前台仓库、变化后的文件内容或新生成的键重发。禁止自动降级为顶层回复。

## 9. 输出、失败与恢复

`--json` 即使出现在参数末尾也要在参数错误时生效。成功写 stdout，失败写 stderr，分别只输出一个 JSON 文档。进度和人类提示不混入数据。`error.recovery` 只描述可供检查的查询及参数，不包含可直接执行的 shell 字符串。`retryable` 表示原请求是否适合按同一目标重试，不授权任何自动写入。

```json
{
  "schemaVersion": 2,
  "status": "failed",
  "error": {
    "code": "view_changed",
    "message": "等待历史时用户已切换标签",
    "reason": "page_changed",
    "retryable": false,
    "recovery": {"effect": "query", "command": "ui.state", "arguments": {}}
  }
}
```

| 退出码 | 含义 | 脚本应对 |
| --- | --- | --- |
| 0 | 成功或异步接收 | 按子命令检查结果。读到讨论不代表来源有效，接收操作不代表已到达 |
| 2 | 参数错误、旧参数已移除 | 查命令级帮助，不执行操作 |
| 3 | 应用不可用、实例变化或版本不兼容 | 检查应用、开关和配套 CLI |
| 4 | 保留旧权限错误编号 | 新协议无需客户端授权，不复用此码 |
| 5 | 目标歧义、空结果无法定位、视图或修订过期 | 返回候选、范围或当前版本，重新确认目标 |
| 6 | 读取失败、被取消、只完成部分步骤 | 查 `error.code`、`completedSteps`、实际落点和 `operationId` |
| 7 | 等待超时 | 续查原操作，讨论等待沿用原 `--since` |

- `cursor_expired` 重开原查询，`source_ref_expired` 重新解析原讨论或 Git 目标，核对版本后再取引用。不能用新游标续接旧清单。
- `view_changed`、`target_changed` 重新观察目标，`revision_conflict` 重读对应事项或标记组。不得只换新令牌或新修订号强行覆盖。
- `wait_timeout` 携带 `operationId` 时用 `ui result`。讨论等待超时沿用原 `--since`。发表结果未知时保留同一实例、仓库、完整引用、请求键和参数，不自动换键再发。
- `request_key_conflict` 查明原请求与本次内容的差异，`parent_mismatch` 重新核对父评论所属讨论。不能去掉父评论后改发顶层回复。

## 10. 状态归属和恢复

| 状态 | 默认与归属 | 保存、恢复与查询 |
| --- | --- | --- |
| 本机连接 | 应用设置，默认关闭 | `settings.apply` / `automation.configure` 保存成功后生效。`automation.status` 查询实际启停与错误。连接密钥和运行代次不复用 |
| 活动仓库、工作树、标签及访问轨迹 | 仓库工作区，默认当前活动目标 | `repo list`、`worktree list`、`page list`、`ui state`。沿用工作区切换与恢复，后台查询不记轨迹 |
| 历史范围、选择、折叠、列表位置 | 各历史页，沿用 GUI 默认 | `ui state --include history` 返回生效范围、排序、窗口、选集和折叠摘要。大选集分页。重启按已存 OID 读取，不保存“永远追最新” |
| 文件和比较 | 页面、文件、版本与侧别 | `ui state --include files,diff,comparison` 区分已选和已显示。切文件恢复原页阅读位置，不把旧正文归给新选择 |
| 讨论与署名 | 仓库内已发布对象，默认 CLI 署名 | 保存对象、公开编号、署名和收据。`todo show` 读取实际修订，`receipt get` 查持久收据。重启不续写或重发 |
| 快照、游标、令牌、标记、在途任务 | 当前运行，初始为空 | `ui state`、`ui mark get`、`ui result`。换页或换内容重新判断有效性，重启不重放 |

新命令使用公开路径的点分形式作稳定标识，例如 `history.latest`、`ui.state`、`ui.open`、`diff.read`、`receipt.get`。公开 ID 与 GUI 内部 ID 分开映射。现场查询和单次等待不写应用设置。保存失败保留上次有效文件，并报告已经显示或提交的真实结果。追加的选区令牌、游标及可见性都在当前运行中重新生成。

## 11. 迁移与兼容

当前 [CLI 入口](../cmd/xggitctl/main.go) 对外主要提供 `status`、`context add`、`ai register/rename`、`todo`、`git read`、`ui state/show/result/find/mark`。[协议 v2](../internal/automation/cli.go) 校验客户端凭据，服务端还在 Git、UI、标记、讨论、作者和异步完成阶段重复核对。仅删除设置页会留下无法使用的接口。

| 现有内容 | 提议处理 |
| --- | --- |
| `status`、`--verbose`、`--json` | 保留入口与 `repositories[].id`，增加当前目标、协议与能力。新结构不再返回授权等级，也不把“运行中”伪装成 `authenticated: true` |
| `--instance`、`--state-dir` | 保留高级实例选择和隔离测试用法，遵守构建固定目录约束。默认自动发现 |
| `--context`、`context add`、`ai register/rename` | 旧调用明确报 `context_removed` 或 `author_registration_removed`，给出替代写法。不得静默忽略旧目标后操作日常实例 |
| `git read`、`todo`、`ui` | 除已移除的授权字段和选项外，保留原调用形状、来源引用和业务字段，新增简写共用实现。旧 `ui show` 继续按 REF 展示，旧异步用法保留，显式 `--wait` 仍有效。新高层导航默认等待 |
| `todo list` 范围 | 原先省略仓库会合并所有获授权仓库。取消授权后默认当前仓库，显式 `--all-repos` 才合并未归档仓库的已发布讨论，只读本机讨论库。完整 REF 自带目标，跳转到其他仓库时要求显式指定目标仓库 |
| 客户端凭据文件、授权记录与历史作者 | 新协议不再读取旧密钥授予权限，不自动删除用户文件。保留旧存储可回退及历史对象引用，另给一次性清理说明 |
| 升级与回退 | 建议本机传输协议升到 v3，新 JSON 使用 `schemaVersion: 2`，与传输协议独立演进。旧 CLI 与新应用混用明确报版本不匹配，不在原端点兼容旧凭据写入。升级前后同一讨论引用保持有效 |

`ui show` 的异步结果保留 `queued/running` 等已有阶段。`git read` 的 `source`、`todo show` 的 `sourceRead` 与旧标记回包结构保留，不能把两种来源字段直接互换。新帮助首推 `ui open` 和明确的 `thread` 动词，旧脚本遇到破坏性变更要有对应迁移提示。应用升级与降级均保留历史讨论、引用、作者、公开号和已保存收据。迁移验证失败时关闭 CLI 并报告原因。

## 12. 交付顺序

| 阶段 | 用户可以完成的事 |
| --- | --- |
| 0 | 先以帮助、接口样例和任务验证设计，不改变现行版本 |
| 1A–1D | 免客户端授权连接、历史最新、选区解释、完整补丁、精确展示和可核实的讨论写入 |
| 2A–2B | 分支审查、搜索、工作树与工作区、双端比较、文件树、Blame 和阅读控制 |
| 3 | 复杂历史与比较、特殊对象、预览和协作扩展 |

[开发计划](xggitctl-plan.md)规定每一步的依赖、工作范围、验收和回退。[功能对照表](xggitctl-coverage.md)列出全部内部命令的用途和阶段。这里的接口与示例均为目标设计，不能据此推断当前版本已支持。
