package command

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
	"flowforge/internal/workspace"
)

var (
	checkDir     string
	checkJSON    bool
	checkStrict  bool
	checkFeature string
	checkFull    bool
	checkAll     bool
)

func newCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Validate proposal contracts, ticket DAG, and deterministic v6 checks",
		Long: `Scans active proposals (or all proposals with --all), constructs the ticket
DAG, and runs deterministic v6 checks:
1. Cycles, dangling references, and self-dependencies
2. Required metadata, routing capability validity, upstream design_rev mismatch
3. External-runtime real verification presence, repair_of provenance
4. Wave budget (ticket-batch-sprawl), ready write_set overlaps, roadmap dead links`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := checkDir
			if dir == "" {
				var err error
				dir, err = config.ResolveProposalsDir(".")
				if err != nil {
					return err
				}
			}

			catalog, err := discoverProposalCatalogWithOpts(dir, checkAll)
			if err != nil {
				return fmt.Errorf("discovering artifacts in %s: %w", dir, err)
			}
			issues := catalog.Tickets

			if projectRoot, rerr := config.FindProjectRoot(dir); rerr == nil {
				cfg, _ := config.Load(projectRoot)
				for _, iss := range issues {
					if iss.Status.IsTerminal() {
						continue
					}
					if _, terr := workspace.ResolveTicketTarget(projectRoot, cfg, iss.WriteSet, iss.ProtectedTests); terr != nil {
						catalog.Diagnostics = append(catalog.Diagnostics, tracker.Diagnostic{
							Code:     tracker.DiagnosticCode("invalid-git-target"),
							Severity: tracker.SeverityBlocker,
							Artifact: iss.FilePath,
							Message:  terr.Error(),
							Source:   tracker.SourceLocation{Path: iss.FilePath},
						})
					}
				}
			}

			g := tracker.BuildGraph(issues)
			result := g.CheckDependencies()
			scopedDiagnostics := filterDiagnosticsByFeature(catalog.Diagnostics, checkFeature)

			isValid := !result.HasCycles && len(result.Dangling) == 0 && len(result.SelfBlocked) == 0
			for _, diagnostic := range catalog.Diagnostics {
				if diagnostic.Severity == tracker.SeverityBlocker || (checkStrict && (diagnostic.Severity == tracker.SeverityGap || diagnostic.Severity == tracker.SeverityWarning)) {
					isValid = false
				}
			}

			if checkJSON {
				var out map[string]any
				if checkFull {
					out = map[string]any{
						"valid":           isValid,
						"proposals_count": len(catalog.Proposals),
						"issues_count":    len(issues),
						"cycles":          result.Cycles,
						"dangling":        result.Dangling,
						"self_blocked":    result.SelfBlocked,
						"diagnostics":     catalog.Diagnostics,
						"artifacts_count": len(catalog.Artifacts),
					}
				} else {
					out = map[string]any{
						"valid":           isValid,
						"proposals_count": len(catalog.Proposals),
						"issues_count":    len(issues),
						"cycles":          result.Cycles,
						"dangling":        result.Dangling,
						"self_blocked":    result.SelfBlocked,
						"diagnostics":     summarizeDiagnostics(scopedDiagnostics),
						"artifacts_count": len(catalog.Artifacts),
						"detail":          "pass --full for complete diagnostics",
					}
				}
				var data []byte
				if checkFull {
					data, err = json.MarshalIndent(out, "", "  ")
				} else {
					data, err = json.Marshal(out)
				}
				if err != nil {
					return err
				}
				cmd.Println(string(data))
				if !isValid {
					return errPolicyViolation
				}
				return nil
			}

			cmd.Printf("Checked %d ticket(s) across %d proposal(s) in %s\n", len(issues), len(catalog.Proposals), dir)
			if checkFeature != "" {
				cmd.Printf("(diagnostics scoped to %s; validity computed globally)\n", checkFeature)
			}
			printDiagnosticsForMode(cmd, scopedDiagnostics, checkFull)

			if isValid {
				cmd.Println("✓ Proposal contracts and DAG are healthy.")
				return nil
			}

			if result.HasCycles {
				cmd.Println("\n❌ ERROR: Circular dependency detected:")
				for i, cycle := range result.Cycles {
					cmd.Printf("  Cycle #%d: %v\n", i+1, cycle)
				}
			}
			if len(result.Dangling) > 0 {
				cmd.Println("\n⚠️ WARNING: Dangling references:")
				for _, d := range result.Dangling {
					cmd.Printf("  Issue %s is blocked by missing #%s\n", d.IssueID, d.BlockerID)
				}
			}
			if len(result.SelfBlocked) > 0 {
				cmd.Println("\n❌ ERROR: Self-dependency detected:")
				for _, s := range result.SelfBlocked {
					cmd.Printf("  Issue %s is blocked by itself\n", s)
				}
			}
			return errPolicyViolation
		},
	}

	cmd.Flags().StringVarP(&checkDir, "dir", "d", "", "Directory to scan (default: <docs_dir>/proposals)")
	cmd.Flags().BoolVar(&checkJSON, "json", false, "Output in JSON format")
	cmd.Flags().BoolVar(&checkStrict, "strict", false, "Make warnings and gaps fail validation")
	cmd.Flags().StringVar(&checkFeature, "feature", "", "Proposal ID/slug to scope reported diagnostics to")
	cmd.Flags().BoolVar(&checkFull, "full", false, "Emit complete diagnostics")
	cmd.Flags().BoolVar(&checkAll, "all", false, "Include completed/cancelled/paused proposals")
	return cmd
}
