package system

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type CPUInfo struct {
	Model        string  `json:"model"`
	Cores        int     `json:"cores"`
	Load1        float64 `json:"load1"`
	Load5        float64 `json:"load5"`
	Load15       float64 `json:"load15"`
	UsagePercent float64 `json:"usage_percent"`
}

type MemoryInfo struct {
	Total     uint64  `json:"total"`
	Used      uint64  `json:"used"`
	Available uint64  `json:"available"`
	SwapTotal uint64  `json:"swap_total"`
	SwapUsed  uint64  `json:"swap_used"`
	Percent   float64 `json:"percent"`
}

type DiskInfo struct {
	Device  string  `json:"device"`
	Mount   string  `json:"mount"`
	FSType  string  `json:"fstype"`
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	Free    uint64  `json:"free"`
	Percent float64 `json:"percent"`
}

type InterfaceInfo struct {
	Name  string   `json:"name"`
	MAC   string   `json:"mac"`
	MTU   int      `json:"mtu"`
	Up    bool     `json:"up"`
	Addrs []string `json:"addrs"`
}

type Overview struct {
	Hostname    string          `json:"hostname"`
	OS          string          `json:"os"`
	Kernel      string          `json:"kernel"`
	Arch        string          `json:"arch"`
	Uptime      float64         `json:"uptime_seconds"`
	BootTime    int64           `json:"boot_time"`
	CPU         CPUInfo         `json:"cpu"`
	Memory      MemoryInfo      `json:"memory"`
	Disks       []DiskInfo      `json:"disks"`
	IPs         []string        `json:"ips"`
	Interfaces  []InterfaceInfo `json:"interfaces"`
	Nameservers []string        `json:"nameservers"`
}

type PortInfo struct {
	Proto   string `json:"proto"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
	Process string `json:"process"`
}

type ProcessInfo struct {
	PID        int     `json:"pid"`
	Name       string  `json:"name"`
	User       string  `json:"user"`
	State      string  `json:"state"`
	CPUPercent float64 `json:"cpu_percent"`
	RSS        uint64  `json:"rss"`
}

func Collect() Overview {
	host, _ := os.Hostname()
	up, _ := uptime()
	ov := Overview{
		Hostname:    host,
		OS:          osPrettyName(),
		Kernel:      kernelRelease(),
		Arch:        runtime.GOARCH,
		Uptime:      up,
		BootTime:    time.Now().Unix() - int64(up),
		CPU:         cpuInfo(),
		Memory:      memoryInfo(),
		Disks:       disks(),
		IPs:         localIPs(),
		Interfaces:  interfaces(),
		Nameservers: nameservers(),
	}
	return ov
}

func osPrettyName() string {
	f, err := os.Open("/etc/os-release")
	if err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
			}
		}
	}
	return kernelRelease()
}

func kernelRelease() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return runtime.GOOS
	}
	b := make([]byte, 0, len(u.Release))
	for _, c := range u.Release {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b)
}

func uptime() (float64, error) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0, fmt.Errorf("empty uptime")
	}
	return strconv.ParseFloat(fields[0], 64)
}

func cpuModel() string {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return runtime.GOARCH
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Hardware") || strings.HasPrefix(line, "Processor") {
			if _, v, ok := strings.Cut(line, ":"); ok {
				v = strings.TrimSpace(v)
				if v != "" {
					return v
				}
			}
		}
	}
	return runtime.GOARCH
}

func cpuTimes() (total, idle uint64, err error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0, fmt.Errorf("empty /proc/stat")
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, fmt.Errorf("unexpected /proc/stat")
	}
	vals := make([]uint64, 0, 8)
	for _, s := range fields[1:] {
		v, _ := strconv.ParseUint(s, 10, 64)
		vals = append(vals, v)
	}
	for i, v := range vals {
		if i < 8 {
			total += v
		}
		if i == 3 || i == 4 {
			idle += v
		}
	}
	return total, idle, nil
}

func cpuInfo() CPUInfo {
	info := CPUInfo{Model: cpuModel(), Cores: runtime.NumCPU()}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) >= 3 {
			info.Load1, _ = strconv.ParseFloat(fields[0], 64)
			info.Load5, _ = strconv.ParseFloat(fields[1], 64)
			info.Load15, _ = strconv.ParseFloat(fields[2], 64)
		}
	}
	t1, i1, err1 := cpuTimes()
	if err1 == nil {
		time.Sleep(120 * time.Millisecond)
		t2, i2, err2 := cpuTimes()
		if err2 == nil && t2 > t1 {
			dt := float64(t2 - t1)
			di := float64(i2 - i1)
			usage := (dt - di) / dt * 100
			if usage < 0 {
				usage = 0
			} else if usage > 100 {
				usage = 100
			}
			info.UsagePercent = round1(usage)
		}
	}
	return info
}

func memoryInfo() MemoryInfo {
	vals := map[string]uint64{}
	f, err := os.Open("/proc/meminfo")
	if err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) >= 2 {
				v, _ := strconv.ParseUint(fields[1], 10, 64)
				vals[strings.TrimSuffix(fields[0], ":")] = v * 1024
			}
		}
	}
	total := vals["MemTotal"]
	avail := vals["MemAvailable"]
	if avail == 0 {
		avail = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
	}
	used := uint64(0)
	if total > avail {
		used = total - avail
	}
	swapTotal := vals["SwapTotal"]
	swapUsed := uint64(0)
	if swapTotal > vals["SwapFree"] {
		swapUsed = swapTotal - vals["SwapFree"]
	}
	pct := 0.0
	if total > 0 {
		pct = float64(used) / float64(total) * 100
	}
	return MemoryInfo{
		Total: total, Used: used, Available: avail,
		SwapTotal: swapTotal, SwapUsed: swapUsed, Percent: round1(pct),
	}
}

func realFS(t string) bool {
	switch t {
	case "ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "f2fs", "vfat", "ntfs", "ntfs3", "exfat":
		return true
	}
	return false
}

func unescapeMount(s string) string {
	r := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return r.Replace(s)
}

func disks() []DiskInfo {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return []DiskInfo{}
	}
	defer f.Close()
	seenDev := map[string]bool{}
	out := make([]DiskInfo, 0, 6)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		dev := unescapeMount(fields[0])
		mount := unescapeMount(fields[1])
		fsType := fields[2]
		if fsType == "overlay" && mount != "/" {
			continue
		}
		if !realFS(fsType) && mount != "/" {
			continue
		}
		if strings.HasPrefix(mount, "/snap/") || strings.Contains(mount, "/docker/") || strings.Contains(mount, "/containers/") {
			continue
		}
		if seenDev[dev] {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(mount, &st); err != nil {
			continue
		}
		bsize := uint64(st.Bsize)
		total := st.Blocks * bsize
		free := st.Bfree * bsize
		if total == 0 {
			continue
		}
		if free > total {
			free = total
		}
		used := total - free
		seenDev[dev] = true
		out = append(out, DiskInfo{
			Device: dev, Mount: mount, FSType: fsType,
			Total: total, Used: used, Free: free,
			Percent: round1(float64(used) / float64(total) * 100),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Mount == "/" {
			return true
		}
		if out[j].Mount == "/" {
			return false
		}
		return out[i].Mount < out[j].Mount
	})
	return out
}

func interfaces() []InterfaceInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []InterfaceInfo{}
	}
	out := make([]InterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		if iface.Name == "lo" {
			continue
		}
		addrs, _ := iface.Addrs()
		clean := make([]string, 0, len(addrs))
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ipn.IP.IsLinkLocalUnicast() {
					continue
				}
			}
			clean = append(clean, a.String())
		}
		out = append(out, InterfaceInfo{
			Name:  iface.Name,
			MAC:   iface.HardwareAddr.String(),
			MTU:   iface.MTU,
			Up:    iface.Flags&net.FlagUp != 0,
			Addrs: clean,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func localIPs() []string {
	v4 := []string{}
	v6 := []string{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return []string{}
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			continue
		}
		if ip.To4() != nil {
			v4 = append(v4, ip.String())
		} else {
			v6 = append(v6, ip.String())
		}
	}
	sort.Strings(v4)
	sort.Strings(v6)
	return append(v4, v6...)
}

func nameservers() []string {
	f, err := os.Open("/etc/resolv.conf")
	if err != nil {
		return []string{}
	}
	defer f.Close()
	out := []string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "nameserver" && !contains(out, fields[1]) {
			out = append(out, fields[1])
		}
	}
	return out
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func ListeningPorts() []PortInfo {
	inodes := map[uint64]bool{}
	type raw struct {
		proto string
		addr  string
		port  int
		inode uint64
	}
	raws := []raw{}
	for _, name := range []string{"tcp", "tcp6"} {
		f, err := os.Open("/proc/net/" + name)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		first := true
		for sc.Scan() {
			if first {
				first = false
				continue
			}
			fields := strings.Fields(sc.Text())
			if len(fields) < 10 || fields[3] != "0A" {
				continue
			}
			ip, port, ok := decodeLocal(fields[1], name == "tcp6")
			if !ok {
				continue
			}
			inode, _ := strconv.ParseUint(fields[9], 10, 64)
			if inode > 0 {
				inodes[inode] = true
			}
			raws = append(raws, raw{proto: name, addr: ip, port: port, inode: inode})
		}
		f.Close()
	}
	owners := map[uint64]string{}
	pidMap := map[uint64]int{}
	if len(inodes) > 0 {
		procs, _ := os.ReadDir("/proc")
		for _, p := range procs {
			if !p.IsDir() {
				continue
			}
			pid, err := strconv.Atoi(p.Name())
			if err != nil {
				continue
			}
			fdDir := filepath.Join("/proc", p.Name(), "fd")
			fds, err := os.ReadDir(fdDir)
			if err != nil {
				continue
			}
			for _, fd := range fds {
				link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
				if err != nil {
					continue
				}
				if !strings.HasPrefix(link, "socket:[") || !strings.HasSuffix(link, "]") {
					continue
				}
				ino, err := strconv.ParseUint(link[8:len(link)-1], 10, 64)
				if err != nil || !inodes[ino] {
					continue
				}
				if _, ok := owners[ino]; !ok {
					owners[ino] = readComm(pid)
					pidMap[ino] = pid
				}
			}
		}
	}
	out := make([]PortInfo, 0, len(raws))
	for _, r := range raws {
		pi := PortInfo{Proto: r.proto, Address: r.addr, Port: r.port, PID: pidMap[r.inode], Process: owners[r.inode]}
		if pi.Process == "" {
			pi.Process = "未知"
		}
		out = append(out, pi)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		if out[i].Proto != out[j].Proto {
			return out[i].Proto < out[j].Proto
		}
		return out[i].Address < out[j].Address
	})
	return out
}

func decodeLocal(s string, ipv6 bool) (string, int, bool) {
	ipHex, portHex, ok := strings.Cut(s, ":")
	if !ok {
		return "", 0, false
	}
	port64, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil {
		return "", 0, false
	}
	b, err := hex.DecodeString(ipHex)
	if err != nil {
		return "", 0, false
	}
	if !ipv6 {
		if len(b) != 4 {
			return "", 0, false
		}
		return net.IPv4(b[3], b[2], b[1], b[0]).String(), int(port64), true
	}
	if len(b) != 16 {
		return "", 0, false
	}
	out := make([]byte, 16)
	for i := 0; i < 4; i++ {
		out[i*4+0] = b[i*4+3]
		out[i*4+1] = b[i*4+2]
		out[i*4+2] = b[i*4+1]
		out[i*4+3] = b[i*4+0]
	}
	return net.IP(out).String(), int(port64), true
}

func readComm(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

type procSample struct {
	pid   int
	name  string
	state byte
	ticks uint64
	rss   uint64
	uid   uint32
}

func readProcs() map[int]procSample {
	out := map[int]procSample{}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return out
	}
	pageSize := uint64(os.Getpagesize())
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		base := filepath.Join("/proc", e.Name())
		b, err := os.ReadFile(base + "/stat")
		if err != nil {
			continue
		}
		s := string(b)
		l := strings.IndexByte(s, '(')
		r := strings.LastIndexByte(s, ')')
		if l < 0 || r <= l || r+2 >= len(s) {
			continue
		}
		name := s[l+1 : r]
		fields := strings.Fields(s[r+2:])
		if len(fields) < 22 {
			continue
		}
		state := fields[0][0]
		utime, _ := strconv.ParseUint(fields[11], 10, 64)
		stime, _ := strconv.ParseUint(fields[12], 10, 64)
		rssPages, _ := strconv.ParseUint(fields[21], 10, 64)
		var uid uint32
		if fi, err := os.Stat(base); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok {
				uid = st.Uid
			}
		}
		out[pid] = procSample{pid: pid, name: name, state: state, ticks: utime + stime, rss: rssPages * pageSize, uid: uid}
	}
	return out
}

func uidNames() map[uint32]string {
	out := map[uint32]string{}
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) >= 3 {
			if uid, err := strconv.ParseUint(fields[2], 10, 32); err == nil {
				out[uint32(uid)] = fields[0]
			}
		}
	}
	return out
}

func stateLabel(c byte) string {
	switch c {
	case 'R':
		return "运行"
	case 'S':
		return "休眠"
	case 'D':
		return "磁盘等待"
	case 'Z':
		return "僵尸"
	case 'T', 't':
		return "停止"
	case 'I':
		return "空闲"
	}
	return string(c)
}

func Processes(limit int) ([]ProcessInfo, int) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	s1 := readProcs()
	start := time.Now()
	time.Sleep(250 * time.Millisecond)
	s2 := readProcs()
	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		elapsed = 0.25
	}
	users := uidNames()
	out := make([]ProcessInfo, 0, len(s2))
	for pid, p := range s2 {
		cpu := 0.0
		if old, ok := s1[pid]; ok && p.ticks >= old.ticks {
			cpu = float64(p.ticks-old.ticks) / 100.0 / elapsed * 100.0
		}
		user := users[p.uid]
		if user == "" {
			user = strconv.FormatUint(uint64(p.uid), 10)
		}
		out = append(out, ProcessInfo{
			PID: pid, Name: p.name, User: user, State: stateLabel(p.state),
			CPUPercent: round1(cpu), RSS: p.rss,
		})
	}
	total := len(out)
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPUPercent != out[j].CPUPercent {
			return out[i].CPUPercent > out[j].CPUPercent
		}
		if out[i].RSS != out[j].RSS {
			return out[i].RSS > out[j].RSS
		}
		return out[i].PID < out[j].PID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, total
}
