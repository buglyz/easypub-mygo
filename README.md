# easypub-mygo

![CI](https://github.com/buglyz/easypub-mygo/actions/workflows/ci.yml/badge.svg)
![Release](https://github.com/buglyz/easypub-mygo/actions/workflows/release.yml/badge.svg)
![Docker](https://github.com/buglyz/easypub-mygo/actions/workflows/docker.yml/badge.svg)

把 TXT 做成 EPUB 2.0 的现代工具，用 Go 重写自经典工具 [EasyPub](http://sourceforge.net/projects/easypub/)（v1.50）。桌面端基于 **[MyGo](https://github.com/egoist/mygo) + [Onevra](https://github.com/oneo-me/onevra)** 纯 Go GPU 原生渲染。

**纯 Go、无 cgo、零 WebView / Node.js 运行时、单文件分发**，同一套转换核心覆盖原生桌面端、CLI、WebUI 与 Docker 四种形态；内置 MOBI6 打包器，**不需要装 `kindlegen`**。

## 功能

**转换**：`mimetype`（首个条目、STORE、无 extra field）+ `META-INF/container.xml` + `OEBPS/` 下的 `content.opf`、`toc.ncx`、`style.css`、`cover.html`、`book-toc.html`、`chapterN.html`，符合 EPUB 2.0 / OCF。

**分章**：自动识别中文小说「第N章 / 第N回 / 卷N / 序 / 楔子 / 番外 / 后记」及英文 `Chapter N`、`Part N`、`Prologue` 等；另支持自定义完整正则、简易三段式正则、按字数切、整本一章、附加正则。正文里以「第N章」开头的长句不会被误切。

**编码**：UTF-8（含/无 BOM）、UTF-16LE/BE（BOM 与无 BOM 启发式）、GBK、GB18030、Big5 自动探测，多候选按常用汉字占比打分择优；个别坏字节走有损解码并在界面提示，也可用 `--encoding` 手动指定。

**排版**：老牛风格 `style.css`，可调行高、字号、段前距、首行缩进、段落对齐；支持 `ereaders.xml` 里的阅读器字体方案（`@font-face` 路径做 CSS 转义）。

**MOBI**：内置纯 Go MOBI6 引擎，`-c0`（不压缩）/ `-c1`（PalmDOC LZ77）/ `-c2`（HUFF/CDIC）三档，原生 NCX `INDX` 目录索引，封面与插图自动转 JPEG 并生成缩略图。

**批量**：有界并发、幂等跳过、逐文件进度回调、可取消（取消不计入失败）；同 stem 不同扩展名（`a.txt` / `a.gbk`）自动改名避免互相覆盖。

**配置兼容**：可直接沿用原版 `config.xml` 与 `ereaders.xml`，保存时写回 `<EasyPubConfig>` 根元素、原子替换并留 `.bak`。

## 四种形态

| 形态 | 入口 | 适用场景 |
|---|---|---|
| 原生桌面端 | `easypub-desktop` | 拖拽导入、章节校对、所见即所得排版预览 |
| 命令行 | `easypub -i book.txt` | 脚本、`cron`、批量目录 |
| WebUI | `easypub serve` | 浏览器拖拽上传、在线配参、下载产物 |
| Docker | `ghcr.io/buglyz/easypub-mygo` | 服务器常驻，默认启动 WebUI |

## 桌面端界面预览

### 书籍概览（拖入导入 · 封面与元数据 · 一键生成）
![EasyPub 书籍概览](docs/screenshots/overview.png)

### 章节校对（虚拟化目录 · 短章筛选合并 · 阅读预览与原始行切分）
![EasyPub 章节校对](docs/screenshots/chapters.png)

### 排版样式（中文排版参数 · 所见即所得实时纸张预览）
![EasyPub 排版样式](docs/screenshots/style.png)

## 安装与构建

### 直接下载预编译二进制

到 [Releases](https://github.com/buglyz/easypub-mygo/releases) 下载对应平台的产物：

- 桌面端（原生 GUI，双击即用）：
  - `easypub-desktop-windows-amd64.exe` / `easypub-desktop-windows-arm64.exe`
  - `easypub-desktop-darwin-arm64.app.zip` / `easypub-desktop-darwin-amd64.app.zip`
  - `easypub-desktop-linux-amd64` / `easypub-desktop-linux-arm64`
- 命令行 / WebUI：
  - `easypub-linux-amd64` / `easypub-linux-arm64`
  - `easypub-windows-amd64.exe` / `easypub-windows-arm64.exe`
  - `easypub-darwin-amd64` / `easypub-darwin-arm64`
- `checksums-sha256.txt`

### 从源码构建

需要 **Go 1.27.3+**（见 `go.mod`；该版本由 `mygo` / `onevra` 依赖要求，Go 1.21+ 设置 `GOTOOLCHAIN=auto` 会自动拉取）。**无需 Node.js / Wails / C 编译器**。

```bash
# Windows 原生桌面端（GUI 子系统，纯 Go 无 cgo）
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/easypub-desktop.exe ./cmd/easypub-desktop

# macOS / Linux 原生桌面端（纯 Go 无 cgo）
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/easypub-desktop ./cmd/easypub-desktop

# 命令行 + WebUI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/easypub ./cmd/easypub
```

或使用 Makefile：

```bash
# Windows amd64 + arm64 原生桌面端 → dist/
make desktop
# macOS arm64 + amd64 .app.zip → dist/
make desktop-darwin
# Linux amd64 + arm64 原生桌面端 → dist/
make desktop-linux
# 全平台桌面端 → dist/
make desktop-all
# linux/windows/darwin 六平台 CLI/WebUI → dist/
make all
# 全量单元测试（含无头 Native UI 渲染测试）
make test
# 本地构建 Docker 镜像
make docker
```

## 命令行

```bash
# 最简转换（同目录产出 book.epub）
./easypub -i book.txt

# 完整参数
./easypub -i book.txt -o out.epub \
  --title "书名" --author "作者" \
  --config config.xml --ereaders ereaders.xml --font 0 \
  --mobi --mobi-compress 2

# 编码误判时手动指定
./easypub -i book.txt --encoding GBK

# 批量目录转换（并发 + 幂等跳过，适合 cron）
./easypub -i /data/books -o /data/epub --skip-existing -j 0
```

| 选项 | 默认 | 说明 |
|---|---|---|
| `-i` | （必填） | 输入 TXT 路径**或目录**（目录时批量转换其中 `.txt/.utf8/.gbk`） |
| `-o` | 输入同名 `.epub` | 输出 EPUB 路径；目录输入时表示输出目录（默认同输入目录） |
| `--title` | TXT 首行或文件名 | 书名 |
| `--author` | 空 | 作者 |
| `--config` | 自动尝试 `config.xml` | EasyPub 风格 `config.xml` 路径 |
| `--ereaders` | 随 config 目录 | `ereaders.xml` 路径 |
| `--font` | `-1`（用第一个） | `ereaders.xml` 中阅读器字体方案索引（从 0 开始） |
| `--encoding` | 自动探测 | 强制输入编码：`UTF-8` / `UTF-16LE` / `UTF-16BE` / `GBK` / `GB18030` / `Big5` |
| `--mobi` | `false` | 同时生成 MOBI（内置纯 Go 引擎，无需 `kindlegen`） |
| `--mobi-compress` | 取 `config.xml` | MOBI 压缩级别：`0` 不压缩 / `1` PalmDOC / `2` HUFF·CDIC |
| `--skip-existing` | `false` | 批量模式：目标 EPUB 已存在时跳过 |
| `-j` | `1` | 批量模式：并发转换数（`0` 按 CPU 核数） |
| `--quiet` | `false` | 静默模式 |
| `-version` | | 打印版本 |

另有 `easypub health <url>`：向指定 URL 发 GET，2xx 退出码 0，供容器 healthcheck / k8s 探活使用（distroless 镜像里没有 `curl`）。

## WebUI

```bash
# 本地启动（默认只监听 127.0.0.1:8080）
./easypub serve

# 局域网/公网：必须加令牌
EASYPUB_TOKEN=your-secret ./easypub serve -addr 0.0.0.0:8080

# 通过域名（含反向代理）访问：域名必须进 Host 白名单，否则 403
EASYPUB_TOKEN=your-secret EASYPUB_ALLOWED_HOSTS=books.example.com ./easypub serve -addr 0.0.0.0:8080
```

- **鉴权**：`-token` / `EASYPUB_TOKEN`。令牌可用 `X-Auth-Token` 头、`Authorization: Bearer <token>` 或 `?token=` 传入；静态页面壳（`/`、`/style.css`、`/app.js`）放行以便前端弹出令牌输入框，所有 `/api/*` 强制校验。留空则不鉴权。
- **Host 校验**：本机地址、`localhost` 与任何 IP 字面量始终放行，其余域名需 `-allowed-hosts` / `EASYPUB_ALLOWED_HOSTS` 显式列出。这是防 DNS rebinding 的必要措施（无令牌的本地服务可被恶意页面同源读写）。
- **限制**：单文件上传上限 **32 MB**；同时转换上限 **2**，超出返回 `429`；产物在 `.easypub-output/` 保留 **24 小时**，由后台每小时清理。
- **接口**：`POST /api/detect`（识别章节预览）、`POST /api/convert`（生成并返回下载标识）、`GET /api/download/<name>`（下载）、`GET /api/auth`（探测鉴权）、`GET /healthz`（探活，免鉴权免安全头）。

## 桌面端

双击运行 `easypub-desktop.exe`，或命令行传入文件/目录快速打开：

```bash
./easypub-desktop.exe book.txt
./easypub-desktop.exe D:\Books
```

左侧可折叠导航栏划分五个工作页：

1. **书籍概览**：拖入 TXT 自动识别编码与章节，编辑书名/作者，选自定义封面（JPG/PNG/WebP/GIF），一键生成 EPUB/MOBI；MOBI 部分失败时保留已生成的 EPUB 并明确提示。
2. **章节校对**：虚拟化章节列表（数千章流畅滚动、标题搜索、短章筛选批量合并、双击重命名、右键保留/合并入上一章/彻底删除）、按行插章与分章规则弹窗、右侧纸张预览与原始行切分视图。
3. **排版样式**：行高、字号、段前距、首行缩进、对齐与 `ereaders.xml` 字体方案，右侧实时刷新。
4. **批量转换**：拖入文件夹自动跳转，多核并发、跳过已存在 EPUB、顺带生成 MOBI，实时进度条、任务栏进度与逐文件结果清单，支持取消。
5. **偏好设置**：默认输出目录、MOBI 压缩级别（0/1/2）、短章阈值、窗口置顶，以及导入/保存兼容原版的 `config.xml`。

单本转换与批量转换互斥（同一时刻只有一个任务），后台任务 panic 会被捕获并复位状态，不会拖垮整个 GUI。

> 桌面端覆盖 **Windows（amd64/arm64）**、**macOS（arm64/amd64 `.app.zip`）** 与 **Linux（amd64/arm64）**。配置目录支持便携模式（程序同级可写目录存在 `config.xml`/`ereaders.xml` 时优先使用）；安装在只读目录（如 macOS `.app`、`/usr/local/bin`、`Program Files`）时自动落到系统用户配置目录（Windows `%AppData%\EasyPub`、macOS `~/Library/Application Support/EasyPub`、Linux `~/.config/easypub`）。

## 配置与内置 MOBI 引擎

可直接沿用原版 EasyPub 的 [`configs/config.xml`](configs/config.xml) 与 [`configs/ereaders.xml`](configs/ereaders.xml)。查找顺序：`--config` 指定 → 输入文件所在目录（WebUI/桌面端为工作目录）下的 `config.xml`。

- `config.xml` 的 `splitmode` / `full_reg` / `simple_reg_*` / `addspace` / `removeblankline` / `forceemptychapter` 等映射到分章行为；`lineheight` / `fontsize` / `margintop` / `indent` / `textalign` 映射到排版 CSS。
- `ereaders.xml` 的 `<model><font>` 列表映射到 `@font-face` 的 `src`，`--font` 选索引。
- 保存配置走 `<EasyPubConfig>` 根元素 + 同目录临时文件原子替换，目标已存在时先写 `config.xml.bak`。注释与未声明节点不会保留（结构体序列化的取舍）。

开启 `--mobi`（或桌面端「偏好设置」→ MOBI 压缩级别）后，默认直接使用内置引擎，`-c0` / `-c1` / `-c2` 全部支持，Windows / Linux / macOS / ARM64 与 Docker 容器行为一致。`config.xml` 里 `kindlegencompress` 为 0 或缺省时按 `-c1` 处理（0 无法区分「显式不压缩」与「字段缺失」），需要 `-c0` 请显式传 `--mobi-compress 0`。

## 部署

### Docker

镜像默认启动 WebUI，工作目录 `/data`，支持 `linux/amd64` 与 `linux/arm64`；运行时为 `gcr.io/distroless/static-debian12:nonroot`（无 shell、无 libc、非 root）。

```bash
docker run -d --name easypub -p 8080:8080 \
  -e EASYPUB_TOKEN="$(openssl rand -hex 24)" \
  -v "$PWD/data:/data" --restart unless-stopped \
  ghcr.io/buglyz/easypub-mygo:edge
```

容器内跑 CLI（覆盖默认入口）：

```bash
docker run --rm -v "$PWD/data:/data" --entrypoint /usr/local/bin/easypub \
  ghcr.io/buglyz/easypub-mygo:edge -i /data/books -o /data/epub -j 0 --mobi
```

或使用仓库内置的 `docker-compose.yml`（含 healthcheck）。

### systemd

```bash
sudo ./deploy/install.sh dist/easypub-linux-amd64 127.0.0.1:8080
```

脚本会安装二进制到 `/opt/easypub`、创建无登录权限的 `easypub` 用户、生成随机令牌到 `/etc/easypub/easypub.env`（权限 600，不写进 644 的单元文件），并按 `deploy/easypub.service` 的加固项（`ProtectSystem=strict`、`NoNewPrivileges`、`MemoryDenyWriteExecute` 等）启用服务。

## 与原工具的对齐

与原 EasyPub v1.50 输出保持一致的部分：

- `mimetype` 为首个条目、`STORE` 不压缩、无 extra field（OCF 要求）
- `META-INF/container.xml` 内容固定
- `OEBPS/style.css` 在默认排版参数下逐字节一致
- 各 `OEBPS/chapterN.html` 的模板结构与段落格式
- `content.opf` / `toc.ncx` 的 manifest、spine、guide 与 navPoint 结构

`dc:identifier` 按 EPUB 规范每书随机生成（`easypub-<8 位十六进制>`），因此不是字节级一致。

## 目录结构

```text
easypub-mygo/
├── cmd/
│   ├── easypub/              CLI 入口（单本 / 批量目录 / WebUI serve / health）
│   └── easypub-desktop/      MyGo + Onevra 原生桌面端入口
├── internal/
│   ├── desktop/              桌面端服务层、任务状态机、5 大页面与无头 UI 测试
│   ├── converter/            统一转换核心（桌面端 / CLI / WebUI 共用）
│   ├── batch/                目录批量并发转换（进度回调 / 取消 / 同名避让）
│   ├── config/               config.xml / ereaders.xml 解析与回写
│   ├── txt/                  TXT 解析、编码无关的分章与段落组装
│   ├── epub/                 EPUB 2.0 打包（流式 zip、原子写入）
│   ├── mobi/                 内置 EPUB → MOBI6 引擎（PalmDOC / HUFF-CDIC / INDX / PDB）
│   ├── css/                  老牛风格 style.css 模板生成
│   ├── util/                 编码探测（含容错）与 XML 安全转义
│   └── webui/                WebUI 服务（内嵌静态前端）
├── configs/                  原版兼容的示例 config.xml / ereaders.xml
├── deploy/                   systemd 服务单元与 Linux 安装脚本
├── docs/screenshots/         桌面端实机渲染截图
├── testdata/                 测试样例 TXT
└── Dockerfile / docker-compose.yml / Makefile
```

## 测试与质量

```bash
go vet ./...
go test -race ./... -count=1
```

144 个用例覆盖：分章正则（含误切负例）、编码探测（UTF-8/GBK/Big5/UTF-16 有无关 BOM、有损容错）、CSS 模板与参数钳制、EPUB 结构与 mimetype 局部头、config 往返与 `.bak`、批量并发与取消、MOBI 三档压缩与 HUFF 头偏移/图片 record 对齐/DRM 字段、WebUI 鉴权与 Host 校验/上传上限/下载防穿越，以及桌面端业务逻辑与 `mygo/ui.Render` 无头渲染。

三个 GitHub Actions 工作流分别负责：`ci.yml`（vet + race 测试 + 五平台交叉编译 + 桌面端）、`release.yml`（打 tag 出多平台产物与 sha256）、`docker.yml`（多架构镜像、provenance 与 SBOM）。

## 已知限制

- **UTF-16 无 BOM 的纯中文文件**仍可能被判成 GBK：启发式依赖 `0x00` 的奇偶分布，纯 CJK 文本里没有 0x00。这类文件请用 `--encoding UTF-16LE` 或 WebUI 的「文本编码」下拉。
- **GBK 与 Big5 的边界**靠汉字占比打分，极短文本（几十字）仍可能误判，同样用手动编码兜底。
- MOBI 引擎输出 **MOBI6**（兼容老 Kindle 与大多数阅读器），不产出 KF8/AZW3；单图上限 32 MB / 4000 万像素，超限按不可解码处理并保留占位。
- WebUI 是单实例本地工具，没有多用户与配额概念；产物 24 小时后自动清理，别把它当长期存储。
- macOS 桌面版目前采用 ad-hoc 签名未做 Apple Developer 公证，首次打开若遇 Gatekeeper 提示，请右键 `EasyPub.app` →「打开」或移除隔离属性；Linux 桌面版运行依赖系统已安装 GTK4 与 OpenGL 图形运行时库。

## 安全提示

默认监听 `127.0.0.1` 且无鉴权，适合本机使用。要暴露到局域网或公网，至少同时做到：

1. 设置 `EASYPUB_TOKEN`（或 `-token`），并让反向代理强制 HTTPS；
2. 用域名访问时把域名加入 `EASYPUB_ALLOWED_HOSTS`，否则会被 Host 校验拒绝；
3. 不要把 `.easypub-output/` 或 `config.xml` 所在目录挂给不可信用户。

Docker 镜像以非 root 运行且无 shell，出问题只能靠 `easypub health` 与容器日志排查。
