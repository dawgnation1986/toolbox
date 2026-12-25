package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/firewall"
	"github.com/dawgnation1986/toolbox/internal/ops"
	"github.com/dawgnation1986/toolbox/internal/update"
)

func cmdFirewall(args []string) error {
	cfg, _ := config.Load(config.Path())
	port := cfg.Panel.Port
	if port == 0 {
		port = config.DefaultPort
	}
	fs := newFlagSet("firewall")
	portFlag := fs.Int("port", port, "要检测 / 放行的 TCP 端口")
	allow := fs.Bool("allow", false, "自动尝试放行本机防火墙")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args, "port"); err != nil {
		return err
	}
	if *portFlag < 1 || *portFlag > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	var rep firewall.Report
	if *allow {
		if err := requireRoot(); err != nil {
			return err
		}
		rep = firewall.Open(*portFlag)
	} else {
		rep = firewall.Inspect(*portFlag)
	}
	if *asJSON {
		return printJSON(rep)
	}
	printFirewallReport(rep)
	return nil
}

func cmdCheckup(args []string) error {
	fs := newFlagSet("checkup")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	rep := ops.Checkup()
	if *asJSON {
		return printJSON(rep)
	}
	fmt.Printf("系统巡检  %s\n", rep.Time)
	fmt.Printf("主机: %s ｜ %s ｜ 内核 %s\n", rep.Hostname, rep.OS, rep.Kernel)
	fmt.Printf("评分: %d 分（%s）—— %s\n\n", rep.Score, rep.Grade, rep.Summary)
	st := rep.Stats
	fmt.Printf("CPU:   %.1f%%（%d 核，负载 %.2f）\n", st.CPUPercent, st.Cores, st.Load1)
	fmt.Printf("内存:  %.1f%% ｜ Swap: %.1f%%\n", st.MemPercent, st.SwapPercent)
	fmt.Printf("磁盘:  最高 %.1f%%（%s）\n", st.MaxDiskPercent, st.MaxDiskMount)
	fmt.Printf("端口:  %d 个监听 ｜ 失败服务: %d 个\n\n", st.ListeningPorts, st.FailedServices)
	fmt.Println("检查项：")
	for _, is := range rep.Issues {
		icon := map[string]string{"ok": "[正常]", "info": "[提示]", "warn": "[警告]", "error": "[严重]"}[is.Level]
		fmt.Printf("  %s %s\n        %s\n", icon, is.Title, is.Detail)
	}
	return nil
}

func cmdDisk(args []string) error {
	fs := newFlagSet("disk")
	top := fs.Int("top", 20, "显示条数")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args, "top"); err != nil {
		return err
	}
	path := "/"
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	res, err := ops.DiskUsage(path, *top)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("目录占用: %s（合计 %s）\n", res.Path, ops.HumanBytes(int64(res.TotalBytes)))
	fmt.Printf("%-12s %s\n", "大小", "路径")
	for _, e := range res.Entries {
		fmt.Printf("%-12s %s\n", ops.HumanBytes(int64(e.Bytes)), e.Path)
	}
	if len(res.Entries) == 0 {
		fmt.Println("  （没有子目录）")
	}
	return nil
}

func cmdLargeFiles(args []string) error {
	fs := newFlagSet("largefiles")
	minMB := fs.Int("min-mb", 50, "最小文件大小（MB）")
	limit := fs.Int("limit", 20, "显示条数")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args, "min-mb", "limit"); err != nil {
		return err
	}
	path := "/"
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	if *minMB < 0 {
		return errors.New("--min-mb 不能为负数")
	}
	res, err := ops.LargeFiles(path, int64(*minMB)*1024*1024, *limit)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("大文件扫描: %s（≥ %d MB，最多 %d 条）\n", res.Path, *minMB, *limit)
	if len(res.Entries) == 0 {
		fmt.Println("  没有找到符合条件的文件")
		return nil
	}
	fmt.Printf("%-12s %s\n", "大小", "路径")
	for _, e := range res.Entries {
		fmt.Printf("%-12s %s\n", ops.HumanBytes(e.Bytes), e.Path)
	}
	if res.Truncated {
		fmt.Println("  …结果已截断，可调大 --limit")
	}
	return nil
}

func cmdServices(args []string) error {
	fs := newFlagSet("services")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	if fs.NArg() == 0 || fs.Arg(0) == "list" {
		list, err := ops.Services()
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(list)
		}
		fmt.Printf("%-34s %-9s %-9s %s\n", "服务", "ACTIVE", "SUB", "描述")
		for _, s := range list {
			fmt.Printf("%-34s %-9s %-9s %s\n", s.Name, s.Active, s.Sub, s.Description)
		}
		return nil
	}
	action := fs.Arg(0)
	if fs.NArg() < 2 {
		return errors.New("用法: toolbox services <start|stop|restart|reload|enable|disable> <服务名>")
	}
	if err := requireRoot(); err != nil {
		return err
	}
	out, err := ops.ServiceAction(fs.Arg(1), action)
	if err != nil {
		return err
	}
	if out != "" {
		fmt.Println(out)
	} else {
		fmt.Printf("已执行 systemctl %s %s\n", action, fs.Arg(1))
	}
	return nil
}

func cmdLogs(args []string) error {
	fs := newFlagSet("logs")
	lines := fs.Int("lines", 80, "显示行数")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args, "lines"); err != nil {
		return err
	}
	res := ops.SystemLogs(*lines)
	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("日志来源: %s\n\n%s\n", res.Source, res.Content)
	if res.Truncated {
		fmt.Println("\n（日志过长，已截断）")
	}
	return nil
}

func cmdSpeed(args []string) error {
	fs := newFlagSet("speed")
	size := fs.Int("size", 10, "下载测试大小（MB）")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args, "size"); err != nil {
		return err
	}
	res := ops.SpeedTest(*size)
	if *asJSON {
		return printJSON(res)
	}
	if !res.OK {
		return errors.New(res.Error)
	}
	fmt.Printf("测速节点: %s\n", res.URL)
	fmt.Printf("下载流量: %s，耗时 %.2f 秒\n", ops.HumanBytes(res.Bytes), float64(res.DurationMS)/1000)
	fmt.Printf("下行带宽: %.1f Mbps（约 %.1f MB/s）\n", res.Mbps, res.Mbps/8)
	return nil
}

func cmdSSHAudit(args []string) error {
	fs := newFlagSet("sshaudit")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	res := ops.SSHAudit()
	if *asJSON {
		return printJSON(res)
	}
	fmt.Println("SSH 安全审计")
	fmt.Printf("配置文件: %s\n", res.ConfigPath)
	fmt.Printf("配置端口: %s ｜ 监听端口: %v\n", strings.Join(res.Ports, ", "), res.ListenPorts)
	fmt.Printf("PermitRootLogin: %s\n", res.PermitRootLogin)
	fmt.Printf("PasswordAuthentication: %s\n", res.PasswordAuthentication)
	fmt.Printf("PubkeyAuthentication: %s\n", res.PubkeyAuthentication)
	fmt.Printf("MaxAuthTries: %s\n\n", res.MaxAuthTries)
	fmt.Println("检查结果：")
	for _, is := range res.Issues {
		icon := map[string]string{"ok": "[正常]", "info": "[提示]", "warn": "[警告]", "error": "[严重]"}[is.Level]
		fmt.Printf("  %s %s\n        %s\n", icon, is.Title, is.Detail)
	}
	return nil
}

func cmdSiteEnv(args []string) error {
	fs := newFlagSet("siteenv")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	res := ops.SiteEnv()
	if *asJSON {
		return printJSON(res)
	}
	fmt.Println("建站环境检测")
	fmt.Printf("服务器面板: %s\n", panelText(res.Panel))
	if res.PanelPort > 0 {
		fmt.Printf("面板端口:   %d\n", res.PanelPort)
	}
	fmt.Printf("结论: %s\n\n", res.Summary)
	if len(res.Services) > 0 {
		fmt.Println("建站服务：")
		for _, s := range res.Services {
			state := "已安装未运行"
			if s.Running {
				state = "运行中"
			}
			portStr := ""
			if len(s.Ports) > 0 {
				parts := make([]string, len(s.Ports))
				for i, p := range s.Ports {
					parts[i] = fmt.Sprint(p)
				}
				portStr = "，端口 " + strings.Join(parts, "/")
			}
			note := ""
			if s.Note != "" {
				note = "（" + s.Note + "）"
			}
			fmt.Printf("  - %-16s %s%s%s\n", s.Name, state, portStr, note)
		}
		fmt.Println()
	}
	if len(res.SiteDirs) > 0 {
		fmt.Println("站点目录：")
		for _, d := range res.SiteDirs {
			fmt.Printf("  - %s\n", d)
		}
	}
	return nil
}

func cmdPackages(args []string) error {
	fs := newFlagSet("packages")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	action := "updates"
	if fs.NArg() > 0 {
		action = fs.Arg(0)
	}
	if action == "updates" || action == "check" {
		info := ops.PackageUpdates()
		if *asJSON {
			return printJSON(info)
		}
		if !info.Available {
			return errors.New(info.Message)
		}
		fmt.Printf("包管理器: %s\n", info.Manager)
		if info.Message != "" {
			fmt.Println(info.Message)
		}
		fmt.Printf("可更新软件包: %d 个\n", info.UpdateCount)
		for _, p := range info.Updates {
			fmt.Printf("  - %s\n", p)
		}
		return nil
	}
	if err := requireRoot(); err != nil {
		return err
	}
	pkg := ""
	if fs.NArg() > 1 {
		pkg = fs.Arg(1)
	}
	out, err := ops.RunPackageAction(action, pkg)
	if out != "" {
		fmt.Println(out)
	}
	if err != nil {
		return fmt.Errorf("软件包操作失败: %w", err)
	}
	fmt.Printf("已完成: %s %s\n", action, pkg)
	return nil
}

func cmdBackup(args []string) error {
	fs := newFlagSet("backup")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	action := "create"
	if fs.NArg() > 0 {
		action = fs.Arg(0)
	}
	switch action {
	case "create":
		if err := requireRoot(); err != nil {
			return err
		}
		f, err := ops.CreateBackup(config.Path(), version)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(f)
		}
		fmt.Printf("备份已创建: %s\n大小: %s\n", f.Path, ops.HumanBytes(f.Size))
		fmt.Println("恢复到该备份: sudo toolbox backup restore " + f.Path)
		return nil
	case "list":
		list := ops.ListBackups()
		if *asJSON {
			return printJSON(list)
		}
		if len(list) == 0 {
			fmt.Println("还没有备份，执行 sudo toolbox backup create 创建")
			return nil
		}
		fmt.Printf("%-40s %-10s %s\n", "备份文件", "大小", "时间")
		for _, b := range list {
			fmt.Printf("%-40s %-10s %s\n", b.Name, ops.HumanBytes(b.Size), b.ModTime)
		}
		return nil
	case "restore":
		if err := requireRoot(); err != nil {
			return err
		}
		if fs.NArg() < 2 {
			return errors.New("用法: toolbox backup restore <备份文件名或路径>")
		}
		name := fs.Arg(1)
		if !strings.ContainsAny(name, "/\\") {
			name = filepath.Join(ops.BackupDir(), name)
		}
		if _, err := os.Stat(name); err != nil {
			return fmt.Errorf("备份文件不存在: %s", name)
		}
		restored, err := ops.RestoreBackup(name, config.Path())
		if err != nil {
			return err
		}
		fmt.Printf("已恢复: %s\n", restored)
		fmt.Println("如面板服务正在运行，请执行: sudo systemctl restart toolbox")
		return nil
	default:
		return fmt.Errorf("未知子命令: backup %s", action)
	}
}

func cmdUpdate(args []string) error {
	fs := newFlagSet("update")
	checkOnly := fs.Bool("check", false, "只检查，不更新")
	autoMode := fs.Bool("auto", false, "自动更新模式（由定时器调用）")
	force := fs.Bool("force", false, "强制重新安装最新版本")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	if *autoMode && update.IsDevVersion(version) {
		fmt.Println("当前为开发版本，跳过自动更新。")
		return nil
	}
	chk, err := update.Check(version)
	if err != nil {
		return err
	}
	if *checkOnly {
		if *asJSON {
			return printJSON(chk)
		}
		fmt.Printf("当前版本: %s\n最新版本: %s\n", chk.Current, chk.Latest)
		if chk.HasUpdate {
			fmt.Printf("发现新版本 %s（发布于 %s）\n", chk.Latest, chk.PublishedAt)
			fmt.Printf("更新说明: %s\n", strings.TrimSpace(chk.Notes))
			fmt.Printf("Release 页面: %s\n", chk.ReleaseURL)
			fmt.Println("更新命令: sudo toolbox update")
		} else {
			fmt.Println("当前已是最新版本。")
		}
		return nil
	}
	if !chk.HasUpdate && !*force {
		if *asJSON {
			return printJSON(map[string]any{"current": chk.Current, "latest": chk.Latest, "has_update": false, "message": "当前已是最新版本"})
		}
		fmt.Printf("当前已是最新版本（%s）。\n", chk.Latest)
		return nil
	}
	if err := requireRoot(); err != nil {
		return err
	}
	res, err := update.Apply(version, *force)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	if *autoMode {
		fmt.Printf("%s 已自动更新: %s -> %s\n", timeStampNow(), res.From, res.To)
	} else {
		fmt.Printf("更新完成: %s -> %s\n", res.From, res.To)
	}
	fmt.Printf("可执行文件: %s\n旧版本备份: %s\n", res.Binary, res.Backup)
	if res.RestartNote != "" {
		fmt.Println(res.RestartNote)
	}
	return nil
}

func cmdAutoUpdate(args []string) error {
	fs := newFlagSet("autoupdate")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	action := "status"
	if fs.NArg() > 0 {
		action = fs.Arg(0)
	}
	switch action {
	case "status":
		st := update.AutoUpdateStatus()
		if *asJSON {
			return printJSON(st)
		}
		state := "未开启"
		if st.Enabled {
			state = "已开启"
		}
		fmt.Printf("自动更新: %s\n", state)
		if st.Message != "" {
			fmt.Println(st.Message)
		}
		fmt.Printf("定时器文件: %s\n", st.TimerPath)
		return nil
	case "on", "enable":
		if err := requireRoot(); err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if err := update.EnableAutoUpdate(exe); err != nil {
			return err
		}
		fmt.Println(update.AutoUpdateStatus().Message)
		return nil
	case "off", "disable":
		if err := requireRoot(); err != nil {
			return err
		}
		if err := update.DisableAutoUpdate(); err != nil {
			return err
		}
		fmt.Println("自动更新已关闭。")
		return nil
	default:
		return fmt.Errorf("未知子命令: autoupdate %s（可用 status / on / off）", action)
	}
}

func timeStampNow() string {
	return time.Now().Format("2006-01-02 15:04:05")
}
