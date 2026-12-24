// Package workspace provides the single source of truth for resolving
// workspace topology (single-git, multi-git meta-repo, or plain folder),
// ticket-level GitTarget checkouts, Orca worktree policy decisions, and
// docs commit repositories.
package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"flowforge/internal/config"
)

// Topology classifies how Git repositories are arranged under a FlowForge project root.
type Topology string

const (
	TopologySingleGit Topology = "single-git"
	TopologyMultiGit  Topology = "multi-git"
	TopologyFolder    Topology = "folder"
)

// GitTarget describes the single Git checkout responsible for a ticket's changes.
type GitTarget struct {
	InGitRepo     bool   `json:"in_git_repo"`
	Key           string `json:"key"`                      // "." or slash-separated path relative to ProjectRoot
	RepoRoot      string `json:"repo_root"`                // EvalSymlinks + git --show-toplevel
	RelPrefix     string `json:"rel_prefix,omitempty"`     // "" when Key==".", else Key+"/"
	ProjectPrefix string `json:"project_prefix,omitempty"` // when ProjectRoot is inside a larger parent Git repo
	Branch        string `json:"branch,omitempty"`
}

// WorktreeDecision captures the resolved local worktree mode, Orca selector,
// isolated backend ("orca" or "git"), and provenance explaining which layer chose it.
type WorktreeDecision struct {
	Mode            string // "isolated" | "current"
	Selector        string // for current mode: explicit selector, "folder:<id>", or "current"
	IsolatedBackend string // optional explicit override for isolated mode: "orca" | "git"
	Source          string // e.g. "cli", "routing", "orca.default_worktree", "auto:multi-git", "auto:single-git"
}

// ResolveTicketTarget derives the unique Git checkout targeted by a ticket's
// write_set and protected_tests. A single ticket must touch at most one Git
// repository; cross-repo tickets and missing gitignored checkouts fail fast.
func ResolveTicketTarget(projectRoot string, cfg *config.Config, writeSet, protectedTests []string) (GitTarget, error) {
	rootAbs := evalSymlinksFallback(projectRoot)
	rootInGit, rootTopLevel, err := probeGitTopLevel(rootAbs)
	if err != nil {
		return GitTarget{}, err
	}

	patterns := make([]string, 0, len(writeSet)+len(protectedTests))
	patterns = append(patterns, writeSet...)
	patterns = append(patterns, protectedTests...)

	if len(patterns) == 0 {
		if rootInGit {
			return buildGitTarget(rootAbs, rootTopLevel), nil
		}
		return GitTarget{InGitRepo: false, Key: "."}, nil
	}

	uniqueRoots := map[string]string{} // repoRoot -> first pattern label
	for _, raw := range patterns {
		sp := staticPath(raw)
		if sp == "" {
			if rootInGit {
				if _, exists := uniqueRoots[rootTopLevel]; !exists {
					uniqueRoots[rootTopLevel] = raw
				}
			}
			continue
		}

		// Fail fast if path falls under a configured project srcDir that is missing or not a Git repo.
		if cfg != nil {
			if err := checkConfiguredSrcDir(rootAbs, cfg, sp); err != nil {
				return GitTarget{}, err
			}
		}

		candidateAbs := filepath.Join(rootAbs, filepath.FromSlash(sp))
		existingDir, missingTail := nearestExistingDir(rootAbs, candidateAbs)

		inGit, topLevel, err := probeGitTopLevel(existingDir)
		if err != nil {
			return GitTarget{}, err
		}

		// Fail fast if the path resolved back to the outer shell repo across missing segments
		// that are gitignored in the outer shell repo (e.g. worktrees/<repo>/<missing-feat>/...).
		if inGit && rootInGit && topLevel == rootTopLevel && missingTail {
			if isPathIgnored(rootTopLevel, sp, rootAbs, existingDir) {
				return GitTarget{}, fmt.Errorf(
					"missing git checkout for %q: path is gitignored in workspace root and no nested git repository exists along its parent chain; create the worktree/clone first",
					raw,
				)
			}
		}

		if inGit {
			if _, exists := uniqueRoots[topLevel]; !exists {
				uniqueRoots[topLevel] = raw
			}
		}
	}

	if len(uniqueRoots) == 0 {
		return GitTarget{InGitRepo: false, Key: "."}, nil
	}
	if len(uniqueRoots) > 1 {
		keys := make([]string, 0, len(uniqueRoots))
		for repoRoot := range uniqueRoots {
			keys = append(keys, targetKey(rootAbs, repoRoot))
		}
		sort.Strings(keys)
		return GitTarget{}, fmt.Errorf(
			"ticket spans multiple git repositories (%s); split cross-repo changes into separate tickets linked via blocked_by",
			strings.Join(keys, ", "),
		)
	}

	var onlyRoot string
	for k := range uniqueRoots {
		onlyRoot = k
	}
	return buildGitTarget(rootAbs, onlyRoot), nil
}

// DetectTopology determines whether projectRoot is a single-git repo (including
// standard single-git monorepos), a multi-git meta-repo, or a plain folder.
func DetectTopology(projectRoot string, cfg *config.Config, orcaWorkspaceID string, targets []GitTarget) Topology {
	if cfg != nil {
		switch strings.ToLower(strings.TrimSpace(cfg.Workspace.Topology)) {
		case string(TopologySingleGit):
			return TopologySingleGit
		case string(TopologyMultiGit):
			return TopologyMultiGit
		case string(TopologyFolder):
			return TopologyFolder
		}
	}

	rootAbs := evalSymlinksFallback(projectRoot)
	rootInGit, rootTopLevel, err := probeGitTopLevel(rootAbs)
	if err != nil || !rootInGit {
		return TopologyFolder
	}

	if strings.HasPrefix(strings.TrimSpace(orcaWorkspaceID), "folder:") {
		return TopologyMultiGit
	}

	for _, t := range targets {
		if t.InGitRepo && t.RepoRoot != "" && evalSymlinksFallback(t.RepoRoot) != rootTopLevel {
			return TopologyMultiGit
		}
	}

	if cfg != nil {
		for _, p := range cfg.Projects {
			for _, src := range p.SrcDirs {
				clean := strings.TrimSpace(src)
				if clean == "" {
					continue
				}
				abs := clean
				if !filepath.IsAbs(abs) {
					abs = filepath.Join(rootAbs, filepath.FromSlash(clean))
				}
				info, statErr := os.Stat(abs)
				if statErr != nil || !info.IsDir() {
					continue
				}
				inGit, top, probeErr := probeGitTopLevel(abs)
				if probeErr == nil && inGit && top != rootTopLevel {
					return TopologyMultiGit
				}
			}
		}
	}

	return TopologySingleGit
}

// ResolveWorktreePolicy selects isolated vs current mode and the Orca workspace
// selector using strict precedence:
// CLI override > routing rule (with model-set overlay) > orca.default_worktree > auto.
func ResolveWorktreePolicy(cliOverride, explicitRouteWT, defaultWT string, topology Topology, target GitTarget, orcaWorkspaceID, savedOriginWS string) (WorktreeDecision, error) {
	candidates := []struct {
		raw    string
		source string
	}{
		{cliOverride, "cli"},
		{explicitRouteWT, "routing"},
		{defaultWT, "orca.default_worktree"},
	}

	var decision WorktreeDecision
	chosen := false
	for _, c := range candidates {
		mode, explicitSel, isAuto := parseWorktreePolicy(c.raw)
		if isAuto {
			continue
		}
		decision = WorktreeDecision{
			Mode:     mode,
			Selector: explicitSel,
			Source:   c.source,
		}
		chosen = true
		break
	}

	if !chosen {
		switch {
		case topology == TopologyFolder:
			decision = WorktreeDecision{Mode: "current", Source: "auto:folder"}
		case strings.HasPrefix(strings.TrimSpace(orcaWorkspaceID), "folder:"):
			decision = WorktreeDecision{Mode: "current", Source: "auto:folder-workspace"}
		case topology == TopologyMultiGit:
			decision = WorktreeDecision{Mode: "current", Source: "auto:multi-git"}
		case target.InGitRepo && target.Key != ".":
			decision = WorktreeDecision{Mode: "current", Source: "auto:nested-git-target"}
		default:
			decision = WorktreeDecision{Mode: "isolated", Source: "auto:single-git"}
		}
	}

	// Safety guardrails: refuse isolated mode when it cannot represent the workspace/target.
	if decision.Mode == "isolated" {
		if topology == TopologyFolder {
			return WorktreeDecision{}, fmt.Errorf("cannot use isolated git worktree in non-git folder workspace; use --worktree current or set orca.default_worktree: current")
		}
		if target.InGitRepo && target.Key != "." {
			return WorktreeDecision{}, fmt.Errorf("ticket targets nested git repository %q; isolated mode on outer shell repo would omit it — use --worktree current or set orca.default_worktree: current", target.Key)
		}
		if decision.Selector == "new-child" {
			decision.IsolatedBackend = "orca"
			decision.Selector = ""
		}
		return decision, nil
	}

	if decision.Selector == "" {
		ws := strings.TrimSpace(orcaWorkspaceID)
		saved := strings.TrimSpace(savedOriginWS)
		switch {
		case strings.HasPrefix(ws, "folder:"):
			decision.Selector = ws
		case strings.HasPrefix(saved, "folder:"):
			decision.Selector = saved
		default:
			decision.Selector = "current"
		}
	}
	return decision, nil
}

// ResolveDocsCommitRepo returns the Git repository root and subset of paths
// that are tracked/non-ignored and safe to commit (e.g. ticket + EVIDENCE.md).
// Returns ("", nil) when docs_dir is outside Git or gitignored (such as
// bytes-ai-space's local/flowforge).
func ResolveDocsCommitRepo(projectRoot string, paths ...string) (string, []string) {
	_ = projectRoot
	var repoRoot string
	var commitPaths []string
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		abs := evalSymlinksFallback(p)
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		dir := abs
		if !info.IsDir() {
			dir = filepath.Dir(abs)
		}
		inGit, top, err := probeGitTopLevel(dir)
		if err != nil || !inGit {
			continue
		}
		rel, err := filepath.Rel(top, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		relSlash := filepath.ToSlash(rel)
		if gitCheckIgnored(top, relSlash) {
			continue
		}
		if repoRoot == "" {
			repoRoot = top
		} else if repoRoot != top {
			// Skip files from a different repo to keep commits atomic to one repo.
			continue
		}
		commitPaths = append(commitPaths, abs)
	}
	if repoRoot == "" || len(commitPaths) == 0 {
		return "", nil
	}
	return repoRoot, commitPaths
}

// ParseWorktreePolicy parses a worktree policy string into (mode, explicitSelector, isAuto).
func parseWorktreePolicy(raw string) (string, string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", true
	}
	low := strings.ToLower(s)
	switch low {
	case "auto":
		return "", "", true
	case "isolated":
		return "isolated", "", false
	case "new-child":
		return "isolated", "new-child", false
	case "current", "shared", "none":
		return "current", "", false
	}
	for _, prefix := range []string{"folder:", "id:", "identity:", "name:", "branch:"} {
		if strings.HasPrefix(low, prefix) {
			return "current", s, false
		}
	}
	if strings.Contains(s, "::") {
		return "current", "id:" + s, false
	}
	// Fallback: treat unknown literal as current mode selector only if path-like;
	// otherwise default to auto? Better: treat explicit strings as selector in current mode.
	return "current", s, false
}

// OrcaWorkspaceMatchesRoot reports whether orcaWorkspaceID refers to the exact
// same local checkout path as projectRoot (symlink-resolved). Folder workspaces
// and non-matching paths return false so unit tests or other repos never mis-nest.
func OrcaWorkspaceMatchesRoot(orcaWorkspaceID, projectRoot string) bool {
	ws := strings.TrimSpace(orcaWorkspaceID)
	if ws == "" || strings.HasPrefix(strings.ToLower(ws), "folder:") {
		return false
	}
	rootAbs := evalSymlinksFallback(projectRoot)
	trimmed := ws
	if strings.HasPrefix(strings.ToLower(trimmed), "id:") {
		trimmed = trimmed[len("id:"):]
	}
	if _, after, ok := strings.Cut(trimmed, "::"); ok {
		return after != "" && evalSymlinksFallback(after) == rootAbs
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "path:") {
		p := strings.TrimSpace(trimmed[len("path:"):])
		return p != "" && evalSymlinksFallback(p) == rootAbs
	}
	return false
}

// ResolveIsolatedBackend decides whether single-git local isolated mode creates
// worktrees via Orca native `new-child` ("orca") or bare `git worktree add` ("git").
func ResolveIsolatedBackend(configuredBackend string, decision WorktreeDecision, orcaWorkspaceID, projectRoot string) string {
	if strings.EqualFold(decision.IsolatedBackend, "orca") {
		return "orca"
	}
	switch strings.ToLower(strings.TrimSpace(configuredBackend)) {
	case "git":
		return "git"
	case "orca", "new-child":
		return "orca"
	default:
		if OrcaWorkspaceMatchesRoot(orcaWorkspaceID, projectRoot) {
			return "orca"
		}
		return "git"
	}
}

func checkConfiguredSrcDir(rootAbs string, cfg *config.Config, sp string) error {
	for _, p := range cfg.Projects {
		for _, src := range p.SrcDirs {
			clean := normalizePatternPath(src)
			clean = strings.TrimSuffix(clean, "/")
			if clean == "" {
				continue
			}
			if sp == clean || strings.HasPrefix(sp, clean+"/") {
				abs := filepath.Join(rootAbs, filepath.FromSlash(clean))
				info, err := os.Stat(abs)
				if err != nil || !info.IsDir() {
					return fmt.Errorf("missing git checkout for path %q (configured project %q srcDir %q does not exist)", sp, p.ID, clean)
				}
				inGit, _, probeErr := probeGitTopLevel(abs)
				if probeErr != nil {
					return probeErr
				}
				if !inGit {
					return fmt.Errorf("missing git checkout for path %q (configured project %q srcDir %q is not a git repository)", sp, p.ID, clean)
				}
			}
		}
	}
	return nil
}

func buildGitTarget(rootAbs, repoRoot string) GitTarget {
	key := targetKey(rootAbs, repoRoot)
	t := GitTarget{
		InGitRepo: true,
		Key:       key,
		RepoRoot:  repoRoot,
	}
	if key != "." {
		t.RelPrefix = strings.TrimSuffix(key, "/") + "/"
	} else {
		t.ProjectPrefix = relativeDirPrefix(repoRoot, rootAbs)
	}
	if br, err := gitOutput(repoRoot, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		t.Branch = strings.TrimSpace(br)
	}
	return t
}

func targetKey(rootAbs, repoRoot string) string {
	rel, err := filepath.Rel(rootAbs, repoRoot)
	if err != nil {
		return "."
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" || strings.HasPrefix(rel, "../") {
		return "."
	}
	return strings.TrimSuffix(rel, "/")
}

func relativeDirPrefix(base, target string) string {
	rel, err := filepath.Rel(evalSymlinksFallback(base), evalSymlinksFallback(target))
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" || strings.HasPrefix(rel, "../") {
		return ""
	}
	return strings.TrimSuffix(rel, "/") + "/"
}

func normalizePatternPath(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	s = strings.TrimPrefix(s, "/")
	return s
}

func staticPath(raw string) string {
	s := normalizePatternPath(raw)
	if s == "" || s == "." {
		return ""
	}
	idx := strings.IndexAny(s, "*?[{")
	if idx >= 0 {
		prefix := s[:idx]
		if prefix == "" {
			return ""
		}
		if strings.HasSuffix(prefix, "/") {
			s = strings.TrimSuffix(prefix, "/")
		} else {
			s = path.Dir(prefix)
		}
	}
	s = path.Clean(s)
	s = strings.TrimSuffix(s, "/")
	if s == "." || s == "" || strings.HasPrefix(s, "../") {
		return ""
	}
	return s
}

func nearestExistingDir(rootAbs, candidateAbs string) (existingDir string, missingTail bool) {
	cur := filepath.Clean(candidateAbs)
	if info, err := os.Stat(cur); err == nil {
		if info.IsDir() {
			return evalSymlinksFallback(cur), false
		}
		return evalSymlinksFallback(filepath.Dir(cur)), false
	}

	// Walk upward until an existing directory is found, stopping at rootAbs.
	rootClean := filepath.Clean(rootAbs)
	for {
		parent := filepath.Dir(cur)
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			return evalSymlinksFallback(parent), true
		}
		if cur == rootClean || parent == cur || !strings.HasPrefix(parent, rootClean) {
			return rootAbs, true
		}
		cur = parent
	}
}

func isPathIgnored(rootTopLevel, relToProject, rootAbs, existingDir string) bool {
	// Check the full static path relative to rootTopLevel.
	fullAbs := filepath.Join(rootAbs, filepath.FromSlash(relToProject))
	if rel, err := filepath.Rel(rootTopLevel, fullAbs); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		if gitCheckIgnored(rootTopLevel, filepath.ToSlash(rel)) {
			return true
		}
		// Also check the first missing component under existingDir (handles patterns like `/worktrees/`).
		if relMissing, rerr := filepath.Rel(existingDir, fullAbs); rerr == nil && relMissing != "." && !strings.HasPrefix(relMissing, "..") {
			first := strings.Split(filepath.ToSlash(relMissing), "/")[0]
			if first != "" && first != "." {
				firstAbs := filepath.Join(existingDir, first)
				if relFirst, ferr := filepath.Rel(rootTopLevel, firstAbs); ferr == nil && relFirst != "." && !strings.HasPrefix(relFirst, "..") {
					if gitCheckIgnored(rootTopLevel, filepath.ToSlash(relFirst)) {
						return true
					}
					if gitCheckIgnored(rootTopLevel, filepath.ToSlash(relFirst)+"/") {
						return true
					}
				}
			}
		}
	}
	return false
}

func gitCheckIgnored(repoRoot, relPath string) bool {
	cmd := exec.Command("git", "check-ignore", "-q", "--", relPath)
	cmd.Dir = repoRoot
	err := cmd.Run()
	return err == nil
}

func probeGitTopLevel(dir string) (inGit bool, topLevel string, err error) {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	out, runErr := cmd.Output()
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			msg := strings.ToLower(string(exitErr.Stderr))
			if strings.Contains(msg, "not a git repository") || strings.Contains(msg, "not a git work tree") {
				return false, "", nil
			}
		}
		return false, "", fmt.Errorf("workspace: probe git work tree at %s: %w", dir, runErr)
	}
	if strings.TrimSpace(string(out)) != "true" {
		return false, "", nil
	}
	topOut, topErr := gitOutput(dir, "rev-parse", "--show-toplevel")
	if topErr != nil {
		return false, "", fmt.Errorf("workspace: git rev-parse --show-toplevel at %s: %w", dir, topErr)
	}
	top := strings.TrimSpace(topOut)
	if top == "" {
		return false, "", fmt.Errorf("workspace: git rev-parse --show-toplevel returned empty at %s", dir)
	}
	return true, evalSymlinksFallback(top), nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func evalSymlinksFallback(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
