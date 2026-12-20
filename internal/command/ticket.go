package command

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

func newTicketCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ticket",
		Short: "Ticket lifecycle commands (repair, resolve)",
	}
	cmd.AddCommand(newTicketRepairCmd(), newTicketResolveCmd())
	return cmd
}

func newTicketRepairCmd() *cobra.Command {
	var (
		blocksRaw string
		reason    string
		dir       string
	)
	cmd := &cobra.Command{
		Use:   "repair <ticket-path-or-id>",
		Short: "Mark a ticket needs_repair and spawn an <id>-r<N> repair ticket",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issue, err := locateTicket(args[0], dir)
			if err != nil {
				return err
			}
			var blocks []string
			for _, p := range strings.Split(blocksRaw, ",") {
				if t := strings.TrimSpace(p); t != "" {
					blocks = append(blocks, t)
				}
			}
			if strings.TrimSpace(reason) == "" {
				reason = "Defect or omission discovered; see repair context."
			}
			repairPath, repairID, err := createRepairTicketFor(issue, blocks, reason)
			if err != nil {
				return err
			}
			cmd.Printf("Marked %s as needs_repair; created repair ticket %s (%s)\n", issue.ID, repairID, repairPath)
			return nil
		},
	}
	cmd.Flags().StringVar(&blocksRaw, "blocks", "", "Comma-separated ticket IDs that must wait on this repair")
	cmd.Flags().StringVar(&reason, "reason", "", "Reason for opening the repair ticket")
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Optional proposals directory override")
	return cmd
}

func newTicketResolveCmd() *cobra.Command {
	var (
		acceptDeferred bool
		reason         string
		dir            string
	)
	cmd := &cobra.Command{
		Use:   "resolve <ticket-path-or-id>",
		Short: "Human adjudication exit to resolve a blocked/capped ticket",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !acceptDeferred {
				return fmt.Errorf("ticket resolve requires --accept-deferred")
			}
			if strings.TrimSpace(reason) == "" {
				return fmt.Errorf("ticket resolve requires --reason")
			}
			issue, err := locateTicket(args[0], dir)
			if err != nil {
				return err
			}
			targetStatus := tracker.StatusDone
			if issue.EffectiveVerifyEnv() == "local-physical" {
				targetStatus = tracker.StatusPendingVerify
			}
			now := time.Now().UTC().Format(time.RFC3339)
			if err := tracker.MutateTicketFrontmatter(issue.FilePath, func(fm map[string]any) {
				fm["status"] = string(targetStatus)
				fm["verified_at"] = now
				delete(fm, "blocked_reason")
			}); err != nil {
				return err
			}
			appendSimpleEvidenceLine(issue.ProposalDir, fmt.Sprintf("- `%s` resolved via --accept-deferred (%s): %s", issue.ID, now[:10], reason))
			cmd.Printf("Resolved %s → %s\n", issue.ID, targetStatus)
			return nil
		},
	}
	cmd.Flags().BoolVar(&acceptDeferred, "accept-deferred", false, "Accept remaining non-blocking/deferred findings")
	cmd.Flags().StringVar(&reason, "reason", "", "Human adjudication rationale")
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Optional proposals directory override")
	return cmd
}

func locateTicket(ref, dirOverride string) (*tracker.Issue, error) {
	if info, err := os.Stat(ref); err == nil && !info.IsDir() {
		return tracker.ParseIssueFile(ref)
	}
	proposalsRoot := dirOverride
	if proposalsRoot == "" {
		var err error
		proposalsRoot, err = config.ResolveProposalsDir(".")
		if err != nil {
			return nil, err
		}
	}
	cat, err := discoverProposalCatalogWithOpts(proposalsRoot, true)
	if err != nil {
		return nil, err
	}
	var matches []*tracker.Issue
	for _, t := range cat.Tickets {
		if t.ID == ref || t.Feature+"/"+t.ID == ref || t.Slug == ref {
			matches = append(matches, t)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("ambiguous ticket selector %q (%d matches); pass full path or <proposal-id>/<ticket-id>", ref, len(matches))
	}
	return nil, fmt.Errorf("ticket not found: %s", ref)
}

var repairSuffixRe = regexp.MustCompile(`-r(\d+)$`)

// createRepairTicketFor marks target as needs_repair, spawns <id>-r<N>-repair.md,
// appends <id>-r<N> to target.repaired_by, and rewires unfinished dependents.
func createRepairTicketFor(target *tracker.Issue, explicitBlocks []string, reason string) (string, string, error) {
	ticketsDir := filepath.Dir(target.FilePath)
	entries, err := os.ReadDir(ticketsDir)
	if err != nil {
		return "", "", fmt.Errorf("read tickets dir %s: %w", ticketsDir, err)
	}
	nextRev := 1
	prefix := target.ID + "-r"
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, prefix) {
			stem := strings.TrimSuffix(name, filepath.Ext(name))
			// Extract -rN before any trailing -slug.
			rest := strings.TrimPrefix(stem, prefix)
			digits := rest
			if idx := strings.IndexByte(rest, '-'); idx >= 0 {
				digits = rest[:idx]
			}
			if n, convErr := strconv.Atoi(digits); convErr == nil && n >= nextRev {
				nextRev = n + 1
			}
		}
	}
	repairID := fmt.Sprintf("%s-r%d", target.ID, nextRev)
	repairFile := filepath.Join(ticketsDir, fmt.Sprintf("%s-repair.md", repairID))

	designRev := target.DesignRev
	if target.ProposalDir != "" {
		if prop, loadErr := tracker.LoadProposalDir(target.ProposalDir, ""); loadErr == nil && prop.DesignRevision > 0 {
			designRev = prop.DesignRevision
		}
	}
	capName := target.Capability
	if capName == "" {
		capName = "backend"
	}
	fm := map[string]any{
		"id":                repairID,
		"title":             fmt.Sprintf("Repair %s: %s", target.ID, target.Title),
		"status":            string(tracker.StatusOpen),
		"capability":        capName,
		"mode":              target.EffectiveMode(),
		"verify_env":        target.EffectiveVerifyEnv(),
		"standards_checked": target.StandardsChecked,
		"repair_of":         target.ID,
		"write_set":         target.WriteSet,
		"protected_tests":   target.ProtectedTests,
		"verify_cmd":        target.VerifyCmd,
	}
	if designRev > 0 {
		fm["design_rev"] = designRev
	}
	fmBytes, err := yaml.Marshal(fm)
	if err != nil {
		return "", "", err
	}
	body := fmt.Sprintf(`# %s: Repair %s

## Goal
Resolve defect/omission found in ticket `+"`%s`"+`: %s

## Context & Verified Contracts
- Origin ticket: `+"`%s`"+`
- Reported issue: %s

## Changes
1. Fix the reported defect within `+"`write_set`"+` without weakening `+"`protected_tests`"+`.

## Constraints & Standards
- Keep changes minimal and scoped to the defect.

## Scenarios & Expected Tests
- Failure reproduced: %s
- Expected after fix: all `+"`verify_cmd`"+` checks pass with 0 failures.

## Verification
- Run `+"`verify_cmd`"+` declared above.
`, repairID, target.ID, target.ID, reason, filepath.Base(target.FilePath), reason, reason)

	if err := os.WriteFile(repairFile, []byte("---\n"+string(fmBytes)+"---\n\n"+body), 0o644); err != nil {
		return "", "", err
	}

	// Mark original ticket needs_repair and append repairID to repaired_by.
	if err := tracker.MutateTicketFrontmatter(target.FilePath, func(m map[string]any) {
		m["status"] = string(tracker.StatusNeedsRepair)
		repaired := toStringSlice(m["repaired_by"])
		if !slices.Contains(repaired, repairID) {
			repaired = append(repaired, repairID)
		}
		m["repaired_by"] = repaired
	}); err != nil {
		return "", "", err
	}

	// Rewire unfinished tickets that depend on target (plus explicitBlocks) to wait on repairID.
	explicitSet := map[string]bool{}
	for _, b := range explicitBlocks {
		explicitSet[b] = true
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		p := filepath.Join(ticketsDir, e.Name())
		if p == target.FilePath || p == repairFile {
			continue
		}
		sib, parseErr := tracker.ParseIssueFile(p)
		if parseErr != nil || sib.Status.IsTerminal() {
			continue
		}
		shouldBlock := explicitSet[sib.ID] || slices.Contains(sib.BlockedBy, target.ID)
		if !shouldBlock || slices.Contains(sib.BlockedBy, repairID) {
			continue
		}
		_ = tracker.MutateTicketFrontmatter(p, func(m map[string]any) {
			bb := toStringSlice(m["blocked_by"])
			if !slices.Contains(bb, repairID) {
				bb = append(bb, repairID)
			}
			m["blocked_by"] = bb
		})
	}
	return repairFile, repairID, nil
}

func toStringSlice(v any) []string {
	switch val := v.(type) {
	case []string:
		return append([]string(nil), val...)
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
