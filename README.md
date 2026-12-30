<p align="center">
  <img src="assets/icon.svg" alt="EasyPub" width="96" height="96">
</p>

<h1 align="center">easypub-mygo</h1>

<p align="center">
  纯 Go 编写的 TXT → EPUB 2.0 / MOBI6 电子书制作工具，重写自经典工具 <a href="http://sourceforge.net/projects/easypub/">EasyPub</a>（v1.50）。
</p>

<p align="center">
  <a href="https://github.com/buglyz/easypub-mygo/actions/workflows/ci.yml"><img src="https://github.com/buglyz/easypub-mygo/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/buglyz/easypub-mygo/actions/workflows/release.yml"><img src="https://github.com/buglyz/easypub-mygo/actions/workflows/release.yml/badge.svg" alt="Release"></a>
  <a href="https://github.com/buglyz/easypub-mygo/actions/workflows/docker.yml"><img src="https://github.com/buglyz/easypub-mygo/actions/workflows/docker.yml/badge.svg" alt="Docker"></a>
</p>

**无 cgo、无 WebView、无 Node.js 运行时、单文件分发。** 同一套转换核心覆盖原生桌面端（[MyGo](https://github.com/egoist/mygo) + [Onevra](https://github.com/oneo-me/onevra)）、CLI、WebUI 与 Docker 四种形态，内置纯 Go MOBI6 引擎，无需安装 `kindlegen`。

## 核心能力

- **EPUB 2.0 打包**：流式写入、`mimetype` 首条目 STORE 且无 extra field，包含 `META-INF/container.xml`、`content.opf`、`toc.ncx`、`style.css`、`cover.html`、`book-toc.html` 与 `chapterN.html`，与原版 EasyPub 输出结构对齐。
- **内置 MOBI6 引擎**：支持 `-c0`（不压缩）、`-c1`（PalmDOC LZ77）、`-c2`（HUFF/CDIC）三档并发压缩，生成原生 NCX `INDX` 目录索引，自动规范化封面与插图并生成缩略图。
- **智能分章**：自动识别「第N章 / 第N回 / 卷N / 序 / 楔子 / 番外 / 后记」及英文 `Chapter N` / `Part N` / `Prologue` 等标题，避免把正文长句误切为章节；另支持完整正则、简易三段式正则、按字数切分、整本一章与附加正则。
- **编码探测与兜底**：自动探测 UTF-8（含/无 BOM）、UTF-16LE/BE、GBK、GB18030 与 Big5，大文件按行边界抽样打分择优；坏字节容错解码并在界面提示，CLI、WebUI 与桌面端均支持手动切换编码。
- **排版与阅读器方案**：生成老牛风格 `style.css`，可调行高、字号、段前距、首行缩进与对齐方式；支持 `ereaders.xml` 字体方案并转义 `@font-face` 路径。
- **批量并发**：有界 worker pool、幂等跳过、逐文件进度与取消（取消不计入失败）；同 stem 不同扩展名（`a.txt` / `a.gbk`）自动避让命名，桌面端批量转换透传 MOBI 压缩级别。
- **配置兼容**：直接沿用原版 `config.xml` 与 `ereaders.xml`，保存时写回 `<EasyPubConfig>` 根元素、同目录临时文件原子替换并生成 `.bak` 备份。

## 四种形态

| 形态 | 入口 | 适用场景 |
| --- | --- | --- |
| 原生桌面端 | `easypub-desktop` | 拖拽导入、可视化章节校对、实时版心预览与批量转换 |
| 命令行 | `easypub -i book.txt` | 自动化脚本、`cron` 与大批量目录转换 |
| WebUI | `easypub serve` | 浏览器上传、在线调整分章与排版参数、下载产物 |
| Docker | `ghcr.io/buglyz/easypub-mygo` | 服务器常驻，默认启动 WebUI |

## 桌面端界面

桌面端采用「澄明单轨流」顶栏单轨布局，支持浅/深石墨双色主题及宽/中/窄三档响应式窗口。顶栏左侧为精装书本品牌徽标与当前文件名，右侧集成批量转换、偏好设置、窗口置顶、主题切换与主操作按钮；下方为「1 概览 / 2 章节 / 3 排版」流程导航条。

### 1. 书籍概览

拖入 TXT 或点击导入，自动探测编码与章节；支持手动切换文本编码、编辑书名/作者、更换自定义封面（JPG/PNG/GIF/WebP），右侧同步预览首章版心。

![EasyPub 书籍概览](docs/screenshots/overview.png)

### 2. 章节校对

虚拟化目录列表支持数千章流畅滚动、搜索、短章筛选合并、双击重命名、右键保留/合并/彻底删除、手动插章与分章规则弹窗；窄窗自动切换单栏目录/阅读双视图。

![EasyPub 章节校对](docs/screenshots/chapters.png)

### 3. 排版样式

顶部参数工具条实时联动下方书页版心预览，支持保存回 `config.xml`。

![EasyPub 排版样式](docs/screenshots/style.png)

## 下载与安装

前往 [Releases](https://github.com/buglyz/easypub-mygo/releases) 下载对应平台产物及 `checksums-sha256.txt`：

- **桌面端**
  - Windows：`easypub-desktop-windows-amd64.exe`、`easypub-desktop-windows-arm64.exe`
  - macOS：`easypub-desktop-darwin-arm64.app.zip`、`easypub-desktop-darwin-amd64.app.zip`
  - Linux：`easypub-desktop-linux-amd64`、`easypub-desktop-linux-arm64`
- **CLI / WebUI**
  - Linux：`easypub-linux-amd64`、`easypub-linux-arm64`
  - Windows：`easypub-windows-amd64.exe`、`easypub-windows-arm64.exe`
  - macOS：`easypub-darwin-amd64`、`easypub-darwin-arm64`

桌面端启动参数支持直接传入文件或目录：

```bash
./easypub-desktop book.txt
./easypub-desktop /path/to/books
```

配置目录策略：程序同级可写目录存在 `config.xml` / `ereaders.xml` 时进入便携模式；安装在只读目录（如 macOS `.app`、`Program Files`、`/usr/local/bin`）时自动写入用户配置目录：

- Windows：`%AppData%\EasyPub`
- macOS：`~/Library/Application Support/EasyPub`
- Linux：`~/.config/easypub`

## 命令行（CLI）

```bash
# 最简转换（同目录输出 book.epub）
./easypub -i book.txt

# 指定元数据、配置、阅读器字体与 MOBI6 压缩级别
./easypub -i book.txt -o out.epub \
  --title "书名" --author "作者" \
  --config config.xml --ereaders ereaders.xml --font 0 \
  --mobi --mobi-compress 2

# 编码误判时手动指定
./easypub -i book.txt --encoding UTF-16LE

# 批量目录并发转换（幂等跳过已存在 EPUB）
./easypub -i /data/books -o /data/epub --skip-existing -j 0
```

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-i` | 必填 | 输入 TXT 文件路径或目录（扫描 `.txt` / `.utf8` / `.gbk`） |
| `-o` | 同名 `.epub` | 输出 EPUB 路径；目录输入时为输出目录（默认同输入目录） |
| `--title` | 自动推断 | 书名（批量时应用到所有文件） |
| `--author` | 空 | 作者 |
| `--config` | 默认配置 | `config.xml` 路径 |
| `--ereaders` | 随 config 目录 | `ereaders.xml` 路径 |
| `--font` | `-1` | `ereaders.xml` 字体方案索引（从 0 开始，`-1` 使用首个） |
| `--encoding` | 自动探测 | `UTF-8` / `UTF-16LE` / `UTF-16BE` / `GBK` / `GB18030` / `Big5` |
| `--mobi` | `false` | 同时输出 MOBI6（无需 `kindlegen`） |
| `--mobi-compress` | 取 `config.xml` | `0` 不压缩 / `1` PalmDOC / `2` HUFF·CDIC |
| `--skip-existing` | `false` | 批量模式：目标 EPUB 已存在时跳过 |
| `-j` | `1` | 批量并发数（`0` 按 CPU 核数） |
| `--quiet` | `false` | 静默模式 |
| `-version` | - | 打印版本并退出 |

另提供 `easypub health <url>` 子命令（GET 返回 2xx 时退出码 `0`），用于无 `curl` 的 distroless 容器探活。

## WebUI 与部署

```bash
# 本地运行（默认仅监听 127.0.0.1:8080）
./easypub serve

# 局域网或公网部署：设置令牌并配置反代域名白名单
EASYPUB_TOKEN=your-secret \
EASYPUB_ALLOWED_HOSTS=books.example.com \
./easypub serve -addr 0.0.0.0:8080
```

- **接口**：`POST /api/detect`（章节预览与样章）、`POST /api/convert`（转换并返回下载链接）、`GET /api/download/<name>`（下载）、`GET /api/auth`（探测鉴权）、`GET /healthz`（免鉴权探活）。
- **鉴权与安全**：
  - 静态页面壳（`/`、`/style.css`、`/app.js`）无用户数据，启用 `-token` 时仍可访问以便前端弹出令牌输入框；所有 `/api/*` 强制鉴权。
  - API 支持 `X-Auth-Token`、`Authorization: Bearer <token>` 或 `?token=`；前端下载链接改用服务端签发的短时单文件票据（`?ticket=`，有效期 10 分钟），不在下载 URL 中暴露主令牌。
  - 默认校验 `Host` 头防 DNS rebinding：本机别名与 IP 字面量始终放行，通过域名访问必须加入 `-allowed-hosts` / `EASYPUB_ALLOWED_HOSTS`。
  - 过滤下载文件名中的非法字符与 Windows 保留设备名（`CON` / `NUL` / `COM1` 等）；MOBI 阶段失败时保留已生成的 EPUB 并返回 `partial: true` 与警告信息。
- **资源限制**：单文件上传上限 **32 MB**；并发转换上限 **2**（超出返回 `429`）；生成产物在 `.easypub-output/` 保留 **24 小时**，后台每小时清理一次。

### Docker

镜像基于 `gcr.io/distroless/static-debian12:nonroot`，支持 `linux/amd64` 与 `linux/arm64`，工作目录 `/data`：

```bash
docker run -d --name easypub -p 8080:8080 \
  -e EASYPUB_TOKEN="$(openssl rand -hex 24)" \
  -v "$PWD/data:/data" --restart unless-stopped \
  ghcr.io/buglyz/easypub-mygo:edge
```

也可直接执行 `docker compose up -d`（默认使用 [docker-compose.yml](docker-compose.yml)，内置 `easypub health` 健康检查），或覆盖入口运行 CLI：

```bash
docker run --rm -v "$PWD/data:/data" --entrypoint /usr/local/bin/easypub \
  ghcr.io/buglyz/easypub-mygo:edge -i /data/books -o /data/epub -j 0 --mobi
```

### systemd

```bash
sudo ./deploy/install.sh dist/easypub-linux-amd64 127.0.0.1:8080
```

安装脚本创建无登录权限的 `easypub` 用户，将二进制装至 `/opt/easypub`，随机令牌以 `0600` 权限写入 `/etc/easypub/easypub.env`，并启用带安全加固的 [easypub.service](deploy/easypub.service)。

## 配置与兼容性

- 可直接复用原版 [`configs/config.xml`](configs/config.xml) 与 [`configs/ereaders.xml`](configs/ereaders.xml)；保存配置时先备份 `.bak` 再原子替换，清空附加正则后能够正常写回删除旧节点。
- 原版 `config.xml` 中 `kindlegencompress` 为 `0` 或缺省时默认按 `-c1`（PalmDOC）处理；CLI 需显式传 `--mobi-compress 0`，桌面端设置页则直接传递当前选择的 `0` / `1` / `2`。
- 与原版 EasyPub v1.50 对齐的范围：`mimetype` 头、固定 `container.xml`、默认参数下 `style.css`、章节 HTML 结构及 OPF/NCX 目录结构；`dc:identifier` 按规范每书随机生成（`easypub-<8 位十六进制>`）。

## 从源码构建

需要 **Go 1.27.3+**（`GOTOOLCHAIN=auto` 会自动拉取），无需 Node.js、Wails 或 C 编译器：

```bash
# Windows 原生桌面端（自动链接 cmd/easypub-desktop/rsrc_windows_*.syso 图标）
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/easypub-desktop.exe ./cmd/easypub-desktop

# macOS / Linux 原生桌面端
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/easypub-desktop ./cmd/easypub-desktop

# CLI + WebUI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/easypub ./cmd/easypub
```

常用 `Makefile` 目标：

```bash
make desktop         # 构建 Windows amd64 + arm64 桌面端
make desktop-darwin  # 构建 macOS arm64 + amd64 .app.zip
make desktop-linux   # 构建 Linux amd64 + arm64 桌面端
make desktop-all     # 构建全部六平台桌面端
make all             # 构建全部六平台 CLI/WebUI
make test            # 运行全部测试
make docker          # 本地构建 Docker 镜像
```

## 目录结构

```text
easypub-mygo/
├── assets/                   SVG 图标源文件（icon.svg）与 PNG/ICO/ICNS 产物
├── cmd/
│   ├── easypub/              CLI 入口（单本 / 批量 / serve / health）
│   └── easypub-desktop/      MyGo + Onevra 桌面端入口与 Windows .syso 图标资源
├── configs/                  原版兼容示例 config.xml / ereaders.xml
├── deploy/                   systemd 单元文件与 Linux 安装脚本
├── docs/screenshots/         桌面端最新界面截图
├── internal/
│   ├── batch/                目录批量并发转换
│   ├── config/               config.xml / ereaders.xml 读写与原子保存
│   ├── converter/            统一转换核心
│   ├── css/                  老牛风格 style.css 生成
│   ├── desktop/              桌面端服务层、状态机、响应式页面与无头渲染测试
│   ├── epub/                 EPUB 2.0 流式打包
│   ├── mobi/                 纯 Go MOBI6 引擎（PalmDOC / HUFF-CDIC / INDX / PDB）
│   ├── txt/                  分章识别与段落组装
│   ├── util/                 编码探测、容错解码与 XML 转义
│   └── webui/                WebUI 服务（路由 / 中间件与票据 / 处理器 / 静态前端）
├── scripts/                  macOS EasyPub.app 打包脚本
├── testdata/                 样例文本
└── Dockerfile / docker-compose.yml / Makefile
```

## 测试与 CI

```bash
go vet ./...
go test -race ./... -count=1
```

共 **167** 个测试函数，覆盖分章正则与误切负例、编码探测/容错/手动切换、CSS 模板钳制、EPUB 结构与 `mimetype` 局部头、config 往返与清空附加正则、批量并发/取消与压缩级别透传、MOBI6 三档压缩与索引对齐、WebUI 鉴权/短时票据/Host 校验/保留名过滤/防穿越，以及桌面端业务逻辑、响应式几何与无头 Native UI 渲染。

GitHub Actions 工作流：

- `ci.yml`：三平台（Linux / Windows / macOS）`go vet` + `-race` 测试 + 6 平台 CLI + 6 平台桌面端构建。
- `release.yml`：推送 `v*` tag 自动构建并发布 6 份桌面端、6 份 CLI 与 `checksums-sha256.txt`。
- `docker.yml`：构建并推送多架构容器镜像。

## 已知限制与安全提示

- **无 BOM 的纯中文 UTF-16 文件**与**极短 GBK/Big5 文本**可能误判编码，请在 CLI 使用 `--encoding`，或在桌面端 / WebUI 的「文本编码」下拉中手动指定。
- 内置引擎输出 **MOBI6**，不产出 KF8 / AZW3；单图上限 32 MB / 4000 万像素。
- macOS 桌面包目前使用 ad-hoc 签名，未做 Apple Developer 公证；首次打开若遇 Gatekeeper 提示，请右键 `EasyPub.app` →「打开」。Linux 桌面端依赖系统已安装 GTK4 与 OpenGL 运行时库。
- WebUI 为单实例本地工具，产物 24 小时后自动清理；暴露到局域网或公网时务必配置 `EASYPUB_TOKEN`、反向代理 HTTPS 与 `EASYPUB_ALLOWED_HOSTS`。
