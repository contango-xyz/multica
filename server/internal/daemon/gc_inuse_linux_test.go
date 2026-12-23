//go:build linux

package daemon

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/multica-ai/multica/server/internal/daemon/execenv"
)

// startIn starts `sleep` with its working directory dir, or (open != "") with
// cwd "/" and file open held open on fd 3. The process is killed at cleanup.
func startIn(t *testing.T, dir, open string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	cmd.Dir = dir
	if open != "" {
		cmd = exec.Command("sh", "-c", `exec 3<"$1"; exec sleep 60`, "sh", open)
		cmd.Dir = "/"
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	return cmd
}

// waitUsing polls until the probe sees the child (sh needs a moment to open fd 3).
func waitUsing(t *testing.T, dir string, pid int) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if got, busy := processUsingDir(dir); busy && got == pid {
			return
		}
		if _, err := os.Stat("/proc"); err != nil {
			t.Skip("no /proc")
		}
		exec.Command("sleep", "0.01").Run()
	}
	t.Fatalf("probe never saw pid %d using %s", pid, dir)
}

func TestProcessUsingDir_SeesCwdAndOpenFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cwdDir, fileDir, idle := filepath.Join(root, "cwd"), filepath.Join(root, "file"), filepath.Join(root, "idle")
	for _, d := range []string{cwdDir, fileDir, idle} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	held := filepath.Join(fileDir, "held.log")
	if err := os.WriteFile(held, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := startIn(t, cwdDir, "")
	b := startIn(t, "", held)
	waitUsing(t, cwdDir, a.Process.Pid)
	waitUsing(t, fileDir, b.Process.Pid)
	if pid, busy := processUsingDir(idle); busy {
		t.Fatalf("idle dir reported in use by pid %d", pid)
	}
}

// The sweeper must not remove a completed task's directory while another
// run is working inside it. Every mutating action must leave a busy
// directory alone and take it on a later pass once it is free.
func TestApplyGCAction_LeavesDirInUseForNextPass(t *testing.T) {
	t.Parallel()
	d := newGCTestDaemon(t, http.NewServeMux())
	taskDir := createTaskDir(t, d.cfg.WorkspacesRoot, "ws1", "busy", nil)
	workdir := filepath.Join(taskDir, "workdir")
	writeFile(t, filepath.Join(workdir, "payload.bin"), 64)

	child := startIn(t, workdir, "")
	waitUsing(t, taskDir, child.Process.Pid)

	stats := &gcStats{byPattern: map[string]int{}}
	if removed := d.applyGCAction(context.Background(), taskDir, gcActionClean, stats); removed != 0 {
		t.Fatalf("removed a directory a live process is using")
	}
	if stats.skipped != 1 || stats.cleaned != 0 {
		t.Fatalf("stats = skipped %d cleaned %d, want 1 and 0", stats.skipped, stats.cleaned)
	}
	if _, err := os.Stat(filepath.Join(workdir, "payload.bin")); err != nil {
		t.Fatalf("busy task dir was mutated: %v", err)
	}

	_ = child.Process.Kill()
	_, _ = child.Process.Wait()
	if removed := d.applyGCAction(context.Background(), taskDir, gcActionClean, &gcStats{byPattern: map[string]int{}}); removed != 1 {
		t.Fatalf("next pass after the process exited removed %d, want 1", removed)
	}
	if _, err := os.Stat(taskDir); !os.IsNotExist(err) {
		t.Fatal("task dir should be removed once nothing uses it")
	}
}

// Upstream's newer reclaim paths (session and memory stores, task temp dirs)
// ask the same probe before they delete.
func TestStoreAndTaskTempPrunesLeaveDirInUse(t *testing.T) {
	t.Parallel()
	d := newGCTestDaemon(t, http.NewServeMux())
	store := t.TempDir()
	child := startIn(t, store, "")
	waitUsing(t, store, child.Process.Pid)

	if _, ok := d.reserveStoreForDeletion(store); ok {
		t.Fatal("reserved a store a live process is using")
	}
	if execenv.TaskTempDirInUse == nil || !execenv.TaskTempDirInUse(store) {
		t.Fatal("the task temp prune does not see a directory in use")
	}

	_ = child.Process.Kill()
	_, _ = child.Process.Wait()
	commit, ok := d.reserveStoreForDeletion(store)
	if !ok {
		t.Fatal("a free store was not reserved")
	}
	commit()
}

// Every cleanup path reserves the task directory first, so the reservation is
// where a live process protects it: scheduled GC, disk quota and the storage API.
func TestTaskDirReservationLeavesDirInUse(t *testing.T) {
	t.Parallel()
	d := newGCTestDaemon(t, http.NewServeMux())
	taskDir := createTaskDir(t, d.cfg.WorkspacesRoot, "ws1", "busy", nil)
	workdir := filepath.Join(taskDir, "workdir")
	payload := filepath.Join(workdir, "node_modules", "payload.bin")
	writeFile(t, payload, 64)
	child := startIn(t, workdir, "")
	waitUsing(t, taskDir, child.Process.Pid)

	if _, ok := d.reserveEnvRootForGC(taskDir); ok {
		t.Fatal("reserved a task dir a live process is using")
	}
	rc := &gcRunContext{report: &ManualGCReport{}}
	if _, removed := d.evictQuotaTaskDir(context.Background(), taskDir, rc, "quota"); removed {
		t.Fatal("the disk quota removed a task dir a live process is using")
	}
	matcher := newArtifactMatcher(d.cfg.GCArtifactPatterns, nil)
	if n := d.evictQuotaArtifacts(context.Background(), taskDir, matcher, rc, &gcStats{byPattern: map[string]int{}}); n != 0 {
		t.Fatalf("the disk quota removed %d bytes of artifacts in use", n)
	}
	for _, mode := range []string{"artifacts", "delete"} {
		if res := d.cleanSingleTaskPath(context.Background(), taskDir, mode, true, false); res.Removed {
			t.Fatalf("storage clean %q changed a task dir a live process is using: %+v", mode, res)
		}
	}
	if _, err := os.Stat(payload); err != nil {
		t.Fatalf("busy task dir was mutated: %v", err)
	}

	_ = child.Process.Kill()
	_, _ = child.Process.Wait()
	release, ok := d.reserveEnvRootForGC(taskDir)
	if !ok {
		t.Fatal("a refused reservation must not stay held")
	}
	release()
}
