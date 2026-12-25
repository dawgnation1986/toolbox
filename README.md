# Miyuku Toolbox

> 云服务器工具箱：一条 `curl` 命令安装，Web 管理面板默认关闭，只能通过 SSH 开启。

Miyuku Toolbox 是一个用 Go 编写的 Linux 服务器工具箱，单个约 6.3 MB 的静态二进制文件内嵌了交互式终端菜单与 Web 管理面板。安装后不监听任何端口；在 SSH 中执行 `sudo toolbox`（或 `sudo tb`）打开终端菜单，选择「Web 管理面板 → 初始化并开启 Web 面板」后，才会启动服务并在 `服务器IP:端口` 上提供管理面板。

界面采用**白色主色、蓝色点缀、扁平化设计**，没有外部 CDN、前端构建步骤或运行时依赖。

![概览](docs/screenshots/overview.png)

## 功能

- **curl 一键安装**：自动识别 `x86_64` / `aarch64`，从 GitHub Releases 下载并校验 SHA-256，同时创建 `tb` 快捷命令。
- **交互式终端菜单**：`sudo toolbox` 进入数字菜单，系统概览、网络诊断、监听端口、进程列表、Web 面板初始化/启停/改密/改端口全部可选，不需要记参数。
- **默认关闭的 Web 面板**：只能从 SSH 终端菜单初始化开启，网页端不提供开启/关闭入口；`panel enable / disable / password` 保留作脚本模式。
- **概览**：CPU 使用率与负载、内存、根目录磁盘、运行时间、磁盘列表、一键安装命令。
- **系统信息**：操作系统、内核、CPU 型号、内存与 Swap、DNS、磁盘、网络接口。
- **网络诊断**：DNS 记录（A / AAAA / CNAME / MX / TXT / NS）、TCP 端口连通性、HTTP 状态与 SSL 证书有效期/颁发者/加密套件。
- **监听端口**：读取 `/proc/net/tcp*`，列出 `tcp` / `tcp6` 监听端口及所属进程。
- **进程管理**：250ms 采样，按 CPU 占用排序展示进程列表。
- **CLI**：`sudo toolbox` 进入菜单；`sysinfo`、`ports`、`dns`、`tcp`、`http`、`panel` 也可单独执行并支持 `--json`。
- **安全**：PBKDF2-SHA256（210,000 次迭代）密码哈希、12 小时内存会话、CSRF 校验、登录限流、CSP 与安全响应头。
- **双架构**：`linux/amd64` 与 `linux/arm64`。

## 快速开始

### 1. 安装

```bash
curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/install.sh | sudo bash
```

安装脚本会：

1. 检查 Linux 与架构（`amd64` / `arm64`）；
2. 获取最新 Release；
3. 下载 `toolbox_<版本>_linux_<架构>.tar.gz` 并校验 `checksums.txt`；
4. 将二进制安装到 `/usr/local/bin/toolbox`，并创建 `/usr/local/bin/tb` 快捷命令。

> 面板此时**没有启动**，服务器上不会多出任何监听端口。

### 2. 通过 SSH 打开终端菜单并开启面板

```bash
sudo toolbox
# 也可以输入 sudo tb
```

进入菜单后选择：

```text
5) Web 管理面板（初始化 / 开启 / 关闭）
  → 1) 初始化并开启 Web 面板
```

按提示依次确认：

- **监听地址**：直接回车监听 `0.0.0.0`；如果只通过宝塔 / Nginx 反代访问，填 `127.0.0.1`；
- **面板端口**：直接回车使用默认 `8848`，也可以自定义；
- **登录密码**：留空自动生成 16 位随机密码（只显示一次），或输入至少 8 位的自定义密码。

完成后会写入 `/etc/toolbox/config.json`（权限 `0600`），在 systemd 环境下自动写入并启动 `toolbox.service`，并输出访问地址，例如 `http://服务器IP:8848/`。请在云厂商安全组和服务器防火墙放行对应 TCP 端口。

之后查看状态、重置密码、修改端口 / 监听地址、关闭面板都可以在同一菜单里完成；没有 systemd 的环境可以选择「前台运行面板」，或执行 `sudo toolbox serve`。

### 3. 面板菜单与脚本模式

```text
5) Web 管理面板
  1) 查看访问地址与运行状态
  2) 重置登录密码
  3) 修改端口 / 监听地址
  4) 关闭 Web 面板
  5) 前台运行面板（调试 / 无 systemd 时）
```

`panel enable / disable / password` 仍然保留，适合写自动化脚本，平时不用记：

```bash
sudo toolbox panel status                 # 查看状态、端口、systemd 状态
sudo toolbox panel enable --port 8848     # 脚本模式：直接开启
sudo toolbox panel disable                # 脚本模式：关闭并停止监听
sudo toolbox panel password               # 脚本模式：重置为新的随机密码并重启服务
sudo toolbox panel enable --listen 127.0.0.1 --port 8848   # 脚本模式：仅本机监听，配合 Nginx 反代
```

`panel enable` 的完整选项：

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `--port` | `8848` | 面板监听端口（1-65535） |
| `--listen` | `0.0.0.0` | 监听地址；设为 `127.0.0.1` 可只允许本机/反向代理访问 |
| `--password` | 自动生成 | 至少 8 位；留空时沿用旧密码，首次开启自动生成 |
| `--tls-cert` / `--tls-key` | 无 | 同时提供时直接启用 HTTPS |

### 4. 卸载

```bash
curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/uninstall.sh | sudo sh
# 同时删除 /etc/toolbox 配置：
sudo TOOLBOX_PURGE=1 sh uninstall.sh
```

## 为什么选 Go

| 维度 | Go（本项目采用） | Rust | C++ |
| --- | --- | --- | --- |
| 单文件静态编译 | `CGO_ENABLED=0` 直接得到静态二进制 | 可行，但交叉编译与 musl 工具链更繁琐 | 依赖 libstdc++/OpenSSL，静态链接配置麻烦 |
| HTTP / TLS / JSON | 标准库齐全 | 通常引入 axum/tokio/rustls/serde 等依赖 | 需自行组合 OpenSSL + 第三方网络库 |
| 开发与审计成本 | 低，代码量小，易读 | 中，异步与生命周期样板更多 | 高，内存安全与构建系统负担大 |
| 运行时资源 | 常驻约 10-20 MB，足够轻量 | 很低 | 最低，但对一个管理面板没有实际意义 |
| 编译与发布速度 | 秒级，双架构一条命令 | 首次编译较慢，CI 更重 | 编译链最重 |
| 适合场景 | 运维 CLI、管理面板、单文件分发 | 更复杂的加密、高性能网络或桌面程序 | 底层系统 / 游戏 / 已有 C++ 生态 |

结论：这类「单二进制 + HTTP 面板 + 跨架构分发 + 低维护成本」的工具，Go 是投入产出比最高的选择。Rust 完全能做好，但在这个规模下只会增加开发和交叉编译成本；C++ 在安全性和依赖管理上不划算。

## 界面

终端菜单（`sudo toolbox`）：

![终端菜单](docs/screenshots/menu.png)

Web 面板白色为主、蓝色为辅，卡片 + 细边框的扁平风格；响应式布局，窄屏下侧栏变为顶部可横向滑动的导航。

| 登录 | 系统信息 |
| --- | --- |
| ![登录](docs/screenshots/login.png) | ![系统信息](docs/screenshots/system.png) |

| 网络诊断 | 监听端口 |
| --- | --- |
| ![网络诊断](docs/screenshots/network.png) | ![监听端口](docs/screenshots/ports.png) |

官网落地页源码在 [`docs/index.html`](docs/index.html)，已通过 GitHub Pages 发布：<https://dawgnation1986.github.io/toolbox/>。页面同样采用白主蓝辅的扁平设计，也可直接部署到 `toolbox.miyuku.dpdns.org`。

![官网](docs/screenshots/site.png)

## 安全设计

- **默认关闭**：安装脚本只放二进制，不启动服务、不开放端口。`serve` 在 `enabled=false` 时直接退出。
- **SSH 独占管理**：Web 面板没有开启/关闭/改密接口，只能通过服务器上的 SSH 终端菜单或 CLI 操作。
- **密码存储**：PBKDF2-HMAC-SHA256，210,000 次迭代，16 字节随机盐；比较使用常量时间。
- **会话**：32 字节随机 Token，仅存内存，HttpOnly + SameSite=Strict Cookie，12 小时过期；重启服务或重置密码后全部失效。
- **CSRF**：所有写接口要求 `X-CSRF-Token`，与当前会话绑定并做常量时间比较。
- **登录限流**：同一 IP 1 分钟内累计失败 8 次后封禁 1 分钟；失败响应固定延迟 300ms。
- **响应头**：CSP、`nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`、`Permissions-Policy`、HTTPS 下自动加 HSTS。
- **systemd**：`NoNewPrivileges=true`、`PrivateTmp=true`、`Restart=on-failure`。
- **最小功能面**：只读系统信息，不提供文件管理、终端或任意命令执行。

> 直接使用 `http://IP:端口` 时流量为明文。公网长期使用建议二选一：
> 1. 脚本模式下 `--tls-cert` / `--tls-key` 指定证书启用 HTTPS，或菜单里初始化后由 Nginx 反代；
> 2. 菜单初始化时监听地址填 `127.0.0.1`，由宝塔 / Nginx 反向代理并复用已有 Let's Encrypt 证书。

### 宝塔 Nginx 反向代理示例

面板先只监听本机：运行 `sudo toolbox` → `5) Web 管理面板` → `1) 初始化并开启 Web 面板`，监听地址填 `127.0.0.1`、端口填 `8848`；或者用脚本模式：

```bash
sudo toolbox panel enable --listen 127.0.0.1 --port 8848
```

在宝塔站点 `toolbox.miyuku.dpdns.org` 的「反向代理」或配置文件中加入（证书路径以宝塔 SSL 页面实际路径为准）：

```nginx
location / {
    proxy_pass http://127.0.0.1:8848;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_http_version 1.1;
}
```

面板检测到 `X-Forwarded-Proto: https` 时会为 Cookie 加上 `Secure` 并返回 HSTS。

## CLI

```text
sudo toolbox / toolbox menu              交互式终端菜单（推荐）
toolbox sysinfo [--json]                 系统信息
toolbox ports [--json]                   监听端口
toolbox dns <域名> [--type A] [--json]    DNS 查询
toolbox tcp <主机> <端口> [--timeout 3]   TCP 连通性检测
toolbox http <URL> [--json]               HTTP / SSL 检测
toolbox panel                            Web 面板菜单
toolbox panel <enable|disable|status|password>   脚本模式
toolbox serve                             前台运行（systemd 调用）
toolbox version
```

## 项目结构

```text
.
├── main.go                      CLI 与面板开关逻辑
├── tui.go                       交互式终端菜单（数字菜单、Web 初始化向导）
├── internal/
│   ├── auth/                    PBKDF2 密码哈希、随机密码
│   ├── config/                  配置读写（/etc/toolbox/config.json）
│   ├── nettools/                DNS / TCP / HTTP+TLS 探测
│   ├── server/                  HTTP 服务、会话、CSRF、API
│   ├── sysd/                    systemd 单元写入与控制
│   └── system/                  /proc 系统信息、端口、进程采集
├── web/                         内嵌前端（HTML / CSS / JS / SVG）
├── docs/                        官网落地页、截图、前端知识库评测
├── install.sh                   一键安装脚本
├── uninstall.sh                 卸载脚本
├── build.sh                     双架构构建 + checksums
└── .mwgrc                       关闭 Modern Web Guidance CLI 遥测
```

## API

所有 `/api/*` 返回 JSON；除 `POST /api/login` 与 `GET /api/session` 外均需登录 Cookie；写请求需 `X-CSRF-Token`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/login` | `{password}` 登录，返回 `csrf` 并设置 Cookie |
| POST | `/api/logout` | 注销当前会话 |
| GET | `/api/session` | 登录状态与 CSRF Token |
| GET | `/api/overview` | 概览数据 |
| GET | `/api/system` | 系统详情 |
| GET | `/api/ports` | 监听端口 |
| GET | `/api/processes` | 进程列表（250ms 采样） |
| POST | `/api/tools/dns` | `{host,type}` |
| POST | `/api/tools/tcp` | `{host,port,timeout_ms}` |
| POST | `/api/tools/http` | `{url}`，返回状态码、响应头与 TLS 证书信息 |

## 开发

需要 Go 1.23+。

```bash
go test ./...
go vet ./...
go build -ldflags "-X main.version=1.1.0" -o dist/toolbox .
./build.sh 1.1.0        # 生成 dist/toolbox_1.1.0_linux_{amd64,arm64}.tar.gz 与 checksums.txt
```

本地不安装 systemd 服务调试面板：

```bash
export TOOLBOX_CONFIG=/tmp/toolbox/config.json
./dist/toolbox menu            # 或直接 ./dist/toolbox panel 进入 Web 面板菜单
./dist/toolbox serve
```

## 前端知识库

前端实现参考了 [GoogleChrome/modern-web-guidance](https://github.com/GoogleChrome/modern-web-guidance)（npm 包 `modern-web-guidance@1.0.4`），已安装到本机技能目录作为前端规范知识库，并在仓库根目录通过 `.mwgrc` 关闭其 CLI 遥测。实际采用的规范包括：

- 登录表单：`autocomplete="username"` / `current-password`、稳定 `name`/`id`、`required`、密码显示切换、`enterkeyhint`；
- 原生 `<dialog>` 规则、`popover="manual"` 持久通知容器（含关闭按钮、焦点暂停计时、`prefers-reduced-motion` 降级）；
- 响应式表格使用可聚焦的 `overflow-x: auto` 区域（`role="region"` + `aria-label` + `tabindex="0"`）；
- CSS Grid / 容器自适应布局、`:focus-visible`、`:user-invalid`、逻辑化的可访问名称与状态播报。

完整的中立评测见 [`docs/modern-web-guidance-review.md`](docs/modern-web-guidance-review.md)。

## License

[MIT](LICENSE)