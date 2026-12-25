package ops

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxEditableFileSize = 2 << 20
	maxFileListEntries  = 2000
)

type FileItem struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDir     bool   `json:"is_dir"`
	IsSymlink bool   `json:"is_symlink"`
	Size      int64  `json:"size"`
	Mode      string `json:"mode"`
	Perm      string `json:"perm"`
	ModTime   string `json:"mod_time"`
}

type FileListResult struct {
	Path      string     `json:"path"`
	Parent    string     `json:"parent"`
	Entries   []FileItem `json:"entries"`
	Total     int        `json:"total"`
	Truncated bool       `json:"truncated"`
	Hidden    bool       `json:"hidden"`
}

type FileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime string `json:"mod_time"`
}

var protectedTopPaths = map[string]bool{
	"/": true, "/bin": true, "/boot": true, "/dev": true, "/etc": true,
	"/lib": true, "/lib32": true, "/lib64": true, "/libx32": true,
	"/proc": true, "/root": true, "/run": true, "/sbin": true,
	"/sys": true, "/usr": true, "/var": true, "/home": true,
}

func cleanFilePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("路径不能为空")
	}
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("路径包含非法字符")
	}
	if !filepath.IsAbs(raw) {
		return "", errors.New("路径必须是绝对路径，例如 /www/wwwroot")
	}
	p := filepath.Clean(raw)
	if len(p) > 4096 {
		return "", errors.New("路径过长")
	}
	return p, nil
}

func guardMutablePath(p string) error {
	if protectedTopPaths[p] {
		return fmt.Errorf("为保护系统，禁止直接修改或删除系统目录 %s", p)
	}
	return nil
}

func formatFileTime(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05")
}

func fileEntryFromInfo(basePath string, info os.FileInfo) FileItem {
	name := info.Name()
	if basePath != "" {
		name = filepath.Base(basePath)
	}
	isLink := info.Mode()&os.ModeSymlink != 0
	size := info.Size()
	mod := info.ModTime()
	if isLink {
		if target, err := os.Stat(basePath); err == nil {
			size = target.Size()
			mod = target.ModTime()
		}
	}
	return FileItem{
		Name:      name,
		Path:      basePath,
		IsDir:     info.IsDir(),
		IsSymlink: isLink,
		Size:      size,
		Mode:      info.Mode().String(),
		Perm:      fmt.Sprintf("%04o", info.Mode().Perm()),
		ModTime:   formatFileTime(mod),
	}
}

func statFileItem(path string) (FileItem, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return FileItem{}, err
	}
	entry := fileEntryFromInfo(path, info)
	if entry.IsSymlink {
		if target, err := os.Stat(path); err == nil {
			entry.IsDir = target.IsDir()
		}
	}
	return entry, nil
}

// ListFiles 列出目录内容，目录优先、名称不区分大小写排序。
func ListFiles(rawPath string, showHidden bool, limit int) (FileListResult, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return FileListResult{}, err
	}
	st, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FileListResult{}, fmt.Errorf("目录不存在：%s", p)
		}
		return FileListResult{}, fmt.Errorf("无法访问目录：%v", err)
	}
	if !st.IsDir() {
		return FileListResult{}, fmt.Errorf("%s 不是目录", p)
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > maxFileListEntries {
		limit = maxFileListEntries
	}
	items, err := os.ReadDir(p)
	if err != nil {
		return FileListResult{}, fmt.Errorf("读取目录失败：%v", err)
	}
	result := FileListResult{Path: p, Hidden: showHidden, Entries: []FileItem{}}
	if p != "/" {
		result.Parent = filepath.Dir(p)
	}
	for _, item := range items {
		name := item.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		result.Total++
		if len(result.Entries) >= limit {
			result.Truncated = true
			continue
		}
		full := filepath.Join(p, name)
		info, err := item.Info()
		if err != nil {
			continue
		}
		entry := fileEntryFromInfo(full, info)
		if entry.IsSymlink {
			if target, statErr := os.Stat(full); statErr == nil {
				entry.IsDir = target.IsDir()
				entry.Size = target.Size()
				entry.ModTime = formatFileTime(target.ModTime())
			}
		}
		result.Entries = append(result.Entries, entry)
	}
	sort.SliceStable(result.Entries, func(i, j int) bool {
		if result.Entries[i].IsDir != result.Entries[j].IsDir {
			return result.Entries[i].IsDir
		}
		return strings.ToLower(result.Entries[i].Name) < strings.ToLower(result.Entries[j].Name)
	})
	return result, nil
}

// ResolveDownloadFile 校验并返回可下载文件的绝对路径与元信息。
func ResolveDownloadFile(rawPath string) (string, os.FileInfo, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return "", nil, err
	}
	st, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, fmt.Errorf("文件不存在：%s", p)
		}
		return "", nil, fmt.Errorf("无法访问文件：%v", err)
	}
	if st.IsDir() {
		return "", nil, errors.New("目标是目录，不能直接下载")
	}
	return p, st, nil
}

// ReadTextFile 读取文本文件供在线编辑，拒绝二进制文件和超过上限的大文件。
func ReadTextFile(rawPath string, maxBytes int64) (FileContent, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return FileContent{}, err
	}
	if maxBytes <= 0 || maxBytes > MaxEditableFileSize {
		maxBytes = MaxEditableFileSize
	}
	st, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FileContent{}, fmt.Errorf("文件不存在：%s", p)
		}
		return FileContent{}, fmt.Errorf("无法读取文件：%v", err)
	}
	if st.IsDir() {
		return FileContent{}, errors.New("目标是目录，不能作为文本编辑")
	}
	if st.Size() > maxBytes {
		return FileContent{}, fmt.Errorf("文件大小 %s，超过在线编辑上限 %s，请下载后编辑", HumanBytes(st.Size()), HumanBytes(maxBytes))
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return FileContent{}, fmt.Errorf("读取文件失败：%v", err)
	}
	if int64(len(data)) > maxBytes {
		return FileContent{}, fmt.Errorf("文件超过在线编辑上限 %s，请下载后编辑", HumanBytes(maxBytes))
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return FileContent{}, errors.New("这是二进制文件，不支持文本编辑，请直接下载")
	}
	return FileContent{
		Path:    p,
		Content: string(data),
		Size:    st.Size(),
		Mode:    st.Mode().String(),
		ModTime: formatFileTime(st.ModTime()),
	}, nil
}

// WriteTextFile 创建或覆盖文本文件，保留已有文件权限，新文件默认 0644。
func WriteTextFile(rawPath, content string) (FileItem, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return FileItem{}, err
	}
	if p == "/" {
		return FileItem{}, errors.New("不能写入根目录")
	}
	if len(content) > MaxEditableFileSize {
		return FileItem{}, fmt.Errorf("保存内容超过 %s 上限", HumanBytes(MaxEditableFileSize))
	}
	mode := os.FileMode(0o644)
	if st, statErr := os.Stat(p); statErr == nil {
		if st.IsDir() {
			return FileItem{}, errors.New("目标是目录，不能写入文件")
		}
		mode = st.Mode().Perm()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return FileItem{}, fmt.Errorf("无法访问目标：%v", statErr)
	}
	parent := filepath.Dir(p)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return FileItem{}, fmt.Errorf("上级目录不存在：%s", parent)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		return FileItem{}, fmt.Errorf("保存文件失败：%v", err)
	}
	return statFileItem(p)
}

// CreateFile 新建空白文件，目标已存在时报错。
func CreateFile(rawPath string) (FileItem, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return FileItem{}, err
	}
	if err := guardMutablePath(p); err != nil {
		return FileItem{}, err
	}
	if p == "/" {
		return FileItem{}, errors.New("不能创建根目录")
	}
	if _, err := os.Lstat(p); err == nil {
		return FileItem{}, errors.New("同名文件或目录已存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return FileItem{}, fmt.Errorf("无法访问目标：%v", err)
	}
	parent := filepath.Dir(p)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return FileItem{}, fmt.Errorf("上级目录不存在：%s", parent)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return FileItem{}, fmt.Errorf("创建文件失败：%v", err)
	}
	_ = f.Close()
	return statFileItem(p)
}

// MakeDir 创建目录，默认权限 0755。
func MakeDir(rawPath string) (FileItem, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return FileItem{}, err
	}
	if err := guardMutablePath(p); err != nil {
		return FileItem{}, err
	}
	if _, err := os.Lstat(p); err == nil {
		return FileItem{}, errors.New("同名文件或目录已存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return FileItem{}, fmt.Errorf("无法访问目标：%v", err)
	}
	parent := filepath.Dir(p)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return FileItem{}, fmt.Errorf("上级目录不存在：%s", parent)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		return FileItem{}, fmt.Errorf("创建目录失败：%v", err)
	}
	return statFileItem(p)
}

// RenamePath 重命名或移动文件/目录，不覆盖已有目标。
func RenamePath(rawSrc, rawDst string) (FileItem, error) {
	src, err := cleanFilePath(rawSrc)
	if err != nil {
		return FileItem{}, err
	}
	dst, err := cleanFilePath(rawDst)
	if err != nil {
		return FileItem{}, err
	}
	if err := guardMutablePath(src); err != nil {
		return FileItem{}, err
	}
	if err := guardMutablePath(dst); err != nil {
		return FileItem{}, err
	}
	if src == "/" || dst == "/" {
		return FileItem{}, errors.New("不能重命名根目录")
	}
	if src == dst {
		return FileItem{}, errors.New("源路径和目标路径相同")
	}
	srcInfo, err := os.Lstat(src)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FileItem{}, fmt.Errorf("源文件不存在：%s", src)
		}
		return FileItem{}, fmt.Errorf("无法访问源文件：%v", err)
	}
	if _, err := os.Lstat(dst); err == nil {
		return FileItem{}, errors.New("目标已存在，请换一个名称")
	} else if !errors.Is(err, os.ErrNotExist) {
		return FileItem{}, fmt.Errorf("无法访问目标：%v", err)
	}
	parent := filepath.Dir(dst)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return FileItem{}, fmt.Errorf("目标目录不存在：%s", parent)
	}
	if srcInfo.IsDir() {
		if rel, err := filepath.Rel(src, dst); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return FileItem{}, errors.New("不能把目录移动到它自己的子目录中")
		}
	}
	if err := os.Rename(src, dst); err != nil {
		return FileItem{}, fmt.Errorf("重命名失败：%v", err)
	}
	return statFileItem(dst)
}

// DeletePath 删除文件或目录；删除非空目录必须显式指定 recursive。
func DeletePath(rawPath string, recursive bool) error {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return err
	}
	if err := guardMutablePath(p); err != nil {
		return err
	}
	info, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("文件或目录不存在：%s", p)
		}
		return fmt.Errorf("无法访问目标：%v", err)
	}
	if info.IsDir() {
		if recursive {
			if err := os.RemoveAll(p); err != nil {
				return fmt.Errorf("删除目录失败：%v", err)
			}
			return nil
		}
		if err := os.Remove(p); err != nil {
			if strings.Contains(err.Error(), "directory not empty") || strings.Contains(err.Error(), "not empty") {
				return errors.New("目录非空，请确认递归删除后再试")
			}
			return fmt.Errorf("删除目录失败：%v", err)
		}
		return nil
	}
	if err := os.Remove(p); err != nil {
		return fmt.Errorf("删除文件失败：%v", err)
	}
	return nil
}

// ChmodPath 修改文件权限，mode 为 1-4 位八进制数字（例如 644、755、0644）。
func ChmodPath(rawPath, rawMode string) (FileItem, error) {
	p, err := cleanFilePath(rawPath)
	if err != nil {
		return FileItem{}, err
	}
	if err := guardMutablePath(p); err != nil {
		return FileItem{}, err
	}
	if p == "/" {
		return FileItem{}, errors.New("不能修改根目录权限")
	}
	modeStr := strings.TrimSpace(rawMode)
	modeStr = strings.TrimPrefix(modeStr, "0o")
	modeStr = strings.TrimPrefix(modeStr, "0O")
	if len(modeStr) == 0 || len(modeStr) > 4 {
		return FileItem{}, errors.New("权限格式不正确，请输入八进制权限，例如 644 或 755")
	}
	for _, r := range modeStr {
		if r < '0' || r > '7' {
			return FileItem{}, errors.New("权限只能包含 0-7 的八进制数字")
		}
	}
	val, err := strconv.ParseUint(modeStr, 8, 32)
	if err != nil || val > 0o7777 {
		return FileItem{}, errors.New("权限超出范围（最大 7777）")
	}
	if err := os.Chmod(p, os.FileMode(val)); err != nil {
		return FileItem{}, fmt.Errorf("修改权限失败：%v", err)
	}
	return statFileItem(p)
}

// SaveUpload 把上传内容写入 dir/filename，拒绝覆盖已有文件并限制大小。
func SaveUpload(rawDir, rawName string, r io.Reader, limit int64) (FileItem, error) {
	dir, err := cleanFilePath(rawDir)
	if err != nil {
		return FileItem{}, err
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return FileItem{}, fmt.Errorf("上传目录不存在：%s", dir)
	}
	name := strings.ReplaceAll(strings.TrimSpace(rawName), "\\", "/")
	name = filepath.Base(name)
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, 0) || strings.ContainsRune(name, '/') {
		return FileItem{}, errors.New("文件名不合法")
	}
	if len(name) > 255 {
		return FileItem{}, errors.New("文件名过长")
	}
	dest := filepath.Join(dir, name)
	if _, err := os.Lstat(dest); err == nil {
		return FileItem{}, errors.New("同名文件或目录已存在，请先重命名或删除")
	} else if !errors.Is(err, os.ErrNotExist) {
		return FileItem{}, fmt.Errorf("无法访问目标：%v", err)
	}
	if limit <= 0 {
		limit = 200 << 20
	}
	tmp, err := os.CreateTemp(dir, ".tb-upload-*")
	if err != nil {
		return FileItem{}, fmt.Errorf("无法创建上传临时文件：%v", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	written, copyErr := io.Copy(tmp, io.LimitReader(r, limit+1))
	if copyErr != nil {
		cleanup()
		return FileItem{}, fmt.Errorf("接收上传文件失败：%v", copyErr)
	}
	if written > limit {
		cleanup()
		return FileItem{}, fmt.Errorf("文件超过上传上限 %s", HumanBytes(limit))
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return FileItem{}, fmt.Errorf("设置文件权限失败：%v", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return FileItem{}, fmt.Errorf("写入上传文件失败：%v", err)
	}
	if _, err := os.Lstat(dest); err == nil {
		_ = os.Remove(tmpName)
		return FileItem{}, errors.New("同名文件或目录已存在，请先重命名或删除")
	}
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return FileItem{}, fmt.Errorf("保存上传文件失败：%v", err)
	}
	return statFileItem(dest)
}
