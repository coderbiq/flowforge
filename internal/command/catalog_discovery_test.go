package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

func TestEvidenceOptionsFlowFromProjectConfig(t *testing.T) {
	projectRoot := t.TempDir()
	if err := initializeTestProject(projectRoot); err != nil {
		t.Fatal(err)
	}

	proposals := filepath.Join(projectRoot, "docs", "proposals", "legacy-proposal", "issues")
	if err := os.MkdirAll(proposals, 0755); err != nil {
		t.Fatal(err)
	}
	ticket := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01: x\n\n**Status:** closed\n\n## Changes\n\n- [x] 1. Done without evidence\n\n## Constraints\n\n- Write set: app/\n"
	if err := os.WriteFile(filepath.Join(proposals, "01-x.md"), []byte(ticket), 0644); err != nil {
		t.Fatal(err)
	}

	scanDir := filepath.Join(projectRoot, "docs", "proposals")

	catalog, err := discoverProposalCatalog(scanDir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvidenceCode(catalog.Diagnostics, "evidence-missing") {
		t.Fatal("expected evidence-missing without exemption config")
	}

	cfg, err := config.Load(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Evidence.ExemptProposals = []string{"legacy-proposal"}
	if err := cfg.Save(projectRoot); err != nil {
		t.Fatal(err)
	}

	// discoverProposalCatalog resolves the project root from the working
	// directory, so run from inside the temp project.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(projectRoot); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	catalog, err = discoverProposalCatalog(scanDir)
	if err != nil {
		t.Fatal(err)
	}
	if hasEvidenceCode(catalog.Diagnostics, "evidence-missing") {
		t.Fatal("exempt proposal must not report evidence diagnostics")
	}
}

func hasEvidenceCode(diagnostics []tracker.Diagnostic, code string) bool {
	for _, d := range diagnostics {
		if string(d.Code) == code {
			return true
		}
	}
	return false
}

// TestCatalogDiscoveryReviewThresholdsFromConfig pins design
// cli-convergence-gates 1.1: discoverProposalCatalog is the single pass-through
// point, so review.* thresholds written to .flowforge/config.yaml change what
// `check` and `frontier` report without touching either command.
func TestCatalogDiscoveryReviewThresholdsFromConfig(t *testing.T) {
	projectRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projectRoot, ".flowforge"), 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(projectRoot, ".flowforge", "config.yaml")

	issues := filepath.Join(projectRoot, "docs", "proposals", "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01: capped\n\n**Status:** open\n**Blocked by:** None\n\n" +
		"## Review rounds\n\n### Round 0\n\n- axis: standards\n\n### Round 1\n\n- axis: standards\n\n### Round 2\n\n- axis: standards\n\n" +
		"## Changes\n\n- [ ] 2. Fix: repair the round two finding\n\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"
	if err := os.WriteFile(filepath.Join(issues, "01-capped.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}

	evidence := filepath.Join(projectRoot, "docs", "proposals", "feature", "evidence")
	if err := os.MkdirAll(evidence, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(evidence, "dump.json"), []byte(strings.Repeat("x", 300*1024)), 0o644); err != nil {
		t.Fatal(err)
	}

	scanDir := filepath.Join(projectRoot, "docs", "proposals")

	// Shipped defaults: the capped ticket and the 300 KiB artifact both report.
	if err := os.WriteFile(configPath, []byte("version: 5.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defaults, err := discoverProposalCatalog(scanDir)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvidenceCode(defaults.Diagnostics, "review-round-cap") {
		t.Fatalf("default cap must report review-round-cap: %v", defaults.Diagnostics)
	}
	if !hasEvidenceCode(defaults.Diagnostics, "verification-artifact-bloat") {
		t.Fatalf("default budget must report verification-artifact-bloat")
	}

	// Raised thresholds: the same notebook stays quiet.
	raised := "version: 5.0.0\nreview:\n  max_rounds: 3\n  max_fix_changes: 8\n  max_artifact_bytes: 524288\n"
	if err := os.WriteFile(configPath, []byte(raised), 0o644); err != nil {
		t.Fatal(err)
	}
	configured, err := discoverProposalCatalog(scanDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"review-round-cap", "verification-artifact-bloat"} {
		if hasEvidenceCode(configured.Diagnostics, code) {
			t.Fatalf("configured review.* thresholds must silence %s: %v", code, configured.Diagnostics)
		}
	}
}
