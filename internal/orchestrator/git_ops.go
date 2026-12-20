package orchestrator

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func gitRun(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// CurrentBranch returns the active branch name (or "HEAD" if detached).
func CurrentBranch(ctx context.Context, dir string) (string, error) {
	return gitRun(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
}

// HeadSHA returns the full HEAD commit SHA.
func HeadSHA(ctx context.Context, dir string) (string, error) {
	return gitRun(ctx, dir, "rev-parse", "HEAD")
}

// CreateWorktree creates a new isolated worktree + branch rooted at baseRef.
func CreateWorktree(ctx context.Context, repoRoot, wtPath, branch, baseRef string) error {
	_, err := gitRun(ctx, repoRoot, "worktree", "add", "-B", branch, wtPath, baseRef)
	return err
}

// RemoveWorktree removes a worktree cleanly (best effort).
func RemoveWorktree(ctx context.Context, repoRoot, wtPath string) error {
	_, err := gitRun(ctx, repoRoot, "worktree", "remove", "--force", wtPath)
	return err
}

// RebaseOnto rebases wtPath's current branch onto targetRef.
func RebaseOnto(ctx context.Context, wtPath, targetRef string) error {
	_, err := gitRun(ctx, wtPath, "rebase", targetRef)
	return err
}

// AbortRebase aborts an in-progress rebase (best effort).
func AbortRebase(ctx context.Context, wtPath string) {
	_, _ = gitRun(ctx, wtPath, "rebase", "--abort")
}

// FastForwardMerge fast-forwards repoRoot's current branch to commitOrBranch.
func FastForwardMerge(ctx context.Context, repoRoot, commitOrBranch string) error {
	_, err := gitRun(ctx, repoRoot, "merge", "--ff-only", commitOrBranch)
	return err
}

// CommitFiles stages the given paths and creates a commit if anything changed.
func CommitFiles(ctx context.Context, dir, message string, paths ...string) error {
	args := append([]string{"add", "--"}, paths...)
	if _, err := gitRun(ctx, dir, args...); err != nil {
		return err
	}
	status, err := gitRun(ctx, dir, "status", "--porcelain", "--")
	if err != nil || status == "" {
		return err
	}
	_, err = gitRun(ctx, dir, "commit", "-m", message)
	return err
}
