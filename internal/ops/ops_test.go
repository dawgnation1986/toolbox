package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHumanBytes(t *testing.T) {
	if got := HumanBytes(512); got != "512 B" {
		t.Errorf("got %q", got)
	}
	if got := HumanBytes(1536); !strings.Contains(got, "1.5 KiB") {
		t.Errorf("got %q", got)
	}
}

func TestDiskUsageAndLargeFiles(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "big")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(sub, "large.bin")
	if err := os.WriteFile(big, make([]byte, 2*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "small.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	du, err := DiskUsage(dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if du.TotalBytes == 0 || len(du.Entries) == 0 {
		t.Fatalf("disk usage empty: %+v", du)
	}
	if du.Entries[0].Path != sub {
		t.Errorf("top entry = %q, want %q", du.Entries[0].Path, sub)
	}
	lf, err := LargeFiles(dir, 1024*1024, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(lf.Entries) != 1 || lf.Entries[0].Path != big || lf.Entries[0].Bytes != 2*1024*1024 {
		t.Errorf("large files = %+v", lf.Entries)
	}
	if _, err := DiskUsage(filepath.Join(dir, "missing"), 5); err == nil {
		t.Error("expected error for missing dir")
	}
	if _, err := LargeFiles(filepath.Join(dir, "small.txt"), 1, 5); err == nil {
		t.Error("expected error for non-dir")
	}
}

func TestParseSSHConfigInclude(t *testing.T) {
	dir := t.TempDir()
	inc := filepath.Join(dir, "10-custom.conf")
	if err := os.WriteFile(inc, []byte("PermitRootLogin no\nPasswordAuthentication no\nMaxAuthTries 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "sshd_config")
	content := "# comment\nInclude " + inc + "\nPort 2202\nPermitRootLogin yes\nMaxAuthTries 9\n"
	if err := os.WriteFile(main, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	ports := map[string]bool{}
	parseSSHConfig(main, 0, values, ports)
	if values["permitrootlogin"] != "no" || values["passwordauthentication"] != "no" {
		t.Errorf("first value should win, got %+v", values)
	}
	if values["maxauthtries"] != "3" {
		t.Errorf("maxauthtries = %q", values["maxauthtries"])
	}
	if !ports["2202"] || len(ports) != 1 {
		t.Errorf("ports = %+v", ports)
	}
}

func TestBackupCreateListRestore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOOLBOX_BACKUP_DIR", filepath.Join(dir, "backups"))
	cfg := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfg, []byte(`{"panel":{"enabled":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := CreateBackup(cfg, "1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(b.Path); err != nil || st.Size() == 0 {
		t.Fatalf("backup missing: %v", err)
	}
	list := ListBackups()
	if len(list) != 1 || list[0].Name != b.Name {
		t.Fatalf("list = %+v", list)
	}
	// 破坏原配置后恢复
	if err := os.WriteFile(cfg, []byte(`broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreBackup(b.Path, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(restored, cfg) {
		t.Errorf("restored = %q", restored)
	}
	got, _ := os.ReadFile(cfg)
	if !strings.Contains(string(got), `"enabled":true`) {
		t.Errorf("config not restored: %s", got)
	}
}

func TestCheckupAndSiteEnvRun(t *testing.T) {
	rep := Checkup()
	if rep.Score < 0 || rep.Score > 100 || rep.Grade == "" || len(rep.Issues) == 0 {
		t.Fatalf("invalid checkup: %+v", rep)
	}
	env := SiteEnv()
	if env.Services == nil || env.SiteDirs == nil {
		t.Fatalf("nil slices: %+v", env)
	}
	ssh := SSHAudit()
	if len(ssh.Ports) == 0 || len(ssh.Issues) == 0 {
		t.Fatalf("invalid ssh audit: %+v", ssh)
	}
	logs := SystemLogs(10)
	if logs.Source == "" {
		t.Fatalf("invalid logs: %+v", logs)
	}
}
