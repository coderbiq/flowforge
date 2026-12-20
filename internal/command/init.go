package command

import (
	"fmt"
	"os"
	"path/filepath"

	"flowforge/internal/config"

	"github.com/spf13/cobra"
)

var (
	initForce bool
)

func newInitCmd() *cobra.Command {
	var overwriteAgents bool
	var coreOnly bool
	var withOrca bool
	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Initialize FlowForge v6 tracker, immutable proposals dir, skills, and optional Orca hooks",
		Long: `Initializes the FlowForge v6 environment in the target repository.
Deploys slim v6 skills (5 core + 4 optional, or 5 core with --core-only) into
.agents/skills/, configures <docs_dir>/agents/, creates .flowforge/config.yaml,
and optionally scaffolds generic Orca worktree hooks (--orca).`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			targetDir := "."
			if len(args) > 0 {
				targetDir = args[0]
			}
			absTarget, err := filepath.Abs(targetDir)
			if err != nil {
				return fmt.Errorf("resolving target path: %w", err)
			}

			configDir := filepath.Join(absTarget, config.ConfigDirName)
			if err := os.MkdirAll(configDir, 0o755); err != nil {
				return fmt.Errorf("creating .flowforge directory: %w", err)
			}
			configFile := filepath.Join(configDir, config.ConfigFileName)
			if _, err := os.Stat(configFile); os.IsNotExist(err) {
				defaultYAML := fmt.Sprintf("version: \"6.0.0\"\nversion_check: true\ndocs_dir: %s\n", config.DefaultDocsDir)
				if err := os.WriteFile(configFile, []byte(defaultYAML), 0o644); err != nil {
					return fmt.Errorf("writing config file: %w", err)
				}
			} else if err != nil {
				return fmt.Errorf("checking config file: %w", err)
			}

			cfg, err := config.Load(absTarget)
			if err != nil {
				return fmt.Errorf("loading config: %w", err)
			}
			docsRoot := cfg.DocsRoot(absTarget)

			proposalsDir := filepath.Join(docsRoot, "proposals")
			if err := os.MkdirAll(proposalsDir, 0o755); err != nil {
				return fmt.Errorf("creating proposals directory: %w", err)
			}
			adrDir := filepath.Join(docsRoot, "adr")
			if err := os.MkdirAll(adrDir, 0o755); err != nil {
				return fmt.Errorf("creating adr directory: %w", err)
			}

			contextFile := filepath.Join(docsRoot, "CONTEXT.md")
			if _, err := os.Stat(contextFile); os.IsNotExist(err) {
				initialContext := "# System Context & Domain Glossary\n\nMaintain domain terminology and key architecture invariants here.\n"
				if err := os.WriteFile(contextFile, []byte(initialContext), 0o644); err != nil {
					return fmt.Errorf("writing context file: %w", err)
				}
			} else if err != nil {
				return fmt.Errorf("checking context file: %w", err)
			}

			reportTrackedDeployArtifacts(cmd.ErrOrStderr(), absTarget)
			if err := ensureDeployArtifactGitignore(absTarget); err != nil {
				return fmt.Errorf("managing .gitignore: %w", err)
			}

			if err := deployManagedAssetsWithOptions(absTarget, docsRoot, deployAssetsOptions{
				OverwriteCustomisableAgents: overwriteAgents,
				CoreOnly:                    coreOnly,
				Stderr:                      cmd.ErrOrStderr(),
			}); err != nil {
				return fmt.Errorf("deploying assets: %w", err)
			}
			if !coreOnly {
				comparison, err := verifyManagedAssets(absTarget)
				if err != nil {
					return fmt.Errorf("verifying deployed assets: %w", err)
				}
				if !comparison.IsCurrent() {
					return fmt.Errorf("deployed assets remain missing or drifted: %s", comparison.DivergenceMessage())
				}
			}

			if _, err := deploySubagents(absTarget, cfg, ""); err != nil {
				return fmt.Errorf("deploying subagents: %w", err)
			}
			initHosts, err := resolveHostTargets(cfg)
			if err != nil {
				return fmt.Errorf("deploying subagents: %w", err)
			}

			if withOrca {
				if err := scaffoldOrcaHooks(absTarget); err != nil {
					return fmt.Errorf("scaffolding Orca hooks: %w", err)
				}
			}

			fmt.Fprintln(cmd.OutOrStdout(), "✓ FlowForge v6 initialized successfully.")
			fmt.Fprintf(cmd.OutOrStdout(), "✓ Created %s/ and %s hierarchy\n", config.ConfigDirName, proposalsDir)
			if coreOnly {
				fmt.Fprintln(cmd.OutOrStdout(), "✓ Deployed 5 core FlowForge skills to .agents/skills/")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "✓ Deployed FlowForge v6 skills (5 core + 4 optional) to .agents/skills/")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ Configured %s/agents/ rules\n", docsRoot)
			fmt.Fprintf(cmd.OutOrStdout(), "✓ Deployed inner subagents to %s\n", describeHostDirs(initHosts))
			if withOrca {
				fmt.Fprintln(cmd.OutOrStdout(), "✓ Scaffolded orca.yaml and scripts/orca-worktree-setup.sh")
			}
			fmt.Fprintln(cmd.OutOrStdout(), "\nReady to run `flowforge proposal new <slug>` or `/flowforge-align`.")
			return nil
		},
	}

	cmd.Flags().BoolVarP(&initForce, "force", "f", false, "Accepted for compatibility")
	cmd.Flags().BoolVar(&overwriteAgents, "overwrite-agents", false, "Overwrite project-customisable <docs_dir>/agents/ templates")
	cmd.Flags().BoolVar(&coreOnly, "core-only", false, "Deploy only the 5 core delivery skills")
	cmd.Flags().BoolVar(&withOrca, "orca", false, "Scaffold generic orca.yaml and scripts/orca-worktree-setup.sh")
	return cmd
}

const genericOrcaYAML = `# FlowForge v6 generic Orca worktree setup hook
scripts:
  setup: |
    bash scripts/orca-worktree-setup.sh
`

const genericOrcaSetupScript = `#!/usr/bin/env bash
set -euo pipefail

WORKTREE_DIR="$(pwd)"
ROOT_DIR="${ORCA_ROOT_PATH:-}"
if [ -z "${ROOT_DIR}" ]; then
  ROOT_DIR="$(git worktree list --porcelain | awk '/^worktree /{print $2; exit}')"
fi

if [ -n "${ROOT_DIR}" ] && [ "${ROOT_DIR}" != "${WORKTREE_DIR}" ]; then
  mkdir -p "${WORKTREE_DIR}/.flowforge"
  for f in config.yaml model-set.active; do
    if [ -f "${ROOT_DIR}/.flowforge/${f}" ] && [ ! -f "${WORKTREE_DIR}/.flowforge/${f}" ]; then
      cp "${ROOT_DIR}/.flowforge/${f}" "${WORKTREE_DIR}/.flowforge/${f}"
    fi
  done
  for envf in .env .env.local; do
    if [ -f "${ROOT_DIR}/${envf}" ] && [ ! -e "${WORKTREE_DIR}/${envf}" ]; then
      ln -s "${ROOT_DIR}/${envf}" "${WORKTREE_DIR}/${envf}"
    fi
  done
fi

if command -v flowforge >/dev/null 2>&1; then
  flowforge sync >/dev/null 2>&1 || true
fi
`

func scaffoldOrcaHooks(projectRoot string) error {
	orcaYAML := filepath.Join(projectRoot, "orca.yaml")
	if _, err := os.Stat(orcaYAML); os.IsNotExist(err) {
		if err := os.WriteFile(orcaYAML, []byte(genericOrcaYAML), 0o644); err != nil {
			return err
		}
	}
	scriptDir := filepath.Join(projectRoot, "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		return err
	}
	setupPath := filepath.Join(scriptDir, "orca-worktree-setup.sh")
	if _, err := os.Stat(setupPath); os.IsNotExist(err) {
		if err := os.WriteFile(setupPath, []byte(genericOrcaSetupScript), 0o755); err != nil {
			return err
		}
	}
	return nil
}
