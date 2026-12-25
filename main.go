package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dawgnation1986/toolbox/internal/auth"
	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/firewall"
	"github.com/dawgnation1986/toolbox/internal/nettools"
	"github.com/dawgnation1986/toolbox/internal/server"
	"github.com/dawgnation1986/toolbox/internal/sysd"
	"github.com/dawgnation1986/toolbox/internal/system"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		if isTerminal(os.Stdin) {
			err := runMenu(false)
			if err != nil {
				fmt.Fprintln(os.Stderr, ce(ansiBold+ansiRed, "错误:"), ce(ansiRed, err.Error()))
				os.Exit(1)
			}
			return
		}
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Printf("%s %s\n", co(ansiBold+ansiCyan, "toolbox"), co(ansiBold+ansiGreen, version))
	case "help", "--help", "-h":
		usage()
	case "menu", "tui":
		err = runMenu(false)
	case "sysinfo":
		err = cmdSysinfo(os.Args[2:])
	case "ports":
		err = cmdPorts(os.Args[2:])
	case "dns":
		err = cmdDNS(os.Args[2:])
	case "tcp":
		err = cmdTCP(os.Args[2:])
	case "http":
		err = cmdHTTP(os.Args[2:])
	case "firewall":
		err = cmdFirewall(os.Args[2:])
	case "checkup":
		err = cmdCheckup(os.Args[2:])
	case "disk":
		err = cmdDisk(os.Args[2:])
	case "largefiles":
		err = cmdLargeFiles(os.Args[2:])
	case "services":
		err = cmdServices(os.Args[2:])
	case "logs":
		err = cmdLogs(os.Args[2:])
	case "speed":
		err = cmdSpeed(os.Args[2:])
	case "sshaudit":
		err = cmdSSHAudit(os.Args[2:])
	case "siteenv":
		err = cmdSiteEnv(os.Args[2:])
	case "packages":
		err = cmdPackages(os.Args[2:])
	case "backup":
		err = cmdBackup(os.Args[2:])
	case "update":
		err = cmdUpdate(os.Args[2:])
	case "autoupdate":
		err = cmdAutoUpdate(os.Args[2:])
	case "monitor":
		err = cmdMonitor(os.Args[2:])
	case "docker":
		err = cmdDocker(os.Args[2:])
	case "task":
		err = cmdTask(os.Args[2:])
	case "panel":
		if len(os.Args) == 2 {
			err = runMenu(true)
		} else {
			err = cmdPanel(os.Args[2:])
		}
	case "serve":
		err = cmdServe()
	default:
		fmt.Fprintf(os.Stderr, "%s %s\n\n", ce(ansiBold+ansiRed, "未知命令:"), ce(ansiRed, os.Args[1]))
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, ce(ansiBold+ansiRed, "错误:"), ce(ansiRed, err.Error()))
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(colorizeUsage(`Miyuku Toolbox - 云服务器工具箱

用法:
  sudo toolbox                    打开交互式终端菜单（推荐）
  toolbox <命令> [参数]            直接执行单个命令

命令:
  menu                             打开交互式终端菜单
  sysinfo [--json]                 查看系统信息
  ports [--json]                   查看监听端口
  dns <域名> [--type A] [--json]     DNS 记录查询
  tcp <主机> <端口> [--timeout 3]    TCP 端口连通性检测
  http <URL> [--json]               HTTP / SSL 证书检测
  firewall [--port 8848] [--allow]  防火墙 / 面板 / 云安全组检测与自动放行
  checkup [--json]                  系统巡检评分
  disk [目录] [--top 20]            目录磁盘占用分析
  largefiles [目录] [--min-mb 50]    查找大文件
  services [list|start|stop|restart|enable|disable] [服务]  systemd 服务管理
  logs [--lines 80]                 查看系统错误日志
  monitor [--watch] [--json]        实时监控（CPU / 内存 / 网络 / 磁盘；--watch 每秒刷新）
  docker [ps|images|start|stop|restart|pause|unpause|kill|rm|logs|pull|prune]  Docker 容器与镜像管理
  task <list|add|enable|disable|delete|run|log|status>  Cron 计划任务管理（add 支持 --name/--schedule/--command/--workdir）
  speed [--size 10]                 网络测速
  sshaudit                          SSH 安全审计
  siteenv                            建站环境 / 宝塔 / 1Panel 检测
  packages [updates|update|upgrade|install|remove|clean] [包名]
  backup [create|list|restore <文件>] 备份 / 恢复面板配置
  update [--check] [--force]        检查更新 / 更新到最新版本
  autoupdate [status|on|off]        自动更新定时器（systemd timer）
  panel                            打开 Web 管理面板菜单
  panel status                     查看面板状态（含 systemd 与监听状态）
  panel enable [选项]               脚本模式：直接开启 Web 管理面板并写入 systemd 服务（需 root）
  panel disable                    脚本模式：关闭 Web 管理面板（需 root）
  panel password [--password 密码]  脚本模式：重置面板密码（需 root）
  serve                            前台运行面板（由 systemd 调用）
  version                          查看版本

面板脚本选项:
  --port 8848                      监听端口
  --listen 0.0.0.0                 监听地址（可设为 127.0.0.1 配合反向代理）
  --password <密码>                设置登录密码（至少 8 位；留空则自动生成）
  --tls-cert <文件> --tls-key <文件> 启用 HTTPS（可复用宝塔 SSL 证书）

systemd 说明:
  面板默认写入 toolbox.service 并设置开机自启。若显示「未使用 systemd / 面板未运行」：
  1. 普通 VPS：执行 sudo toolbox panel enable --listen 0.0.0.0 --port 8848
  2. 容器 / OpenVZ（PID 1 不是 systemd）：容器内无法开启 systemd，改用 sudo toolbox serve 前台/守护运行
  3. 终端菜单：15) Web 管理面板 → 5) 启用 / 修复 systemd 托管

示例:
  curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/install.sh | sudo bash
  sudo toolbox
  # 在菜单里选择「Web 管理面板」→「初始化并开启 Web 面板」
`))
}

func colorizeUsage(text string) string {
	if !stdoutColor {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		switch {
		case trim == "":
			continue
		case strings.HasPrefix(line, "Miyuku Toolbox"):
			lines[i] = co(ansiBold+ansiCyan, line)
		case !strings.HasPrefix(line, " ") && strings.HasSuffix(trim, ":"):
			lines[i] = co(ansiBold+ansiYellow, line)
		case strings.HasPrefix(trim, "#"):
			lines[i] = co(ansiGray, line)
		case strings.HasPrefix(line, "  "):
			body := strings.TrimLeft(line, " ")
			indent := line[:len(line)-len(body)]
			if strings.HasPrefix(body, "sudo ") || strings.HasPrefix(body, "curl ") {
				lines[i] = indent + co(ansiBold+ansiGreen, body)
				continue
			}
			if strings.Contains(body, "→") && (strings.Contains(body, "普通 VPS") || strings.Contains(body, "容器") || strings.Contains(body, "终端菜单")) {
				lines[i] = indent + co(ansiWhite, body)
				continue
			}
			parts := strings.SplitN(body, "  ", 2)
			if len(parts) == 2 {
				lines[i] = indent + co(ansiBold+ansiGreen, parts[0]) + "  " + co(ansiWhite, parts[1])
			} else {
				lines[i] = indent + co(ansiGreen, body)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func cmdSysinfo(args []string) error {
	fs := newFlagSet("sysinfo")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	ov := system.Collect()
	if *asJSON {
		return printJSON(ov)
	}
	fmt.Printf("%s %s\n", cLabel("主机名:  "), cBold(ov.Hostname))
	fmt.Printf("%s %s\n", cLabel("系统:    "), co(ansiCyan, ov.OS))
	fmt.Printf("%s %s %s\n", cLabel("内核:    "), co(ansiCyan, ov.Kernel), cGray("("+ov.Arch+")"))
	fmt.Printf("%s %s\n", cLabel("运行时间:"), co(ansiGreen, humanDuration(ov.Uptime)))
	cpuDetails := cGray(fmt.Sprintf("(%d 核, 负载 %.2f / %.2f / %.2f, 使用率 ", ov.CPU.Cores, ov.CPU.Load1, ov.CPU.Load5, ov.CPU.Load15)) + co(percentColor(ov.CPU.UsagePercent), fmt.Sprintf("%.1f%%", ov.CPU.UsagePercent)) + cGray(")")
	fmt.Printf("%s %s %s\n", cLabel("CPU:     "), co(ansiWhite, ov.CPU.Model), cpuDetails)
	memLine := fmt.Sprintf("%s / %s（%s）, Swap %s / %s", co(ansiCyan, humanBytes(ov.Memory.Used)), cGray(humanBytes(ov.Memory.Total)), co(percentColor(ov.Memory.Percent), fmt.Sprintf("%.1f%%", ov.Memory.Percent)), co(ansiCyan, humanBytes(ov.Memory.SwapUsed)), cGray(humanBytes(ov.Memory.SwapTotal)))
	fmt.Printf("%s %s\n", cLabel("内存:    "), memLine)
	for _, d := range ov.Disks {
		diskLine := fmt.Sprintf("%s -> %s %s %s / %s %s", co(ansiCyan, d.Device), co(ansiBold+ansiWhite, d.Mount), co(ansiPurple, "("+d.FSType+")"), co(ansiYellow, humanBytes(d.Used)), cGray(humanBytes(d.Total)), co(percentColor(d.Percent), fmt.Sprintf("(%.1f%%)", d.Percent)))
		fmt.Printf("%s %s\n", cLabel("磁盘:    "), diskLine)
	}
	fmt.Printf("%s %s\n", cLabel("IP:      "), co(ansiBold+ansiCyan, strings.Join(ov.IPs, ", ")))
	return nil
}

func cmdPorts(args []string) error {
	fs := newFlagSet("ports")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	ports := system.ListeningPorts()
	if *asJSON {
		return printJSON(ports)
	}
	if len(ports) == 0 {
		fmt.Println(cYellow("没有发现监听中的 TCP 端口"))
		return nil
	}
	fmt.Printf("%s %s %s %s %s\n", cLabel(fmt.Sprintf("%-5s", "协议")), cLabel(fmt.Sprintf("%-24s", "地址")), cLabel(fmt.Sprintf("%-6s", "端口")), cLabel(fmt.Sprintf("%-7s", "PID")), cLabel("进程"))
	for _, p := range ports {
		proto := co(ansiPurple, fmt.Sprintf("%-5s", p.Proto))
		addr := co(ansiCyan, fmt.Sprintf("%-24s", p.Address))
		port := co(ansiBold+ansiYellow, fmt.Sprintf("%-6d", p.Port))
		pid := co(ansiGray, fmt.Sprintf("%-7d", p.PID))
		proc := co(ansiWhite, p.Process)
		fmt.Printf("%s %s %s %s %s\n", proto, addr, port, pid, proc)
	}
	return nil
}

func cmdDNS(args []string) error {
	fs := newFlagSet("dns")
	typ := fs.String("type", "A", "记录类型 A/AAAA/CNAME/MX/TXT/NS")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args, "type"); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("用法: toolbox dns <域名> [--type A]")
	}
	res, err := nettools.Lookup(fs.Arg(0), *typ)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("%s %s %s %s\n", co(ansiBold+ansiCyan, res.Host), co(ansiBold+ansiYellow, "("+res.Type+")"), co(ansiGreen, fmt.Sprintf("%.1fms", res.DurationMS)), cGray("解析结果:"))
	for _, r := range res.Records {
		fmt.Printf("  %s %s\n", co(ansiBlue, "•"), co(ansiWhite, r))
	}
	return nil
}

func cmdTCP(args []string) error {
	fs := newFlagSet("tcp")
	timeout := fs.Int("timeout", 3, "超时秒数")
	if err := parseFlexible(fs, args, "timeout"); err != nil {
		return err
	}
	if fs.NArg() < 2 {
		return errors.New("用法: toolbox tcp <主机> <端口>")
	}
	port, err := strconv.Atoi(fs.Arg(1))
	if err != nil {
		return errors.New("端口必须是数字")
	}
	res := nettools.TCPCheck(fs.Arg(0), port, time.Duration(*timeout)*time.Second)
	if !res.OK {
		return fmt.Errorf("%s 不通: %s (%.1fms)", res.Address, res.Error, res.DurationMS)
	}
	fmt.Println(cOK(fmt.Sprintf("%s 连通（%.1fms）", res.Address, res.DurationMS)))
	return nil
}

func cmdHTTP(args []string) error {
	fs := newFlagSet("http")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("用法: toolbox http <URL>")
	}
	res := nettools.CheckHTTP(fs.Arg(0))
	if *asJSON {
		_ = printJSON(res)
		if !res.OK {
			return errors.New(res.Error)
		}
		return nil
	}
	if !res.OK {
		return errors.New(res.Error)
	}
	statusCode := ansiGreen
	httpCode := 0
	if fields := strings.Fields(res.Status); len(fields) > 0 {
		httpCode, _ = strconv.Atoi(fields[0])
	}
	if httpCode >= 400 && httpCode < 500 {
		statusCode = ansiYellow
	} else if httpCode >= 500 {
		statusCode = ansiRed
	}
	fmt.Printf("%s %s\n", co(ansiBold+statusCode, res.Status), co(ansiCyan, fmt.Sprintf("%.1fms", res.DurationMS)))
	fmt.Printf("%s %s\n", cLabel("最终地址:"), co(ansiBlue+ansiUnder, res.FinalURL))
	fmt.Printf("%s %s\n", cLabel("远程 IP: "), co(ansiCyan, res.RemoteIP))
	fmt.Printf("%s %s\n", cLabel("协议:    "), co(ansiPurple, res.HTTPVersion))
	if res.TLS != nil {
		daysCode := ansiGreen
		if res.TLS.DaysLeft <= 15 {
			daysCode = ansiRed
		} else if res.TLS.DaysLeft <= 30 {
			daysCode = ansiYellow
		}
		fmt.Printf("%s %s %s %s\n", cLabel("TLS:     "), co(ansiCyan, res.TLS.Version), cGray("/"), co(ansiCyan, res.TLS.Cipher))
		fmt.Printf("%s %s\n", cLabel("证书:    "), co(ansiWhite, res.TLS.Subject))
		fmt.Printf("%s %s\n", cLabel("颁发者:  "), co(ansiPurple, res.TLS.Issuer))
		fmt.Printf("%s %s %s\n", cLabel("到期:    "), co(ansiWhite, res.TLS.NotAfter), co(ansiBold+daysCode, fmt.Sprintf("(剩余 %d 天)", res.TLS.DaysLeft)))
	}
	return nil
}

func cmdPanel(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: toolbox panel <enable|disable|status|password>")
	}
	switch args[0] {
	case "enable":
		return panelEnable(args[1:])
	case "disable":
		return panelDisable()
	case "status":
		return panelStatus()
	case "password":
		return panelPassword(args[1:])
	default:
		return fmt.Errorf("未知子命令: panel %s", args[0])
	}
}

func requireRoot() error {
	if os.Geteuid() == 0 || os.Getenv("TOOLBOX_CONFIG") != "" {
		return nil
	}
	cmd := "toolbox"
	if len(os.Args) > 1 {
		cmd = strings.Join(os.Args[1:], " ")
	}
	return errors.New("需要 root 权限，请使用: sudo " + cmd)
}

func useSystemd() bool {
	return os.Geteuid() == 0 && os.Getenv("TOOLBOX_CONFIG") == "" && sysd.Available()
}

type enableResult struct {
	cfg         config.Config
	newPassword string
	urls        []string
	started     bool
	systemd     bool
	fw          firewall.Report
}

func panelEnable(args []string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	fs := newFlagSet("panel enable")
	port := fs.Int("port", cfg.Panel.Port, "面板端口")
	listen := fs.String("listen", cfg.Panel.Listen, "监听地址")
	password := fs.String("password", "", "登录密码（至少 8 位，留空则沿用或自动生成）")
	tlsCert := fs.String("tls-cert", cfg.Panel.TLSCert, "TLS 证书文件")
	tlsKey := fs.String("tls-key", cfg.Panel.TLSKey, "TLS 私钥文件")
	if err := parseFlexible(fs, args, "port", "listen", "password", "tls-cert", "tls-key"); err != nil {
		return err
	}
	res, err := enablePanel(cfgPath, cfg, *port, *listen, *password, *tlsCert, *tlsKey)
	if err != nil {
		return err
	}
	printEnableResult(res, true)
	return nil
}

func enablePanel(cfgPath string, cfg config.Config, port int, listen, password, tlsCert, tlsKey string) (enableResult, error) {
	var res enableResult
	listen = strings.TrimSpace(listen)
	if port < 1 || port > 65535 {
		return res, errors.New("端口必须在 1-65535 之间")
	}
	if listen == "" {
		return res, errors.New("监听地址不能为空")
	}
	if (tlsCert == "") != (tlsKey == "") {
		return res, errors.New("--tls-cert 和 --tls-key 必须同时提供")
	}
	if tlsCert != "" {
		if _, err := os.Stat(tlsCert); err != nil {
			return res, fmt.Errorf("证书文件不可读: %w", err)
		}
		if _, err := os.Stat(tlsKey); err != nil {
			return res, fmt.Errorf("私钥文件不可读: %w", err)
		}
	}

	newPassword := ""
	if password != "" {
		if err := auth.ValidatePassword(password); err != nil {
			return res, err
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			return res, err
		}
		cfg.Panel.PasswordHash = hash
		newPassword = password
	} else if cfg.Panel.PasswordHash == "" {
		generated, err := auth.RandomPassword(16)
		if err != nil {
			return res, err
		}
		hash, err := auth.HashPassword(generated)
		if err != nil {
			return res, err
		}
		cfg.Panel.PasswordHash = hash
		newPassword = generated
	}

	cfg.Panel.Enabled = true
	cfg.Panel.Listen = listen
	cfg.Panel.Port = port
	cfg.Panel.TLSCert = tlsCert
	cfg.Panel.TLSKey = tlsKey
	if cfg.Panel.Username == "" {
		cfg.Panel.Username = config.DefaultUser
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		return res, fmt.Errorf("写入配置失败: %w", err)
	}

	started := false
	usedSystemd := false
	if useSystemd() {
		usedSystemd = true
		exe, err := os.Executable()
		if err != nil {
			return res, err
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if err := sysd.WriteUnit(exe, cfgPath); err != nil {
			return res, fmt.Errorf("写入 systemd 服务失败: %w", err)
		}
		if err := sysd.DaemonReload(); err != nil {
			return res, err
		}
		if err := sysd.Enable(); err != nil {
			return res, err
		}
		if err := sysd.Restart(); err != nil {
			return res, err
		}
		for i := 0; i < 15; i++ {
			if sysd.IsActive() {
				started = true
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !started {
			return res, errors.New("服务未能启动，请执行 journalctl -u toolbox -n 50 --no-pager 查看日志")
		}
	}

	scheme := "http"
	if cfg.Panel.TLSCert != "" {
		scheme = "https"
	}
	// 自动尝试放行本机防火墙，并探测面板 / 云厂商给出针对性指引
	fw := firewall.Open(port)
	res = enableResult{
		cfg:         cfg,
		newPassword: newPassword,
		urls:        accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port),
		started:     started,
		systemd:     usedSystemd,
		fw:          fw,
	}
	return res, nil
}

func printEnableResult(res enableResult, cli bool) {
	cfg := res.cfg
	fmt.Println(cOK("Web 管理面板已开启"))
	for i, u := range res.urls {
		if i == 0 {
			fmt.Printf("  %s %s\n", cLabel("访问地址:"), co(ansiBold+ansiCyan, u))
		} else {
			fmt.Printf("  %s %s\n", cLabel("备用地址:"), co(ansiCyan, u))
		}
	}
	fmt.Printf("  %s %s\n", cLabel("管理员账号:"), co(ansiCyan, cfg.Panel.Username))
	if res.newPassword != "" {
		fmt.Printf("  %s %s  %s\n", cLabel("面板密码:"), co(ansiBold+ansiYellow, res.newPassword), cYellow("（仅本次显示，请妥善保存）"))
	} else {
		fmt.Printf("  %s %s\n", cLabel("面板密码:"), co(ansiGreen, "保持不变")+cGray("（如需重置可在终端菜单中操作）"))
	}
	if !res.started {
		fmt.Println()
		fmt.Println(cWarn("面板进程尚未启动（未使用 systemd）。"))
		reason := systemdUnavailableReason()
		if reason == "" {
			reason = "当前环境未使用 systemd"
		}
		fmt.Printf("  %s %s\n", co(ansiBold+ansiRed, "原因:"), co(ansiRed, reason))
		fmt.Printf("  %s %s\n", cLabel("修复方式:"), co(ansiYellow, panelSystemdFixCommand(cfg)))
		fmt.Printf("  %s %s\n", cLabel("临时启动:"), co(ansiCyan, "sudo toolbox serve")+cGray("（前台运行，日志直接输出到当前终端）"))
		if strings.Contains(reason, "不是由 systemd") {
			fmt.Println(cGray("  容器 / OpenVZ 内无法开启 systemd，保持前台运行或交给宿主机守护进程托管即可。"))
		}
	}
	fmt.Println()
	fmt.Println(cSection("端口放行"))
	if res.fw.AutoMessage != "" {
		code := ansiYellow
		if strings.Contains(res.fw.AutoMessage, "成功") || strings.Contains(res.fw.AutoMessage, "已放行") || strings.Contains(res.fw.AutoMessage, "无需") || strings.Contains(res.fw.AutoMessage, "已允许") {
			code = ansiGreen
		} else if strings.Contains(res.fw.AutoMessage, "失败") || strings.Contains(res.fw.AutoMessage, "未") {
			code = ansiRed
		}
		fmt.Printf("  %s %s\n", cLabel("自动放行:"), co(code, res.fw.AutoMessage))
	}
	if res.fw.Backend != "" {
		activeCode := ansiGreen
		if !res.fw.BackendActive {
			activeCode = ansiYellow
		}
		fmt.Printf("  %s %s（%s）｜ %s %s ｜ %s %s\n", cLabel("本机防火墙:"), co(ansiCyan, res.fw.Backend), co(activeCode, activeText(res.fw.BackendActive)), cLabel("服务器面板:"), co(ansiPurple, panelText(res.fw.Panel)), cLabel("云厂商:"), co(ansiMagenta, res.fw.Provider))
	}
	for _, step := range res.fw.Steps {
		fmt.Printf("  %s %s\n", co(ansiBlue, "•"), co(ansiWhite, step))
	}
	fmt.Println()
	if cli {
		fmt.Println(cInfo("以后管理面板：运行 sudo toolbox，选择「Web 管理面板」。"))
	}
}

func activeText(active bool) string {
	if active {
		return "已启用"
	}
	return "未启用"
}

func panelText(panel string) string {
	if panel == "" {
		return "未检测到"
	}
	return panel
}

func printFirewallReport(fw firewall.Report) {
	fmt.Println(cSection("防火墙与端口放行"))
	fmt.Printf("%s %s\n", cLabel("检测端口:"), co(ansiBold+ansiCyan, fmt.Sprintf("TCP %d", fw.Port)))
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
	fmt.Printf("%s %s（%s），%s %s\n", cLabel("本机防火墙:"), co(ansiCyan, fw.Backend), co(activeCode, activeText(fw.BackendActive)), cLabel("端口状态:"), co(ansiBold+stateCode, state))
	fmt.Printf("%s %s\n", cLabel("服务器面板:"), co(ansiPurple, panelText(fw.Panel)))
	fmt.Printf("%s %s\n", cLabel("云厂商:    "), co(ansiMagenta, fw.Provider))
	if fw.AutoMessage != "" {
		code := ansiYellow
		if strings.Contains(fw.AutoMessage, "成功") || strings.Contains(fw.AutoMessage, "已放行") || strings.Contains(fw.AutoMessage, "无需") || strings.Contains(fw.AutoMessage, "已允许") {
			code = ansiGreen
		} else if strings.Contains(fw.AutoMessage, "失败") || strings.Contains(fw.AutoMessage, "未") {
			code = ansiRed
		}
		fmt.Printf("%s %s\n", cLabel("自动放行结果:"), co(code, fw.AutoMessage))
	}
	fmt.Println()
	fmt.Println(cSection("放行位置指引"))
	for _, step := range fw.Steps {
		fmt.Printf("  %s %s\n", co(ansiBlue, "•"), co(ansiWhite, step))
	}
}

func panelDisable() error {
	if err := requireRoot(); err != nil {
		return err
	}
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if err := disablePanel(cfgPath, cfg); err != nil {
		return err
	}
	fmt.Println(cOK("面板已关闭，监听端口已停止。"))
	fmt.Println(cInfo("重新开启：运行 sudo toolbox，选择「Web 管理面板 → 初始化并开启 Web 面板」。"))
	return nil
}

func disablePanel(cfgPath string, cfg config.Config) error {
	cfg.Panel.Enabled = false
	if err := config.Save(cfgPath, cfg); err != nil {
		return err
	}
	if useSystemd() && sysd.WriterExists() {
		if err := sysd.DisableNow(); err != nil {
			return err
		}
	}
	return nil
}

func panelStatus() error {
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	printPanelStatus(cfgPath, cfg)
	return nil
}

func printPanelStatus(cfgPath string, cfg config.Config) {
	state := "已关闭"
	stateCode := ansiYellow
	if cfg.Panel.Enabled {
		state = "已开启"
		stateCode = ansiGreen
	}
	fmt.Printf("%s %s\n", cLabel("面板状态:"), co(ansiBold+stateCode, state))
	fmt.Printf("%s %s\n", cLabel("监听地址:"), co(ansiBold+ansiCyan, panelAddr(cfg)))
	fmt.Printf("%s %s\n", cLabel("登录账号:"), co(ansiCyan, cfg.Panel.Username))
	if cfg.Panel.PasswordHash != "" {
		fmt.Printf("%s %s\n", cLabel("登录密码:"), co(ansiGreen, "已设置"))
	} else {
		fmt.Printf("%s %s\n", cLabel("登录密码:"), co(ansiYellow, "未设置"))
	}
	if cfg.Panel.TLSCert != "" {
		fmt.Printf("%s %s\n", cLabel("HTTPS:    "), co(ansiGreen, "已配置 ("+cfg.Panel.TLSCert+")"))
	} else {
		fmt.Printf("%s %s\n", cLabel("HTTPS:    "), co(ansiDim, "未配置（仅 HTTP）"))
	}
	fmt.Printf("%s %s\n", cLabel("配置文件:"), co(ansiGray, cfgPath))
	listening := panelListening(cfg)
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
		fmt.Printf("%s systemd %s（%s）\n", cLabel("systemd:  "), co(ansiBold+stCode, st), portState)
	} else {
		if cfg.Panel.Enabled && listening {
			fmt.Printf("%s %s\n", cLabel("systemd:  "), co(ansiYellow, "未使用 · 面板手动 / 前台运行中"))
		} else if cfg.Panel.Enabled {
			fmt.Printf("%s %s\n", cLabel("systemd:  "), co(ansiRed, "未使用 · 面板未运行"))
		} else {
			fmt.Printf("%s %s\n", cLabel("systemd:  "), co(ansiYellow, "未使用"))
		}
	}
	if hint := panelSystemdHint(cfg); hint != "" {
		hintCode := ansiYellow
		if strings.Contains(hint, "不是由 systemd") || strings.Contains(hint, "未安装") || strings.Contains(hint, "无法") || strings.Contains(hint, "未运行") {
			hintCode = ansiRed
		}
		fmt.Printf("%s %s\n", co(ansiBold+ansiYellow, "systemd 提示:"), co(hintCode, hint))
	}
	if cfg.Panel.Enabled {
		fw := firewall.Inspect(cfg.Panel.Port)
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
		fmt.Printf("%s 本机防火墙 %s（%s），TCP %s %s；面板 %s；云厂商 %s\n", cLabel("端口放行:"), co(ansiCyan, fw.Backend), co(activeCode, activeText(fw.BackendActive)), co(ansiBold+ansiYellow, fmt.Sprint(cfg.Panel.Port)), co(ansiBold+stateCode, state), co(ansiPurple, panelText(fw.Panel)), co(ansiMagenta, fw.Provider))
		fmt.Println(cInfo("需要放行或查看步骤：sudo toolbox → 防火墙与端口放行"))
		scheme := "http"
		if cfg.Panel.TLSCert != "" {
			scheme = "https"
		}
		urls := accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port)
		fmt.Printf("%s %s\n", cLabel("访问地址:"), co(ansiBold+ansiCyan, urls[0]))
	}
}

func panelPassword(args []string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	fs := newFlagSet("panel password")
	password := fs.String("password", "", "新密码（至少 8 位，留空则自动生成）")
	if err := parseFlexible(fs, args, "password"); err != nil {
		return err
	}
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	newPassword, restarted, err := resetPanelPassword(cfgPath, cfg, *password)
	if err != nil {
		return err
	}
	fmt.Println(cOK("面板密码已重置"))
	fmt.Printf("%s %s\n", cLabel("新密码:"), co(ansiBold+ansiYellow, newPassword))
	if restarted {
		fmt.Println(cOK("面板服务已重启，旧登录会话已失效。"))
	} else if cfg.Panel.Enabled {
		fmt.Println(cWarn("面板服务未自动重启，请手动重启面板服务后使新密码生效。"))
	}
	return nil
}

func resetPanelPassword(cfgPath string, cfg config.Config, password string) (string, bool, error) {
	newPassword := password
	if newPassword == "" {
		generated, err := auth.RandomPassword(16)
		if err != nil {
			return "", false, err
		}
		newPassword = generated
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		return "", false, err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return "", false, err
	}
	cfg.Panel.PasswordHash = hash
	if err := config.Save(cfgPath, cfg); err != nil {
		return "", false, err
	}
	restarted := false
	if useSystemd() && cfg.Panel.Enabled && sysd.IsActive() {
		if err := sysd.Restart(); err != nil {
			return "", false, err
		}
		restarted = true
	}
	return newPassword, restarted, nil
}

func cmdServe() error {
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if !cfg.Panel.Enabled {
		return errors.New("面板当前为关闭状态。请通过 SSH 运行 sudo toolbox，选择「Web 管理面板」初始化并开启")
	}
	if cfg.Panel.SessionKey == "" {
		return errors.New("配置缺少 session_key，请重新在终端菜单初始化 Web 管理面板")
	}
	srv := server.New(cfg, version)
	addr := net.JoinHostPort(cfg.Panel.Listen, strconv.Itoa(cfg.Panel.Port))
	fmt.Fprintf(os.Stderr, "Miyuku Toolbox %s 面板监听 %s\n", version, addr)
	return server.Run(srv, addr, cfg.Panel.TLSCert, cfg.Panel.TLSKey)
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

// parseFlexible 允许把 -flag 写在位置参数之后，例如 toolbox dns example.com --type MX。
func parseFlexible(fs *flag.FlagSet, args []string, valueFlags ...string) error {
	takesValue := make(map[string]bool, len(valueFlags))
	for _, name := range valueFlags {
		takesValue[name] = true
	}
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" && a != "--" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue
			}
			if takesValue[name] {
				if i+1 >= len(args) {
					return fmt.Errorf("参数 %s 缺少值", a)
				}
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return fs.Parse(append(flags, positional...))
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func humanDuration(sec float64) string {
	s := int64(sec)
	if s < 0 {
		s = 0
	}
	days := s / 86400
	hours := (s % 86400) / 3600
	mins := (s % 3600) / 60
	secs := s % 60
	if days > 0 {
		return fmt.Sprintf("%d 天 %d 小时 %d 分钟", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%d 小时 %d 分钟", hours, mins)
	}
	if mins > 0 {
		return fmt.Sprintf("%d 分 %d 秒", mins, secs)
	}
	return fmt.Sprintf("%d 秒", secs)
}

func accessURLs(scheme, listen string, port int) []string {
	bind := strings.TrimSpace(listen)
	wildcard := bind == "" || bind == "0.0.0.0" || bind == "::" || bind == "[::]"
	urls := []string{}
	add := func(host string) {
		if host == "" {
			return
		}
		if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
			host = "[" + host + "]"
		}
		u := fmt.Sprintf("%s://%s:%d/", scheme, host, port)
		for _, x := range urls {
			if x == u {
				return
			}
		}
		urls = append(urls, u)
	}
	if wildcard {
		if ip := publicIP(); ip != "" {
			add(ip)
		}
		for _, ip := range localIPs() {
			add(ip)
		}
		add("127.0.0.1")
	} else {
		add(bind)
		if bind == "127.0.0.1" || bind == "localhost" {
			add("127.0.0.1")
		}
	}
	if len(urls) == 0 {
		urls = append(urls, fmt.Sprintf("%s://127.0.0.1:%d/", scheme, port))
	}
	return urls
}

func localIPs() []string {
	out := []string{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() && !ipn.IP.IsLinkLocalUnicast() {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}

var publicIPCache struct {
	sync.Once
	ip string
}

func publicIP() string {
	publicIPCache.Do(func() {
		client := &http.Client{Timeout: 2 * time.Second}
		for _, u := range []string{"https://api.ipify.org", "https://ipv4.icanhazip.com", "https://ifconfig.me/ip"} {
			resp, err := client.Get(u)
			if err != nil {
				continue
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
			resp.Body.Close()
			ip := strings.TrimSpace(string(body))
			if net.ParseIP(ip) != nil {
				publicIPCache.ip = ip
				return
			}
		}
	})
	return publicIPCache.ip
}
