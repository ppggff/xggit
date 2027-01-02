# macOS 升级与回退

## 本地开发与日常升级

日常安装位于当前检出的 `build/xggit.app` 时，在项目根目录运行以下命令。工具从当前已提交的 HEAD 在临时检出中生成签名候选包，按已安装构建号及本检出计数取较大值后加一。开发渠道可在同一应用版本上连续升级。

```sh
python3 scripts/upgrade-local-macos.py
```

要在多个安装上使用同一个候选包，可先单独构建。以下示例将候选放在新建的临时目录中。第二条 Python 命令安装这份已校验的候选。独立安装可显式传入 `--target /path/to/xggit.app --state-dir /path/to/state`，状态目录须已存在。

```sh
candidate_dir=$(mktemp -d)
python3 scripts/upgrade-local-macos.py --build-only "$candidate_dir/xggit.app"
python3 scripts/upgrade-local-macos.py --candidate "$candidate_dir/xggit.app"
```

执行器先检查目标和候选的包标识、签名团队、渠道、更新配置、架构及递增构建号，将候选复制到目标所在卷并复核签名。随后按路径请求旧应用正常退出，获取应用与状态写锁，备份旧包、设置、工作区和仓库目录，并单独导出协作数据。macOS 原子交换两个应用包后，工具打开新版并等待它恢复会话。成功时终端输出 JSON，包含新旧构建号、PID、事务 ID 和恢复工具路径。首次启动同时核对运行构建号和磁盘包。[本地执行器](../cmd/localupgrade/main_darwin.go)

如果启动后未能确认健康，终端会报告失败并给出该事务的恢复工具位置。退出应用后运行 `Recover.command` 可恢复旧包及升级前的界面状态，回退前的状态会另存为 `after-state.json`。Todo、评论和草稿有独立导出，普通回退保留当前协作数据。[回退说明](#退出换包与恢复)

## 私下分发开发预览

预览包使用当前检出的源码，包含尚未提交的改动，按独立构建号递增。它有自己的应用标识 `dev.xggit.preview`、配置和工作区，可和已有的 xggit 并存。发送给指定测试者时，可以通过已验证主机密钥的 SSH 传输签好名的应用包。这个流程无需 GitHub 推送、版本标签或更新源。预览通过后再按稳定版流程发版。

先准备 `build/xggit.app` 的通用 macOS 资源，再构建与目标 Mac 架构相符的预览包。默认使用构建这台 Mac 上的预览状态目录。跨 Mac 分发时显式传入目标用户的绝对路径，图形应用和随包 CLI 都固定使用该路径。

```sh
preview_state="$(ssh -o BatchMode=yes -o StrictHostKeyChecking=yes "$preview_host" \
  'printf "%s/Library/Application Support/xggit-preview" "$HOME"')"
python3 scripts/build-preview-macos.py --state-dir "$preview_state"
```

脚本生成 `build/xggit-preview.app`，并保留上一个本地预览包。可用 `ditto -c -k --keepParent` 打包直传。在目标 Mac 先解包并执行 `codesign --verify --deep --strict`，再放入用户的 `~/Applications`。后续试用包可在退出预览应用后替换同一个预览包，沿用其状态目录。

## 本地更新目录

新版 xggit 可以从当前状态目录读取预先投递的更新，默认位置是 `~/Library/Application Support/xggit/local-updates/`。继续使用该安装内置更新公钥对应的签名私钥。候选包须沿用应用标识、架构、渠道、更新源和状态目录，构建号严格递增，版本号可与已安装版相同或更高。

```sh
./scripts/go.sh run ./cmd/releasectl pack-local \
  --app /path/to/xggit.app --key /path/to/update.key \
  --notes /path/to/release-notes.md --out .cache/local-update-11
```

通过 SSH 先传生成的 ZIP，再用同目录临时文件原子替换 `update-darwin-arm64.json`。可在「版本与更新」手动检查，也可让开启自动检查的 xggit 发现清单替换。面板显示已经验签的本地构建，点「安装本地更新」才会备份并换包，重启或下次打开时使用新构建。它随后继续使用原远程更新源，已处理的构建号会被跳过。需要回退时使用原恢复工具。

如果本地清单无法读取、签名无效或对应 ZIP 校验失败，xggit 会跳过本地包并继续检查远程更新源。打开“版本与更新”查看提示。将问题清单和 ZIP 移出 `local-updates`，或先替换为可信 ZIP 再替换匹配的签名清单，然后重新检查。取消检查会同时停止后续步骤。

检查失败时，先前的本地包会从可安装列表移除。自动检查失败不会弹窗，可在“版本与更新”点击“检查更新”重试。安装时会再次校验本地清单、ZIP 和解包后的应用。复核失败会保留上一次升级的恢复工具和备份，修复文件后需要重新检查。

## 从 0.1.9 升级命令行

0.1.10 的随包 CLI 使用协议 3。旧的按客户端授权不再生效，升级后连接默认关闭。重新启用前先确认信任可访问本机端点的程序。这些程序共用 CLI 作者，可读取已登记仓库及 SSH 来源、控制窗口、修改别名和发表讨论。Git 操作只读。旧脚本移除 `--context`，状态查询按[迁移说明](cli.zh-CN.md)调整。

本机和 SSH 都需要执行 Git 的机器支持 `--no-lazy-fetch`。上游 Git 2.45 起提供该参数。若默认 Git 缺少该参数，可在本机设置或 SSH 连接中指定支持它的 Git 程序。

## 远程更新

配置更新源的应用默认在启动稍后检查，并在运行期间每 24 小时检查一次。「设置 → 通用与外观」可调整间隔、关闭自动检查、立即检查或查看最近的检查结果。新版只在应用内提醒一次。通知和左上角活动菜单的「版本与更新」都打开同一面板，可在其中再次检查或安装新版。

发布构建通过 `XGGIT_RELEASE_CONFIG` 指定渠道、版本、包标识、固定清单 URL 和 Ed25519 公钥。`stable` 和 `beta` 构建必须配置该渠道和架构的 HTTPS 清单地址及公钥，后续版本沿用对应的信任配置。默认开发包缺少更新源和公钥，首次转入有更新能力的发布渠道需要手动安装配置好的应用。[发布配置示例](release-profile.example.json)

发布工具 `cmd/releasectl` 的 `keygen` 生成签名密钥。`pack` 先检查应用的嵌套签名，确认 `xggit` 和 `xggitctl` 均可执行且包含清单对应的架构，再生成首次安装 ZIP、更新用的应用归档、按架构区分的 JSON 清单和校验和。更新归档的 SHA-256 摘要使用 Ed25519 签名。私钥由发布者保管。发布新版本时先上传对应架构的应用归档，确认下载可用，再更新固定清单。源码归档用于自行构建。[发布工具](../cmd/releasectl/main.go)

### 准备和发布稳定版

`scripts/release-macos.py` 使用指定 Git 提交的干净检出构建 Apple Silicon 发行包。先在 `main` 提交待发布版本的 `VERSION`，使用同版本的 stable 配置和 Markdown 发布说明，并指定大于上一发行版的构建号。密钥使用本机既有 Ed25519 私钥，输出放在 `.cache` 或仓库外。

脚本将 `--notes` 的 Markdown 统一为 LF，签名前装入 `Contents/Resources/ReleaseNotes.md`。安装 ZIP、更新归档、更新清单和 GitHub Release 使用同一份说明。准备与重试会校验随包资源的内容。更新或回退换包后，「关于 xggit」随启动中的包显示对应版本的说明。

```sh
python3 scripts/release-macos.py --profile /path/to/stable-arm64.json \
  --notes /path/to/release-notes.md --key /path/to/stable.key \
  --build 3 --out .cache/releases/0.1.2
```

准备阶段和 Homebrew 安装验收均运行实际 CLI 的中英文帮助及离线指南。已启用连接的隔离验收实例可另用 `python3 scripts/cli-smoke.py --binary PATH --state-dir DIR --instance UUID` 检查协议、实例绑定与旧参数拒绝。

默认完成测试、签名、验包与准备记录，然后扫描待公开的每个提交、安装 ZIP、更新 TAR.GZ、更新清单和校验和，打印 Review ID。也可带 `--review` 重查同一个准备目录。审阅输出、发布说明、新增截图和文档，确认可公开后，用相同参数加 `--record-reviewed REVIEW_ID` 记录本机审查，再用 `--publish` 发布。已有的 `--reviewed-range BASE..COMMIT` 仍可用来额外核对范围。

发布脚本在第一次推送或 GitHub 写入前核对审查记录。记录绑定目标远端、范围、提交、标签、版本、构建号、架构、公开 profile 字段、说明及各资产的摘要。脚本检查实际用于上传的副本，与已审查的摘要一致后，才推送 `main` 与标签并发布 GitHub Release。公开更新源回检通过后，才在独立 Homebrew 前缀验证应用和 `xggitctl` 并更新 tap。[推送前检查](development.md#公开主线与推送前检查)

如果 tap 推送因远端 `master` 前进而被拒绝，脚本会重新克隆最新的 `master`，只修改 `Casks/xggit.rb` 的版本和 SHA-256，重新验证安装后再普通推送。初次尝试加上两次重试共最多三次。若最新分支已包含相同版本和校验值，核对公开 cask 后结束。权限或钩子拒绝会直接报错。达到尝试上限后可用原发布参数重跑。

重试时沿用同一个已审核的提交、输出目录、构建号、配置和说明。若当前 `HEAD` 已移动，用 `--commit` 指定原提交。即使已推送源码和标签，重试也会重新校验原审查记录。远端 `main` 前进到其他提交，或审查输入有变化时，先重新检查。成功上传的同摘要文件会复用，处于 GitHub `starter` 状态的草稿附件会重新上传。同一台 Mac 的稳定版发布共用发布锁，切换 GitHub 最新版本前会再次核对现有稳定版。

### 本机发布演练

使用 `test` 渠道、专用 `dev.xggit.qa.*` 包标识、临时签名密钥和回环清单地址。用 `--test-state` 指向独立状态目录，下次启动仍使用这个目录。脚本输出位于 `--out` 下的 `prepared/artifacts`。可以用 `scripts/serve-update-test.py` 经本机回环提供这些文件，再在测试应用的「版本与更新」中检查 Markdown、下载和重启。`test` 配置拒绝 `--publish`。

### 退出换包与恢复

在“版本与更新”中选择“下载并安装”。xggit 备份旧包和现场，写入 `staging` 后调用标准 MyGo 下载并验证更新归档。MyGo 接收更新后，xggit 记为 `staged`，面板显示“更新已准备，退出后安装”。旧进程此时仍可使用。选择“重启并使用新版本”会保存当前工作区，等待应用正常关闭，由 MyGo 替换原安装路径的包并打开新版。直接退出也会换包，下次手动打开时继续确认。[安装事务](../internal/selfupdate/manager.go) · [重启命令](../internal/feature/restart/controller.go)

新版在工作区与面板恢复后，核对原事务、实际包标识、版本、声明的架构和 macOS 签名，然后将事务记为 `healthy`。换包后提前退出或启动失败，会保留原事务和恢复工具。旧客户端曾在换包前误报版本不匹配，修复版也能在实际包通过校验后确认这类旧事务。[健康确认](../internal/feature/updates/confirm.go)

如果换包后没有窗口，可先手动打开原安装位置的应用。若打开的仍是旧版，或健康确认失败，可在“版本与更新”中定位恢复工具。退出应用后运行该事务的 `Recover.command`，即可恢复旧包和升级前的工作区，并另存回退前的现场。应用无法启动时，恢复工具位于状态目录的 `updates/transactions/<事务 ID>/Recover.command`。

同一标识的多份 xggit 共用状态目录，例如 Homebrew 版和本地构建。一份的更新已经结束，不影响另一份检查和安装更新。一份的更新尚未完成时，另一份会停用更新，并在「版本与更新」中显示前者的位置和恢复工具。两份不能同时处理更新，先退出当前这份，再打开未完成的那份。它仍不能确认时，退出后运行它的恢复工具，工作区和设置会还原到那次更新之前。

未完成的那份如果已被移走，先放回原位置。如果已经删除并且不再需要，退出所有 xggit，把状态目录里的 `updates/transaction.json` 移到别处，再打开现在这份。移走后不能再用那次更新的恢复工具。

0.1.12 及更早的版本会把另一份安装的记录当作损坏，不能在应用内检查更新。用 `brew upgrade --cask ppggff/tap/xggit` 或下载 ZIP 手动升级。

## 验收记录与发布条件

- **macOS arm64 原生面板**。在独立状态目录和本机回环更新源下，由 0.1.0 面板检查并下载签名的 0.1.2。下载结束时旧进程和旧包仍在，事务为 `staged`。点击重启后旧 PID 退出，新 PID 打开原安装路径，二进制摘要与签名候选一致，同一事务转为 `healthy`。工作区恢复了已执行查询及未提交草稿。另验普通退出后磁盘完成换包，应用保持关闭，手动打开新版后同一事务转为健康。
- **回退与故障**。从健康的 0.1.2 执行恢复工具后，0.1.0 窗口成功打开，旧版签名、查询和草稿均已核对。截断下载、取消下载、安装目录不可写和错误签名均记录失败并保留旧包。另在下载成功后禁止测试安装目录重命名，旧包完整保留，45 秒内未观察到自动重开窗口。恢复目录权限并手动打开旧版后，面板提示运行恢复工具，原事务仍为 `staged`。使用有效签名但启动即退出的 0.1.1 验证，事务停在 `staged`，独立恢复工具可恢复旧包及兼容的会话，并保留回退前的数据。[故障夹具](../scripts/upgrade-fault-matrix.py)
- **本机 HTTPS**。在 macOS arm64 的独立测试安装中，经 HTTPS 下载首装 ZIP，验证 SHA-256 和嵌套的 macOS 签名后打开 0.1.0。原生面板拒绝了篡改的 Ed25519 更新签名，随后接受有效签名并升级至 0.1.2，事务达到 `healthy`。执行恢复工具回到 0.1.0，事务达到 `recovered`。安装和回退均核对 GUI 与 CLI 二进制摘要。工作区已应用查询、未提交草稿、CLI 授权和原 Todo 在升级及回退后可读。证书只信任于隔离测试包，包使用临时 macOS 签名，服务只监听本机。
- **正式发布**。仍需使用正式 HTTPS 更新源、渠道公钥及发布签名的首装包完成同一流程。每个承诺支持的架构都要核对实际下载的清单、归档、签名、安装包和回退后的数据。
