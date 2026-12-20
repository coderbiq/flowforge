package command

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/orca"
)

// orcaClientFactory is a package seam so tests can inject a mock Orca client.
var orcaClientFactory = func() orca.Client {
	return orca.NewCLIClient()
}

type routingCheckIssue struct {
	Capability string `json:"capability"`
	Env        string `json:"env"`
	Agent      string `json:"agent"`
	Model      string `json:"model,omitempty"`
	Error      string `json:"error"`
}

func newRoutingCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "routing",
		Short: "Inspect and preflight cross-subscription Orca capability routing",
	}
	cmd.AddCommand(newRoutingShowCmd(), newRoutingCheckCmd())
	return cmd
}

func newRoutingShowCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Display effective capability routing table (with active model-set overlay)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := config.FindProjectRoot(".")
			if err != nil {
				return err
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			routing, activeSet, err := config.EffectiveRoutingForProject(cfg, root)
			if err != nil {
				return err
			}
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{
					"active_model_set": activeSet,
					"routing":          routing,
				})
			}
			label := activeSet
			if label == "" {
				label = "default (base)"
			}
			cmd.Printf("Active model-set: %s\n", label)
			if len(routing) == 0 {
				cmd.Println("No routing entries configured in .flowforge/config.yaml.")
				return nil
			}
			cmd.Printf("%-18s  %-12s  %-10s  %-28s  %-8s  %-10s  %s\n", "CAPABILITY", "AGENT", "ENV", "MODEL", "EFFORT", "WORKTREE", "LIMITS")
			for _, key := range config.SortedRouteKeys(routing) {
				r := routing[key]
				effort := r.Effort
				if effort == "" {
					effort = "-"
				}
				model := r.Model
				if model == "" {
					model = "(default)"
				}
				cmd.Printf("%-18s  %-12s  %-10s  %-28s  %-8s  %-10s  att=%d rnd=%d to=%ds\n",
					key, r.Agent, r.Env, model, effort, r.Worktree, r.MaxAttempts, r.MaxRounds, r.TimeoutSec)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Emit JSON")
	return cmd
}

func newRoutingCheckCmd() *cobra.Command {
	var (
		envFilter string
		jsonOut   bool
	)
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Verify configured agents and models exist on their target Orca hosts",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := config.FindProjectRoot(".")
			if err != nil {
				return err
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			routing, _, err := config.EffectiveRoutingForProject(cfg, root)
			if err != nil {
				return err
			}
			if len(routing) == 0 {
				return fmt.Errorf("no routing rules configured in .flowforge/config.yaml")
			}
			issues, err := checkRoutingWithClient(cmd.Context(), orcaClientFactory(), routing, envFilter)
			if err != nil {
				return err
			}
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				_ = enc.Encode(map[string]any{"ok": len(issues) == 0, "issues": issues})
			} else if len(issues) == 0 {
				cmd.Printf("✓ All %d capability route(s) verified against Orca hosts.\n", len(routing))
			} else {
				for _, iss := range issues {
					cmd.Printf("✗ %s (%s/%s model=%s): %s\n", iss.Capability, iss.Env, iss.Agent, iss.Model, iss.Error)
				}
			}
			if len(issues) > 0 {
				return fmt.Errorf("routing check failed with %d issue(s)", len(issues))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&envFilter, "env", "", "Check only routes targeting this Orca environment")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Emit JSON")
	return cmd
}

func checkRoutingWithClient(ctx context.Context, client orca.Client, routing map[string]config.RouteRule, envFilter string) ([]routingCheckIssue, error) {
	installedByEnv := map[string]map[string]bool{}
	modelsByEnv := map[string]map[string][]string{}
	var issues []routingCheckIssue

	for _, key := range config.SortedRouteKeys(routing) {
		r := routing[key]
		if envFilter != "" && !strings.EqualFold(r.Env, envFilter) {
			continue
		}
		if r.Agent == "" {
			issues = append(issues, routingCheckIssue{
				Capability: key,
				Env:        r.Env,
				Error:      "missing agent id",
			})
			continue
		}
		envKey := strings.ToLower(r.Env)
		if _, loaded := installedByEnv[envKey]; !loaded {
			agents, err := client.AgentInstalled(ctx, r.Env)
			if err != nil {
				issues = append(issues, routingCheckIssue{
					Capability: key, Env: r.Env, Agent: r.Agent, Model: r.Model,
					Error: fmt.Sprintf("query installed agents failed: %v", err),
				})
				continue
			}
			m := map[string]bool{}
			for _, a := range agents {
				m[strings.ToLower(a.ID)] = true
			}
			installedByEnv[envKey] = m

			modelLists, err := client.AgentModels(ctx, r.Env)
			if err == nil {
				mm := map[string][]string{}
				for _, entry := range modelLists {
					ids := make([]string, 0, len(entry.Models))
					for _, mod := range entry.Models {
						ids = append(ids, mod.ID)
						if mod.ResolvedModel != "" && mod.ResolvedModel != mod.ID {
							ids = append(ids, mod.ResolvedModel)
						}
					}
					mm[strings.ToLower(entry.Agent)] = ids
				}
				modelsByEnv[envKey] = mm
			}
		}

		if !installedByEnv[envKey][strings.ToLower(r.Agent)] {
			issues = append(issues, routingCheckIssue{
				Capability: key, Env: r.Env, Agent: r.Agent, Model: r.Model,
				Error: fmt.Sprintf("agent %q is not installed on host %q", r.Agent, r.Env),
			})
			continue
		}
		if r.Model != "" {
			if mm, ok := modelsByEnv[envKey]; ok {
				if avail := mm[strings.ToLower(r.Agent)]; len(avail) > 0 && !slices.Contains(avail, r.Model) {
					issues = append(issues, routingCheckIssue{
						Capability: key, Env: r.Env, Agent: r.Agent, Model: r.Model,
						Error: fmt.Sprintf("model %q not listed for %s on %q", r.Model, r.Agent, r.Env),
					})
				}
			}
		}
	}
	return issues, nil
}
