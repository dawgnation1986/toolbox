package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dawgnation1986/toolbox/internal/ops"
)

func monitorBar(pct float64, width int) string {
	if width <= 0 {
		width = 26
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(math.Round(pct / 100 * float64(width)))
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func printMonitorCLI(s ops.MonitorSnapshot) {
	fmt.Printf("%s %s  %s\n", cLabel("时间:    "), co(ansiWhite, s.Time), cGray("主机 "+s.Hostname))
	fmt.Printf("%s %s %s\n", cLabel("CPU:     "), co(percentColor(s.CPUPercent), monitorBar(s.CPUPercent, 26)), co(ansiBold+percentColor(s.CPUPercent), fmt.Sprintf("%6.1f%%", s.CPUPercent)))
	fmt.Printf("         %s\n", cGray(fmt.Sprintf("%d 核   负载 %.2f / %.2f / %.2f   运行 %s", s.Cores, s.Load1, s.Load5, s.Load15, humanDuration(s.Uptime))))
	fmt.Printf("%s %s %s\n", cLabel("内存:    "), co(percentColor(s.Memory.Percent), monitorBar(s.Memory.Percent, 26)), co(ansiBold+percentColor(s.Memory.Percent), fmt.Sprintf("%6.1f%%", s.Memory.Percent)))
	fmt.Printf("         %s\n", cGray(fmt.Sprintf("已用 %s / %s   可用 %s", humanBytes(s.Memory.Used), humanBytes(s.Memory.Total), humanBytes(s.Memory.Available))))
	swapText := "未启用"
	if s.Swap.Total > 0 {
		swapText = fmt.Sprintf("%s / %s（%.1f%%）", humanBytes(s.Swap.Used), humanBytes(s.Swap.Total), s.Swap.Percent)
	}
	fmt.Printf("%s %s\n", cLabel("交换分区:"), co(ansiCyan, swapText))
	fmt.Printf("%s %s %s\n", cLabel("根分区:  "), co(percentColor(s.Disk.Percent), monitorBar(s.Disk.Percent, 26)), co(ansiBold+percentColor(s.Disk.Percent), fmt.Sprintf("%6.1f%%", s.Disk.Percent)))
	fmt.Printf("         %s\n", cGray(fmt.Sprintf("已用 %s / %s   可用 %s", humanBytes(s.Disk.Used), humanBytes(s.Disk.Total), humanBytes(s.Disk.Free))))
	fmt.Printf("%s %s   %s\n", cLabel("网络:    "), co(ansiBold+ansiCyan, "↓ "+humanBytes(uint64(s.Net.RxRate))+"/s"), co(ansiBold+ansiGreen, "↑ "+humanBytes(uint64(s.Net.TxRate))+"/s"))
	fmt.Printf("         %s\n", cGray(fmt.Sprintf("累计接收 %s   累计发送 %s", humanBytes(s.Net.RxBytes), humanBytes(s.Net.TxBytes))))
}

func cmdMonitor(args []string) error {
	fs := newFlagSet("monitor")
	asJSON := fs.Bool("json", false, "输出 JSON")
	watch := fs.Bool("watch", false, "持续动态刷新（Ctrl+C 退出）")
	interval := fs.Int("interval", 1, "刷新间隔秒数（1-10）")
	if err := parseFlexible(fs, args, "interval"); err != nil {
		return err
	}
	if *interval < 1 {
		*interval = 1
	}
	if *interval > 10 {
		*interval = 10
	}
	if *asJSON {
		return printJSON(ops.MonitorSample())
	}
	if !*watch {
		printMonitorCLI(ops.MonitorSample())
		return nil
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	ticker := time.NewTicker(time.Duration(*interval) * time.Second)
	defer ticker.Stop()
	render := func() {
		if stdoutColor {
			fmt.Print("\033[H\033[2J")
		}
		fmt.Printf("%s\n\n", cSection(fmt.Sprintf("实时监控（每 %d 秒刷新，Ctrl+C 退出）", *interval)))
		printMonitorCLI(ops.MonitorSample())
	}
	render()
	for {
		select {
		case <-sigCh:
			fmt.Println()
			return nil
		case <-ticker.C:
			render()
		}
	}
}

func dockerStateText(lifecycle string) (string, string) {
	switch lifecycle {
	case "running":
		return ansiBold + ansiGreen, "运行中"
	case "paused":
		return ansiBold + ansiYellow, "已暂停"
	case "restarting":
		return ansiBold + ansiYellow, "重启中"
	case "dead":
		return ansiBold + ansiRed, "异常"
	case "created":
		return ansiGray, "已创建"
	default:
		return ansiGray, "已停止"
	}
}

func printDockerOverviewCLI(ov ops.DockerState, containersOnly bool) {
	fmt.Printf("%s %s  %s %s  %s %s\n", cLabel("Docker:  "), co(ansiBold+ansiCyan, "v"+ov.Version), cLabel("容器:"), co(ansiBold+ansiGreen, fmt.Sprint(ov.Counts.Running))+cGray("/"+fmt.Sprint(ov.Counts.Containers)+" 运行中"), cLabel("镜像:"), co(ansiBold+ansiPurple, fmt.Sprint(ov.Counts.Images)))
	fmt.Println()
	if len(ov.Containers) == 0 {
		fmt.Println(cYellow("还没有 Docker 容器"))
	} else {
		fmt.Printf("  %-22s %-12s %-10s %-26s %s\n", cLabel("名称"), cLabel("ID"), cLabel("状态"), cLabel("镜像"), cLabel("端口"))
		for _, c := range ov.Containers {
			code, label := dockerStateText(c.Lifecycle)
			ports := c.Ports
			if ports == "" {
				ports = "—"
			}
			fmt.Printf("  %-22s %-12s %-10s %-26s %s\n", co(ansiBold+ansiWhite, truncateRunes(c.Name, 22)), co(ansiCyan, c.ShortID), co(code, label), co(ansiCyan, truncateRunes(c.Image, 26)), co(ansiGray, ports))
			if c.Status != "" {
				fmt.Printf("  %s %s\n", cGray("  └"), cGray(c.Status))
			}
		}
	}
	if containersOnly {
		return
	}
	fmt.Println()
	if len(ov.Images) == 0 {
		fmt.Println(cYellow("还没有本地镜像"))
		return
	}
	fmt.Printf("  %-32s %-14s %-10s %s\n", cLabel("仓库:标签"), cLabel("镜像 ID"), cLabel("大小"), cLabel("创建时间"))
	for _, img := range ov.Images {
		repo := img.Repository + ":" + img.Tag
		fmt.Printf("  %-32s %-14s %-10s %s\n", co(ansiBold+ansiWhite, truncateRunes(repo, 32)), co(ansiCyan, img.ShortID), co(ansiPurple, img.Size), co(ansiGray, img.CreatedSince))
	}
	if ov.ImagesTruncated {
		fmt.Println(cGray("  仅显示前 120 个镜像"))
	}
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func cmdDocker(args []string) error {
	if len(args) == 0 {
		args = []string{"ps"}
	}
	sub := args[0]
	rest := args[1:]
	asJSON := false
	filtered := make([]string, 0, len(rest))
	for _, a := range rest {
		if a == "--json" {
			asJSON = true
			continue
		}
		filtered = append(filtered, a)
	}
	rest = filtered

	ensureOverview := func() (ops.DockerState, error) {
		ov := ops.DockerOverview()
		if !ov.Available {
			msg := ov.Message
			if msg == "" {
				msg = "Docker 服务不可用"
			}
			return ov, errors.New(msg + "（安装 Docker 后可执行：curl -fsSL https://get.docker.com | sh）")
		}
		return ov, nil
	}

	switch sub {
	case "ps", "list", "containers":
		ov, err := ensureOverview()
		if err != nil {
			return err
		}
		if asJSON {
			if sub == "containers" {
				return printJSON(ov.Containers)
			}
			return printJSON(ov)
		}
		printDockerOverviewCLI(ov, true)
		return nil
	case "images":
		ov, err := ensureOverview()
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(ov.Images)
		}
		fmt.Printf("%s %s\n\n", cLabel("Docker 镜像:"), co(ansiBold+ansiPurple, fmt.Sprint(len(ov.Images)))+cGray(" 个"))
		if len(ov.Images) == 0 {
			fmt.Println(cYellow("还没有本地镜像"))
			return nil
		}
		fmt.Printf("  %-32s %-14s %-10s %s\n", cLabel("仓库:标签"), cLabel("镜像 ID"), cLabel("大小"), cLabel("创建时间"))
		for _, img := range ov.Images {
			repo := img.Repository + ":" + img.Tag
			fmt.Printf("  %-32s %-14s %-10s %s\n", co(ansiBold+ansiWhite, truncateRunes(repo, 32)), co(ansiCyan, img.ShortID), co(ansiPurple, img.Size), co(ansiGray, img.CreatedSince))
		}
		return nil
	case "start", "stop", "restart", "pause", "unpause", "kill", "rm", "remove":
		if len(rest) < 1 {
			return fmt.Errorf("用法: toolbox docker %s <容器ID或名称>", sub)
		}
		action := sub
		if sub == "rm" {
			action = "remove"
		}
		out, err := ops.DockerAction(rest[0], action)
		if err != nil {
			return err
		}
		fmt.Println(cOK(out))
		return nil
	case "logs":
		lines := 200
		target := ""
		for i := 0; i < len(rest); i++ {
			if rest[i] == "--lines" || rest[i] == "-n" {
				if i+1 < len(rest) {
					if n, err := strconv.Atoi(rest[i+1]); err == nil {
						lines = n
					}
					i++
				}
				continue
			}
			if target == "" {
				target = rest[i]
			}
		}
		if target == "" {
			return errors.New("用法: toolbox docker logs <容器ID或名称> [--lines 200]")
		}
		res, err := ops.DockerLogs(target, lines)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s\n\n", cSection("容器日志"), cGray(res.Source))
		fmt.Println(res.Content)
		if res.Truncated {
			fmt.Println(cGray("\n（输出较长，已截断）"))
		}
		return nil
	case "pull":
		if len(rest) < 1 {
			return errors.New("用法: toolbox docker pull <镜像名:标签>")
		}
		fmt.Println(cInfo("正在拉取镜像 " + rest[0] + "，请稍候..."))
		out, err := ops.DockerPull(rest[0])
		if err != nil {
			return err
		}
		fmt.Println(out)
		fmt.Println(cOK("镜像拉取完成"))
		return nil
	case "prune":
		kind := "containers"
		if len(rest) > 0 {
			kind = rest[0]
		}
		out, err := ops.DockerPrune(kind)
		if err != nil {
			if out != "" {
				fmt.Println(out)
			}
			return err
		}
		fmt.Println(out)
		fmt.Println(cOK("清理完成"))
		return nil
	default:
		return fmt.Errorf("未知 docker 子命令: %s（可用: ps|images|start|stop|restart|logs|pull|prune）", sub)
	}
}

func printTaskLineCLI(t ops.CronTask) {
	status := co(ansiGreen, "已启用")
	if !t.Enabled {
		status = co(ansiGray, "已禁用")
	}
	last := cGray("从未运行")
	if t.LastRun != "" {
		switch t.LastStatus {
		case "success":
			last = co(ansiGreen, "成功")
		case "failed":
			last = co(ansiRed, fmt.Sprintf("失败(exit %d)", t.LastExit))
		case "timeout":
			last = co(ansiYellow, "超时")
		}
		last = cGray(t.LastRun+" ") + last
	}
	fmt.Printf("  %s  %s  %s  %s\n", co(ansiBold+ansiCyan, t.ID), co(ansiBold+ansiWhite, t.Name), co(ansiPurple, t.Schedule), status)
	fmt.Printf("      %s %s\n", cGray("命令:"), co(ansiWhite, t.Command))
	fmt.Printf("      %s %s   %s %s\n", cGray("最近运行:"), last, cGray("工作目录:"), cGray(t.Workdir))
}

func cmdTaskList(args []string) error {
	fs := newFlagSet("task list")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := parseFlexible(fs, args); err != nil {
		return err
	}
	list, err := ops.ListTasks()
	if err != nil {
		return err
	}
	ops.SortTasksByCreated(list)
	cron := ops.CronServiceStatus()
	if *asJSON {
		return printJSON(map[string]any{"tasks": list, "cron": cron})
	}
	code := ansiGreen
	if !cron.Active {
		code = ansiYellow
	}
	fmt.Printf("%s %s  %s\n\n", cSection("计划任务"), cGray(fmt.Sprintf("共 %d 个", len(list))), co(code, cron.Message))
	if len(list) == 0 {
		fmt.Println(cYellow("还没有计划任务，可用 sudo toolbox task add --name ... --schedule \"0 3 * * *\" --command \"...\" 创建"))
		return nil
	}
	for _, t := range list {
		printTaskLineCLI(t)
		fmt.Println()
	}
	return nil
}

func cmdTask(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: toolbox task <list|add|enable|disable|delete|run|log|status>")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "ls":
		return cmdTaskList(rest)
	case "status":
		cron := ops.CronServiceStatus()
		code := ansiGreen
		if !cron.Active {
			code = ansiYellow
		}
		fmt.Printf("%s %s\n", cLabel("Cron 状态:"), co(ansiBold+code, cron.Message))
		list, err := ops.ListTasks()
		if err != nil {
			return err
		}
		fmt.Printf("%s %s\n", cLabel("任务数量:"), co(ansiCyan, fmt.Sprintf("%d 个（启用 %d 个）", len(list), countEnabledTasks(list))))
		fmt.Printf("%s %s\n", cLabel("任务配置:"), co(ansiGray, "/var/lib/toolbox/tasks.json"))
		fmt.Printf("%s %s\n", cLabel("Cron 文件:"), co(ansiGray, "/etc/cron.d/toolbox-tasks"))
		fmt.Printf("%s %s\n", cLabel("日志目录:"), co(ansiGray, "/var/log/toolbox/tasks"))
		return nil
	case "add":
		fs := newFlagSet("task add")
		name := fs.String("name", "", "任务名称")
		schedule := fs.String("schedule", "", "cron 表达式（分 时 日 月 周）")
		command := fs.String("command", "", "要执行的命令")
		workdir := fs.String("workdir", "", "工作目录（默认 /root）")
		if err := parseFlexible(fs, rest, "name", "schedule", "command", "workdir"); err != nil {
			return err
		}
		if err := requireRoot(); err != nil {
			return err
		}
		saved, err := ops.SaveTask(ops.CronTask{Name: *name, Schedule: *schedule, Command: *command, Workdir: *workdir, Enabled: true})
		if err != nil {
			return err
		}
		fmt.Println(cOK("计划任务已创建: " + saved.ID + "（" + saved.Name + "）"))
		fmt.Printf("%s %s\n", cLabel("计划:"), co(ansiPurple, saved.Schedule))
		fmt.Printf("%s %s\n", cLabel("命令:"), co(ansiWhite, saved.Command))
		if cron := ops.CronServiceStatus(); !cron.Active {
			fmt.Println(cWarn(cron.Message))
		}
		return nil
	case "enable", "disable":
		if len(rest) < 1 {
			return fmt.Errorf("用法: toolbox task %s <任务ID>", sub)
		}
		if err := requireRoot(); err != nil {
			return err
		}
		task, err := ops.SetTaskEnabled(rest[0], sub == "enable")
		if err != nil {
			return err
		}
		state := "已禁用"
		if task.Enabled {
			state = "已启用"
		}
		fmt.Println(cOK("任务 " + task.ID + " " + state))
		return nil
	case "delete", "rm":
		if len(rest) < 1 {
			return errors.New("用法: toolbox task delete <任务ID>")
		}
		if err := requireRoot(); err != nil {
			return err
		}
		if err := ops.DeleteTask(rest[0]); err != nil {
			return err
		}
		fmt.Println(cOK("任务已删除"))
		return nil
	case "run":
		if len(rest) < 1 {
			return errors.New("用法: toolbox task run <任务ID>")
		}
		res, err := ops.RunTask(rest[0], 10*time.Minute)
		if err != nil {
			return err
		}
		if res.Output != "" {
			fmt.Println(res.Output)
		}
		if !res.OK {
			if res.TimedOut {
				return errors.New("任务执行超时")
			}
			return fmt.Errorf("任务执行失败（退出码 %d）", res.ExitCode)
		}
		return nil
	case "log", "logs":
		lines := 120
		target := ""
		for i := 0; i < len(rest); i++ {
			if rest[i] == "--lines" || rest[i] == "-n" {
				if i+1 < len(rest) {
					if n, err := strconv.Atoi(rest[i+1]); err == nil {
						lines = n
					}
					i++
				}
				continue
			}
			if target == "" {
				target = rest[i]
			}
		}
		if target == "" {
			return errors.New("用法: toolbox task log <任务ID> [--lines 120]")
		}
		res, err := ops.TaskLog(target, lines)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s\n\n", cSection("任务日志"), cGray(res.Source))
		fmt.Println(res.Content)
		if res.Truncated {
			fmt.Println(cGray("\n（输出较长，已截断）"))
		}
		return nil
	default:
		return fmt.Errorf("未知 task 子命令: %s（可用: list|add|enable|disable|delete|run|log|status）", sub)
	}
}

func countEnabledTasks(list []ops.CronTask) int {
	n := 0
	for _, t := range list {
		if t.Enabled {
			n++
		}
	}
	return n
}
