# Miyuku Toolbox

> 云服务器工具箱：一条 `curl` 命令安装，Web 管理面板默认关闭，只能通过 SSH 开启。

Miyuku Toolbox 是一个用 Go 编写的 Linux 服务器工具箱，单个静态二进制文件内嵌了 19 项交互式终端菜单与完整的 Web 管理面板（含实时监控、文件管理、Docker、计划任务与 Web SSH）。安装后不监听任何端口；在 SSH 中执行 `sudo toolbox`（或 `sudo tb`）打开终端菜单，选择「15) Web 管理面板 → 1) 初始化并开启 Web 面板」后，才会启动服务并在 `服务器IP:端口` 上提供管理面板。初始化默认提供「一键默认配置开启」（0.0.0.0:8848、随机密码、自动放行端口），也可以自定义所有默认值已预填。

界面采用**白色主色、蓝色点缀、扁平化设计**，没有外部 CDN、前端构建步骤或运行时依赖。

![概览](docs/screenshots/overview.png)

## 功能

- **curl 一键安装**：自动识别 `x86_64` / `aarch64`，从 GitHub Releases 下载并校验 SHA-256，同时创建 `tb` 快捷命令。
- **官网 SSH 在线安装 / 卸载**：打开 <https://toolbox.miyuku.dpdns.org/online/>，填写服务器 IP / 域名、SSH 端口、账号和密码，选择安装（可选自动开启 0.0.0.0:8848 面板）或卸载（可选清除配置），由官网通过 SSH 执行并实时回显日志；SSH 密码不写入数据库、不落盘。
- **交互式终端菜单（19 项）**：`sudo toolbox` 进入数字菜单：系统概览、系统巡检、系统初始化与优化、软件安装与管理、防火墙与端口放行、网络与诊断、监听端口与进程、磁盘与大文件、systemd 服务、日志、建站环境与面板检测、SSH 安全审计、备份与恢复、检查更新与自动更新、Web 管理面板、实时监控、Docker 容器管理、计划任务、帮助；输出按语义着色（警告黄、危险红、提示蓝、成功绿）。
- **默认关闭的 Web 面板**：只能从 SSH 终端菜单初始化开启，网页端不提供开启/关闭入口；`panel enable / disable / password` 保留作脚本模式。
- **默认配置一键开启**：初始化时选「1) 一键默认配置开启」即可使用 `0.0.0.0:8848` + 随机密码并尝试自动放行端口；选「2) 自定义配置」时所有默认值已预填。
- **防火墙 / 面板 / 云厂商检测**：识别 ufw、firewalld、nftables、iptables，能自动放行时直接执行并复检；检测宝塔 / aaPanel / 1Panel 及常见云厂商，分别给出本机防火墙、服务器面板、云安全组的放行位置与验证方法。
- **系统巡检**：CPU、内存、Swap、磁盘、负载、失败服务检查，100 分制评分、等级与逐项问题列表。
- **系统初始化与优化**：设置时区、开启 NTP、开启 BBR（写入 `/etc/sysctl.d/99-toolbox-bbr.conf`）、调整 `vm.swappiness`。
- **软件安装与管理**：apt / dnf / yum 检查可更新包；CLI 支持 update / upgrade / install / remove / autoremove / clean；Web 端只读展示避免误操作。
- **磁盘与大文件**：目录占用分析（子目录 TOP N 与占比）、按大小查找大文件。
- **systemd 服务管理**：列表、启动、停止、重启、重载、启用 / 禁用开机自启。
- **系统日志**：优先读取 `journalctl -p err`，否则回退 `/var/log/syslog` / `messages`。
- **网络测速**：Cloudflare / OVH / CacheFly 多节点回退，单节点最多 20 秒，输出 Mbps 与 MB/s。
- **SSH 安全审计**：解析 `sshd_config`（含 Include），检查 root 登录、密码登录、公钥登录、端口与 MaxAuthTries 并给出建议。
- **建站环境与面板检测**：检测宝塔 / 1Panel，识别 Nginx、Apache、MySQL、PHP-FPM、Redis、PostgreSQL、Docker 等运行状态与站点目录。
- **备份与恢复**：备份面板配置与 systemd 服务文件到 `/var/backups/toolbox`，支持列出与恢复（Web 端需确认框）。
- **检查更新 + 自动更新**：检查 GitHub Release 新版本，一键下载、校验 SHA-256、替换二进制并尝试重启服务；可开启 systemd timer 每天自动更新；API 限流时自动回退解析 `releases/latest`。
- **进程管理**：列出最多 300 个进程（250ms 采样、按 CPU / 内存排序），支持筛选、结束进程（SIGTERM / SIGKILL）与后台启动命令；禁止结束 PID 1 与面板自身，面板启动的进程按进程组一并终止，输出追加到 `/var/log/toolbox/processes.log`（0600）。
- **Web SSH 终端**：面板内置 xterm.js + WebSocket + PTY 终端，登录后可直接操作服务器 Shell；校验会话 Cookie、CSRF 与同源 Origin，最多 8 个并发会话；HTTP 访问时显示明文传输警告，建议通过 HTTPS 或本机反代使用。
- **实时监控中心**：Web 面板通过 SSE 每秒推送 CPU、内存、Swap、网络吞吐与根分区指标，4 张 Canvas 卡片绘制渐变面积曲线、网格与自动量程，支持暂停 / 继续、断线重连以及 EventSource 不可用时的轮询降级；终端菜单「16) 实时监控」每秒刷新进度条，CLI 支持 `toolbox monitor --watch` 与 `--json`。
- **文件管理器**：Web 面板可浏览目录，内置 **Monaco 编辑器（VS Code 同款内核）** 在线编辑并原子保存文本（2 MiB 上限，拒绝二进制），支持 60+ 语言语法高亮、智能补全、行号、代码折叠、缩略图、多光标、查找替换、格式化和 `Ctrl+S` 保存；同时支持图片预览、流式上传（200 MiB 上限，不覆盖同名文件）、下载、新建文件夹 / 文件、重命名 / 移动、修改八进制权限与递归删除；`/`、`/etc`、`/usr`、`/var` 等顶层系统目录禁止直接删除 / 改名 / chmod，其子文件仍可正常编辑。
- **Docker 容器管理**：展示 Docker 版本、容器与镜像统计；支持启动、停止、重启、暂停、恢复、强制终止、强制删除、查看日志（最多 1000 行）、拉取镜像与清理停止容器 / 悬空镜像；Docker 不可用时给出安装提示。Web 页面、终端菜单「17)」与 CLI `toolbox docker ...` 共用能力。
- **Cron 计划任务**：Web 面板、终端菜单「18)」与 CLI 均可创建和管理 5 段 cron 表达式任务（支持 `*`、列表、范围、步长），状态保存于 `/var/lib/toolbox/tasks.json` 并同步 `/etc/cron.d/toolbox-tasks`；支持启用 / 禁用、编辑、删除、立即运行并查看输出、查看独立日志；`flock` 防并发，超时终止整个进程组，并检测 cron 服务是否运行。
- **概览 / 系统信息 / 网络诊断 / 监听端口**：CPU、内存、磁盘、网络接口、DNS / TCP / HTTP+TLS 检测与端口列表。
- **安全**：PBKDF2-SHA256（210,000 次迭代）密码哈希、12 小时内存会话、CSRF 校验、登录限流、CSP 与安全响应头；文件管理、Docker、计划任务、Web SSH 终端和进程启停属于高权限功能，仅登录管理员可用；WebSocket 校验 CSRF 与同源 Origin，顶层的系统目录受保护，破坏性操作使用原生 `<dialog>` 二次确认。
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

不想敲命令也可以打开官网在线安装页：<https://toolbox.miyuku.dpdns.org/online/>，填写 SSH 主机、端口、账号和密码即可在线安装或卸载。

### 2. 通过 SSH 打开终端菜单并开启面板

```bash
sudo toolbox
# 也可以输入 sudo tb
```

进入菜单后选择：

```text
15) Web 管理面板（初始化 / 开启 / 关闭）
  → 1) 初始化并开启 Web 面板
      → 1) 一键默认配置开启（0.0.0.0:8848 · 随机密码 · 自动放行端口）
      → 2) 自定义配置（默认值已预填）
```

- **一键默认配置**：监听 `0.0.0.0`、端口 `8848`、自动生成 16 位随机密码（只显示一次），并尝试自动放行本机防火墙端口，同时检测宝塔 / 1Panel 和云厂商给出放行指引。
- **自定义配置**：按提示设置监听地址、端口、登录密码；想给宝塔 / Nginx 反代就填 `127.0.0.1`。

完成后会写入 `/etc/toolbox/config.json`（权限 `0600`），在 systemd 环境下自动写入并启动 `toolbox.service`，并输出访问地址（例如 `http://服务器IP:8848/`）、端口放行摘要和放行步骤。云安全组一般仍需按提示手动放行 TCP 8848。

之后查看状态、重置密码、修改端口 / 监听地址、关闭面板都可以在同一菜单里完成；没有 systemd 的环境可以选择「前台运行面板」，或执行 `sudo toolbox serve`。

如果顶栏显示「未使用 systemd」或「配置已开启但面板未运行」，通常是重装 / 卸载后 `toolbox.service` 被移除了。普通 VPS（PID 1 是 systemd）执行下面命令即可重新写入并启动 systemd 服务，不会修改已有密码和端口：

```bash
sudo toolbox panel enable --listen 0.0.0.0 --port 8848
# 也可以在终端菜单里操作：15) Web 管理面板 → 5) 启用 / 修复 systemd 托管
```

先确认当前环境是否真的支持 systemd：

```bash
ps -p 1 -o comm=            # 正常应输出 systemd
ls -ld /run/systemd/system  # 存在该目录
command -v systemctl        # 能找到 /usr/bin/systemctl
echo "$TOOLBOX_CONFIG"       # 不应有值；有值请先 unset TOOLBOX_CONFIG
```

- **PID 1 不是 systemd**（常见于 OpenVZ / LXC / Docker 容器或 chroot）：容器内无法开启 systemd，这不是 Toolbox 能切换的开关；使用 `sudo toolbox serve` 前台运行，或交给宿主机 / 面板的守护进程托管。
- **普通 Debian / Ubuntu VPS 但缺少 systemd**：可尝试 `sudo apt update && sudo apt install -y systemd systemd-sysv`，确认 `/sbin/init` 指向 systemd 后重启；云厂商自定义精简镜像或 OpenVZ 容器通常无法通过安装软件包解决。
- **设置过 `TOOLBOX_CONFIG`**：Toolbox 会刻意跳过 systemd 操作，执行 `unset TOOLBOX_CONFIG` 后重新运行 `sudo toolbox`。

### 3. 面板菜单与脚本模式

```text
15) Web 管理面板
  1) 查看访问地址与运行状态
  2) 重置登录密码
  3) 修改端口 / 监听地址
  4) 关闭 Web 面板
  5) 启用 / 修复 systemd 托管
  6) 前台运行面板（调试 / 无 systemd 时）
```

未开启面板时菜单为「初始化并开启 Web 面板 / 查看当前配置」。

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
```

卸载脚本会停止并移除 `toolbox.service`、`toolbox-update.service`、`toolbox-update.timer`，删除 `/usr/local/bin/toolbox` 与 `/usr/local/bin/tb`，保留 `/etc/toolbox` 配置。需要连同配置、备份与 Toolbox 写入的 sysctl 配置一起清除：

```bash
curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/uninstall.sh | sudo env TOOLBOX_PURGE=1 sh
```

也可以在官网在线安装页 <https://toolbox.miyuku.dpdns.org/online/> 选择「卸载」，勾选是否同时清除配置。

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

| 系统巡检 | 防火墙放行 |
| --- | --- |
| ![系统巡检](docs/screenshots/checkup.png) | ![防火墙放行](docs/screenshots/firewall.png) |

| 运维工具（磁盘与大文件） | 系统更新 |
| --- | --- |
| ![运维工具](docs/screenshots/tools-disk.png) | ![系统更新](docs/screenshots/update.png) |

| 网络诊断 | 监听端口 |
| --- | --- |
| ![网络诊断](docs/screenshots/network.png) | ![监听端口](docs/screenshots/ports.png) |

| 进程管理 | SSH 终端 |
| --- | --- |
| ![进程管理](docs/screenshots/processes.png) | ![SSH 终端](docs/screenshots/ssh.png) |

| 实时监控 | 文件管理 |
| --- | --- |
| ![实时监控](docs/screenshots/monitor.png) | ![文件管理](docs/screenshots/files.png) |

| Docker 容器 | 计划任务 |
| --- | --- |
| ![Docker 容器](docs/screenshots/docker.png) | ![计划任务](docs/screenshots/tasks.png) |

Monaco 代码编辑器（VS Code 同款内核，离线内嵌在二进制中）：

![Monaco 代码编辑器](docs/screenshots/editor.png)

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
- **高权限操作边界**：文件管理器、Docker 操作、计划任务、Web SSH 终端与进程启停均以面板进程身份（默认 root）运行，仅登录管理员可用；文件管理保护 `/`、`/etc`、`/usr`、`/var` 等顶层系统目录不被直接删除 / 改名 / chmod，上传限制 200 MiB 且不覆盖同名文件，文本编辑限制 2 MiB 并拒绝二进制；计划任务命令由 `/bin/sh -c` 执行并写入独立日志。WebSocket 校验 CSRF、会话与同源 Origin；进程操作禁止 PID 1 与面板自身，面板启动的进程按进程组结束。破坏性操作使用原生 `<dialog>` 二次确认；自更新会校验 `checksums.txt` 的 SHA-256，替换前备份旧版本为 `toolbox.bak`。
- **Web 终端传输**：面板为 HTTP 时终端输入为明文，页面会给出醒目的黄色警告；公网长期使用请启用 HTTPS，或监听 127.0.0.1 交给 Nginx 反代，或通过 SSH 隧道访问。

> 直接使用 `http://IP:端口` 时流量为明文。公网长期使用建议二选一：
> 1. 脚本模式下 `--tls-cert` / `--tls-key` 指定证书启用 HTTPS，或菜单里初始化后由 Nginx 反代；
> 2. 菜单初始化时监听地址填 `127.0.0.1`，由宝塔 / Nginx 反向代理并复用已有 Let's Encrypt 证书。

### 宝塔 Nginx 反向代理示例

面板先只监听本机：运行 `sudo toolbox` → `15) Web 管理面板` → `1) 初始化并开启 Web 面板` → `2) 自定义配置`，监听地址填 `127.0.0.1`、端口填 `8848`；或者用脚本模式：

```bash
sudo toolbox panel enable --listen 127.0.0.1 --port 8848
```

在宝塔站点 `toolbox.miyuku.dpdns.org` 的「反向代理」或配置文件中加入（证书路径以宝塔 SSL 页面实际路径为准）：

```nginx
location / {
    proxy_pass http://127.0.0.1:8848;
    proxy_set_header Host $http_host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 3600s;
}
```

`Upgrade` / `Connection` 与 `proxy_read_timeout` 是 Web SSH 终端（WebSocket）必需的，缺少它们终端会一直卡在「连接中」。面板检测到 `X-Forwarded-Proto: https` 时会为 Cookie 加上 `Secure` 并返回 HSTS。

## CLI

```text
sudo toolbox / toolbox menu              交互式终端菜单（推荐）
toolbox sysinfo [--json]                 系统信息
toolbox ports [--json]                   监听端口
toolbox dns <域名> [--type A] [--json]    DNS 查询
toolbox tcp <主机> <端口> [--timeout 3]   TCP 连通性检测
toolbox http <URL> [--json]               HTTP / SSL 检测
toolbox checkup [--json]                  系统巡检评分
toolbox firewall [--port 8848] [--allow] [--json]   防火墙 / 面板 / 云厂商检测与放行
toolbox disk [--path /] [--top 20]        目录磁盘占用
toolbox largefiles [--path /] [--min-mb 50] [--limit 20]  大文件查找
toolbox services [list|start|stop|restart|reload|enable|disable] [服务名]
toolbox logs [--lines 80]                 系统日志
toolbox monitor [--watch] [--interval 1] [--json]   实时监控（CPU / 内存 / 网络 / 磁盘）
toolbox docker [ps|images|start|stop|restart|pause|unpause|kill|rm|logs|pull|prune] [容器或镜像]   Docker 容器与镜像管理
toolbox task <list|add|enable|disable|delete|run|log|status> [任务 ID]   Cron 计划任务（add 支持 --name/--schedule/--command/--workdir）
toolbox speed [--size 10]                 网络测速
toolbox sshaudit [--json]                 SSH 安全审计
toolbox siteenv [--json]                  建站环境与服务器面板检测
toolbox packages [updates|update|upgrade|install|remove|autoremove|clean] [包名]
toolbox backup [create|list|restore <文件>]   配置备份与恢复
toolbox update [--check] [--force]         检查更新并自更新（--auto 供 timer 调用）
toolbox autoupdate [status|on|off]         自动更新定时器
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
├── advanced_commands.go         monitor / docker / task 的 CLI 实现
├── advanced_tui.go              实时监控、Docker、计划任务的终端菜单页面
├── internal/
│   ├── auth/                    PBKDF2 密码哈希、随机密码
│   ├── config/                  配置读写（/etc/toolbox/config.json）
│   ├── firewall/                防火墙 / 面板 / 云厂商检测与自动放行
│   ├── nettools/                DNS / TCP / HTTP+TLS 探测
│   ├── ops/                     巡检、初始化、磁盘、服务、日志、进程启停、测速、SSH 审计、建站环境、软件包、备份、监控、文件、Docker、计划任务
│   ├── server/                  HTTP 服务、会话、CSRF、API（含 SSE 监控流）与 Web SSH 终端（WebSocket + PTY）
│   ├── sysd/                    systemd 单元写入与控制
│   ├── system/                  /proc 系统信息、端口、进程采集
│   └── update/                  检查更新、自更新、自动更新 systemd timer
├── web/                         内嵌前端（HTML / CSS / JS / SVG / xterm.js / addon-fit）
├── online/                      官网 SSH 在线安装 / 卸载（PHP + phpseclib + MySQL 任务表）
├── docs/                        官网落地页、截图、前端知识库评测
├── install.sh                   一键安装脚本
├── uninstall.sh                 卸载脚本（含自动更新 timer 清理）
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
| GET | `/api/processes` | 进程列表（250ms 采样，最多 300 个，返回 `panel_pid`） |
| POST | `/api/processes/kill` | `{pid, signal}` 结束进程，`signal` 支持 `TERM` / `KILL` |
| POST | `/api/processes/start` | `{command, workdir}` 后台启动进程，输出写入 `/var/log/toolbox/processes.log` |
| GET | `/api/processes/log` | 最近手动启动日志（`?lines=120`） |
| GET | `/api/ssh/info` | 面板用户、主机名、Shell、TLS 与并发会话数 |
| GET | `/api/ssh/ws` | WebSocket + PTY 的 Web SSH 终端（需登录与 `csrf` 参数） |
| POST | `/api/tools/dns` | `{host,type}` |
| POST | `/api/tools/tcp` | `{host,port,timeout_ms}` |
| POST | `/api/tools/http` | `{url}`，返回状态码、响应头与 TLS 证书信息 |
| POST | `/api/tools/speed` | `{size_mb}` 网络测速 |
| GET | `/api/checkup` | 系统巡检评分 |
| GET / POST | `/api/firewall` · `/api/firewall/open` | 防火墙检测 / 自动放行端口 |
| GET | `/api/disk` · `/api/largefiles` | 目录占用 / 大文件查找 |
| GET / POST | `/api/services` · `/api/services/action` | systemd 服务列表 / 启停等动作 |
| GET | `/api/logs` · `/api/sshaudit` · `/api/siteenv` | 日志 / SSH 审计 / 建站环境 |
| GET / POST | `/api/init/status` · `/api/init/action` | 初始化状态 / 时区 NTP BBR swappiness |
| GET | `/api/packages` | 可更新软件包（只读） |
| GET / POST | `/api/backups` · `/api/backups/restore` | 备份列表与创建 / 恢复 |
| GET / POST | `/api/update` · `/api/update/apply` · `/api/autoupdate` | 检查更新 / 应用更新 / 自动更新开关 |
| GET | `/api/monitor` · `/api/monitor/stream` | 当前监控快照 / SSE 每秒推送 `event: metrics` |
| GET | `/api/files` · `/api/files/read` · `/api/files/download` | 目录列表 / 读取文本 / 下载文件 |
| POST | `/api/files/write` · `/api/files/mkdir` · `/api/files/create` · `/api/files/rename` · `/api/files/delete` · `/api/files/chmod` · `/api/files/upload` | 原子写入文本 / 新建目录 / 新建文件 / 重命名移动 / 删除 / 修改权限 / 流式上传 |
| GET / POST | `/api/docker` · `/api/docker/action` · `/api/docker/logs` · `/api/docker/pull` · `/api/docker/prune` | Docker 概览 / 容器动作（start、stop、restart、pause、unpause、kill、remove）/ 日志 / 拉取镜像 / 清理 |
| GET / POST | `/api/tasks` · `/api/tasks/save` · `/api/tasks/delete` · `/api/tasks/toggle` · `/api/tasks/run` · `/api/tasks/log` | 计划任务列表与 Cron 状态 / 保存 / 删除 / 启停 / 立即运行 / 日志 |

## 开发

需要 Go 1.23+。

```bash
go test ./...
go vet ./...
go build -ldflags "-X main.version=1.3.1" -o dist/toolbox .
./build.sh 1.3.1        # 生成 dist/toolbox_1.3.1_linux_{amd64,arm64}.tar.gz 与 checksums.txt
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