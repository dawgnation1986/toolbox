package ops

import (
	"os"
	"strings"
	"time"
)

type LogResult struct {
	Source    string `json:"source"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

// SystemLogs 返回最近的系统错误日志（journalctl 优先，其次 /var/log/syslog 或 messages）。
func SystemLogs(lines int) LogResult {
	if lines <= 0 {
		lines = 80
	}
	if lines > 400 {
		lines = 400
	}
	if commandExists("journalctl") && systemdRunning() {
		out, err := runTimeout(8*time.Second, "journalctl", "-p", "err", "-n", itoa(lines), "--no-pager", "-q")
		if err == nil && strings.TrimSpace(out) != "" {
			return trimLog("journalctl -p err", out)
		}
		if err == nil {
			return LogResult{Source: "journalctl -p err", Content: "（最近没有 error 及以上级别的日志）"}
		}
	}
	for _, path := range []string{"/var/log/syslog", "/var/log/messages"} {
		if content, err := tailFile(path, lines*3); err == nil && strings.TrimSpace(content) != "" {
			var filtered []string
			for _, line := range strings.Split(content, "\n") {
				low := strings.ToLower(line)
				if strings.Contains(low, "error") || strings.Contains(low, "fail") || strings.Contains(low, "fatal") || strings.Contains(low, "crit") {
					filtered = append(filtered, line)
				}
			}
			if len(filtered) > 0 {
				if len(filtered) > lines {
					filtered = filtered[len(filtered)-lines:]
				}
				return trimLog(path+"（错误关键字）", strings.Join(filtered, "\n"))
			}
		}
	}
	for _, path := range []string{"/var/log/syslog", "/var/log/messages"} {
		if content, err := tailFile(path, lines); err == nil && strings.TrimSpace(content) != "" {
			return trimLog(path, content)
		}
	}
	return LogResult{Source: "无", Content: "未找到可用的系统日志（既没有 systemd journal，也没有 /var/log/syslog 或 /var/log/messages）。"}
}

func tailFile(path string, lines int) (string, error) {
	if lines <= 0 {
		lines = 40
	}
	const maxRead = int64(256 * 1024)
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	offset := int64(0)
	if size > maxRead {
		offset = size - maxRead
	}
	buf := make([]byte, size-offset)
	n, err := f.ReadAt(buf, offset)
	if err != nil && n == 0 {
		return "", err
	}
	text := string(buf[:n])
	parts := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n"), nil
}

func trimLog(source, content string) LogResult {
	const maxLen = 60 * 1024
	truncated := false
	if len(content) > maxLen {
		content = content[:maxLen]
		truncated = true
	}
	return LogResult{Source: source, Content: strings.TrimSpace(content), Truncated: truncated}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
