package orchestrator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"flowforge/internal/config"
	"flowforge/internal/orca"
	"flowforge/internal/tracker"
)

type mockOrca struct {
	mu          sync.Mutex
	nextID      int
	starts      []orca.WorkerStartRequest
	runUses     []string
	runCreates  int
	onRunUse    func(runID string) error
	onStart     func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error)
	onRead           func(dispatchID string) (string, error)
	onShow           func(dispatchID string) (*orca.WorkerStatus, error)
	onWorktreeShow   func(env, selector string) (*orca.WorktreeInfo, error)
	onWorktreeRemove func(env, selector string, force, deleteBranch bool) error
	removedWorktrees []string
	reviewByDis      map[string]string
}

func newMockOrca() *mockOrca {
	return &mockOrca{reviewByDis: map[string]string{}}
}

func (m *mockOrca) AgentInstalled(_ context.Context, _ string) ([]orca.InstalledAgent, error) {
	return []orca.InstalledAgent{{ID: "codex"}, {ID: "pi"}}, nil
}
func (m *mockOrca) AgentModels(_ context.Context, _ string) ([]orca.AgentModelInfo, error) {
	return nil, nil
}
func (m *mockOrca) RunCreate(_ context.Context, _ string) (string, error) {
	m.mu.Lock()
	m.runCreates++
	n := m.runCreates
	m.mu.Unlock()
	return fmt.Sprintf("run_test_%d", n), nil
}
func (m *mockOrca) RunUse(_ context.Context, runID string) error {
	m.mu.Lock()
	m.runUses = append(m.runUses, runID)
	m.mu.Unlock()
	if m.onRunUse != nil {
		return m.onRunUse(runID)
	}
	return nil
}
func (m *mockOrca) WorkerStart(_ context.Context, req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
	m.mu.Lock()
	m.starts = append(m.starts, req)
	m.nextID++
	id := fmt.Sprintf("disp_%d", m.nextID)
	m.mu.Unlock()
	if m.onStart != nil {
		rec, err := m.onStart(req)
		if err != nil {
			return nil, err
		}
		if rec != nil {
			if rec.DispatchID == "" {
				rec.DispatchID = id
			}
			return rec, nil
		}
	}
	return &orca.WorkerStartReceipt{DispatchID: id, Worktree: req.Worktree}, nil
}
func (m *mockOrca) CheckWait(_ context.Context, _ orca.CheckWaitRequest) (*orca.CheckDelivery, error) {
	return &orca.CheckDelivery{TimedOut: true}, nil
}
func (m *mockOrca) WorkerShow(_ context.Context, _, dispatchID string) (*orca.WorkerStatus, error) {
	if m.onShow != nil {
		return m.onShow(dispatchID)
	}
	return &orca.WorkerStatus{DispatchID: dispatchID, State: "completed", Settled: true}, nil
}
func (m *mockOrca) WorkerRead(_ context.Context, _, dispatchID string) (string, error) {
	if m.onRead != nil {
		return m.onRead(dispatchID)
	}
	return "```json\n{\"verdict\":\"pass\",\"design_return\":false,\"standards_blockers\":[],\"spec_blockers\":[],\"deferred\":[],\"summary\":\"ok\"}\n```", nil
}
func (m *mockOrca) WorkerStop(_ context.Context, _, _ string) error    { return nil }
func (m *mockOrca) WorkerRelease(_ context.Context, _, _ string) error { return nil }
func (m *mockOrca) WorktreeShow(_ context.Context, env, selector string) (*orca.WorktreeInfo, error) {
	if m.onWorktreeShow != nil {
		return m.onWorktreeShow(env, selector)
	}
	return nil, errors.New("worktree show not configured")
}
func (m *mockOrca) WorktreeRemove(_ context.Context, env, selector string, force, deleteBranch bool) error {
	m.mu.Lock()
	m.removedWorktrees = append(m.removedWorktrees, selector)
	m.mu.Unlock()
	if m.onWorktreeRemove != nil {
		return m.onWorktreeRemove(env, selector, force, deleteBranch)
	}
	return nil
}

func gitExec(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func setupRepo(t *testing.T, runtimeMode string) (string, string) {
	t.Helper()
	raw := t.TempDir()
	dir, err := filepath.EvalSymlinks(raw)
	if err != nil {
		dir = raw
	}
	gitExec(t, dir, "init", "-b", "main")
	_ = os.MkdirAll(filepath.Join(dir, ".flowforge"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte("version: \"6.0.0\"\ndocs_dir: ff-wiki\nrouting:\n  backend:\n    agent: codex\n    model: gpt-6.2-sol\n    effort: medium\n    env: local\n  reviewer:\n    agent: codex\n    model: gpt-6.2-sol\n    effort: high\n    env: local\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "pkg", "a"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "pkg", "b"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "pkg", "a", "a.txt"), []byte("init\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "pkg", "a", "contract_test.txt"), []byte("locked\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "pkg", "b", "b.txt"), []byte("init\n"), 0o644)
	pDir := filepath.Join(dir, "ff-wiki", "proposals", "2026", "12", "demo")
	_ = os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755)
	_ = os.WriteFile(filepath.Join(pDir, "README.md"), []byte(fmt.Sprintf("---\nid: 2026/12/demo\ntitle: Demo\nstatus: active\nruntime: %s\n---\n", runtimeMode)), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "design.md"), []byte("---\nrevision: 1\n---\n# Design\n"), 0o644)
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "base")
	return dir, pDir
}

func writeTicket(t *testing.T, pDir, name, content string) string {
	t.Helper()
	p := filepath.Join(pDir, "tickets", name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func commitFile(t *testing.T, dir, rel, content, msg string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitExec(t, dir, "add", rel)
	gitExec(t, dir, "commit", "-m", msg)
}

func loadCfg(t *testing.T, dir string) *config.Config {
	t.Helper()
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Scenario 1: Multi-ticket DAG happy path + disjoint parallel + overlapping write_set serialization.
func TestScenario1_DAGParallelAndOverlapSerialization(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	writeTicket(t, pDir, "02-a2.md", "---\nid: \"02\"\ntitle: A2\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	writeTicket(t, pDir, "03-b.md", "---\nid: \"03\"\ntitle: B\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/b/**\"]\nverify_cmd: [\"test -f pkg/b/b.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if strings.Contains(req.TaskTitle, "01:") {
			commitFile(t, req.Worktree, "pkg/a/a.txt", "from 01\n", "01")
		} else if strings.Contains(req.TaskTitle, "02:") {
			commitFile(t, req.Worktree, "pkg/a/a.txt", "from 02\n", "02")
		} else if strings.Contains(req.TaskTitle, "03:") {
			commitFile(t, req.Worktree, "pkg/b/b.txt", "from 03\n", "03")
		}
		return nil, nil
	}

	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", Concurrency: 2})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if rep.Status != string(RunCompleted) || len(rep.ClosedTickets) != 3 {
		t.Fatalf("expected all 3 tickets done, got %+v", rep)
	}
	if _, err := os.Stat(filepath.Join(pDir, "EVIDENCE.md")); err != nil {
		t.Fatalf("expected EVIDENCE.md generated: %v", err)
	}
}

// Scenario 2: Post-rebase semantic failure caught before polluting IntegrationBranch.
func TestScenario2_PostRebaseVerifyBlocksMerge(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test ! -f pkg/b/break.flag\"]\n---\n")
	writeTicket(t, pDir, "02-b.md", "---\nid: \"02\"\ntitle: B\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/b/**\"]\nverify_cmd: [\"test -f pkg/b/b.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	// Make 02 commit break.flag so when 02 merges first and 01 rebases, 01's verify fails!
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if strings.Contains(req.TaskTitle, "01:") {
			commitFile(t, req.Worktree, "pkg/a/a.txt", "from 01\n", "01")
		} else if strings.Contains(req.TaskTitle, "02:") {
			commitFile(t, req.Worktree, "pkg/b/break.flag", "boom\n", "02")
		}
		return nil, nil
	}
	// Hold 01 until 02 is settled so 02 merges first.
	held01 := true
	mock.onShow = func(disID string) (*orca.WorkerStatus, error) {
		if disID == "disp_1" && held01 {
			held01 = false
			return &orca.WorkerStatus{DispatchID: disID, State: "running", Settled: false}, nil
		}
		return &orca.WorkerStatus{DispatchID: disID, State: "completed", Settled: true}, nil
	}

	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", Concurrency: 2, NoReview: true})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !strings.Contains(strings.Join(rep.BlockedTickets, ","), "01") {
		t.Fatalf("expected ticket 01 blocked by post-rebase failure, got %+v", rep)
	}
	// Confirm IntegrationBranch was NOT polluted with "from 01".
	data, _ := os.ReadFile(filepath.Join(dir, "pkg", "a", "a.txt"))
	if strings.Contains(string(data), "from 01") {
		t.Fatalf("IntegrationBranch was polluted despite post-rebase failure!")
	}
}

// Scenario 3: Committed protected_tests & out-of-write_set violation caught via BaseSHA..HEAD (exit 4).
func TestScenario3_CommittedProtectedTestsViolation(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nprotected_tests: [\"pkg/a/contract_test.txt\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	tamperAttempt := 0
	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if strings.Contains(req.TaskTitle, "01:") {
			tamperAttempt++
			commitFile(t, req.Worktree, "pkg/a/contract_test.txt", fmt.Sprintf("tampered-%d\n", tamperAttempt), "tamper")
		}
		return nil, nil
	}
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if rep.Status != string(RunBlocked) || len(rep.BlockedTickets) != 1 {
		t.Fatalf("expected ticket 01 blocked by protected_tests guard, got %+v", rep)
	}
}

// Scenario 4: Verify failure -> Prior Failed Attempts injected into Attempt 2 brief -> pass.
func TestScenario4_VerifyFailureInjectsPriorAttemptsAndPasses(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/done.flag\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	var secondBrief string
	attempt := 0
	mock := newMockOrca()
	mock.onStart = func(req orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if strings.Contains(req.TaskTitle, "01:") {
			attempt++
			if attempt == 2 {
				b, _ := os.ReadFile(req.SpecFile)
				secondBrief = string(b)
				commitFile(t, req.Worktree, "pkg/a/done.flag", "ok\n", "fix")
			}
		}
		return nil, nil
	}
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("expected pass on attempt 2, got rep=%+v err=%v", rep, err)
	}
	if !strings.Contains(secondBrief, "Prior Failed Attempts") {
		t.Fatalf("expected Prior Failed Attempts injected into attempt 2 brief:\n%s", secondBrief)
	}
}

// Scenario 5: SHA-256 unchanged-tree breaker trips and stops loop cleanly.
func TestScenario5_BreakerTripsOnUnchangedFailure(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"false\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunBlocked) {
		t.Fatalf("expected blocked status after breaker trip, got rep=%+v err=%v", rep, err)
	}
	st, _, _ := LoadOrNewState(dir, "2026/12/demo", "main")
	if !strings.Contains(st.TicketState("01").BlockReason, "breaker") && !strings.Contains(st.TicketState("01").BlockReason, "max attempts") {
		t.Fatalf("expected breaker/max-attempts reason, got %q", st.TicketState("01").BlockReason)
	}
}

// Scenario 6: Review R1 [Blocker] -> fix -> R2 pass with [Low] persisted in EVIDENCE.md.
func TestScenario6_ReviewBlockFixThenPassWithDeferred(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	revCount := 0
	mock := newMockOrca()
	mock.onRead = func(_ string) (string, error) {
		revCount++
		if revCount == 1 {
			return "```json\n{\"verdict\":\"block\",\"design_return\":false,\"standards_blockers\":[],\"spec_blockers\":[\"[High] missing check\"],\"deferred\":[],\"summary\":\"fix check\"}\n```", nil
		}
		return "```json\n{\"verdict\":\"pass\",\"design_return\":false,\"standards_blockers\":[],\"spec_blockers\":[],\"deferred\":[\"[Low] minor naming\"],\"summary\":\"lgtm\"}\n```", nil
	}
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunCompleted) || rep.DeferredCount != 1 {
		t.Fatalf("expected completed with 1 deferred, got rep=%+v err=%v", rep, err)
	}
	ev, _ := os.ReadFile(filepath.Join(pDir, "EVIDENCE.md"))
	if !strings.Contains(string(ev), "[Low] minor naming") {
		t.Fatalf("EVIDENCE.md missing deferred item:\n%s", ev)
	}
}

// Scenario 7: Review 2-round hard cap -> blocked (review-cap).
func TestScenario7_ReviewCapHardStop(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	mock.onRead = func(_ string) (string, error) {
		return "```json\n{\"verdict\":\"block\",\"design_return\":false,\"standards_blockers\":[\"[High] still broken\"],\"spec_blockers\":[],\"deferred\":[],\"summary\":\"not converged\"}\n```", nil
	}
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunBlocked) {
		t.Fatalf("expected blocked at review cap, got rep=%+v err=%v", rep, err)
	}
	st, _, _ := LoadOrNewState(dir, "2026/12/demo", "main")
	if !strings.Contains(st.TicketState("01").BlockReason, "review-cap") {
		t.Fatalf("expected review-cap block reason, got %q", st.TicketState("01").BlockReason)
	}
}

// Scenario 8: design.md rev 1->2 upstream-changed block + auto-heal needs_repair when repair ticket is done.
func TestScenario8_UpstreamChangedAndRepairAutoHeal(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\n---\n")
	_ = os.WriteFile(filepath.Join(pDir, "design.md"), []byte("---\nrevision: 2\n---\n# Updated Design\n"), 0o644)
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "bump design")

	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: newMockOrca(), Out: &bytes.Buffer{}}
	if _, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"}); err == nil || !strings.Contains(err.Error(), "upstream-changed") {
		t.Fatalf("expected upstream-changed preflight block, got %v", err)
	}

	// Test auto-heal: 01 is needs_repair with repaired_by: ["01-r1"], and 01-r1 completes.
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: needs_repair\nrepaired_by: [\"01-r1\"]\ndesign_rev: 2\n---\n")
	writeTicket(t, pDir, "01-r1-repair.md", "---\nid: \"01-r1\"\ntitle: Repair A\nstatus: open\nrepair_of: \"01\"\ncapability: backend\ndesign_rev: 2\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "repair")

	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", NoReview: true})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("expected auto-heal completion, got rep=%+v err=%v", rep, err)
	}
	got01, _ := tracker.ParseIssueFile(filepath.Join(pDir, "tickets", "01-a.md"))
	if got01.Status != tracker.StatusDone {
		t.Fatalf("expected 01 auto-healed to done, got %s", got01.Status)
	}
}

// Scenario 9: verify_env: local-physical lands in pending_verify.
func TestScenario9_LocalPhysicalLandsInPendingVerify(t *testing.T) {
	dir, pDir := setupRepo(t, "external")
	writeTicket(t, pDir, "01-ui.md", "---\nid: \"01\"\ntitle: UI\nstatus: open\ncapability: backend\nverify_env: local-physical\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: newMockOrca(), Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", NoReview: true})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(rep.PendingVerify) != 1 || rep.PendingVerify[0] != "01" {
		t.Fatalf("expected ticket 01 in pending_verify, got %+v", rep)
	}
	ev, _ := os.ReadFile(filepath.Join(pDir, "EVIDENCE.md"))
	if !strings.Contains(string(ev), "--manual-pass") {
		t.Fatalf("expected physical checklist in EVIDENCE.md:\n%s", ev)
	}
}

// Scenario 10: HTTP 429 InfraError triggers paused_infra with 0 attempt penalty, then --resume succeeds.
func TestScenario10_InfraErrorPausedAndResume(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	fail429 := true
	mock := newMockOrca()
	mock.onStart = func(_ orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
		if fail429 {
			fail429 = false
			return nil, orca.ClassifyError("worker-start", "HTTP 429 Too Many Requests", errors.New("exit 1"))
		}
		return nil, nil
	}

	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep1, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", NoReview: true})
	if err != nil || rep1.Status != string(RunPausedInfra) {
		t.Fatalf("expected paused_infra on 429, got rep=%+v err=%v", rep1, err)
	}
	st, _, _ := LoadOrNewState(dir, "2026/12/demo", "main")
	if st.TicketState("01").Attempt != 0 {
		t.Fatalf("infra 429 must NOT penalize attempt count, got %d", st.TicketState("01").Attempt)
	}

	rep2, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", Resume: true, NoReview: true})
	if err != nil || rep2.Status != string(RunCompleted) {
		t.Fatalf("expected resume completion, got rep=%+v err=%v", rep2, err)
	}
}

func TestLocalStartRequestsOmitCreationFlags(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("Run failed: rep=%+v err=%v", rep, err)
	}
	if len(mock.starts) != 2 {
		t.Fatalf("expected 2 starts (implementer + reviewer), got %d", len(mock.starts))
	}
	for _, req := range mock.starts {
		if req.Repo != "" || req.BaseBranch != "" || req.Name != "" || req.Setup != "" {
			t.Fatalf("local WorkerStartRequest must not set creation/setup flags: %+v", req)
		}
	}
}

func TestSharedWorktreePolicyUsesCurrentAndSkipsGitWorktree(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte("version: \"6.0.0\"\ndocs_dir: ff-wiki\nrouting:\n  backend:\n    agent: codex\n    model: gpt-6.2-sol\n    env: local\n    worktree: current\n  reviewer:\n    agent: codex\n    model: gpt-6.2-sol\n    env: local\n    worktree: current\n"), 0o644)
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("Run failed: rep=%+v err=%v", rep, err)
	}
	for _, req := range mock.starts {
		if req.Worktree != "current" {
			t.Fatalf("expected Worktree=current, got %+v", req)
		}
	}
	wtDir := filepath.Join(RunDir(dir, "2026/12/demo"), "worktrees", "01")
	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Fatalf("expected no isolated worktree created at %s", wtDir)
	}
}

func TestReviewerFallsBackToWorkerShowSummary(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	mock := newMockOrca()
	mock.onRead = func(_ string) (string, error) {
		return "", errors.New("archive_unavailable")
	}
	mock.onShow = func(dispatchID string) (*orca.WorkerStatus, error) {
		return &orca.WorkerStatus{
			DispatchID: dispatchID,
			State:      "succeeded",
			Settled:    true,
			Summary:    "```json\n{\"verdict\":\"pass\",\"design_return\":false,\"standards_blockers\":[],\"spec_blockers\":[],\"deferred\":[],\"summary\":\"fallback ok\"}\n```",
		}, nil
	}
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo"})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("expected fallback review pass, got rep=%+v err=%v", rep, err)
	}
}

func TestResumeCallsRunUseAndRecreatesWhenNotFound(t *testing.T) {
	dir, pDir := setupRepo(t, "internal")
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "tickets")

	st, _, _ := LoadOrNewState(dir, "2026/12/demo", "main")
	st.OrcaRunID = "run_existing"
	if err := st.Save(dir); err != nil {
		t.Fatal(err)
	}

	mock := newMockOrca()
	eng := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock, Out: &bytes.Buffer{}}
	rep, err := eng.Run(context.Background(), RunOptions{ProposalQuery: "demo", Resume: true, NoReview: true})
	if err != nil || rep.Status != string(RunCompleted) {
		t.Fatalf("resume with existing run failed: rep=%+v err=%v", rep, err)
	}
	if len(mock.runUses) != 1 || mock.runUses[0] != "run_existing" || mock.runCreates != 0 {
		t.Fatalf("expected RunUse(run_existing) without RunCreate, got uses=%v creates=%d", mock.runUses, mock.runCreates)
	}

	// Now simulate stale Run ID returning not_found: must recreate fresh Run.
	writeTicket(t, pDir, "01-a.md", "---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\ndesign_rev: 1\nwrite_set: [\"pkg/a/**\"]\nverify_cmd: [\"test -f pkg/a/a.txt\"]\n---\n")
	st2 := &RunState{
		ProposalID:        "2026/12/demo",
		OrcaRunID:         "run_stale",
		IntegrationBranch: "main",
		Status:            RunPausedInfra,
		Tickets:           map[string]*TicketRunState{},
	}
	if err := st2.Save(dir); err != nil {
		t.Fatal(err)
	}
	mock2 := newMockOrca()
	mock2.onRunUse = func(_ string) error {
		return errors.New("orca [task] orchestration run-use: not_found: run does not exist")
	}
	eng2 := &Engine{ProjectRoot: dir, Config: loadCfg(t, dir), Orca: mock2, Out: &bytes.Buffer{}}
	rep2, err := eng2.Run(context.Background(), RunOptions{ProposalQuery: "demo", Resume: true, NoReview: true})
	if err != nil || rep2.Status != string(RunCompleted) {
		t.Fatalf("resume after not_found failed: rep=%+v err=%v", rep2, err)
	}
	if len(mock2.runUses) != 1 || mock2.runUses[0] != "run_stale" || mock2.runCreates != 1 {
		t.Fatalf("expected RunUse(run_stale) then RunCreate, got uses=%v creates=%d", mock2.runUses, mock2.runCreates)
	}
}
