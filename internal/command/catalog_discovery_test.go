package command

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

func TestDiscoverProposalCatalogPassesMaxActiveTickets(t *testing.T) {
	projectRoot := t.TempDir()
	configPath := config.ConfigPath(projectRoot)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	proposals := filepath.Join(projectRoot, "docs", "proposals")
	issues := filepath.Join(proposals, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 7; i++ {
		status := "open"
		if i == 7 {
			status = "pending-verify"
		}
		path := filepath.Join(issues, fmt.Sprintf("%02d-work.md", i))
		body := fmt.Sprintf("---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# %02d: work\n\n**Blocked by:** None\n**Status:** %s\n", i, status)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, yaml string
		warn       bool
	}{
		{"default", "version: 5.0.0\n", true},
		{"raised", "version: 5.0.0\nplan:\n  max_active_tickets: 8\n", false},
		{"zero", "version: 5.0.0\nplan:\n  max_active_tickets: 0\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(configPath, []byte(tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			catalog, err := discoverProposalCatalog(proposals)
			if err != nil {
				t.Fatal(err)
			}
			var count int
			for _, diagnostic := range catalog.Diagnostics {
				if diagnostic.Code == tracker.DiagnosticTicketBatchSprawl {
					count++
					if diagnostic.Artifact != filepath.Dir(issues) || diagnostic.Severity != tracker.SeverityWarning {
						t.Fatalf("wrong diagnostic: %+v", diagnostic)
					}
				}
			}
			want := 0
			if tc.warn {
				want = 1
			}
			if count != want {
				t.Fatalf("ticket-batch-sprawl count = %d, want %d for %q", count, want, tc.yaml)
			}
		})
	}
}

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
// `check` and `frontier` report without touching either command. The fixture
// carries six Fix: Changes so the third threshold (max_fix_changes) is proven
// end to end in both directions: over the default budget of five it warns, and
// under a configured eight it stays silent.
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
		"## Review rounds\n\n### Round 0\n\n- axis: standards\n\n### Round 0 (recheck 1)\n\n- axis: standards\n\n### Round 0 (recheck 2)\n\n- axis: standards\n\n### Round 0 (recheck 3)\n\n- axis: standards\n\n### Round 1\n\n- axis: standards\n\n### Round 2\n\n- axis: standards\n\n" +
		"## Changes\n\n" +
		"- [ ] 2. Fix: repair the round two finding\n" +
		"- [ ] 3. Fix: repair the artifact bloat finding\n" +
		"- [ ] 4. Fix: narrow the diagnostic message\n" +
		"- [ ] 5. Fix: keep the waiver target exact\n" +
		"- [ ] 6. Fix: document the raised threshold\n" +
		"- [ ] 7. Fix: re-run the focused suite\n" +
		"- [ ] 8. Fix: repair seven\n" +
		"- [ ] 9. Fix: repair eight\n" +
		"- [ ] 10. Fix: repair nine\n" +
		"- [ ] 11. Fix: repair ten\n" +
		"- [ ] 12. Fix: repair eleven\n\n" +
		"## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n\n" +
		"## Notes\n\n" + strings.Repeat("n", 70*1024) + "\n"
	ticketPath := filepath.Join(issues, "01-capped.md")
	if err := os.WriteFile(ticketPath, []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}

	evidence := filepath.Join(projectRoot, "docs", "proposals", "feature", "evidence")
	if err := os.MkdirAll(evidence, 0o755); err != nil {
		t.Fatal(err)
	}
	dumpPath := filepath.Join(evidence, "dump.json")
	if err := os.WriteFile(dumpPath, []byte(strings.Repeat("x", 300*1024)), 0o644); err != nil {
		t.Fatal(err)
	}

	scanDir := filepath.Join(projectRoot, "docs", "proposals")

	// Shipped defaults: all five convergence/bloat diagnostics fire (including
	// ticket-level 64 KiB bloat and non-ticket 256 KiB bloat).
	if err := os.WriteFile(configPath, []byte("version: 5.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defaults, err := discoverProposalCatalog(scanDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{
		"review-round-cap",
		"round0-recheck-cap",
		"fix-change-sprawl",
		"fix-change-cap",
		"verification-artifact-bloat",
	} {
		if !hasEvidenceCode(defaults.Diagnostics, code) {
			t.Fatalf("default review.* thresholds must report %s: %v", code, defaults.Diagnostics)
		}
	}
	var ticketBloated, dumpBloated bool
	for _, d := range defaults.Diagnostics {
		if d.Code == tracker.DiagnosticVerificationArtifactBloat {
			if d.Artifact == ticketPath {
				ticketBloated = true
			}
			if d.Artifact == dumpPath {
				dumpBloated = true
			}
		}
	}
	if !ticketBloated || !dumpBloated {
		t.Fatalf("default budgets must warn on both 70 KiB ticket (%v) and 300 KiB dump (%v)", ticketBloated, dumpBloated)
	}

	// Raised thresholds: all five diagnostics stay silent.
	raised := "version: 5.0.0\nreview:\n  max_rounds: 3\n  max_round0_rechecks: 4\n  max_fix_changes: 12\n  max_fix_changes_hard: 14\n  max_artifact_bytes: 524288\n  max_ticket_bytes: 131072\n"
	if err := os.WriteFile(configPath, []byte(raised), 0o644); err != nil {
		t.Fatal(err)
	}
	configured, err := discoverProposalCatalog(scanDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{
		"review-round-cap",
		"round0-recheck-cap",
		"fix-change-sprawl",
		"fix-change-cap",
		"verification-artifact-bloat",
	} {
		if hasEvidenceCode(configured.Diagnostics, code) {
			t.Fatalf("configured review.* thresholds must silence %s: %v", code, configured.Diagnostics)
		}
	}
}
