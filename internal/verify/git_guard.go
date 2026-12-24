package verify

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// workspaceExemptPrefix is the repository-relative directory the verify engine
// itself writes to (raw logs, breaker state). It can never be part of a
// ticket's Write set and would otherwise make every run report a violation.
const workspaceExemptPrefix = ".flowforge/"

var (
	// constraintsHeadingRe matches the `## Constraints` heading that bounds the
	// only place a ticket may declare its Write set (CRLF-safe).
	constraintsHeadingRe = regexp.MustCompile(`(?mi)^##[ \t]+Constraints[ \t]*\r?$`)
	// writeSetLineRe matches one `- Write set: <value>` bullet and captures the
	// value verbatim; a real ticket sometimes repeats the line (one per
	// synchronized directory), so every occurrence inside the section counts.
	writeSetLineRe = regexp.MustCompile(`(?mi)^[ \t]*-[ \t]*Write[ \t]+set[ \t]*:[ \t]*(.+)$`)
	// writeSetAnnotations marks the first character of a trailing human comment
	// (`（...）`, `(...)`, or a sentence terminator) that ends the path list.
	writeSetAnnotations = "。（("
)

// WorkspaceStatus is the deterministic snapshot of one Git working tree taken
// at a fixed point, plus its comparison against a ticket's Write set.
type WorkspaceStatus struct {
	// InGitRepo reports whether the inspected directory is inside a Git work
	// tree; every other field is meaningless when it is false.
	InGitRepo bool
	// HeadSHA is the short commit hash of HEAD ("" in a repository without
	// commits yet).
	HeadSHA string
	// DirtyFiles lists every changed, staged, renamed, copied and untracked
	// file, with rename/copy source and target paths kept as separate entries.
	DirtyFiles []string
	// UncommittedFiles lists working-tree dirty files from `git status` alone,
	// normalized to projectRoot coordinates, excluding exemptions and AdditionalExempt.
	UncommittedFiles []string
	// WriteSet is the ticket's parsed `Write set:` / `write_set` paths.
	WriteSet []string
	// ProtectedTests is the ticket's `protected_tests` deny patterns.
	ProtectedTests []string
	// OutOfWriteSet lists dirty/committed files outside WriteSet (excluding exemptions).
	OutOfWriteSet []string
	// ProtectedViolations lists dirty/committed files matching ProtectedTests.
	ProtectedViolations []string
}

// GuardRules specifies v6 write-boundary rules evaluated across both dirty
// working-tree files and (when BaseSHA is set) committed diff BaseSHA..HEAD.
type GuardRules struct {
	WriteSet                []string
	ProtectedTests          []string
	BaseSHA                 string
	AdditionalExempt        []string
	TargetRepoRoot          string // optional: actual Git repo root when different from projectRoot (e.g. nested subrepo/worktree)
	TargetRelPrefix         string // optional: slash-terminated prefix from projectRoot to TargetRepoRoot (e.g. "worktrees/svc/feat/")
	RequireCleanWorkingTree bool   // reserved signal for callers checking UncommittedFiles
}

// ParseWriteSet extracts the paths declared by a ticket's `## Constraints`
// section. It accepts the shapes real tickets use: one or more `- Write set:`
// bullets under `## Constraints`, backtick-quoted paths separated by `,`/`、`/
// `;`/`；`, bare (unquoted) comma/semicolon lists, simple brace expansions such
// as `dir/{a.go,b.go}`, and trailing Chinese/English parenthetical comments,
// which are ignored outside backticks. A ticket without a `Write set:` line
// yields nil.
func ParseWriteSet(ticketContent string) []string {
	section, ok := constraintsSection(ticketContent)
	if !ok {
		return nil
	}

	var paths []string
	for _, match := range writeSetLineRe.FindAllStringSubmatch(section, -1) {
		paths = append(paths, parseWriteSetValue(match[1])...)
	}
	if len(paths) == 0 {
		return nil
	}
	return paths
}

// constraintsSection returns the body of the first `## Constraints` section,
// bounded by the next level-2 heading.
func constraintsSection(content string) (string, bool) {
	loc := constraintsHeadingRe.FindStringIndex(content)
	if loc == nil {
		return "", false
	}
	rest := content[loc[1]:]
	if end := anyHeadingRe.FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	return rest, true
}

// parseWriteSetValue turns one `Write set:` value into normalized paths.
func parseWriteSetValue(raw string) []string {
	raw = truncateWriteSetAnnotations(strings.TrimRight(raw, "\r\n"))

	entries := quotedWriteSetPaths(raw)
	if len(entries) == 0 {
		entries = splitWriteSetList(raw)
	}

	var paths []string
	for _, entry := range entries {
		for _, expanded := range expandBraces(entry) {
			if normalized := normalizeWriteSetPath(expanded); normalized != "" {
				paths = append(paths, normalized)
			}
		}
	}
	return paths
}

// splitWriteSetList splits a bare (unquoted) list on `,`/`、`/`;`/`；` while
// keeping separators inside a brace expression, so `dir/{a.go,b.go}, b.go`
// reaches `expandBraces` whole and unfolds there.
func splitWriteSetList(value string) []string {
	var (
		entries []string
		current strings.Builder
		depth   int
	)
	for _, r := range value {
		switch r {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ',', '、', ';', '；':
			if depth == 0 {
				entries = append(entries, current.String())
				current.Reset()
				continue
			}
		}
		current.WriteRune(r)
	}
	return append(entries, current.String())
}

// truncateWriteSetAnnotations drops a trailing human comment, but only when the
// marker sits outside backticks: a path may legitimately contain parentheses,
// while `（外加同步目录）` or `。不新增依赖` never belong to one.
func truncateWriteSetAnnotations(value string) string {
	inBacktick := false
	for i, r := range value {
		if r == '`' {
			inBacktick = !inBacktick
			continue
		}
		if !inBacktick && strings.ContainsRune(writeSetAnnotations, r) {
			return value[:i]
		}
	}
	return value
}

// quotedWriteSetPaths returns the contents of every backtick-quoted span, so
// separators and comments outside the quotes cannot split or extend a path.
func quotedWriteSetPaths(value string) []string {
	var paths []string
	parts := strings.Split(value, "`")
	for i := 1; i < len(parts); i += 2 {
		if quoted := strings.TrimSpace(parts[i]); quoted != "" {
			paths = append(paths, quoted)
		}
	}
	return paths
}

// expandBraces expands a simple brace expression (`dir/{a.go,b.go}`) into its
// alternatives, recursively and left to right; a value without braces is
// returned unchanged.
func expandBraces(value string) []string {
	open := strings.Index(value, "{")
	if open < 0 {
		return []string{value}
	}
	closing := strings.Index(value[open:], "}")
	if closing < 0 {
		return []string{value}
	}
	closing += open

	prefix := value[:open]
	suffix := value[closing+1:]
	var expanded []string
	for _, alternative := range strings.Split(value[open+1:closing], ",") {
		expanded = append(expanded, expandBraces(prefix+strings.TrimSpace(alternative)+suffix)...)
	}
	return expanded
}

// normalizeWriteSetPath renders a declared path in the same shape Git reports
// working-tree paths: slash separated, without a leading `./`, and with a
// meaningful trailing `/` preserved so a directory entry stays a directory.
//
// Only a *declared* path is platform-normalized: on Windows a ticket author may
// write `internal\foo.go` for a directory separator, so the `\` → `/` fold
// belongs there. On Unix `\` is an ordinary filename character and the raw
// value is kept (verify-writeset-guard-design revision 3).
func normalizeWriteSetPath(value string) string {
	value = strings.TrimSpace(value)
	if runtime.GOOS == "windows" {
		value = strings.ReplaceAll(value, "\\", "/")
	}
	if value == "" {
		return ""
	}
	for strings.HasPrefix(value, "./") {
		value = value[2:]
	}
	value = strings.TrimPrefix(value, "/")
	if value == "" || value == "." {
		return ""
	}
	return value
}

// InspectWorkspace snapshots projectRoot with `git status --porcelain -z -uall`
// (`-z` avoids path escaping, `-uall` keeps untracked directories from folding
// into one entry) and compares every dirty path against the ticket's Write set.
//
// `.flowforge/`, the ticket itself and the ticket's own proposal directory are
// exempt because running `flowforge verify` legitimately touches them. A
// non-Git directory and a ticket without a `Write set:` both report an empty
// OutOfWriteSet, so nothing that worked before starts failing now.
//
// Only a complete snapshot is fit for acceptance: once projectRoot is known to
// be a Git work tree, a failed `git status`, HEAD read or ticket read returns an
// error instead of an empty DirtyFiles/OutOfWriteSet list, because an unknown
// tree must never look like a clean one (verify-writeset-guard-design rev 3).
func InspectWorkspace(projectRoot, ticketPath string) (WorkspaceStatus, error) {
	return InspectWorkspaceWithRules(projectRoot, ticketPath, GuardRules{})
}

// InspectWorkspaceWithRules snapshots dirty working-tree files and, when
// rules.BaseSHA is non-empty, unions them with files changed in BaseSHA..HEAD,
// then validates the union against write_set and protected_tests.
func InspectWorkspaceWithRules(projectRoot, ticketPath string, rules GuardRules) (WorkspaceStatus, error) {
	status := WorkspaceStatus{
		DirtyFiles:          []string{},
		UncommittedFiles:    []string{},
		WriteSet:            []string{},
		ProtectedTests:      []string{},
		OutOfWriteSet:       []string{},
		ProtectedViolations: []string{},
	}
	inspectDir := projectRoot
	if rules.TargetRepoRoot != "" {
		inspectDir = rules.TargetRepoRoot
	}
	inGitRepo, err := probeGitWorkTree(inspectDir)
	if err != nil {
		return WorkspaceStatus{}, err
	}
	if !inGitRepo {
		return status, nil
	}
	status.InGitRepo = true

	head, err := headCommit(inspectDir)
	if err != nil {
		return WorkspaceStatus{}, err
	}
	status.HeadSHA = head

	gitTopLevel, err := gitTopLevelDir(inspectDir)
	if err != nil {
		return WorkspaceStatus{}, err
	}

	relPrefix := rules.TargetRelPrefix
	if rules.TargetRepoRoot != "" && relPrefix == "" {
		relPrefix = relativeDirPrefix(projectRoot, gitTopLevel)
	}
	if relPrefix != "" {
		relPrefix = strings.TrimSuffix(filepath.ToSlash(relPrefix), "/") + "/"
	}

	raw, err := gitOutput(inspectDir, "status", "--porcelain", "-z", "-uall")
	if err != nil {
		return WorkspaceStatus{}, fmt.Errorf("verify: inspecting workspace: git status --porcelain -z -uall: %w", err)
	}
	seen := map[string]bool{}
	var statusFiles []string
	for _, f := range parsePorcelainZ(raw) {
		if f == "" {
			continue
		}
		norm := relPrefix + f
		if !seen[norm] {
			seen[norm] = true
			status.DirtyFiles = append(status.DirtyFiles, norm)
			statusFiles = append(statusFiles, norm)
		}
	}

	if rules.BaseSHA != "" {
		diffRaw, err := gitOutput(inspectDir, "diff", "--name-only", "-z", rules.BaseSHA+"..HEAD")
		if err != nil {
			return WorkspaceStatus{}, fmt.Errorf("verify: inspecting workspace: git diff --name-only -z %s..HEAD: %w", rules.BaseSHA, err)
		}
		for _, f := range strings.Split(diffRaw, "\x00") {
			if f == "" {
				continue
			}
			norm := relPrefix + f
			if !seen[norm] {
				seen[norm] = true
				status.DirtyFiles = append(status.DirtyFiles, norm)
			}
		}
	}

	if len(rules.WriteSet) > 0 {
		status.WriteSet = append([]string(nil), rules.WriteSet...)
	} else if ticketPath != "" {
		content, err := os.ReadFile(ticketPath)
		if err != nil {
			return WorkspaceStatus{}, fmt.Errorf("verify: inspecting workspace: reading ticket %s: %w", ticketPath, err)
		}
		status.WriteSet = ParseWriteSet(string(content))
	}
	if len(rules.ProtectedTests) > 0 {
		status.ProtectedTests = append([]string(nil), rules.ProtectedTests...)
	}

	projectPrefix := ""
	if relPrefix == "" {
		projectPrefix = relativeDirPrefix(gitTopLevel, projectRoot)
	}
	exempt := writeSetExemptions(gitTopLevel, projectPrefix, ticketPath)
	if relPrefix != "" {
		exempt = append(exempt, relPrefix+workspaceExemptPrefix)
	}
	for _, extra := range rules.AdditionalExempt {
		if norm := normalizeWriteSetPath(extra); norm != "" {
			exempt = append(exempt, norm)
		}
	}
	effectiveWriteSet := scopedWriteSet(status.WriteSet, projectPrefix)
	effectiveProtected := scopedWriteSet(status.ProtectedTests, projectPrefix)

	for _, file := range statusFiles {
		if !isExemptFromWriteSet(file, exempt) {
			status.UncommittedFiles = append(status.UncommittedFiles, file)
		}
	}
	sort.Strings(status.UncommittedFiles)

	for _, file := range status.DirtyFiles {
		// ProtectedTests ALWAYS wins as a deny rule (even when inside write_set).
		if len(effectiveProtected) > 0 && matchWriteSetPattern(file, effectiveProtected) {
			status.ProtectedViolations = append(status.ProtectedViolations, file)
		}
		if len(effectiveWriteSet) == 0 {
			continue
		}
		if isExemptFromWriteSet(file, exempt) {
			continue
		}
		if matchWriteSetPattern(file, effectiveWriteSet) {
			continue
		}
		status.OutOfWriteSet = append(status.OutOfWriteSet, file)
	}
	sort.Strings(status.OutOfWriteSet)
	sort.Strings(status.ProtectedViolations)
	return status, nil
}

// probeGitWorkTree reports whether dir is inside a Git work tree. isGitWorkTree
// answers the common case; when it says no, the identity probe is re-read with a
// pinned locale so that a single transient failure still yields the truth: a
// retry that answers `true` confirms the work tree, a retry that answers
// `false` confirms a workspace that is not a work tree, a retry that answers
// `fatal: not a git repository` confirms a legitimate non-Git workspace, and any
// other answer or probe failure is reported instead of being swallowed by the
// bool. Only those three answers are evidence about the directory; an empty or
// unrecognized successful answer says nothing and must never be read as a
// confirmed non-Git workspace that would let the write-set guard off the hook.
func probeGitWorkTree(dir string) (bool, error) {
	if isGitWorkTree(dir) {
		return true, nil
	}
	out, err := gitIdentityProbe(dir)
	if err == nil {
		answer := strings.TrimSpace(out)
		switch answer {
		case "true":
			return true, nil
		case "false":
			return false, nil
		default:
			return false, fmt.Errorf("verify: inspecting workspace: git rev-parse --is-inside-work-tree: unrecognized identity answer %q", answer)
		}
	}
	if outsideAnyRepository(err) {
		return false, nil
	}
	return false, fmt.Errorf("verify: inspecting workspace: git rev-parse --is-inside-work-tree: %w", err)
}

// gitIdentityProbe re-reads the Git identity of dir with a pinned locale so the
// caller reads Git's canonical English fatal message even in a localized
// environment, and returns the probe's answer so a successful retry cannot be
// mistaken for the first probe's bare `false`.
func gitIdentityProbe(dir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// outsideAnyRepository reports whether the failed identity probe only states
// that dir is not inside a Git work tree: Git answers `fatal: not a git
// repository ...`. Every other probe failure is an anomaly the caller must see,
// including a missing git executable: a Git program that could not run at all
// says nothing about the directory, so it can never confirm a non-Git workspace
// that would let `--check` off the hook.
func outsideAnyRepository(probeErr error) bool {
	var exitErr *exec.ExitError
	if !errors.As(probeErr, &exitErr) {
		return false
	}
	message := strings.ToLower(string(exitErr.Stderr))
	return strings.Contains(message, "not a git repository") || strings.Contains(message, "not a git work tree")
}

// headCommit returns the short HEAD hash, or "" for a repository that has no
// commit yet. Any other failure — including an empty stdout answer or a corrupt
// loose branch ref — is returned instead of being folded into "": a silent
// empty HEAD would lose the fixed point the run must record.
func headCommit(projectRoot string) (string, error) {
	out, err := gitOutput(projectRoot, "rev-parse", "--short", "HEAD")
	if err == nil {
		sha := strings.TrimSpace(out)
		if sha == "" {
			return "", fmt.Errorf("verify: inspecting workspace: git rev-parse --short HEAD returned empty output")
		}
		return sha, nil
	}
	if hasUnbornHead(projectRoot) {
		return "", nil
	}
	return "", fmt.Errorf("verify: inspecting workspace: git rev-parse --short HEAD: %w", err)
}

// hasUnbornHead reports whether HEAD symbolically points at a branch with no
// commit yet: `rev-parse --verify HEAD` fails while `symbolic-ref HEAD` resolves
// to a ref name that does NOT already exist as a corrupt loose ref file on
// disk. Anything else (including a corrupted loose ref) stays an error.
func hasUnbornHead(projectRoot string) bool {
	if _, err := gitOutput(projectRoot, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		return false
	}
	refOut, err := gitOutput(projectRoot, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return false
	}
	ref := strings.TrimSpace(refOut)
	if ref == "" {
		return false
	}
	// If the target loose ref file already exists on disk while HEAD failed to
	// resolve, the ref is corrupt rather than genuinely unborn.
	refPathOut, err := gitOutput(projectRoot, "rev-parse", "--git-path", ref)
	if err != nil {
		return false
	}
	refPath := strings.TrimSpace(refPathOut)
	if refPath != "" {
		if !filepath.IsAbs(refPath) {
			refPath = filepath.Join(projectRoot, refPath)
		}
		if _, statErr := os.Stat(refPath); statErr == nil {
			return false
		}
	}
	return true
}

func gitTopLevelDir(projectRoot string) (string, error) {
	out, err := gitOutput(projectRoot, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("verify: inspecting workspace: git rev-parse --show-toplevel: %w", err)
	}
	top := strings.TrimSpace(out)
	if top == "" {
		return "", fmt.Errorf("verify: inspecting workspace: git rev-parse --show-toplevel returned empty output")
	}
	return evalSymlinksFallback(top), nil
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

// relativeDirPrefix returns the `/`-terminated relative prefix from gitTopLevel
// to projectRoot ("" when both are the same directory).
func relativeDirPrefix(gitTopLevel, projectRoot string) string {
	rel, err := filepath.Rel(evalSymlinksFallback(gitTopLevel), evalSymlinksFallback(projectRoot))
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" || strings.HasPrefix(rel, "../") {
		return ""
	}
	return strings.TrimSuffix(rel, "/") + "/"
}

// scopedWriteSet expands project-relative Write set entries with projectPrefix
// when the FlowForge project lives in a subdirectory of a parent Git repo,
// keeping original patterns too in case a ticket already used repo-root paths.
func scopedWriteSet(writeSet []string, projectPrefix string) []string {
	if projectPrefix == "" {
		return writeSet
	}
	scoped := make([]string, 0, len(writeSet)*2)
	for _, entry := range writeSet {
		scoped = append(scoped, entry)
		if !strings.HasPrefix(entry, projectPrefix) {
			scoped = append(scoped, projectPrefix+entry)
		}
	}
	return scoped
}

// parsePorcelainZ turns `git status --porcelain -z` output into the list of
// affected paths. In `-z` mode a rename or copy record carries the target path
// first and the source path as the next NUL-terminated field, so both must be
// consumed or every following entry would be read at the wrong offset.
func parsePorcelainZ(raw string) []string {
	fields := strings.Split(raw, "\x00")
	files := make([]string, 0, len(fields))
	seen := map[string]bool{}
	add := func(file string) {
		if file == "" || seen[file] {
			return
		}
		seen[file] = true
		files = append(files, file)
	}

	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) < 4 {
			// "XY p": two status letters, one space and at least one path rune.
			continue
		}
		x, y := entry[0], entry[1]
		add(entry[3:])
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			if i+1 < len(fields) {
				i++
				add(fields[i])
			}
		}
	}
	return files
}

// writeSetExemptions lists the Git-root-relative paths the Write set check
// never reports: the verify engine's own state, the ticket file and the whole
// proposal directory the ticket belongs to (implementers and reviewers rewrite
// the journal and sibling ticket records there). Symlinks are resolved on both
// endpoints so macOS aliases (`/tmp` vs `/private/tmp`) never drop exemptions.
func writeSetExemptions(gitTopLevel, projectPrefix, ticketPath string) []string {
	exemptions := []string{projectPrefix + workspaceExemptPrefix}
	if projectPrefix != "" {
		exemptions = append(exemptions, workspaceExemptPrefix)
	}

	if ticketPath == "" {
		return exemptions
	}
	rel, err := filepath.Rel(evalSymlinksFallback(gitTopLevel), evalSymlinksFallback(ticketPath))
	if err != nil {
		return exemptions
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || strings.HasPrefix(rel, "../") {
		return exemptions
	}
	exemptions = append(exemptions, rel)

	dir := path.Dir(rel)
	if path.Base(dir) == "issues" || path.Base(dir) == "tickets" {
		dir = path.Dir(dir)
	}
	if dir != "." && dir != "/" && dir != "" {
		exemptions = append(exemptions, strings.TrimSuffix(dir, "/")+"/")
	}
	return exemptions
}

// isExemptFromWriteSet reports whether file matches an exemption entry, either
// exactly (the ticket) or as a directory prefix.
func isExemptFromWriteSet(file string, exemptions []string) bool {
	for _, exempt := range exemptions {
		if file == exempt {
			return true
		}
		if prefix := strings.TrimSuffix(exempt, "/"); prefix != "" && strings.HasPrefix(file, prefix+"/") {
			return true
		}
	}
	return false
}

// matchWriteSetPattern reports whether file is covered by any declared Write set
// path: an exact path, a directory (`dir/` or `dir`) containing it, or a Git
// `/`-separated glob such as `internal/other/*.go`.
func matchWriteSetPattern(file string, writeSet []string) bool {
	file = strings.TrimPrefix(file, "./")
	for _, pattern := range writeSet {
		pattern = strings.TrimPrefix(pattern, "./")
		if file == pattern {
			return true
		}
		if strings.HasSuffix(pattern, "/**") {
			base := strings.TrimSuffix(pattern, "/**")
			if base == "" || base == "." || file == base || strings.HasPrefix(file, base+"/") {
				return true
			}
		}
		if strings.Contains(pattern, "**") {
			if matchDoubleStar(pattern, file) {
				return true
			}
			continue
		}
		dir := strings.TrimSuffix(pattern, "/")
		if dir != "" && strings.HasPrefix(file, dir+"/") {
			return true
		}
		if strings.ContainsAny(pattern, "*?[") {
			if matched, err := path.Match(pattern, file); err == nil && matched {
				return true
			}
		}
	}
	return false
}

func matchDoubleStar(pattern, file string) bool {
	parts := strings.Split(pattern, "**")
	if len(parts) == 2 {
		prefix := parts[0]
		suffix := parts[1]
		if !strings.HasPrefix(file, prefix) {
			return false
		}
		rest := file[len(prefix):]
		if suffix == "" {
			return true
		}
		// Match suffix anywhere inside rest (including zero intervening segments).
		if strings.HasPrefix(suffix, "/") {
			trimmed := suffix[1:]
			if matched, _ := path.Match(trimmed, rest); matched {
				return true
			}
			for i := 0; i < len(rest); i++ {
				if rest[i] == '/' {
					if matched, _ := path.Match(trimmed, rest[i+1:]); matched {
						return true
					}
				}
			}
			return false
		}
		return strings.HasSuffix(rest, suffix)
	}
	return false
}
