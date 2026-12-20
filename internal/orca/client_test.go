package orca

import (
	"context"
	"errors"
	"slices"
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

func TestRunCreateUsesObjectiveFlag(t *testing.T) {
	var captured []string
	cli := &CLIClient{
		Runner: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
			captured = append([]string(nil), args...)
			return []byte(`{"ok":true,"result":{"runId":"run_42"}}`), nil, nil
		},
	}
	id, err := cli.RunCreate(context.Background(), "Execute demo proposal")
	if err != nil || id != "run_42" {
		t.Fatalf("RunCreate = (%q, %v), want (run_42, nil)", id, err)
	}
	if !slices.Contains(captured, "--objective") || slices.Contains(captured, "--title") {
		t.Fatalf("RunCreate must pass --objective (not --title), got: %v", captured)
	}
}
