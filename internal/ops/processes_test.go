package ops

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestKillProcessRejectsUnsafeTargets(t *testing.T) {
	if _, err := KillProcess(1, "TERM"); err == nil || !strings.Contains(err.Error(), "PID 1") {
		t.Fatalf("expected PID 1 rejection, got %v", err)
	}
	if _, err := KillProcess(os.Getpid(), "TERM"); err == nil || !strings.Contains(err.Error(), "面板服务自身") {
		t.Fatalf("expected self protection, got %v", err)
	}
	if _, err := KillProcess(2, "SIGUSR1"); err == nil || !strings.Contains(err.Error(), "仅支持") {
		t.Fatalf("expected signal validation, got %v", err)
	}
	if _, err := KillProcess(0, "TERM"); err == nil {
		t.Fatal("expected invalid pid rejection")
	}
	if _, err := KillProcess(9999999, "TERM"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("expected missing process error, got %v", err)
	}
}

func TestStartProcessValidation(t *testing.T) {
	if _, err := StartProcess("   ", "/tmp"); err == nil || !strings.Contains(err.Error(), "请输入") {
		t.Fatalf("expected empty command rejection, got %v", err)
	}
	if _, err := StartProcess("true", "relative/dir"); err == nil || !strings.Contains(err.Error(), "绝对路径") {
		t.Fatalf("expected relative workdir rejection, got %v", err)
	}
	if _, err := StartProcess("true", "/definitely-not-a-real-dir-toolbox"); err == nil || !strings.Contains(err.Error(), "工作目录不存在") {
		t.Fatalf("expected missing workdir rejection, got %v", err)
	}
}

func TestStartProcessDetachedAndLogs(t *testing.T) {
	oldPath := processLogPath
	processLogPath = filepath.Join(t.TempDir(), "processes.log")
	t.Cleanup(func() { processLogPath = oldPath })

	workdir := t.TempDir()

	res, err := StartProcess("exec sleep 5", workdir)
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Kill(res.PID, syscall.SIGKILL) })
	if res.PID <= 1 {
		t.Fatalf("invalid pid %d", res.PID)
	}
	if !res.Alive {
		t.Fatalf("expected process to stay alive, result=%+v", res)
	}
	if res.Workdir != workdir {
		t.Fatalf("workdir = %q, want %q", res.Workdir, workdir)
	}
	if !strings.Contains(res.Message, "PID") {
		t.Fatalf("unexpected message %q", res.Message)
	}

	quick, err := StartProcess("printf 'detached-output-ok\\n'", workdir)
	if err != nil {
		t.Fatalf("start printf: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		logs := ProcessLogs(100)
		if strings.Contains(logs.Content, "detached-output-ok") {
			if !strings.Contains(logs.Content, "$ printf 'detached-output-ok") {
				t.Fatalf("log header missing: %q", logs.Content)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("detached output not found in log: %q", logs.Content)
		}
		time.Sleep(40 * time.Millisecond)
	}
	if quick.PID <= 1 {
		t.Fatalf("invalid quick pid %d", quick.PID)
	}

	killRes, err := KillProcess(res.PID, "TERM")
	if err != nil {
		t.Fatalf("kill sleep: %v", err)
	}
	if !killRes.OK || killRes.Signal != "SIGTERM" {
		t.Fatalf("unexpected kill result %+v", killRes)
	}
	deadline = time.Now().Add(2 * time.Second)
	for processAlive(res.PID) && time.Now().Before(deadline) {
		time.Sleep(30 * time.Millisecond)
	}
}

func TestProcessLogsMissingFile(t *testing.T) {
	oldPath := processLogPath
	processLogPath = filepath.Join(t.TempDir(), "missing.log")
	t.Cleanup(func() { processLogPath = oldPath })
	logs := ProcessLogs(20)
	if !strings.Contains(logs.Content, "暂无手动启动日志") {
		t.Fatalf("unexpected missing log content: %q", logs.Content)
	}
}
