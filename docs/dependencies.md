# 构建依赖

Go 版本为 1.27.3。标准 MyGo 固定在官方模块 `github.com/egoist/mygo@v0.10.1-0.20261201075939-dc91e8086346`。可通过 `XGGIT_GO` 指定 Go 可执行文件。预取和校验模块可运行：

```sh
./scripts/go.sh mod download
./scripts/go.sh mod verify
```

默认代理无法访问时，可以在当前终端用 `GOPROXY` 指定可访问的受信任 Go 模块代理。

macOS 构建从仓库内的 PNG 生成 ICNS。选用支持分层图标的 Xcode 时，还会从图标工程生成资源目录。打包脚本按 GUI 和 CLI 的实际链接模块收集第三方声明。内嵌的 Mermaid 用于离线预览。[图标来源](../assets/README.md) · [第三方声明](../THIRD_PARTY.md) · [构建与启动](../README.md)
