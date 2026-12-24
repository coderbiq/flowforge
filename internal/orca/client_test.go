package orca

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestBuildWorkerStartArgsAlwaysPassesExplicitModelAndEffort(t *testing.T) {
	args := BuildWorkerStartArgs(WorkerStartRequest{
		RunID:      "run_1",
		On:         "NUC",
		Repo:       "id:repo-1",
		Worktree:   "new-top-level",
		BaseBranch: "feat/demo",
		Name:       "demo-01",
		Setup:      "run",
		Agent:      "pi",
		Model:      "magpie/group/flash",
		Effort:     "low",
		SpecFile:   "/tmp/brief.md",
		TimeoutMS:  120000,
	})
	for _, pair := range [][2]string{
		{"--agent", "pi"},
		{"--model", "magpie/group/flash"},
		{"--effort", "low"},
		{"--on", "NUC"},
		{"--spec-file", "/tmp/brief.md"},
	} {
		idx := slices.Index(args, pair[0])
		if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
			t.Fatalf("missing %s %s in args: %v", pair[0], pair[1], args)
		}
	}

	// inherit effort must be omitted.
	argsInherit := BuildWorkerStartArgs(WorkerStartRequest{
		Agent:  "codex",
		Model:  "gpt-6.2-sol",
		Effort: "inherit",
	})
	if slices.Contains(argsInherit, "--effort") {
		t.Fatalf("--effort must be omitted when inherit: %v", argsInherit)
	}
}

func TestIsInfraErrorClassification(t *testing.T) {
	for _, msg := range []string{
		"HTTP 429 Too Many Requests",
		"quota exceeded for account",
		"agent_readiness timeout",
		"runtime_unavailable: Orca is restarting",
		"ssh: connection refused",
	} {
		err := ClassifyError("worker-start", msg, errors.New("exit 1"))
		if !IsInfraError(err) {
			t.Errorf("expected infra error for %q", msg)
		}
	}
	taskErr := ClassifyError("verify", "syntax error in main.go", errors.New("exit 1"))
	if IsInfraError(taskErr) {
		t.Errorf("expected non-infra task error for compile failure")
	}
}

func TestCLIClientParseInstalledAndModels(t *testing.T) {
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			if args[1] == "installed" {
				return []byte(`{"ok":true,"result":{"agents":[{"id":"codex","name":"Codex","default":false},{"id":"pi","name":"Pi","default":true}]}}`), nil, nil
			}
			return []byte(`{"ok":true,"result":[{"agent":"codex","models":[{"id":"gpt-6.2-sol","isDefault":true}]}]}`), nil, nil
		},
	}
	agents, err := cli.AgentInstalled(context.Background(), "local")
	if err != nil || len(agents) != 2 || agents[0].ID != "codex" {
		t.Fatalf("unexpected installed agents: %+v err=%v", agents, err)
	}
	models, err := cli.AgentModels(context.Background(), "local")
	if err != nil || len(models) != 1 || models[0].Models[0].ID != "gpt-6.2-sol" {
		t.Fatalf("unexpected agent models: %+v err=%v", models, err)
	}
}

func TestRunCreateAndRunUsePinLocalEnvironment(t *testing.T) {
	var captured [][]string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			captured = append(captured, append([]string(nil), args...))
			if args[1] == "run-create" {
				return []byte(`{"ok":true,"result":{"runId":"run_42"}}`), nil, nil
			}
			return []byte(`{"ok":true,"result":{"runId":"run_42"}}`), nil, nil
		},
	}
	id, err := cli.RunCreate(context.Background(), "Execute demo proposal")
	if err != nil || id != "run_42" {
		t.Fatalf("RunCreate = (%q, %v), want (run_42, nil)", id, err)
	}
	if !slices.Contains(captured[0], "--objective") || slices.Contains(captured[0], "--title") {
		t.Fatalf("RunCreate must pass --objective (not --title), got: %v", captured[0])
	}
	if idx := slices.Index(captured[0], "--environment"); idx < 0 || captured[0][idx+1] != "local" {
		t.Fatalf("RunCreate must pin --environment local, got: %v", captured[0])
	}

	if err := cli.RunUse(context.Background(), "run_42"); err != nil {
		t.Fatalf("RunUse failed: %v", err)
	}
	if idx := slices.Index(captured[1], "--id"); idx < 0 || captured[1][idx+1] != "run_42" {
		t.Fatalf("RunUse must pass --id run_42, got: %v", captured[1])
	}
	if idx := slices.Index(captured[1], "--environment"); idx < 0 || captured[1][idx+1] != "local" {
		t.Fatalf("RunUse must pin --environment local, got: %v", captured[1])
	}
}

func TestBuildWorkerStartArgsExistingWorktreeStripsCreationFlags(t *testing.T) {
	cases := []struct {
		name     string
		worktree string
		wantWT   string
	}{
		{"abs path", "/tmp/worktrees/01", "path:/tmp/worktrees/01"},
		{"current", "current", "current"},
		{"bare repo::path", "repo-1::/tmp/repo", "id:repo-1::/tmp/repo"},
		{"id prefixed", "id:repo-1::/tmp/repo", "id:repo-1::/tmp/repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := BuildWorkerStartArgs(WorkerStartRequest{
				RunID:      "run_1",
				On:         "local",
				Repo:       "id:repo-1",
				Worktree:   tc.worktree,
				BaseBranch: "main",
				Name:       "demo-01",
				Setup:      "run",
				Agent:      "codex",
			})
			for _, forbidden := range []string{"--repo", "--base-branch", "--name", "--setup", "--on"} {
				if slices.Contains(args, forbidden) {
					t.Fatalf("forbidden flag %s present for existing worktree %q: %v", forbidden, tc.worktree, args)
				}
			}
			if idx := slices.Index(args, "--environment"); idx < 0 || args[idx+1] != "local" {
				t.Fatalf("missing --environment local in %v", args)
			}
			if idx := slices.Index(args, "--worktree"); idx < 0 || args[idx+1] != tc.wantWT {
				t.Fatalf("got --worktree %v, want %q", args, tc.wantWT)
			}
		})
	}

	// new-child and new-top-level retain creation/setup flags and emit --on for remote.
	for _, mode := range []string{"new-child", "new-top-level"} {
		args := BuildWorkerStartArgs(WorkerStartRequest{
			On:         "NUC",
			Repo:       "id:repo-nuc",
			Worktree:   mode,
			BaseBranch: "feat/x",
			Name:       "demo-01",
			Setup:      "run",
			Agent:      "pi",
		})
		for _, pair := range [][2]string{
			{"--on", "NUC"},
			{"--worktree", mode},
			{"--repo", "id:repo-nuc"},
			{"--base-branch", "feat/x"},
			{"--name", "demo-01"},
			{"--setup", "run"},
		} {
			idx := slices.Index(args, pair[0])
			if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
				t.Fatalf("mode %s missing %s %s in %v", mode, pair[0], pair[1], args)
			}
		}
	}
}

func TestWorkerReadParsesOrca14320FormatsAndRetriesRemote(t *testing.T) {
	// Transcript messages with escaped JSON verdict.
	var firstArgs []string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			firstArgs = append([]string(nil), args...)
			return []byte(`{"ok":true,"result":{"dispatchId":"ctx_1","source":"transcript","transcript":{"messages":[{"role":"user","blocks":[{"type":"text","text":"review this"}]},{"role":"assistant","blocks":[{"type":"tool-call","name":"exec"}]},{"role":"assistant","blocks":[{"type":"text","text":"Done reviewing.\n\n` + "```json\\n{\\\"verdict\\\":\\\"pass\\\",\\\"design_return\\\":false,\\\"standards_blockers\\\":[],\\\"spec_blockers\\\":[],\\\"deferred\\\":[],\\\"summary\\\":\\\"ok\\\"}\\n```" + `"}]}]}}}`), nil, nil
		},
	}
	out, err := cli.WorkerRead(context.Background(), "local", "ctx_1")
	if err != nil {
		t.Fatalf("WorkerRead failed: %v", err)
	}
	if !strings.Contains(out, `"verdict":"pass"`) || strings.Contains(out, `\"verdict\"`) {
		t.Fatalf("expected unescaped assistant verdict text, got: %q", out)
	}
	if idx := slices.Index(firstArgs, "--environment"); idx < 0 || firstArgs[idx+1] != "local" {
		t.Fatalf("expected --environment local, got %v", firstArgs)
	}
	if idx := slices.Index(firstArgs, "--source"); idx < 0 || firstArgs[idx+1] != "auto" {
		t.Fatalf("expected --source auto, got %v", firstArgs)
	}

	// Terminal tail fallback.
	cliTail := &CLIClient{
		Runner: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte(`{"ok":true,"result":{"terminal":{"tail":["line 1","line 2"]}}}`), nil, nil
		},
	}
	tailOut, err := cliTail.WorkerRead(context.Background(), "local", "ctx_2")
	if err != nil || tailOut != "line 1\nline 2" {
		t.Fatalf("terminal tail mismatch: out=%q err=%v", tailOut, err)
	}

	// Legacy output field.
	cliLegacy := &CLIClient{
		Runner: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte(`{"ok":true,"result":{"output":"legacy ok"}}`), nil, nil
		},
	}
	legOut, err := cliLegacy.WorkerRead(context.Background(), "local", "ctx_3")
	if err != nil || legOut != "legacy ok" {
		t.Fatalf("legacy output mismatch: out=%q err=%v", legOut, err)
	}

	// Retry with --environment <remote> on local failure for remote worker.
	var calls [][]string
	cliRemote := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, append([]string(nil), args...))
			if len(calls) == 1 {
				return nil, []byte("archive_unavailable"), errors.New("exit 1")
			}
			return []byte(`{"ok":true,"result":{"output":"from nuc"}}`), nil, nil
		},
	}
	remOut, err := cliRemote.WorkerRead(context.Background(), "NUC", "ctx_4")
	if err != nil || remOut != "from nuc" || len(calls) != 2 {
		t.Fatalf("remote retry failed: out=%q err=%v calls=%v", remOut, err, calls)
	}
	if idx := slices.Index(calls[1], "--environment"); idx < 0 || calls[1][idx+1] != "NUC" {
		t.Fatalf("expected second call with --environment NUC, got %v", calls[1])
	}
}

func TestWorkerShowParsesConciseFullAndTerminalStates(t *testing.T) {
	var captured []string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			captured = append([]string(nil), args...)
			return []byte(`{"ok":true,"result":{"dispatchId":"ctx_1","state":"abandoned","stage":"settled","workspace":"folder:abc","lastReport":"stopped by user","waitingOnHuman":"need approval"}}`), nil, nil
		},
	}
	st, err := cli.WorkerShow(context.Background(), "NUC", "ctx_1")
	if err != nil {
		t.Fatalf("WorkerShow failed: %v", err)
	}
	if idx := slices.Index(captured, "--environment"); idx < 0 || captured[idx+1] != "local" {
		t.Fatalf("WorkerShow must target Run home --environment local, got %v", captured)
	}
	if st.Worktree != "folder:abc" || st.Summary != "stopped by user" || !st.Settled || !st.Failed || st.AgentWait == nil {
		t.Fatalf("unexpected concise WorkerStatus: %+v", st)
	}

	// Unknown waitingOnHuman must NOT flag AgentWait.
	for _, state := range []string{"stopped", "timed_out"} {
		cli2 := &CLIClient{
			Runner: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
				return []byte(`{"ok":true,"result":{"state":"` + state + `","waitingOnHuman":"unknown","observation":{"agentWait":{"kind":"hook","prompt":"confirm"}}}}`), nil, nil
			},
		}
		st2, err := cli2.WorkerShow(context.Background(), "local", "ctx_2")
		if err != nil || !st2.Settled || !st2.Failed || st2.AgentWait == nil || st2.AgentWait.Prompt != "confirm" {
			t.Fatalf("state=%s unexpected status: %+v err=%v", state, st2, err)
		}
	}

	cliUnknown := &CLIClient{
		Runner: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte(`{"ok":true,"result":{"state":"running","waitingOnHuman":"unknown"}}`), nil, nil
		},
	}
	stUnknown, err := cliUnknown.WorkerShow(context.Background(), "local", "ctx_3")
	if err != nil || stUnknown.Settled || stUnknown.AgentWait != nil {
		t.Fatalf("expected running without wait, got %+v err=%v", stUnknown, err)
	}
}

func TestWorkerStartReceiptParsesOrca14320Fields(t *testing.T) {
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, _ ...string) ([]byte, []byte, error) {
			return []byte(`{"ok":true,"result":{"dispatchId":"ctx_9","runId":"run_9","worker":{"worktreeId":"repo::/wt/path","agentTerminalHandle":"term_9"}}}`), nil, nil
		},
	}
	rec, err := cli.WorkerStart(context.Background(), WorkerStartRequest{Worktree: "current", Agent: "codex"})
	if err != nil {
		t.Fatalf("WorkerStart failed: %v", err)
	}
	if rec.DispatchID != "ctx_9" || rec.RunID != "run_9" || rec.Worktree != "repo::/wt/path" || rec.Terminal != "term_9" {
		t.Fatalf("unexpected receipt: %+v", rec)
	}
}

func TestWorkerStopAndReleasePinLocalRunHome(t *testing.T) {
	var calls [][]string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, append([]string(nil), args...))
			return []byte(`{"ok":true,"result":{}}`), nil, nil
		},
	}
	if err := cli.WorkerStop(context.Background(), "NUC", "ctx_1"); err != nil {
		t.Fatalf("WorkerStop: %v", err)
	}
	if err := cli.WorkerRelease(context.Background(), "NUC", "ctx_1"); err != nil {
		t.Fatalf("WorkerRelease: %v", err)
	}
	for _, call := range calls {
		if idx := slices.Index(call, "--environment"); idx < 0 || call[idx+1] != "local" {
			t.Fatalf("expected --environment local, got %v", call)
		}
	}
}

func TestWorktreeShowParsesNestedAndStripsRefsHeads(t *testing.T) {
	var captured []string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			captured = append([]string(nil), args...)
			return []byte(`{"ok":true,"result":{"worktree":{"id":"repo-1::/tmp/wt","repoId":"repo-1","path":"/tmp/wt","branch":"refs/heads/ff/demo/01","head":"abc123","displayName":"demo-01","git":{"path":"/tmp/wt","branch":"refs/heads/ff/demo/01","head":"abc123"}}}}`), nil, nil
		},
	}
	info, err := cli.WorktreeShow(context.Background(), "local", "repo-1::/tmp/wt")
	if err != nil {
		t.Fatalf("WorktreeShow failed: %v", err)
	}
	if idx := slices.Index(captured, "--worktree"); idx < 0 || captured[idx+1] != "id:repo-1::/tmp/wt" {
		t.Fatalf("expected normalized id: selector, got %v", captured)
	}
	if info.ID != "repo-1::/tmp/wt" || info.Path != "/tmp/wt" || info.Branch != "ff/demo/01" || info.Head != "abc123" || info.DisplayName != "demo-01" {
		t.Fatalf("unexpected WorktreeInfo: %+v", info)
	}
}

func TestWorktreeRemoveArgsAndSelectorNormalization(t *testing.T) {
	var captured []string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			captured = append([]string(nil), args...)
			return []byte(`{"ok":true,"result":{"removed":true}}`), nil, nil
		},
	}
	// Must refuse implicit selectors before invoking CLI.
	for _, bad := range []string{"", "current", "active", "CURRENT"} {
		if err := cli.WorktreeRemove(context.Background(), "local", bad, true, true); err == nil {
			t.Fatalf("expected refusal for selector %q", bad)
		}
	}
	if len(captured) != 0 {
		t.Fatalf("CLI must not be invoked for refused selectors, got %v", captured)
	}
	if err := cli.WorktreeRemove(context.Background(), "local", "repo-1::/tmp/wt", true, true); err != nil {
		t.Fatalf("WorktreeRemove failed: %v", err)
	}
	for _, want := range []string{"worktree", "rm", "--environment", "local", "--worktree", "id:repo-1::/tmp/wt", "--force", "--delete-branch", "--json"} {
		if !slices.Contains(captured, want) {
			t.Fatalf("missing %q in %v", want, captured)
		}
	}
}

func TestBuildWorkerStartArgsLocalNewChildKeepsCreationFlags(t *testing.T) {
	args := BuildWorkerStartArgs(WorkerStartRequest{
		RunID:      "run_1",
		On:         "local",
		Worktree:   "new-child",
		BaseBranch: "main",
		Name:       "demo-01",
		Setup:      "run",
		Agent:      "codex",
		Model:      "gpt-6.2-sol",
	})
	for _, pair := range [][2]string{
		{"--environment", "local"},
		{"--worktree", "new-child"},
		{"--base-branch", "main"},
		{"--name", "demo-01"},
		{"--setup", "run"},
	} {
		idx := slices.Index(args, pair[0])
		if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
			t.Fatalf("missing %s %s in %v", pair[0], pair[1], args)
		}
	}
	if slices.Contains(args, "--on") || slices.Contains(args, "--repo") {
		t.Fatalf("local new-child must not include --on or empty --repo: %v", args)
	}
}
