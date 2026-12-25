package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/dawgnation1986/toolbox/internal/auth"
	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/firewall"
	"github.com/dawgnation1986/toolbox/internal/ops"
	"github.com/dawgnation1986/toolbox/internal/sysd"
	"github.com/dawgnation1986/toolbox/internal/system"
	"github.com/dawgnation1986/toolbox/internal/update"
)

var bannerLines = []string{
	"███╗   ███╗  ██╗  ██╗   ██╗  ██╗   ██╗  ██╗  ██╗  ██╗   ██╗",
	"████╗ ████║  ██║  ╚██╗ ██╔╝  ██║   ██║  ██║ ██╔╝  ██║   ██║",
	"██╔████╔██║  ██║   ╚████╔╝   ██║   ██║  █████╔╝   ██║   ██║",
	"██║╚██╔╝██║  ██║    ╚██╔╝    ██║   ██║  ██╔═██╗   ██║   ██║",
	"██║ ╚═╝ ██║  ██║     ██║     ╚██████╔╝  ██║  ██╗  ╚██████╔╝",
	"╚═╝     ╚═╝  ╚═╝     ╚═╝      ╚═════╝   ╚═╝  ╚═╝   ╚═════╝ ",
}

type tui struct {
	in      *bufio.Reader
	out     io.Writer
	color   bool
	clear   bool
	cfgPath string
}

func newTUI() *tui {
	cfgPath := config.Path()
	return &tui{
		in:      bufio.NewReader(os.Stdin),
		out:     os.Stdout,
		color:   isTerminal(os.Stdout) && os.Getenv("NO_COLOR") == "",
		clear:   isTerminal(os.Stdout) && isTerminal(os.Stdin),
		cfgPath: cfgPath,
	}
}

func isTerminal(f *os.File) bool {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&termios)), 0, 0, 0)
	return errno == 0
}

func runMenu(webOnly bool) error {
	t := newTUI()
	if webOnly {
		return t.webPanelMenu()
	}
	return t.mainMenu()
}

func (t *tui) c(code, s string) string {
	if !t.color {
		return s
	}
	return code + s + ansiReset
}

func (t *tui) redraw() {
	if t.clear {
		fmt.Fprint(t.out, "\033[H\033[2J")
	}
}

func (t *tui) drawHeader() {
	t.redraw()
	ov := system.Collect()
	for _, line := range bannerLines {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiCyan, line))
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s  %s\n", t.c(ansiBold, "Miyuku Toolbox "+version), t.c(ansiDim, "· 云服务器工具箱"))
	fmt.Fprintf(t.out, "  %s %s   %s %s   %s %s\n", t.c(ansiDim, "主机:"), ov.Hostname, t.c(ansiDim, "系统:"), ov.OS, t.c(ansiDim, "架构:"), ov.Arch)
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiDim, "Web 面板:"), t.panelStateText())
	fmt.Fprintln(t.out)
}

func (t *tui) panelStateText() string {
	cfg, err := config.Load(t.cfgPath)
	if err != nil {
		return t.c(ansiRed, "配置读取失败")
	}
	if !cfg.Panel.Enabled {
		return t.c(ansiYellow, "未开启（默认关闭，只能从 SSH 终端菜单开启）")
	}
	addr := panelAddr(cfg)
	listening := panelListening(cfg)
	if useSystemd() && sysd.WriterExists() {
		st := sysd.StatusText()
		if st == "运行中" && listening {
			return t.c(ansiGreen, "已开启 · systemd 运行中 · "+addr)
		}
		if st == "运行中" {
			return t.c(ansiYellow, "已开启 · systemd 启动中/端口尚未监听 · "+addr)
		}
		return t.c(ansiYellow, "已开启 · systemd "+st+" · "+addr+"（菜单 15 可修复）")
	}
	if listening {
		return t.c(ansiYellow, "运行中 · "+addr+"（未使用 systemd，菜单 15 可切回）")
	}
	return t.c(ansiRed, "配置已开启但面板未运行 · "+addr+"（未使用 systemd，菜单 15 查看修复方法）")
}

func (t *tui) section(title string) {
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiCyan+ansiBold, "❯ "+title))
}

func (t *tui) item(key, label, suffix string) {
	fmt.Fprintf(t.out, "  %s %s", t.c(ansiBlue+ansiBold, key+")"), label)
	if suffix != "" {
		fmt.Fprintf(t.out, "  %s", suffix)
	}
	fmt.Fprintln(t.out)
}

func (t *tui) readLine() (string, error) {
	line, err := t.in.ReadString('\n')
	if err != nil {
		if len(line) == 0 {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (t *tui) ask(label, def, hint string) (string, error) {
	if hint != "" {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, hint))
	}
	if def != "" {
		fmt.Fprintf(t.out, "  %s [%s]: ", label, def)
	} else {
		fmt.Fprintf(t.out, "  %s: ", label)
	}
	line, err := t.readLine()
	if err != nil {
		fmt.Fprintln(t.out)
		return "", err
	}
	v := strings.TrimSpace(line)
	if v == "" {
		v = def
	}
	return v, nil
}

func (t *tui) askSecret(label, hint string) (string, error) {
	if hint != "" {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, hint))
	}
	fmt.Fprintf(t.out, "  %s: ", label)
	if !isTerminal(os.Stdin) {
		line, err := t.readLine()
		fmt.Fprintln(t.out)
		if err != nil && line == "" {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
	fd := int(os.Stdin.Fd())
	var old syscall.Termios
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCGETS), uintptr(unsafe.Pointer(&old)), 0, 0, 0); errno != 0 {
		line, err := t.readLine()
		fmt.Fprintln(t.out)
		return strings.TrimSpace(line), err
	}
	noEcho := old
	noEcho.Lflag &^= syscall.ECHO
	_, _, _ = syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCSETS), uintptr(unsafe.Pointer(&noEcho)), 0, 0, 0)
	restore := func() {
		_, _, _ = syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TCSETS), uintptr(unsafe.Pointer(&old)), 0, 0, 0)
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case <-sigCh:
			restore()
			fmt.Fprintln(t.out)
			os.Exit(130)
		case <-done:
		}
	}()
	line, err := t.readLine()
	close(done)
	signal.Stop(sigCh)
	restore()
	fmt.Fprintln(t.out)
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (t *tui) printErr(err error) {
	fmt.Fprintf(t.out, "\n  %s %s\n", t.c(ansiBold+ansiRed, "✗"), t.c(ansiRed, err.Error()))
}

func (t *tui) printOK(msg string) {
	fmt.Fprintf(t.out, "\n  %s %s\n", t.c(ansiBold+ansiGreen, "✓"), t.c(ansiGreen, msg))
}

func (t *tui) pause() {
	fmt.Fprintf(t.out, "\n  %s", t.c(ansiDim, "按回车返回..."))
	_, _ = t.readLine()
}

func eofOK(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func (t *tui) mainMenu() error {
	for {
		t.drawHeader()
		cfg, _ := config.Load(t.cfgPath)
		panelTag := t.c(ansiYellow, "[未开启]")
		if cfg.Panel.Enabled {
			panelTag = t.c(ansiGreen, "[已开启]")
		}
		t.item("1", "系统信息概览", "")
		t.item("2", "系统巡检与评分", "")
		t.item("3", "系统初始化与优化（时区 / NTP / BBR）", "")
		t.item("4", "软件安装与管理（apt / dnf / yum）", "")
		t.item("5", "防火墙与端口放行（自动放行 + 面板/云厂商指引）", "")
		t.item("6", "网络与诊断（DNS / TCP / HTTP / 测速）", "")
		t.item("7", "监听端口与进程", "")
		t.item("8", "磁盘占用与大文件", "")
		t.item("9", "服务管理（systemd）", "")
		t.item("10", "日志查看", "")
		t.item("11", "建站环境与面板检测（宝塔 / 1Panel）", "")
		t.item("12", "SSH 安全审计", "")
		t.item("13", "备份与恢复", "")
		t.item("14", "检查更新与自动更新", t.c(ansiDim, "当前 "+version))
		t.item("15", "Web 管理面板（初始化 / 开启 / 关闭）", panelTag)
		t.item("16", "实时监控（CPU / 内存 / 网络 / 磁盘动态刷新）", t.c(ansiGreen, "[新]"))
		t.item("17", "Docker 容器管理（启停 / 日志 / 镜像 / 清理）", t.c(ansiGreen, "[新]"))
		t.item("18", "计划任务（Cron 定时执行 / 日志 / 手动运行）", t.c(ansiGreen, "[新]"))
		t.item("19", "帮助与关于", "")
		t.item("0", "退出", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-19]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "1":
			if err := t.showSysinfo(); err != nil {
				return eofOK(err)
			}
		case "2":
			if err := t.checkupMenu(); err != nil {
				return eofOK(err)
			}
		case "3":
			if err := t.initMenu(); err != nil {
				return eofOK(err)
			}
		case "4":
			if err := t.packagesMenu(); err != nil {
				return eofOK(err)
			}
		case "5":
			if err := t.firewallMenu(); err != nil {
				return eofOK(err)
			}
		case "6":
			if err := t.networkMenu(); err != nil {
				return eofOK(err)
			}
		case "7":
			if err := t.portsProcessMenu(); err != nil {
				return eofOK(err)
			}
		case "8":
			if err := t.diskMenu(); err != nil {
				return eofOK(err)
			}
		case "9":
			if err := t.servicesMenu(); err != nil {
				return eofOK(err)
			}
		case "10":
			if err := t.logsMenu(); err != nil {
				return eofOK(err)
			}
		case "11":
			if err := t.siteEnvMenu(); err != nil {
				return eofOK(err)
			}
		case "12":
			if err := t.sshAuditMenu(); err != nil {
				return eofOK(err)
			}
		case "13":
			if err := t.backupMenu(); err != nil {
				return eofOK(err)
			}
		case "14":
			if err := t.updateMenu(); err != nil {
				return eofOK(err)
			}
		case "15":
			if err := t.webPanelMenu(); err != nil {
				return eofOK(err)
			}
		case "16":
			if err := t.monitorMenu(); err != nil {
				return eofOK(err)
			}
		case "17":
			if err := t.dockerMenu(); err != nil {
				return eofOK(err)
			}
		case "18":
			if err := t.tasksMenu(); err != nil {
				return eofOK(err)
			}
		case "19":
			if err := t.showHelp(); err != nil {
				return eofOK(err)
			}
		case "0":
			return nil
		default:
			t.printErr(errors.New("无效选项，请输入 0-19 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) showSysinfo() error {
	fmt.Fprintln(t.out)
	if err := cmdSysinfo(nil); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) showPorts() error {
	t.drawHeader()
	t.section("监听端口")
	if err := cmdPorts(nil); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) showProcesses() error {
	t.drawHeader()
	t.section("进程列表（CPU 占用 Top 30）")
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiDim, "正在采样 250ms，请稍候..."))
	procs, total := system.Processes(30)
	fmt.Fprintf(t.out, "  %-7s %7s %10s %-12s %-6s %s\n", "PID", "CPU%", "内存", "用户", "状态", "进程")
	for _, p := range procs {
		fmt.Fprintf(t.out, "  %-7d %6.1f%% %10s %-12s %-6s %s\n", p.PID, p.CPUPercent, humanBytes(p.RSS), p.User, p.State, p.Name)
	}
	fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiDim, fmt.Sprintf("共 %d 个进程，已按 CPU 占用排序显示前 %d 个", total, len(procs))))
	t.pause()
	return nil
}

func (t *tui) portsProcessMenu() error {
	for {
		t.drawHeader()
		t.section("监听端口与进程")
		t.item("1", "查看监听端口", "")
		t.item("2", "查看进程列表（CPU 占用 Top 30）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-2]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "1":
			if err := t.showPorts(); err != nil {
				return eofOK(err)
			}
		case "2":
			if err := t.showProcesses(); err != nil {
				return eofOK(err)
			}
		case "0":
			return nil
		default:
			t.printErr(errors.New("无效选项，请输入 0-2 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) networkMenu() error {
	for {
		t.drawHeader()
		t.section("网络与诊断")
		t.item("1", "DNS 记录查询（A / AAAA / CNAME / MX / TXT / NS）", "")
		t.item("2", "TCP 端口连通性检测", "")
		t.item("3", "HTTP 状态与 SSL 证书检测", "")
		t.item("4", "网络测速（下行带宽）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-4]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "1":
			if err := t.dnsQuery(); err != nil {
				return eofOK(err)
			}
		case "2":
			if err := t.tcpProbe(); err != nil {
				return eofOK(err)
			}
		case "3":
			if err := t.httpProbe(); err != nil {
				return eofOK(err)
			}
		case "4":
			if err := t.speedTest(); err != nil {
				return eofOK(err)
			}
		case "0":
			return nil
		default:
			t.printErr(errors.New("无效选项，请输入 0-4 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) speedTest() error {
	t.section("网络测速")
	size, err := t.ask("下载测试大小（MB）", "10", "直接回车使用 10 MB 测试文件；网络较慢可改 5")
	if err != nil {
		return err
	}
	n, convErr := strconv.Atoi(size)
	if convErr != nil || n < 1 || n > 100 {
		n = 10
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "正在测速，最多可能需要 45 秒，请稍候..."))
	if err := cmdSpeed([]string{"--size", strconv.Itoa(n)}); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) dnsQuery() error {
	t.section("DNS 记录查询")
	domain, err := t.ask("域名", "", "例如 example.com 或 toolbox.miyuku.dpdns.org")
	if err != nil {
		return err
	}
	if domain == "" {
		t.printErr(errors.New("域名不能为空"))
		t.pause()
		return nil
	}
	typ, err := t.ask("记录类型", "A", "可选 A / AAAA / CNAME / MX / TXT / NS")
	if err != nil {
		return err
	}
	fmt.Fprintln(t.out)
	if err := cmdDNS([]string{domain, "--type", typ}); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) tcpProbe() error {
	t.section("TCP 端口连通性检测")
	host, err := t.ask("主机 / 域名", "", "例如 127.0.0.1 或 example.com")
	if err != nil {
		return err
	}
	if host == "" {
		t.printErr(errors.New("主机不能为空"))
		t.pause()
		return nil
	}
	portStr, err := t.ask("端口", "", "1-65535，例如 443 或 8848")
	if err != nil {
		return err
	}
	port, convErr := strconv.Atoi(portStr)
	if convErr != nil || port < 1 || port > 65535 {
		t.printErr(errors.New("端口必须是 1-65535 的数字"))
		t.pause()
		return nil
	}
	timeout, err := t.ask("超时秒数", "3", "")
	if err != nil {
		return err
	}
	if _, convErr := strconv.Atoi(timeout); convErr != nil {
		timeout = "3"
	}
	fmt.Fprintln(t.out)
	if err := cmdTCP([]string{"--timeout", timeout, host, strconv.Itoa(port)}); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) httpProbe() error {
	t.section("HTTP 状态与 SSL 证书检测")
	url, err := t.ask("URL", "", "例如 https://toolbox.miyuku.dpdns.org/")
	if err != nil {
		return err
	}
	if url == "" {
		t.printErr(errors.New("URL 不能为空"))
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	if err := cmdHTTP([]string{url}); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) showHelp() error {
	t.drawHeader()
	t.section("帮助与关于")
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiWhite, "Miyuku Toolbox 是一个单文件 Linux 云服务器工具箱，内置终端菜单和 Web 管理面板。"))
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiGray, "Web 面板默认关闭且不会监听任何端口，只能在这台服务器的 SSH 终端里通过菜单开启。"))
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiCyan, "常用操作："))
	fmt.Fprintf(t.out, "  %s 直接运行 %s 打开本菜单（也可以使用 %s）\n", t.c(ansiCyan, "•"), t.c(ansiBold+ansiGreen, "sudo toolbox"), t.c(ansiBold+ansiGreen, "sudo tb"))
	fmt.Fprintf(t.out, "  %s 在「15) Web 管理面板」里选择「初始化并开启 Web 面板」，可直接回车使用一键默认配置（%s + %s + %s）\n", t.c(ansiCyan, "•"), t.c(ansiYellow, "0.0.0.0:8848"), t.c(ansiYellow, "随机密码"), t.c(ansiGreen, "自动放行本机防火墙"))
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s 初始化时会自动生成 16 位随机密码（只显示一次），也可以自己输入至少 8 位密码\n", t.c(ansiCyan, "•"))
	fmt.Fprintf(t.out, "  %s 开启面板时会自动尝试放行本机防火墙（ufw / firewalld / iptables），并检测宝塔 / 1Panel 与云厂商，给出对应放行位置\n", t.c(ansiCyan, "•"))
	fmt.Fprintf(t.out, "  %s 需要 HTTPS 时，可在宝塔/Nginx 把域名反代到 127.0.0.1:端口，或在脚本模式下传 %s / %s\n", t.c(ansiCyan, "•"), t.c(ansiCyan, "--tls-cert"), t.c(ansiCyan, "--tls-key"))
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiYellow, "systemd 托管说明："))
	fmt.Fprintf(t.out, "  %s 面板默认写入 %s 并设置开机自启；若顶栏显示「未使用 systemd」：\n", t.c(ansiCyan, "•"), t.c(ansiCyan, "toolbox.service"))
	fmt.Fprintf(t.out, "    %s 普通 VPS：执行 %s 可写入并启动 systemd 服务\n", t.c(ansiGreen, "1."), t.c(ansiBold+ansiGreen, "sudo toolbox panel enable --listen 0.0.0.0 --port 8848"))
	fmt.Fprintf(t.out, "    %s 也可以在本菜单「15) Web 管理面板」→「%s」一键修复\n", t.c(ansiGreen, "2."), t.c(ansiBold+ansiGreen, "5) 启用 / 修复 systemd 托管"))
	fmt.Fprintf(t.out, "    %s 容器 / OpenVZ（PID 1 不是 systemd）：容器内无法开启 systemd，请用「%s」前台运行\n", t.c(ansiGreen, "3."), t.c(ansiBold+ansiGreen, "6) 前台运行面板"))
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiCyan, "脚本模式（可选）："))
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiGray, "toolbox sysinfo | ports | dns | tcp | http | firewall | checkup | disk | largefiles | services | logs | speed | sshauth | siteenv | packages | backup | update | autoupdate | panel status | panel enable | panel disable"))
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "项目地址:"), t.c(ansiBlue+ansiUnder, "https://github.com/dawgnation1986/toolbox"))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "配置文件:"), t.c(ansiCyan, t.cfgPath))
	t.pause()
	return nil
}

func (t *tui) webPanelMenu() error {
	for {
		t.drawHeader()
		cfg, err := config.Load(t.cfgPath)
		if err != nil {
			t.printErr(err)
			t.pause()
			return nil
		}
		t.section("Web 管理面板")
		t.panelInfo(cfg)

		if !cfg.Panel.Enabled {
			fmt.Fprintln(t.out)
			t.item("1", "初始化并开启 Web 面板", "")
			t.item("2", "查看当前配置", "")
			t.item("0", "返回主菜单", "")
			fmt.Fprintln(t.out)
			choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-2]"), "", "")
			if err != nil {
				return eofOK(err)
			}
			switch choice {
			case "1":
				if err := t.webInit(); err != nil {
					return eofOK(err)
				}
			case "2":
				fmt.Fprintln(t.out)
				printPanelStatus(t.cfgPath, cfg)
				t.pause()
			case "0":
				return nil
			default:
				t.printErr(errors.New("无效选项，请输入 0-2 之间的数字"))
				t.pause()
			}
			continue
		}

		fmt.Fprintln(t.out)
		t.item("1", "查看访问地址与运行状态", "")
		t.item("2", "重置登录密码", "")
		t.item("3", "修改端口 / 监听地址", "")
		t.item("4", "关闭 Web 面板", "")
		systemdTag := t.c(ansiGreen, "推荐 · 开机自启")
		if useSystemd() && sysd.WriterExists() && sysd.StatusText() == "运行中" && panelListening(cfg) {
			systemdTag = t.c(ansiGreen, "当前已启用")
		} else if !sysd.Available() || !useSystemd() {
			systemdTag = t.c(ansiRed, "当前系统不可用 / 已禁用")
		}
		t.item("5", "启用 / 修复 systemd 托管", systemdTag)
		t.item("6", "前台运行面板（调试 / 无 systemd 时）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-6]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "1":
			fmt.Fprintln(t.out)
			printPanelStatus(t.cfgPath, cfg)
			t.pause()
		case "2":
			if err := t.webResetPassword(cfg); err != nil {
				return eofOK(err)
			}
		case "3":
			if err := t.webModify(cfg); err != nil {
				return eofOK(err)
			}
		case "4":
			if err := t.webDisable(cfg); err != nil {
				return eofOK(err)
			}
		case "5":
			if err := t.webEnableSystemd(cfg); err != nil {
				return eofOK(err)
			}
		case "6":
			if err := t.webServeForeground(cfg); err != nil {
				return eofOK(err)
			}
		case "0":
			return nil
		default:
			t.printErr(errors.New("无效选项，请输入 0-6 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) panelInfo(cfg config.Config) {
	listening := panelListening(cfg)
	if cfg.Panel.Enabled {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "面板状态:"), t.c(ansiGreen, "已开启"))
		if useSystemd() && sysd.WriterExists() {
			st := sysd.StatusText()
			stCode := ansiYellow
			portState := "端口未监听"
			if listening {
				portState = "端口已监听"
			}
			if st == "运行中" && listening {
				stCode = ansiGreen
			}
			fmt.Fprintf(t.out, "  %s systemd %s（%s）\n", t.c(ansiBold, "服务状态:"), t.c(stCode, st), portState)
		} else if listening {
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "服务状态:"), t.c(ansiYellow, "运行中（未使用 systemd，前台 / 手动启动）"))
		} else {
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "服务状态:"), t.c(ansiRed, "未运行（未使用 systemd）"))
		}
	} else {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "面板状态:"), t.c(ansiYellow, "未开启（默认关闭）"))
	}
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "监听地址:"), t.c(ansiCyan, panelAddr(cfg)))
	if cfg.Panel.TLSCert != "" {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "HTTPS:"), t.c(ansiGreen, "已配置 ("+cfg.Panel.TLSCert+")"))
	} else {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "HTTPS:"), t.c(ansiDim, "未配置（仅 HTTP，可由 Nginx 反代提供 HTTPS）"))
	}
	if cfg.Panel.PasswordHash != "" {
		fmt.Fprintf(t.out, "  %s %s   登录密码: %s\n", t.c(ansiBold, "登录账号:"), t.c(ansiCyan, cfg.Panel.Username), t.c(ansiGreen, "已设置"))
	} else {
		fmt.Fprintf(t.out, "  %s %s   登录密码: %s\n", t.c(ansiBold, "登录账号:"), t.c(ansiCyan, cfg.Panel.Username), t.c(ansiYellow, "未设置"))
	}
	if cfg.Panel.Enabled {
		scheme := "http"
		if cfg.Panel.TLSCert != "" {
			scheme = "https"
		}
		urls := accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port)
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "访问地址:"), t.c(ansiCyan, urls[0]))
		for _, u := range urls[1:] {
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiDim, "备用地址:"), t.c(ansiDim, u))
		}
		if hint := panelSystemdHint(cfg); hint != "" {
			hintCode := ansiYellow
			if strings.Contains(hint, "不是由 systemd") || strings.Contains(hint, "未安装") || strings.Contains(hint, "无法") || strings.Contains(hint, "未运行") {
				hintCode = ansiRed
			}
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiYellow, "systemd 提示:"), t.c(hintCode, hint))
		}
	}
}

func portBusy(listen string, port int) bool {
	addr := net.JoinHostPort(listen, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func (t *tui) webInit() error {
	cfg, err := config.Load(t.cfgPath)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.section("初始化并开启 Web 管理面板")
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "面板默认关闭；初始化后会写入配置，并在 systemd 环境下自动启动服务。"))
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiDim, "默认配置已自动填好：监听 0.0.0.0:8848，自动生成 16 位密码，并自动尝试放行本机防火墙。"))
	t.item("1", "一键默认配置开启（推荐）", t.c(ansiDim, "0.0.0.0:8848 · 随机密码 · 自动放行端口"))
	t.item("2", "自定义配置（默认值已预填）", t.c(ansiDim, "自己设置监听地址 / 端口 / 密码"))
	t.item("0", "返回", "")
	fmt.Fprintln(t.out)
	choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-2]"), "1", "")
	if err != nil {
		return err
	}
	switch choice {
	case "0":
		return nil
	case "2":
		return t.webInitCustom(cfg)
	}
	// 一键默认配置
	listen := cfg.Panel.Listen
	if listen == "" {
		listen = config.DefaultListen
	}
	port := cfg.Panel.Port
	if port == 0 {
		port = config.DefaultPort
	}
	if portBusy(listen, port) {
		t.printErr(fmt.Errorf("默认端口 %s:%d 已被占用，请改用自定义配置换一个端口", listen, port))
		ans, err := t.ask("改用自定义配置？[y/N]", "Y", "")
		if err != nil {
			return err
		}
		if strings.EqualFold(ans, "y") || strings.EqualFold(ans, "yes") {
			return t.webInitCustom(cfg)
		}
		return nil
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, fmt.Sprintf("正在使用默认配置开启（%s:%d）并自动放行端口...", listen, port)))
	res, err := enablePanel(t.cfgPath, cfg, port, listen, "", cfg.Panel.TLSCert, cfg.Panel.TLSKey)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.printEnableResultTUI(res)
	t.pause()
	return nil
}

func (t *tui) webInitCustom(cfg config.Config) error {
	t.section("自定义配置（默认值已预填，直接回车即可）")
	listen, err := t.ask("监听地址", cfg.Panel.Listen, "直接回车监听所有网卡；只通过 Nginx 反代访问可填 127.0.0.1")
	if err != nil {
		return err
	}
	if listen == "" {
		listen = cfg.Panel.Listen
	}

	var port int
	for {
		portStr, err := t.ask("面板端口", strconv.Itoa(cfg.Panel.Port), "范围 1-65535；开启时会自动尝试放行本机防火墙")
		if err != nil {
			return err
		}
		p, convErr := strconv.Atoi(strings.TrimSpace(portStr))
		if convErr != nil || p < 1 || p > 65535 {
			t.printErr(errors.New("端口必须是 1-65535 的数字"))
			continue
		}
		if portBusy(listen, p) {
			t.printErr(fmt.Errorf("端口 %s:%d 已被占用，请换一个端口", listen, p))
			continue
		}
		port = p
		break
	}

	var password string
	for {
		v, err := t.askSecret("登录密码（至少 8 位，直接回车自动生成 16 位随机密码）", "输入时不回显；建议直接回车使用随机密码")
		if err != nil {
			return err
		}
		if v == "" {
			password = ""
			break
		}
		if err := auth.ValidatePassword(v); err != nil {
			t.printErr(err)
			continue
		}
		password = v
		break
	}

	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "正在写入配置、启动 Web 面板并自动尝试放行端口..."))
	res, err := enablePanel(t.cfgPath, cfg, port, listen, password, cfg.Panel.TLSCert, cfg.Panel.TLSKey)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.printEnableResultTUI(res)
	t.pause()
	return nil
}

func (t *tui) printEnableResultTUI(res enableResult) {
	cfg := res.cfg
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiGreen+ansiBold, "✓ Web 管理面板已开启"))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "访问地址:"), t.c(ansiCyan, res.urls[0]))
	for _, u := range res.urls[1:] {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiDim, "备用地址:"), u)
	}
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "管理员账号:"), cfg.Panel.Username)
	if res.newPassword != "" {
		fmt.Fprintf(t.out, "  %s %s  %s\n", t.c(ansiBold, "登录密码:"), t.c(ansiYellow+ansiBold, res.newPassword), t.c(ansiYellow, "（仅本次显示，请立即保存）"))
	} else {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "登录密码:"), "保持不变")
	}
	if !res.started {
		fmt.Fprintln(t.out)
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiYellow, "! 面板进程尚未启动（未使用 systemd）。"))
		reason := systemdUnavailableReason()
		if reason == "" {
			reason = "当前环境未使用 systemd"
		}
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiRed, "原因:"), t.c(ansiRed, reason))
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "修复方式:"), t.c(ansiYellow, panelSystemdFixCommand(cfg)))
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "临时启动:"), t.c(ansiCyan, "sudo toolbox serve")+t.c(ansiDim, "（或菜单 15 → 6 前台运行）"))
		if strings.Contains(reason, "不是由 systemd") {
			fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "容器 / OpenVZ 内无法开启 systemd，保持前台运行或交给宿主机守护进程托管即可。"))
		}
	}
	fmt.Fprintln(t.out)
	t.printFirewallReportTUI(res.fw)
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "忘记密码或修改端口：再次运行 sudo toolbox →「15) Web 管理面板」。"))
}

func (t *tui) webResetPassword(cfg config.Config) error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.section("重置登录密码")
	var password string
	for {
		v, err := t.askSecret("新密码（至少 8 位，直接回车自动生成 16 位随机密码）", "输入时不回显；重置成功后旧登录会话会失效")
		if err != nil {
			return err
		}
		if v == "" {
			password = ""
			break
		}
		if err := auth.ValidatePassword(v); err != nil {
			t.printErr(err)
			continue
		}
		password = v
		break
	}
	newPassword, restarted, err := resetPanelPassword(t.cfgPath, cfg, password)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "新登录密码:"), t.c(ansiYellow+ansiBold, newPassword))
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiYellow, "仅本次显示，请立即保存。"))
	if restarted {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiGreen, "面板服务已重启，旧登录会话已失效。"))
	} else if cfg.Panel.Enabled {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "面板未通过 systemd 运行，请重启面板进程后使新密码生效。"))
	}
	t.pause()
	return nil
}

func (t *tui) webModify(cfg config.Config) error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.section("修改端口 / 监听地址")
	listen, err := t.ask("监听地址", cfg.Panel.Listen, "监听所有网卡填 0.0.0.0；只允许本机/Nginx 反代填 127.0.0.1")
	if err != nil {
		return err
	}
	if listen == "" {
		listen = cfg.Panel.Listen
	}
	var port int
	for {
		portStr, err := t.ask("面板端口", strconv.Itoa(cfg.Panel.Port), "范围 1-65535")
		if err != nil {
			return err
		}
		p, convErr := strconv.Atoi(strings.TrimSpace(portStr))
		if convErr != nil || p < 1 || p > 65535 {
			t.printErr(errors.New("端口必须是 1-65535 的数字"))
			continue
		}
		if p == cfg.Panel.Port && listen == cfg.Panel.Listen {
			fmt.Fprintln(t.out)
			fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "监听地址和端口都没有变化。"))
			t.pause()
			return nil
		}
		if p != cfg.Panel.Port && portBusy(listen, p) {
			t.printErr(fmt.Errorf("端口 %s:%d 已被占用，请换一个端口", listen, p))
			continue
		}
		port = p
		break
	}
	res, err := enablePanel(t.cfgPath, cfg, port, listen, "", cfg.Panel.TLSCert, cfg.Panel.TLSKey)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiGreen+ansiBold, "✓ 监听地址和端口已更新"))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "新访问地址:"), t.c(ansiCyan, res.urls[0]))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiDim, "登录密码:"), "保持不变")
	if res.started {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiGreen, "✓ 面板服务已通过 systemd 重启。"))
	} else {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiYellow, "未通过 systemd 启动，请按下方提示处理。"))
		if hint := panelSystemdHint(cfg); hint != "" {
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiYellow, "systemd 提示:"), t.c(ansiYellow, hint))
		}
	}
	fmt.Fprintln(t.out)
	t.printFirewallReportTUI(res.fw)
	t.pause()
	return nil
}

func (t *tui) webDisable(cfg config.Config) error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	ans, err := t.ask("确认关闭 Web 管理面板并停止监听？[y/N]", "N", "")
	if err != nil {
		return err
	}
	if !strings.EqualFold(ans, "y") && !strings.EqualFold(ans, "yes") {
		return nil
	}
	if err := disablePanel(t.cfgPath, cfg); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.printOK("Web 管理面板已关闭，监听端口已停止。")
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "需要时可在本菜单重新初始化并开启。"))
	t.pause()
	return nil
}

func (t *tui) webEnableSystemd(cfg config.Config) error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.section("启用 / 修复 systemd 服务托管")
	if !sysd.Available() {
		reason := systemdUnavailableReason()
		if reason == "" {
			reason = "当前系统不支持 systemd"
		}
		t.printErr(errors.New("无法启用 systemd 托管：" + reason))
		t.pause()
		return nil
	}
	if !useSystemd() {
		reason := systemdUnavailableReason()
		if reason == "" {
			reason = "当前会话禁用了 systemd 托管（请检查 TOOLBOX_CONFIG 环境变量）"
		}
		t.printErr(errors.New("无法启用 systemd 托管：" + reason))
		t.pause()
		return nil
	}
	if panelListening(cfg) && !(sysd.WriterExists() && sysd.StatusText() == "运行中") {
		t.printErr(errors.New("面板端口正在被手动 / 前台进程占用，请先停止它（前台按 Ctrl+C；后台可执行 pkill -f 'toolbox serve'）后再启用 systemd 托管"))
		t.pause()
		return nil
	}
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiDim, "将写入 /etc/systemd/system/toolbox.service，设置开机自启并启动面板。"))
	res, err := enablePanel(t.cfgPath, cfg, cfg.Panel.Port, cfg.Panel.Listen, "", cfg.Panel.TLSCert, cfg.Panel.TLSKey)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiGreen+ansiBold, "✓ systemd 服务已写入并启动"))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "访问地址:"), t.c(ansiCyan, res.urls[0]))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "服务状态:"), t.c(ansiGreen, "systemd "+sysd.StatusText()))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold, "开机自启:"), t.c(ansiGreen, "已启用"))
	t.printFirewallReportTUI(res.fw)
	t.pause()
	return nil
}

func (t *tui) webServeForeground(cfg config.Config) error {
	if !cfg.Panel.Enabled {
		t.printErr(errors.New("面板当前为关闭状态，请先初始化并开启"))
		t.pause()
		return nil
	}
	t.section("前台运行 Web 面板")
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "面板将占用当前终端运行；按 Ctrl+C 停止并回到菜单。"))
	fmt.Fprintln(t.out)
	if err := cmdServe(); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) confirm(question, def string) (bool, error) {
	ans, err := t.ask(question, def, "")
	if err != nil {
		return false, err
	}
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "y" || ans == "yes" || ans == "是", nil
}

func (t *tui) printFirewallReportTUI(fw firewall.Report) {
	state := "未放行"
	stateCode := ansiRed
	if fw.AllowsPort {
		state = "已放行 / 无拦截"
		stateCode = ansiGreen
	}
	activeCode := ansiYellow
	if fw.BackendActive {
		activeCode = ansiGreen
	}
	fmt.Fprintf(t.out, "  %s %s（%s），TCP %s %s\n", t.c(ansiBold+ansiBlue, "端口放行:"), t.c(ansiCyan, fw.Backend), t.c(activeCode, activeText(fw.BackendActive)), t.c(ansiBold+ansiYellow, fmt.Sprint(fw.Port)), t.c(ansiBold+stateCode, state))
	fmt.Fprintf(t.out, "  %s %s ｜ %s %s\n", t.c(ansiBold+ansiBlue, "服务器面板:"), t.c(ansiPurple, panelText(fw.Panel)), t.c(ansiBold+ansiBlue, "云厂商:"), t.c(ansiMagenta, fw.Provider))
	if fw.AutoMessage != "" {
		code := ansiYellow
		if strings.Contains(fw.AutoMessage, "成功") || strings.Contains(fw.AutoMessage, "已放行") || strings.Contains(fw.AutoMessage, "无需") || strings.Contains(fw.AutoMessage, "已允许") {
			code = ansiGreen
		} else if strings.Contains(fw.AutoMessage, "失败") || strings.Contains(fw.AutoMessage, "未") {
			code = ansiRed
		}
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "自动放行:"), t.c(code, fw.AutoMessage))
	}
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiCyan, "放行位置指引:"))
	for _, s := range fw.Steps {
		fmt.Fprintf(t.out, "    %s %s\n", t.c(ansiBlue, "•"), t.c(ansiWhite, s))
	}
}

func (t *tui) firewallMenu() error {
	t.drawHeader()
	t.section("防火墙与端口放行")
	cfg, _ := config.Load(t.cfgPath)
	defPort := cfg.Panel.Port
	if defPort == 0 {
		defPort = config.DefaultPort
	}
	portStr, err := t.ask("要检测的 TCP 端口", strconv.Itoa(defPort), "直接回车检测 Web 管理面板端口")
	if err != nil {
		return err
	}
	port, convErr := strconv.Atoi(strings.TrimSpace(portStr))
	if convErr != nil || port < 1 || port > 65535 {
		t.printErr(errors.New("端口必须是 1-65535 的数字"))
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	rep := firewall.Inspect(port)
	t.printFirewallReportTUI(rep)
	if !rep.AllowsPort {
		fmt.Fprintln(t.out)
		ok, err := t.confirm("是否自动尝试放行本机防火墙？[y/N]", "Y")
		if err != nil {
			return err
		}
		if ok {
			if err := requireRoot(); err != nil {
				t.printErr(err)
			} else {
				fmt.Fprintf(t.out, "\n  %s\n\n", t.c(ansiDim, "正在尝试放行本机防火墙..."))
				rep = firewall.Open(port)
				t.printFirewallReportTUI(rep)
			}
		}
	}
	t.pause()
	return nil
}

func (t *tui) checkupMenu() error {
	t.drawHeader()
	t.section("系统巡检与评分")
	if err := cmdCheckup(nil); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) initMenu() error {
	for {
		t.drawHeader()
		t.section("系统初始化与优化")
		st := ops.GetInitStatus()
		fmt.Fprintf(t.out, "  当前时区: %s ｜ NTP: %s ｜ BBR: %s\n", st.Timezone, st.NTP, map[bool]string{true: "已开启", false: "未开启"}[st.BBREnabled])
		fmt.Fprintf(t.out, "  拥塞控制: %s ｜ 队列: %s ｜ swappiness: %s\n\n", st.Congestion, st.Qdisc, st.Swappiness)
		t.item("1", "设置时区（默认 Asia/Shanghai）", "")
		t.item("2", "开启 NTP 时间同步", "")
		t.item("3", "开启 BBR（FQ + BBR 加速）", "")
		t.item("4", "设置 vm.swappiness（0-100）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-4]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			tz, err := t.ask("时区", "Asia/Shanghai", "例如 Asia/Shanghai、UTC、Asia/Hong_Kong")
			if err != nil {
				return err
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
			} else if msg, err := ops.SetTimezone(tz); err != nil {
				t.printErr(err)
			} else {
				t.printOK(msg)
			}
			t.pause()
		case "2":
			if err := requireRoot(); err != nil {
				t.printErr(err)
			} else if msg, err := ops.EnableNTP(); err != nil {
				t.printErr(err)
			} else {
				t.printOK(msg)
			}
			t.pause()
		case "3":
			ok, err := t.confirm("确认开启 BBR？[y/N]", "Y")
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
			} else if msg, err := ops.EnableBBR(); err != nil {
				t.printErr(err)
			} else {
				t.printOK(msg)
			}
			t.pause()
		case "4":
			cur := st.Swappiness
			if cur == "" {
				cur = "10"
			}
			v, err := t.ask("swappiness（0-100，越小越倾向使用物理内存）", cur, "")
			if err != nil {
				return err
			}
			n, convErr := strconv.Atoi(strings.TrimSpace(v))
			if convErr != nil || n < 0 || n > 100 {
				t.printErr(errors.New("swappiness 必须是 0-100 的数字"))
				t.pause()
				continue
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
			} else if msg, err := ops.SetSwappiness(n); err != nil {
				t.printErr(err)
			} else {
				t.printOK(msg)
			}
			t.pause()
		default:
			t.printErr(errors.New("无效选项，请输入 0-4 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) packagesMenu() error {
	for {
		t.drawHeader()
		t.section("软件安装与管理")
		mgr := ops.PackageManager()
		if mgr == "" {
			t.printErr(errors.New("未检测到 apt / dnf / yum 包管理器"))
			t.pause()
			return nil
		}
		fmt.Fprintf(t.out, "  包管理器: %s\n\n", mgr)
		t.item("1", "检查可更新的软件包", "")
		t.item("2", "更新软件源缓存", "")
		t.item("3", "升级全部软件包", "")
		t.item("4", "安装软件包", "")
		t.item("5", "卸载软件包", "")
		t.item("6", "清理软件包缓存", "")
		t.item("7", "清理无用依赖（autoremove）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-7]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		if choice == "0" {
			return nil
		}
		if choice == "1" {
			t.drawHeader()
			t.section("可更新的软件包")
			if err := cmdPackages([]string{"updates"}); err != nil {
				t.printErr(err)
			}
			t.pause()
			continue
		}
		if err := requireRoot(); err != nil {
			t.printErr(err)
			t.pause()
			continue
		}
		action, pkg := "", ""
		switch choice {
		case "2":
			action = "update"
		case "3":
			action = "upgrade"
		case "4":
			action = "install"
		case "5":
			action = "remove"
		case "6":
			action = "clean"
		case "7":
			action = "autoremove"
		default:
			t.printErr(errors.New("无效选项，请输入 0-7 之间的数字"))
			t.pause()
			continue
		}
		if action == "install" || action == "remove" {
			var err error
			pkg, err = t.ask("软件包名称", "", "只填写一个包名，例如 nginx")
			if err != nil {
				return err
			}
			if strings.TrimSpace(pkg) == "" {
				t.printErr(errors.New("软件包名称不能为空"))
				t.pause()
				continue
			}
		}
		if action == "upgrade" || action == "remove" || action == "autoremove" {
			ok, err := t.confirm(fmt.Sprintf("确认执行 %s %s？[y/N]", action, pkg), "N")
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		fmt.Fprintln(t.out)
		fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiDim, fmt.Sprintf("正在执行 %s %s，请稍候...", action, pkg)))
		out, err := ops.RunPackageAction(action, pkg)
		if out != "" {
			fmt.Fprintln(t.out, out)
		}
		if err != nil {
			t.printErr(err)
		} else {
			t.printOK(fmt.Sprintf("已完成: %s %s", action, pkg))
		}
		t.pause()
	}
}

func (t *tui) diskMenu() error {
	for {
		t.drawHeader()
		t.section("磁盘占用与大文件")
		t.item("1", "分析目录占用（du，一级子目录排序）", "")
		t.item("2", "查找大文件", "")
		t.item("3", "查看磁盘空间总览", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-3]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			path, err := t.ask("要分析的目录", "/", "例如 / 或 /www 或 /var/log")
			if err != nil {
				return err
			}
			top, err := t.ask("显示前几条", "20", "")
			if err != nil {
				return err
			}
			if _, convErr := strconv.Atoi(top); convErr != nil {
				top = "20"
			}
			fmt.Fprintln(t.out)
			if err := cmdDisk([]string{path, "--top", top}); err != nil {
				t.printErr(err)
			}
			t.pause()
		case "2":
			path, err := t.ask("要扫描的目录", "/", "例如 /var 或 /www")
			if err != nil {
				return err
			}
			minMB, err := t.ask("最小文件大小（MB）", "50", "")
			if err != nil {
				return err
			}
			if _, convErr := strconv.Atoi(minMB); convErr != nil {
				minMB = "50"
			}
			fmt.Fprintln(t.out)
			if err := cmdLargeFiles([]string{path, "--min-mb", minMB}); err != nil {
				t.printErr(err)
			}
			t.pause()
		case "3":
			fmt.Fprintln(t.out)
			ov := system.Collect()
			for _, d := range ov.Disks {
				fmt.Fprintf(t.out, "  %-12s 挂载 %-12s 已用 %s / %s（%.1f%%）\n", d.Device, d.Mount, humanBytes(d.Used), humanBytes(d.Total), d.Percent)
			}
			t.pause()
		default:
			t.printErr(errors.New("无效选项，请输入 0-3 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) servicesMenu() error {
	for {
		t.drawHeader()
		t.section("服务管理（systemd）")
		if !ops.SystemdAvailable() {
			reason := systemdUnavailableReason()
			if reason == "" {
				reason = "当前环境可能使用了其它 init 或处于容器内"
			}
			t.printErr(errors.New("未检测到 systemd：" + reason))
			t.pause()
			return nil
		}
		t.item("1", "查看服务列表（失败 / 运行中优先）", "")
		t.item("2", "管理指定服务（启动 / 停止 / 重启 / 开机自启）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-2]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			list, err := ops.Services()
			if err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			max := len(list)
			if max > 80 {
				max = 80
			}
			fmt.Fprintf(t.out, "\n  %-34s %-9s %-9s %s\n", "服务", "ACTIVE", "SUB", "描述")
			for _, s := range list[:max] {
				fmt.Fprintf(t.out, "  %-34s %-9s %-9s %s\n", s.Name, s.Active, s.Sub, s.Description)
			}
			if len(list) > max {
				fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiDim, fmt.Sprintf("共 %d 个服务，仅显示前 %d 个；完整列表可用 toolbox services", len(list), max)))
			}
			t.pause()
		case "2":
			name, err := t.ask("服务名", "", "例如 nginx 或 nginx.service")
			if err != nil {
				return err
			}
			if strings.TrimSpace(name) == "" {
				t.printErr(errors.New("服务名不能为空"))
				t.pause()
				continue
			}
			code, err := t.ask("操作", "3", "1 启动  2 停止  3 重启  4 重载  5 开机自启  6 取消开机自启")
			if err != nil {
				return err
			}
			actions := map[string]string{"1": "start", "2": "stop", "3": "restart", "4": "reload", "5": "enable", "6": "disable"}
			action, ok := actions[strings.TrimSpace(code)]
			if !ok {
				t.printErr(errors.New("无效操作"))
				t.pause()
				continue
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			confirm, err := t.confirm(fmt.Sprintf("确认对 %s 执行 %s？[y/N]", name, action), "N")
			if err != nil {
				return err
			}
			if !confirm {
				continue
			}
			out, err := ops.ServiceAction(name, action)
			if err != nil {
				t.printErr(err)
			} else if strings.TrimSpace(out) != "" {
				fmt.Fprintln(t.out, out)
				t.pause()
			} else {
				t.printOK(fmt.Sprintf("已执行 systemctl %s %s", action, name))
				t.pause()
			}
		default:
			t.printErr(errors.New("无效选项，请输入 0-2 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) logsMenu() error {
	t.drawHeader()
	t.section("系统错误日志")
	lines, err := t.ask("显示最近多少行", "80", "范围 1-400；优先读取 journalctl -p err")
	if err != nil {
		return err
	}
	if n, convErr := strconv.Atoi(strings.TrimSpace(lines)); convErr != nil || n < 1 || n > 400 {
		lines = "80"
	}
	fmt.Fprintln(t.out)
	if err := cmdLogs([]string{"--lines", lines}); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) siteEnvMenu() error {
	t.drawHeader()
	t.section("建站环境与面板检测")
	if err := cmdSiteEnv(nil); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) sshAuditMenu() error {
	t.drawHeader()
	t.section("SSH 安全审计")
	if err := cmdSSHAudit(nil); err != nil {
		t.printErr(err)
	}
	t.pause()
	return nil
}

func (t *tui) backupMenu() error {
	for {
		t.drawHeader()
		t.section("备份与恢复")
		list := ops.ListBackups()
		fmt.Fprintf(t.out, "  备份目录: %s（共 %d 个备份）\n\n", ops.BackupDir(), len(list))
		t.item("1", "创建配置备份（配置 + systemd 服务文件）", "")
		t.item("2", "查看全部备份", "")
		t.item("3", "恢复备份", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-3]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			if err := requireRoot(); err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			f, err := ops.CreateBackup(t.cfgPath, version)
			if err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			t.printOK("备份已创建: " + f.Path)
			fmt.Fprintf(t.out, "  大小: %s\n", ops.HumanBytes(f.Size))
			t.pause()
		case "2":
			fmt.Fprintln(t.out)
			if len(list) == 0 {
				fmt.Fprintln(t.out, "  还没有备份")
			} else {
				fmt.Fprintf(t.out, "  %-40s %-10s %s\n", "备份文件", "大小", "时间")
				for _, b := range list {
					fmt.Fprintf(t.out, "  %-40s %-10s %s\n", b.Name, ops.HumanBytes(b.Size), b.ModTime)
				}
			}
			t.pause()
		case "3":
			if len(list) == 0 {
				fmt.Fprintln(t.out, "\n  还没有备份，无法恢复。")
				t.pause()
				continue
			}
			for i, b := range list {
				fmt.Fprintf(t.out, "  %d) %s  %s  %s\n", i+1, b.Name, ops.HumanBytes(b.Size), b.ModTime)
			}
			sel, err := t.ask("要恢复的备份序号或文件名", list[0].Name, "直接回车恢复最新备份")
			if err != nil {
				return err
			}
			target := ""
			sel = strings.TrimSpace(sel)
			if idx, convErr := strconv.Atoi(sel); convErr == nil && idx >= 1 && idx <= len(list) {
				target = list[idx-1].Path
			} else if strings.ContainsAny(sel, "/\\") {
				target = sel
			} else {
				target = ""
				for _, b := range list {
					if b.Name == sel {
						target = b.Path
						break
					}
				}
			}
			if target == "" {
				t.printErr(errors.New("找不到该备份"))
				t.pause()
				continue
			}
			ok, err := t.confirm("恢复会覆盖当前配置，确认继续？[y/N]", "N")
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			restored, err := ops.RestoreBackup(target, t.cfgPath)
			if err != nil {
				t.printErr(err)
			} else {
				t.printOK("已恢复: " + restored)
				fmt.Fprintln(t.out, "  如面板服务正在运行，请执行: sudo systemctl restart toolbox")
			}
			t.pause()
		default:
			t.printErr(errors.New("无效选项，请输入 0-3 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) updateMenu() error {
	for {
		t.drawHeader()
		t.section("检查更新与自动更新")
		st := update.AutoUpdateStatus()
		autoTag := t.c(ansiYellow, "未开启")
		if st.Enabled {
			if st.TimerActive {
				autoTag = t.c(ansiBold+ansiGreen, "已开启 · 运行中")
			} else {
				autoTag = t.c(ansiOrange, "已开启 · 未激活")
			}
		}
		fmt.Fprintf(t.out, "  %s %s\n\n", t.c(ansiBold+ansiBlue, "当前版本:"), t.c(ansiBold+ansiCyan, version))
		t.item("1", "检查更新（有新版本时可立即更新）", "")
		t.item("2", "自动更新（每天检查）", autoTag)
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-2]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			fmt.Fprintln(t.out)
			fmt.Fprintf(t.out, "  %s\n", t.c(ansiBlue, "ℹ 正在检查 GitHub Release，请稍候..."))
			chk, err := update.Check(version)
			if err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			latestCode := ansiBold + ansiGreen
			if chk.HasUpdate {
				latestCode = ansiBold + ansiOrange
			}
			fmt.Fprintf(t.out, "\n  %s %s\n  %s %s\n", t.c(ansiBold+ansiBlue, "当前版本:"), t.c(ansiBold+ansiCyan, chk.Current), t.c(ansiBold+ansiBlue, "最新版本:"), t.c(latestCode, chk.Latest))
			if version == "dev" {
				fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiBold+ansiPurple, "当前是开发版本（dev），不执行自动更新；正式安装版可用本功能升级。"))
				t.pause()
				continue
			}
			if !chk.HasUpdate {
				t.printOK("当前已是最新版本")
				t.pause()
				continue
			}
			fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiBold+ansiOrange, "❯ 发现新版本 "+chk.Latest))
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "发布日期:"), t.c(ansiGray, chk.PublishedAt))
			fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiBold+ansiCyan, "更新说明:"))
			notes := strings.TrimSpace(chk.Notes)
			if notes == "" {
				notes = "（无更新说明）"
			}
			for _, line := range strings.Split(notes, "\n") {
				fmt.Fprintf(t.out, "    %s\n", t.c(ansiWhite, line))
			}
			fmt.Fprintf(t.out, "\n  %s %s\n\n", t.c(ansiBold+ansiBlue, "Release 页面:"), t.c(ansiBlue+ansiUnder, chk.ReleaseURL))
			ok, err := t.confirm(fmt.Sprintf("是否立即更新到 %s？[y/N]", chk.Latest), "Y")
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiBlue, "ℹ 正在下载并更新，请稍候..."))
			res, err := update.Apply(version, false)
			if err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			t.printOK(fmt.Sprintf("更新完成: %s -> %s", res.From, res.To))
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "可执行文件:"), t.c(ansiCyan, res.Binary))
			fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "旧版本备份:"), t.c(ansiGray, res.Backup))
			if res.RestartNote != "" {
				noteCode := ansiDim
				if strings.Contains(res.RestartNote, "失败") || strings.Contains(res.RestartNote, "未") || strings.Contains(res.RestartNote, "请") {
					noteCode = ansiYellow
				}
				fmt.Fprintf(t.out, "  %s\n", t.c(noteCode, res.RestartNote))
			}
			t.pause()
		case "2":
			if st.Enabled {
				msgCode := ansiGreen
				if !st.TimerActive {
					msgCode = ansiOrange
				}
				fmt.Fprintf(t.out, "\n  %s %s\n\n", t.c(ansiBold+msgCode, "状态:"), t.c(msgCode, st.Message))
				ok, err := t.confirm("确认关闭自动更新？[y/N]", "N")
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				if err := requireRoot(); err != nil {
					t.printErr(err)
					t.pause()
					continue
				}
				if err := update.DisableAutoUpdate(); err != nil {
					t.printErr(err)
				} else {
					t.printOK("自动更新已关闭")
				}
				t.pause()
				continue
			}
			if !st.Supported {
				fmt.Fprintf(t.out, "\n  %s %s\n", t.c(ansiBold+ansiRed, "✗ 无法开启自动更新:"), t.c(ansiRed, st.Message))
				fmt.Fprintf(t.out, "  %s\n", t.c(ansiYellow, "自动更新依赖 systemd timer；容器 / OpenVZ 等无 systemd 环境无法使用。"))
				t.pause()
				continue
			}
			fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiWhite, "开启后由 ")+t.c(ansiBold+ansiPurple, "systemd timer")+t.c(ansiWhite, " 每天执行一次 ")+t.c(ansiBold+ansiCyan, "toolbox update --auto")+t.c(ansiWhite, "，发现新版本会自动下载、校验并替换，然后重启 toolbox 服务。"))
			fmt.Fprintf(t.out, "  %s\n", t.c(ansiGray, "定时器文件: "+st.TimerPath))
			ok, err := t.confirm("确认开启自动更新？[y/N]", "Y")
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if err := requireRoot(); err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			exe, err := os.Executable()
			if err != nil {
				t.printErr(err)
				t.pause()
				continue
			}
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = resolved
			}
			if err := update.EnableAutoUpdate(exe); err != nil {
				t.printErr(err)
			} else {
				t.printOK("自动更新已开启")
				msg := update.AutoUpdateStatus().Message
				msgCode := ansiGreen
				if !update.AutoUpdateStatus().TimerActive {
					msgCode = ansiYellow
				}
				fmt.Fprintf(t.out, "  %s\n", t.c(msgCode, msg))
			}
			t.pause()
		default:
			t.printErr(errors.New("无效选项，请输入 0-2 之间的数字"))
			t.pause()
		}
	}
}
