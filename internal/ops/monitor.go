package ops

import (
	"bufio"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type MonitorMemory struct {
	Total     uint64  `json:"total"`
	Used      uint64  `json:"used"`
	Available uint64  `json:"available"`
	Percent   float64 `json:"percent"`
}

type MonitorSwap struct {
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	Percent float64 `json:"percent"`
}

type MonitorNet struct {
	RxBytes uint64  `json:"rx_bytes"`
	TxBytes uint64  `json:"tx_bytes"`
	RxRate  float64 `json:"rx_rate"`
	TxRate  float64 `json:"tx_rate"`
}

type MonitorDisk struct {
	Mount   string  `json:"mount"`
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	Free    uint64  `json:"free"`
	Percent float64 `json:"percent"`
}

type MonitorSnapshot struct {
	Time       string        `json:"time"`
	Timestamp  int64         `json:"timestamp"`
	Hostname   string        `json:"hostname"`
	Uptime     float64       `json:"uptime_seconds"`
	CPUPercent float64       `json:"cpu_percent"`
	Cores      int           `json:"cores"`
	Load1      float64       `json:"load1"`
	Load5      float64       `json:"load5"`
	Load15     float64       `json:"load15"`
	Memory     MonitorMemory `json:"memory"`
	Swap       MonitorSwap   `json:"swap"`
	Net        MonitorNet    `json:"net"`
	Disk       MonitorDisk   `json:"disk"`
}

var (
	monitorMu   sync.Mutex
	monitorPrev *monitorRaw
	monitorLast *MonitorSnapshot
)

type monitorRaw struct {
	at    time.Time
	total uint64
	idle  uint64
	rx    uint64
	tx    uint64
}

func readProcNetDev() (rx, tx uint64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if first {
			first = false
			continue
		}
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		if name == "lo" {
			continue
		}
		fields := strings.Fields(line[idx+1:])
		if len(fields) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(fields[0], 10, 64)
		t, _ := strconv.ParseUint(fields[8], 10, 64)
		rx += r
		tx += t
	}
	return rx, tx
}

func readMemInfo() map[string]uint64 {
	vals := map[string]uint64{}
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return vals
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		vals[strings.TrimSuffix(fields[0], ":")] = v * 1024
	}
	return vals
}

func readLoadAvg() (load1, load5, load15 float64) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	fields := strings.Fields(string(b))
	if len(fields) >= 3 {
		load1, _ = strconv.ParseFloat(fields[0], 64)
		load5, _ = strconv.ParseFloat(fields[1], 64)
		load15, _ = strconv.ParseFloat(fields[2], 64)
	}
	return
}

func readUptime() float64 {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fields[0], 64)
	return v
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// MonitorSample 采集一次实时监控指标；内部保留上次采样用于计算 CPU 与网卡速率。
func MonitorSample() MonitorSnapshot {
	monitorMu.Lock()
	defer monitorMu.Unlock()

	now := time.Now()
	if monitorPrev != nil && monitorLast != nil && now.Sub(monitorPrev.at) < 250*time.Millisecond {
		return *monitorLast
	}

	total, idle := cpuSample()
	rx, tx := readProcNetDev()
	if monitorPrev == nil {
		time.Sleep(120 * time.Millisecond)
		now = time.Now()
		total, idle = cpuSample()
		rx, tx = readProcNetDev()
	}

	prev := monitorPrev
	if prev == nil {
		prev = &monitorRaw{at: now.Add(-120 * time.Millisecond), total: total, idle: idle, rx: rx, tx: tx}
	}
	dt := now.Sub(prev.at).Seconds()
	if dt <= 0 {
		dt = 0.001
	}

	cpuPct := 0.0
	if total > prev.total {
		dTotal := float64(total - prev.total)
		dIdle := float64(0)
		if idle >= prev.idle {
			dIdle = float64(idle - prev.idle)
		}
		cpuPct = clampPct((1 - dIdle/dTotal) * 100)
	}
	rxRate, txRate := 0.0, 0.0
	if rx >= prev.rx {
		rxRate = float64(rx-prev.rx) / dt
	}
	if tx >= prev.tx {
		txRate = float64(tx-prev.tx) / dt
	}

	vals := readMemInfo()
	memTotal := vals["MemTotal"]
	memAvail := vals["MemAvailable"]
	if memAvail == 0 {
		memAvail = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
	}
	memUsed := uint64(0)
	if memTotal > memAvail {
		memUsed = memTotal - memAvail
	}
	memPct := 0.0
	if memTotal > 0 {
		memPct = clampPct(float64(memUsed) / float64(memTotal) * 100)
	}
	swapTotal := vals["SwapTotal"]
	swapUsed := uint64(0)
	if swapTotal > vals["SwapFree"] {
		swapUsed = swapTotal - vals["SwapFree"]
	}
	swapPct := 0.0
	if swapTotal > 0 {
		swapPct = clampPct(float64(swapUsed) / float64(swapTotal) * 100)
	}

	disk := MonitorDisk{Mount: "/"}
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil {
		bsize := uint64(st.Bsize)
		totalB := st.Blocks * bsize
		freeB := st.Bfree * bsize
		if freeB > totalB {
			freeB = totalB
		}
		usedB := totalB - freeB
		disk.Total = totalB
		disk.Free = freeB
		disk.Used = usedB
		if totalB > 0 {
			disk.Percent = clampPct(float64(usedB) / float64(totalB) * 100)
		}
	}

	host, _ := os.Hostname()
	load1, load5, load15 := readLoadAvg()
	snap := MonitorSnapshot{
		Time:       now.Format("2006-01-02 15:04:05"),
		Timestamp:  now.Unix(),
		Hostname:   host,
		Uptime:     readUptime(),
		CPUPercent: round2(cpuPct),
		Cores:      runtime.NumCPU(),
		Load1:      round2(load1),
		Load5:      round2(load5),
		Load15:     round2(load15),
		Memory: MonitorMemory{
			Total: memTotal, Used: memUsed, Available: memAvail, Percent: round2(memPct),
		},
		Swap: MonitorSwap{Total: swapTotal, Used: swapUsed, Percent: round2(swapPct)},
		Net:  MonitorNet{RxBytes: rx, TxBytes: tx, RxRate: round2(rxRate), TxRate: round2(txRate)},
		Disk: disk,
	}
	monitorPrev = &monitorRaw{at: now, total: total, idle: idle, rx: rx, tx: tx}
	monitorLast = &snap
	return snap
}
