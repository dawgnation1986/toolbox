package nettools

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type DNSResult struct {
	Host       string   `json:"host"`
	Type       string   `json:"type"`
	Records    []string `json:"records"`
	DurationMS float64  `json:"duration_ms"`
}

type TCPResult struct {
	OK         bool    `json:"ok"`
	Address    string  `json:"address"`
	Remote     string  `json:"remote,omitempty"`
	DurationMS float64 `json:"duration_ms"`
	Error      string  `json:"error,omitempty"`
}

type TLSInfo struct {
	Version   string   `json:"version"`
	Cipher    string   `json:"cipher"`
	Subject   string   `json:"subject"`
	Issuer    string   `json:"issuer"`
	NotBefore string   `json:"not_before"`
	NotAfter  string   `json:"not_after"`
	DaysLeft  int      `json:"days_left"`
	DNSNames  []string `json:"dns_names"`
	Serial    string   `json:"serial"`
}

type HTTPResult struct {
	OK          bool              `json:"ok"`
	URL         string            `json:"url"`
	FinalURL    string            `json:"final_url,omitempty"`
	StatusCode  int               `json:"status_code,omitempty"`
	Status      string            `json:"status,omitempty"`
	DurationMS  float64           `json:"duration_ms"`
	RemoteIP    string            `json:"remote_ip,omitempty"`
	HTTPVersion string            `json:"http_version,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	TLS         *TLSInfo          `json:"tls,omitempty"`
	Error       string            `json:"error,omitempty"`
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func validHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.ContainsAny(host, " \t\r\n/\\@") {
		return false
	}
	return true
}

func Lookup(host, typ string) (DNSResult, error) {
	host = strings.TrimSpace(host)
	typ = strings.ToUpper(strings.TrimSpace(typ))
	if typ == "" {
		typ = "A"
	}
	res := DNSResult{Host: host, Type: typ}
	if !validHost(host) {
		return res, errors.New("域名格式不正确")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	var (
		recs []string
		err  error
	)
	switch typ {
	case "A", "AAAA":
		network := "ip4"
		if typ == "AAAA" {
			network = "ip6"
		}
		var ips []net.IP
		ips, err = net.DefaultResolver.LookupIP(ctx, network, host)
		for _, ip := range ips {
			recs = append(recs, ip.String())
		}
	case "CNAME":
		var cname string
		cname, err = net.DefaultResolver.LookupCNAME(ctx, host)
		if err == nil {
			recs = append(recs, cname)
		}
	case "MX":
		var mxs []*net.MX
		mxs, err = net.DefaultResolver.LookupMX(ctx, host)
		for _, mx := range mxs {
			recs = append(recs, fmt.Sprintf("%d %s", mx.Pref, mx.Host))
		}
	case "TXT":
		var txts []string
		txts, err = net.DefaultResolver.LookupTXT(ctx, host)
		recs = append(recs, txts...)
	case "NS":
		var nss []*net.NS
		nss, err = net.DefaultResolver.LookupNS(ctx, host)
		for _, ns := range nss {
			recs = append(recs, ns.Host)
		}
	default:
		return res, errors.New("不支持的记录类型，可选 A / AAAA / CNAME / MX / TXT / NS")
	}
	res.DurationMS = round1(float64(time.Since(start).Microseconds()) / 1000)
	if err != nil {
		return res, friendlyNetError(err)
	}
	recs = dedupeSorted(recs)
	res.Records = recs
	return res, nil
}

func dedupeSorted(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	if out == nil {
		out = []string{}
	}
	return out
}

func TCPCheck(host string, port int, timeout time.Duration) TCPResult {
	host = strings.TrimSpace(host)
	res := TCPResult{Address: net.JoinHostPort(host, strconv.Itoa(port))}
	if !validHost(host) {
		res.Error = "主机格式不正确"
		return res
	}
	if port < 1 || port > 65535 {
		res.Error = "端口必须在 1-65535 之间"
		return res
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", res.Address, timeout)
	res.DurationMS = round1(float64(time.Since(start).Microseconds()) / 1000)
	if err != nil {
		res.Error = friendlyNetError(err).Error()
		return res
	}
	res.OK = true
	res.Remote = conn.RemoteAddr().String()
	conn.Close()
	return res
}

func CheckHTTP(rawURL string) HTTPResult {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return HTTPResult{Error: "URL 不能为空"}
	}
	if len(rawURL) > 2048 {
		return HTTPResult{Error: "URL 过长"}
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return HTTPResult{Error: "URL 格式不正确，仅支持 http:// 或 https://"}
	}
	res := HTTPResult{URL: rawURL}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var remote string
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			if info.Conn != nil {
				host, _, err := net.SplitHostPort(info.Conn.RemoteAddr().String())
				if err == nil {
					remote = host
				} else {
					remote = info.Conn.RemoteAddr().String()
				}
			}
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, rawURL, nil)
	if err != nil {
		res.Error = "无法构造请求: " + err.Error()
		return res
	}
	req.Header.Set("User-Agent", "MiyukuToolbox/1.0 (+https://github.com/dawgnation1986/toolbox)")
	req.Header.Set("Accept", "*/*")

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("重定向次数超过 5 次")
			}
			return nil
		},
	}

	start := time.Now()
	resp, err := client.Do(req)
	res.DurationMS = round1(float64(time.Since(start).Microseconds()) / 1000)
	if err != nil {
		res.Error = friendlyNetError(err).Error()
		return res
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))

	res.OK = true
	res.StatusCode = resp.StatusCode
	res.Status = resp.Status
	res.RemoteIP = remote
	res.HTTPVersion = resp.Proto
	if resp.Request != nil && resp.Request.URL != nil {
		res.FinalURL = resp.Request.URL.String()
	}
	headers := map[string]string{}
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			headers[k] = strings.Join(vals, ", ")
		}
	}
	res.Headers = headers

	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		cert := resp.TLS.PeerCertificates[0]
		version := "TLS"
		switch resp.TLS.Version {
		case tls.VersionTLS12:
			version = "TLS 1.2"
		case tls.VersionTLS13:
			version = "TLS 1.3"
		case tls.VersionTLS11:
			version = "TLS 1.1"
		case tls.VersionTLS10:
			version = "TLS 1.0"
		}
		subject := cert.Subject.CommonName
		if subject == "" {
			subject = cert.Subject.String()
		}
		issuer := cert.Issuer.CommonName
		if issuer == "" {
			issuer = cert.Issuer.String()
		}
		dnsNames := cert.DNSNames
		if len(dnsNames) > 12 {
			dnsNames = dnsNames[:12]
		}
		res.TLS = &TLSInfo{
			Version:   version,
			Cipher:    tls.CipherSuiteName(resp.TLS.CipherSuite),
			Subject:   subject,
			Issuer:    issuer,
			NotBefore: cert.NotBefore.UTC().Format(time.RFC3339),
			NotAfter:  cert.NotAfter.UTC().Format(time.RFC3339),
			DaysLeft:  int(time.Until(cert.NotAfter).Hours() / 24),
			DNSNames:  dnsNames,
			Serial:    strings.ToUpper(cert.SerialNumber.Text(16)),
		}
	}
	return res
}

func friendlyNetError(err error) error {
	if err == nil {
		return nil
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return errors.New("连接超时")
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsNotFound {
			return errors.New("域名不存在或无法解析")
		}
		return errors.New("域名解析失败: " + dnsErr.Err)
	}
	if strings.Contains(err.Error(), "certificate") || strings.Contains(err.Error(), "x509") {
		return errors.New("TLS 证书校验失败: " + err.Error())
	}
	if strings.Contains(err.Error(), "connection refused") {
		return errors.New("连接被拒绝（端口未监听或被防火墙拦截）")
	}
	if strings.Contains(err.Error(), "no route to host") {
		return errors.New("无法路由到目标主机")
	}
	return err
}
