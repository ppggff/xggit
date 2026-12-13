# UI 固定验收清单

配合[界面规范](ui-guidelines.md)使用。验收范围以实际操作、可见结果和状态为准，允许零发现。变更同一共享控件时，覆盖所有使用它的流程。

## 范围和通过标准

| 组 | 固定截图场景 | 手工或自动操作及期望结果 |
| --- | --- | --- |
| 1 历史与 Diff | history、workspace、diff、compare | 选提交并折叠、展开定位，查看工作区，固定比较两端，手动最大化再还原。选择、侧别、分隔和单双栏保持正确。核对同名工作区徽标与菜单目标 |
| 2 搜索与预览 | search、blame、preview | 搜索正文、切换定位与过滤、输入错误正则后修正、打开归因及 Markdown。命中可见，同名文件可区分，切换阅读器后路径与读取版本正确 |
| 3 讨论与 Todo | comment、todo、note | 编辑提交草稿、打开组合事项、键盘添加引用、编辑说明、收起再恢复。目标不变，正文和草稿可读，发送、保存、改动导航与铃铛互不遮挡 |
| 4 仓库与连接 | browser、catalog、ssh | 子仓库选中后刷新、筛到零结果、按路径查配置、取消删除、定位筛选外条目、填写无效端口。按钮指向正确对象，错误明确，底部动作可见。删除或归档只用隔离数据 |
| 5 设置与诊断 | settings、theme、diagnostics、operations | 切换设置分类、检查主题色块、过滤与清除日志条件、查看操作目标。确认清空范围，错误不重复，清除筛选不清空数据 |

### 固定画面

简体中文，macOS 深色和浅色分别跑 1280 × 800、760 × 510（100%）和 1080 × 690（150%），共 17 × 2 × 3 张。英文窄窗、极短窗口、更多字体和输入法按相关专项追加。截图检查范围与真机分别记录。

```sh
root="$(mktemp -d "${TMPDIR:-/tmp}/xggit-ui.XXXXXXXX")"
XGGIT_UI_ACCEPTANCE_DIR="$root/frames" ./scripts/go.sh test ./internal/app -count=1 -run '^TestUIAcceptanceMatrix$' -v
./scripts/go.sh test ./internal/app -run '^Test(CommentDraftKeepsDiffNavigationClear|HistoryBadgeWindowAndRowMenuHaveIdenticalTargets|ReadingLayoutMatrixKeepsControlsReachable|FrequentUIKeyboardFlowMatrix|ReviewReferencePickerAndNote|RepositoryBrowserSelectionRefreshAndFilter|ConnectionSSHZoomAndProbeWithoutPath|PreviewPolishSwatchInsideBorder)$'
```

导出目录须为尚未创建的绝对路径。测试使用临时 Git 仓库和隔离模型，诊断为样例数据，SSH 为表单。检查图片尺寸、非空文本及指定控件边界，另用专项断言比较命中区。人工按同一场景并排查看主题和尺寸，检查基线、遮挡、截断、空态和选中状态。路径、提交哈希和时间随测试变化，不做整图逐字节比较。保留本地验收报告，清理本轮临时副本，不提交含真实数据的截图。

### 原生与工程检查

- [ ] 记录分支、基线、QA 构建号。独立工作区运行 `python3 scripts/build-qa-macos.py`，核对签名、`build/xggit-qa.app`、`dev.xggit.qa` 和 `.cache/xggit-qa-state` 的会话、目录、协作锁。同名 QA 并行时按路径和进程区分。
- [ ] 启动并核对恢复页面，走过以上五组入口。核对焦点、键盘、关闭、返回及再次启动。不得在日常数据上测试删除、发布、清空或重放。不具备真实远端或授权时分项记录未测。
- [ ] 跑 `./scripts/go.sh test -timeout=20m ./...`、`./scripts/go.sh vet ./...`、`./scripts/go.sh test ./internal/commandaudit`、`./scripts/go.sh test ./internal/app -run 'Test(ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings)$'`、`./scripts/go.sh run ./scripts/command-contracts` 和 `git diff --check`。
- [ ] 在[验证记录](validation.md)写明隔离测试、真实本地 Git、截图、原生范围、失败与复测、跳过和遗留项。每个问题记录复现条件、实际影响、修复与对应证据。

## 停止条件

| 级别 | 例子 | 决定 |
| --- | --- | --- |
| P0 | 打开错误仓库、操作目标错误、数据丢失 | 阻断，修复后复测目标和取消路径 |
| P1 | 无法完成任务、按钮被遮挡、错误状态误导操作 | 阻断，复测原场景及相邻尺寸 |
| P2 | 可完成任务但存在明显的阅读或一致性问题 | 记录影响范围，按共用控件集中处理 |
| P3 | 仅涉及个人偏好或细小间距 | 默认保留，等待真实使用反馈 |

五组必测流程有证据、范围内 P0/P1 为零、工程检查通过后结束。本次未执行的专项单列，不计入通过。之后仅在真实反馈、功能变化、共享组件变化或回归失败时重开对应场景。
