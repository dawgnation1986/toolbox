package ops

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMonitorSample(t *testing.T) {
	s1 := MonitorSample()
	if s1.Cores <= 0 {
		t.Errorf("cores = %d", s1.Cores)
	}
	if s1.Memory.Total == 0 {
		t.Errorf("memory total = 0")
	}
	if s1.Disk.Total == 0 || s1.Disk.Mount != "/" {
		t.Errorf("disk = %+v", s1.Disk)
	}
	if s1.CPUPercent < 0 || s1.CPUPercent > 100 {
		t.Errorf("cpu percent = %v", s1.CPUPercent)
	}
	time.Sleep(260 * time.Millisecond)
	s2 := MonitorSample()
	if s2.Timestamp < s1.Timestamp {
		t.Errorf("timestamp went backwards")
	}
	if s2.Net.RxRate < 0 || s2.Net.TxRate < 0 {
		t.Errorf("negative net rate: %+v", s2.Net)
	}
}

func TestFileManagerOperations(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := ListFiles(dir, false, 100)
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 0 {
		t.Errorf("hidden file should be filtered, got total %d", list.Total)
	}
	hiddenList, err := ListFiles(dir, true, 100)
	if err != nil || hiddenList.Total != 1 {
		t.Fatalf("hidden list = %+v err=%v", hiddenList, err)
	}

	sub := filepath.Join(dir, "sub")
	if _, err := MakeDir(sub); err != nil {
		t.Fatal(err)
	}
	if _, err := MakeDir(sub); err == nil {
		t.Error("expected duplicate mkdir error")
	}
	file := filepath.Join(sub, "hello.txt")
	if _, err := CreateFile(file); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteTextFile(file, "hello 世界\n"); err != nil {
		t.Fatal(err)
	}
	content, err := ReadTextFile(file, MaxEditableFileSize)
	if err != nil {
		t.Fatal(err)
	}
	if content.Content != "hello 世界\n" {
		t.Errorf("content = %q", content.Content)
	}
	if _, err := WriteTextFile(file, "changed"); err != nil {
		t.Fatal(err)
	}
	entry, err := ChmodPath(file, "600")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Mode != "-rw-------" {
		t.Errorf("mode after chmod = %q", entry.Mode)
	}
	if _, err := ChmodPath(file, "999"); err == nil {
		t.Error("expected invalid mode error")
	}

	binary := filepath.Join(sub, "a.bin")
	if err := os.WriteFile(binary, []byte{0, 1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadTextFile(binary, MaxEditableFileSize); err == nil {
		t.Error("expected binary file rejection")
	}

	uploaded, err := SaveUpload(sub, "up.txt", strings.NewReader("upload body"), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if uploaded.Size != int64(len("upload body")) {
		t.Errorf("uploaded size = %d", uploaded.Size)
	}
	if _, err := SaveUpload(sub, "up.txt", strings.NewReader("again"), 1024); err == nil {
		t.Error("expected duplicate upload error")
	}
	if _, err := SaveUpload(sub, "big.txt", bytes.NewReader(bytes.Repeat([]byte("a"), 20)), 10); err == nil {
		t.Error("expected upload limit error")
	}

	renamed := filepath.Join(sub, "renamed.txt")
	if _, err := RenamePath(file, renamed); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveDownloadFile(renamed); err != nil {
		t.Fatal(err)
	}
	if err := DeletePath(sub, false); err == nil {
		t.Error("expected non-empty directory delete error")
	}
	if err := DeletePath(sub, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sub); !os.IsNotExist(err) {
		t.Errorf("expected dir removed, stat err=%v", err)
	}
	if err := DeletePath("/", true); err == nil {
		t.Error("root path must be protected")
	}
	if err := DeletePath("/etc", true); err == nil {
		t.Error("system directory must be protected")
	}
	if _, err := ListFiles("relative/path", false, 10); err == nil {
		t.Error("expected absolute path error")
	}
}

func TestCronScheduleValidation(t *testing.T) {
	valid := []string{"* * * * *", "*/5 * * * *", "0 3 * * *", "0 3 * * 1", "15,45 8-18 * * 1-5", "0 0 1,15 * *", "*/10 0-23/2 1-31 1-12 0-7"}
	for _, s := range valid {
		if err := ValidateCronSchedule(s); err != nil {
			t.Errorf("valid schedule %q rejected: %v", s, err)
		}
	}
	invalid := []string{"", "* * * *", "60 * * * *", "* 24 * * *", "* * 32 * *", "* * * 13 *", "* * * * 8", "*/0 * * * *", "5-1 * * * *", "abc * * * *"}
	for _, s := range invalid {
		if err := ValidateCronSchedule(s); err == nil {
			t.Errorf("invalid schedule %q accepted", s)
		}
	}
}

func TestTaskLifecycle(t *testing.T) {
	oldState, oldCron, oldLogs := taskStatePath, taskCronPath, taskLogDir
	dir := t.TempDir()
	taskStatePath = filepath.Join(dir, "tasks.json")
	taskCronPath = filepath.Join(dir, "cron", "toolbox-tasks")
	taskLogDir = filepath.Join(dir, "logs")
	defer func() {
		taskStatePath, taskCronPath, taskLogDir = oldState, oldCron, oldLogs
	}()

	tasks, err := ListTasks()
	if err != nil || len(tasks) != 0 {
		t.Fatalf("initial tasks = %+v err=%v", tasks, err)
	}
	saved, err := SaveTask(CronTask{Name: "hello", Schedule: "*/5 * * * *", Command: "printf hello-task", Workdir: dir, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || !saved.Enabled || saved.LastStatus != "never" {
		t.Fatalf("saved = %+v", saved)
	}
	cronContent, err := os.ReadFile(taskCronPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cronContent), "*/5 * * * *") || !strings.Contains(string(cronContent), "task run "+saved.ID) {
		t.Errorf("cron file = %q", string(cronContent))
	}

	res, err := RunTask(saved.ID, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.ExitCode != 0 || !strings.Contains(res.Output, "hello-task") {
		t.Errorf("run result = %+v", res)
	}
	if _, err := SetTaskEnabled(saved.ID, false); err != nil {
		t.Fatal(err)
	}
	cronContent, _ = os.ReadFile(taskCronPath)
	if strings.Contains(string(cronContent), saved.ID) {
		t.Errorf("disabled task still in cron file: %q", string(cronContent))
	}

	failTask, err := SaveTask(CronTask{Name: "fail", Schedule: "0 1 * * *", Command: "echo boom; exit 3", Workdir: dir, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	failRes, err := RunTask(failTask.ID, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if failRes.OK || failRes.ExitCode != 3 {
		t.Errorf("fail result = %+v", failRes)
	}
	logRes, err := TaskLog(failTask.ID, 50)
	if err != nil || !strings.Contains(logRes.Content, "boom") {
		t.Errorf("log = %+v err=%v", logRes, err)
	}
	list, _ := ListTasks()
	if len(list) != 2 {
		t.Errorf("task count = %d", len(list))
	}
	if err := DeleteTask(failTask.ID); err != nil {
		t.Fatal(err)
	}
	if err := DeleteTask(failTask.ID); err == nil {
		t.Error("expected delete missing task error")
	}
	list, _ = ListTasks()
	if len(list) != 1 {
		t.Errorf("task count after delete = %d", len(list))
	}
}

func TestDockerWithFakeCLI(t *testing.T) {
	binDir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
  version) echo "27.1.0" ;;
  ps) echo '{"ID":"abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789","Names":"web","Image":"nginx:latest","State":"running","Status":"Up 2 hours","Ports":"0.0.0.0:80->80/tcp","CreatedAt":"2026-01-01 00:00:00 +0800 CST","RunningFor":"2 hours ago","Command":"nginx"}' ;;
  images) echo '{"ID":"sha256:1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef","Repository":"nginx","Tag":"latest","Size":"187MB","CreatedSince":"2 weeks ago"}' ;;
  logs) echo "hello docker log" ;;
  *) echo "ok $*" ;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))

	ov := DockerOverview()
	if !ov.Available || ov.Version != "27.1.0" {
		t.Fatalf("overview unavailable: %+v", ov)
	}
	if len(ov.Containers) != 1 || !ov.Containers[0].Running || ov.Containers[0].Name != "web" {
		t.Errorf("containers = %+v", ov.Containers)
	}
	if ov.Counts.Running != 1 || ov.Counts.Containers != 1 {
		t.Errorf("counts = %+v", ov.Counts)
	}
	if len(ov.Images) != 1 || ov.Images[0].ShortID != "1234567890ab" {
		t.Errorf("images = %+v", ov.Images)
	}
	logs, err := DockerLogs("abcdef", 50)
	if err != nil || !strings.Contains(logs.Content, "hello docker log") {
		t.Errorf("logs = %+v err=%v", logs, err)
	}
	out, err := DockerAction("abcdef", "start")
	if err != nil || !strings.Contains(out, "start abcdef") {
		t.Errorf("action out = %q err=%v", out, err)
	}
	if _, err := DockerAction("-bad", "start"); err == nil {
		t.Error("expected invalid ref error")
	}
	if _, err := DockerAction("abcdef", "explode"); err == nil {
		t.Error("expected unsupported action error")
	}
	if _, err := DockerPull("-bad"); err == nil {
		t.Error("expected invalid image error")
	}
	if out, err := DockerPrune("containers"); err != nil || !strings.Contains(out, "container prune -f") {
		t.Errorf("prune = %q err=%v", out, err)
	}
}
