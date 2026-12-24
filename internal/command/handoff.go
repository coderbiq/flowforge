package command

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/orca"
	"flowforge/internal/tracker"
	"flowforge/internal/workspace"
)

type handoffSyncStatus struct {
	Branch string `json:"branch"`
	Head   string `json:"head"`
	Dirty  bool   `json:"dirty"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

func newHandoffCmd() *cobra.Command {
	var (
		targetEnv string
		agent     string
		model     string
		effort    string
		branch    string
		wtMode    string
		note      string
		dryRun    bool
		jsonOut   bool
		dir       string
	)
	cmd := &cobra.Command{
		Use:   "handoff <proposal-id-or-slug>",
		Short: "Hand off a proposal to a remote Orca host after enforcing Git sync gate",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(targetEnv) == "" {
				return fmt.Errorf("--on <env> is required")
			}
			if wtMode != "new" && wtMode != "main" {
				return fmt.Errorf("--worktree must be new or main (got %q)", wtMode)
			}
			root, err := config.FindProjectRoot(".")
			if err != nil {
				return err
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			proposalsRoot := dir
			if proposalsRoot == "" {
				proposalsRoot = cfg.ProposalsDir(root)
			}
			cat, err := discoverProposalCatalogWithOpts(proposalsRoot, true)
			if err != nil {
				return err
			}
			prop, err := tracker.ResolveProposal(cat.Proposals, args[0])
			if err != nil {
				return err
			}
			activeSet, _ := config.ReadActiveModelSet(root)
			if activeSet == "" {
				activeSet = "default"
			}

			// Collect active tickets for preflight topology check and 5-element handoff brief.
			var propTickets []*tracker.Issue
			var activeTargets []workspace.GitTarget
			for _, t := range cat.Tickets {
				if t.Feature == prop.ID && !t.Status.IsTerminal() {
					propTickets = append(propTickets, t)
					if gt, terr := workspace.ResolveTicketTarget(root, cfg, t.WriteSet, t.ProtectedTests); terr == nil {
						activeTargets = append(activeTargets, gt)
					}
				}
			}

			// Multi-git / folder / gitignored docs_dir cannot be safely synced via single-repo handoff.
			topology := workspace.DetectTopology(root, cfg, os.Getenv("ORCA_WORKSPACE_ID"), activeTargets)
			readmePath := filepath.Join(prop.DirPath, "README.md")
			docsRepo, trackable := workspace.ResolveDocsCommitRepo(root, readmePath)
			docsIgnored := docsRepo == "" || len(trackable) == 0

			// Pure-Go Git Sync Gate.
			gate := checkGitSyncGate(root, !dryRun && topology == workspace.TopologySingleGit && !docsIgnored)
			if topology != workspace.TopologySingleGit || docsIgnored {
				var reasons []string
				if topology != workspace.TopologySingleGit {
					reasons = append(reasons, fmt.Sprintf("workspace topology is %q (subrepos/worktrees will not sync with outer repo)", topology))
				}
				if docsIgnored {
					reasons = append(reasons, fmt.Sprintf("docs_dir %q is gitignored or outside Git", cfg.DocsDir))
				}
				gate.OK = false
				gate.Detail = strings.Join(reasons, "; ") + "; run `flowforge run " + prop.ID + "` locally or sync repositories manually"
			}
			if !gate.OK && !dryRun {
				return fmt.Errorf("handoff aborted: git sync gate failed (%s)", gate.Detail)
			}

			targetBranch := branch
			if targetBranch == "" {
				if wtMode == "new" {
					targetBranch = "feat/" + prop.Slug
				} else {
					targetBranch = gate.Branch
				}
			}

			frontier := tracker.BuildGraph(propTickets).ComputeFrontier()
			var readyIDs []string
			for _, r := range frontier.Ready {
				readyIDs = append(readyIDs, r.ID)
			}

			briefText := fmt.Sprintf(
				"FlowForge v6 Full Handoff\n"+
					"1. Baseline: branch=%s head=%s\n"+
					"2. Proposal: %s (%s) | ready tickets: %s\n"+
					"3. Agent/ModelSet: agent=%s model=%s model-set=%s\n"+
					"4. Git boundary: work on branch %s, commit and push back to origin when finished.\n"+
					"5. Definition of done: run `flowforge run %s --local-only`, ensure EVIDENCE.md is updated, and push %s.",
				gate.Branch, shortSHA(gate.Head),
				prop.ID, prop.Title, nonEmptyList(readyIDs),
				agent, nonEmptyStr(model, "(host-default)"), activeSet,
				targetBranch,
				prop.ID, targetBranch,
			)
			if strings.TrimSpace(note) != "" {
				briefText += "\nNote: " + strings.TrimSpace(note)
			}

			repo := cfg.EnvRepo(targetEnv)
			var launchArgs []string
			if wtMode == "new" {
				launchArgs = orca.WorktreeCreateArgs(targetEnv, repo, prop.Slug, targetBranch, agent, model, effort, briefText)
			} else {
				wtSel := "active"
				if strings.Contains(repo, "::") {
					wtSel = repo
				}
				launchArgs = orca.AgentLaunchArgs(targetEnv, wtSel, agent, model, effort, briefText)
			}

			if dryRun {
				if jsonOut {
					enc := json.NewEncoder(cmd.OutOrStdout())
					enc.SetIndent("", "  ")
					return enc.Encode(map[string]any{
						"dry_run":  true,
						"gate":     gate,
						"proposal": prop.ID,
						"brief":    briefText,
						"command":  append([]string{"orca"}, launchArgs...),
					})
				}
				cmd.Printf("[dry-run] Git gate: %s (%s)\n", boolLabel(gate.OK, "PASS", "WARN"), gate.Detail)
				cmd.Printf("[dry-run] Command: orca %s\n\n%s\n", strings.Join(launchArgs, " "), briefText)
				return nil
			}

			cli := orca.NewCLIClient()
			resp, err := cli.LaunchRaw(cmd.Context(), launchArgs)
			if err != nil {
				return err
			}
			if jsonOut {
				cmd.Println(resp)
				return nil
			}
			cmd.Printf("Handed off %s to %s (%s, branch=%s, agent=%s)\n", prop.ID, targetEnv, wtMode, targetBranch, agent)
			return nil
		},
	}
	cmd.Flags().StringVar(&targetEnv, "on", "", "Target Orca environment name (required)")
	cmd.Flags().StringVar(&agent, "agent", "pi", "Target agent CLI installed on the remote host")
	cmd.Flags().StringVar(&model, "model", "", "Explicit model ID to pass to the remote agent")
	cmd.Flags().StringVar(&effort, "effort", "", "Reasoning effort for the selected model")
	cmd.Flags().StringVar(&branch, "branch", "", "Target branch name (default: feat/<slug> for new worktree)")
	cmd.Flags().StringVar(&wtMode, "worktree", "new", "Worktree mode: new | main")
	cmd.Flags().StringVar(&note, "note", "", "Extra note appended to handoff brief")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview gate status, command, and handoff brief")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Emit JSON")
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Optional proposals directory override")
	return cmd
}

func checkGitSyncGate(root string, doFetch bool) handoffSyncStatus {
	st := handoffSyncStatus{}
	gitRun := func(args ...string) (string, error) {
		c := exec.Command("git", args...)
		c.Dir = root
		out, err := c.Output()
		return strings.TrimSpace(string(out)), err
	}
	branch, err := gitRun("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		st.Detail = "not a git repository"
		return st
	}
	st.Branch = branch
	head, err := gitRun("rev-parse", "HEAD")
	if err == nil {
		st.Head = head
	}
	porcelain, err := gitRun("status", "--porcelain")
	if err != nil {
		st.Detail = "git status failed"
		return st
	}
	if porcelain != "" {
		st.Dirty = true
		st.Detail = "working tree has uncommitted changes"
		return st
	}
	if doFetch {
		_ = exec.Command("git", "-C", root, "fetch", "--quiet", "origin").Run()
	}
	if counts, err := gitRun("rev-list", "--left-right", "--count", "HEAD...origin/"+branch); err == nil {
		_, _ = fmt.Sscanf(counts, "%d %d", &st.Ahead, &st.Behind)
		if st.Ahead != 0 || st.Behind != 0 {
			st.Detail = fmt.Sprintf("branch out of sync with origin/%s (ahead=%d behind=%d)", branch, st.Ahead, st.Behind)
			return st
		}
		st.OK = true
		st.Detail = fmt.Sprintf("clean and aligned with origin/%s", branch)
		return st
	}
	st.Detail = fmt.Sprintf("origin/%s not found; push branch before remote handoff", branch)
	return st
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func nonEmptyList(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ",")
}

func nonEmptyStr(s, fb string) string {
	if s == "" {
		return fb
	}
	return s
}

func boolLabel(b bool, t, f string) string {
	if b {
		return t
	}
	return f
}
