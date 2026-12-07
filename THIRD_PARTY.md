# 第三方依赖与资源

xggit 自有代码采用 [MIT 许可证](LICENSE)。以下第三方组件各自适用上游许可证，相关声明随 macOS 应用包一起分发。

## macOS 应用包

以下版本来自标准 arm64 构建的两个可执行文件。打包脚本读取刚编译的 GUI 和 CLI 的 Go 构建信息，将实际链接模块根目录的许可证、NOTICE 及 PATENTS 与 Go 工具链的声明写入 `Contents/Resources/ThirdParty/Go-LICENSES.txt`。[锁定版本](go.mod) · [校验和](go.sum)

| 组件 | 验证版本 | 许可证与用途 |
| --- | --- | --- |
| Go 标准库与运行时 | 1.27.3 | BSD-3-Clause，随 GUI 和 CLI 编译。 |
| MyGo | v0.10.1-0.20261201075939-dc91e8086346 | MIT，GUI 使用原生窗口、控件和编辑器。 |
| purego | v0.11.1 | Apache-2.0，连接原生系统接口。上游注明部分文件沿用 Go 运行时的 BSD-3-Clause。 |
| go-text/typesetting | v0.3.5 | Unlicense 或 BSD-3-Clause。本次 GUI 链接了语言与 Unicode 文本分段相关包。 |
| pkg/sftp、kr/fs | v1.13.12、v0.1.0 | 分别为 BSD-2-Clause 和 BSD-3-Clause，用于 SFTP 文件访问。 |
| golang.org/x/crypto、x/image、x/text | v0.57.0、v0.46.0、v0.43.0 | BSD-3-Clause，GUI 使用的加密、图像和文本依赖。 |
| golang.org/x/sys、x/term | v0.48.0、v0.46.0 | BSD-3-Clause，CLI 使用的系统及终端依赖。 |

`go.mod` 还记录间接依赖 `golang.org/x/net`，这次两个 arm64 可执行文件的模块清单均未列出它。可对自己的构建逐个运行 `./scripts/go.sh version -m build/xggit.app/Contents/MacOS/xggit` 和 `./scripts/go.sh version -m build/xggit.app/Contents/MacOS/xggitctl`。[MyGo 固定版本](https://github.com/egoist/mygo/tree/dc91e8086346) · [purego 的外部代码记录](https://github.com/ebitengine/purego/tree/v0.11.1#external-code)

## 内嵌资源

- **Mermaid 12.2.0** 用于离线图表预览。仓库保留 npm 发布包中的原始 JavaScript、MIT 许可证和文件哈希。脚本内的第三方声明涉及 DOMPurify、Lodash 和 Cytoscape 等组件。应用包另附 `Mermaid-LICENSE.txt` 与原文提取的 `Mermaid-bundled-notices.txt`。预览在系统 WebView 中运行。[来源与哈希](internal/previewrender/assets/README.md) · [Mermaid 许可证](internal/previewrender/assets/MERMAID-LICENSE)
- **应用图标**的生成记录、项目图层与系统图标的转换方式见[图标来源](assets/README.md)。
