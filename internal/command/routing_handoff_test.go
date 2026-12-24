package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/orca"
)

type stubOrcaClient struct {
	installed map[string][]orca.InstalledAgent
	models    map[string][]orca.AgentModelInfo
}

func (s *stubOrcaClient) AgentInstalled(_ context.Context, env string) ([]orca.InstalledAgent, error) {
	return s.installed[env], nil
}
func (s *stubOrcaClient) AgentModels(_ context.Context, env string) ([]orca.AgentModelInfo, error) {
	return s.models[env], nil
}
func (s *stubOrcaClient) RunCreate(_ context.Context, _ string) (string, error) { return "", nil }
func (s *stubOrcaClient) RunUse(_ context.Context, _ string) error              { return nil }
func (s *stubOrcaClient) WorkerStart(_ context.Context, _ orca.WorkerStartRequest) (*orca.WorkerStartReceipt, error) {
	return nil, nil
}
func (s *stubOrcaClient) CheckWait(_ context.Context, _ orca.CheckWaitRequest) (*orca.CheckDelivery, error) {
	return nil, nil
}
func (s *stubOrcaClient) WorkerShow(_ context.Context, _, _ string) (*orca.WorkerStatus, error) {
	return nil, nil
}
func (s *stubOrcaClient) WorkerRead(_ context.Context, _, _ string) (string, error) { return "", nil }
func (s *stubOrcaClient) WorkerStop(_ context.Context, _, _ string) error           { return nil }
func (s *stubOrcaClient) WorkerRelease(_ context.Context, _, _ string) error        { return nil }
func (s *stubOrcaClient) WorktreeShow(_ context.Context, _, _ string) (*orca.WorktreeInfo, error) {
	return nil, nil
}
func (s *stubOrcaClient) WorktreeRemove(_ context.Context, _, _ string, _, _ bool) error {
	return nil
}

func TestRoutingShowCheckAndHandoffDryRun(t *testing.T) {
	dir := t.TempDir()
	_ = initTestGitRepo(t, dir)
	_ = os.MkdirAll(filepath.Join(dir, ".flowforge"), 0o755)
	cfg := `version: "6.0.0"
docs_dir: ff-wiki
orca:
  default_env: local
  envs:
    NUC:
      repo: "id:repo-nuc"
routing:
  backend:
    agent: codex
    model: gpt-6.2-sol
    effort: medium
    env: NUC
  frontend:
    agent: antigravity
    model: gemini-4-neon-high
    env: NUC
`
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte(cfg), 0o644)
	pDir := filepath.Join(dir, "ff-wiki", "proposals", "2026", "12", "demo")
	_ = os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755)
	_ = os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/12/demo\ntitle: Demo\nstatus: active\nruntime: internal\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "tickets", "01-a.md"), []byte("---\nid: \"01\"\ntitle: A\nstatus: open\ncapability: backend\n---\n"), 0o644)

	withWorkingDir(t, dir)

	showOut, _, err := execCLI(t, "routing", "show")
	if err != nil || !strings.Contains(showOut, "gpt-6.2-sol") {
		t.Fatalf("routing show failed: %v\n%s", err, showOut)
	}

	origFactory := orcaClientFactory
	defer func() { orcaClientFactory = origFactory }()
	orcaClientFactory = func() orca.Client {
		return &stubOrcaClient{
			installed: map[string][]orca.InstalledAgent{
				"NUC": {{ID: "codex", Name: "Codex"}},
			},
			models: map[string][]orca.AgentModelInfo{
				"NUC": {{Agent: "codex", Models: []orca.AgentModelEntry{{ID: "gpt-6.2-sol"}}}},
			},
		}
	}

	chkOut, _, err := execCLI(t, "routing", "check")
	if err == nil || !strings.Contains(chkOut, "antigravity") {
		t.Fatalf("expected routing check to flag missing antigravity on NUC, got err=%v out=%s", err, chkOut)
	}

	// Dirty tree must reject real handoff, while --dry-run succeeds with preview.
	_ = os.WriteFile(filepath.Join(dir, "dirty.txt"), []byte("wip"), 0o644)
	if _, _, err := execCLI(t, "handoff", "demo", "--on", "NUC"); err == nil {
		t.Fatal("expected dirty working tree to abort handoff")
	}
	dryOut, _, err := execCLI(t, "handoff", "demo", "--on", "NUC", "--agent", "codex", "--dry-run")
	if err != nil || !strings.Contains(dryOut, "flowforge run 2026/12/demo --local-only") {
		t.Fatalf("handoff --dry-run unexpected: err=%v out=%s", err, dryOut)
	}
}

func TestHandoffRejectsMultiGitAndGitignoredDocs(t *testing.T) {
	dir := t.TempDir()
	_ = initTestGitRepo(t, dir)
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/local/*\n/src/*\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, ".flowforge"), 0o755)
	cfg := `version: "6.0.0"
docs_dir: local/flowforge
orca:
  default_env: local
  envs:
    NUC:
      repo: "id:repo-nuc"
`
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte(cfg), 0o644)
	pDir := filepath.Join(dir, "local", "flowforge", "proposals", "2026", "12", "demo")
	_ = os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755)
	_ = os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/12/demo\ntitle: Demo\nstatus: active\nruntime: internal\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "tickets", "01-a.md"), []byte("---\nid: \"01\"\ntitle: A\nstatus: open\n---\n"), 0o644)

	// Add a nested git repo under src/svc.
	svc := filepath.Join(dir, "src", "svc")
	_ = os.MkdirAll(svc, 0o755)
	_ = initTestGitRepo(t, svc)
	// Update config with projects so DetectTopology identifies multi-git.
	cfg += "projects:\n  - id: svc\n    srcDirs: [src/svc]\n"
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte(cfg), 0o644)

	withWorkingDir(t, dir)
	_, _, err := execCLI(t, "handoff", "demo", "--on", "NUC")
	if err == nil || !strings.Contains(err.Error(), "multi-git") || !strings.Contains(err.Error(), "gitignored") {
		t.Fatalf("expected multi-git + gitignored docs_dir rejection, got %v", err)
	}
}
