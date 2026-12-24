package config

import "testing"

func TestWorkspaceAndDefaultWorktreeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.Workspace.Topology = "multi-git"
	cfg.Orca.DefaultWorktree = "current"
	cfg.Orca.IsolatedBackend = "orca"
	if err := cfg.Save(dir); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Workspace.Topology != "multi-git" {
		t.Fatalf("Workspace.Topology = %q, want multi-git", loaded.Workspace.Topology)
	}
	if loaded.Orca.DefaultWorktree != "current" {
		t.Fatalf("Orca.DefaultWorktree = %q, want current", loaded.Orca.DefaultWorktree)
	}
	if loaded.Orca.IsolatedBackend != "orca" {
		t.Fatalf("Orca.IsolatedBackend = %q, want orca", loaded.Orca.IsolatedBackend)
	}
}

func TestExplicitRouteWorktreePrecedence(t *testing.T) {
	cfg := &Config{
		Orca: OrcaConfig{
			DefaultWorktree: "current",
		},
		Routing: map[string]RouteRule{
			"backend":  {Agent: "codex"},
			"frontend": {Agent: "pi", Worktree: "isolated"},
			"reviewer": {Agent: "opencode", Worktree: "folder:rev-1"},
		},
		Agents: AgentsConfig{
			ModelSets: map[string]ModelSetConfig{
				"alt": {
					Routing: map[string]RouteRule{
						"frontend": {Worktree: "current"},
					},
				},
			},
		},
	}

	// Base unset -> falls back to orca.default_worktree
	if got := cfg.ExplicitRouteWorktree("", "backend"); got != "current" {
		t.Fatalf("backend (base) = %q, want current", got)
	}
	// Base explicit overrides default_worktree
	if got := cfg.ExplicitRouteWorktree("", "frontend"); got != "isolated" {
		t.Fatalf("frontend (base) = %q, want isolated", got)
	}
	// Active model set overlay overrides base routing
	if got := cfg.ExplicitRouteWorktree("alt", "frontend"); got != "current" {
		t.Fatalf("frontend (alt) = %q, want current", got)
	}
	// frontend_reviewer falls back to reviewer before orca.default_worktree
	if got := cfg.ExplicitRouteWorktree("", "frontend_reviewer"); got != "folder:rev-1" {
		t.Fatalf("frontend_reviewer = %q, want folder:rev-1", got)
	}
	// EffectiveRouting also inherits default_worktree
	eff, err := cfg.EffectiveRouting("")
	if err != nil {
		t.Fatalf("EffectiveRouting failed: %v", err)
	}
	if eff["backend"].Worktree != "current" {
		t.Fatalf("EffectiveRouting[backend].Worktree = %q, want current", eff["backend"].Worktree)
	}
	if eff["frontend"].Worktree != "isolated" {
		t.Fatalf("EffectiveRouting[frontend].Worktree = %q, want isolated", eff["frontend"].Worktree)
	}
	// Without default_worktree or routing worktree, ExplicitRouteWorktree returns "" while Normalize still returns isolated.
	empty := &Config{Routing: map[string]RouteRule{"backend": {Agent: "codex"}}}
	if got := empty.ExplicitRouteWorktree("", "backend"); got != "" {
		t.Fatalf("empty ExplicitRouteWorktree = %q, want empty", got)
	}
	effEmpty, err := empty.EffectiveRouting("")
	if err != nil {
		t.Fatalf("EffectiveRouting empty failed: %v", err)
	}
	if effEmpty["backend"].Worktree != DefaultWorktreePolicy {
		t.Fatalf("empty EffectiveRouting[backend].Worktree = %q, want %q", effEmpty["backend"].Worktree, DefaultWorktreePolicy)
	}
}
