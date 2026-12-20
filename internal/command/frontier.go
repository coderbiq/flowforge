package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

var (
	frontierDir         string
	frontierJSON        bool
	frontierQuiet       bool
	frontierStrict      bool
	frontierIncludeGaps bool
	frontierFeature     string
	frontierFull        bool
	frontierAll         bool
)

var errPolicyViolation = errors.New("policy violation")

func newFrontierCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "frontier",
		Short: "Extract unblocked ready tickets and scheduling queues",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := frontierDir
			if dir == "" {
				var err error
				dir, err = config.ResolveProposalsDir(".")
				if err != nil {
					return err
				}
			}

			catalog, err := discoverProposalCatalogWithOpts(dir, frontierAll)
			if err != nil {
				return fmt.Errorf("discovering artifacts in %s: %w", dir, err)
			}
			issues := catalog.Tickets
			g := tracker.BuildGraph(issues)
			check := g.CheckDependencies()
			frontier := g.ComputeFrontier()

			// Partition Ready by blockers/gaps.
			blockedByDiag := map[string]tracker.Diagnostic{}
			gapByDiag := map[string]tracker.Diagnostic{}
			for _, d := range catalog.Diagnostics {
				abs := filepath.Clean(d.Artifact)
				if d.Severity == tracker.SeverityBlocker {
					blockedByDiag[abs] = d
				} else if d.Severity == tracker.SeverityGap && !frontierIncludeGaps {
					gapByDiag[abs] = d
				}
			}

			var ready []*tracker.Issue
			var gaps []*tracker.Issue
			for _, t := range frontier.Ready {
				abs := filepath.Clean(t.FilePath)
				if _, isBlocked := blockedByDiag[abs]; isBlocked {
					frontier.Blocked = append(frontier.Blocked, tracker.BlockedInfo{
						Issue:     t,
						WaitingOn: []string{string(blockedByDiag[abs].Code)},
					})
					continue
				}
				if _, isGap := gapByDiag[abs]; isGap {
					gaps = append(gaps, t)
					continue
				}
				ready = append(ready, t)
			}

			ready = filterIssuesByFeature(ready, frontierFeature)
			gaps = filterIssuesByFeature(gaps, frontierFeature)
			inProgress := filterIssuesByFeature(frontier.InProgress, frontierFeature)
			pendingVerify := filterIssuesByFeature(frontier.PendingVerify, frontierFeature)
			needsRepair := filterIssuesByFeature(frontier.NeedsRepair, frontierFeature)
			draft := filterIssuesByFeature(frontier.Draft, frontierFeature)
			upstreamChanged := filterIssuesByFeature(frontier.UpstreamChanged, frontierFeature)
			blocked := filterBlockedByFeature(frontier.Blocked, frontierFeature)
			diags := filterDiagnosticsByFeature(catalog.Diagnostics, frontierFeature)

			if frontierJSON {
				var out map[string]any
				if frontierFull {
					out = map[string]any{
						"ready":            ready,
						"gaps":             gaps,
						"in_progress":      inProgress,
						"pending_verify":   pendingVerify,
						"needs_repair":     needsRepair,
						"draft":            draft,
						"upstream_changed": upstreamChanged,
						"blocked":          blocked,
						"cycles":           check.Cycles,
						"diagnostics":      diags,
					}
				} else {
					out = map[string]any{
						"ready":            ticketRefs(ready),
						"gaps":             ticketRefs(gaps),
						"in_progress":      ticketRefs(inProgress),
						"pending_verify":   ticketRefs(pendingVerify),
						"needs_repair":     ticketRefs(needsRepair),
						"draft":            ticketRefs(draft),
						"upstream_changed": ticketRefs(upstreamChanged),
						"blocked":          blockedSummaries(blocked),
						"cycles":           check.Cycles,
						"diagnostics":      summarizeDiagnostics(diags),
					}
				}
				var data []byte
				if frontierFull {
					data, err = json.MarshalIndent(out, "", "  ")
				} else {
					data, err = json.Marshal(out)
				}
				if err != nil {
					return err
				}
				cmd.Println(string(data))
				return frontierPolicyErr(check, catalog.Diagnostics)
			}

			if frontierQuiet {
				for _, t := range ready {
					cmd.Println(t.FilePath)
				}
				return frontierPolicyErr(check, catalog.Diagnostics)
			}

			if check.HasCycles {
				fmt.Fprintf(os.Stderr, "⚠️ WARNING: circular dependencies detected (%d cycle(s))\n", len(check.Cycles))
			}

			printQueue := func(title string, list []*tracker.Issue) {
				if len(list) == 0 {
					return
				}
				cmd.Printf("=== %s (%d) ===\n", title, len(list))
				for _, t := range list {
					capStr := ""
					if t.Capability != "" {
						capStr = " [" + t.Capability + "]"
					}
					cmd.Printf("  %s/%s  %s%s  (%s)\n", t.Feature, t.ID, t.Title, capStr, t.FilePath)
				}
			}

			printQueue("READY", ready)
			if len(ready) == 0 {
				cmd.Println("=== READY (0) ===")
				cmd.Println("  (none)")
			}
			printQueue("IN PROGRESS", inProgress)
			printQueue("PENDING VERIFY", pendingVerify)
			printQueue("NEEDS REPAIR", needsRepair)
			printQueue("UPSTREAM CHANGED", upstreamChanged)
			printQueue("DRAFT", draft)
			printQueue("GAPS", gaps)
			if len(blocked) > 0 {
				cmd.Printf("=== BLOCKED (%d) ===\n", len(blocked))
				for _, b := range blocked {
					cmd.Printf("  %s/%s  %s  (waiting on: %v)\n", b.Issue.Feature, b.Issue.ID, b.Issue.Title, b.WaitingOn)
				}
			}
			printDiagnosticsForMode(cmd, diags, frontierFull)
			return frontierPolicyErr(check, catalog.Diagnostics)
		},
	}

	cmd.Flags().StringVarP(&frontierDir, "dir", "d", "", "Directory to scan (default: <docs_dir>/proposals)")
	cmd.Flags().BoolVar(&frontierJSON, "json", false, "Output in JSON format")
	cmd.Flags().BoolVarP(&frontierQuiet, "quiet", "q", false, "Print only ready ticket paths")
	cmd.Flags().BoolVar(&frontierStrict, "strict", false, "Fail on any unwaived warning or gap")
	cmd.Flags().BoolVar(&frontierIncludeGaps, "include-gaps", false, "Include gap-flagged tickets in ready queue")
	cmd.Flags().StringVar(&frontierFeature, "feature", "", "Scope output to one proposal ID or slug")
	cmd.Flags().BoolVar(&frontierFull, "full", false, "Emit full verbose output")
	cmd.Flags().BoolVar(&frontierAll, "all", false, "Include non-active proposals")
	return cmd
}

func frontierPolicyErr(check tracker.CheckResult, diags []tracker.Diagnostic) error {
	if check.HasCycles || len(check.SelfBlocked) > 0 {
		return errPolicyViolation
	}
	if !frontierStrict {
		return nil
	}
	for _, d := range diags {
		if d.Severity == tracker.SeverityBlocker || d.Severity == tracker.SeverityGap || d.Severity == tracker.SeverityWarning {
			return errPolicyViolation
		}
	}
	return nil
}
