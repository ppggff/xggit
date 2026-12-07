# 应用图标

图标使用深灰底板、橙蓝分支线与提交节点。原始位图和透明底衍生稿使用图像生成工具制作。`icon.png` 与 `icon-flat.png` 保留设计来源，`icon-flat-shadow.png` 由 Go 嵌入，用作应用运行时的图标。

`xggit.icon` 保存分层图标的背景和矢量图层，`icon-layered-preview.svg` 提供静态预览。兼容图标使用相同图形生成的 `icon-macos.svg` 和 `icon-macos.png`。普通 macOS 构建由 PNG 生成 ICNS，并在工具链支持时编译分层图标。

[构建依赖](../docs/dependencies.md)
