package update

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	Repo       = "dawgnation1986/toolbox"
	releaseAPI = "https://api.github.com/repos/" + Repo + "/releases/latest"
	rawBase    = "https://raw.githubusercontent.com/" + Repo + "/main"
)

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type ReleaseInfo struct {
	Tag         string  `json:"tag_name"`
	Name        string  `json:"name"`
	Notes       string  `json:"body"`
	PublishedAt string  `json:"published_at"`
	HTMLURL     string  `json:"html_url"`
	Assets      []Asset `json:"assets"`
}

type CheckResult struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	HasUpdate   bool   `json:"has_update"`
	PublishedAt string `json:"published_at"`
	ReleaseURL  string `json:"release_url"`
	Notes       string `json:"notes"`
	AssetCount  int    `json:"asset_count"`
}

type ApplyResult struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Binary      string `json:"binary"`
	Backup      string `json:"backup"`
	Restarted   bool   `json:"restarted"`
	RestartNote string `json:"restart_note,omitempty"`
}

func httpClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

func Check(current string) (CheckResult, error) {
	res, err := checkReleaseAPI(current)
	if err == nil {
		return res, nil
	}
	// GitHub API 在共享出口 IP 下容易触发 60 次/小时限流，此时退回 releases/latest 重定向解析版本号。
	tag, fallbackErr := latestTagFromRedirect(current)
	if fallbackErr != nil {
		return CheckResult{}, err
	}
	res = CheckResult{
		Current:    current,
		Latest:     tag,
		ReleaseURL: "https://github.com/" + Repo + "/releases/tag/" + tag,
	}
	if !IsDevVersion(current) && current != "" {
		res.HasUpdate = CompareVersions(tag, current) > 0
	}
	return res, nil
}

func checkReleaseAPI(current string) (CheckResult, error) {
	req, err := http.NewRequest(http.MethodGet, releaseAPI, nil)
	if err != nil {
		return CheckResult{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "toolbox/"+current)
	resp, err := httpClient(15 * time.Second).Do(req)
	if err != nil {
		return CheckResult{}, fmt.Errorf("检查更新失败（网络不可达）：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return CheckResult{}, fmt.Errorf("GitHub Release API 返回 HTTP %d：%s", resp.StatusCode, msg)
	}
	var rel ReleaseInfo
	if err := json.Unmarshal(body, &rel); err != nil {
		return CheckResult{}, fmt.Errorf("解析 Release 信息失败：%w", err)
	}
	res := CheckResult{
		Current:     current,
		Latest:      rel.Tag,
		PublishedAt: rel.PublishedAt,
		ReleaseURL:  rel.HTMLURL,
		Notes:       rel.Notes,
		AssetCount:  len(rel.Assets),
	}
	// dev / 非语义化版本不提示更新
	if !IsDevVersion(current) && current != "" {
		res.HasUpdate = CompareVersions(rel.Tag, current) > 0
	}
	return res, nil
}

func latestTagFromRedirect(current string) (string, error) {
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodGet, "https://github.com/"+Repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "toolbox/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	const marker = "/releases/tag/"
	idx := strings.LastIndex(loc, marker)
	if idx < 0 {
		return "", fmt.Errorf("GitHub releases/latest 未返回版本重定向（HTTP %d）", resp.StatusCode)
	}
	tag := strings.Trim(loc[idx+len(marker):], "/")
	if i := strings.IndexAny(tag, "?#"); i >= 0 {
		tag = tag[:i]
	}
	if tag == "" {
		return "", errors.New("GitHub releases/latest 重定向中缺少版本号")
	}
	return tag, nil
}

// IsDevVersion 判断是否为开发构建版本号。
func IsDevVersion(v string) bool {
	return strings.Contains(strings.ToLower(v), "dev")
}

// Normalize 去掉前缀 v 与预发布后缀，便于比较。
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	return v
}

// CompareVersions 比较 a 与 b：a>b 返回 1，a<b 返回 -1，相等返回 0。
func CompareVersions(a, b string) int {
	as := strings.Split(Normalize(a), ".")
	bs := strings.Split(Normalize(b), ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(as) {
			ai, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			bi, _ = strconv.Atoi(bs[i])
		}
		if ai > bi {
			return 1
		}
		if ai < bi {
			return -1
		}
	}
	return 0
}

// AssetName 返回当前平台对应的发布包文件名。
func AssetName(version, arch string) string {
	return fmt.Sprintf("toolbox_%s_linux_%s.tar.gz", strings.TrimPrefix(version, "v"), arch)
}

// Apply 下载最新版本、校验 sha256、替换当前二进制，并在存在运行中的 systemd 服务时重启服务。
func Apply(current string, force bool) (ApplyResult, error) {
	return apply(current, force, true)
}

// ApplyNoRestart 与 Apply 相同，但替换二进制后不立即重启服务（由调用方稍后触发）。
func ApplyNoRestart(current string, force bool) (ApplyResult, error) {
	return apply(current, force, false)
}

// RestartServiceIfActive 如果 toolbox systemd 服务正在运行则重启它。
func RestartServiceIfActive() (bool, string) {
	return restartService()
}

func apply(current string, force, doRestart bool) (ApplyResult, error) {
	chk, err := Check(current)
	if err != nil {
		return ApplyResult{}, err
	}
	if !chk.HasUpdate && !force {
		return ApplyResult{}, fmt.Errorf("当前已是最新版本（%s）", chk.Latest)
	}
	if strings.TrimSpace(chk.Latest) == "" {
		return ApplyResult{}, errors.New("Release 信息缺少版本号")
	}
	rel, err := fetchRelease(current)
	if err != nil {
		// API 限流时按 Release 资产的固定下载地址回退。
		base := "https://github.com/" + Repo + "/releases/download/" + chk.Latest + "/"
		rel = ReleaseInfo{
			Tag:     chk.Latest,
			HTMLURL: chk.ReleaseURL,
			Assets: []Asset{
				{Name: AssetName(chk.Latest, "amd64"), URL: base + AssetName(chk.Latest, "amd64")},
				{Name: AssetName(chk.Latest, "arm64"), URL: base + AssetName(chk.Latest, "arm64")},
				{Name: "checksums.txt", URL: base + "checksums.txt"},
			},
		}
	}
	assetName := AssetName(chk.Latest, runtime.GOARCH)
	var asset *Asset
	for i := range rel.Assets {
		if rel.Assets[i].Name == assetName {
			asset = &rel.Assets[i]
			break
		}
	}
	if asset == nil {
		return ApplyResult{}, fmt.Errorf("Release %s 中没有当前平台（%s）的安装包 %s", chk.Latest, runtime.GOARCH, assetName)
	}

	exe, err := os.Executable()
	if err != nil {
		return ApplyResult{}, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	exeDir := filepath.Dir(exe)
	// 提前检查写权限，避免下载完才发现无法替换
	if err := checkWritableDir(exeDir); err != nil {
		return ApplyResult{}, fmt.Errorf("没有权限更新 %s（请用 sudo 运行）：%w", exeDir, err)
	}

	tmpPkg := filepath.Join(os.TempDir(), fmt.Sprintf("toolbox-update-%d.tar.gz", time.Now().UnixNano()))
	defer os.Remove(tmpPkg)
	if err := downloadFile(asset.URL, tmpPkg, 120*time.Second); err != nil {
		return ApplyResult{}, fmt.Errorf("下载安装包失败：%w", err)
	}
	if sum, err := downloadChecksum(rel, assetName); err == nil && sum != "" {
		actual, err := fileSHA256(tmpPkg)
		if err != nil {
			return ApplyResult{}, err
		}
		if !strings.EqualFold(actual, sum) {
			return ApplyResult{}, fmt.Errorf("安装包 sha256 校验失败（期望 %s，实际 %s）", sum, actual)
		}
	}

	newBin := exe + ".new"
	if err := extractBinary(tmpPkg, newBin); err != nil {
		return ApplyResult{}, fmt.Errorf("解压安装包失败：%w", err)
	}
	defer os.Remove(newBin)
	if err := os.Chmod(newBin, 0o755); err != nil {
		return ApplyResult{}, err
	}
	backup := exe + ".bak"
	if b, err := os.ReadFile(exe); err == nil {
		if err := os.WriteFile(backup, b, 0o755); err != nil {
			return ApplyResult{}, fmt.Errorf("备份旧版本失败：%w", err)
		}
	}
	if err := os.Rename(newBin, exe); err != nil {
		return ApplyResult{}, fmt.Errorf("替换二进制失败：%w", err)
	}

	res := ApplyResult{From: current, To: chk.Latest, Binary: exe, Backup: backup}
	if doRestart {
		if restarted, note := restartService(); restarted || note != "" {
			res.Restarted = restarted
			res.RestartNote = note
		}
	}
	return res, nil
}

func fetchRelease(current string) (ReleaseInfo, error) {
	req, _ := http.NewRequest(http.MethodGet, releaseAPI, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "toolbox/"+current)
	resp, err := httpClient(15 * time.Second).Do(req)
	if err != nil {
		return ReleaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("获取 Release 失败：HTTP %d", resp.StatusCode)
	}
	var rel ReleaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return ReleaseInfo{}, err
	}
	return rel, nil
}

func downloadFile(url, dst string, timeout time.Duration) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "toolbox-updater")
	resp, err := httpClient(timeout).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, io.LimitReader(resp.Body, 100<<20))
	return err
}

func downloadChecksum(rel ReleaseInfo, assetName string) (string, error) {
	var url string
	for _, a := range rel.Assets {
		if a.Name == "checksums.txt" {
			url = a.URL
			break
		}
	}
	if url == "" {
		// 没有 checksums.txt 资产时尝试从仓库 main 分支读取
		url = rawBase + "/checksums.txt"
	}
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "toolbox-updater")
	resp, err := httpClient(15 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == assetName {
			return fields[0], nil
		}
	}
	return "", errors.New("未找到校验和")
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func extractBinary(tarPath, dst string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if filepath.Base(hdr.Name) != "toolbox" {
			continue
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		_, cpErr := io.Copy(out, io.LimitReader(tr, 80<<20))
		closeErr := out.Close()
		if cpErr != nil {
			return cpErr
		}
		return closeErr
	}
	return errors.New("安装包里没有 toolbox 可执行文件")
}

func checkWritableDir(dir string) error {
	test := filepath.Join(dir, fmt.Sprintf(".toolbox-write-test-%d", time.Now().UnixNano()))
	f, err := os.OpenFile(test, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	f.Close()
	os.Remove(test)
	return nil
}

func restartService() (bool, string) {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false, ""
	}
	// 仅当 toolbox 服务正在运行时重启，避免把非 systemd 安装的用户进程搞混
	if execCommand("systemctl", "is-active", "--quiet", "toolbox.service") != nil {
		return false, "已替换二进制文件；新版本将在下次启动 toolbox 时生效"
	}
	if out, err := execCommandOutput("systemctl", "restart", "toolbox.service"); err != nil {
		return false, "已替换二进制文件，但重启 toolbox 服务失败：" + strings.TrimSpace(out+" "+err.Error())
	}
	return true, "已自动重启 toolbox 服务，新版本已生效"
}
