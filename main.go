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
	"time"

	"github.com/dawgnation1986/toolbox/internal/auth"
	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/nettools"
	"github.com/dawgnation1986/toolbox/internal/server"
	"github.com/dawgnation1986/toolbox/internal/sysd"
	"github.com/dawgnation1986/toolbox/internal/system"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Printf("toolbox %s\n", version)
	case "help", "--help", "-h":
		usage()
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
	case "panel":
		err = cmdPanel(os.Args[2:])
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
  toolbox <命令> [参数]

命令:
  sysinfo [--json]                 查看系统信息
  ports [--json]                   查看监听端口
  dns <域名> [--type A] [--json]     DNS 记录查询
  tcp <主机> <端口> [--timeout 3]    TCP 端口连通性检测
  http <URL> [--json]               HTTP / SSL 证书检测
  panel enable [选项]               开启 Web 管理面板（需 root）
  panel disable                    关闭 Web 管理面板（需 root）
  panel status                     查看面板状态
  panel password [--password 密码]  重置面板密码（需 root）
  serve                            前台运行面板（由 systemd 调用）
  version                          查看版本

面板选项:
  --port 8848                      监听端口
  --listen 0.0.0.0                 监听地址（可设为 127.0.0.1 配合反向代理）
  --password <密码>                设置登录密码（至少 8 位；留空则自动生成）
  --tls-cert <文件> --tls-key <文件> 启用 HTTPS（可复用宝塔 SSL 证书）

示例:
  curl -fsSL https://raw.githubusercontent.com/dawgnation1986/toolbox/main/install.sh | sudo bash
  sudo toolbox panel enable --port 8848
`)
}

func cmdSysinfo(args []string) error {
	fs := newFlagSet("sysinfo")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args); err != nil {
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
	if err := fs.Parse(args); err != nil {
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
	if err := fs.Parse(args); err != nil {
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
	if err := fs.Parse(args); err != nil {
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
	if err := fs.Parse(args); err != nil {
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
	return errors.New("需要 root 权限，请使用: sudo toolbox " + strings.Join(os.Args[1:], " "))
}

func useSystemd() bool {
	return os.Geteuid() == 0 && os.Getenv("TOOLBOX_CONFIG") == "" && sysd.Available()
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
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *port < 1 || *port > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	if strings.TrimSpace(*listen) == "" {
		return errors.New("监听地址不能为空")
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		return errors.New("--tls-cert 和 --tls-key 必须同时提供")
	}
	if *tlsCert != "" {
		if _, err := os.Stat(*tlsCert); err != nil {
			return fmt.Errorf("证书文件不可读: %w", err)
		}
		if _, err := os.Stat(*tlsKey); err != nil {
			return fmt.Errorf("私钥文件不可读: %w", err)
		}
	}

	newPassword := ""
	if *password != "" {
		if err := auth.ValidatePassword(*password); err != nil {
			return err
		}
		hash, err := auth.HashPassword(*password)
		if err != nil {
			return err
		}
		cfg.Panel.PasswordHash = hash
		newPassword = *password
	} else if cfg.Panel.PasswordHash == "" {
		generated, err := auth.RandomPassword(16)
		if err != nil {
			return err
		}
		hash, err := auth.HashPassword(generated)
		if err != nil {
			return err
		}
		cfg.Panel.PasswordHash = hash
		newPassword = generated
	}

	cfg.Panel.Enabled = true
	cfg.Panel.Listen = *listen
	cfg.Panel.Port = *port
	cfg.Panel.TLSCert = *tlsCert
	cfg.Panel.TLSKey = *tlsKey
	if cfg.Panel.Username == "" {
		cfg.Panel.Username = config.DefaultUser
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}

	started := false
	if useSystemd() {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if err := sysd.WriteUnit(exe, cfgPath); err != nil {
			return fmt.Errorf("写入 systemd 服务失败: %w", err)
		}
		if err := sysd.DaemonReload(); err != nil {
			return err
		}
		if err := sysd.Enable(); err != nil {
			return err
		}
		if err := sysd.Restart(); err != nil {
			return err
		}
		for i := 0; i < 15; i++ {
			if sysd.IsActive() {
				started = true
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !started {
			return errors.New("服务未能启动，请执行 journalctl -u toolbox -n 50 --no-pager 查看日志")
		}
	}

	scheme := "http"
	if cfg.Panel.TLSCert != "" {
		scheme = "https"
	}
	urls := accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port)
	fmt.Println("面板已开启。")
	fmt.Printf("  访问地址: %s\n", urls[0])
	for _, u := range urls[1:] {
		fmt.Printf("  备用地址: %s\n", u)
	}
	fmt.Printf("  管理员账号: %s\n", cfg.Panel.Username)
	if newPassword != "" {
		fmt.Printf("  面板密码: %s   （仅本次显示，请妥善保存）\n", newPassword)
	} else {
		fmt.Println("  面板密码: 保持不变（如需重置: sudo toolbox panel password）")
	}
	if !started {
		fmt.Println()
		fmt.Println("未检测到可用的 systemd，面板进程尚未启动。请在前台或后台运行:")
		fmt.Println("  sudo toolbox serve")
	}
	fmt.Println()
	fmt.Printf("请确认云厂商安全组和服务器防火墙已放行 TCP %d 端口。\n", cfg.Panel.Port)
	fmt.Println("关闭面板: sudo toolbox panel disable")
	return nil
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
	cfg.Panel.Enabled = false
	if err := config.Save(cfgPath, cfg); err != nil {
		return err
	}
	if useSystemd() && sysd.WriterExists() {
		if err := sysd.DisableNow(); err != nil {
			return err
		}
	}
	fmt.Println("面板已关闭，监听端口已停止。")
	fmt.Println("重新开启: sudo toolbox panel enable --port", cfg.Panel.Port)
	return nil
}

func panelStatus() error {
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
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
		scheme := "http"
		if cfg.Panel.TLSCert != "" {
			scheme = "https"
		}
		urls := accessURLs(scheme, cfg.Panel.Listen, cfg.Panel.Port)
		fmt.Printf("访问地址: %s\n", urls[0])
	}
	return nil
}

func panelPassword(args []string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	fs := newFlagSet("panel password")
	password := fs.String("password", "", "新密码（至少 8 位，留空则自动生成）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	newPassword := *password
	if newPassword == "" {
		newPassword, err = auth.RandomPassword(16)
		if err != nil {
			return err
		}
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	cfg.Panel.PasswordHash = hash
	if err := config.Save(cfgPath, cfg); err != nil {
		return err
	}
	restarted := false
	if useSystemd() && cfg.Panel.Enabled && sysd.IsActive() {
		if err := sysd.Restart(); err != nil {
			return err
		}
		restarted = true
	}
	fmt.Printf("新密码: %s\n", newPassword)
	if restarted {
		fmt.Println("面板服务已重启，旧登录会话已失效。")
	} else if cfg.Panel.Enabled {
		fmt.Println("请重启 toolbox serve 后使新密码生效。")
	}
	return nil
}

func cmdServe() error {
	cfgPath := config.Path()
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if !cfg.Panel.Enabled {
		return errors.New("面板当前为关闭状态。请通过 SSH 执行: sudo toolbox panel enable --port 8848")
	}
	if cfg.Panel.SessionKey == "" {
		return errors.New("配置缺少 session_key，请重新执行 toolbox panel enable")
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

func publicIP() string {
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
			return ip
		}
	}
	return ""
}
