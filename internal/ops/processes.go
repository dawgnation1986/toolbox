package ops

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var processLogPath = "/var/log/toolbox/processes.log"

// managedProcs 记录通过面板启动的进程 PID 与启动时间，结束这些进程时连同其子进程组一起终止。
var managedProcs sync.Map

type StartProcessResult struct {
	OK        bool   `json:"ok"`
	PID       int    `json:"pid"`
	Name      string `json:"name,omitempty"`
	Command   string `json:"command"`
	Workdir   string `json:"workdir"`
	LogPath   string `json:"log_path"`
	StartedAt string `json:"started_at"`
	Alive     bool   `json:"alive"`
	Message   string `json:"message"`
}

type KillProcessResult struct {
	OK      bool   `json:"ok"`
	PID     int    `json:"pid"`
	Name    string `json:"name,omitempty"`
	Signal  string `json:"signal"`
	Message string `json:"message"`
}

func ProcessName(pid int) string {
	if pid <= 0 {
		return ""
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func procStartTime(pid int) string {
	if pid <= 0 {
		return ""
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	s := string(b)
	i := strings.LastIndex(s, ") ")
	if i < 0 {
		return ""
	}
	fields := strings.Fields(s[i+2:])
	if len(fields) <= 19 {
		return ""
	}
	return fields[19]
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	s := string(b)
	if i := strings.LastIndex(s, ") "); i >= 0 && i+2 < len(s) {
		state := s[i+2]
		if state == 'Z' || state == 'X' {
			return false
		}
	}
	return syscall.Kill(pid, 0) == nil
}

// KillProcess 向指定进程发送 SIGTERM 或 SIGKILL，并禁止结束 init 与面板自身。
func KillProcess(pid int, signal string) (KillProcessResult, error) {
	var sig syscall.Signal
	sigName := ""
	switch strings.ToUpper(strings.TrimSpace(signal)) {
	case "", "TERM", "SIGTERM":
		sig = syscall.SIGTERM
		sigName = "SIGTERM"
	case "KILL", "SIGKILL":
		sig = syscall.SIGKILL
		sigName = "SIGKILL"
	default:
		return KillProcessResult{}, errors.New("仅支持 SIGTERM（正常结束）或 SIGKILL（强制结束）")
	}
	if pid <= 0 {
		return KillProcessResult{}, errors.New("PID 必须是正整数")
	}
	if pid == 1 {
		return KillProcessResult{}, errors.New("PID 1 是系统 init，禁止结束")
	}
	if pid == os.Getpid() {
		return KillProcessResult{}, errors.New("不能结束面板服务自身，如需重启请使用 systemctl restart toolbox")
	}
	name := ProcessName(pid)
	groupKill := false
	if v, ok := managedProcs.Load(pid); ok {
		stored, _ := v.(string)
		current := procStartTime(pid)
		if stored == "" || current == "" || stored == current {
			if err := syscall.Kill(-pid, sig); err == nil {
				groupKill = true
				managedProcs.Delete(pid)
			} else if !errors.Is(err, syscall.ESRCH) {
				if errors.Is(err, syscall.EPERM) {
					return KillProcessResult{}, fmt.Errorf("没有权限结束进程 PID %d", pid)
				}
				return KillProcessResult{}, fmt.Errorf("结束进程失败：%v", err)
			}
		} else {
			managedProcs.Delete(pid)
		}
	}
	if !groupKill {
		if err := syscall.Kill(pid, sig); err != nil {
			switch {
			case errors.Is(err, syscall.ESRCH):
				return KillProcessResult{}, fmt.Errorf("进程 PID %d 不存在或已经结束", pid)
			case errors.Is(err, syscall.EPERM):
				return KillProcessResult{}, fmt.Errorf("没有权限结束进程 PID %d", pid)
			default:
				return KillProcessResult{}, fmt.Errorf("结束进程失败：%v", err)
			}
		}
		managedProcs.Delete(pid)
	}
	label := name
	if label == "" {
		label = "进程"
	}
	msg := fmt.Sprintf("已向 %s (PID %d) 发送 %s", label, pid, sigName)
	if groupKill {
		msg = fmt.Sprintf("已向 %s 进程组 (PID %d) 发送 %s，子进程一并结束", label, pid, sigName)
	}
	return KillProcessResult{
		OK:      true,
		PID:     pid,
		Name:    name,
		Signal:  sigName,
		Message: msg,
	}, nil
}

// StartProcess 通过 /bin/sh 以脱离终端的方式后台启动命令，输出追加到启动日志。
func StartProcess(command, workdir string) (StartProcessResult, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return StartProcessResult{}, errors.New("请输入要启动的命令")
	}
	if strings.ContainsRune(command, 0) {
		return StartProcessResult{}, errors.New("启动命令包含非法字符")
	}
	if len(command) > 4096 {
		return StartProcessResult{}, errors.New("启动命令过长（最多 4096 字节）")
	}
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		if st, err := os.Stat("/root"); err == nil && st.IsDir() {
			workdir = "/root"
		} else {
			workdir = "/"
		}
	}
	if !filepath.IsAbs(workdir) {
		return StartProcessResult{}, errors.New("工作目录必须是绝对路径，例如 /root 或 /www/wwwroot")
	}
	absDir, err := filepath.Abs(filepath.Clean(workdir))
	if err != nil {
		return StartProcessResult{}, errors.New("工作目录格式不正确")
	}
	st, err := os.Stat(absDir)
	if err != nil {
		return StartProcessResult{}, fmt.Errorf("工作目录不存在：%s", absDir)
	}
	if !st.IsDir() {
		return StartProcessResult{}, fmt.Errorf("工作目录不是目录：%s", absDir)
	}

	logPath := processLogPath
	if err := os.MkdirAll(filepath.Dir(logPath), 0700); err != nil {
		return StartProcessResult{}, fmt.Errorf("无法创建启动日志目录：%v", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return StartProcessResult{}, fmt.Errorf("无法写入启动日志：%v", err)
	}
	started := time.Now()
	_, writeErr := fmt.Fprintf(logFile, "\n[%s] $ %s  (cwd: %s)\n", started.Format("2006-01-02 15:04:05"), command, absDir)
	closeErr := logFile.Close()
	if writeErr != nil || closeErr != nil {
		return StartProcessResult{}, errors.New("写入启动日志失败")
	}

	launcher := "nohup"
	if _, err := exec.LookPath("setsid"); err == nil {
		launcher = "setsid"
	}
	wrapper := "cd \"$TB_WORKDIR\" || exit 97\n" +
		launcher + " /bin/sh -c \"$TB_CMD\" >>\"$TB_LOG\" 2>&1 </dev/null &\n" +
		"echo $!"
	cmd := exec.Command("/bin/sh", "-c", wrapper)
	cmd.Env = append(os.Environ(),
		"TB_CMD="+command,
		"TB_WORKDIR="+absDir,
		"TB_LOG="+logPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return StartProcessResult{}, fmt.Errorf("启动进程失败：%v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 1 {
		return StartProcessResult{}, fmt.Errorf("启动进程失败：未获取到有效 PID")
	}

	managedProcs.Store(pid, procStartTime(pid))
	time.Sleep(70 * time.Millisecond)
	alive := processAlive(pid)
	name := ProcessName(pid)
	if !alive {
		name = ""
	}
	msg := fmt.Sprintf("已启动进程 PID %d，日志：%s", pid, logPath)
	if !alive {
		msg = fmt.Sprintf("命令已提交（PID %d），但进程已快速退出，请查看启动日志", pid)
	}
	return StartProcessResult{
		OK:        true,
		PID:       pid,
		Name:      name,
		Command:   command,
		Workdir:   absDir,
		LogPath:   logPath,
		StartedAt: started.Format(time.RFC3339),
		Alive:     alive,
		Message:   msg,
	}, nil
}

// ProcessLogs 返回手动启动进程日志的最近内容。
func ProcessLogs(lines int) LogResult {
	if lines <= 0 {
		lines = 120
	}
	if lines > 400 {
		lines = 400
	}
	content, err := tailFile(processLogPath, lines)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LogResult{Source: processLogPath, Content: "暂无手动启动日志。通过「启动进程」运行的命令，其输出会写入这里。"}
		}
		return LogResult{Source: processLogPath, Content: "读取启动日志失败：" + err.Error()}
	}
	if strings.TrimSpace(content) == "" {
		return LogResult{Source: processLogPath, Content: "启动日志目前为空。"}
	}
	return trimLog(processLogPath, content)
}
