package verify

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	// changesHeadingRe matches the `## Changes` heading that bounds every
	// write-back; nothing outside it is ever modified.
	changesHeadingRe = regexp.MustCompile(`(?mi)^##\s+Changes\s*$`)
	// anyHeadingRe matches the next level-2 heading, which terminates the
	// Changes block (so `## Constraints` and later sections stay untouched).
	anyHeadingRe = regexp.MustCompile(`(?mi)^##\s+`)
	// changeItemRe matches one Changes bullet and captures the checkbox span
	// (group 2) plus the leading Change number (group 4).
	changeItemRe = regexp.MustCompile(`^(\s*-\s+)\[([ xX])\](\s+)(\d+)`)
	// evidenceLineRe matches one quadruple line written by this package.
	evidenceLineRe = regexp.MustCompile(`^\s*-\s+(cmd|exit|output|artifact):\s*(.*)$`)
	// blockedEvidenceHeadingRe matches the trip section marker consumed by
	// `flowforge check` (`blocked-evidence-present`).
	blockedEvidenceHeadingRe = regexp.MustCompile(`(?mi)^##\s+Blocked evidence\s*$`)
)

// maxChangeRange bounds a single `1-N` range so a typo cannot expand into a
// pathological loop.
const maxChangeRange = 10000

// ParseChangeSpec parses a `--changes` specification and returns the requested
// Change numbers in ascending order without duplicates. Accepted forms:
// `1`, `1,3`, `1-5`, `1-3,6`.
func ParseChangeSpec(spec string) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("verify: empty --changes specification")
	}

	seen := map[int]bool{}
	var numbers []int
	add := func(n int) {
		if seen[n] {
			return
		}
		seen[n] = true
		numbers = append(numbers, n)
	}

	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("verify: empty range in --changes specification %q", spec)
		}
		if idx := strings.Index(part, "-"); idx >= 0 {
			lo, err := parsePositiveChangeNumber(part[:idx])
			if err != nil {
				return nil, fmt.Errorf("verify: invalid --changes range %q: %w", part, err)
			}
			hi, err := parsePositiveChangeNumber(part[idx+1:])
			if err != nil {
				return nil, fmt.Errorf("verify: invalid --changes range %q: %w", part, err)
			}
			if hi < lo {
				return nil, fmt.Errorf("verify: descending --changes range %q", part)
			}
			if hi-lo > maxChangeRange {
				return nil, fmt.Errorf("verify: --changes range %q is too large", part)
			}
			for n := lo; n <= hi; n++ {
				add(n)
			}
			continue
		}
		n, err := parsePositiveChangeNumber(part)
		if err != nil {
			return nil, fmt.Errorf("verify: invalid --changes entry %q: %w", part, err)
		}
		add(n)
	}

	sort.Ints(numbers)
	return numbers, nil
}

func parsePositiveChangeNumber(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if n <= 0 {
		return 0, fmt.Errorf("change numbers start at 1, got %d", n)
	}
	return n, nil
}

// Evidence carries the four values written under each covered Change.
type Evidence struct {
	// Command is the exact command line that ran.
	Command string
	// ExitCode is the child exit status.
	ExitCode int
	// Output is the single-line safe summary.
	Output string
	// Artifact is the repository-relative delivered path.
	Artifact string
}

// WriteRequest describes one ticket evidence write-back.
type WriteRequest struct {
	// TicketPath is the ticket file to rewrite.
	TicketPath string
	// ProjectRoot resolves the repository-relative Artifact for existence
	// checks.
	ProjectRoot string
	// Numbers are the Change numbers to cover; every one must already exist
	// inside the `## Changes` section.
	Numbers []int
	// Evidence is the quadruple to write under each covered Change.
	Evidence Evidence
	// Check arms the checkbox flip (exit 0 + artifact present only).
	Check bool
}

// WriteEvidence writes the evidence quadruple under every requested Change and
// returns the Change numbers that were checked off.
//
// The write is all-or-nothing: every requested number must exist inside the
// `## Changes` block, and when `--check` is armed together with exit 0 the
// artifact must exist, otherwise the file is left byte-identical. Nothing
// outside the Changes block (notably `## Constraints` and later sections) is
// ever modified.
func WriteEvidence(req WriteRequest) ([]int, error) {
	body, err := os.ReadFile(req.TicketPath)
	if err != nil {
		return nil, fmt.Errorf("verify: reading ticket %s: %w", req.TicketPath, err)
	}
	content := string(body)
	lines := strings.Split(content, "\n")

	headings := locateChanges(lines)
	if !headings.found {
		return nil, fmt.Errorf("verify: ticket %s has no `## Changes` section", req.TicketPath)
	}

	present := changeNumbersIn(lines, headings.start, headings.end)
	var missing []int
	for _, n := range req.Numbers {
		if !present[n] {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("verify: %s has no Change %s inside `## Changes`", req.TicketPath, formatChangeNumbers(missing))
	}

	checked := req.Check && req.Evidence.ExitCode == 0
	if checked {
		artifact := strings.TrimSpace(req.Evidence.Artifact)
		if artifact == "" {
			return nil, fmt.Errorf("verify: --artifact is required to check off Changes")
		}
		artifactPath := artifact
		if !filepath.IsAbs(artifactPath) {
			artifactPath = filepath.Join(req.ProjectRoot, filepath.FromSlash(artifact))
		}
		if _, statErr := os.Stat(artifactPath); statErr != nil {
			return nil, fmt.Errorf("verify: artifact %q does not exist in the repository", artifact)
		}
	}

	updated := rewriteChanges(lines, headings, req, checked)
	if err := os.WriteFile(req.TicketPath, []byte(updated), 0o644); err != nil {
		return nil, fmt.Errorf("verify: writing ticket %s: %w", req.TicketPath, err)
	}

	if !checked {
		return nil, nil
	}
	return append([]int(nil), req.Numbers...), nil
}

// MissingChangeNumbers reports which requested Change numbers are absent from
// the ticket's `## Changes` block. Callers use it to fail fast before running
// the verification command.
func MissingChangeNumbers(ticketPath string, numbers []int) ([]int, error) {
	body, err := os.ReadFile(ticketPath)
	if err != nil {
		return nil, fmt.Errorf("verify: reading ticket %s: %w", ticketPath, err)
	}
	lines := strings.Split(string(body), "\n")
	headings := locateChanges(lines)
	if !headings.found {
		return nil, fmt.Errorf("verify: ticket %s has no `## Changes` section", ticketPath)
	}
	present := changeNumbersIn(lines, headings.start, headings.end)
	var missing []int
	for _, n := range numbers {
		if !present[n] {
			missing = append(missing, n)
		}
	}
	return missing, nil
}

// FormatChangeNumbers renders Change numbers for diagnostics.
func FormatChangeNumbers(numbers []int) string { return formatChangeNumbers(numbers) }

func formatChangeNumbers(numbers []int) string {
	parts := make([]string, 0, len(numbers))
	for _, n := range numbers {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ", ")
}

// changesBlock records the line span of the `## Changes` section: start is the
// heading line index, end is the index of the next level-2 heading (or the
// line count).
type changesBlock struct {
	found bool
	start int
	end   int
}

func locateChanges(lines []string) changesBlock {
	for i, line := range lines {
		if !changesHeadingRe.MatchString(line) {
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if anyHeadingRe.MatchString(lines[j]) {
				end = j
				break
			}
		}
		return changesBlock{found: true, start: i, end: end}
	}
	return changesBlock{}
}

func changeNumbersIn(lines []string, start, end int) map[int]bool {
	present := map[int]bool{}
	for i := start + 1; i < end && i < len(lines); i++ {
		m := changeItemRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[4]); err == nil {
			present[n] = true
		}
	}
	return present
}

// rewriteChanges returns the ticket body with the quadruple written under every
// requested Change. Lines outside the Changes block are copied verbatim.
func rewriteChanges(lines []string, headings changesBlock, req WriteRequest, checked bool) string {
	targets := map[int]bool{}
	for _, n := range req.Numbers {
		targets[n] = true
	}

	type block struct {
		start int // evidence block start (item line + 1)
		end   int // first line after the existing evidence block
	}
	blocks := map[int]block{}
	for i := headings.start + 1; i < headings.end && i < len(lines); i++ {
		m := changeItemRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[4])
		if err != nil || !targets[n] {
			continue
		}
		start := i + 1
		end := start
		sawEvidence := false
		for end < len(lines) {
			trimmed := strings.TrimSpace(lines[end])
			if trimmed == "" {
				end++
				continue
			}
			if evidenceLineRe.MatchString(lines[end]) {
				sawEvidence = true
				end++
				continue
			}
			break
		}
		if !sawEvidence {
			end = start
		} else {
			for end > start && strings.TrimSpace(lines[end-1]) == "" {
				end--
			}
		}
		blocks[i] = block{start: start, end: end}
	}

	marker := " "
	if checked {
		marker = "x"
	}

	out := make([]string, 0, len(lines)+len(req.Numbers)*4)
	skipUntil := -1
	for i := 0; i < len(lines); i++ {
		if i < skipUntil {
			continue
		}
		if blk, ok := blocks[i]; ok {
			out = append(out, rewriteCheckbox(lines[i], marker))
			out = append(out, evidenceQuadruple(req.Evidence)...)
			skipUntil = blk.end
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

// rewriteCheckbox sets the checkbox of one Changes bullet while preserving its
// indentation, spacing and text.
func rewriteCheckbox(line, marker string) string {
	idx := changeItemRe.FindStringSubmatchIndex(line)
	if idx == nil {
		return line
	}
	// Group 2 (the checkbox character) spans idx[4]:idx[5].
	return line[:idx[4]] + marker + line[idx[5]:]
}

func evidenceQuadruple(ev Evidence) []string {
	return []string{
		"  - cmd: " + oneLineValue(ev.Command),
		"  - exit: " + strconv.Itoa(ev.ExitCode),
		"  - output: " + oneLineValue(ev.Output),
		"  - artifact: " + oneLineValue(ev.Artifact),
	}
}

// oneLineValue guarantees a value never breaks the single-line evidence
// contract the tracker's evidenceKeyRe relies on.
func oneLineValue(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

// BlockedEvidence is the structured content of the `## Blocked evidence`
// section written when the circuit breaker trips.
type BlockedEvidence struct {
	// Command is the normalized verification command.
	Command string
	// ExitCode is the child exit status of the tripping run.
	ExitCode int
	// Failures is the consecutive failure count that tripped the breaker.
	Failures int
	// MaxFailures is the configured threshold.
	MaxFailures int
	// Summary is the single-line output summary.
	Summary string
	// LogPath is the repository-relative path of the full log.
	LogPath string
	// RecordedAt is the trip timestamp (RFC3339).
	RecordedAt string
}

// AppendBlockedEvidence writes or refreshes the ticket's trailing
// `## Blocked evidence` section. The section never lands before existing
// content: it is appended at the end of the file, or its body is replaced when
// the heading already exists.
func AppendBlockedEvidence(ticketPath string, blocked BlockedEvidence) error {
	body, err := os.ReadFile(ticketPath)
	if err != nil {
		return fmt.Errorf("verify: reading ticket %s: %w", ticketPath, err)
	}
	section := blockedEvidenceSection(blocked)
	lines := strings.Split(string(body), "\n")

	for i, line := range lines {
		if !blockedEvidenceHeadingRe.MatchString(line) {
			continue
		}
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if anyHeadingRe.MatchString(lines[j]) {
				end = j
				break
			}
		}
		out := append([]string{}, lines[:i]...)
		out = append(out, strings.Split(strings.TrimRight(section, "\n"), "\n")...)
		if end < len(lines) {
			out = append(out, "")
			out = append(out, lines[end:]...)
		}
		return os.WriteFile(ticketPath, []byte(strings.Join(out, "\n")), 0o644)
	}

	trimmed := strings.TrimRight(string(body), "\n")
	if trimmed != "" {
		trimmed += "\n\n"
	}
	trimmed += section
	return os.WriteFile(ticketPath, []byte(trimmed), 0o644)
}

func blockedEvidenceSection(blocked BlockedEvidence) string {
	var b strings.Builder
	b.WriteString("## Blocked evidence\n\n")
	fmt.Fprintf(&b, "- command: %s\n", oneLineValue(blocked.Command))
	fmt.Fprintf(&b, "- exit: %d\n", blocked.ExitCode)
	fmt.Fprintf(&b, "- consecutive_failures: %d (threshold %d)\n", blocked.Failures, blocked.MaxFailures)
	fmt.Fprintf(&b, "- summary: %s\n", oneLineValue(blocked.Summary))
	fmt.Fprintf(&b, "- log: %s\n", oneLineValue(blocked.LogPath))
	fmt.Fprintf(&b, "- recorded_at: %s\n", oneLineValue(blocked.RecordedAt))
	return b.String()
}
