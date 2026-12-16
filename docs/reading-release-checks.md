# 阅读与导航发布验收

## 目标和入口

| 入口 | 读写的状态 | 验收条件 |
| --- | --- | --- |
| 界面固定比较、CLI 和 AI 的 ui.show | 工作树、方向、范围、侧别 | 同目标复用，整页与单文件独立 |
| comparison.inspect、切页、前进和后退 | 当前查看与原标签分离 | 切页保留临时查看，重建使用原比较 |
| comparison.swap、detail.mode、page.refresh | 有序提交对和该方向的文件记录 | 交换两次复原，改名映射不丢失 |
| navigation.recent.open、重启恢复 | 同一标签目标 | 端点、范围和侧别一致，不重放操作 |
| ui state、共读 | 已显示内容 | 有内容的侧别可用该版本和路径从 Git 读取 |
| search.open、file.history、file.blame、评论定位 | 请求、搜索选择和页面实例 | 等待恢复时改选、取消或离开后不抢焦点 |

## 固定检查范围

每轮在同一候选的干净副本执行全量 Go 测试、vet、命令审计和路由检查。组合测试按适用的操作交叉覆盖，空侧、二进制和临时查看分别验证。重点包括：

- TestComparisonTargetMatrix 以真实 Git 对照普通修改、纯改名、改名并修改、新增、删除的可读侧。覆盖打开、刷新、切换模式、交换、切页、关闭、最近重建和休眠复用。
- TestReadingTarget、TestSearchSelectionDuringReadingRestore、TestExplicitComparisonAfterInspect 验证定位、取消、改选、评论、Blame 和比较查看。TestRecentCompareSearch、TestNavigationComparison、TestNavigationLargeQuery、TestRevisit 覆盖搜索恢复、前进后退、跨页和迟到结果。
- 在隔离测试通道核对公开基线、源文件、签名和四项发布资产。从上一版升级并检查本机连接默认状态。用随包 CLI 验证正文搜索、组合条件、分页、二进制动作与重启复用。用原生窗口核对交换、临时查看、关闭重建、提交信息。用 Git 验证旧侧实际路径。回退后复核应用、CLI、设置、工作区和测试仓库。
- 两轮都要通过。数据或升级安全问题、错误目标、当前版本的主要功能退化均阻止放行。候选变更后重新计轮。低影响体验问题单列。正式发布仍须按最终提交重新检查和准备稳定版资产。
