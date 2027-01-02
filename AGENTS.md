# 开发约定

继续工作前阅读 docs/architecture.md、docs/development.md 和 docs/feature-state-contract.md，三页只写现状和规则。其余按改动的部分查：

- 某个功能的状态、命令和恢复方式：docs/state/ 下对应的一页，入口在 docs/feature-state-contract.md。
- 某个功能包或页面状态怎样实现：docs/architecture/ 下的两页。
- 增加设置、表单、命令或页面读取的步骤：docs/extending.md。
- 产品行为：PRD.md 的对应小节。
- 以往的改动和验证：docs/development-log.md 与 docs/validation.md，较早的在 docs/archive/。

每个新增或变更的交互功能，都必须同时决定并记录：状态属于应用设置、仓库、页面还是当前文件；重启及切换页面/文件时如何恢复；是否保存到设置及默认值；可执行的稳定命令与 UI 状态查询字段。控件与命令共用实现，恢复状态不得重放操作。必要验证覆盖状态恢复和命令路径。写进 docs/state/ 的对应分页。

同步维护文档：结构变化改写 docs/architecture.md 或它的分页，改动说明与取舍记入 docs/development-log.md，验证结果记入 docs/validation.md。区分隔离测试、真实 Git 集成和 macOS 原生验收证据。详见 docs/feature-state-contract.md。

常规 macOS 原生验收使用 `python3 scripts/build-qa-macos.py`。固定包路径 `build/xggit-qa.app`、标识 `dev.xggit.qa`，只递增构建号。验收状态固定在 `.cache/xggit-qa-state`，不得用日常状态目录启动。专项升级、签名或故障注入需要独立包时使用对应专项流程。步骤见 docs/development.md 的「macOS 原生验收」。

## 命令边界与防回退

交互审查同时遵循 docs/command-contracts.md。语义事件提交稳定命令或沿原执行协调发布；UI不要直接写业务状态，也不要调用userOperation兜底冒充命令。组件原语和恢复安装保持明确例外，不重放用户动作。

提交前运行 `./scripts/go.sh test ./internal/commandaudit` 和 `./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'`。新增/变更事件入口、`reviewedFunctions` 点名的函数或注册项，逐项审查并维护 internal/commandaudit/reviews.json 的原因和状态合同；不得批量刷新摘要来掩盖绕行。其余函数能做什么由调用者名单等规则限定，不登记摘要。规则拒绝新的调用者时，先确认它该不该做这件事，再加进名单。改动执行函数里的条件时，要有用例覆盖，门禁不再提醒。唯一的例外是代码搬包：`scripts/review-carry` 核对过语法和每个名字所指的声明都没变的函数沿用原审查，见 docs/development.md。known-bypass是待修债务，不能作为新增功能的模板。新事件API/新UI包/注册风格需同步扩门禁。

## 公开主线与推送

日常开发与公开发布共用一个仓库的 `main`。每次 `git push` 前，核对目标远端、实际要推的分支和标签，检查本次将公开的全部历史，包括中间提交里后来删掉的内容。发现不应公开的信息就暂停推送，清理受影响的历史并对最终推送范围重新检查。具体范围与处理方式见[开发文档](docs/development.md#公开主线与推送前检查)。

公开推送前先运行 `python3 scripts/public_review.py`，审阅它列出的提交、截图和文档，只记录已审阅的 Review ID。发现疑点先与维护者确认，汇报时避开凭据原值。发布走 [稳定版发布流程](docs/upgrades.md#准备和发布稳定版)，审阅准备好的说明和四项发布资产。让 `pre-push` 与发布脚本校验记录。内容或远端基线变化时重新审查。
