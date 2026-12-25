package ops

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

var (
	taskStatePath = "/var/lib/toolbox/tasks.json"
	taskCronPath  = "/etc/cron.d/toolbox-tasks"
	taskLogDir    = "/var/log/toolbox/tasks"
)

var taskMu sync.Mutex

var taskIDRe = regexp.MustCompile(`^t_[a-f0-9]{16}$`)

type CronTask struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Schedule       string `json:"schedule"`
	Command        string `json:"command"`
	Workdir        string `json:"workdir"`
	Enabled        bool   `json:"enabled"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	LastRun        string `json:"last_run,omitempty"`
	LastExit       int    `json:"last_exit"`
	LastStatus     string `json:"last_status"`
	LastDurationMS int64  `json:"last_duration_ms,omitempty"`
}

type CronServiceInfo struct {
	Active  bool   `json:"active"`
	Message string `json:"message"`
}

type TaskRunResult struct {
	TaskID     string `json:"task_id"`
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	ExitCode   int    `json:"exit_code"`
	TimedOut   bool   `json:"timed_out"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	DurationMS int64  `json:"duration_ms"`
	Output     string `json:"output"`
}

func taskNow() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func newTaskID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "t_" + hex.EncodeToString(b), nil
}

func taskLogPath(id string) string {
	return filepath.Join(taskLogDir, id+".log")
}

// ValidateCronSchedule 校验标准 5 段 cron 表达式（分 时 日 月 周，支持 * / 列表 / 范围 / 步长）。
func ValidateCronSchedule(schedule string) error {
	fields := strings.Fields(strings.TrimSpace(schedule))
	if len(fields) != 5 {
		return errors.New("cron 表达式必须包含 5 段：分 时 日 月 周，例如 0 3 * * *")
	}
	names := []string{"分钟", "小时", "日", "月", "星期"}
	mins := []int{0, 0, 1, 1, 0}
	maxs := []int{59, 23, 31, 12, 7}
	for i, field := range fields {
		if err := validateCronField(field, mins[i], maxs[i]); err != nil {
			return fmt.Errorf("%s字段格式不正确（%s）：%v", names[i], field, err)
		}
	}
	return nil
}

func validateCronField(field string, min, max int) error {
	if field == "" {
		return errors.New("不能为空")
	}
	span := max - min
	for _, item := range strings.Split(field, ",") {
		if item == "" {
			return errors.New("列表中存在空项")
		}
		base := item
		if idx := strings.Index(item, "/"); idx >= 0 {
			if strings.Count(item, "/") > 1 {
				return errors.New("步长格式不正确")
			}
			stepStr := item[idx+1:]
			step, err := strconv.Atoi(stepStr)
			if err != nil || step <= 0 || step > span+1 {
				return fmt.Errorf("步长必须是 1-%d 的数字", span+1)
			}
			base = item[:idx]
			if base == "" {
				return errors.New("步长前缺少范围")
			}
		}
		if base == "*" {
			continue
		}
		if strings.Contains(base, "-") {
			parts := strings.Split(base, "-")
			if len(parts) != 2 {
				return errors.New("范围格式不正确")
			}
			start, err1 := strconv.Atoi(parts[0])
			end, err2 := strconv.Atoi(parts[1])
			if err1 != nil || err2 != nil {
				return errors.New("范围必须是数字")
			}
			if start < min || start > max || end < min || end > max {
				return fmt.Errorf("取值必须在 %d-%d 之间", min, max)
			}
			if start > end {
				return errors.New("范围起点不能大于终点")
			}
			continue
		}
		n, err := strconv.Atoi(base)
		if err != nil {
			return errors.New("必须是数字、*、范围或列表")
		}
		if n < min || n > max {
			return fmt.Errorf("取值必须在 %d-%d 之间", min, max)
		}
	}
	return nil
}

func defaultTaskWorkdir() string {
	if st, err := os.Stat("/root"); err == nil && st.IsDir() {
		return "/root"
	}
	return "/"
}

func normalizeTaskInput(t CronTask) (CronTask, error) {
	t.ID = strings.TrimSpace(t.ID)
	t.Name = strings.TrimSpace(t.Name)
	t.Schedule = strings.Join(strings.Fields(strings.TrimSpace(t.Schedule)), " ")
	t.Command = strings.TrimSpace(t.Command)
	t.Workdir = strings.TrimSpace(t.Workdir)
	if t.Name == "" {
		return t, errors.New("请输入任务名称")
	}
	if utf8.RuneCountInString(t.Name) > 60 {
		return t, errors.New("任务名称最多 60 个字符")
	}
	if err := ValidateCronSchedule(t.Schedule); err != nil {
		return t, err
	}
	if t.Command == "" {
		return t, errors.New("请输入要执行的命令")
	}
	if strings.ContainsRune(t.Command, 0) {
		return t, errors.New("命令包含非法字符")
	}
	if len(t.Command) > 4096 {
		return t, errors.New("命令过长（最多 4096 字节）")
	}
	if t.Workdir == "" {
		t.Workdir = defaultTaskWorkdir()
	}
	if !filepath.IsAbs(t.Workdir) {
		return t, errors.New("工作目录必须是绝对路径，例如 /root 或 /www/wwwroot")
	}
	abs, err := filepath.Abs(filepath.Clean(t.Workdir))
	if err != nil {
		return t, errors.New("工作目录格式不正确")
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return t, fmt.Errorf("工作目录不存在：%s", abs)
	}
	t.Workdir = abs
	return t, nil
}

func loadTasksLocked() ([]CronTask, error) {
	b, err := os.ReadFile(taskStatePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []CronTask{}, nil
		}
		return nil, fmt.Errorf("读取计划任务配置失败：%v", err)
	}
	if strings.TrimSpace(string(b)) == "" {
		return []CronTask{}, nil
	}
	var list []CronTask
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("计划任务配置损坏：%v", err)
	}
	if list == nil {
		list = []CronTask{}
	}
	return list, nil
}

func saveTasksLocked(list []CronTask) error {
	dir := filepath.Dir(taskStatePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建任务配置目录失败：%v", err)
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tasks-*.tmp")
	if err != nil {
		return fmt.Errorf("写入任务配置失败：%v", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("写入任务配置失败：%v", err)
	}
	_ = tmp.Chmod(0o600)
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("写入任务配置失败：%v", err)
	}
	if err := os.Rename(tmpName, taskStatePath); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("保存任务配置失败：%v", err)
	}
	return nil
}

func currentExecutablePath() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "toolbox"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe
}

func syncCronLocked(list []CronTask) error {
	dir := filepath.Dir(taskCronPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 cron 目录失败：%v", err)
	}
	exe := currentExecutablePath()
	var sb strings.Builder
	sb.WriteString("# Managed by Miyuku Toolbox. Do not edit manually.\n")
	sb.WriteString("SHELL=/bin/bash\n")
	sb.WriteString("PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n")
	for _, t := range list {
		if !t.Enabled {
			continue
		}
		sb.WriteString(fmt.Sprintf("%s root %s task run %s >/dev/null 2>&1\n", t.Schedule, exe, t.ID))
	}
	tmp, err := os.CreateTemp(dir, ".toolbox-tasks-*")
	if err != nil {
		return fmt.Errorf("写入 cron 文件失败：%v", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(sb.String()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("写入 cron 文件失败：%v", err)
	}
	_ = tmp.Chmod(0o644)
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("写入 cron 文件失败：%v", err)
	}
	if err := os.Rename(tmpName, taskCronPath); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("保存 cron 文件失败：%v", err)
	}
	return nil
}

// CronServiceStatus 检测系统 cron 守护进程是否在运行。
func CronServiceStatus() CronServiceInfo {
	if commandExists("pgrep") {
		for _, name := range []string{"cron", "crond"} {
			if _, err := runTimeout(2*time.Second, "pgrep", "-x", name); err == nil {
				return CronServiceInfo{Active: true, Message: "检测到 " + name + " 进程运行中，计划任务会按 cron 表达式自动执行"}
			}
		}
	}
	if systemdRunning() {
		for _, unit := range []string{"cron", "crond"} {
			out, err := runTimeout(3*time.Second, "systemctl", "is-active", unit)
			if err == nil && strings.TrimSpace(out) == "active" {
				return CronServiceInfo{Active: true, Message: "systemd 服务 " + unit + " 正在运行，计划任务会按 cron 表达式自动执行"}
			}
		}
	}
	return CronServiceInfo{Active: false, Message: "未检测到正在运行的 cron / crond 服务：任务配置可以保存，但不会自动触发，请先安装并启动 cron"}
}

// ListTasks 返回全部计划任务，并尽量同步 cron 文件（兼容升级后首次打开）。
func ListTasks() ([]CronTask, error) {
	taskMu.Lock()
	defer taskMu.Unlock()
	list, err := loadTasksLocked()
	if err != nil {
		return nil, err
	}
	_ = syncCronLocked(list)
	return list, nil
}

func findTaskIndex(list []CronTask, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

// SaveTask 新建或更新计划任务并同步 /etc/cron.d/toolbox-tasks。
func SaveTask(in CronTask) (CronTask, error) {
	in, err := normalizeTaskInput(in)
	if err != nil {
		return CronTask{}, err
	}
	taskMu.Lock()
	defer taskMu.Unlock()
	list, err := loadTasksLocked()
	if err != nil {
		return CronTask{}, err
	}
	now := taskNow()
	var saved CronTask
	if in.ID == "" {
		id, err := newTaskID()
		if err != nil {
			return CronTask{}, errors.New("生成任务 ID 失败")
		}
		in.ID = id
		in.CreatedAt = now
		in.UpdatedAt = now
		in.LastStatus = "never"
		in.LastExit = 0
		list = append(list, in)
		saved = in
	} else {
		if !taskIDRe.MatchString(in.ID) {
			return CronTask{}, errors.New("任务 ID 不合法")
		}
		idx := findTaskIndex(list, in.ID)
		if idx < 0 {
			return CronTask{}, errors.New("任务不存在，可能已被删除")
		}
		old := list[idx]
		in.CreatedAt = old.CreatedAt
		in.LastRun = old.LastRun
		in.LastExit = old.LastExit
		in.LastStatus = old.LastStatus
		in.LastDurationMS = old.LastDurationMS
		in.UpdatedAt = now
		list[idx] = in
		saved = in
	}
	if err := saveTasksLocked(list); err != nil {
		return CronTask{}, err
	}
	if err := syncCronLocked(list); err != nil {
		return CronTask{}, fmt.Errorf("任务已保存，但同步 cron 文件失败：%v", err)
	}
	return saved, nil
}

func SetTaskEnabled(id string, enabled bool) (CronTask, error) {
	taskMu.Lock()
	defer taskMu.Unlock()
	list, err := loadTasksLocked()
	if err != nil {
		return CronTask{}, err
	}
	idx := findTaskIndex(list, id)
	if idx < 0 {
		return CronTask{}, errors.New("任务不存在，可能已被删除")
	}
	list[idx].Enabled = enabled
	list[idx].UpdatedAt = taskNow()
	if err := saveTasksLocked(list); err != nil {
		return CronTask{}, err
	}
	if err := syncCronLocked(list); err != nil {
		return CronTask{}, fmt.Errorf("任务状态已保存，但同步 cron 文件失败：%v", err)
	}
	return list[idx], nil
}

func DeleteTask(id string) error {
	if !taskIDRe.MatchString(id) {
		return errors.New("任务 ID 不合法")
	}
	taskMu.Lock()
	defer taskMu.Unlock()
	list, err := loadTasksLocked()
	if err != nil {
		return err
	}
	idx := findTaskIndex(list, id)
	if idx < 0 {
		return errors.New("任务不存在，可能已被删除")
	}
	list = append(list[:idx], list[idx+1:]...)
	if err := saveTasksLocked(list); err != nil {
		return err
	}
	_ = os.Remove(taskLogPath(id))
	_ = os.Remove(taskLogPath(id) + ".lock")
	if err := syncCronLocked(list); err != nil {
		return fmt.Errorf("任务已删除，但同步 cron 文件失败：%v", err)
	}
	return nil
}

func getTaskByID(id string) (CronTask, error) {
	taskMu.Lock()
	defer taskMu.Unlock()
	list, err := loadTasksLocked()
	if err != nil {
		return CronTask{}, err
	}
	idx := findTaskIndex(list, id)
	if idx < 0 {
		return CronTask{}, errors.New("任务不存在，可能已被删除")
	}
	return list[idx], nil
}

func updateTaskRunState(id, started string, exit int, status string, durationMS int64) error {
	taskMu.Lock()
	defer taskMu.Unlock()
	list, err := loadTasksLocked()
	if err != nil {
		return err
	}
	idx := findTaskIndex(list, id)
	if idx < 0 {
		return nil
	}
	list[idx].LastRun = started
	list[idx].LastExit = exit
	list[idx].LastStatus = status
	list[idx].LastDurationMS = durationMS
	return saveTasksLocked(list)
}

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n…（输出已截断）"
}

// RunTask 立即执行计划任务，命令输出追加写入 /var/log/toolbox/tasks/<id>.log。
func RunTask(id string, timeout time.Duration) (TaskRunResult, error) {
	if !taskIDRe.MatchString(id) {
		return TaskRunResult{}, errors.New("任务 ID 不合法")
	}
	task, err := getTaskByID(id)
	if err != nil {
		return TaskRunResult{}, err
	}
	if timeout <= 0 || timeout > 10*time.Minute {
		timeout = 10 * time.Minute
	}
	if err := os.MkdirAll(taskLogDir, 0o700); err != nil {
		return TaskRunResult{}, fmt.Errorf("创建任务日志目录失败：%v", err)
	}
	logPath := taskLogPath(id)
	lockFile, err := os.OpenFile(logPath+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return TaskRunResult{}, fmt.Errorf("打开任务锁失败：%v", err)
	}
	defer lockFile.Close()
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return TaskRunResult{}, errors.New("任务正在运行中，请等待本次执行结束后再试")
		}
		return TaskRunResult{}, fmt.Errorf("锁定任务失败：%v", err)
	}
	defer func() { _ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN) }()

	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return TaskRunResult{}, fmt.Errorf("打开任务日志失败：%v", err)
	}
	started := time.Now()
	startedStr := taskNow()
	_, _ = fmt.Fprintf(logFile, "\n[%s] 开始执行任务：%s（%s）\n[%s] $ %s  (cwd: %s)\n", startedStr, task.Name, task.Schedule, startedStr, task.Command, task.Workdir)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", task.Command)
	cmd.Dir = task.Workdir
	cmd.Env = append(os.Environ(),
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"TOOLBOX_TASK_ID="+task.ID,
		"TOOLBOX_TASK_NAME="+task.Name,
		"LANG=C.UTF-8",
	)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	runErr := cmd.Run()
	duration := time.Since(started)
	finishedStr := taskNow()
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	exitCode := 0
	status := "success"
	if runErr != nil {
		status = "failed"
		exitCode = -1
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
	}
	if timedOut {
		status = "timeout"
		exitCode = -1
		_, _ = fmt.Fprintf(logFile, "[%s] 执行超时（超过 %s），已终止任务\n", finishedStr, timeout)
	}
	_, _ = fmt.Fprintf(logFile, "[%s] 任务结束，退出码 %d，耗时 %.2f 秒\n", finishedStr, exitCode, duration.Seconds())
	_ = logFile.Close()

	var warning string
	if err := updateTaskRunState(task.ID, startedStr, exitCode, status, duration.Milliseconds()); err != nil {
		warning = "\n[警告] 保存运行状态失败：" + err.Error()
	}
	output, _ := tailFile(logPath, 120)
	result := TaskRunResult{
		TaskID:     task.ID,
		Name:       task.Name,
		OK:         status == "success",
		ExitCode:   exitCode,
		TimedOut:   timedOut,
		StartedAt:  startedStr,
		FinishedAt: finishedStr,
		DurationMS: duration.Milliseconds(),
		Output:     truncateText(output, 32*1024) + warning,
	}
	return result, nil
}

// TaskLog 读取任务最近一次运行日志。
func TaskLog(id string, lines int) (LogResult, error) {
	if !taskIDRe.MatchString(id) {
		return LogResult{}, errors.New("任务 ID 不合法")
	}
	if lines <= 0 {
		lines = 120
	}
	if lines > 500 {
		lines = 500
	}
	logPath := taskLogPath(id)
	content, err := tailFile(logPath, lines)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LogResult{Source: logPath, Content: "暂无运行日志。点击「立即运行」或在 cron 触发后，输出会写入这里。"}, nil
		}
		return LogResult{}, fmt.Errorf("读取任务日志失败：%v", err)
	}
	if strings.TrimSpace(content) == "" {
		return LogResult{Source: logPath, Content: "任务日志目前为空。"}, nil
	}
	return trimLog(logPath, content), nil
}

// TaskLogPath 返回任务日志文件路径。
func TaskLogPath(id string) string {
	return taskLogPath(id)
}

// SortTasksByCreated 按创建时间倒序排列，便于展示最新任务。
func SortTasksByCreated(list []CronTask) {
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].CreatedAt > list[j].CreatedAt
	})
}
