# 详情、文件与正文

[功能状态约定](../feature-state-contract.md)的分页，写法和共同规则见该页。结构变化时直接改写对应段落。

## 提交详情和完整提交信息

- `detail.mode` 和 `file.side` 属于页面当前阅读目标。默认使用变更列表和新侧，冲突文件可选择工作区、基准、我方或对方。用 `ui.state` 中的 `reading`、`detailMode`、`pendingDetailMode`、`availableFileSides` 和 `contentMessage` 区分请求与已显示内容。切换或重启只恢复已生效的模式和版本。未完成的选择不入存档，工作区计数从新读取计算。
- `layout.detail` 改变页面的详情放大状态。默认不放大，随页面恢复父提交、储藏分量、信息区展开、位置与详情布局。查询 `detailFocused`、`detailsVisible`、`detailsAvailable` 和 `commitInfoOpen`。切换文件不改变页面布局。
- `message.open` 打开应用级的完整提交信息，默认关闭。查询 `panels.commitMessage` 和 `commitMessage`。切换或关闭来源页不改变面板，恢复保存的提交、开关和滚动位置，不重放打开动作。上述四条命令都不写全局偏好。

## 正文、文件选择与各处文本阅读

- `file.select`、`file.load` 与 `file.view` 作用于指定页的当前文件。用 `ui.state` 中的 `fileRequest`、`fileState`、`selectedTarget`、`displayedTarget` 和 `content` 核实请求与实际显示状态。文件未就绪时继续显示上一次成功内容，取消和失败不发布新路径。扩大的文件读取上限只对本次操作生效。
- 源码的顶行与行内偏移随原页面和文件保存，默认在文首。切页、换文件返回或重启时按原文档的行锚点恢复。缩小字号或增大宽度后，超出当前行高的偏移回到原行行首。旧记录没有有效锚点时沿用纵向坐标。显式用 `xggitctl file open --line` 指定的行和 `content.goto.apply` 仍优先。恢复不重放命令，不增加设置。用 `ui.state` 的 `visible.lines` 核对可见行。
- `diff.context`、`diff.expand`、`diff.navigate`、`image.zoom`、`markdown.toc` 和 `markdown.diagram` 分别由 `diff`、`imageZoom`、`imageFit` 与 `markdown` 反映。上下文默认继承设置，图片默认原尺寸，目录关闭，图表默认显示图形。页面保留显示选项，阅读位置按文档恢复。换文件或重启时先核对文档和块摘要，再安装保存值。
- `reader.control`、`content.find`、`content.find.move`、`content.find.close`、`content.goto`、`content.goto.apply`、`content.goto.close` 与三条 `diagnostics.find` 系列命令只改变所属文档或面板的阅读状态。用 `readers`、页面 `content` 和日志摘要核实。默认查找和跳行关闭，未提交文本按原草稿规则保存，恢复不触发定位或焦点请求。上述命令均不增加全局设置。

## 文件树地址与阅读侧校验

文件模式和已加载范围属于页面，活动 Diff 侧属于当前文件的阅读位置。默认沿用页面原有模式、目录按需加载和新侧阅读规则。切换文件或页面后按对应内容计算地址和令牌。重启恢复保存的目标和阅读位置，装入目录后重新生成文件清单。令牌、链接及目录修订不写入设置，不重放选文件、展开目录或切侧命令。

使用 `detail.mode`、`files.scope`、`file.select`、`reader.control` 和 `ui.show` 验证。核对 `ui state --include files` 的 `files.mode/count/path`、`displayedTarget.side/version`、`relations.displayed` 和 `viewToken`。固定版本树中 `ui/current/files` 与 `files/selection` 的同一路径给出相同的 `blob` 地址。列表更新或活动侧变化后，带旧令牌的操作返回 `view_changed`，不改变当前选择。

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

## 单文件目标和延迟恢复

`ui.show`、`search.open` 打开的单文件范围属于标签，工作区保存为可选的 `SinglePath`。默认空值，旧工作区沿用原范围。刷新、切页和重启保留该路径；完整比较仍可在不同文件间导航。最近记录对限定路径的比较保存侧别。无新增应用设置。只恢复已保存的目标和阅读位置，不重放打开、定位或发表评论。

`comment.locate`、`file.history`、`file.blame` 和 `navigation.recent.open` 命中正在恢复的页面时协调读取。核对版本、路径或评论上下文后才激活，失败和取消时保留原前台。用 `ui state` 的 `page`、`readiness`、`displayedTarget`，以及 `file list --all` 的 `total` 和 `items[].selected` 检查页面、文件范围及版本。

## 文件清单续页与标签读取

`file list` 默认按当前页面的文件栏返回 50 项，`--limit` 支持 1 至 200 项。使用 `--cursor` 传递上一页的 `nextCursor`，或用 `--all` 汇总。查询字段包括 `items[].selected`、`total`、`returned`、`complete`。切换文件、页面、比较对象、过滤、布局和排序或重新加载后旧游标可能返回 `cursor_expired`。重启后需从头查询。指定 `--rev` 时读取对应版本树。

`tag list` 的 `oid` 和 `targetType` 描述最终对象，`objectOID` 标识标签引用直接指向的对象。跟随 `address` 读取非提交标签详情时，若标签改指则返回 `source_changed`。文件清单及标签详情均为只读查询，不切换页面或改变选中项。续页信息只在请求间传递，不新增设置或工作区状态，恢复时不重放查询。

## 变更中同名的文件与目录

同一路径在比较两侧分别为文件和目录时，文件行与目录行独立。页面的选中文件与目录展开状态分别通过 `file.select`、`tree.expand` 操作，两者使用相同的仓库相对路径。切换文件按原规则展开父目录。切页及重启恢复原路径和展开集合，行标识随当前树重建，不重放命令，不新增设置或默认值。

`ui state --include files` 的 `files.path`、`files.count` 与 `file list` 的 `path`、`selected` 均按文件统计。无过滤、未截断时，每项变更只出现一次，`file next` 和 `file prev` 与列表同序。折叠、排序、文件夹优先和布局不改变变更集合。`diff read --at-ref` 按文件地址只读取目标变更。

## 变更和文件树排序

文件列表属于标签，初始过滤为空、按树显示、目录按需读取。`files.filter`、`files.scope` 和 `files.layout` 管理过滤、已加载或全部路径、树或路径列表。切换文件保留这些选择，切页使用各页的值。查 `filesView` 的 `filter`、`scope`、`layout` 和 `pending`。等待全路径时新输入立即生效，路径到达时保留该输入。清空过滤还原显式展开的目录。

`tree.expand` 的文件分支记录展开选择，`tree.retry` 只重读失败的目录。查 `expandedDirectories`、`fileDirectories`、`fileDirectoriesOmitted` 和 `directoryRead`。重启直接安装保存的选择与位置，按需重读内容，不重放展开和重试。读取任务、失败、统计和目录缓存不写入设置或工作区。`files.columns` 按标签类型共享，拒绝尚未恢复的页面。

排序属于页面。新页及旧快照使用默认顺序，文件夹优先关闭。同一页面的变更和文件树共用选择，切换文件、提交或布局时保留。路径列表停用文件夹优先并记住其值。工作区恢复直接安装 FileSort 和 FilesFoldersFirst，不写应用设置，不重放菜单或目录命令。

“排列”菜单和命令面板共用 `files.sort`，至少指定 `sort`（`default`、`name`、`name-desc`）或布尔值 `foldersFirst` 中的一项。省略项保持原值，可传 `projectionToken` 拒绝过期操作。成功发布 `files.view.applied`。排序改变时从列表顶部查看新顺序，保留当前文件、正文、过滤和展开集合，不读取新目录。查询字段为 `filesView.sort`、`filesView.foldersFirst` 和 `filesView.layout`。本机 CLI 通过 `ui state --include files` 查询相应的 `files` 字段。默认顺序下 `file list`、`file next`、`file prev` 同样按目录层级遍历过滤后的已加载文件，包括已折叠的子树。箭头与图标仍使用 `tree.expand`，不新增独立状态。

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

## 各阅读器自动换行

在「设置 → 阅读与 Diff」用 `settings.edit` 编辑下表所列字段，`settings.apply` 保存。字段值是字符串 `"true"` 或 `"false"`。取消丢弃草稿，打开中的设置草稿随工作区保存。全新安装六项默认关闭。`ui.state.layout` 以同名布尔字段返回六项生效的应用设置。

| 设置字段 | 生效范围和恢复 |
| --- | --- |
| `diffWrap`、`sourceWrap` | 新页默认值。当前标签可在「本页查看选项」独立修改两项，命令为 `editor.configure`，使用 `scope: "page"`、目标页、`wrapEditor: "diff"` 或 `"source"` 和布尔值 `wrap`。单栏、双栏共用 Diff 选项。切文件或切视图沿用该页选择，派生页复制来源页选项，重启直接恢复。每页的 `effectiveOptions.Wrap`、`effectiveOptions.SourceWrap` 分别返回 Diff 与源码的实际值。 |
| `blameWrap`、`searchContextWrap` | 应用设置，保存后对已打开和以后打开的页面生效。Blame 仅折排代码列，搜索仅折排上下文。选择、定位和高亮继续使用 Git 的逻辑行号与原始文本。 |
| `markdownCodeWrap`、`commandOutputWrap` | 应用设置，跨文件、标签及重启沿用。前者控制预览里的代码块和 Mermaid 源码；后者控制命令面板的只读结果。Markdown 普通段落、可编辑的命令定义和诊断日志沿用原有规则。 |

327 的共享 `Wrap` 在设置、页面和未提交的设置草稿中同时作为 Diff 与源码的初始值。两值相同时继续兼容旧页面的存储格式和撤销回执。旧命令 `editor.configure` 只传 `wrap` 或 `settings.edit` 使用旧字段 `wrap` 时仍同时修改两项。一个设置请求同时指定旧字段和新的 Diff 或源码字段会整笔拒绝。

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

## 变更与工作区辨识

本轮不增加设置或稳定命令。以下字段属于 ui.state.repositories[].pages[]。重启、切页、切文件沿用页面及文件既有恢复合同，直接安装已保存的目标，不重放选择、导航、复制或清除操作。

| 对象 | 命令与状态 | 默认和恢复 |
| --- | --- | --- |
| 文件名、统计与变更说明 | files.layout、file.select、files.filter、clipboard.copy，对应 filesView.layout、filesView.filter、file、contentMessage | 后缀与提示由当前清单和所读文件派生，默认过滤为空，清除过滤显式提交空查询。 |
| 选择、引用及比较 | history.select、comparison.swap、comparison.configure、history.locate，对应 selectionState.count、selectedCommits、comparison、comparisonOptions.parent | 数量、折叠引用和当前基准随已有选择和父序号重建。菜单切换基准，链接定位历史，两者各自生效。 |
| 身份和父提交 | layout.panel、identity.search、clipboard.copy，对应 commit、comparisonOptions 和命令回执 | 只读提示不保存，复制父提交沿用 kind=hash 和完整目标。无关或失效目标沿原准入拒绝。 |
| 工作区范围和重名页签 | workspace.open、page.activate、comparison.configure，对应 id、title、scope、workingCounts | 新页默认未暂存，范围随页面恢复。修饰标题不覆盖原始标题。workingCounts 是只读快照，键为 staged、unstaged、untracked、conflicts、all。默认未知，不持久化，重新读取清单后可用，缺失键不代表零。查看全部仅由用户主动选择。 |
| 冲突文件 | file.side，对应 availableFileSides、reading.side、reading.sourceRevision | 文件默认工作区版本，切换沿用已有阅读恢复规则。缺失的版本显示原缺失提示，选择不解决冲突。 |
