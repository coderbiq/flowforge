package command

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type deployAssetsOptions struct {
	OverwriteCustomisableAgents bool
	Stderr                      io.Writer
}

// isCustomisableAgentDoc reports whether a relative path under <docs_dir>/agents/
// is a project-customisable template (preserved on init/sync/upgrade unless
// explicitly overwritten) rather than a FlowForge-managed protocol document.
//
// issue-tracker.md defines FlowForge's own issue-tracker & DAG contract and
// evolves with CLI releases, so it is FlowForge-managed (overwritten on sync).
// standards.md, domain.md, and triage-labels.md remain project-customisable.
func isCustomisableAgentDoc(relPath string) bool {
	return filepath.ToSlash(filepath.Clean(relPath)) != "issue-tracker.md"
}

func deployManagedAssets(targetDir string, docsRoot string) error {
	return deployManagedAssetsWithOptions(targetDir, docsRoot, deployAssetsOptions{})
}

func deployManagedAssetsWithOptions(targetDir string, docsRoot string, opts deployAssetsOptions) error {
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	assetsDir, cleanup, err := locateAssetsDir()
	if err != nil {
		return err
	}
	defer cleanup()

	if !filepath.IsAbs(docsRoot) {
		docsRoot = filepath.Join(targetDir, docsRoot)
	}

	// Deploy skills into .agents/skills/
	if err := copyDirWithWriter(filepath.Join(assetsDir, "skills"), filepath.Join(targetDir, ".agents", "skills"), true, stderr); err != nil {
		return fmt.Errorf("deploying skills: %w", err)
	}

	// Clean up skill directories that were removed from source (design gap-1).
	// Conservative rule (see ticket 06 Implementation note): delete a target
	// .agents/skills/<name>/ subdir only when (a) name is in the managed
	// flowforge-* namespace AND (b) name is not present as a directory in
	// <assetsDir>/skills/. This preserves source-shipped dirs (e.g. _shared)
	// and user-created non-flowforge-* dirs. Idempotent: a second run finds
	// nothing to delete.
	if err := cleanupRemovedSkillDirs(filepath.Join(assetsDir, "skills"), filepath.Join(targetDir, ".agents", "skills")); err != nil {
		return fmt.Errorf("cleaning removed skill dirs: %w", err)
	}

	// Deploy agent documentation rules into <docsRoot>/agents/.
	// FlowForge-managed protocol docs (issue-tracker.md) are updated automatically,
	// while project-customisable templates (standards.md, domain.md, triage-labels.md)
	// are preserved unless OverwriteCustomisableAgents is explicitly enabled.
	if err := deployAgentDocs(filepath.Join(assetsDir, "agents"), filepath.Join(docsRoot, "agents"), opts.OverwriteCustomisableAgents, stderr); err != nil {
		return fmt.Errorf("deploying agent rules: %w", err)
	}

	// Deploy or merge AGENTS.md
	agentRules := filepath.Join(assetsDir, "AGENTS.md")
	if _, err := os.Stat(agentRules); err == nil {
		content, err := os.ReadFile(agentRules)
		if err != nil {
			return fmt.Errorf("reading AGENTS.md asset: %w", err)
		}
		targetPath := filepath.Join(targetDir, "AGENTS.md")
		if err := applyAgentsBlock(targetPath, content); err != nil {
			return fmt.Errorf("applying AGENTS.md: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking asset AGENTS.md: %w", err)
	}

	return nil
}

func deployAgentDocs(srcDir, dstDir string, overwriteCustomisable bool, stderr io.Writer) error {
	info, err := os.Stat(srcDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking source directory %s: %w", srcDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source path is not a directory: %s", srcDir)
	}

	return filepath.WalkDir(srcDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Name() == ".gitkeep" {
			return nil
		}

		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(dstDir, rel)

		if entry.IsDir() {
			return os.MkdirAll(targetPath, 0755)
		}

		overwrite := overwriteCustomisable || !isCustomisableAgentDoc(rel)
		return copyFileWithWriter(path, targetPath, overwrite, stderr)
	})
}

// managedDeployArtifactEntries lists the deploy artifact paths flowforge
// manages on every machine, pinned by the deploy-artifact-localization
// design (d-artifact-localization): the per-host agent directories, the pi
// extension directory, the skills directory, the per-machine .flowforge/
// state and grant artifacts, the verify run logs and breaker state, and the
// .flowforge/config.yaml single-file entry. The config entry stays
// single-file on purpose: the rest of .flowforge/ (e.g. subagents/ custom
// sources) stays committable.
var managedDeployArtifactEntries = []string{
	".flowforge/agent-model-state.json",
	".flowforge/model-set.active",
	".flowforge/test-author-grants/",
	".flowforge/verify-logs/",
	".flowforge/verify-state.json",
	".claude/agents/",
	".opencode/agent/",
	".codex/agents/",
	".pi/agents/",
	".pi/extensions/",
	".agents/",
	".flowforge/config.yaml",
}

// gitignoreBlockMarker labels the block ensureDeployArtifactGitignore
// appends so the managed entries stay identifiable as flowforge-owned.
const gitignoreBlockMarker = "# flowforge: managed deploy artifacts (per-machine)"

func missingDeployArtifactGitignoreEntries(projectRoot string) ([]string, error) {
	gitignorePath := filepath.Join(projectRoot, ".gitignore")
	data, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("reading .gitignore: %w", err)
	}
	content := string(data)
	present := make(map[string]bool)
	for _, line := range strings.Split(content, "\n") {
		present[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, entry := range managedDeployArtifactEntries {
		if !present[entry] {
			missing = append(missing, entry)
		}
	}
	return missing, nil
}

// ensureDeployArtifactGitignore appends the managed deploy artifact
// entries to the project root .gitignore, creating the file when absent.
// The append is idempotent: an entry already present as a line (any
// surrounding whitespace) counts as satisfied and is never rewritten, and
// user content is preserved verbatim.
func ensureDeployArtifactGitignore(projectRoot string) error {
	gitignorePath := filepath.Join(projectRoot, ".gitignore")
	data, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading .gitignore: %w", err)
	}
	content := string(data)

	lines := strings.Split(content, "\n")
	present := make(map[string]bool)
	blockLine := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		present[trimmed] = true
		if blockLine < 0 && trimmed == gitignoreBlockMarker {
			blockLine = i
		}
	}
	var missing []string
	for _, entry := range managedDeployArtifactEntries {
		if !present[entry] {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	// When the managed block header already exists, insert the missing
	// entries inside that block instead of appending a second header at the
	// end of the file: user rules written after the block would otherwise
	// split the flowforge-owned entries apart.
	if blockLine >= 0 {
		inserted := make([]string, 0, len(lines)+len(missing))
		inserted = append(inserted, lines[:blockLine+1]...)
		inserted = append(inserted, missing...)
		inserted = append(inserted, lines[blockLine+1:]...)
		if err := os.WriteFile(gitignorePath, []byte(strings.Join(inserted, "\n")), 0o644); err != nil {
			return fmt.Errorf("writing .gitignore: %w", err)
		}
		return nil
	}

	var block strings.Builder
	if content != "" {
		block.WriteString(content)
		if !strings.HasSuffix(content, "\n") {
			block.WriteString("\n")
		}
	}
	block.WriteString(gitignoreBlockMarker + "\n")
	for _, entry := range missing {
		block.WriteString(entry + "\n")
	}
	if err := os.WriteFile(gitignorePath, []byte(block.String()), 0o644); err != nil {
		return fmt.Errorf("writing .gitignore: %w", err)
	}
	return nil
}

// reportTrackedDeployArtifacts checks each managed deploy artifact path
// against the local git index via `git ls-files --error-unmatch` (a
// read-only local query; exit 0 = tracked, non-zero = not tracked) and,
// for tracked paths, writes copy-paste ready `git rm --cached -r <path>`
// guidance plus a one-line reason to w. The git index is never modified;
// environments without a git binary or outside a repository are skipped
// silently.
func reportTrackedDeployArtifacts(w io.Writer, projectRoot string) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return
	}
	var tracked []string
	for _, entry := range managedDeployArtifactEntries {
		cmd := exec.Command(gitPath, "ls-files", "--error-unmatch", "--", entry)
		cmd.Dir = projectRoot
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if err := cmd.Run(); err == nil {
			tracked = append(tracked, entry)
		}
	}
	if len(tracked) == 0 {
		return
	}
	fmt.Fprintln(w, "warning: some flowforge deploy artifacts are tracked by git, but deploy artifacts are per-machine files and should not travel via git")
	fmt.Fprintln(w, "untrack each path (the working-tree copies are kept) with:")
	for _, entry := range tracked {
		fmt.Fprintf(w, "  git rm --cached -r %s\n", entry)
	}
}

func renderAgentsBlock(existing []byte, exists bool, newBlock []byte) []byte {
	const startMarker = "<!-- FLOWFORGE:START -->"
	const endMarker = "<!-- FLOWFORGE:END -->"

	blockStr := strings.TrimSpace(string(newBlock))
	wrappedBlock := fmt.Sprintf("%s\n%s\n%s", startMarker, blockStr, endMarker)

	if !exists {
		return []byte(wrappedBlock + "\n")
	}

	content := string(existing)
	firstStart := strings.Index(content, startMarker)
	lastEnd := strings.LastIndex(content, endMarker)

	if firstStart != -1 && lastEnd != -1 && lastEnd >= firstStart {
		// Replace the FLOWFORGE block spanning from the first start marker
		// to the last end marker, preserving the user content before and
		// after it. Non-empty segments are joined by a blank line; a file
		// that ends with the block keeps a single trailing newline.
		before := strings.TrimRight(content[:firstStart], "\n")
		after := strings.TrimLeft(content[lastEnd+len(endMarker):], "\n")

		var updated strings.Builder
		if before != "" {
			updated.WriteString(before)
			updated.WriteString("\n\n")
		}
		updated.WriteString(wrappedBlock)
		if after != "" {
			updated.WriteString("\n\n")
			updated.WriteString(after)
		} else {
			updated.WriteString("\n")
		}
		return []byte(updated.String())
	}

	// Append block to end of file
	separator := "\n\n"
	if strings.HasSuffix(content, "\n\n") {
		separator = ""
	} else if strings.HasSuffix(content, "\n") {
		separator = "\n"
	}
	return []byte(content + separator + wrappedBlock + "\n")
}

func agentsBlockStatus(targetPath string, newBlock []byte) (string, error) {
	existing, err := os.ReadFile(targetPath)
	if os.IsNotExist(err) {
		return "missing", nil
	}
	if err != nil {
		return "", err
	}
	rendered := renderAgentsBlock(existing, true, newBlock)
	if bytes.Equal(existing, rendered) {
		return "current", nil
	}
	return "drifted", nil
}

func applyAgentsBlock(targetPath string, newBlock []byte) error {
	existing, err := os.ReadFile(targetPath)
	exists := true
	if os.IsNotExist(err) {
		exists = false
	} else if err != nil {
		return err
	}
	return os.WriteFile(targetPath, renderAgentsBlock(existing, exists, newBlock), 0644)
}

func locateAssetsDir() (string, func(), error) {
	noop := func() {}

	// Try embedded assets first (standalone binary)
	if dir, err := extractEmbeddedAssets(); err == nil {
		return dir, func() { os.RemoveAll(dir) }, nil
	}

	// Fallback: filesystem-based lookup (development)
	var candidates []string

	if executable, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(executable)
		candidates = append(candidates,
			filepath.Join(exeDir, "assets"),
			filepath.Join(exeDir, "..", "assets"),
		)
	}

	if _, file, _, ok := runtime.Caller(0); ok {
		repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
		candidates = append(candidates, filepath.Join(repoRoot, "assets"))
	}

	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "assets"))
	}

	for _, candidate := range candidates {
		if isAssetsDir(candidate) {
			return candidate, noop, nil
		}
	}

	return "", noop, fmt.Errorf("flowforge assets not found; expected assets next to the executable or in the source checkout")
}

func extractEmbeddedAssets() (string, error) {
	tmpDir, err := os.MkdirTemp(".tmp", "flowforge-assets-")
	if err != nil {
		tmpDir, err = os.MkdirTemp("", "flowforge-assets-")
		if err != nil {
			return "", fmt.Errorf("creating temp dir for embedded assets: %w", err)
		}
	}

	if err := fs.WalkDir(embeddedAssets, "assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel("assets", path)
		if err != nil {
			return err
		}

		targetPath := filepath.Join(tmpDir, rel)

		if d.IsDir() {
			return os.MkdirAll(targetPath, 0755)
		}

		data, err := fs.ReadFile(embeddedAssets, path)
		if err != nil {
			return fmt.Errorf("reading embedded file %s: %w", path, err)
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return fmt.Errorf("creating directory for %s: %w", targetPath, err)
		}

		if err := os.WriteFile(targetPath, data, 0644); err != nil {
			return fmt.Errorf("writing %s: %w", targetPath, err)
		}

		return nil
	}); err != nil {
		os.RemoveAll(tmpDir)
		return "", fmt.Errorf("extracting embedded assets: %w", err)
	}

	return tmpDir, nil
}

func isAssetsDir(path string) bool {
	info, err := os.Stat(filepath.Join(path, "skills"))
	if err != nil || !info.IsDir() {
		return false
	}
	return true
}

func isProjectDirectory(dir string) bool {
	indicators := []string{
		".agents/skills",
		"docs/agents",
		"AGENTS.md",
		".flowforge",
	}
	for _, ind := range indicators {
		if _, err := os.Stat(filepath.Join(dir, ind)); err == nil {
			return true
		}
	}
	return false
}

// findRemovedSkillDirs lists target .agents/skills/ subdirectories whose
// name is in the managed flowforge-* namespace but no longer exists in the
// source skills directory.
func findRemovedSkillDirs(sourceSkillsDir, targetSkillsDir string) ([]string, error) {
	entries, err := os.ReadDir(targetSkillsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading target skills dir %s: %w", targetSkillsDir, err)
	}
	var removed []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Only touch the managed flowforge-* namespace; preserve everything
		// else (e.g. _shared, user-created non-flowforge-* skill dirs).
		if !strings.HasPrefix(name, "flowforge-") {
			continue
		}
		// Preserve dirs that still ship in source.
		if _, statErr := os.Stat(filepath.Join(sourceSkillsDir, name)); statErr == nil {
			continue
		} else if !os.IsNotExist(statErr) {
			return nil, fmt.Errorf("checking source skill dir %s: %w", filepath.Join(sourceSkillsDir, name), statErr)
		}
		removed = append(removed, filepath.Join(targetSkillsDir, name))
	}
	return removed, nil
}

// cleanupRemovedSkillDirs deletes target .agents/skills/ subdirectories whose
// name is in the managed flowforge-* namespace but no longer exists in the
// source skills directory. Source-shipped dirs (e.g. _shared) and user-created
// non-flowforge-* dirs are preserved. Idempotent: when there is nothing to
// delete (e.g. target already cleaned, or target skills dir does not exist),
// the call is a no-op.
func cleanupRemovedSkillDirs(sourceSkillsDir, targetSkillsDir string) error {
	removed, err := findRemovedSkillDirs(sourceSkillsDir, targetSkillsDir)
	if err != nil {
		return err
	}
	for _, targetPath := range removed {
		if err := os.RemoveAll(targetPath); err != nil {
			return fmt.Errorf("removing stale skill dir %s: %w", targetPath, err)
		}
	}
	return nil
}

func copyDir(srcDir, dstDir string, overwrite bool) error {
	return copyDirWithWriter(srcDir, dstDir, overwrite, os.Stderr)
}

func copyDirWithWriter(srcDir, dstDir string, overwrite bool, stderr io.Writer) error {
	info, err := os.Stat(srcDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking source directory %s: %w", srcDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source path is not a directory: %s", srcDir)
	}

	return filepath.WalkDir(srcDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Name() == ".gitkeep" {
			return nil
		}

		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(dstDir, rel)

		if entry.IsDir() {
			return os.MkdirAll(targetPath, 0755)
		}

		return copyFileWithWriter(path, targetPath, overwrite, stderr)
	})
}

func copyFile(srcPath, dstPath string, overwrite bool) error {
	return copyFileWithWriter(srcPath, dstPath, overwrite, os.Stderr)
}

func copyFileWithWriter(srcPath, dstPath string, overwrite bool, stderr io.Writer) error {
	if stderr == nil {
		stderr = os.Stderr
	}
	if !overwrite {
		if existing, err := os.ReadFile(dstPath); err == nil {
			source, readErr := os.ReadFile(srcPath)
			if readErr != nil {
				return fmt.Errorf("reading source file %s: %w", srcPath, readErr)
			}
			if !bytes.Equal(existing, source) {
				fmt.Fprintf(stderr, "  info: project-customised %s (preserved)\n", dstPath)
			}
			return nil
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("checking target file %s: %w", dstPath, err)
		}
	}

	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("opening source file %s: %w", srcPath, err)
	}
	defer func() {
		if closeErr := src.Close(); closeErr != nil {
			fmt.Fprintf(stderr, "warning: closing source file %s: %v\n", srcPath, closeErr)
		}
	}()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return fmt.Errorf("creating target directory: %w", err)
	}

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("opening target file %s: %w", dstPath, err)
	}

	if _, err := io.Copy(dst, src); err != nil {
		if closeErr := dst.Close(); closeErr != nil {
			return fmt.Errorf("copying file %s: %w (closing target: %v)", dstPath, err, closeErr)
		}
		return fmt.Errorf("copying file %s: %w", dstPath, err)
	}

	if err := dst.Close(); err != nil {
		return fmt.Errorf("closing target file %s: %w", dstPath, err)
	}

	return nil
}
