package ops

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/dawgnation1986/toolbox/internal/system"
)

type Issue struct {
	Level  string `json:"level"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type CheckupStats struct {
	CPUPercent     float64 `json:"cpu_percent"`
	Cores          int     `json:"cores"`
	Load1          float64 `json:"load1"`
	MemPercent     float64 `json:"mem_percent"`
	SwapPercent    float64 `json:"swap_percent"`
	MaxDiskPercent float64 `json:"max_disk_percent"`
	MaxDiskMount   string  `json:"max_disk_mount"`
	ListeningPorts int     `json:"listening_ports"`
	FailedServices int     `json:"failed_services"`
	Uptime         float64 `json:"uptime_seconds"`
}

type CheckupReport struct {
	Time     string       `json:"time"`
	Hostname string       `json:"hostname"`
	OS       string       `json:"os"`
	Kernel   string       `json:"kernel"`
	Score    int          `json:"score"`
	Grade    string       `json:"grade"`
	Summary  string       `json:"summary"`
	Stats    CheckupStats `json:"stats"`
	Issues   []Issue      `json:"issues"`
}

func runTimeout(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func systemdRunning() bool {
	st, err := os.Stat("/run/systemd/system")
	return err == nil && st.IsDir() && commandExists("systemctl")
}

func cpuSample() (total, idle uint64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)[1:]
		var vals []uint64
		for _, f := range fields {
			v, _ := strconv.ParseUint(f, 10, 64)
			vals = append(vals, v)
		}
		for i, v := range vals {
			total += v
			if i == 3 || i == 4 {
				idle += v
			}
		}
		break
	}
	return total, idle
}

func cpuUsagePercent() float64 {
	t1, i1 := cpuSample()
	time.Sleep(200 * time.Millisecond)
	t2, i2 := cpuSample()
	if t2 <= t1 || i2 < i1 {
		return 0
	}
	dt := float64(t2 - t1)
	di := float64(i2 - i1)
	p := (1 - di/dt) * 100
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return p
}

func failedServiceNames() []string {
	if !systemdRunning() {
		return nil
	}
	out, err := runTimeout(5*time.Second, "systemctl", "list-units", "--state=failed", "--type=service", "--no-legend", "--plain", "--no-pager")
	if err != nil {
		return nil
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimLeft(line, "●* "))
		if len(fields) > 0 && strings.HasSuffix(fields[0], ".service") {
			names = append(names, fields[0])
		}
	}
	return names
}

// Checkup 生成服务器巡检报告与评分。
func Checkup() CheckupReport {
	ov := system.Collect()
	failed := failedServiceNames()
	ports := system.ListeningPorts()
	report := CheckupReport{
		Time:     time.Now().Format("2006-01-02 15:04:05"),
		Hostname: ov.Hostname,
		OS:       ov.OS,
		Kernel:   ov.Kernel,
	}
	st := CheckupStats{
		CPUPercent:     round1(cpuUsagePercent()),
		Cores:          ov.CPU.Cores,
		Load1:          ov.CPU.Load1,
		MemPercent:     ov.Memory.Percent,
		ListeningPorts: len(ports),
		FailedServices: len(failed),
		Uptime:         ov.Uptime,
	}
	if ov.Memory.SwapTotal > 0 {
		st.SwapPercent = round1(float64(ov.Memory.SwapUsed) / float64(ov.Memory.SwapTotal) * 100)
	}
	for _, d := range ov.Disks {
		if d.Percent > st.MaxDiskPercent {
			st.MaxDiskPercent = d.Percent
			st.MaxDiskMount = d.Mount
		}
	}

	score := 100
	add := func(level, title, detail string, penalty int) {
		report.Issues = append(report.Issues, Issue{Level: level, Title: title, Detail: detail})
		score -= penalty
	}

	switch {
	case st.MemPercent >= 90:
		add("error", "内存接近耗尽", fmt.Sprintf("内存使用率 %.1f%%，可能导致服务被 OOM 终止，建议排查高占用进程或升级内存。", st.MemPercent), 25)
	case st.MemPercent >= 80:
		add("warn", "内存使用率偏高", fmt.Sprintf("内存使用率 %.1f%%，建议检查是否有异常进程。", st.MemPercent), 12)
	}
	switch {
	case st.MaxDiskPercent >= 90:
		add("error", "磁盘空间不足", fmt.Sprintf("挂载点 %s 已使用 %.1f%%，请尽快清理日志或扩容。", st.MaxDiskMount, st.MaxDiskPercent), 25)
	case st.MaxDiskPercent >= 80:
		add("warn", "磁盘使用率偏高", fmt.Sprintf("挂载点 %s 已使用 %.1f%%，建议提前清理。", st.MaxDiskMount, st.MaxDiskPercent), 12)
	}
	if st.SwapPercent >= 95 {
		add("error", "Swap 使用率过高", fmt.Sprintf("Swap 已使用 %.1f%%，系统内存压力较大。", st.SwapPercent), 10)
	} else if st.SwapPercent >= 80 {
		add("warn", "Swap 使用率偏高", fmt.Sprintf("Swap 已使用 %.1f%%。", st.SwapPercent), 5)
	}
	if st.CPUPercent >= 95 {
		add("warn", "CPU 使用率很高", fmt.Sprintf("当前 CPU 使用率 %.1f%%，请检查高占用进程。", st.CPUPercent), 10)
	} else if st.CPUPercent >= 85 {
		add("info", "CPU 使用率偏高", fmt.Sprintf("当前 CPU 使用率 %.1f%%。", st.CPUPercent), 4)
	}
	if st.Cores > 0 {
		switch {
		case st.Load1 > float64(st.Cores)*3:
			add("error", "系统负载过高", fmt.Sprintf("1 分钟负载 %.2f，超过 %d 核的 3 倍。", st.Load1, st.Cores), 15)
		case st.Load1 > float64(st.Cores)*2:
			add("warn", "系统负载偏高", fmt.Sprintf("1 分钟负载 %.2f，高于 %d 核。", st.Load1, st.Cores), 8)
		}
	}
	if len(failed) > 0 {
		penalty := len(failed) * 5
		if penalty > 20 {
			penalty = 20
		}
		add("warn", "存在失败的系统服务", fmt.Sprintf("systemd 失败服务：%s", strings.Join(failed, "、")), penalty)
	}
	if score < 0 {
		score = 0
	}
	report.Score = score
	switch {
	case score >= 90:
		report.Grade = "优秀"
	case score >= 75:
		report.Grade = "良好"
	case score >= 60:
		report.Grade = "一般"
	default:
		report.Grade = "需处理"
	}
	if len(report.Issues) == 0 {
		report.Issues = append(report.Issues, Issue{Level: "ok", Title: "未发现明显异常", Detail: "CPU、内存、磁盘、负载和关键服务检查均正常。"})
		report.Summary = fmt.Sprintf("系统评分 %d 分（%s），未发现明显异常。", score, report.Grade)
	} else {
		report.Summary = fmt.Sprintf("系统评分 %d 分（%s），发现 %d 项需要关注的问题。", score, report.Grade, len(report.Issues))
	}
	report.Stats = st
	return report
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
