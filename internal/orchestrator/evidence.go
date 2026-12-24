package orchestrator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"flowforge/internal/tracker"
)

// WriteProposalEvidence generates the compact Git-tracked <proposal>/EVIDENCE.md
// summary (target <= 5 KiB) so cross-host reviewers always have audit context.
func WriteProposalEvidence(proposal *tracker.Proposal, tickets []*tracker.Issue, state *RunState) (string, error) {
	if proposal == nil {
		return "", fmt.Errorf("proposal is required")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Evidence: %s\n\n", proposal.ID)
	if proposal.Title != "" {
		fmt.Fprintf(&b, "- **Title:** %s\n", proposal.Title)
	}
	if state != nil && state.Topology != "" && state.Topology != "single-git" {
		fmt.Fprintf(&b, "- **Topology:** `%s`\n", state.Topology)
	}
	if state != nil && state.IntegrationBranch != "" {
		fmt.Fprintf(&b, "- **Branch:** `%s`\n", state.IntegrationBranch)
	}
	if state != nil {
		seenTargets := map[string]bool{}
		var targets []string
		for _, ts := range state.Tickets {
			if ts == nil || ts.TargetKey == "" || ts.TargetKey == "." {
				continue
			}
			label := ts.TargetKey
			if ts.TargetBranch != "" {
				label += " (`" + ts.TargetBranch + "`)"
			}
			if !seenTargets[label] {
				seenTargets[label] = true
				targets = append(targets, label)
			}
		}
		sort.Strings(targets)
		if len(targets) > 0 {
			fmt.Fprintf(&b, "- **Target Checkout(s):** %s\n", strings.Join(targets, ", "))
		}
	}
	fmt.Fprintf(&b, "- **Updated:** %s\n\n", time.Now().UTC().Format("2006-01-02T15:04:05Z"))

	sorted := append([]*tracker.Issue(nil), tickets...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	b.WriteString("## Delivery Summary\n\n")
	b.WriteString("| ID | Title | Status | Commit | Verify | Review Rounds | Note |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")

	var deferredLines []string
	var pendingPhys []*tracker.Issue

	for _, t := range sorted {
		st := tracker.NormalizeStatus(t.Status)
		commit := t.CommitSHA
		if len(commit) > 8 {
			commit = commit[:8]
		}
		if commit == "" {
			commit = "-"
		}
		rounds := "-"
		verifyNote := t.EffectiveVerifyEnv()
		note := "-"
		if state != nil {
			if ts := state.Tickets[t.ID]; ts != nil {
				if ts.ReviewRound > 0 {
					rounds = fmt.Sprintf("%d", ts.ReviewRound)
				}
				if ts.LastVerifySummary != "" {
					verifyNote = shortCell(ts.LastVerifySummary, 48)
				}
				if ts.BlockReason != "" {
					note = shortCell(ts.BlockReason, 48)
				}
				for _, d := range ts.Deferred {
					deferredLines = append(deferredLines, fmt.Sprintf("- `%s`: %s", t.ID, d))
				}
			}
		}
		if st == tracker.StatusPendingVerify {
			pendingPhys = append(pendingPhys, t)
		}
		fmt.Fprintf(&b, "| %s | %s | `%s` | `%s` | %s | %s | %s |\n",
			t.ID, shortCell(t.Title, 40), st, commit, verifyNote, rounds, note)
	}

	b.WriteString("\n## Deferred Non-Blocking Items\n\n")
	if len(deferredLines) == 0 {
		b.WriteString("_None._\n")
	} else {
		for _, line := range deferredLines {
			b.WriteString(line + "\n")
		}
	}

	b.WriteString("\n## Pending Physical / Local Verification\n\n")
	if len(pendingPhys) == 0 {
		b.WriteString("_None._\n")
	} else {
		for _, t := range pendingPhys {
			cmdStr := strings.Join(t.VerifyCmd, "; ")
			if cmdStr == "" {
				cmdStr = "manual device/browser check"
			}
			fmt.Fprintf(&b, "- [ ] `%s` %s — `%s` (`flowforge verify %s --manual-pass --note \"...\"`)\n",
				t.ID, t.Title, cmdStr, t.ID)
		}
	}

	out := b.String()
	const maxBytes = 5 * 1024
	if len(out) > maxBytes {
		out = out[:maxBytes-32] + "\n\n_(truncated to 5 KiB budget)_\n"
	}
	evPath := filepath.Join(proposal.DirPath, "EVIDENCE.md")
	if err := os.WriteFile(evPath, []byte(out), 0o644); err != nil {
		return "", err
	}
	return evPath, nil
}

func shortCell(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "/")
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
