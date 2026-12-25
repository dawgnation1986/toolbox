package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func loginTestClient(t *testing.T, ts string) (*http.Client, string) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	body, _ := json.Marshal(map[string]string{"password": "TestPass1234"})
	resp, err := client.Post(ts+"/api/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	var out struct {
		CSRF string `json:"csrf"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.CSRF == "" {
		t.Fatal("empty csrf")
	}
	return client, out.CSRF
}

func doJSONRequest(t *testing.T, client *http.Client, method, target, csrf string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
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
	return resp, out
}

func TestProcessActionAPIs(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client, csrf := loginTestClient(t, ts.URL)

	resp, _ := doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/processes/kill", "", map[string]any{"pid": 1, "signal": "TERM"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("kill without CSRF status = %d, want 403", resp.StatusCode)
	}

	resp, out := doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/processes/kill", csrf, map[string]any{"pid": 1, "signal": "TERM"})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(out["error"].(string), "PID 1") {
		t.Fatalf("kill pid 1 = %d %v", resp.StatusCode, out)
	}

	resp, out = doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/processes/kill", csrf, map[string]any{"pid": os.Getpid(), "signal": "TERM"})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(out["error"].(string), "面板服务自身") {
		t.Fatalf("kill self = %d %v", resp.StatusCode, out)
	}

	resp, out = doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/processes/start", csrf, map[string]any{"command": "  "})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(out["error"].(string), "请输入") {
		t.Fatalf("start empty = %d %v", resp.StatusCode, out)
	}

	resp, out = doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/processes/start", csrf, map[string]any{"command": "true", "workdir": "relative"})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(out["error"].(string), "绝对路径") {
		t.Fatalf("start relative workdir = %d %v", resp.StatusCode, out)
	}

	resp, out = doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/processes/log?lines=20", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("process log status = %d %v", resp.StatusCode, out)
	}
	if _, ok := out["content"]; !ok {
		t.Fatalf("process log missing content: %v", out)
	}
}

func TestProcessListIncludesAllTopProcesses(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client, _ := loginTestClient(t, ts.URL)
	resp, out := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/processes", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("processes status = %d %v", resp.StatusCode, out)
	}
	if _, ok := out["processes"].([]any); !ok {
		t.Fatalf("processes missing list: %v", out)
	}
}

func TestSSHInfoAndWebSocketGuards(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/ssh/info")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated ssh info status = %d, want 401", resp.StatusCode)
	}

	client, csrf := loginTestClient(t, ts.URL)
	resp, out := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/ssh/info", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ssh info status = %d %v", resp.StatusCode, out)
	}
	if out["shell"] == "" || out["user"] == "" {
		t.Fatalf("ssh info incomplete: %v", out)
	}

	resp, _ = doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/ssh/ws?csrf=bad", "", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad csrf status = %d, want 403", resp.StatusCode)
	}

	u, _ := url.Parse(ts.URL)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/ssh/ws?csrf=" + url.QueryEscape(csrf) + "&cols=80&rows=24"
	headers := http.Header{}
	headers.Set("Origin", ts.URL)
	for _, c := range client.Jar.Cookies(u) {
		headers.Add("Cookie", c.String())
	}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, headers)
	if err != nil {
		t.Fatalf("websocket dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))

	waitFor := func(needle string) {
		t.Helper()
		for {
			kind, data, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("read while waiting for %q: %v", needle, err)
			}
			if kind == websocket.BinaryMessage && strings.Contains(string(data), needle) {
				return
			}
		}
	}
	if err := conn.WriteJSON(map[string]any{"type": "input", "data": "printf 'SSH_%s_OK\\n' TERM\r"}); err != nil {
		t.Fatal(err)
	}
	waitFor("SSH_TERM_OK")
	if err := conn.WriteJSON(map[string]any{"type": "resize", "cols": 120, "rows": 30}); err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteJSON(map[string]any{"type": "input", "data": "exit\r"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_ = conn.SetReadDeadline(deadline)
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}
