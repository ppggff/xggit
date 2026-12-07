# xggit

xggit 是面向 macOS 的只读 Git 客户端。可以浏览本地或 SSH 仓库，查看提交历史、文件版本、Blame 和 Diff，也可以在 Diff 行上讨论，把代码位置和讨论整理成 Todo。仓库内容由 Git 读取，评论、草稿与阅读位置保存在应用自己的状态目录。

## 从源码构建 macOS 应用

需要 Git、Go 1.27.3、Python 3 和 Apple 命令行工具。可用 `xcode-select --install` 安装 Apple 命令行工具。在 macOS 桌面终端进入源码目录运行：

```sh
./scripts/build-macos.sh
./build/xggit.app/Contents/MacOS/xggitctl --help
open build/xggit.app
```

首次构建会按 `go.mod` 下载依赖，并按 `go.sum` 校验。产物 `build/xggit.app` 内含 GUI 和 CLI，已为本机运行签名。仅使用命令行工具或较旧的 Xcode 时，可用 `XGGIT_ICON_MODE=legacy ./scripts/build-macos.sh` 生成 ICNS 图标。完整 Xcode 26 或更高版本还可生成分层图标。[依赖与图标](docs/dependencies.md)

如果本机已经安装 xggit，可以用独立的状态目录试用：

```sh
open -n "$PWD/build/xggit.app" --env "XGGIT_STATE_DIR=$PWD/.cache/source-run-state"
```

日常安装位于当前项目的 `build/xggit.app` 时，用 `python3 scripts/upgrade-local-macos.py` 从已提交源码构建并升级。源码构建默认关闭远程更新。[本地升级、远程更新与回退](docs/upgrades.md)

## 开始使用

1. 在窗口顶部打开本地 Git 仓库，从历史列表选择提交，再选择文件查看变更。
2. 在 Diff 中展开折叠的上下文，或打开目标行的讨论框。已发布的讨论和个人草稿可以在重启后恢复。
3. 需要与终端客户端协作时，在「设置 → 连接与自动化」启用本机连接，用「复制给 AI」取得命令，再到「AI 授权」选择客户端和可访问的仓库。随包 CLI 的 `--help` 列出 Todo、Git 读取和界面命令。[CLI 快速入门](docs/cli.md)

## 开发与许可

[产品范围](PRD.md) · [开发与测试](docs/development.md) · [验证与已知问题](docs/validation.md) · [第三方依赖与资源](THIRD_PARTY.md)

xggit 自有代码采用 [MIT 许可证](LICENSE)。macOS 应用包内附许可证全文，位于 `Contents/Resources/LICENSE.txt`。
