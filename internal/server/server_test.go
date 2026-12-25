package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dawgnation1986/toolbox/internal/auth"
	"github.com/dawgnation1986/toolbox/internal/config"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(New(testConfig(t), "test"))
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	hash, err := auth.HashPassword("TestPass1234")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Panel.Enabled = true
	cfg.Panel.Port = 8848
	cfg.Panel.PasswordHash = hash
	cfg.Panel.SessionKey = "test-session-key"
	return cfg
}

func TestLoginSessionAndCSRF(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, err := client.Get(ts.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	var sess map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&sess)
	resp.Body.Close()
	if sess["authenticated"] != false {
		t.Fatalf("expected unauthenticated session, got %v", sess)
	}

	login := func(password string) (*http.Response, map[string]any) {
		body, _ := json.Marshal(map[string]string{"password": password})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(r.Body).Decode(&out)
		r.Body.Close()
		return r, out
	}

	r, _ := login("bad-password")
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d, want 401", r.StatusCode)
	}

	r, out := login("TestPass1234")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", r.StatusCode)
	}
	csrf, _ := out["csrf"].(string)
	if csrf == "" {
		t.Fatal("login did not return csrf token")
	}

	// Protected GET works with the session cookie.
	resp, err = client.Get(ts.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(resp.Body).Decode(&sess)
	resp.Body.Close()
	if sess["authenticated"] != true {
		t.Fatalf("expected authenticated session, got %v", sess)
	}

	// POST without CSRF token is rejected.
	body := bytes.NewReader([]byte(`{"host":"example.com","type":"A"}`))
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/tools/dns", body)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST without CSRF status = %d, want 403", resp.StatusCode)
	}

	// POST with CSRF token is accepted.
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/tools/tcp", bytes.NewReader([]byte(`{"host":"127.0.0.1","port":1,"timeout_ms":500}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var tcp map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&tcp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("TCP tool status = %d, want 200", resp.StatusCode)
	}
	if tcp["ok"] != false {
		t.Fatalf("expected closed port result, got %v", tcp)
	}

	// Logout invalidates the session.
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/logout", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout status = %d, want 200", resp.StatusCode)
	}
	resp, _ = client.Get(ts.URL + "/api/ports")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ports after logout status = %d, want 401", resp.StatusCode)
	}
}

func TestSecurityHeadersAndStatic(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("missing CSP header")
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff header")
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("index cache-control = %q", resp.Header.Get("Cache-Control"))
	}
}

func TestMonacoStaticAssetsAndCSP(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/monaco/vs/loader.js")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("monaco loader status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("monaco loader content-type = %q", resp.Header.Get("Content-Type"))
	}
	if len(body) == 0 {
		t.Fatal("monaco loader body is empty")
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "worker-src 'self' blob:") {
		t.Fatalf("CSP missing worker-src blob allowance: %q", csp)
	}

	indexResp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	indexBody, _ := io.ReadAll(indexResp.Body)
	indexResp.Body.Close()
	if !strings.Contains(string(indexBody), "/monaco/vs/loader.js") {
		t.Fatal("index page does not reference Monaco loader")
	}
	if !strings.Contains(string(indexBody), "file-editor-monaco") {
		t.Fatal("index page does not contain Monaco editor container")
	}
}
