package command

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

var (
	statusDir string
	statusAll bool
)

func newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Display progress overview of proposals and tickets",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := statusDir
			if dir == "" {
				var err error
				dir, err = config.ResolveProposalsDir(".")
				if err != nil {
					return err
				}
			}

			cat, err := discoverProposalCatalogWithOpts(dir, statusAll)
			if err != nil {
				return fmt.Errorf("discovering proposals: %w", err)
			}
			issues := cat.Tickets

			renderRoadmapAndReconcile(cmd, filepath.Dir(dir), dir, issues)

			if len(issues) == 0 {
				cmd.Println("No active tickets found in", dir)
				return nil
			}

			g := tracker.BuildGraph(issues)
			frontier := g.ComputeFrontier()

			byFeature := make(map[string][]*tracker.Issue)
			for _, issue := range issues {
				f := issue.Feature
				if f == "" {
					f = "(root)"
				}
				byFeature[f] = append(byFeature[f], issue)
			}
			var features []string
			for f := range byFeature {
				features = append(features, f)
			}
			sort.Strings(features)

			totalDone := 0
			for _, issue := range issues {
				if issue.Status.IsTerminal() {
					totalDone++
				}
			}
			pct := (totalDone * 100) / len(issues)

			cmd.Printf("FlowForge Status: %d/%d done (%d%%)\n", totalDone, len(issues), pct)
			cmd.Printf("Ready: %d | In Progress: %d | Pending Verify: %d | Needs Repair: %d | Draft: %d | Upstream Changed: %d | Blocked: %d\n\n",
				len(frontier.Ready), len(frontier.InProgress), len(frontier.PendingVerify),
				len(frontier.NeedsRepair), len(frontier.Draft), len(frontier.UpstreamChanged), len(frontier.Blocked))

			readySet := map[string]bool{}
			for _, r := range frontier.Ready {
				readySet[r.Feature+"/"+r.ID] = true
			}

			for _, feat := range features {
				list := byFeature[feat]
				doneCount := 0
				for _, it := range list {
					if it.Status.IsTerminal() {
						doneCount++
					}
				}
				cmd.Printf("• Proposal: %s [%d/%d done]\n", feat, doneCount, len(list))
				for _, it := range list {
					st := tracker.NormalizeStatus(it.Status)
					icon := "⛔"
					switch {
					case st.IsTerminal():
						icon = "✅"
					case st == tracker.StatusInProgress || st == tracker.StatusVerifying:
						icon = "⏳"
					case st == tracker.StatusPendingVerify:
						icon = "⏸"
					case st == tracker.StatusNeedsRepair:
						icon = "🔧"
					case st == tracker.StatusDraft:
						icon = "📝"
					case it.UpstreamChanged:
						icon = "⚠️"
					case readySet[it.Feature+"/"+it.ID]:
						icon = "🟢"
					}
					capLabel := it.Capability
					if capLabel != "" {
						capLabel = " [" + capLabel + "]"
					}
					cmd.Printf("    %s #%s %s (%s)%s\n", icon, it.ID, it.Title, st, capLabel)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&statusDir, "dir", "d", "", "Directory to scan (default: <docs_dir>/proposals)")
	cmd.Flags().BoolVar(&statusAll, "all", false, "Include non-active proposals")
	return cmd
}
