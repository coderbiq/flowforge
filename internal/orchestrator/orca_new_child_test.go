package orchestrator

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/orca"
)

func TestOrcaNewChildLifecycleReviewReuseAndRemove(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/done.flag\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	childDir := filepath.Join(t.TempDir(), "orca-child-01")
	if r, err := filepath.EvalSymlinks(filepath.Dir(childDir)); err == nil {
		childDir = filepath.Join(r, "orca-child-01")
	}
	childSel := "repo-1::" + childDir

	attempt := 0
	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if strings.HasPrefix(req.TaskTitle, "01:") {
			attempt++
			if attempt == 1 {
				if req.Worktree != "new-child" || req.BaseBranch != "main" || req.Name != "demo-01" || req.Setup != "run" || req.On != "local" {
					t.Errorf("attempt 1 expected local new-child with creation flags, got %+v", req)
				}
				if err := CreateWorktree(context.Background(), dir, childDir, "ff/demo/01", "main"); err != nil {
					return nil, err
				}
				// Omit WorktreePath & Branch so WorktreeShow must resolve them!
				return &orca.WorkerStartReceipt{Worktree: childSel}, nil
			}
			// Attempt 2 must reuse existing child selector without creation flags.
			if req.Worktree != childSel || req.BaseBranch != "" || req.Name != "" || req.Setup != "" {
				t.Errorf("attempt 2 expected existing child selector without creation flags, got %+v", req)
			}
			commitFile(t, childDir, "pkg/a/done.flag", "ok\n", "fix 01")
			return &orca.WorkerStartReceipt{Worktree: childSel}, nil
		}
		if strings.HasPrefix(req.TaskTitle, "Review 01") {
			if req.Worktree != childSel || req.BaseBranch != "" || req.Name != "" || req.Setup != "" {
				t.Errorf("reviewer expected same visible child selector without creation flags, got %+v", req)
			}
			return &orca.WorkerStartReceipt{Worktree: childSel}, nil
		}
		return nil, nil
	}
	mock.onWorktreeShow = func(env, selector string) (*orca.WorktreeInfo, error) {
		if env != "local" || selector != childSel {
			t.Errorf("unexpected WorktreeShow(%q, %q)", env, selector)
		}
		return &orca.WorktreeInfo{ID: childSel, Path: childDir, Branch: "ff/demo/01"}, nil
	}

	var dryBuf bytes.Buffer
	eng := &Engine{
		ProjectRoot:     dir,
		Config:          loadCfg(t, dir),
		Orca:            mock,
		Out:             &dryBuf,
		OrcaWorkspaceID: "repo-1::" + dir,
	}

	dryRep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", DryRun: true})
	if err != nil || dryRep.Status != "dry-run" {
		t.Fatalf("dry-run failed: %v %+v", err, dryRep)
	}
	if !strings.Contains(dryBuf.String(), "worktree=isolated (orca:new-child)") {
		t.Fatalf("expected dry-run to advertise orca:new-child, got:\n%s", dryBuf.String())
	}

	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("expected completion via orca new-child, got rep=%+v err=%v", rep, err)
	}
	// Bare external worktree must NOT exist.
	bareWT := filepath.Join(RunDir(dir, "2026/12/demo"), "worktrees", "01")
	if _, err := os.Stat(bareWT); !os.IsNotExist(err) {
		t.Fatalf("expected no bare external worktree created at %s", bareWT)
	}
	// Must have called WorktreeRemove on childSel.
	if len(mock.removedWorktrees) != 1 || mock.removedWorktrees[0] != childSel {
		t.Fatalf("expected WorktreeRemove(%q), got %v", childSel, mock.removedWorktrees)
	}
	// Merged content must be in integration branch (dir).
	if _, err := os.Stat(filepath.Join(dir, "pkg", "a", "done.flag")); err != nil {
		t.Fatalf("expected pkg/a/done.flag merged into main: %v", err)
	}
}

func TestOrcaNewChildFallbackAndRemoveFallback(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte(`version: "6.0.0"
docs_dir: ff-wiki
orca:
  isolated_backend: orca
routing:
  backend:
    agent: codex
    model: gpt-6.2-sol
    env: local
    fallback:
      agent: pi
      model: magpie/group/pro
      env: local
`), 0o644)
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	childDir := filepath.Join(t.TempDir(), "orca-child-fb")
	if r, err := filepath.EvalSymlinks(filepath.Dir(childDir)); err == nil {
		childDir = filepath.Join(r, "orca-child-fb")
	}
	childSel := "repo-1::" + childDir

	fail429 := true
	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if fail429 {
			fail429 = false
			if req.Worktree != "new-child" || req.Name != "demo-01" {
				t.Errorf("primary expected new-child demo-01, got %+v", req)
			}
			return nil, orca.ClassifyError("worker-start", "HTTP 429 Too Many Requests", errors.New("exit 1"))
		}
		if req.Worktree != "new-child" || req.Name != "demo-01-fb" {
			t.Errorf("fallback expected new-child demo-01-fb, got %+v", req)
		}
		if err := CreateWorktree(context.Background(), dir, childDir, "ff/demo/01-fb", "main"); err != nil {
			return nil, err
		}
		commitFile(t, childDir, "pkg/a/a.txt", "from fb\n", "fb")
		return &orca.WorkerStartReceipt{Worktree: childSel, WorktreePath: childDir, Branch: "refs/heads/ff/demo/01-fb"}, nil
	}
	mock.onWorktreeRemove = func(_, _ string, _, _ bool) error {
		return errors.New("orca rm unavailable")
	}

	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", NoReview: true})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("expected fallback new-child completion, got rep=%+v err=%v", rep, err)
	}
	// WorktreeRemove failed, so fallback RemoveWorktree must have removed childDir.
	if _, err := os.Stat(childDir); !os.IsNotExist(err) {
		t.Fatalf("expected childDir removed by git fallback after WorktreeRemove error: %s", childDir)
	}
}

func TestIsolatedBackendGitAndMismatchingWorkspaceFallback(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	// 1. Mismatching ORCA_WORKSPACE_ID falls back to bare git worktree.
	var dryBuf bytes.Buffer
	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if req.Worktree == "new-child" {
			t.Errorf("mismatching workspace must NOT use new-child: %+v", req)
		}
		return nil, nil
	}
	eng := &Engine{
		ProjectRoot:     dir,
		Config:          loadCfg(t, dir),
		Orca:            mock,
		Out:             &dryBuf,
		OrcaWorkspaceID: "repo-other::/some/other/path",
	}
	_, _ = eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", DryRun: true})
	if !strings.Contains(dryBuf.String(), "worktree=isolated (git)") {
		t.Fatalf("expected dry-run worktree=isolated (git), got:\n%s", dryBuf.String())
	}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", NoReview: true})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("mismatching workspace git fallback failed: rep=%+v err=%v", rep, err)
	}

	// 2. Explicit orca.isolated_backend: git overrides matching ORCA_WORKSPACE_ID.
	dir2, pDir2 := setupRepo(t, "internal")
	_ = os.WriteFile(filepath.Join(dir2, ".flowforge", "config.yaml"), []byte("version: \"6.0.0\"\ndocs_dir: ff-wiki\norca:\n  isolated_backend: git\nrouting:\n  backend:\n    agent: codex\n    model: gpt-6.2-sol\n    env: local\n"), 0o644)
	writeTicket(t, pDir2, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir2, "add", "-A")
	gitExec(t, dir2, "commit", "-m", "tickets")
	mock2 := newMockOrca()
	mock2.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if req.Worktree == "new-child" {
			t.Errorf("isolated_backend=git must NOT use new-child: %+v", req)
		}
		return nil, nil
	}
	eng2 := &Engine{
		ProjectRoot:     dir2,
		Config:          loadCfg(t, dir2),
		Orca:            mock2,
		Out:             &bytes.Buffer{},
		OrcaWorkspaceID: "repo-1::" + dir2,
	}
	rep2, err := eng2.Run(context.Background(), RunOptions{ProposalQuery: "demo", NoReview: true})
	if err != nil || rep2.Status != string(RunCompleted) {
		t.Fatalf("isolated_backend=git failed: rep=%+v err=%v", rep2, err)
	}
}
