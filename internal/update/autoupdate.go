package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	autoServicePath = "/etc/systemd/system/toolbox-update.service"
	autoTimerPath   = "/etc/systemd/system/toolbox-update.timer"
)

type AutoStatus struct {
	Supported   bool   `json:"supported"`
	Enabled     bool   `json:"enabled"`
	TimerActive bool   `json:"timer_active"`
	ServicePath string `json:"service_path"`
	TimerPath   string `json:"timer_path"`
	NextRun     string `json:"next_run,omitempty"`
	Message     string `json:"message,omitempty"`
}

func execCommand(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}

func execCommandOutput(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

// AutoUpdateSupported 判断是否支持 systemd 定时自动更新。
func AutoUpdateSupported() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemctl")
	return err == nil
}

// AutoUpdateStatus 查询自动更新定时器状态。
func AutoUpdateStatus() AutoStatus {
	st := AutoStatus{
		Supported:   AutoUpdateSupported(),
		ServicePath: autoServicePath,
		TimerPath:   autoTimerPath,
	}
	if _, err := os.Stat(autoTimerPath); err == nil {
		st.Enabled = true
	}
	if !st.Supported {
		st.Message = "当前系统未使用 systemd，无法创建自动更新定时器；可手动执行 toolbox update 检查并更新。"
		return st
	}
	if st.Enabled {
		if _, err := execCommandOutput("systemctl", "is-active", "toolbox-update.timer"); err == nil {
			st.TimerActive = true
		}
		if out, err := execCommandOutput("systemctl", "list-timers", "toolbox-update.timer", "--no-pager", "--no-legend"); err == nil {
			fields := strings.Fields(out)
			if len(fields) >= 3 {
				st.NextRun = fields[0] + " " + fields[1] + " " + fields[2]
			}
		}
		if !st.TimerActive {
			st.Message = "已创建定时器文件，但定时器未激活，可执行 systemctl enable --now toolbox-update.timer"
		} else if st.NextRun != "" {
			st.Message = "自动更新已开启，每天检查一次 GitHub Release，有新版本时自动替换并重启服务。下次检查：" + st.NextRun
		}
	} else {
		st.Message = "自动更新未开启；开启后每天自动检查 GitHub Release 并更新到最新版本。"
	}
	return st
}

// EnableAutoUpdate 写入并启用 systemd timer，每天执行 `toolbox update --auto`。
func EnableAutoUpdate(binary string) error {
	if !AutoUpdateSupported() {
		return errors.New("当前系统未使用 systemd，无法开启自动更新定时器")
	}
	if strings.TrimSpace(binary) == "" || !strings.HasPrefix(binary, "/") {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if resolved, err := evalSymlinks(exe); err == nil {
			exe = resolved
		}
		binary = exe
	}
	service := fmt.Sprintf(`[Unit]
Description=Miyuku Toolbox auto update
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=%s update --auto
`, binary)
	timer := `[Unit]
Description=Daily Miyuku Toolbox update check

[Timer]
OnCalendar=daily
RandomizedDelaySec=1h
Persistent=true

[Install]
WantedBy=timers.target
`
	if err := os.WriteFile(autoServicePath, []byte(service), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", autoServicePath, err)
	}
	if err := os.WriteFile(autoTimerPath, []byte(timer), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", autoTimerPath, err)
	}
	if out, err := execCommandOutput("systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload 失败：%s", strings.TrimSpace(out+" "+err.Error()))
	}
	if out, err := execCommandOutput("systemctl", "enable", "--now", "toolbox-update.timer"); err != nil {
		return fmt.Errorf("启用自动更新定时器失败：%s", strings.TrimSpace(out+" "+err.Error()))
	}
	return nil
}

// DisableAutoUpdate 停用并删除自动更新定时器。
func DisableAutoUpdate() error {
	if !AutoUpdateSupported() {
		return errors.New("当前系统未使用 systemd")
	}
	_, _ = execCommandOutput("systemctl", "disable", "--now", "toolbox-update.timer")
	if err := os.Remove(autoTimerPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(autoServicePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if out, err := execCommandOutput("systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload 失败：%s", strings.TrimSpace(out+" "+err.Error()))
	}
	return nil
}

func evalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
