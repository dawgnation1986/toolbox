package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func doJSON(t *testing.T, client *http.Client, method, target, csrf string, payload any) (int, map[string]any) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestAdvancedRoutesRequireAuthAndCSRF(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client := ts.Client()
	for _, path := range []string{"/api/monitor", "/api/files", "/api/docker", "/api/tasks", "/api/monitor/stream"} {
		resp, err := client.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s status = %d, want 401", path, resp.StatusCode)
		}
	}
	authed, _ := loginTestClient(t, ts.URL)
	status, _ := doJSON(t, authed, http.MethodPost, ts.URL+"/api/files/delete", "", map[string]any{"path": "/tmp"})
	if status != http.StatusForbidden {
		t.Errorf("POST without CSRF status = %d, want 403", status)
	}
}

func TestMonitorAndSSE(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client, _ := loginTestClient(t, ts.URL)
	status, out := doJSON(t, client, http.MethodGet, ts.URL+"/api/monitor", "", nil)
	if status != http.StatusOK {
		t.Fatalf("monitor status = %d", status)
	}
	if _, ok := out["cpu_percent"]; !ok {
		t.Errorf("monitor response missing cpu_percent: %+v", out)
	}
	if _, ok := out["memory"]; !ok {
		t.Errorf("monitor response missing memory: %+v", out)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/monitor/stream", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("SSE content-type = %q", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	gotEvent, gotData := false, false
	for sc.Scan() {
		line := sc.Text()
		if line == "event: metrics" {
			gotEvent = true
		}
		if strings.HasPrefix(line, "data: {") {
			gotData = true
			break
		}
	}
	if !gotEvent || !gotData {
		t.Errorf("SSE initial event missing: event=%v data=%v err=%v", gotEvent, gotData, sc.Err())
	}
}

func TestFileManagerAPIFlow(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client, csrf := loginTestClient(t, ts.URL)
	dir := t.TempDir()

	status, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/files/mkdir", csrf, map[string]any{"path": filepath.Join(dir, "sub")})
	if status != http.StatusOK {
		t.Fatalf("mkdir status = %d", status)
	}
	file := filepath.Join(dir, "sub", "note.txt")
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/files/write", csrf, map[string]any{"path": file, "content": "initial text"})
	if status != http.StatusOK {
		t.Fatalf("write status = %d", status)
	}
	resp, err := client.Get(ts.URL + "/api/files/read?path=" + url.QueryEscape(file))
	if err != nil {
		t.Fatal(err)
	}
	var readRes struct {
		Content string `json:"content"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&readRes)
	resp.Body.Close()
	if readRes.Content != "initial text" {
		t.Errorf("read content = %q", readRes.Content)
	}

	resp, err = client.Get(ts.URL + "/api/files?path=" + url.QueryEscape(filepath.Join(dir, "sub")))
	if err != nil {
		t.Fatal(err)
	}
	var listRes struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if len(listRes.Entries) != 1 || listRes.Entries[0].Name != "note.txt" {
		t.Errorf("list entries = %+v", listRes.Entries)
	}

	// Multipart upload.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "upload.txt")
	_, _ = fw.Write([]byte("uploaded content"))
	_ = mw.Close()
	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/files/upload?dir="+url.QueryEscape(filepath.Join(dir, "sub")), &buf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("X-CSRF-Token", csrf)
	upResp, err := client.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d", upResp.StatusCode)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "sub", "upload.txt")); err != nil || string(data) != "uploaded content" {
		t.Errorf("uploaded file = %q err=%v", data, err)
	}

	// Download.
	dlResp, err := client.Get(ts.URL + "/api/files/download?path=" + url.QueryEscape(file))
	if err != nil {
		t.Fatal(err)
	}
	dlBody, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || string(dlBody) != "initial text" {
		t.Errorf("download status=%d body=%q", dlResp.StatusCode, dlBody)
	}
	if cd := dlResp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Errorf("content-disposition = %q", cd)
	}

	// Rename, chmod, protected delete, recursive delete.
	renamed := filepath.Join(dir, "sub", "renamed.txt")
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/files/rename", csrf, map[string]any{"path": file, "new_path": renamed})
	if status != http.StatusOK {
		t.Fatalf("rename status = %d", status)
	}
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/files/chmod", csrf, map[string]any{"path": renamed, "mode": "600"})
	if status != http.StatusOK {
		t.Fatalf("chmod status = %d", status)
	}
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/files/delete", csrf, map[string]any{"path": "/etc", "recursive": true})
	if status != http.StatusBadRequest {
		t.Errorf("protected delete status = %d, want 400", status)
	}
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/files/delete", csrf, map[string]any{"path": filepath.Join(dir, "sub"), "recursive": true})
	if status != http.StatusOK {
		t.Errorf("recursive delete status = %d", status)
	}
}

func TestDockerAndTaskValidationRoutes(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client, csrf := loginTestClient(t, ts.URL)
	status, out := doJSON(t, client, http.MethodGet, ts.URL+"/api/docker", "", nil)
	if status != http.StatusOK {
		t.Fatalf("docker status = %d", status)
	}
	if _, ok := out["available"]; !ok {
		t.Errorf("docker response missing available: %+v", out)
	}
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/docker/action", csrf, map[string]any{"id": "-bad", "action": "start"})
	if status != http.StatusBadRequest {
		t.Errorf("bad docker action status = %d, want 400", status)
	}
	// Task handlers validate before touching state files.
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/tasks/save", csrf, map[string]any{"name": "", "schedule": "* * * * *", "command": "true"})
	if status != http.StatusBadRequest {
		t.Errorf("empty task name status = %d, want 400", status)
	}
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/tasks/save", csrf, map[string]any{"name": "bad", "schedule": "99 * * * *", "command": "true"})
	if status != http.StatusBadRequest {
		t.Errorf("bad schedule status = %d, want 400", status)
	}
	status, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/tasks/delete", csrf, map[string]any{"id": "bad"})
	if status != http.StatusBadRequest {
		t.Errorf("bad task id status = %d, want 400", status)
	}
	status, _ = doJSON(t, client, http.MethodGet, ts.URL+"/api/tasks/log?id=bad", "", nil)
	if status != http.StatusBadRequest {
		t.Errorf("bad task log id status = %d, want 400", status)
	}
}
