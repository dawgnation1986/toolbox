package sysd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	UnitName = "toolbox.service"
	UnitPath = "/etc/systemd/system/" + UnitName
)

func Available() bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	st, err := os.Stat("/run/systemd/system")
	return err == nil && st.IsDir()
}

func run(args ...string) (string, error) {
	cmd := exec.Command("systemctl", args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func WriteUnit(exePath, configPath string) error {
	unit := fmt.Sprintf(`[Unit]
Description=Miyuku Toolbox Web Panel
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=TOOLBOX_CONFIG=%s
ExecStart=%s serve
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
`, configPath, exePath)
	if err := os.MkdirAll("/etc/systemd/system", 0o755); err != nil {
		return err
	}
	return os.WriteFile(UnitPath, []byte(unit), 0o644)
}

func WriterExists() bool {
	_, err := os.Stat(UnitPath)
	return err == nil
}

func DaemonReload() error {
	if out, err := run("daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload 失败: %s %v", out, err)
	}
	return nil
}

func Enable() error {
	if out, err := run("enable", UnitName); err != nil {
		return fmt.Errorf("systemctl enable 失败: %s %v", out, err)
	}
	return nil
}

func EnableNow() error {
	if out, err := run("enable", "--now", UnitName); err != nil {
		return fmt.Errorf("systemctl enable --now 失败: %s %v", out, err)
	}
	return nil
}

func Restart() error {
	if out, err := run("restart", UnitName); err != nil {
		return fmt.Errorf("systemctl restart 失败: %s %v", out, err)
	}
	return nil
}

func DisableNow() error {
	if out, err := run("disable", "--now", UnitName); err != nil {
		if !WriterExists() {
			return nil
		}
		return fmt.Errorf("systemctl disable --now 失败: %s %v", out, err)
	}
	return nil
}

func IsActive() bool {
	out, err := run("is-active", UnitName)
	return err == nil && strings.TrimSpace(out) == "active"
}

func StatusText() string {
	out, err := run("is-active", UnitName)
	if out == "" {
		if err != nil {
			return "未运行"
		}
		return "未知"
	}
	if strings.TrimSpace(out) == "active" {
		return "运行中"
	}
	return strings.TrimSpace(out)
}
