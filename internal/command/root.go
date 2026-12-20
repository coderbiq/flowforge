package command

import (
	"os"

	"github.com/spf13/cobra"
)

// NewRootCmd creates the root Cobra command for FlowForge.
//
// The output streams are bound explicitly here so the whole command tree keeps
// the production contract (primary output on stdout, diagnostics on stderr)
// even when a command is executed outside cmd/flowforge/main.go. Without an
// explicit SetOut, Cobra's cmd.Print*/Println helpers (which route through
// OutOrStderr()) fall back to os.Stderr. Tests still override the streams per
// command with cmd.SetOut/cmd.SetErr, and child commands inherit these defaults.
func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "flowforge",
		Short: "FlowForge: Local-first issue tracker and DAG engine for FlowForge engineering skills",
		Long: `FlowForge provides deterministic DAG dependency calculation,
frontier task queue extraction, and local-first issue tracking
for the FlowForge engineering skills methodology.`,
		SilenceUsage: true,
	}

	cmd.SetOut(os.Stdout)
	cmd.SetErr(os.Stderr)

	cmd.AddCommand(
		newInitCmd(),
		newSyncCmd(),
		newConfigCmd(),
		newFrontierCmd(),
		newCheckCmd(),
		newStatusCmd(),
		newVersionCmd(),
		newUpgradeCmd(),
		newAssetsCmd(),
		newAgentsCmd(),
		newModelSetCmd(),
		newProposalCmd(),
		newTicketCmd(),
		newBriefCmd(),
		newVerifyCmd(),
		newRoutingCmd(),
		newHandoffCmd(),
		newRunCmd(),
	)

	return cmd
}
