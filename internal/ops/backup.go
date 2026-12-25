package ops

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type BackupFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

// BackupDir 返回备份目录（可用 TOOLBOX_BACKUP_DIR 覆盖）。
func BackupDir() string {
	if d := strings.TrimSpace(os.Getenv("TOOLBOX_BACKUP_DIR")); d != "" {
		return d
	}
	return "/var/backups/toolbox"
}

const systemdUnitPath = "/etc/systemd/system/toolbox.service"

// CreateBackup 打包当前面板配置、systemd 服务文件与版本信息。
func CreateBackup(cfgPath, version string) (BackupFile, error) {
	dir := BackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return BackupFile{}, fmt.Errorf("创建备份目录失败：%w", err)
	}
	name := "toolbox-backup-" + time.Now().Format("20060102-150405") + ".tar.gz"
	full := filepath.Join(dir, name)
	f, err := os.OpenFile(full, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return BackupFile{}, err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	now := time.Now()

	addBytes := func(name string, data []byte, mode int64) error {
		hdr := &tar.Header{Name: name, Mode: mode, Size: int64(len(data)), ModTime: now}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	addFile := func(archiveName, src string) error {
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return addBytes(archiveName, b, 0o600)
	}

	info := fmt.Sprintf("Miyuku Toolbox 配置备份\nversion: %s\ntime: %s\nconfig: %s\n", version, now.Format("2006-01-02 15:04:05"), cfgPath)
	if err := addBytes("backup-info.txt", []byte(info), 0o600); err != nil {
		tw.Close()
		gz.Close()
		f.Close()
		return BackupFile{}, err
	}
	if cfgPath != "" {
		if _, err := os.Stat(cfgPath); err == nil {
			if err := addFile("config.json", cfgPath); err != nil {
				tw.Close()
				gz.Close()
				f.Close()
				os.Remove(full)
				return BackupFile{}, fmt.Errorf("备份配置文件失败：%w", err)
			}
		}
	}
	if _, err := os.Stat(systemdUnitPath); err == nil {
		_ = addFile("toolbox.service", systemdUnitPath)
	}

	if err := tw.Close(); err != nil {
		gz.Close()
		f.Close()
		return BackupFile{}, err
	}
	if err := gz.Close(); err != nil {
		f.Close()
		return BackupFile{}, err
	}
	if err := f.Close(); err != nil {
		return BackupFile{}, err
	}
	st, err := os.Stat(full)
	if err != nil {
		return BackupFile{Name: name, Path: full}, nil
	}
	return BackupFile{Name: name, Path: full, Size: st.Size(), ModTime: st.ModTime().Format("2006-01-02 15:04:05")}, nil
}

// ListBackups 列出历史备份（新 → 旧）。
func ListBackups() []BackupFile {
	dir := BackupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []BackupFile{}
	}
	list := []BackupFile{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".tar.gz") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, BackupFile{
			Name:    e.Name(),
			Path:    filepath.Join(dir, e.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ModTime > list[j].ModTime })
	return list
}

// RestoreBackup 从备份中恢复配置文件与 systemd 服务文件（只允许已知文件名）。
func RestoreBackup(archivePath, cfgPath string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", errors.New("不是有效的 tar.gz 备份文件")
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var restored []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return strings.Join(restored, "；"), err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, 4<<20))
		if err != nil {
			return strings.Join(restored, "；"), err
		}
		switch hdr.Name {
		case "config.json":
			if cfgPath == "" {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
				return strings.Join(restored, "；"), err
			}
			if err := os.WriteFile(cfgPath, data, 0o600); err != nil {
				return strings.Join(restored, "；"), err
			}
			restored = append(restored, cfgPath)
		case "toolbox.service":
			if os.Geteuid() == 0 {
				if err := os.WriteFile(systemdUnitPath, data, 0o644); err != nil {
					return strings.Join(restored, "；"), err
				}
				restored = append(restored, systemdUnitPath)
			}
		}
	}
	if len(restored) == 0 {
		return "", errors.New("备份里没有可恢复的配置")
	}
	return strings.Join(restored, "；"), nil
}
