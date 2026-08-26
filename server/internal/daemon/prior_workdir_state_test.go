package daemon

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=test@example.com", "-c", "user.name=test", "-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func newTestGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runTestGit(t, dir, "init")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, dir, "add", "a.txt")
	runTestGit(t, dir, "commit", "-m", "base")
	return dir
}

func TestWorkdirStateSnapshotDirtyRepo(t *testing.T) {
	dir := newTestGitRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b_test.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap := workdirStateSnapshot(dir)
	for _, want := range []string{
		"$ git status --porcelain",
		"a.txt",
		"b_test.txt",
		"$ git diff HEAD --stat",
		"$ git log --oneline -5",
		"base",
	} {
		if !strings.Contains(snap, want) {
			t.Errorf("snapshot missing %q:\n%s", want, snap)
		}
	}
}

func TestWorkdirStateSnapshotCleanRepo(t *testing.T) {
	dir := newTestGitRepo(t)
	snap := workdirStateSnapshot(dir)
	if !strings.Contains(snap, "(clean — no uncommitted changes)") {
		t.Errorf("clean repo snapshot should say clean:\n%s", snap)
	}
	if strings.Contains(snap, "$ git diff HEAD --stat") {
		t.Errorf("clean repo snapshot should omit the empty diff --stat section:\n%s", snap)
	}
}

func TestWorkdirStateSnapshotNonRepo(t *testing.T) {
	if snap := workdirStateSnapshot(t.TempDir()); snap != "" {
		t.Errorf("non-repo snapshot = %q, want empty", snap)
	}
}

func TestCapLinesOmitsOverflow(t *testing.T) {
	lines := make([]string, priorWorkdirStatusLineLimit+5)
	for i := range lines {
		lines[i] = fmt.Sprintf("M file%d", i)
	}
	out := capLines(strings.Join(lines, "\n"), priorWorkdirStatusLineLimit)
	if !strings.Contains(out, "(5 more lines omitted)") {
		t.Errorf("capLines missing omission trailer:\n%s", out)
	}
	if strings.Contains(out, fmt.Sprintf("M file%d", priorWorkdirStatusLineLimit)) {
		t.Errorf("capLines kept a line past the limit:\n%s", out)
	}
}

func TestAttachPriorWorkdirStateGuards(t *testing.T) {
	dir := newTestGitRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	noPrior := &Task{IssueID: "i-1"}
	attachPriorWorkdirState(noPrior, dir, slog.Default())
	if noPrior.PriorWorkdirState != "" {
		t.Fatal("task without PriorWorkDir must not get a snapshot")
	}

	resumed := &Task{IssueID: "i-1", PriorWorkDir: dir, PriorSessionID: "sess-1"}
	attachPriorWorkdirState(resumed, dir, slog.Default())
	if resumed.PriorWorkdirState != "" {
		t.Fatal("resumed session must not get a snapshot: the session already carries the state")
	}

	already := &Task{IssueID: "i-1", PriorWorkDir: dir, PriorWorkdirState: "existing"}
	attachPriorWorkdirState(already, dir, slog.Default())
	if already.PriorWorkdirState != "existing" {
		t.Fatal("attach must not overwrite an existing snapshot")
	}
}

func TestAttachPriorWorkdirStateAttachesOnColdSession(t *testing.T) {
	dir := newTestGitRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	task := &Task{IssueID: "i-1", PriorWorkDir: dir}
	attachPriorWorkdirState(task, dir, slog.Default())
	if task.PriorWorkdirState == "" {
		t.Fatal("cold session on a reused workdir must get a snapshot")
	}
}

func TestBuildPromptRendersPriorWorkdirState(t *testing.T) {
	out := BuildPrompt(Task{IssueID: "issue-1", PriorWorkDir: "/x", PriorWorkdirState: "```\nM server/foo.go\n```\n"}, "claude")
	for _, want := range []string{"## Prior work state (reused workdir, fresh session)", "M server/foo.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("prompt missing %q:\n%s", want, out)
		}
	}

	plain := BuildPrompt(Task{IssueID: "issue-1"}, "claude")
	if strings.Contains(plain, "## Prior work state") {
		t.Error("prompt without a snapshot must not carry the prior work state block")
	}
}

func TestBuildCommentPromptCarriesDuplicateDispatchRule(t *testing.T) {
	out := BuildPrompt(Task{IssueID: "i-1", TriggerCommentID: "c-1", TriggerCommentContent: "do the thing"}, "claude")
	if !strings.Contains(out, "Duplicate-dispatch rule") {
		t.Errorf("comment prompt missing duplicate-dispatch rule:\n%s", out)
	}
}
