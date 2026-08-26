package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"
)

// Caps keep the snapshot cheap. It is appended to the per-turn prompt after
// the cached prefix (MUL-5377), so every byte is paid once per turn — but a
// runaway workdir (monorepo diff, dependency dump) must not dwarf the actual
// instructions.
const (
	priorWorkdirStatusLineLimit = 40
	priorWorkdirDiffLineLimit   = 20
	priorWorkdirLogLineLimit    = 5
	priorWorkdirMaxBytes        = 6 * 1024
	priorWorkdirGitTimeout      = 5 * time.Second
)

// attachPriorWorkdirState snapshots the reused workdir's git state onto the
// task when the prior conversation could not be resumed. A reused workdir
// with a fresh session is the worst-of-both case: the files carry the prior
// run's work but the agent has no memory of it, so cold-start runs spend
// their opening minutes re-exploring state that `git status` states in one
// call. The snapshot is rendered by perTurnContextBlocks; it stays empty (and
// costs nothing) when the session resumes or the workdir is fresh.
func attachPriorWorkdirState(task *Task, workDir string, taskLog *slog.Logger) {
	if task.PriorWorkDir == "" || task.PriorSessionID != "" || task.PriorWorkdirState != "" {
		return
	}
	snap := workdirStateSnapshot(workDir)
	if snap == "" {
		return
	}
	task.PriorWorkdirState = snap
	taskLog.Info("attached prior workdir state for fresh session on reused workdir", "bytes", len(snap))
}

// workdirStateSnapshot renders a bounded git view of workDir: uncommitted
// changes (status), their size (diff --stat), and where the branch sits
// (log). Returns "" when workDir is not a git checkout or git is unusable —
// the snapshot is an optimization, never a reason to fail the run.
func workdirStateSnapshot(workDir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), priorWorkdirGitTimeout)
	defer cancel()

	status, err := gitIn(ctx, workDir, "status", "--porcelain=v1")
	if err != nil {
		return ""
	}
	diffStat, _ := gitIn(ctx, workDir, "diff", "HEAD", "--stat")
	headLog, _ := gitIn(ctx, workDir, "log", "--oneline", "-5")

	var b strings.Builder
	b.WriteString("```\n$ git status --porcelain\n")
	if trimmed := strings.TrimRight(status, "\n"); trimmed == "" {
		b.WriteString("(clean — no uncommitted changes)\n")
	} else {
		b.WriteString(capLines(trimmed, priorWorkdirStatusLineLimit))
	}
	if trimmed := strings.TrimRight(diffStat, "\n"); trimmed != "" {
		b.WriteString("\n$ git diff HEAD --stat\n")
		b.WriteString(capLines(trimmed, priorWorkdirDiffLineLimit))
	}
	if trimmed := strings.TrimRight(headLog, "\n"); trimmed != "" {
		b.WriteString("\n$ git log --oneline -5\n")
		b.WriteString(capLines(trimmed, priorWorkdirLogLineLimit))
	}
	b.WriteString("```\n")

	out := b.String()
	if len(out) > priorWorkdirMaxBytes {
		out = out[:priorWorkdirMaxBytes]
		out = out[:strings.LastIndex(out, "\n")+1]
		out += "…(snapshot truncated)\n```\n"
	}
	return out
}

// capLines returns s verbatim (plus trailing newline) when it fits in limit
// lines, else the first limit lines plus an omission trailer.
func capLines(s string, limit int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= limit {
		return s + "\n"
	}
	return strings.Join(lines[:limit], "\n") + fmt.Sprintf("\n…(%d more lines omitted)\n", len(lines)-limit)
}

func gitIn(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "--no-pager", "-C", dir}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0", "PAGER=cat")
	out, err := cmd.Output()
	return string(out), err
}
