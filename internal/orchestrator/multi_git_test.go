package orchestrator

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"flowforge/internal/orca"
	"flowforge/internal/tracker"
)

func setupMultiGitRepo(t *testing.T) (root, pDir, svcWT, b2bWT, outerHead, svcBase, b2bBase string) {
	t.Helper()
	raw := t.TempDir()
	root, err := filepath.EvalSymlinks(raw)
	if err != nil {
		root = raw
	}
	gitExec(t, root, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/src/*\n!/src/.gitkeep\n/worktrees/\n/local/*\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "src", ".gitkeep"), nil, 0o644)
	_ = os.MkdirAll(filepath.Join(root, ".flowforge"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".flowforge", "config.yaml"), []byte(`version: "6.0.0"
docs_dir: local/flowforge
projects:
  - id: svc
    srcDirs: [src/svc]
  - id: b2b
    srcDirs: [src/b2b]
routing:
  backend:
    agent: codex
    model: gpt-6.2-sol
    effort: medium
    env: local
  reviewer:
    agent: opencode
    model: magpie/group/pro
    effort: high
    env: local
`), 0o644)
	gitExec(t, root, "add", "-A")
	gitExec(t, root, "commit", "-m", "shell init")
	outerHead = gitExec(t, root, "rev-parse", "HEAD")

	// Subrepo 1: svc + linked worktree
	svcSrc := filepath.Join(root, "src", "svc")
	_ = os.MkdirAll(filepath.Join(svcSrc, "pkg"), 0o755)
	gitExec(t, svcSrc, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(svcSrc, "pkg", "a.txt"), []byte("init-a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(svcSrc, "pkg", "b.txt"), []byte("init-b\n"), 0o644)
	_ = os.WriteFile(filepath.Join(svcSrc, "pkg", "locked_test.txt"), []byte("locked\n"), 0o644)
	gitExec(t, svcSrc, "add", "-A")
	gitExec(t, svcSrc, "commit", "-m", "svc base")
	svcWT = filepath.Join(root, "worktrees", "svc", "feat")
	_ = os.MkdirAll(filepath.Dir(svcWT), 0o755)
	gitExec(t, svcSrc, "worktree", "add", "-b", "feat/svc", svcWT, "main")
	svcBase = gitExec(t, svcWT, "rev-parse", "HEAD")

	// Subrepo 2: b2b + linked worktree
	b2bSrc := filepath.Join(root, "src", "b2b")
	_ = os.MkdirAll(filepath.Join(b2bSrc, "web"), 0o755)
	gitExec(t, b2bSrc, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(b2bSrc, "web", "app.ts"), []byte("export {}\n"), 0o644)
	gitExec(t, b2bSrc, "add", "-A")
	gitExec(t, b2bSrc, "commit", "-m", "b2b base")
	b2bWT = filepath.Join(root, "worktrees", "b2b", "feat")
	_ = os.MkdirAll(filepath.Dir(b2bWT), 0o755)
	gitExec(t, b2bSrc, "worktree", "add", "-b", "feat/b2b", b2bWT, "main")
	b2bBase = gitExec(t, b2bWT, "rev-parse", "HEAD")

	pDir = filepath.Join(root, "local", "flowforge", "proposals", "2026", "12", "multi")
	_ = os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755)
	_ = os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/12/multi\ntitle: Multi\nstatus: active\nruntime: internal\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "design.md"), []byte("---\nrevision: 1\n---\n# Design\n"), 0o644)
	return root, pDir, svcWT, b2bWT, outerHead, svcBase, b2bBase
}

func TestMultiGitMetaRepoEndToEndAndPerCheckoutSerialization(t *testing.T) {
	root, pDir, svcWT, b2bWT, outerHead, svcBase, _ := setupMultiGitRepo(t)
	writeTicket(t, pDir, "01-svc-a.md", `---
id: "01"
title: Svc A
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/svc/feat/pkg/a.txt"
verify_cmd:
  - "cd worktrees/svc/feat && test -f pkg/a.txt"
---
`)
	writeTicket(t, pDir, "02-svc-b.md", `---
id: "02"
title: Svc B
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/svc/feat/pkg/b.txt"
verify_cmd:
  - "cd worktrees/svc/feat && test -f pkg/b.txt"
---
`)
	writeTicket(t, pDir, "03-b2b.md", `---
id: "03"
title: B2B
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/b2b/feat/web/app.ts"
verify_cmd:
  - "cd worktrees/b2b/feat && test -f web/app.ts"
---
`)

	var mu sync.Mutex
	inFlight := map[string]bool{}
	dispatchTicket := map[string]string{}
	svc01And02Overlap := false
	svcAndB2bOverlap := false
	var reviewBrief01 string
	var commit01 string

	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if req.Worktree != "folder:test-ws-123" {
			t.Errorf("expected worker/reviewer on originating folder workspace, got %q (title=%s)", req.Worktree, req.TaskTitle)
		}
		if req.Repo != "" || req.BaseBranch != "" || req.Name != "" || req.Setup != "" {
			t.Errorf("current folder workspace must omit creation flags: %+v", req)
		}
		mu.Lock()
		disID := fmt.Sprintf("disp_%d", mock.nextID)
		switch {
		case strings.HasPrefix(req.TaskTitle, "01:"):
			dispatchTicket[disID] = "01"
			inFlight["01"] = true
			if inFlight["02"] {
				svc01And02Overlap = true
			}
			if inFlight["03"] {
				svcAndB2bOverlap = true
			}
			commitFile(t, svcWT, "pkg/a.txt", "updated-by-01\n", "svc 01")
			commit01 = gitExec(t, svcWT, "rev-parse", "HEAD")
		case strings.HasPrefix(req.TaskTitle, "02:"):
			dispatchTicket[disID] = "02"
			inFlight["02"] = true
			if inFlight["01"] {
				svc01And02Overlap = true
			}
			commitFile(t, svcWT, "pkg/b.txt", "updated-by-02\n", "svc 02")
		case strings.HasPrefix(req.TaskTitle, "03:"):
			dispatchTicket[disID] = "03"
			inFlight["03"] = true
			if inFlight["01"] {
				svcAndB2bOverlap = true
			}
			commitFile(t, b2bWT, "web/app.ts", "export const ok = true;\n", "b2b 03")
		case strings.HasPrefix(req.TaskTitle, "Review 01"):
			b, _ := os.ReadFile(req.SpecFile)
			reviewBrief01 = string(b)
		}
		mu.Unlock()
		return nil, nil
	}
	// Hold ticket 01 on first poll so concurrency decision runs while 01 is in-flight!
	held := map[string]bool{}
	mock.onShow = func(disID string) (*orca.WorkerStatus, error) {
		mu.Lock()
		defer mu.Unlock()
		if !held[disID] && disID == "disp_1" {
			held[disID] = true
			return &orca.WorkerStatus{DispatchID: disID, State: "running", Settled: false}, nil
		}
		if tid, ok := dispatchTicket[disID]; ok {
			delete(inFlight, tid)
		}
		return &orca.WorkerStatus{DispatchID: disID, State: "completed", Settled: true}, nil
	}

	var outBuf bytes.Buffer
	eng := &Engine{
		ProjectRoot:     root,
		Config:          loadCfg(t, root),
		Orca:            mock,
		Out:             &outBuf,
		WaitPollMS:      10,
		OrcaWorkspaceID: "folder:test-ws-123",
	}

	// Verify --dry-run reports multi-git topology and serialization hint.
	dryRep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "multi", DryRun: true, Concurrency: 2})
	if err != nil || dryRep.Status != "dry-run" {
		t.Fatalf("dry-run failed: %v %+v", err, dryRep)
	}
	if !strings.Contains(outBuf.String(), "topology=multi-git") || !strings.Contains(outBuf.String(), "serializes on checkout") {
		t.Fatalf("unexpected dry-run output:\n%s", outBuf.String())
	}

	// Full run.
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "multi", Concurrency: 2})
	if err != nil || rep.Status != string(RunCompleted) || len(rep.ClosedTickets) != 3 {
		t.Fatalf("expected all 3 multi-git tickets done, got rep=%+v err=%v", rep, err)
	}
	if svc01And02Overlap {
		t.Fatalf("tickets 01 and 02 share worktrees/svc/feat and MUST serialize")
	}
	if !svcAndB2bOverlap {
		t.Fatalf("tickets 01 (svc) and 03 (b2b) target different subrepos and SHOULD run in parallel")
	}
	if !strings.Contains(reviewBrief01, fmt.Sprintf("git -C worktrees/svc/feat diff %s..%s", svcBase, commit01)) {
		t.Fatalf("review brief for 01 missing exact subrepo diff command:\n%s", reviewBrief01)
	}
	t01, err := tracker.ParseIssueFile(filepath.Join(pDir, "tickets", "01-svc-a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if t01.CommitSHA != commit01 || t01.CommitSHA == outerHead {
		t.Fatalf("ticket 01 commit_sha = %q, want subrepo commit %q (not outer %q)", t01.CommitSHA, commit01, outerHead)
	}
	evBytes, err := os.ReadFile(filepath.Join(pDir, "EVIDENCE.md"))
	if err != nil {
		t.Fatalf("expected EVIDENCE.md written even when docs_dir is gitignored: %v", err)
	}
	if !strings.Contains(string(evBytes), "Topology:** `multi-git`") {
		t.Fatalf("EVIDENCE.md missing multi-git topology:\n%s", string(evBytes))
	}
	// Outer shell repo must remain clean with zero external worktrees created.
	wtDir := filepath.Join(RunDir(root, "2026/12/multi"), "worktrees")
	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Fatalf("expected no external shell worktrees in multi-git current mode: %s", wtDir)
	}
}

func TestMultiGitSubrepoGuardsUncommittedDirtyAndBreaker(t *testing.T) {
	root, pDir, svcWT, _, _, _, _ := setupMultiGitRepo(t)
	writeTicket(t, pDir, "01-svc.md", `---
id: "01"
title: Svc Guard
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/svc/feat/pkg/**"
protected_tests:
  - "worktrees/svc/feat/pkg/locked_test.txt"
verify_cmd:
  - "cd worktrees/svc/feat && test -f pkg/a.txt"
---
`)

	// Pre-dispatch dirty check rejects by default when AllowDirty=false.
	_ = os.WriteFile(filepath.Join(svcWT, "pkg", "preexisting.tmp"), []byte("dirty\n"), 0o644)
	eng := &Engine{ProjectRoot: root, Config: loadCfg(t, root), Orca: newMockOrca(), Out: &bytes.Buffer{}, OrcaWorkspaceID: "folder:ws"}
	if _, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "multi", NoReview: true}); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("expected pre-dispatch dirty error, got %v", err)
	}

	// With AllowDirty=true: worker commits protected_tests violation on attempt 1, forgets to commit on attempt 2, commits cleanly on attempt 3.
	attempt := 0
	var brief3 string
	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		attempt++
		switch attempt {
		case 1:
			// Protected test tamper inside subrepo -> exit 4!
			commitFile(t, svcWT, "pkg/locked_test.txt", "tampered\n", "tamper")
		case 2:
			// Revert protected test & commit, but leave pkg/a.txt uncommitted -> Gate 1 demands clean commit!
			commitFile(t, svcWT, "pkg/locked_test.txt", "locked\n", "restore")
			_ = os.WriteFile(filepath.Join(svcWT, "pkg", "a.txt"), []byte("uncommitted\n"), 0o644)
		case 3:
			b, _ := os.ReadFile(req.SpecFile)
			brief3 = string(b)
			commitFile(t, svcWT, "pkg/a.txt", "committed\n", "clean commit")
		}
		return nil, nil
	}
	eng2 := &Engine{ProjectRoot: root, Config: loadCfg(t, root), Orca: mock, Out: &bytes.Buffer{}, OrcaWorkspaceID: "folder:ws"}
	rep, err := eng2.Run(context.Background(), RunOptions{ProposalQuery: "multi", AllowDirty: true, NoReview: true})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("expected pass on attempt 3 with AllowDirty, got rep=%+v err=%v", rep, err)
	}
	if !strings.Contains(brief3, "uncommitted changes remain") {
		t.Fatalf("expected attempt 3 brief to ask worker to commit:\n%s", brief3)
	}
}

func TestMultiGitPreflightRejectsCrossRepoAndMissingCheckoutAndIsolated(t *testing.T) {
	root, pDir, _, _, _, _, _ := setupMultiGitRepo(t)
	// Cross-repo ticket rejected at preflight.
	writeTicket(t, pDir, "01-cross.md", `---
id: "01"
title: Cross
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/svc/feat/pkg/a.txt"
  - "worktrees/b2b/feat/web/app.ts"
---
`)
	eng := &Engine{ProjectRoot: root, Config: loadCfg(t, root), Orca: newMockOrca(), Out: &bytes.Buffer{}}
	if _, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "multi"}); err == nil || !strings.Contains(err.Error(), "multiple git repositories") {
		t.Fatalf("expected cross-repo preflight error, got %v", err)
	}

	// Missing gitignored checkout rejected at preflight.
	writeTicket(t, pDir, "01-cross.md", `---
id: "01"
title: Missing
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/svc/missing-feat/pkg/a.txt"
---
`)
	if _, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "multi"}); err == nil || !strings.Contains(err.Error(), "missing git checkout") {
		t.Fatalf("expected missing checkout preflight error, got %v", err)
	}

	// Explicit isolated mode rejected for nested subrepo target.
	writeTicket(t, pDir, "01-cross.md", `---
id: "01"
title: Nested
status: open
capability: backend
design_rev: 1
write_set:
  - "worktrees/svc/feat/pkg/a.txt"
---
`)
	if _, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "multi", WorktreeOverride: "isolated"}); err == nil || !strings.Contains(err.Error(), "nested git repository") {
		t.Fatalf("expected isolated rejection on nested subrepo, got %v", err)
	}
}

func TestPureFolderWorkspaceAndSingleGitMonorepo(t *testing.T) {
	// 1. Pure non-git folder workspace with independent git subrepo.
	raw := t.TempDir()
	root, _ := filepath.EvalSymlinks(raw)
	sub := filepath.Join(root, "api")
	_ = os.MkdirAll(sub, 0o755)
	gitExec(t, sub, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(sub, "main.go"), []byte("package main\n"), 0o644)
	gitExec(t, sub, "add", "-A")
	gitExec(t, sub, "commit", "-m", "api init")
	_ = os.MkdirAll(filepath.Join(root, ".flowforge"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".flowforge", "config.yaml"), []byte("version: \"6.0.0\"\ndocs_dir: docs\nrouting:\n  backend:\n    agent: codex\n    model: gpt-6.2-sol\n    env: local\n"), 0o644)
	pDir := filepath.Join(root, "docs", "proposals", "2026", "12", "fld")
	_ = os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755)
	_ = os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/12/fld\ntitle: Fld\nstatus: active\nruntime: internal\n---\n"), 0o644)
	writeTicket(t, pDir, "01-api.md", "---\nid: \"01\"\ntitle: API\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"api/main.go\"]\nverify_cmd: [\"test -f api/main.go\"]\n---\n")

	eng := &Engine{ProjectRoot: root, Config: loadCfg(t, root), Orca: newMockOrca(), Out: &bytes.Buffer{}, OrcaWorkspaceID: "folder:pure-1"}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "fld", NoReview: true})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("pure folder workspace failed: rep=%+v err=%v", rep, err)
	}

	// 2. Standard single-git monorepo (one .git, multiple packages).
	mono, monoPDir := setupRepo(t, "internal")
	_ = os.MkdirAll(filepath.Join(mono, "packages", "a"), 0o755)
	_ = os.MkdirAll(filepath.Join(mono, "packages", "b"), 0o755)
	_ = os.WriteFile(filepath.Join(mono, "packages", "a", "a.txt"), []byte("a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(mono, "packages", "b", "b.txt"), []byte("b\n"), 0o644)
	writeTicket(t, monoPDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"packages/a/**\"]\nverify_cmd: [\"test -f packages/a/a.txt\"]\n---\n")
	writeTicket(t, monoPDir, "02-b.md", "---\nid: \"02\"\ntitle: B\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"packages/b/**\"]\nverify_cmd: [\"test -f packages/b/b.txt\"]\n---\n")
	gitExec(t, mono, "add", "-A")
	gitExec(t, mono, "commit", "-m", "mono init")

	monoMock := newMockOrca()
	monoEng := &Engine{ProjectRoot: mono, Config: loadCfg(t, mono), Orca: monoMock, Out: &bytes.Buffer{}}
	monoRep, err := monoEng.Run(context.Background(), RunOptions{ProposalQuery: "demo", Concurrency: 2, NoReview: true})
	if err != nil || monoRep.Status != string(RunCompleted) || len(monoRep.ClosedTickets) != 2 {
		t.Fatalf("single-git monorepo failed: rep=%+v err=%v", monoRep, err)
	}
	st, _, _ := LoadOrNewState(mono, "2026/12/demo", "main")
	if st.Topology != "single-git" {
		t.Fatalf("monorepo topology = %q, want single-git", st.Topology)
	}
}
