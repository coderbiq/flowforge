package command

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/version"
)

type projectUpgradeOptions struct {
	TargetDir       string
	DryRun          bool
	OverwriteAgents bool
	SuccessMessage  string
	ShowHints       bool
}

func newSyncCmd() *cobra.Command {
	var dryRun bool
	var overwriteAgents bool

	cmd := &cobra.Command{
		Use:   "sync [path]",
		Short: "Offline project upgrade: sync managed assets, subagents, and project migrations",
		Long: `Runs the complete FlowForge project-level upgrade and convergence pipeline offline
without contacting GitHub or modifying the installed binary.

Ideal for externally managed installations (vendor-bundled repositories, Homebrew,
air-gapped environments, or CI). Preserves .flowforge/config.yaml and
project-customisable templates (<docs_dir>/agents/standards.md, domain.md,
triage-labels.md) while updating FlowForge-managed skills,
<docs_dir>/agents/issue-tracker.md, AGENTS.md managed block, .gitignore entries,
and host subagents.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			targetDir := ""
			if len(args) == 1 {
				targetDir = args[0]
			}
			return runProjectUpgrade(cmd, projectUpgradeOptions{
				TargetDir:       targetDir,
				DryRun:          dryRun,
				OverwriteAgents: overwriteAgents,
				SuccessMessage:  "✓ Project skills, agent rules, and subagents synchronized.",
				ShowHints:       true,
			})
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"preview project upgrade changes without modifying files")
	cmd.Flags().BoolVar(&overwriteAgents, "overwrite-agents", false,
		"overwrite project-customisable <docs_dir>/agents/ templates with bundled defaults")

	return cmd
}

func resolveUpgradeProjectRoot(targetDir string) (string, bool, error) {
	searchDir := "."
	if targetDir != "" {
		searchDir = targetDir
	}

	absDir, err := filepath.Abs(searchDir)
	if err != nil {
		return "", false, fmt.Errorf("resolving project path: %w", err)
	}

	if targetDir != "" {
		info, statErr := os.Stat(absDir)
		if statErr != nil {
			return "", false, fmt.Errorf("checking target path %s: %w", targetDir, statErr)
		}
		if !info.IsDir() {
			return "", false, fmt.Errorf("target path is not a directory: %s", targetDir)
		}
	}

	projectRoot, err := config.FindProjectRoot(absDir)
	if err == nil {
		return projectRoot, true, nil
	}
	if isProjectDirectory(absDir) {
		return absDir, true, nil
	}
	return "", false, nil
}

func runProjectUpgrade(cmd *cobra.Command, opts projectUpgradeOptions) error {
	projectRoot, found, err := resolveUpgradeProjectRoot(opts.TargetDir)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("not a FlowForge project (no .flowforge/config.yaml found); run 'flowforge init' to initialize one")
	}

	cfg, err := config.Load(projectRoot)
	if err != nil {
		return fmt.Errorf("failed to load project configuration: %w", err)
	}

	if opts.DryRun {
		return previewProjectUpgrade(cmd, projectRoot, cfg, opts)
	}

	// Localize deploy artifacts before deploying: surface already-tracked
	// managed paths with copy-paste untrack guidance (the git index is never
	// modified automatically), then record the managed per-machine paths in
	// .gitignore (idempotent).
	reportTrackedDeployArtifacts(cmd.ErrOrStderr(), projectRoot)
	if err := ensureDeployArtifactGitignore(projectRoot); err != nil {
		return fmt.Errorf("failed to manage .gitignore deploy artifact entries: %w", err)
	}

	if err := deployManagedAssetsWithOptions(projectRoot, cfg.DocsRoot(projectRoot), deployAssetsOptions{
		OverwriteCustomisableAgents: opts.OverwriteAgents,
		Stderr:                      cmd.ErrOrStderr(),
	}); err != nil {
		return fmt.Errorf("failed to synchronize project assets: %w", err)
	}

	comparison, err := verifyManagedAssets(projectRoot)
	if err != nil {
		return fmt.Errorf("failed to verify synchronized project assets: %w", err)
	}
	if !comparison.IsCurrent() {
		return fmt.Errorf("project assets remain missing or drifted after synchronization: %s", comparison.DivergenceMessage())
	}

	if _, err := deploySubagents(projectRoot, cfg, ""); err != nil {
		return fmt.Errorf("failed to synchronize subagents: %w", err)
	}

	if opts.ShowHints && len(cfg.Evidence.ExemptProposals) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "Hint: `flowforge check --strict` now validates checked-change evidence quadruples; legacy proposals can opt out via `evidence.exempt_proposals` in .flowforge/config.yaml.")
	}

	successMsg := opts.SuccessMessage
	if successMsg == "" {
		successMsg = "✓ Project skills, agent rules, and subagents synchronized."
	}
	fmt.Fprintln(cmd.OutOrStdout(), successMsg)
	return nil
}

func previewProjectUpgrade(cmd *cobra.Command, projectRoot string, cfg *config.Config, opts projectUpgradeOptions) error {
	out := cmd.OutOrStdout()
	docsRoot := cfg.DocsRoot(projectRoot)

	fmt.Fprintf(out, "[dry-run] Offline project upgrade preview (version %s)\n", version.Version)
	fmt.Fprintf(out, "  project root: %s\n", projectRoot)
	fmt.Fprintf(out, "  docs root:    %s\n", docsRoot)

	reportTrackedDeployArtifacts(cmd.ErrOrStderr(), projectRoot)

	changes := 0

	missingGitignore, err := missingDeployArtifactGitignoreEntries(projectRoot)
	if err != nil {
		return fmt.Errorf("checking .gitignore: %w", err)
	}
	if len(missingGitignore) > 0 {
		changes += len(missingGitignore)
		fmt.Fprintf(out, "  .gitignore: would add %d managed entries (%s)\n", len(missingGitignore), strings.Join(missingGitignore, ", "))
	} else {
		fmt.Fprintln(out, "  .gitignore: up to date")
	}

	assetsDir, cleanup, err := locateAssetsDir()
	if err != nil {
		return err
	}
	defer cleanup()

	comparison, err := compareManagedAssets(assetsDir, projectRoot, docsRoot)
	if err != nil {
		return err
	}

	var managedPending []string
	var customisableCreate []string
	var customisableDrifted []string
	for _, entry := range comparison.Entries {
		switch {
		case !entry.Customisable && (entry.State == managedAssetMissing || entry.State == managedAssetDrifted):
			managedPending = append(managedPending, fmt.Sprintf("%s %s", entry.State, entry.TargetPath))
		case entry.Customisable && entry.State == managedAssetMissing:
			customisableCreate = append(customisableCreate, entry.TargetPath)
		case entry.Customisable && entry.State == managedAssetDrifted:
			customisableDrifted = append(customisableDrifted, entry.TargetPath)
		}
	}

	removedSkills, err := findRemovedSkillDirs(filepath.Join(assetsDir, "skills"), filepath.Join(projectRoot, ".agents", "skills"))
	if err != nil {
		return err
	}

	if len(managedPending) > 0 {
		changes += len(managedPending)
		fmt.Fprintf(out, "  managed assets: would sync %d file(s)\n", len(managedPending))
		for _, item := range managedPending {
			fmt.Fprintf(out, "    - %s\n", item)
		}
	} else {
		fmt.Fprintln(out, "  managed assets: up to date")
	}

	if len(removedSkills) > 0 {
		changes += len(removedSkills)
		fmt.Fprintf(out, "  stale skills: would remove %d director(ies)\n", len(removedSkills))
		for _, dir := range removedSkills {
			fmt.Fprintf(out, "    - %s\n", dir)
		}
	}

	if len(customisableCreate) > 0 {
		changes += len(customisableCreate)
		fmt.Fprintf(out, "  customisable agent docs: would create %d missing template(s)\n", len(customisableCreate))
		for _, p := range customisableCreate {
			fmt.Fprintf(out, "    - %s\n", p)
		}
	}
	if len(customisableDrifted) > 0 {
		if opts.OverwriteAgents {
			changes += len(customisableDrifted)
			fmt.Fprintf(out, "  customisable agent docs: would overwrite %d file(s) (--overwrite-agents)\n", len(customisableDrifted))
		} else {
			fmt.Fprintf(out, "  customisable agent docs: would preserve %d project-customised file(s)\n", len(customisableDrifted))
		}
		for _, p := range customisableDrifted {
			fmt.Fprintf(out, "    - %s\n", p)
		}
	}

	agentRules := filepath.Join(assetsDir, "AGENTS.md")
	if _, statErr := os.Stat(agentRules); statErr == nil {
		content, readErr := os.ReadFile(agentRules)
		if readErr != nil {
			return fmt.Errorf("reading AGENTS.md asset: %w", readErr)
		}
		status, statusErr := agentsBlockStatus(filepath.Join(projectRoot, "AGENTS.md"), content)
		if statusErr != nil {
			return fmt.Errorf("checking AGENTS.md: %w", statusErr)
		}
		if status != "current" {
			changes++
			fmt.Fprintf(out, "  AGENTS.md: would update managed block (%s)\n", status)
		} else {
			fmt.Fprintln(out, "  AGENTS.md: up to date")
		}
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("checking asset AGENTS.md: %w", statErr)
	}

	subagentStatus, err := computeSubagentStatus(projectRoot, cfg)
	if err != nil {
		return fmt.Errorf("checking subagents: %w", err)
	}
	var subagentPending []string
	for _, entry := range subagentStatus.Entries {
		if entry.State == string(managedAssetMissing) || entry.State == string(managedAssetDrifted) {
			subagentPending = append(subagentPending, fmt.Sprintf("%s %s", entry.State, entry.Target))
		}
	}
	hosts, err := resolveHostTargets(cfg)
	if err != nil {
		return fmt.Errorf("resolving subagent hosts: %w", err)
	}
	piEnabled := false
	for _, h := range hosts {
		if h.key == "pi" {
			piEnabled = true
			break
		}
	}
	piExtTarget := filepath.Join(projectRoot, piExtensionRelPath)
	if piEnabled {
		piState, stateErr := compareManagedAsset(filepath.Join(assetsDir, "pi", "flowforge.ts"), piExtTarget)
		if stateErr != nil {
			return fmt.Errorf("checking pi extension: %w", stateErr)
		}
		if piState == managedAssetMissing || piState == managedAssetDrifted {
			subagentPending = append(subagentPending, fmt.Sprintf("%s %s", piState, piExtTarget))
		}
	} else if _, statErr := os.Stat(piExtTarget); statErr == nil {
		subagentPending = append(subagentPending, fmt.Sprintf("remove %s", piExtTarget))
	}
	if len(subagentPending) > 0 {
		changes += len(subagentPending)
		fmt.Fprintf(out, "  subagents: would sync %d file(s)\n", len(subagentPending))
		for _, item := range subagentPending {
			fmt.Fprintf(out, "    - %s\n", item)
		}
	} else {
		fmt.Fprintln(out, "  subagents: up to date")
	}

	if opts.ShowHints && len(cfg.Evidence.ExemptProposals) == 0 {
		fmt.Fprintln(out, "Hint: `flowforge check --strict` now validates checked-change evidence quadruples; legacy proposals can opt out via `evidence.exempt_proposals` in .flowforge/config.yaml.")
	}

	if changes == 0 {
		fmt.Fprintln(out, "[dry-run] Project is already up to date. No files were modified.")
	} else {
		fmt.Fprintf(out, "[dry-run] %d pending change(s) detected. No files were modified.\n", changes)
	}
	return nil
}
