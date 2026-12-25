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
				fmt.Fprintln(os.Stderr, "错误:", err)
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
		fmt.Printf("toolbox %s\n", version)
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
	case "panel":
		if len(os.Args) == 2 {
			err = runMenu(true)
		} else {
			err = cmdPanel(os.Args[2:])
		}
	case "serve":
		err = cmdServe()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`Miyuku Toolbox - 云服务器工具箱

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
  speed [--size 10]                 网络测速
  sshaudit                          SSH 安全审计
  siteenv                            建站环境 / 宝塔 / 1Panel 检测
  packages [updates|update|upgrade|install|remove|clean] [包名]
  backup [create|list|restore <文件>] 备份 / 恢复面板配置
  update [--check] [--force]        检查更新 / 更新到最新版本
  autoupdate [status|on|off]        自动更新定时器（systemd timer）
  panel                            打开 Web 管理面板菜单
  panel status                     查看面板状态
  panel enable [选项]               脚本模式：直接开启 Web 管理面板（需 root）
  panel disable                    脚本模式：关闭 Web 管理面板（需 root）
  panel password [--password 密码]  脚本模式：重置面板密码（需 root）
  serve                            前台运行面板（由 systemd 调用）
  version                          查看版本

面板脚本选项:
  --port 8848                      监听端口
  --listen 0.0.0.0                 监听地址（可设为 127.0.0.1 配合反向代理）
  --password <密码>                设置登录密码（至少 8 位；留空则自动生成）
  --tls-cert <文件> --tls-key <文件> 启用 HTTPS（可复用宝塔 SSL 证书）

示例:
  curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/install.sh | sudo bash
  sudo toolbox
  # 在菜单里选择「Web 管理面板」→「初始化并开启 Web 面板」
`)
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
	fmt.Printf("主机名:   %s\n", ov.Hostname)
	fmt.Printf("系统:     %s\n", ov.OS)
	fmt.Printf("内核:     %s (%s)\n", ov.Kernel, ov.Arch)
	fmt.Printf("运行时间: %s\n", humanDuration(ov.Uptime))
	fmt.Printf("CPU:      %s (%d 核, 负载 %.2f / %.2f / %.2f, 使用率 %.1f%%)\n", ov.CPU.Model, ov.CPU.Cores, ov.CPU.Load1, ov.CPU.Load5, ov.CPU.Load15, ov.CPU.UsagePercent)
	fmt.Printf("内存:     %s / %s (%.1f%%), Swap %s / %s\n", humanBytes(ov.Memory.Used), humanBytes(ov.Memory.Total), ov.Memory.Percent, humanBytes(ov.Memory.SwapUsed), humanBytes(ov.Memory.SwapTotal))
	for _, d := range ov.Disks {
		fmt.Printf("磁盘:     %s -> %s (%s) %s / %s (%.1f%%)\n", d.Device, d.Mount, d.FSType, humanBytes(d.Used), humanBytes(d.Total), d.Percent)
	}
	fmt.Printf("IP:       %s\n", strings.Join(ov.IPs, ", "))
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
		fmt.Println("没有发现监听中的 TCP 端口")
		return nil
	}
	fmt.Printf("%-5s %-24s %-6s %-7s %s\n", "协议", "地址", "端口", "PID", "进程")
	for _, p := range ports {
		fmt.Printf("%-5s %-24s %-6d %-7d %s\n", p.Proto, p.Address, p.Port, p.PID, p.Process)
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
	fmt.Printf("%s (%s) %.1fms\n", res.Host, res.Type, res.DurationMS)
	for _, r := range res.Records {
		fmt.Println(" ", r)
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
	fmt.Printf("%s 连通 (%.1fms)\n", res.Address, res.DurationMS)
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
	fmt.Printf("%s %.1fms\n", res.Status, res.DurationMS)
	fmt.Printf("最终地址: %s\n远程 IP: %s\n协议: %s\n", res.FinalURL, res.RemoteIP, res.HTTPVersion)
	if res.TLS != nil {
		fmt.Printf("TLS: %s / %s\n证书: %s\n颁发者: %s\n到期: %s (剩余 %d 天)\n", res.TLS.Version, res.TLS.Cipher, res.TLS.Subject, res.TLS.Issuer, res.TLS.NotAfter, res.TLS.DaysLeft)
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
	fmt.Println("面板已开启。")
	for i, u := range res.urls {
		if i == 0 {
			fmt.Printf("  访问地址: %s\n", u)
		} else {
			fmt.Printf("  备用地址: %s\n", u)
		}
	}
	fmt.Printf("  管理员账号: %s\n", cfg.Panel.Username)
	if res.newPassword != "" {
		fmt.Printf("  面板密码: %s   （仅本次显示，请妥善保存）\n", res.newPassword)
	} else {
		fmt.Println("  面板密码: 保持不变（如需重置可在终端菜单中操作）")
	}
	if !res.started {
		fmt.Println()
		fmt.Println("未检测到可用的 systemd，面板进程尚未启动。")
		fmt.Println("可在终端菜单选择「Web 管理面板 → 前台运行面板」，或运行: sudo toolbox serve")
	}
	fmt.Println()
	fmt.Println("端口放行：")
	if res.fw.AutoMessage != "" {
		fmt.Printf("  %s\n", res.fw.AutoMessage)
	}
	if res.fw.Backend != "" {
		fmt.Printf("  本机防火墙: %s（%s）｜ 服务器面板: %s ｜ 云厂商: %s\n", res.fw.Backend, activeText(res.fw.BackendActive), panelText(res.fw.Panel), res.fw.Provider)
	}
	for _, step := range res.fw.Steps {
		fmt.Printf("  - %s\n", step)
	}
	fmt.Println()
	if cli {
		fmt.Println("以后管理面板：运行 sudo toolbox，选择「Web 管理面板」。")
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
	fmt.Printf("检测端口: TCP %d\n", fw.Port)
	fmt.Printf("本机防火墙: %s（%s），端口状态: %s\n", fw.Backend, activeText(fw.BackendActive), map[bool]string{true: "已放行 / 无拦截", false: "未放行"}[fw.AllowsPort])
	fmt.Printf("服务器面板: %s\n", panelText(fw.Panel))
	fmt.Printf("云厂商:     %s\n", fw.Provider)
	fmt.Printf("自动放行结果: %s\n\n", fw.AutoMessage)
	fmt.Println("放行位置指引：")
	for _, step := range fw.Steps {
		fmt.Printf("  - %s\n", step)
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
	fmt.Println("面板已关闭，监听端口已停止。")
	fmt.Println("重新开启：运行 sudo toolbox，选择「Web 管理面板 → 初始化并开启 Web 面板」。")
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
	if cfg.Panel.Enabled {
		state = "已开启"
	}
	fmt.Printf("面板状态: %s\n", state)
	fmt.Printf("监听地址: %s:%d\n", cfg.Panel.Listen, cfg.Panel.Port)
	fmt.Printf("登录账号: %s\n", cfg.Panel.Username)
	if cfg.Panel.PasswordHash != "" {
		fmt.Println("登录密码: 已设置")
	} else {
		fmt.Println("登录密码: 未设置")
	}
	if cfg.Panel.TLSCert != "" {
		fmt.Printf("HTTPS:    已配置 (%s)\n", cfg.Panel.TLSCert)
	} else {
		fmt.Println("HTTPS:    未配置（仅 HTTP）")
	}
	fmt.Printf("配置文件: %s\n", cfgPath)
	if useSystemd() && sysd.WriterExists() {
		fmt.Printf("systemd:  %s\n", sysd.StatusText())
	} else {
		fmt.Println("systemd:  未使用")
	}
	if cfg.Panel.Enabled {
		fw := firewall.Inspect(cfg.Panel.Port)
		state := "未放行"
		if fw.AllowsPort {
			state = "已放行 / 无拦截"
		}
		fmt.Printf("端口放行: 本机防火墙 %s（%s），TCP %d %s；面板 %s；云厂商 %s\n", fw.Backend, activeText(fw.BackendActive), cfg.Panel.Port, state, panelText(fw.Panel), fw.Provider)
		fmt.Println("          需要放行或查看步骤：sudo toolbox → 防火墙与端口放行")
		scheme := "http"
		if cfg.Panel.TLSCert != "" {
			scheme = "https"
		}
		urls := accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port)
		fmt.Printf("访问地址: %s\n", urls[0])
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
	fmt.Printf("新密码: %s\n", newPassword)
	if restarted {
		fmt.Println("面板服务已重启，旧登录会话已失效。")
	} else if cfg.Panel.Enabled {
		fmt.Println("请重启面板服务后使新密码生效。")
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
