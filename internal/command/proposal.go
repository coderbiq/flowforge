package command

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

var proposalDir string

func newProposalCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "proposal",
		Short: "Manage immutable v6 proposals (new, list, show, set, index)",
	}
	cmd.AddCommand(
		newProposalNewCmd(),
		newProposalListCmd(),
		newProposalShowCmd(),
		newProposalSetCmd(),
		newProposalIndexCmd(),
	)
	return cmd
}

func proposalsDirOrDefault(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if proposalDir != "" {
		return proposalDir, nil
	}
	return config.ResolveProposalsDir(".")
}

var slugSanitizeRe = regexp.MustCompile(`[^a-z0-9-]+`)

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = slugSanitizeRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func defaultGitOwner() string {
	out, err := exec.Command("git", "config", "user.name").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func newProposalNewCmd() *cobra.Command {
	var (
		dir          string
		title        string
		module       string
		owner        string
		compact      bool
		runtimeMode  string
		exemptReason string
		roadmapRef   string
		tagsRaw      string
	)
	cmd := &cobra.Command{
		Use:   "new <slug>",
		Short: "Create a new immutable proposal under <docs_dir>/proposals/<YYYY>/<MM>/<slug>/",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := proposalsDirOrDefault(dir)
			if err != nil {
				return err
			}
			slug := sanitizeSlug(args[0])
			if slug == "" {
				return fmt.Errorf("invalid proposal slug %q", args[0])
			}
			now := time.Now().UTC()
			ym := filepath.Join(now.Format("2006"), now.Format("01"))
			id := filepath.ToSlash(filepath.Join(ym, slug))
			targetDir := filepath.Join(root, ym, slug)
			if _, err := os.Stat(targetDir); err == nil {
				return fmt.Errorf("proposal directory already exists: %s", targetDir)
			}
			if err := os.MkdirAll(filepath.Join(targetDir, "tickets"), 0o755); err != nil {
				return err
			}
			rt := tracker.RuntimeExternal
			if strings.EqualFold(runtimeMode, "internal") {
				rt = tracker.RuntimeInternal
				if strings.TrimSpace(exemptReason) == "" {
					return fmt.Errorf("--runtime internal requires --exempt-reason")
				}
			}
			if owner == "" {
				owner = defaultGitOwner()
			}
			if title == "" {
				title = slug
			}
			var tags []string
			for _, t := range strings.Split(tagsRaw, ",") {
				if tr := strings.TrimSpace(t); tr != "" {
					tags = append(tags, tr)
				}
			}
			today := now.Format("2006-01-02")
			p := &tracker.Proposal{
				ID:                  id,
				Slug:                slug,
				Title:               title,
				Status:              tracker.ProposalActive,
				Phase:               tracker.PhaseAlign,
				Module:              module,
				Owner:               owner,
				Runtime:             rt,
				RuntimeExemptReason: exemptReason,
				Compact:             compact,
				CreatedAt:           today,
				UpdatedAt:           today,
				Roadmap:             roadmapRef,
				Tags:                tags,
				DirPath:             targetDir,
				RelPath:             id,
			}
			if err := tracker.SaveProposalMetadata(p); err != nil {
				return err
			}
			if !compact {
				req := fmt.Sprintf("---\nrevision: 1\n---\n\n# Requirements: %s\n\n## Problem & Outcome\n\n## Scope\n\n## Scenarios\n\n## Constraints & Applicable Standards\n", title)
				des := fmt.Sprintf("---\nrevision: 1\n---\n\n# Design: %s\n\n## Responsibilities & Seams\n\n## Interfaces & Data Flow\n\n## Verification Strategy\n\n## Standards clauses\n", title)
				if err := os.WriteFile(filepath.Join(targetDir, "requirements.md"), []byte(req), 0o644); err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(targetDir, "design.md"), []byte(des), 0o644); err != nil {
					return err
				}
			}
			_, _ = writeProposalsIndex(root)
			cmd.Printf("Created proposal %s at %s\n", p.ID, targetDir)
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Proposals root directory")
	cmd.Flags().StringVar(&title, "title", "", "Human-readable proposal title")
	cmd.Flags().StringVar(&module, "module", "", "Primary module/subsystem label")
	cmd.Flags().StringVar(&owner, "owner", "", "Proposal owner (defaults to git config user.name)")
	cmd.Flags().BoolVar(&compact, "compact", false, "Create compact proposal (README.md + tickets/ only)")
	cmd.Flags().StringVar(&runtimeMode, "runtime", "external", "Runtime mode: external | internal")
	cmd.Flags().StringVar(&exemptReason, "exempt-reason", "", "Required reason when --runtime internal")
	cmd.Flags().StringVar(&roadmapRef, "roadmap", "", "Optional roadmap node reference")
	cmd.Flags().StringVar(&tagsRaw, "tags", "", "Comma-separated tags")
	return cmd
}

func newProposalListCmd() *cobra.Command {
	var (
		dir     string
		status  string
		module  string
		owner   string
		sortBy  string
		jsonOut bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List proposals filtered by status, module, or owner",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := proposalsDirOrDefault(dir)
			if err != nil {
				return err
			}
			cat, err := discoverProposalCatalogWithOpts(root, true)
			if err != nil {
				return err
			}
			ticketsByProp := groupTicketsByProposal(cat.Tickets)
			var filtered []*tracker.Proposal
			for _, p := range cat.Proposals {
				if status != "" && status != "all" && string(p.Status) != status {
					continue
				}
				if module != "" && !containsFold(p.AllModules(), module) {
					continue
				}
				if owner != "" && !strings.EqualFold(p.Owner, owner) {
					continue
				}
				filtered = append(filtered, p)
			}
			sort.Slice(filtered, func(i, j int) bool {
				if sortBy == "created" {
					if filtered[i].CreatedAt != filtered[j].CreatedAt {
						return filtered[i].CreatedAt > filtered[j].CreatedAt
					}
					return filtered[i].ID < filtered[j].ID
				}
				if filtered[i].UpdatedAt != filtered[j].UpdatedAt {
					return filtered[i].UpdatedAt > filtered[j].UpdatedAt
				}
				return filtered[i].ID < filtered[j].ID
			})
			if jsonOut {
				type row struct {
					*tracker.Proposal
					TicketsDone  int `json:"tickets_done"`
					TicketsTotal int `json:"tickets_total"`
				}
				var rows []row
				for _, p := range filtered {
					ts := ticketsByProp[p.ID]
					done := 0
					for _, t := range ts {
						if t.Status.IsTerminal() {
							done++
						}
					}
					rows = append(rows, row{Proposal: p, TicketsDone: done, TicketsTotal: len(ts)})
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(rows)
			}
			if len(filtered) == 0 {
				cmd.Println("No matching proposals.")
				return nil
			}
			for _, p := range filtered {
				ts := ticketsByProp[p.ID]
				done := 0
				for _, t := range ts {
					if t.Status.IsTerminal() {
						done++
					}
				}
				ownerStr := p.Owner
				if ownerStr == "" {
					ownerStr = "-"
				}
				cmd.Printf("%-34s  %-10s  %-12s  %-14s  %-10s  %d/%d  %s\n",
					p.ID, p.Status, p.Phase, p.PrimaryModule(), ownerStr, done, len(ts), p.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Proposals root directory")
	cmd.Flags().StringVar(&status, "status", "active", "Filter by status (active|draft|paused|completed|cancelled|superseded|all)")
	cmd.Flags().StringVar(&module, "module", "", "Filter by module")
	cmd.Flags().StringVar(&owner, "owner", "", "Filter by owner")
	cmd.Flags().StringVar(&sortBy, "sort", "updated", "Sort order: updated | created")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output JSON")
	return cmd
}

func newProposalShowCmd() *cobra.Command {
	var (
		dir     string
		jsonOut bool
	)
	cmd := &cobra.Command{
		Use:   "show <id-or-slug>",
		Short: "Show metadata and ticket summary for one proposal",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := proposalsDirOrDefault(dir)
			if err != nil {
				return err
			}
			cat, err := discoverProposalCatalogWithOpts(root, true)
			if err != nil {
				return err
			}
			p, err := tracker.ResolveProposal(cat.Proposals, args[0])
			if err != nil {
				return err
			}
			ts := groupTicketsByProposal(cat.Tickets)[p.ID]
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{"proposal": p, "tickets": ts})
			}
			cmd.Printf("Proposal: %s (%s)\n", p.ID, p.Title)
			cmd.Printf("Status:   %s | Phase: %s | Runtime: %s\n", p.Status, p.Phase, p.EffectiveRuntime())
			cmd.Printf("Module:   %s | Owner: %s | Path: %s\n", p.PrimaryModule(), p.Owner, p.DirPath)
			if p.DesignRevision > 0 || p.ReqRevision > 0 {
				cmd.Printf("Revisions: req=%d design=%d\n", p.ReqRevision, p.DesignRevision)
			}
			cmd.Printf("Tickets (%d):\n", len(ts))
			for _, t := range ts {
				cmd.Printf("  %-8s  %-14s  %-10s  %s\n", t.ID, t.Status, t.Capability, t.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Proposals root directory")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output JSON")
	return cmd
}

func newProposalSetCmd() *cobra.Command {
	var (
		dir          string
		status       string
		phase        string
		owner        string
		module       string
		supersededBy string
	)
	cmd := &cobra.Command{
		Use:   "set <id-or-slug>",
		Short: "Update proposal metadata/status in place without moving directories",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := proposalsDirOrDefault(dir)
			if err != nil {
				return err
			}
			cat, err := discoverProposalCatalogWithOpts(root, true)
			if err != nil {
				return err
			}
			p, err := tracker.ResolveProposal(cat.Proposals, args[0])
			if err != nil {
				return err
			}
			ts := groupTicketsByProposal(cat.Tickets)[p.ID]

			if status != "" {
				next := tracker.ProposalStatus(strings.ToLower(status))
				if next == tracker.ProposalCompleted {
					var nonTerminal []string
					hasRealDone := false
					for _, t := range ts {
						st := tracker.NormalizeStatus(t.Status)
						if !st.IsTerminal() {
							nonTerminal = append(nonTerminal, fmt.Sprintf("%s(%s)", t.ID, st))
						}
						if st == tracker.StatusDone {
							env := t.EffectiveVerifyEnv()
							if env == "real-auto" || env == "local-physical" {
								hasRealDone = true
							}
						}
					}
					if len(nonTerminal) > 0 {
						return fmt.Errorf("cannot complete proposal %s: non-terminal tickets: %s", p.ID, strings.Join(nonTerminal, ", "))
					}
					if p.EffectiveRuntime() == tracker.RuntimeExternal && len(ts) > 0 && !hasRealDone {
						return fmt.Errorf("cannot complete external-runtime proposal %s: no completed real-auto or local-physical verification ticket", p.ID)
					}
					p.CompletedAt = time.Now().UTC().Format("2006-01-02")
					if phase == "" {
						p.Phase = tracker.PhaseDone
					}
				}
				p.Status = next
			}
			if phase != "" {
				p.Phase = tracker.ProposalPhase(strings.ToLower(phase))
			}
			if owner != "" {
				p.Owner = owner
			}
			if module != "" {
				p.Module = module
			}
			if supersededBy != "" {
				p.SupersededBy = supersededBy
			}
			p.UpdatedAt = time.Now().UTC().Format("2006-01-02")

			if err := tracker.SaveProposalMetadata(p); err != nil {
				return err
			}
			_, _ = writeProposalsIndex(root)
			cmd.Printf("Updated %s (status=%s phase=%s module=%s owner=%s)\n", p.ID, p.Status, p.Phase, p.PrimaryModule(), p.Owner)
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Proposals root directory")
	cmd.Flags().StringVar(&status, "status", "", "New status: draft|active|paused|completed|cancelled|superseded")
	cmd.Flags().StringVar(&phase, "phase", "", "New phase: align|design|plan|implementing|verifying|done")
	cmd.Flags().StringVar(&owner, "owner", "", "New owner")
	cmd.Flags().StringVar(&module, "module", "", "New module")
	cmd.Flags().StringVar(&supersededBy, "superseded-by", "", "Replacement proposal ID")
	return cmd
}

func newProposalIndexCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "index",
		Short: "Regenerate <docs_dir>/proposals/INDEX.md",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := proposalsDirOrDefault(dir)
			if err != nil {
				return err
			}
			path, err := writeProposalsIndex(root)
			if err != nil {
				return err
			}
			cmd.Printf("Generated %s\n", path)
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Proposals root directory")
	return cmd
}

func writeProposalsIndex(proposalsRoot string) (string, error) {
	cat, err := discoverProposalCatalogWithOpts(proposalsRoot, true)
	if err != nil {
		return "", err
	}
	content := tracker.RenderProposalsIndex(cat.Proposals, groupTicketsByProposal(cat.Tickets))
	indexPath := filepath.Join(proposalsRoot, "INDEX.md")
	if err := os.MkdirAll(proposalsRoot, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(indexPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	return indexPath, nil
}

func groupTicketsByProposal(tickets []*tracker.Issue) map[string][]*tracker.Issue {
	out := map[string][]*tracker.Issue{}
	for _, t := range tickets {
		out[t.Feature] = append(out[t.Feature], t)
	}
	return out
}

func containsFold(list []string, target string) bool {
	for _, s := range list {
		if strings.EqualFold(s, target) {
			return true
		}
	}
	return false
}
