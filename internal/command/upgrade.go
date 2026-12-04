package command

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"flowforge/internal/update"
	"flowforge/internal/version"
)

func newUpgradeCmd() *cobra.Command {
	var targetVersion string
	var dryRun bool
	var offline bool
	var overwriteAgents bool

	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade FlowForge CLI and project assets",
		Long: `Upgrade downloads and verifies the latest FlowForge binary,
atomically replaces the current installation, and runs the project-level
upgrade pipeline.

Pass --offline to skip GitHub checks and binary replacement and run only
the local project-level upgrade pipeline (equivalent to 'flowforge sync').`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if offline {
				if targetVersion != "" {
					return fmt.Errorf("--offline cannot be combined with --version")
				}
				return runProjectUpgrade(cmd, projectUpgradeOptions{
					DryRun:          dryRun,
					OverwriteAgents: overwriteAgents,
					SuccessMessage:  "✓ Project upgraded offline (skills, agent rules, and subagents synchronized).",
					ShowHints:       true,
				})
			}

			if dryRun {
				manifest, err := update.DryRunUpgrade(version.Version)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Current version: %s\n", version.Version)
				fmt.Fprintf(cmd.OutOrStdout(), "Latest  version: %s\n", manifest.Version)
				if update.CompareVersions(manifest.Version, version.Version) > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "Upgrade available.\n")
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "Already up to date.\n")
				}
				return nil
			}

			_, execErr := os.Executable()
			if execErr != nil {
				return fmt.Errorf("locating current executable: %w", execErr)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Current version: %s\n", version.Version)

			var result *update.UpgradeResult
			var err error

			if targetVersion != "" {
				murl := fmt.Sprintf("https://github.com/coderbiq/flowforge/releases/download/%s/manifest.json",
					targetVersion)
				manifest, mErr := update.FetchManifest(murl)
				if mErr != nil {
					return mErr
				}
				result, err = update.UpgradeToVersion(manifest, version.Version, targetVersion)
			} else {
				result, err = update.Upgrade(version.Version)
			}

			if err != nil {
				if errors.Is(err, update.ErrAlreadyUpToDate) {
					fmt.Fprintf(cmd.OutOrStdout(), "Already up to date (%s).\n", version.Version)
					syncProjectAssetsWithOptions(cmd, "✓ Project skills and agent rules synchronized.", overwriteAgents)
					return nil
				}
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Upgraded from %s to %s\n",
				result.OldVersion, result.NewVersion)

			// Re-exec the new binary's offline project upgrade pipeline so that
			// the correct embedded assets and migrations from the new version run.
			// The current process still holds the old binary's embed.FS in memory.
			syncErr := syncAssetsViaReExec(cmd, overwriteAgents)
			if syncErr != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: post-upgrade asset sync failed: %v\n", syncErr)
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&targetVersion, "version", "",
		"upgrade to a specific version")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"show available upgrade (or offline project changes with --offline) without modifying files")
	cmd.Flags().BoolVar(&offline, "offline", false,
		"skip GitHub check and binary download; run only the local project upgrade pipeline")
	cmd.Flags().BoolVar(&overwriteAgents, "overwrite-agents", false,
		"overwrite project-customisable <docs_dir>/agents/ templates with bundled defaults")

	return cmd
}

func syncProjectAssets(cmd *cobra.Command, successMessage string) {
	syncProjectAssetsWithOptions(cmd, successMessage, false)
}

func syncProjectAssetsWithOptions(cmd *cobra.Command, successMessage string, overwriteAgents bool) {
	projectRoot, found, err := resolveUpgradeProjectRoot("")
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %v\n", err)
		return
	}
	if !found {
		return
	}
	if err := runProjectUpgrade(cmd, projectUpgradeOptions{
		TargetDir:       projectRoot,
		OverwriteAgents: overwriteAgents,
		SuccessMessage:  successMessage,
		ShowHints:       true,
	}); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %v\n", err)
	}
}

func reExecSyncArgs(projectRoot string, overwriteAgents bool) []string {
	args := []string{"sync", projectRoot}
	if overwriteAgents {
		args = append(args, "--overwrite-agents")
	}
	return args
}

// syncAssetsViaReExec runs `flowforge sync` using the newly replaced binary
// so that the correct embedded assets and project migrations (from the new version)
// are executed. The current process still holds the old binary's embed.FS in memory.
func syncAssetsViaReExec(cmd *cobra.Command, overwriteAgents bool) error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locating executable: %w", err)
	}

	projectRoot, found, err := resolveUpgradeProjectRoot("")
	if err != nil {
		return err
	}
	if !found {
		return nil
	}

	args := reExecSyncArgs(projectRoot, overwriteAgents)
	syncCmd := exec.Command(exePath, args...)
	syncCmd.Stdout = cmd.OutOrStdout()
	syncCmd.Stderr = cmd.ErrOrStderr()
	syncCmd.Dir = projectRoot
	if err := syncCmd.Run(); err != nil {
		return fmt.Errorf("running %s sync: %w", exePath, err)
	}

	return nil
}
