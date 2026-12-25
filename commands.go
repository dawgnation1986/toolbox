package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

func percentColor(pct float64) string {
	switch {
	case pct >= 90:
		return ansiRed
	case pct >= 70:
		return ansiYellow
	default:
		return ansiGreen
	}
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
	fmt.Printf("%s  %s\n", cSection("系统巡检"), cGray(rep.Time))
	fmt.Printf("%s %s  %s %s  %s %s\n", cLabel("主机:"), cBold(rep.Hostname), cLabel("系统:"), co(ansiCyan, rep.OS), cLabel("内核:"), co(ansiCyan, rep.Kernel))
	scoreCode := ansiGreen
	if rep.Score < 90 {
		scoreCode = ansiYellow
	}
	if rep.Score < 70 {
		scoreCode = ansiRed
	}
	fmt.Printf("%s %s — %s\n\n", cLabel("评分:"), co(ansiBold+scoreCode, fmt.Sprintf("%d 分（%s）", rep.Score, rep.Grade)), cGray(rep.Summary))
	st := rep.Stats
	fmt.Printf("%s %s\n", cLabel("CPU: "), co(percentColor(st.CPUPercent), fmt.Sprintf("%.1f%%（%d 核，负载 %.2f）", st.CPUPercent, st.Cores, st.Load1)))
	fmt.Printf("%s %s  ｜  %s %s\n", cLabel("内存:"), co(percentColor(st.MemPercent), fmt.Sprintf("%.1f%%", st.MemPercent)), cLabel("Swap:"), co(percentColor(st.SwapPercent), fmt.Sprintf("%.1f%%", st.SwapPercent)))
	fmt.Printf("%s %s\n", cLabel("磁盘:"), co(percentColor(st.MaxDiskPercent), fmt.Sprintf("最高 %.1f%%（%s）", st.MaxDiskPercent, st.MaxDiskMount)))
	portVal := co(ansiCyan, fmt.Sprintf("%d 个监听", st.ListeningPorts))
	failedVal := co(ansiGreen, "0 个")
	if st.FailedServices > 0 {
		failedVal = co(ansiBold+ansiRed, fmt.Sprintf("%d 个", st.FailedServices))
	}
	fmt.Printf("%s %s  ｜  %s %s\n\n", cLabel("端口:"), portVal, cLabel("失败服务:"), failedVal)
	fmt.Println(cSection("检查项"))
	printIssueList(rep.Issues)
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
	fmt.Printf("%s %s（%s %s）\n", cSection("目录占用"), cCyan(res.Path), cLabel("合计"), co(ansiBold+ansiYellow, ops.HumanBytes(int64(res.TotalBytes))))
	fmt.Printf("%s %s\n", cLabel(fmt.Sprintf("%-12s", "大小")), cLabel("路径"))
	for _, e := range res.Entries {
		fmt.Printf("%s %s\n", co(ansiYellow, fmt.Sprintf("%-12s", ops.HumanBytes(int64(e.Bytes)))), co(ansiWhite, e.Path))
	}
	if len(res.Entries) == 0 {
		fmt.Println(cGray("  （没有子目录）"))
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
	fmt.Printf("%s %s（%s %s，%s %s）\n", cSection("大文件扫描"), cCyan(res.Path), cLabel("≥"), co(ansiYellow, fmt.Sprintf("%d MB", *minMB)), cLabel("最多"), co(ansiYellow, fmt.Sprintf("%d 条", *limit)))
	if len(res.Entries) == 0 {
		fmt.Println(cGray("  没有找到符合条件的文件"))
		return nil
	}
	fmt.Printf("%s %s\n", cLabel(fmt.Sprintf("%-12s", "大小")), cLabel("路径"))
	for _, e := range res.Entries {
		fmt.Printf("%s %s\n", co(ansiYellow, fmt.Sprintf("%-12s", ops.HumanBytes(e.Bytes))), co(ansiWhite, e.Path))
	}
	if res.Truncated {
		fmt.Println(cYellow("  …结果已截断，可调大 --limit"))
	}
	return nil
}

func serviceStateColor(active string) string {
	switch strings.ToLower(active) {
	case "active":
		return ansiGreen
	case "failed":
		return ansiRed
	case "activating", "reloading", "deactivating":
		return ansiYellow
	default:
		return ansiGray
	}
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
		fmt.Printf("%s %s %s %s\n", cLabel(fmt.Sprintf("%-34s", "服务")), cLabel(fmt.Sprintf("%-9s", "ACTIVE")), cLabel(fmt.Sprintf("%-9s", "SUB")), cLabel("描述"))
		for _, s := range list {
			act := co(ansiBold+serviceStateColor(s.Active), fmt.Sprintf("%-9s", s.Active))
			sub := co(ansiGray, fmt.Sprintf("%-9s", s.Sub))
			fmt.Printf("%s %s %s %s\n", co(ansiWhite, fmt.Sprintf("%-34s", s.Name)), act, sub, co(ansiGray, s.Description))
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
		fmt.Println(colorizeLogText(out))
	} else {
		fmt.Println(cOK(fmt.Sprintf("已执行 systemctl %s %s", action, fs.Arg(1))))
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
	fmt.Printf("%s %s\n\n%s\n", cLabel("日志来源:"), cCyan(res.Source), colorizeLogText(res.Content))
	if res.Truncated {
		fmt.Println("\n" + cYellow("（日志过长，已截断）"))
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
	fmt.Printf("%s %s\n", cLabel("测速节点:"), co(ansiBlue+ansiUnder, res.URL))
	fmt.Printf("%s %s  ｜  %s %s\n", cLabel("下载流量:"), co(ansiCyan, ops.HumanBytes(res.Bytes)), cLabel("耗时:"), co(ansiCyan, fmt.Sprintf("%.2f 秒", float64(res.DurationMS)/1000)))
	fmt.Printf("%s %s\n", cLabel("下行带宽:"), co(ansiBold+ansiGreen, fmt.Sprintf("%.1f Mbps（约 %.1f MB/s）", res.Mbps, res.Mbps/8)))
	return nil
}

func auditValue(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, "（("); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return strings.ToLower(v)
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
	fmt.Println(cSection("SSH 安全审计"))
	fmt.Printf("%s %s\n", cLabel("配置文件:"), cCyan(res.ConfigPath))
	fmt.Printf("%s %s  ｜  %s %s\n", cLabel("配置端口:"), co(ansiBold+ansiCyan, strings.Join(res.Ports, ", ")), cLabel("监听端口:"), co(ansiBold+ansiCyan, fmt.Sprint(res.ListenPorts)))

	rootVal := auditValue(res.PermitRootLogin)
	rootCode := ansiCyan
	switch rootVal {
	case "yes", "true":
		rootCode = ansiYellow
	case "no", "false", "without-password", "prohibit-password", "forced-commands-only":
		rootCode = ansiGreen
	}
	fmt.Printf("%s %s\n", cLabel("PermitRootLogin:"), co(ansiBold+rootCode, res.PermitRootLogin))

	passVal := auditValue(res.PasswordAuthentication)
	passCode := ansiCyan
	switch passVal {
	case "no", "false":
		passCode = ansiGreen
	case "yes", "true":
		passCode = ansiYellow
	}
	fmt.Printf("%s %s\n", cLabel("PasswordAuthentication:"), co(ansiBold+passCode, res.PasswordAuthentication))

	pubVal := auditValue(res.PubkeyAuthentication)
	pubCode := ansiCyan
	switch pubVal {
	case "yes", "true":
		pubCode = ansiGreen
	case "no", "false":
		pubCode = ansiYellow
	}
	fmt.Printf("%s %s\n", cLabel("PubkeyAuthentication:"), co(ansiBold+pubCode, res.PubkeyAuthentication))

	triesCode := ansiGreen
	if n, err := strconv.Atoi(auditValue(res.MaxAuthTries)); err == nil && n > 6 {
		triesCode = ansiYellow
	}
	fmt.Printf("%s %s\n\n", cLabel("MaxAuthTries:"), co(ansiBold+triesCode, res.MaxAuthTries))
	fmt.Println(cSection("检查结果"))
	printIssueList(res.Issues)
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
	fmt.Println(cSection("建站环境检测"))
	fmt.Printf("%s %s\n", cLabel("服务器面板:"), co(ansiBold+ansiPurple, panelText(res.Panel)))
	if res.PanelPort > 0 {
		fmt.Printf("%s %s\n", cLabel("面板端口:"), co(ansiBold+ansiCyan, fmt.Sprint(res.PanelPort)))
	}
	sumCode := ansiGreen
	if strings.Contains(res.Summary, "未") || strings.Contains(res.Summary, "没有") || strings.Contains(res.Summary, "警告") {
		sumCode = ansiYellow
	}
	fmt.Printf("%s %s\n", cLabel("结论:"), co(ansiBold+sumCode, res.Summary))
	if len(res.Services) > 0 {
		fmt.Println()
		fmt.Println(cSection("建站服务"))
		for _, s := range res.Services {
			state := "已安装未运行"
			stateCode := ansiYellow
			if s.Running {
				state = "运行中"
				stateCode = ansiGreen
			}
			portStr := ""
			if len(s.Ports) > 0 {
				parts := make([]string, len(s.Ports))
				for i, p := range s.Ports {
					parts[i] = fmt.Sprint(p)
				}
				portStr = "，" + cLabel("端口") + " " + co(ansiCyan, strings.Join(parts, "/"))
			}
			note := ""
			if s.Note != "" {
				note = cGray("（" + s.Note + "）")
			}
			fmt.Printf("  %s %s %s%s%s\n", co(ansiBlue, "•"), co(ansiBold+ansiWhite, fmt.Sprintf("%-16s", s.Name)), co(ansiBold+stateCode, state), portStr, note)
		}
		fmt.Println()
	}
	if len(res.SiteDirs) > 0 {
		fmt.Println(cSection("站点目录"))
		for _, d := range res.SiteDirs {
			fmt.Printf("  %s %s\n", co(ansiBlue, "•"), co(ansiCyan, d))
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
		fmt.Println(cSection("软件包更新检查"))
		fmt.Printf("%s %s\n", cLabel("包管理器:"), co(ansiBold+ansiCyan, info.Manager))
		if info.Message != "" {
			fmt.Println(cYellow(info.Message))
		}
		countCode := ansiGreen
		if info.UpdateCount > 0 {
			countCode = ansiYellow
		}
		fmt.Printf("%s %s\n", cLabel("可更新软件包:"), co(ansiBold+countCode, fmt.Sprintf("%d 个", info.UpdateCount)))
		for _, p := range info.Updates {
			fmt.Printf("  %s %s\n", co(ansiBlue, "•"), co(ansiCyan, p))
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
		fmt.Println(colorizeLogText(out))
	}
	if err != nil {
		return fmt.Errorf("软件包操作失败: %w", err)
	}
	fmt.Println(cOK(fmt.Sprintf("已完成: %s %s", action, pkg)))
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
		fmt.Println(cOK("备份已创建"))
		fmt.Printf("%s %s\n", cLabel("备份文件:"), co(ansiCyan, f.Path))
		fmt.Printf("%s %s\n", cLabel("大小:    "), co(ansiYellow, ops.HumanBytes(f.Size)))
		fmt.Printf("%s %s\n", cLabel("恢复命令:"), co(ansiGreen, "sudo toolbox backup restore "+f.Path))
		return nil
	case "list":
		list := ops.ListBackups()
		if *asJSON {
			return printJSON(list)
		}
		if len(list) == 0 {
			fmt.Println(cYellow("还没有备份，执行 sudo toolbox backup create 创建"))
			return nil
		}
		fmt.Printf("%s %s %s\n", cLabel(fmt.Sprintf("%-40s", "备份文件")), cLabel(fmt.Sprintf("%-10s", "大小")), cLabel("时间"))
		for _, b := range list {
			fmt.Printf("%s %s %s\n", co(ansiCyan, fmt.Sprintf("%-40s", b.Name)), co(ansiYellow, fmt.Sprintf("%-10s", ops.HumanBytes(b.Size))), co(ansiGray, b.ModTime))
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
		fmt.Println(cOK("备份已恢复: " + restored))
		fmt.Println(cYellow("如面板服务正在运行，请执行: sudo systemctl restart toolbox"))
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
		if !*asJSON {
			fmt.Println(cYellow("当前为开发版本，跳过自动更新。"))
		} else {
			return printJSON(map[string]any{"skipped": true, "message": "当前为开发版本，跳过自动更新"})
		}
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
		fmt.Println(cSection("检查更新"))
		fmt.Printf("%s %s\n", cLabel("当前版本:"), co(ansiBold+ansiCyan, chk.Current))
		latestCode := ansiBold + ansiGreen
		if chk.HasUpdate {
			latestCode = ansiBold + ansiOrange
		}
		fmt.Printf("%s %s\n", cLabel("最新版本:"), co(latestCode, chk.Latest))
		if chk.HasUpdate {
			fmt.Printf("\n%s\n", co(ansiBold+ansiOrange, "❯ 发现新版本 "+chk.Latest+"（发布于 "+chk.PublishedAt+"）"))
			fmt.Printf("\n%s\n", co(ansiBold+ansiCyan, "更新说明:"))
			notes := strings.TrimSpace(chk.Notes)
			if notes == "" {
				notes = "（无更新说明）"
			}
			fmt.Println(co(ansiWhite, notes))
			fmt.Printf("\n%s %s\n", cLabel("Release 页面:"), co(ansiBlue+ansiUnder, chk.ReleaseURL))
			fmt.Printf("%s %s\n", cLabel("更新命令:"), co(ansiBold+ansiGreen, "sudo toolbox update"))
		} else {
			fmt.Println("\n" + cOK(fmt.Sprintf("当前已是最新版本（%s）。", chk.Latest)))
		}
		return nil
	}
	if !chk.HasUpdate && !*force {
		if *asJSON {
			return printJSON(map[string]any{"current": chk.Current, "latest": chk.Latest, "has_update": false, "message": "当前已是最新版本"})
		}
		fmt.Println(cOK(fmt.Sprintf("当前已是最新版本（%s）。", chk.Latest)))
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
		fmt.Println(cOK(fmt.Sprintf("%s 已自动更新: %s -> %s", timeStampNow(), res.From, res.To)))
	} else {
		fmt.Println(cOK(fmt.Sprintf("更新完成: %s -> %s", res.From, res.To)))
	}
	fmt.Printf("%s %s\n", cLabel("可执行文件:"), co(ansiCyan, res.Binary))
	fmt.Printf("%s %s\n", cLabel("旧版本备份:"), co(ansiGray, res.Backup))
	if res.RestartNote != "" {
		noteCode := ansiDim
		if strings.Contains(res.RestartNote, "失败") || strings.Contains(res.RestartNote, "未") || strings.Contains(res.RestartNote, "请") {
			noteCode = ansiYellow
		}
		fmt.Println(co(noteCode, res.RestartNote))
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
		stateCode := ansiYellow
		if st.Enabled {
			state = "已开启"
			stateCode = ansiGreen
		}
		fmt.Printf("%s %s\n", cLabel("自动更新:"), co(ansiBold+stateCode, state))
		if st.Message != "" {
			fmt.Println(colorizeLogText(st.Message))
		}
		fmt.Printf("%s %s\n", cLabel("定时器文件:"), co(ansiGray, st.TimerPath))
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
		fmt.Println(colorizeLogText(update.AutoUpdateStatus().Message))
		return nil
	case "off", "disable":
		if err := requireRoot(); err != nil {
			return err
		}
		if err := update.DisableAutoUpdate(); err != nil {
			return err
		}
		fmt.Println(cOK("自动更新已关闭。"))
		return nil
	default:
		return fmt.Errorf("未知子命令: autoupdate %s（可用 status / on / off）", action)
	}
}

func timeStampNow() string {
	return time.Now().Format("2006-01-02 15:04:05")
}
