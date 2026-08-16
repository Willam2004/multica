package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureTaskTempDirUsesConfiguredRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "multica_tmp")
	dir, err := ensureTaskTempDir(root, "workspace", "task")
	if err != nil {
		t.Fatalf("ensureTaskTempDir() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if filepath.Dir(dir) != root {
		t.Fatalf("task temp dir parent = %q, want %q", filepath.Dir(dir), root)
	}
	if mode := fileMode(t, dir).Perm(); mode != 0o700 {
		t.Fatalf("task temp dir mode = %o, want 700", mode)
	}
}

func TestEnsureTaskTempDirFallsBackToSystemTemp(t *testing.T) {
	dir, err := ensureTaskTempDir("", "workspace", "task")
	if err != nil {
		t.Fatalf("ensureTaskTempDir() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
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
