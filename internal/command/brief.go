package command

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"flowforge/internal/brief"
)

func newBriefCmd() *cobra.Command {
	var (
		role    string
		branch  string
		baseSHA string
		headSHA string
		round   int
		attempt int
		outPath string
	)
	cmd := &cobra.Command{
		Use:   "brief <ticket-path-or-id>",
		Short: "Compile a self-contained implementation or review brief for a worker",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			issue, err := locateTicket(args[0], "")
			if err != nil {
				return err
			}
			var content string
			switch role {
			case "implement":
				content, err = brief.CompileImplementBrief(brief.ImplementBriefOptions{
					Ticket:  issue,
					Branch:  branch,
					BaseSHA: baseSHA,
					Attempt: attempt,
				})
			case "review":
				content, err = brief.CompileReviewBrief(brief.ReviewBriefOptions{
					Ticket:  issue,
					BaseSHA: baseSHA,
					HeadSHA: headSHA,
					Round:   round,
				})
			default:
				return fmt.Errorf("invalid --role %q (want implement or review)", role)
			}
			if err != nil {
				return err
			}
			if outPath != "" {
				if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
					return err
				}
				cmd.Printf("Wrote %s brief (%d bytes) to %s\n", role, len(content), outPath)
				return nil
			}
			cmd.Print(content)
			return nil
		},
	}
	cmd.Flags().StringVar(&role, "role", "implement", "Brief role: implement | review")
	cmd.Flags().StringVar(&branch, "branch", "", "Branch name to embed in header")
	cmd.Flags().StringVar(&baseSHA, "base-sha", "", "Base commit SHA")
	cmd.Flags().StringVar(&headSHA, "head-sha", "", "Head commit SHA (for review)")
	cmd.Flags().IntVar(&round, "round", 1, "Review round number")
	cmd.Flags().IntVar(&attempt, "attempt", 1, "Implementation attempt number")
	cmd.Flags().StringVar(&outPath, "out", "", "Write brief to file instead of stdout")
	return cmd
}
