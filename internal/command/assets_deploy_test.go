package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV6DeployManagedAssetsPreservesUserContentAndCleansStaleSkills(t *testing.T) {
	root := t.TempDir()
	docsRoot := filepath.Join(root, "ff-wiki")

	// Seed custom standards doc, stale flowforge-* skill, user skill, and AGENTS.md with custom rules.
	_ = os.MkdirAll(filepath.Join(docsRoot, "agents"), 0o755)
	_ = os.WriteFile(filepath.Join(docsRoot, "agents", "standards.md"), []byte("custom-standards"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, ".agents", "skills", "flowforge-obsolete-v5"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".agents", "skills", "flowforge-obsolete-v5", "SKILL.md"), []byte("old"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, ".agents", "skills", "my-custom-skill"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".agents", "skills", "my-custom-skill", "SKILL.md"), []byte("keep"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# My Repo Rules\nKeep me intact.\n\n<!-- FLOWFORGE:START -->\nold\n<!-- FLOWFORGE:END -->\n"), 0o644)

	if err := deployManagedAssets(root, docsRoot); err != nil {
		t.Fatalf("deployManagedAssets failed: %v", err)
	}

	// Custom standards preserved.
	std, _ := os.ReadFile(filepath.Join(docsRoot, "agents", "standards.md"))
	if string(std) != "custom-standards" {
		t.Fatalf("custom standards.md overwritten: %q", std)
	}
	// Stale flowforge-* skill cleaned; custom user skill preserved.
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "flowforge-obsolete-v5")); !os.IsNotExist(err) {
		t.Error("stale flowforge-obsolete-v5 skill was not removed")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "my-custom-skill", "SKILL.md")); err != nil {
		t.Error("user skill my-custom-skill must be preserved")
	}
	// AGENTS.md custom rules preserved while managed block updated to v6.
	agentsData, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	text := string(agentsData)
	if !strings.Contains(text, "# My Repo Rules\nKeep me intact.") {
		t.Fatalf("AGENTS.md custom header lost:\n%s", text)
	}
	if !strings.Contains(text, "FlowForge v6 Workflow") {
		t.Fatalf("AGENTS.md managed block not updated to v6:\n%s", text)
	}
}
