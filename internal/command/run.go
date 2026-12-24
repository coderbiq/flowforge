package command

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/orchestrator"
)

func newRunCmd() *cobra.Command {
	var (
		concurrency      int
		resume           bool
		resetTicket      string
		dryRun           bool
		localOnly        bool
		noReview         bool
		worktreeOverride string
		allowDirty       bool
		dir              string
		jsonOut          bool
	)
	cmd := &cobra.Command{
		Use:   "run <proposal-id-or-slug>",
		Short: "Run the zero-token deterministic Orca orchestration loop for a proposal",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := config.FindProjectRoot(".")
			if err != nil {
				return err
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			eng := &orchestrator.Engine{
				ProjectRoot: root,
				Config:      cfg,
				Orca:        orcaClientFactory(),
				Out:         cmd.OutOrStdout(),
			}
			rep, err := eng.Run(cmd.Context(), orchestrator.RunOptions{
				ProposalsRoot:    dir,
				ProposalQuery:    args[0],
				Concurrency:      concurrency,
				Resume:           resume,
				ResetTicket:      resetTicket,
				DryRun:           dryRun,
				LocalOnly:        localOnly,
				NoReview:         noReview,
				WorktreeOverride: worktreeOverride,
				AllowDirty:       allowDirty,
			})
			if err != nil {
				return err
			}
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}
			cmd.Printf("\n=== FlowForge Run Summary: %s (%s) ===\n", rep.ProposalID, rep.Status)
			cmd.Printf("Branch: %s | Done: %v | Pending Verify: %v | Blocked: %v | Deferred: %d\n",
				rep.IntegrationBranch, rep.ClosedTickets, rep.PendingVerify, rep.BlockedTickets, rep.DeferredCount)
			if rep.EvidencePath != "" {
				cmd.Printf("Evidence: %s\n", rep.EvidencePath)
			}
			if rep.PauseReason != "" {
				cmd.Printf("Pause reason: %s\n", rep.PauseReason)
			}
			if rep.Status == string(orchestrator.RunBlocked) {
				return fmt.Errorf("run stopped with blocked ticket(s): %v", rep.BlockedTickets)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&concurrency, "concurrency", 2, "Maximum parallel workers with disjoint write_set")
	cmd.Flags().BoolVar(&resume, "resume", false, "Resume from persisted .flowforge/runs/<id>/state.json")
	cmd.Flags().StringVar(&resetTicket, "reset-ticket", "", "Reset counters/breaker and reopen one blocked ticket before resuming")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Validate preflight and print dispatch plan without starting workers")
	cmd.Flags().BoolVar(&localOnly, "local-only", false, "Force all routed workers to execute locally (used by NUC Full Handoff)")
	cmd.Flags().BoolVar(&noReview, "no-review", false, "Skip independent review gate")
	cmd.Flags().StringVar(&worktreeOverride, "worktree", "", "Override worktree policy: auto | isolated | new-child | current | <orca-selector>")
	cmd.Flags().BoolVar(&allowDirty, "allow-dirty", false, "Allow dispatching in current mode when target checkout has pre-existing uncommitted changes")
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Optional proposals directory override")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Emit JSON run summary")
	return cmd
}
