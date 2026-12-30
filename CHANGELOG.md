# 更新日志

本文件记录 `easypub-mygo` 的主要版本变更，版本日期与范围均基于仓库 Git 标签历史。

## [v1.0.0] - 2026-12-30

首个全平台正式版，提供 Windows / macOS / Linux 六平台原生桌面端、六平台 CLI/WebUI 以及多架构 Docker 镜像。

### 新增

- **全平台桌面端构建与发布**：补齐 macOS（`arm64` / `amd64` `.app.zip`，含 `Info.plist`、`PkgInfo`、随包默认配置与 ad-hoc 签名）、Linux（`amd64` / `arm64`）与 Windows ARM64 的 CI 与 Release 流水线（`scripts/package-macos-app.sh`）。
- **无外框 SVG 桌面图标**：新增纯 SVG 源文件 `assets/icon.svg`（透明背景精装书本造型），导出 PNG / ICO / ICNS 及 Windows `amd64` / `arm64` `.syso` 资源；启动时设置窗口/任务栏图标及 macOS Dock 图标，并同步替换顶栏左上角 `24px` 品牌徽标。
- **桌面端界面重构（「澄明单轨流」）**：采用顶栏单轨布局与浅/深石墨双色主题，独立大号「1 概览 / 2 章节 / 3 排版」三步流程导航条，全页面支持宽/中/窄三档响应式布局（窄窗章节页切换单栏目录/阅读双视图，弹窗按视口收敛尺寸）。
- **桌面端手动编码兜底**：书籍概览页新增「文本编码」下拉框（自动探测 / UTF-8 / GBK / GB18030 / Big5 / UTF-16LE / UTF-16BE），切换后自动重读并刷新章节与预览。
- **WebUI 与批量能力**：新增 Host 白名单校验（防 DNS rebinding）、手动编码覆盖、MOBI 压缩级别透传及批量取消状态区分（取消不计入失败）。
- **字号与可读性提升**：桌面端全局基准字号由 `13px` 调至 `14px`，流程导航条高度增至 `58px`，消除 `9.5–11.5px` 偏小文字，并同步微调紧凑按钮与输入控件高度。

### 优化与性能

- **MOBI6 压缩与写入**：PalmDOC 改为栈上 4096 槽位哈希链；HUFF/CDIC 收录高频中文双字词与段落标签并大幅消除扫描期分配；HTML 扁平化改为预分配缓冲原地回填；新增多核并发分块压缩与 `bufio.Writer` 流式原子写盘；`INDX` 改为零堆分配 `VWI` 写入并支持超过 65535 条切 `%08x` key。
- **编码探测与 XML 转义**：大文件（`>64KB`）按行边界抽样打分排序后单次全量解码，常见简繁字加权，`lossyDecodeBest` 纳入无 BOM UTF-8 竞争；`EscapeForXMLAttr` 改用包级 replacer。
- **工程结构**：拆分超限核心模块，将 `internal/webui/webui.go` 按职责拆分为 `webui.go` / `middleware.go` / `handlers.go` / `helpers.go`（单文件 `143–349` 行）；清理死代码与孤立文件。

### 修复

- **桌面端**：
  - 修复清空附加正则无法写回 `config.xml` 的问题。
  - 修复批量转换未透传 `KindleGenCompress` / `KindleGenCompressSet` 的问题。
  - 修复 Windows `explorer.exe /select,` 在含空格或逗号路径下的定位问题（`explorer_windows.go`）。
  - 完善任务状态机互斥、MOBI 失败保留已生成 EPUB、设置页字段级写回与后台任务 panic 恢复。
  - 支持 macOS Finder「打开方式」与 Dock 拖放，过滤 LaunchServices `-psn_*` 启动参数；异步回收 `open` / `xdg-open` 子进程；桌面端自动回落系统用户配置目录（便携模式优先）。
  - 修复文本缩放倒挂、下拉框截断、无障碍、对比度及窄窗排版下拉显示瑕疵。
  - 修正非 Windows 平台测试编译问题（`explorer_windows_test.go` 补充 `//go:build windows`）。
- **核心引擎与格式**：
  - 修复 TXT 同时开启 `RemoveBlankLine` 与 `AddSpace` 或原文无空行开启 `AddSpace` 时失效的问题。
  - 清洗 XML 非法字符，修正 Big5 与无 BOM UTF-16 探测，避免正文长句被误切为章节。
  - 修复 EPUB `mimetype` extra field、`config.xml` 写回根元素 `<EasyPubConfig>`、CSS 字体路径转义与参数钳制。
  - 修复 MOBI `HUFF` 头偏移与图片 record 索引错位，补齐文本/XML 解压上限与 `uint16` / `uint32` 边界检查。
- **WebUI**：
  - MOBI 阶段失败时保留已生成的 EPUB 并返回 `partial: true` 与警告提示。
  - 修复 `safeErr` 按 `/` 子串误伤正常报错文案的问题；过滤下载文件名中的 Windows 保留设备名（`CON` / `NUL` / `COM1`–`COM9` / `LPT1`–`LPT9`）并兼容剥离 Windows 上传路径前缀。
  - `Run` 中补充 `defer signal.Stop(sigCh)`；修复长文件名溢出。

### 安全

- 启用令牌鉴权时，WebUI 前端下载链接改用服务端签发的短时单文件票据（`?ticket=`，10 分钟有效期），不在 URL 中暴露主令牌。
- Linux `deploy/install.sh` 改用独立 `0600` 环境文件 `/etc/easypub/easypub.env` 存储随机令牌，不再写入 `0644` systemd 单元文件。
- EPUB/MOBI 原子替换前显式 `os.Chmod(..., 0o644)`，避免默认 `0600` 权限影响读取。

### 文档与发布

- 完全重写 `README.md`，加入 SVG 图标与新版 `overview.png` / `chapters.png` / `style.png` 界面截图。
- 同步仓库名称至 `buglyz/easypub-mygo`，更新 `cmd/easypub-desktop` 默认版本号为 `1.0.0-dev`。

### 已知说明

- macOS 桌面端目前为 ad-hoc 签名（未做 Apple Developer 公证）；Linux 桌面端依赖系统已安装 GTK4 与 OpenGL 运行时库。
- `v1.0.0` 已在 Windows 完成构建、测试与无头渲染核查；macOS 与 Linux 桌面端已通过 CI 编译与单测，尚未在物理真机完成图形界面冒烟。

## [v0.3.0] - 2026-12-05

- 使用 MyGo + Onevra Native UI 重构原生桌面工作台，去除 Wails/WebView/Node.js 依赖并更名为 `easypub-mygo`。
- 新增纯 Go 内置 EPUB → MOBI6 转换引擎（支持 PalmDOC / HUFF-CDIC / INDX / PDB，免 `kindlegen`）。
- 升级 Docker 构建镜像至 `golang:1.27-alpine` 并启用 `BUILDPLATFORM` 交叉编译。

## [v0.2.0] - 2026-11-26

- 重写 WebUI 为轻量工作台，支持批量目录转换、访问令牌鉴权、下载保留原文件名与空标题不入目录。
- 新增 Docker 镜像构建、GHCR 发布与 Linux `systemd` 部署脚本。
- 扩展章节识别正则、修复正则静默吞错与长文件名溢出，并完成安全加固与 P0/P1 缺陷修复。
- 曾引入基于 Wails v2 + Vue 3 的桌面工作台（后于 `v0.3.0` 替换为纯 Go Native UI）。

## [v0.1.0] - 2026-08-10

- 用 Go 重写 EasyPub，提供 TXT → EPUB 2.0 命令行工具与共享 `converter` 核心。
- 新增内置 WebUI 子命令与 Linux 跨平台构建。
- 配置 GitHub Actions CI 与 Release 工作流，自动构建五平台 CLI 二进制。

[v1.0.0]: https://github.com/buglyz/easypub-mygo/compare/v0.3.0...v1.0.0
[v0.3.0]: https://github.com/buglyz/easypub-mygo/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/buglyz/easypub-mygo/compare/v0.1.0...v0.2.0
[v0.1.0]: https://github.com/buglyz/easypub-mygo/releases/tag/v0.1.0
