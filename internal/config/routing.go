package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	DefaultRouteTimeoutSec  = 1800
	DefaultRouteMaxAttempts = 3
	DefaultRouteMaxRounds   = 2
	DefaultWorktreePolicy   = "isolated"
)

// OrcaConfig configures Orca execution environments for cross-host dispatch.
type OrcaConfig struct {
	DefaultEnv      string                   `yaml:"default_env,omitempty" mapstructure:"default_env"`
	DefaultWorktree string                   `yaml:"default_worktree,omitempty" mapstructure:"default_worktree"`
	IsolatedBackend string                   `yaml:"isolated_backend,omitempty" mapstructure:"isolated_backend"` // "" | "auto" | "orca" | "new-child" | "git"
	Envs            map[string]OrcaEnvConfig `yaml:"envs,omitempty" mapstructure:"envs"`
}

// OrcaEnvConfig describes one target Orca host (e.g. "NUC").
type OrcaEnvConfig struct {
	Repo string `yaml:"repo,omitempty" mapstructure:"repo"`
}

// RouteFallback defines an alternate (agent, model, effort, env) used when the
// primary route hits an infrastructure error such as HTTP 429 / quota exhaustion.
type RouteFallback struct {
	Agent  string `yaml:"agent,omitempty" mapstructure:"agent"`
	Model  string `yaml:"model,omitempty" mapstructure:"model"`
	Effort string `yaml:"effort,omitempty" mapstructure:"effort"`
	Env    string `yaml:"env,omitempty" mapstructure:"env"`
}

// RouteRule maps a logical capability (architect, backend, frontend, reviewer,
// frontend_reviewer, chore, etc.) to a concrete cross-subscription Orca worker.
type RouteRule struct {
	Agent       string         `yaml:"agent,omitempty" mapstructure:"agent"`
	Model       string         `yaml:"model,omitempty" mapstructure:"model"`
	Effort      string         `yaml:"effort,omitempty" mapstructure:"effort"`
	Env         string         `yaml:"env,omitempty" mapstructure:"env"`
	Worktree    string         `yaml:"worktree,omitempty" mapstructure:"worktree"`
	TimeoutSec  int            `yaml:"timeout_sec,omitempty" mapstructure:"timeout_sec"`
	MaxAttempts int            `yaml:"max_attempts,omitempty" mapstructure:"max_attempts"`
	MaxRounds   int            `yaml:"max_rounds,omitempty" mapstructure:"max_rounds"`
	Fallback    *RouteFallback `yaml:"fallback,omitempty" mapstructure:"fallback"`
}

// NormalizeRoute fills zero defaults on a copy of r.
func (r RouteRule) Normalize(defaultEnv string) RouteRule {
	if r.Env == "" {
		if defaultEnv != "" {
			r.Env = defaultEnv
		} else {
			r.Env = "local"
		}
	}
	if r.Worktree == "" {
		r.Worktree = DefaultWorktreePolicy
	}
	if r.TimeoutSec <= 0 {
		r.TimeoutSec = DefaultRouteTimeoutSec
	}
	if r.MaxAttempts <= 0 {
		r.MaxAttempts = DefaultRouteMaxAttempts
	}
	if r.MaxRounds <= 0 {
		r.MaxRounds = DefaultRouteMaxRounds
	}
	return r
}

// OverlayRoute overlays non-zero fields of over onto base.
func OverlayRoute(base, over RouteRule) RouteRule {
	out := base
	if over.Agent != "" {
		out.Agent = over.Agent
	}
	if over.Model != "" {
		out.Model = over.Model
	}
	if over.Effort != "" {
		out.Effort = over.Effort
	}
	if over.Env != "" {
		out.Env = over.Env
	}
	if over.Worktree != "" {
		out.Worktree = over.Worktree
	}
	if over.TimeoutSec > 0 {
		out.TimeoutSec = over.TimeoutSec
	}
	if over.MaxAttempts > 0 {
		out.MaxAttempts = over.MaxAttempts
	}
	if over.MaxRounds > 0 {
		out.MaxRounds = over.MaxRounds
	}
	if over.Fallback != nil {
		fb := *over.Fallback
		out.Fallback = &fb
	}
	return out
}

// EffectiveRouting resolves cfg.Routing overlaid with the named model set's
// routing section (or the active model set on disk when activeSet == "").
// All returned entries have defaults populated.
func (c *Config) EffectiveRouting(activeSet string) (map[string]RouteRule, error) {
	result := make(map[string]RouteRule, len(c.Routing))
	for k, v := range c.Routing {
		result[strings.ToLower(strings.TrimSpace(k))] = v
	}
	if activeSet != "" {
		set, ok := ResolveModelSet(&c.Agents, activeSet)
		if !ok {
			return nil, fmt.Errorf("model set %q is not declared in agents.model_sets", activeSet)
		}
		for k, v := range set.Routing {
			key := strings.ToLower(strings.TrimSpace(k))
			result[key] = OverlayRoute(result[key], v)
		}
	}
	for k, v := range result {
		if v.Worktree == "" && strings.TrimSpace(c.Orca.DefaultWorktree) != "" {
			v.Worktree = strings.TrimSpace(c.Orca.DefaultWorktree)
		}
		result[k] = v.Normalize(c.Orca.DefaultEnv)
	}
	return result, nil
}

// ExplicitRouteWorktree returns the explicitly configured worktree policy for
// capability without falling back to DefaultWorktreePolicy ("isolated").
// Precedence: active model_set routing > base routing > (frontend_reviewer -> reviewer) > orca.default_worktree.
func (c *Config) ExplicitRouteWorktree(activeSet, capability string) string {
	if c == nil {
		return ""
	}
	key := strings.ToLower(strings.TrimSpace(capability))
	lookup := func(capName string) string {
		if activeSet != "" {
			if set, ok := ResolveModelSet(&c.Agents, activeSet); ok {
				for k, v := range set.Routing {
					if strings.ToLower(strings.TrimSpace(k)) == capName && strings.TrimSpace(v.Worktree) != "" {
						return strings.TrimSpace(v.Worktree)
					}
				}
			}
		}
		for k, v := range c.Routing {
			if strings.ToLower(strings.TrimSpace(k)) == capName && strings.TrimSpace(v.Worktree) != "" {
				return strings.TrimSpace(v.Worktree)
			}
		}
		return ""
	}
	if wt := lookup(key); wt != "" {
		return wt
	}
	if key == "frontend_reviewer" {
		if wt := lookup("reviewer"); wt != "" {
			return wt
		}
	}
	return strings.TrimSpace(c.Orca.DefaultWorktree)
}

// EffectiveRoutingForProject reads the active model-set pointer from disk and
// returns the effective routing table along with the active set name.
func EffectiveRoutingForProject(cfg *Config, projectRoot string) (map[string]RouteRule, string, error) {
	name, err := ReadActiveModelSet(projectRoot)
	if err != nil {
		return nil, "", fmt.Errorf("reading active model set: %w", err)
	}
	routing, err := cfg.EffectiveRouting(name)
	if err != nil {
		return nil, name, err
	}
	return routing, name, nil
}

// ValidCapabilities returns the set of capability names declared in routing,
// or nil if no routing table is configured (so validation stays permissive).
func (c *Config) ValidCapabilities() map[string]bool {
	if len(c.Routing) == 0 {
		return nil
	}
	out := make(map[string]bool, len(c.Routing))
	for k := range c.Routing {
		out[strings.ToLower(strings.TrimSpace(k))] = true
	}
	return out
}

// ResolveCapability returns the route for a capability, applying a sensible
// fallback for reviewer capabilities when omitted.
func ResolveCapability(routing map[string]RouteRule, capability string) (RouteRule, bool) {
	key := strings.ToLower(strings.TrimSpace(capability))
	if r, ok := routing[key]; ok {
		return r, true
	}
	if key == "frontend_reviewer" {
		if r, ok := routing["reviewer"]; ok {
			return r, true
		}
	}
	return RouteRule{}, false
}

// ShouldSkipReview returns true if capability is listed in skip_capabilities.
func (c *Config) ShouldSkipReview(capability string) bool {
	capLower := strings.ToLower(strings.TrimSpace(capability))
	return slices.ContainsFunc(c.Review.SkipCapabilities, func(s string) bool {
		return strings.ToLower(strings.TrimSpace(s)) == capLower
	})
}

// EnvRepo returns the configured Orca repo selector for env, if any.
func (c *Config) EnvRepo(env string) string {
	for k, v := range c.Orca.Envs {
		if strings.EqualFold(k, env) {
			return v.Repo
		}
	}
	return ""
}

// SortedRouteKeys returns capability names sorted alphabetically.
func SortedRouteKeys(routing map[string]RouteRule) []string {
	return slices.Sorted(maps.Keys(routing))
}
