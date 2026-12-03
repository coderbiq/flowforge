package verify

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// workspaceExemptPrefix is the repository-relative directory the verify engine
// itself writes to (raw logs, breaker state). It can never be part of a
// ticket's Write set and would otherwise make every run report a violation.
const workspaceExemptPrefix = ".flowforge/"

var (
	// constraintsHeadingRe matches the `## Constraints` heading that bounds the
	// only place a ticket may declare its Write set.
	constraintsHeadingRe = regexp.MustCompile(`(?mi)^##[ \t]+Constraints[ \t]*$`)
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
	// WriteSet is the ticket's parsed `Write set:` paths (empty when the
	// ticket declares none).
	WriteSet []string
	// OutOfWriteSet lists the dirty files that are neither inside the Write set
	// nor exempt, sorted ascending.
	OutOfWriteSet []string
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
func normalizeWriteSetPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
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
func InspectWorkspace(projectRoot, ticketPath string) WorkspaceStatus {
	status := WorkspaceStatus{
		DirtyFiles:    []string{},
		WriteSet:      []string{},
		OutOfWriteSet: []string{},
	}
	if !isGitWorkTree(projectRoot) {
		return status
	}
	status.InGitRepo = true
	if head, err := gitOutput(projectRoot, "rev-parse", "--short", "HEAD"); err == nil {
		status.HeadSHA = strings.TrimSpace(head)
	}

	raw, err := gitOutput(projectRoot, "status", "--porcelain", "-z", "-uall")
	if err != nil {
		return status
	}
	status.DirtyFiles = parsePorcelainZ(raw)

	content, err := os.ReadFile(ticketPath)
	if err != nil {
		return status
	}
	status.WriteSet = ParseWriteSet(string(content))
	if len(status.WriteSet) == 0 {
		return status
	}

	exempt := writeSetExemptions(projectRoot, ticketPath)
	for _, file := range status.DirtyFiles {
		if isExemptFromWriteSet(file, exempt) {
			continue
		}
		if matchWriteSetPattern(file, status.WriteSet) {
			continue
		}
		status.OutOfWriteSet = append(status.OutOfWriteSet, file)
	}
	sort.Strings(status.OutOfWriteSet)
	return status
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

// writeSetExemptions lists the repository-relative paths the Write set check
// never reports: the verify engine's own state, the ticket file and the whole
// proposal directory the ticket belongs to (implementers and reviewers rewrite
// the journal and sibling ticket records there).
func writeSetExemptions(projectRoot, ticketPath string) []string {
	exemptions := []string{workspaceExemptPrefix}

	rel, err := filepath.Rel(projectRoot, ticketPath)
	if err != nil {
		return exemptions
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || strings.HasPrefix(rel, "../") {
		return exemptions
	}
	exemptions = append(exemptions, rel)

	dir := path.Dir(rel)
	if path.Base(dir) == "issues" {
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
// path: an exact path, a directory (`dir/` or `dir`) containing it, or a glob
// such as `internal/other/*.go`.
func matchWriteSetPattern(file string, writeSet []string) bool {
	file = strings.TrimPrefix(strings.ReplaceAll(file, "\\", "/"), "./")
	for _, pattern := range writeSet {
		if file == pattern {
			return true
		}
		dir := strings.TrimSuffix(pattern, "/")
		if dir != "" && strings.HasPrefix(file, dir+"/") {
			return true
		}
		if strings.ContainsAny(pattern, "*?[") {
			if matched, err := filepath.Match(pattern, file); err == nil && matched {
				return true
			}
		}
	}
	return false
}
