package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/config"
)

func TestV6AgentsDeployAllHostsAndIdempotent(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig()
	deployed, err := deploySubagents(root, &cfg, "")
	if err != nil {
		t.Fatalf("deploySubagents failed: %v", err)
	}
	if len(deployed) != 4 {
		t.Fatalf("expected 4 deployed inner roles, got %d: %v", len(deployed), deployed)
	}

	for _, rel := range []string{
		".claude/agents/flowforge-implementer.md",
		".opencode/agent/flowforge-reviewer.md",
		".codex/agents/flowforge-planner.toml",
		".pi/agents/flowforge-investigator.md",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("expected deployed file %s: %v", rel, err)
		}
	}

	// Ensure deprecated pi extension is never deployed.
	if _, err := os.Stat(filepath.Join(root, ".pi", "extensions", "flowforge.ts")); !os.IsNotExist(err) {
		t.Errorf("deprecated .pi/extensions/flowforge.ts must not be deployed in v6")
	}

	// Idempotent second deploy & status check.
	statuses, err := computeSubagentStatus(root, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !statuses.Current {
		t.Fatalf("expected all deployed subagents current, got %+v", statuses)
	}
}

func TestV6AgentsHostSelectionDisabledAndDrift(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Agents.Hosts = []string{"codex", "pi"}
	cfg.Agents.Disabled = []string{"flowforge-planner"}
	cfg.Agents.ModelHostOverrides = map[string]map[string]config.ModelValue{
		"codex": {
			"flowforge-implementer": {Model: "gpt-6.2-sol", ReasoningEffort: "medium"},
		},
	}
	if _, err := deploySubagents(root, &cfg, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "agents", "flowforge-implementer.md")); !os.IsNotExist(err) {
		t.Error("unselected claude host should not receive files")
	}
	if _, err := os.Stat(filepath.Join(root, ".codex", "agents", "flowforge-planner.toml")); !os.IsNotExist(err) {
		t.Error("disabled subagent should not be deployed")
	}
	implPath := filepath.Join(root, ".codex", "agents", "flowforge-implementer.toml")
	data, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `model = "gpt-6.2-sol"`) || !strings.Contains(string(data), `model_reasoning_effort = "medium"`) {
		t.Fatalf("model pinning missing from compiled codex agent:\n%s", data)
	}

	// Induce drift and confirm status detects it.
	_ = os.WriteFile(implPath, []byte("drifted\n"), 0o644)
	statuses, err := computeSubagentStatus(root, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	var sawDrifted bool
	for _, s := range statuses.Entries {
		if strings.Contains(s.Target, "flowforge-implementer.toml") && s.State == "drifted" {
			sawDrifted = true
		}
	}
	if !sawDrifted {
		t.Fatalf("expected drifted status for codex/flowforge-implementer, got %+v", statuses)
	}

	// Switch hosts to [codex] only → cleans stale .pi/agents files.
	cfg.Agents.Hosts = []string{"codex"}
	if _, err := deploySubagents(root, &cfg, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pi", "agents", "flowforge-reviewer.md")); !os.IsNotExist(err) {
		t.Error("deselected pi subagent should have been cleaned")
	}
}

func initializeTestProject(root string) error {
	if err := os.MkdirAll(filepath.Join(root, config.ConfigDirName), 0o755); err != nil {
		return err
	}
	return os.WriteFile(config.ConfigPath(root), []byte("version: \"6.0.0\"\ndocs_dir: ff-wiki\n"), 0o644)
}

func loadReasoningConfig(t *testing.T, root, body string) *config.Config {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, config.ConfigDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.ConfigPath(root), []byte("version: \"6.0.0\"\ndocs_dir: ff-wiki\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func snapshotAgentArtifacts(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	for _, rel := range []string{".claude/agents", ".opencode/agent", ".codex/agents", ".pi/agents"} {
		dir := filepath.Join(root, rel)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			p := filepath.Join(dir, e.Name())
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			snap[filepath.ToSlash(filepath.Join(rel, e.Name()))] = string(b)
		}
	}
	return snap
}

func assertArtifactsEqual(t *testing.T, want, got map[string]string) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("artifact count mismatch: want %d, got %d", len(want), len(got))
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("artifact %s changed:\nwant:\n%s\ngot:\n%s", k, v, got[k])
		}
	}
}
