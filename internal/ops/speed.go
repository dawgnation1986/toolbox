package ops

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

type SpeedResult struct {
	URL        string  `json:"url"`
	Bytes      int64   `json:"bytes"`
	DurationMS int64   `json:"duration_ms"`
	Mbps       float64 `json:"mbps"`
	OK         bool    `json:"ok"`
	Error      string  `json:"error,omitempty"`
}

// SpeedTest 通过公开测速节点下载测试文件来估算下行带宽（单位 Mbps）。
func SpeedTest(sizeMB int) SpeedResult {
	if sizeMB <= 0 {
		sizeMB = 10
	}
	if sizeMB > 100 {
		sizeMB = 100
	}
	urls := []string{
		fmt.Sprintf("https://speed.cloudflare.com/__down?bytes=%d", sizeMB*1024*1024),
		"https://proof.ovh.net/files/10Mb.dat",
		"http://cachefly.cachefly.net/10mb.test",
	}
	client := &http.Client{Timeout: 20 * time.Second}
	var lastErr string
	for _, u := range urls {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			lastErr = err.Error()
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (toolbox speedtest) AppleWebKit/537.36 Chrome/124.0 Safari/537.36")
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err.Error()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
			resp.Body.Close()
			continue
		}
		n, copyErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 128<<20))
		resp.Body.Close()
		elapsed := time.Since(start)
		if n <= 0 || elapsed <= 0 {
			lastErr = "未收到数据"
			continue
		}
		if copyErr != nil && n < 512*1024 {
			lastErr = copyErr.Error()
			continue
		}
		sec := elapsed.Seconds()
		mbps := float64(n) * 8 / sec / 1e6
		mbps = math.Round(mbps*10) / 10
		return SpeedResult{
			URL:        u,
			Bytes:      n,
			DurationMS: elapsed.Milliseconds(),
			Mbps:       mbps,
			OK:         true,
		}
	}
	return SpeedResult{OK: false, Error: "测速失败：" + lastErr}
}

// ResolveLatestVersion 供更新模块复用：返回非空校验。
func RequireSpeedResult(r SpeedResult) error {
	if !r.OK {
		return errors.New(r.Error)
	}
	return nil
}
