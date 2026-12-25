package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/dawgnation1986/toolbox/internal/auth"
	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/sysd"
	"github.com/dawgnation1986/toolbox/internal/system"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiRed    = "\033[91m"
	ansiGreen  = "\033[92m"
	ansiYellow = "\033[93m"
	ansiBlue   = "\033[94m"
	ansiCyan   = "\033[96m"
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
	addr := fmt.Sprintf("%s:%d", cfg.Panel.Listen, cfg.Panel.Port)
	if useSystemd() && sysd.WriterExists() {
		st := sysd.StatusText()
		if st == "运行中" {
			return t.c(ansiGreen, "已开启 · systemd 运行中 · "+addr)
		}
		return t.c(ansiYellow, "已开启 · systemd "+st+" · "+addr)
	}
	return t.c(ansiGreen, "已开启 · "+addr+"（未使用 systemd）")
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
	fmt.Fprintf(t.out, "\n  %s %s\n", t.c(ansiRed, "✗"), err.Error())
}

func (t *tui) printOK(msg string) {
	fmt.Fprintf(t.out, "\n  %s %s\n", t.c(ansiGreen, "✓"), msg)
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
		t.item("2", "网络与诊断（DNS / TCP / HTTP）", "")
		t.item("3", "监听端口", "")
		t.item("4", "进程列表（CPU 占用 Top 30）", "")
		t.item("5", "Web 管理面板（初始化 / 开启 / 关闭）", panelTag)
		t.item("6", "帮助与关于", "")
		t.item("0", "退出", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-6]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "1":
			if err := t.showSysinfo(); err != nil {
				return eofOK(err)
			}
		case "2":
			if err := t.networkMenu(); err != nil {
				return eofOK(err)
			}
		case "3":
			if err := t.showPorts(); err != nil {
				return eofOK(err)
			}
		case "4":
			if err := t.showProcesses(); err != nil {
				return eofOK(err)
			}
		case "5":
			if err := t.webPanelMenu(); err != nil {
				return eofOK(err)
			}
		case "6":
			if err := t.showHelp(); err != nil {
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

func (t *tui) networkMenu() error {
	for {
		t.drawHeader()
		t.section("网络与诊断")
		t.item("1", "DNS 记录查询（A / AAAA / CNAME / MX / TXT / NS）", "")
		t.item("2", "TCP 端口连通性检测", "")
		t.item("3", "HTTP 状态与 SSL 证书检测", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-3]"), "", "")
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
		case "0":
			return nil
		default:
			t.printErr(errors.New("无效选项，请输入 0-3 之间的数字"))
			t.pause()
		}
	}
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
	fmt.Fprintf(t.out, "  %s\n", "Miyuku Toolbox 是一个单文件 Linux 云服务器工具箱，内置终端菜单和 Web 管理面板。")
	fmt.Fprintf(t.out, "  %s\n", "Web 面板默认关闭且不会监听任何端口，只能在这台服务器的 SSH 终端里通过菜单开启。")
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold, "常用操作："))
	fmt.Fprintf(t.out, "  • 直接运行 %s 打开本菜单（也可以使用 %s）\n", t.c(ansiCyan, "sudo toolbox"), t.c(ansiCyan, "sudo tb"))
	fmt.Fprintf(t.out, "  • 在「5) Web 管理面板」里选择「初始化并开启 Web 面板」，按提示填监听地址、端口和密码")
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  • 初始化时会自动生成 16 位随机密码（只显示一次），也可以自己输入至少 8 位密码")
	fmt.Fprintf(t.out, "  • 公网使用建议在云厂商安全组和服务器防火墙放行对应 TCP 端口")
	fmt.Fprintf(t.out, "  • 需要 HTTPS 时，可在宝塔/Nginx 把域名反代到 127.0.0.1:端口，或在脚本模式下传 --tls-cert / --tls-key")
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold, "脚本模式（可选）："))
	fmt.Fprintf(t.out, "  %s\n", "toolbox sysinfo | ports | dns | tcp | http | panel status | panel enable | panel disable | panel password")
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiDim, "项目地址:"), "https://github.com/dawgnation1986/toolbox")
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiDim, "配置文件:"), t.cfgPath)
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
		t.item("5", "前台运行面板（调试 / 无 systemd 时）", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-5]"), "", "")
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
			if err := t.webServeForeground(cfg); err != nil {
				return eofOK(err)
			}
		case "0":
			return nil
		default:
			t.printErr(errors.New("无效选项，请输入 0-5 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) panelInfo(cfg config.Config) {
	if cfg.Panel.Enabled {
		fmt.Fprintf(t.out, "  面板状态: %s\n", t.c(ansiGreen, "已开启"))
		if useSystemd() && sysd.WriterExists() {
			fmt.Fprintf(t.out, "  服务状态: systemd %s\n", sysd.StatusText())
		} else {
			fmt.Fprintf(t.out, "  服务状态: %s\n", t.c(ansiYellow, "未使用 systemd（可用菜单 5 前台运行）"))
		}
	} else {
		fmt.Fprintf(t.out, "  面板状态: %s\n", t.c(ansiYellow, "未开启（默认关闭）"))
	}
	fmt.Fprintf(t.out, "  监听地址: %s:%d\n", cfg.Panel.Listen, cfg.Panel.Port)
	if cfg.Panel.TLSCert != "" {
		fmt.Fprintf(t.out, "  HTTPS:    已配置 (%s)\n", cfg.Panel.TLSCert)
	} else {
		fmt.Fprintf(t.out, "  HTTPS:    %s\n", t.c(ansiDim, "未配置（仅 HTTP，可由 Nginx 反代提供 HTTPS）"))
	}
	if cfg.Panel.PasswordHash != "" {
		fmt.Fprintf(t.out, "  登录账号: %s   登录密码: 已设置\n", cfg.Panel.Username)
	} else {
		fmt.Fprintf(t.out, "  登录账号: %s   登录密码: 未设置\n", cfg.Panel.Username)
	}
	if cfg.Panel.Enabled {
		scheme := "http"
		if cfg.Panel.TLSCert != "" {
			scheme = "https"
		}
		urls := accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port)
		fmt.Fprintf(t.out, "  访问地址: %s\n", t.c(ansiCyan, urls[0]))
		for _, u := range urls[1:] {
			fmt.Fprintf(t.out, "  备用地址: %s\n", u)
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
	fmt.Fprintln(t.out)

	listen, err := t.ask("监听地址", cfg.Panel.Listen, "直接回车监听所有网卡；只通过 Nginx 反代访问可填 127.0.0.1")
	if err != nil {
		return err
	}
	if listen == "" {
		listen = cfg.Panel.Listen
	}

	var port int
	for {
		portStr, err := t.ask("面板端口", strconv.Itoa(cfg.Panel.Port), "范围 1-65535；请记住在云厂商安全组和服务器防火墙放行该端口")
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
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "正在写入配置并启动 Web 面板..."))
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
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiYellow, "未检测到可用的 systemd，配置已保存但面板进程尚未启动。"))
		fmt.Fprintf(t.out, "  请返回「Web 管理面板」选择「前台运行面板」临时启动，或运行 %s。\n", t.c(ansiCyan, "sudo toolbox serve"))
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, fmt.Sprintf("请在云厂商安全组和服务器防火墙放行 TCP %d 端口。", cfg.Panel.Port)))
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "忘记密码或修改端口：再次运行 sudo toolbox →「Web 管理面板」。"))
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
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiGreen, "面板服务已重启。"))
	} else {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiYellow, "未检测到 systemd，请重新前台启动面板使配置生效。"))
	}
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, fmt.Sprintf("请记得在安全组和防火墙放行新的 TCP %d 端口。", res.cfg.Panel.Port)))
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
