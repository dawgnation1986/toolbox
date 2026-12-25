package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dawgnation1986/toolbox/internal/ops"
)

func (t *tui) monitorMenu() error {
	stop := make(chan struct{})
	go func() {
		_, _ = t.in.ReadString('\n')
		close(stop)
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	draw := func() {
		if t.clear {
			fmt.Fprint(t.out, "\033[H\033[2J")
		} else {
			fmt.Fprintln(t.out)
		}
		fmt.Fprintf(t.out, "  %s\n\n", t.c(ansiCyan+ansiBold, "❯ 实时监控（每秒刷新，按回车停止）"))
		t.printMonitorSnapshot(ops.MonitorSample())
	}
	draw()
	for {
		select {
		case <-stop:
			return nil
		case <-ticker.C:
			draw()
		}
	}
}

func (t *tui) monitorBarColored(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return t.c(percentColor(pct), monitorBar(pct, width))
}

func (t *tui) printMonitorSnapshot(s ops.MonitorSnapshot) {
	pct := func(p float64) string {
		return t.c(ansiBold+percentColor(p), fmt.Sprintf("%6.1f%%", p))
	}
	fmt.Fprintf(t.out, "  %s %s   %s %s\n", t.c(ansiBold+ansiBlue, "时间:"), t.c(ansiWhite, s.Time), t.c(ansiDim, "主机:"), t.c(ansiCyan, s.Hostname))
	fmt.Fprintf(t.out, "  %s %s %s  %s\n", t.c(ansiBold+ansiBlue, "CPU:     "), t.monitorBarColored(s.CPUPercent, 28), pct(s.CPUPercent), t.c(ansiDim, fmt.Sprintf("%d 核 · 负载 %.2f / %.2f / %.2f · 已运行 %s", s.Cores, s.Load1, s.Load5, s.Load15, humanDuration(s.Uptime))))
	fmt.Fprintf(t.out, "  %s %s %s  %s\n", t.c(ansiBold+ansiBlue, "内存:    "), t.monitorBarColored(s.Memory.Percent, 28), pct(s.Memory.Percent), t.c(ansiDim, fmt.Sprintf("已用 %s / %s · 可用 %s", humanBytes(s.Memory.Used), humanBytes(s.Memory.Total), humanBytes(s.Memory.Available))))
	swapText := "未启用"
	if s.Swap.Total > 0 {
		swapText = fmt.Sprintf("%s / %s（%.1f%%）", humanBytes(s.Swap.Used), humanBytes(s.Swap.Total), s.Swap.Percent)
	}
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "交换分区:"), t.c(ansiCyan, swapText))
	fmt.Fprintf(t.out, "  %s %s %s  %s\n", t.c(ansiBold+ansiBlue, "根分区:  "), t.monitorBarColored(s.Disk.Percent, 28), pct(s.Disk.Percent), t.c(ansiDim, fmt.Sprintf("已用 %s / %s · 可用 %s", humanBytes(s.Disk.Used), humanBytes(s.Disk.Total), humanBytes(s.Disk.Free))))
	fmt.Fprintf(t.out, "  %s %s   %s\n", t.c(ansiBold+ansiBlue, "网络:    "), t.c(ansiBold+ansiCyan, "↓ "+humanBytes(uint64(s.Net.RxRate))+"/s"), t.c(ansiBold+ansiGreen, "↑ "+humanBytes(uint64(s.Net.TxRate))+"/s"))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "累计流量:"), t.c(ansiDim, fmt.Sprintf("接收 %s · 发送 %s", humanBytes(s.Net.RxBytes), humanBytes(s.Net.TxBytes))))
}

func (t *tui) dockerMenu() error {
	for {
		t.drawHeader()
		t.section("Docker 容器管理")
		ov := ops.DockerOverview()
		if !ov.Available {
			msg := ov.Message
			if msg == "" {
				msg = "Docker 服务不可用"
			}
			t.printErr(errors.New(msg))
			fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "安装 Docker 后可执行：curl -fsSL https://get.docker.com | sh"))
			t.pause()
			return nil
		}
		fmt.Fprintf(t.out, "  Docker %s ｜ 运行中 %s ｜ 已停止/其他 %s ｜ 已暂停 %s ｜ 镜像 %s\n\n", t.c(ansiBold+ansiCyan, ov.Version), t.c(ansiBold+ansiGreen, fmt.Sprint(ov.Counts.Running)), t.c(ansiGray, fmt.Sprint(ov.Counts.Stopped)), t.c(ansiYellow, fmt.Sprint(ov.Counts.Paused)), t.c(ansiBold+ansiPurple, fmt.Sprint(ov.Counts.Images)))
		t.item("1", "查看容器与本地镜像列表", "")
		t.item("2", "管理容器（启动 / 停止 / 重启 / 暂停 / 删除）", "")
		t.item("3", "查看容器日志", "")
		t.item("4", "拉取镜像（docker pull）", "")
		t.item("5", "清理已停止容器 / 悬空镜像", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-5]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			fmt.Fprintln(t.out)
			t.printDockerOverview(ov)
			t.pause()
		case "2":
			if err := t.dockerManage(); err != nil {
				return eofOK(err)
			}
		case "3":
			if err := t.dockerLogs(); err != nil {
				return eofOK(err)
			}
		case "4":
			image, err := t.ask("要拉取的镜像名称", "", "例如 nginx:latest 或 redis:7-alpine")
			if err != nil {
				return eofOK(err)
			}
			if strings.TrimSpace(image) == "" {
				t.printErr(errors.New("镜像名称不能为空"))
				t.pause()
				continue
			}
			fmt.Fprintln(t.out)
			fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "正在拉取镜像，最多可能需要 2 分钟..."))
			out, err := ops.DockerPull(image)
			if err != nil {
				t.printErr(err)
			} else {
				if out != "" {
					fmt.Fprintln(t.out, out)
				}
				t.printOK("镜像已拉取: " + image)
			}
			t.pause()
		case "5":
			if err := t.dockerPrune(); err != nil {
				return eofOK(err)
			}
		default:
			t.printErr(errors.New("无效选项，请输入 0-5 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) printDockerOverview(ov ops.DockerState) {
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiCyan, "容器:"))
	if len(ov.Containers) == 0 {
		fmt.Fprintf(t.out, "    %s\n", t.c(ansiYellow, "还没有容器"))
	} else {
		for _, c := range ov.Containers {
			code, label := dockerStateText(c.Lifecycle)
			fmt.Fprintf(t.out, "    %s %-18s %s %-10s %s %s\n", t.c(ansiBlue, "•"), t.c(ansiBold+ansiWhite, truncateRunes(c.Name, 18)), t.c(ansiCyan, c.ShortID), t.c(code, label), t.c(ansiDim, truncateRunes(c.Image, 26)), t.c(ansiGray, c.Status))
		}
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiBold+ansiCyan, "本地镜像:"))
	if len(ov.Images) == 0 {
		fmt.Fprintf(t.out, "    %s\n", t.c(ansiYellow, "还没有本地镜像"))
		return
	}
	for _, img := range ov.Images {
		repo := img.Repository + ":" + img.Tag
		fmt.Fprintf(t.out, "    %s %-30s %s %-10s %s %-10s %s\n", t.c(ansiBlue, "•"), t.c(ansiBold+ansiWhite, truncateRunes(repo, 30)), t.c(ansiCyan, img.ShortID), t.c(ansiPurple, img.Size), t.c(ansiDim, img.CreatedSince), "", "")
	}
	if ov.ImagesTruncated {
		fmt.Fprintf(t.out, "    %s\n", t.c(ansiDim, "仅显示前 120 个镜像"))
	}
}

func (t *tui) dockerManage() error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	ov := ops.DockerOverview()
	if !ov.Available {
		t.printErr(errors.New(ov.Message))
		t.pause()
		return nil
	}
	if len(ov.Containers) == 0 {
		fmt.Fprintln(t.out, "  "+t.c(ansiYellow, "还没有容器"))
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	for _, c := range ov.Containers {
		code, label := dockerStateText(c.Lifecycle)
		fmt.Fprintf(t.out, "    %s %-20s %s %s\n", t.c(ansiCyan, c.ShortID), t.c(ansiBold+ansiWhite, c.Name), t.c(code, label), t.c(ansiDim, c.Image))
	}
	fmt.Fprintln(t.out)
	target, err := t.ask("容器名称或 ID", "", "从上方列表填写名称或短 ID")
	if err != nil {
		return err
	}
	if strings.TrimSpace(target) == "" {
		t.printErr(errors.New("容器名称不能为空"))
		t.pause()
		return nil
	}
	t.item("1", "启动 start", "")
	t.item("2", "停止 stop", "")
	t.item("3", "重启 restart", "")
	t.item("4", "暂停 pause", "")
	t.item("5", "恢复 unpause", "")
	t.item("6", "强制终止 kill", "")
	t.item("7", "删除 remove（强制）", "")
	actionCode, err := t.ask("选择操作 [1-7]", "", "")
	if err != nil {
		return err
	}
	actions := map[string]string{"1": "start", "2": "stop", "3": "restart", "4": "pause", "5": "unpause", "6": "kill", "7": "remove"}
	action, ok := actions[strings.TrimSpace(actionCode)]
	if !ok {
		t.printErr(errors.New("无效操作"))
		t.pause()
		return nil
	}
	if action == "stop" || action == "kill" || action == "remove" {
		ok, err := t.confirm(fmt.Sprintf("确认对容器 %s 执行 %s？[y/N]", target, action), "N")
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
	}
	fmt.Fprintln(t.out)
	out, err := ops.DockerAction(target, action)
	if err != nil {
		t.printErr(err)
	} else {
		t.printOK(out)
	}
	t.pause()
	return nil
}

func (t *tui) dockerLogs() error {
	target, err := t.ask("容器名称或 ID", "", "")
	if err != nil {
		return err
	}
	if strings.TrimSpace(target) == "" {
		t.printErr(errors.New("容器名称不能为空"))
		t.pause()
		return nil
	}
	linesStr, err := t.ask("显示最近多少行", "80", "范围 1-1000")
	if err != nil {
		return err
	}
	lines, convErr := strconv.Atoi(strings.TrimSpace(linesStr))
	if convErr != nil || lines < 1 || lines > 1000 {
		lines = 80
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "正在读取容器日志..."))
	res, err := ops.DockerLogs(target, lines)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	fmt.Fprintf(t.out, "\n  %s %s\n\n", t.c(ansiBold+ansiBlue, "日志来源:"), t.c(ansiGray, res.Source))
	for _, line := range strings.Split(res.Content, "\n") {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiWhite, line))
	}
	if res.Truncated {
		t.printErr(errors.New("日志较长，已截断显示"))
	}
	t.pause()
	return nil
}

func (t *tui) dockerPrune() error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.drawHeader()
	t.section("清理 Docker 资源")
	t.item("1", "清理所有已停止的容器", "")
	t.item("2", "清理所有悬空（未被使用）镜像", "")
	t.item("3", "同时清理已停止容器和悬空镜像", "")
	t.item("0", "返回", "")
	fmt.Fprintln(t.out)
	choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-3]"), "", "")
	if err != nil {
		return eofOK(err)
	}
	if choice == "0" {
		return nil
	}
	kind := map[string]string{"1": "containers", "2": "images", "3": "all"}[strings.TrimSpace(choice)]
	if kind == "" {
		t.printErr(errors.New("无效选项"))
		t.pause()
		return nil
	}
	ok, err := t.confirm("清理操作不可恢复，确认继续？[y/N]", "N")
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	fmt.Fprintln(t.out)
	out, err := ops.DockerPrune(kind)
	if out != "" {
		fmt.Fprintln(t.out, out)
	}
	if err != nil {
		t.printErr(err)
	} else {
		t.printOK("清理完成")
	}
	t.pause()
	return nil
}

func (t *tui) tasksMenu() error {
	for {
		t.drawHeader()
		t.section("计划任务（Cron）")
		cron := ops.CronServiceStatus()
		code := ansiGreen
		if !cron.Active {
			code = ansiYellow
		}
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "Cron 状态:"), t.c(code, cron.Message))
		list, err := ops.ListTasks()
		if err != nil {
			t.printErr(err)
			t.pause()
			return nil
		}
		ops.SortTasksByCreated(list)
		fmt.Fprintf(t.out, "  %s %s（启用 %d 个）  %s\n\n", t.c(ansiBold+ansiBlue, "任务数量:"), t.c(ansiBold+ansiCyan, fmt.Sprintf("%d 个", len(list))), countEnabledTasks(list), t.c(ansiDim, "计划文件 /etc/cron.d/toolbox-tasks"))
		t.item("1", "查看任务列表", "")
		t.item("2", "新建任务", "")
		t.item("3", "立即运行任务", "")
		t.item("4", "启用 / 禁用任务", "")
		t.item("5", "查看任务日志", "")
		t.item("6", "删除任务", "")
		t.item("0", "返回主菜单", "")
		fmt.Fprintln(t.out)
		choice, err := t.ask(t.c(ansiBold, "请输入选项 [0-6]"), "", "")
		if err != nil {
			return eofOK(err)
		}
		switch choice {
		case "0":
			return nil
		case "1":
			t.printTaskListTUI(list)
			t.pause()
		case "2":
			if err := t.taskAddTUI(); err != nil {
				return eofOK(err)
			}
		case "3":
			if err := t.taskRunTUI(); err != nil {
				return eofOK(err)
			}
		case "4":
			if err := t.taskToggleTUI(list); err != nil {
				return eofOK(err)
			}
		case "5":
			if err := t.taskLogTUI(list); err != nil {
				return eofOK(err)
			}
		case "6":
			if err := t.taskDeleteTUI(list); err != nil {
				return eofOK(err)
			}
		default:
			t.printErr(errors.New("无效选项，请输入 0-6 之间的数字"))
			t.pause()
		}
	}
}

func (t *tui) printTaskListTUI(list []ops.CronTask) {
	fmt.Fprintln(t.out)
	if len(list) == 0 {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiYellow, "还没有计划任务，选择「2) 新建任务」创建第一个定时任务。"))
		return
	}
	for i, task := range list {
		status := t.c(ansiGreen, "已启用")
		if !task.Enabled {
			status = t.c(ansiGray, "已禁用")
		}
		last := t.c(ansiDim, "从未运行")
		if task.LastRun != "" {
			switch task.LastStatus {
			case "success":
				last = t.c(ansiGreen, "成功")
			case "failed":
				last = t.c(ansiRed, fmt.Sprintf("失败(exit %d)", task.LastExit))
			case "timeout":
				last = t.c(ansiYellow, "超时")
			}
			last = t.c(ansiDim, task.LastRun+" ") + last
		}
		fmt.Fprintf(t.out, "  %s %s  %s  %s\n", t.c(ansiBold+ansiBlue, fmt.Sprintf("%d)", i+1)), t.c(ansiBold+ansiWhite, task.Name), status, t.c(ansiPurple, task.Schedule))
		fmt.Fprintf(t.out, "     %s %s   %s %s\n", t.c(ansiDim, "ID:"), t.c(ansiCyan, task.ID), t.c(ansiDim, "最近:"), last)
		fmt.Fprintf(t.out, "     %s %s   %s %s\n", t.c(ansiDim, "命令:"), t.c(ansiWhite, truncateRunes(task.Command, 90)), t.c(ansiDim, "目录:"), t.c(ansiGray, task.Workdir))
		fmt.Fprintln(t.out)
	}
}

func (t *tui) pickTaskTUI(list []ops.CronTask) (ops.CronTask, bool, error) {
	if len(list) == 0 {
		fmt.Fprintln(t.out, "  "+t.c(ansiYellow, "还没有计划任务"))
		t.pause()
		return ops.CronTask{}, false, nil
	}
	t.printTaskListTUI(list)
	ans, err := t.ask("任务序号或任务 ID", "", "例如 1 或 t_xxxxxxxxxxxxxxxx")
	if err != nil {
		return ops.CronTask{}, false, err
	}
	ans = strings.TrimSpace(ans)
	if ans == "" {
		return ops.CronTask{}, false, nil
	}
	if idx, convErr := strconv.Atoi(ans); convErr == nil && idx >= 1 && idx <= len(list) {
		return list[idx-1], true, nil
	}
	for _, task := range list {
		if task.ID == ans {
			return task, true, nil
		}
	}
	t.printErr(errors.New("找不到对应的计划任务"))
	t.pause()
	return ops.CronTask{}, false, nil
}

func (t *tui) taskAddTUI() error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	t.section("新建计划任务")
	name, err := t.ask("任务名称", "", "例如：每天备份网站")
	if err != nil {
		return err
	}
	schedule, err := t.ask("cron 表达式（分 时 日 月 周）", "0 3 * * *", "例如 */5 * * * * 每 5 分钟；0 3 * * * 每天 03:00；0 3 * * 1 每周一 03:00")
	if err != nil {
		return err
	}
	command, err := t.ask("执行命令", "", "由 /bin/sh -c 以 root 身份执行")
	if err != nil {
		return err
	}
	workdir, err := t.ask("工作目录", "", "留空默认 /root 或 /")
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(command) == "" {
		t.printErr(errors.New("任务名称和命令不能为空"))
		t.pause()
		return nil
	}
	saved, err := ops.SaveTask(ops.CronTask{Name: name, Schedule: schedule, Command: command, Workdir: workdir, Enabled: true})
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "任务 ID:"), t.c(ansiBold+ansiCyan, saved.ID))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "计划:"), t.c(ansiPurple, saved.Schedule))
	fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiBlue, "工作目录:"), t.c(ansiGray, saved.Workdir))
	t.printOK("计划任务已创建")
	if cron := ops.CronServiceStatus(); !cron.Active {
		fmt.Fprintf(t.out, "  %s %s\n", t.c(ansiBold+ansiYellow, "! 提示:"), t.c(ansiYellow, cron.Message))
	}
	t.pause()
	return nil
}

func (t *tui) taskRunTUI() error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	list, err := ops.ListTasks()
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	ops.SortTasksByCreated(list)
	task, ok, err := t.pickTaskTUI(list)
	if err != nil || !ok {
		return err
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s\n", t.c(ansiDim, "正在运行任务，最长等待 10 分钟..."))
	res, err := ops.RunTask(task.ID, 10*time.Minute)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	if res.Output != "" {
		fmt.Fprintln(t.out, res.Output)
	}
	if res.OK {
		t.printOK(fmt.Sprintf("任务执行成功（耗时 %.2f 秒）", float64(res.DurationMS)/1000))
	} else {
		t.printErr(fmt.Errorf("任务执行失败（退出码 %d）", res.ExitCode))
	}
	t.pause()
	return nil
}

func (t *tui) taskToggleTUI(list []ops.CronTask) error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	task, ok, err := t.pickTaskTUI(list)
	if err != nil || !ok {
		return err
	}
	updated, err := ops.SetTaskEnabled(task.ID, !task.Enabled)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	state := "已启用"
	if !updated.Enabled {
		state = "已禁用"
	}
	t.printOK("任务「" + updated.Name + "」" + state)
	t.pause()
	return nil
}

func (t *tui) taskLogTUI(list []ops.CronTask) error {
	task, ok, err := t.pickTaskTUI(list)
	if err != nil || !ok {
		return err
	}
	linesStr, err := t.ask("显示最近多少行", "80", "范围 1-500")
	if err != nil {
		return err
	}
	lines, convErr := strconv.Atoi(strings.TrimSpace(linesStr))
	if convErr != nil || lines < 1 || lines > 500 {
		lines = 80
	}
	res, err := ops.TaskLog(task.ID, lines)
	if err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	fmt.Fprintln(t.out)
	fmt.Fprintf(t.out, "  %s %s\n\n", t.c(ansiBold+ansiBlue, "日志文件:"), t.c(ansiGray, res.Source))
	for _, line := range strings.Split(res.Content, "\n") {
		fmt.Fprintf(t.out, "  %s\n", t.c(ansiWhite, line))
	}
	if res.Truncated {
		fmt.Fprintf(t.out, "\n  %s\n", t.c(ansiYellow, "输出较长，已截断"))
	}
	t.pause()
	return nil
}

func (t *tui) taskDeleteTUI(list []ops.CronTask) error {
	if err := requireRoot(); err != nil {
		t.printErr(err)
		t.pause()
		return nil
	}
	task, ok, err := t.pickTaskTUI(list)
	if err != nil || !ok {
		return err
	}
	confirmed, err := t.confirm(fmt.Sprintf("确认删除任务「%s」？对应 cron 条目和日志会一并删除 [y/N]", task.Name), "N")
	if err != nil {
		return err
	}
	if !confirmed {
		return nil
	}
	if err := ops.DeleteTask(task.ID); err != nil {
		t.printErr(err)
	} else {
		t.printOK("任务已删除")
	}
	t.pause()
	return nil
}
