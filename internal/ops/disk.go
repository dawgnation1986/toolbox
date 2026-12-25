package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type UsageEntry struct {
	Path  string `json:"path"`
	Bytes uint64 `json:"bytes"`
}

type DiskUsageResult struct {
	Path       string       `json:"path"`
	TotalBytes uint64       `json:"total_bytes"`
	Entries    []UsageEntry `json:"entries"`
	ScannedAt  string       `json:"scanned_at"`
}

func cleanDir(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("目录不能为空")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("目录不存在或无法访问：%s", abs)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("不是目录：%s", abs)
	}
	return abs, nil
}

func parseDu(out string) []UsageEntry {
	var entries []UsageEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		var sizeStr, path string
		if len(parts) == 2 {
			sizeStr, path = parts[0], parts[1]
		} else {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			sizeStr = fields[0]
			path = strings.Join(fields[1:], " ")
		}
		kb, err := strconv.ParseUint(strings.TrimSpace(sizeStr), 10, 64)
		if err != nil {
			continue
		}
		entries = append(entries, UsageEntry{Path: path, Bytes: kb * 1024})
	}
	return entries
}

// DiskUsage 统计目录下各子项的磁盘占用（du 优先，缺失时回退遍历）。
func DiskUsage(path string, top int) (DiskUsageResult, error) {
	abs, err := cleanDir(path)
	if err != nil {
		return DiskUsageResult{}, err
	}
	if top <= 0 {
		top = 20
	}
	if top > 100 {
		top = 100
	}
	res := DiskUsageResult{Path: abs, ScannedAt: time.Now().Format("2006-01-02 15:04:05"), Entries: []UsageEntry{}}

	if commandExists("du") {
		out, err := runTimeout(60*time.Second, "du", "-x", "-k", "-d", "1", "--", abs)
		if err == nil || strings.TrimSpace(out) != "" {
			all := parseDu(out)
			for _, e := range all {
				if filepath.Clean(e.Path) == abs {
					res.TotalBytes = e.Bytes
					continue
				}
				res.Entries = append(res.Entries, e)
			}
			if res.TotalBytes == 0 {
				// 某些 du 版本不输出根行时，用子项之和兜底
				for _, e := range res.Entries {
					res.TotalBytes += e.Bytes
				}
			}
			sort.Slice(res.Entries, func(i, j int) bool { return res.Entries[i].Bytes > res.Entries[j].Bytes })
			if len(res.Entries) > top {
				res.Entries = res.Entries[:top]
			}
			return res, nil
		}
	}

	// 回退：手动遍历（忽略跨文件系统和权限错误）
	var total uint64
	children, err := os.ReadDir(abs)
	if err != nil {
		return DiskUsageResult{}, err
	}
	for _, child := range children {
		childPath := filepath.Join(abs, child.Name())
		var size uint64
		if child.IsDir() {
			size = walkSize(childPath)
		} else if info, err := child.Info(); err == nil {
			size = uint64(info.Size())
		}
		total += size
		res.Entries = append(res.Entries, UsageEntry{Path: childPath, Bytes: size})
	}
	res.TotalBytes = total
	sort.Slice(res.Entries, func(i, j int) bool { return res.Entries[i].Bytes > res.Entries[j].Bytes })
	if len(res.Entries) > top {
		res.Entries = res.Entries[:top]
	}
	return res, nil
}

func walkSize(root string) uint64 {
	var total uint64
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				total += uint64(info.Size())
			}
		}
		return nil
	})
	return total
}

type FileEntry struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type LargeFilesResult struct {
	Path      string      `json:"path"`
	MinBytes  int64       `json:"min_bytes"`
	Entries   []FileEntry `json:"entries"`
	ScannedAt string      `json:"scanned_at"`
	Truncated bool        `json:"truncated"`
}

// LargeFiles 查找目录下大于 minBytes 的文件。
func LargeFiles(path string, minBytes int64, limit int) (LargeFilesResult, error) {
	abs, err := cleanDir(path)
	if err != nil {
		return LargeFilesResult{}, err
	}
	if minBytes < 0 {
		return LargeFilesResult{}, errors.New("大小阈值不能为负数")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	res := LargeFilesResult{Path: abs, MinBytes: minBytes, ScannedAt: time.Now().Format("2006-01-02 15:04:05"), Entries: []FileEntry{}}

	if commandExists("find") {
		expr := fmt.Sprintf("+%dc", minBytes-1)
		if minBytes == 0 {
			expr = "+0c"
		}
		out, _ := runTimeout(60*time.Second, "find", abs, "-xdev", "-type", "f", "-size", expr, "-printf", "%s\t%p\n")
		for _, line := range strings.Split(out, "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 2)
			if len(parts) != 2 {
				continue
			}
			size, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
			if err != nil {
				continue
			}
			res.Entries = append(res.Entries, FileEntry{Path: parts[1], Bytes: size})
		}
	} else {
		filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && (p == "/proc" || p == "/sys" || p == "/dev" || p == "/run") {
				return filepath.SkipDir
			}
			if d.Type().IsRegular() {
				if info, err := d.Info(); err == nil && info.Size() >= minBytes {
					res.Entries = append(res.Entries, FileEntry{Path: p, Bytes: info.Size()})
				}
			}
			return nil
		})
	}
	sort.Slice(res.Entries, func(i, j int) bool { return res.Entries[i].Bytes > res.Entries[j].Bytes })
	if len(res.Entries) > limit {
		res.Entries = res.Entries[:limit]
		res.Truncated = true
	}
	return res, nil
}

// HumanBytes 把字节数格式化成易读文本。
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
