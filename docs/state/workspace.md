# 应用、工作区与仓库

[功能状态约定](../feature-state-contract.md)的分页，写法和共同规则见该页。结构变化时直接改写对应段落。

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
- **恢复。** 下次启动把上次留下的记录归档，恢复通知历史之后追加一条未读提示，写明文件位置。一份记录只提示一次。提示随工作区一起保存，保存之前又崩溃，或工作区当时不能保存，下次就不再提示，记录文件仍在。提示不算当前错误，不影响更新后的启动检查，也不重放操作。
- **命令与查询。** 没有新命令。提示用 `notification.history` 标为已读或清除，用 `clipboard.copy` 复制。查 `ui.state.notifications` 的 `count`、`unread`、`hasUnreadError`。
- **内容。** 第一行是版本、构建号和启动时间，其后是 Go 运行时的原始输出，可能含仓库路径。只留在本机，保留最近五份。强制结束进程和断电不产生记录。

## 仓库撤销与重做

| 归属 | 保存与恢复 | 命令与查询 |
| --- | --- | --- |
| 每个仓库的两侧操作栈 | 初始都为空。工作区沿用 `Undo` 和 `Redo`。切仓库显示其自己的栈，切页或切文件保留原目标，恢复只安装记录，不重放操作，不自动继续组合。没有新增设置或单独的页内状态。 | `history.undo` 与 `history.redo` 作用于前台仓库。操作历史按钮、菜单和命令入口共用处理器。查询 `ui.state.repositories[].undo` 的 `pastCount`、`futureCount`、`nextUndo`、`nextRedo`、`busy`、`digest` 和 `token`。 |
| 执行与关联 | 任务、连接、取消回调和忙碌状态只在本次运行有效。组合和实际回执关联随载荷保存。无关联的旧记录仍按载荷核对。移动成功而保存失败时报告失败，已经发布的实际效果保留。 | 可选 `projectionToken` 使用查询的 `token`，过期则在执行第一步前拒绝。端点可查 `kind`、`payloadKey`、`groupRemaining`、`origin` 与 `latest`。组合进度查 `commandSequences`。 |

收藏只恢复成员变化，设置与栈配对保存。筛选或范围读取失败、取消和结果过期时不移栈，保留已发布的列表和后输入的草稿。重新打开页面使用原位置和新实例。再次关闭前核对页面仍是当前非主页，导航和输入与保存的页面相符。

## 本地更新被跳过

手动和自动检查都执行 `updates.check`。本地包无效时继续查远程源，取消时停止。面板读取 `updates.localRejected`，成功回执的 `update.checked` 同时报告该标志和远程结果。两端均失败时仍报告远程错误。本地拒绝提示属于当前应用进程，默认关闭，切换页面或文件不影响它，下次正常检查会清除。它不进入设置或重启快照，恢复工作区不会重放检查。

检查失败保留远程候选，撤销旧本地候选。安装前复核失败同样撤销本地候选。两条命令在实际撤销时发布 `update.offer.invalidated`，清空 `updates.candidate` 和 `updates.candidateBuild` 并使旧令牌失效。复核失败保留原 `updates.transactionId` 和恢复入口。重启按源恢复最近检查摘要与远程版本提示，本地可用标记仅来自当前进程已验证的候选。自动失败时根据 `updates.latestCheckOutcome` 提示重试，用户通过原检查命令重试。安装失败不改写检查历史。

## 目录选择与仓库管理

本轮不增加设置或存档字段。以下面板属于应用，切换仓库页面或文件不另存一份。重启按已有工作区和草稿规则恢复，不重放目录读取、打开、探测、移动、归档或删除。

- 目录窗口默认关闭。打开时默认无选择、空过滤、名称升序，关闭或重启释放本次选择、待前往地址和错误。只沿用原有按来源保存的访问历史。用 `repo.browse` 的 `address`、`go`、`filter`、`select`、`enter`、`sort`、`refresh` 等模式浏览。查 `ui.state.repositoryBrowser` 的 `address`、`path`、`names`、`query`、`selected`、`sort`、`showHidden` 和新增的 `ready`、`missingSelection`、`target`。进入目录后还需 `repo.open`、`repo.ssh.open` 或浏览器 `choose` 才会打开仓库或填写管理草稿。
- `repo.source.configure` 切换来源时，工作区连同所选来源保存管理窗口的草稿。从未建立草稿表时保留 `null`，已用完最后一条草稿时保留 `{}`。普通窗口快照仍写出对象。恢复只安装窗口值，不执行切换来源的命令。
- 管理面板按原规则恢复筛选、选中项、阅读位置和草稿。查 `ui.state.catalog.panel`、`data`、`token`、`interactionError`。显示筛选外条目用 `catalog.filter` 清空查询，必要时范围改为全部。已保存的共享配置按 `catalog.section`、`catalog.filter` 和 `catalog.profile.select` 查找，编辑用 `catalog.profile.draft`。仓库选择和编辑用 `catalog.select`、`catalog.draft`，打开已保存来源用 `catalog.activate`。保存或组内移动沿用 `repo.source.configure`、`catalog.edit`。关闭、归档、恢复及删除沿用 `catalog.close`、`catalog.remove`、`catalog.restore`、`connection.remove`、`execution.remove`。确认菜单默认关闭，确认状态与交互错误不持久化。
- SSH 表单沿用 `repo.ssh.dialog`、`repo.draft`、`repo.ssh.probe`、`repo.ssh.open`，查 `ui.state.panels.ssh`、`ui.state.inputDrafts.ssh`、`ui.state.sshProbe`。端口和路径提示从草稿计算，滚动与焦点只在当前表单生效。

## 主窗口任务进度

进度浮层属于当前应用运行，默认隐藏。打开仓库、导出、页内读取及仓库定位等任务持续满 250 毫秒后，可显示在主窗口右下角的通知图标左侧，完成即收起。切换页或仓库时按当前页和仓库重新选择，应用级任务仍可显示。浮层和显示计时均不保存，重启时从新任务开始。大合并文件清单、行数和专用面板的进度继续在各自位置提供。

`ui.state.activity.progress` 返回当前可显示任务的名称、身份、代次及取消请求。界面发布其中的 `task.cancel`，诊断导出沿用 `diagnostics.cancel`。按钮只针对原任务代次，过期事件静默失效。自动读取引用和子模块状态仍在活动面板中观察。`ui.state.activity.jobs` 继续即时列出活动面板中的任务。浮层展示变化属于派生的运行时状态，不单独增加状态版本。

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
