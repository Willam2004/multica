package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureTaskTempDirUsesConfiguredRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "multica_tmp")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("create configured root: %v", err)
	}
	t.Setenv("MULTICA_AGENT_TEMP_BASE", root)
	t.Setenv("MULTICA_TASK_TEMP_ROOT", "")
	dir, lock, err := ensureTaskTempDir(t.TempDir(), "workspace", "task")
	if err != nil {
		t.Fatalf("ensureTaskTempDir() error = %v", err)
	}
	t.Cleanup(func() {
		_ = lock.Close()
		_ = os.RemoveAll(dir)
	})
	if filepath.Dir(dir) != root {
		t.Fatalf("task temp dir parent = %q, want %q", filepath.Dir(dir), root)
	}
	if mode := fileMode(t, dir).Perm(); mode != 0o700 {
		t.Fatalf("task temp dir mode = %o, want 700", mode)
	}
}

func TestEnsureTaskTempDirFallsBackToSystemTemp(t *testing.T) {
	t.Setenv("MULTICA_AGENT_TEMP_BASE", "")
	t.Setenv("MULTICA_TASK_TEMP_ROOT", "")
	dir, lock, err := ensureTaskTempDir(t.TempDir(), "workspace", "task")
	if err != nil {
		t.Fatalf("ensureTaskTempDir() error = %v", err)
	}
	t.Cleanup(func() {
		_ = lock.Close()
		_ = os.RemoveAll(dir)
	})
	if filepath.Dir(dir) != socketSafeTempBaseDir() {
		t.Fatalf("task temp dir parent = %q, want %q", filepath.Dir(dir), socketSafeTempBaseDir())
	}
}

func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}
	return info.Mode()
}
