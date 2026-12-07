# 命令边界审查记录

## 六项实现与状态合同

| 项 | 实现、命令与查询 | 状态归属、默认与保存 | 恢复及验证 |
| --- | --- | --- | --- |
| B1共享阅读工具 | `reader.control`按page/diagnostic/definition/command-output及source/old/new定位；原content.*六项和diagnostics.find*三项共用专用执行；`ui.state.readers`查询 | 沿各挂载Reading/稳定输入键保存查找、跳行等原状态；无新全局偏好。挂载token、执行句柄和聚焦请求仅运行态 | 直接安装，不执行草稿；双侧查找、跳行、失效目标、重挂载不抢焦点、正常重启已验证 |
| B2主布局尺寸 | `layout.resize`；控件局部草稿，release/blur一次提交，键盘每次调整一条命令；layout查询已应用值 | 原应用prefs.Sidebar/History/Files，默认235/290/270 DIP；输入范围100—10000，保存成功才发布 | 保存失败回退；窗口自动适配不改偏好；隔离手势、原生键盘及用户手动拖动通过 |
| B3搜索结果比例 | `layout.resize(panel=search-results)`固定repo/page；`searchSplitPercent`查询 | 页面Reading.SearchSplit，默认60%，范围10—90%；不写全局设置 | 切页、重启保持60.626957%；同一commandSplit手势模型和原生键盘通过 |
| B4图表模式 | `markdown.diagram`；`markdown.diagrams[].mode`查询；源码整块复制共用`clipboard.copy` | 当前文件/版本/块Reading.DiagramModes；默认graph，只保存source的索引+内容摘要，最多128项；无全局设置 | 切文件清理，失配忽略；模式脱离渲染缓存。原生切模式、主题和重启通过，源码/渲染错误无重复裸复制按钮 |
| B5活动弹层 | `activity.panel`/`panel.close`；外点/Esc走命令，成功业务附带关闭沿原根afterCommit发布 | 原Panels.Activity，默认关闭；局部候选与协调代次不保存 | 恢复显隐不执行；原生Esc、diagnostics.open根含panel.closed；失败/取消/重开不误关闭 |
| B6搜索记录弹层 | `layout.panel`显隐、`search.input`过滤；成功正文才沿原执行协调关闭 | 原页面Inputs.SearchRecordsOpen/Filter，默认关闭/空；来源代次仅运行态 | 恢复打开与TIP过滤不回放搜索；真实临时Git的成功/失败/取消/输入往返及原生回放、重启通过 |

原workspace/history v2、命令协议schema1及已有设置默认保持，pageReading只新增可选DiagramModes。IME、原生光标/选区/滚动、绘制及恢复安装保留组件/生命周期边界。

## 读取、手势与协调边界

阅读绑定冻结挂载正文、侧和版本token；脱离live编辑器准备结果，提交前重验目标，在内核发布中生成reader.changed实际收据。迟到事件不能操作替换正文，终态释放缓冲区/编辑器/闭包。命令输出使用独立正文token，不推进全局UI revision；显示ui.state的JSON省略自身reader，外部查询仍能取得该摘要，避免自引用刷新。

MyGo纯FocusInput消费原生焦点请求；应用同时一次性清除已消费的聚焦ticket的Token/Kind、保留Serial。隐藏再重建查找/跳行栏不会重复抢焦点，新的显式命令仍可聚焦。不把失焦当作通过原焦点/边框测试的手段。

分隔条只预览运行态splitDraft，不按像素生成记录。页面目标固定，切页后的旧草稿不能写入新页。原执行afterCommit在主发布和观察者结束后执行协调；先推进消费位置再允许嵌套协调。面板重开、来源替换或输入改后改回会使旧关闭意图失效；失败/取消保留来源，终态释放引用。

Mermaid源码和渲染失败正文复用原生代码排版/语法加亮/选择/横向滚动，移除DefaultCodeBlock附带的重复裸Copy code入口；整块复制由图表标题唯一按钮提交clipboard.copy。普通Markdown代码块等框架原语没有因此被宣称全部命令化。

## 重启验收中修复的后台历史锚点

日常仓库在外部增加提交时，恢复已按原TopCommit映射新的逻辑行，但未绘制后台页的ListState.Visible仍可能返回0/旧缓存。capturePage现在使用SnapshotPosition().Row保存逻辑位置；未绘制页面连续重启也不会把稳定提交锚点替换成新tip。新增真实Git回归覆盖两次插入及两次未绘制恢复，旧实现反例失败，新实现通过。捕获与恢复安装是生命周期操作，不新增用户命令或设置。

首次验证已写入的两页锚点另做一次受控现场修正：比对原备份、Git重建行位置和当前全部字段，确认应用退出并持有writer锁，只改两页及其对应最近轨迹的四个TopCommit字符串，其它字节保持，保留原文件备份。此为现场修复证据，不是产品迁移或操作回放。之后build273连续两次正常启动、后台页不激活，Sessions/Panels/Inputs/Focus一致（OpenDirs按集合比较），settings/catalog/operations字节一致；与最初现场相比，仅外部新提交导致的LoadedCount和数字行号有10处派生变化，稳定OID和阅读意图保持。
