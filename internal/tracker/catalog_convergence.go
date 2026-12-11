package tracker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Review convergence and anti-bloat gates (design cli-convergence-gates 1.2,
// cli-convergence-hardening 1.2-1.3). Thresholds are plain data: a zero
// Options field always means "use the shipped default", so an unconfigured
// repository behaves exactly like the documented 2 rounds / 2 Round 0 rechecks
// / 5 warn & 10 hard Fix changes / 256 KiB artifact & 64 KiB ticket budgets.
const (
	// DefaultReviewRoundCap is the number of recorded positive review rounds a
	// non-terminal ticket may accumulate before review-round-cap fires: Round 1
	// (first review) plus Round 2 (one repair review).
	DefaultReviewRoundCap = 2
	// DefaultMaxRound0Rechecks is the number of Round 0 rechecks (after the
	// initial Round 0 audit) a non-terminal ticket may accumulate before
	// round0-recheck-cap fires.
	DefaultMaxRound0Rechecks = 2
	// DefaultMaxFixChanges is the per-ticket Fix: Change budget above which
	// fix-change-sprawl suggests a repair ticket or a design return.
	DefaultMaxFixChanges = 5
	// DefaultMaxFixChangesHard is the per-ticket Fix: Change hard cap above
	// which fix-change-cap (gap) blocks automated continuation.
	DefaultMaxFixChangesHard = 10
	// DefaultMaxArtifactBytes is the per-file budget for non-ticket files
	// inside an active proposal directory; 256 KiB keeps raw command output
	// out of the proposal tree.
	DefaultMaxArtifactBytes int64 = 256 * 1024
	// DefaultMaxTicketBytes is the per-file budget for active proposal ticket
	// files (`issues/*.md`); 64 KiB flags ticket bloat before cache reads spike.
	DefaultMaxTicketBytes int64 = 64 * 1024
	// DefaultMaxActiveTickets is the per-proposal budget above which
	// ticket-batch-sprawl suggests slicing the work into waves instead of one
	// batch. It bounds how many tickets one planning round hands downstream.
	DefaultMaxActiveTickets = 6
)

// convergenceArea is the Area carried by the ticket-level convergence
// diagnostics. A persistent waiver matches on Artifact + Code + Area
// (catalog_semantics.go applyWaiver), and the repository convention is that
// Area names a consumed authority identity: this is the design area anchor the
// gating tickets consume (ticket 01 consumes design cli-convergence-gates). A
// ticket therefore releases the gate with
// `waivers: [{diagnostic: review-round-cap, target: cli-convergence-gates, ...}]`.
// verification-artifact-bloat stays area-less: it reports a proposal file, not
// a consumed authority.
const convergenceArea = "cli-convergence-gates"

var (
	reviewRoundsSectionRe       = regexp.MustCompile(`(?mi)^##\s+Review rounds\s*$`)
	completionEvidenceSectionRe = regexp.MustCompile(`(?mi)^##\s+Completion evidence\s*$`)
	// reviewRoundHeadingRe deliberately starts at 1: the Round 0 audit is
	// tracked on its own round0-recheck-cap rail.
	reviewRoundHeadingRe = regexp.MustCompile(`(?mi)^###\s+Round\s+([1-9][0-9]*)\b`)
	round0HeadingRe      = regexp.MustCompile(`(?mi)^###\s+Round\s+0\b`)
	fixChangeRe          = regexp.MustCompile(`(?mi)^\s*-\s+\[( |x)\]\s+[0-9]+\.\s+Fix:`)
)

// reviewRoundsTail extracts all non-fenced lines from the first
// `## Review rounds` heading through `## Completion evidence` (or EOF). Unlike
// sectionBetween, it does not truncate at interleaved `## Implementation note`
// headings, and it skips fenced code blocks (``` / ~~~) so example headings
// inside code fences never skew round counts.
func reviewRoundsTail(body string) string {
	lines := strings.Split(body, "\n")
	var b strings.Builder
	inSection := false
	var fenceChar byte
	var fenceLen int
	for _, rawLine := range lines {
		line := strings.TrimSuffix(rawLine, "\r")
		if fenceChar != 0 {
			if ch, n, rest := parseFenceMarker(line); ch == fenceChar && n >= fenceLen && strings.TrimSpace(rest) == "" {
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		if ch, n, rest := parseFenceMarker(line); n >= 3 && (ch == '~' || !strings.ContainsRune(rest, '`')) {
			fenceChar = ch
			fenceLen = n
			continue
		}
		if !inSection {
			if reviewRoundsSectionRe.MatchString(line) {
				inSection = true
			}
			continue
		}
		if completionEvidenceSectionRe.MatchString(line) {
			break
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func parseFenceMarker(line string) (byte, int, string) {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) < 3 {
		return 0, 0, ""
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, ""
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, ""
	}
	return ch, n, trimmed[n:]
}

// discoverConvergenceDiagnostics reports the dual-track review round caps
// (`review-round-cap`, `round0-recheck-cap`) and two-tier Fix change gates
// (`fix-change-sprawl` warning, `fix-change-cap` gap) of one executable ticket.
// Terminal tickets are skipped so every archived proposal stays silent.
// pending-verify tickets are skipped too: their work is delivered and
// statically reviewed, so a recorded round count or an open Fix item is no
// longer convergence pressure (design pending-verify-and-batch-design 1.1).
func discoverConvergenceDiagnostics(path, body string, status Status, opts Options) []Diagnostic {
	if status.IsTerminal() || status == StatusPendingVerify {
		return nil
	}
	maxRounds := opts.MaxReviewRounds
	if maxRounds <= 0 {
		maxRounds = DefaultReviewRoundCap
	}
	maxRound0Rechecks := opts.MaxRound0Rechecks
	if maxRound0Rechecks <= 0 {
		maxRound0Rechecks = DefaultMaxRound0Rechecks
	}
	maxFixChanges := opts.MaxFixChanges
	if maxFixChanges <= 0 {
		maxFixChanges = DefaultMaxFixChanges
	}
	maxFixChangesHard := opts.MaxFixChangesHard
	if maxFixChangesHard <= 0 {
		maxFixChangesHard = DefaultMaxFixChangesHard
		if maxFixChanges > maxFixChangesHard {
			maxFixChangesHard = maxFixChanges
		}
	}

	tail := reviewRoundsTail(body)
	rounds := map[int]bool{}
	for _, match := range reviewRoundHeadingRe.FindAllStringSubmatch(tail, -1) {
		round, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		rounds[round] = true
	}
	roundCount := len(rounds)

	round0Count := len(round0HeadingRe.FindAllStringIndex(tail, -1))
	round0Rechecks := 0
	if round0Count > 1 {
		round0Rechecks = round0Count - 1
	}

	totalFixChanges, uncheckedFixChanges := countFixChanges(sectionBetween(body, changesSectionRe))

	var diagnostics []Diagnostic
	if roundCount > maxRounds || (roundCount >= maxRounds && uncheckedFixChanges > 0) {
		diagnostics = append(diagnostics, Diagnostic{
			Code:     DiagnosticReviewRoundCap,
			Severity: SeverityGap,
			Artifact: path,
			Area:     convergenceArea,
			Message: fmt.Sprintf("Ticket recorded %d review rounds (cap %d) with %d unchecked Fix change(s); pause the automated loop: escalate with needs-repair, return to solution-design, or add an exact waiver",
				roundCount, maxRounds, uncheckedFixChanges),
			Source: SourceLocation{Path: path},
		})
	}
	if round0Rechecks > maxRound0Rechecks || (round0Rechecks >= maxRound0Rechecks && uncheckedFixChanges > 0 && roundCount == 0) {
		diagnostics = append(diagnostics, Diagnostic{
			Code:     DiagnosticRound0RecheckCap,
			Severity: SeverityGap,
			Artifact: path,
			Area:     convergenceArea,
			Message: fmt.Sprintf("Ticket recorded %d Round 0 recheck(s) (cap %d) with %d unchecked Fix change(s); pause the automated loop: escalate with needs-repair, return to solution-design, or add an exact waiver",
				round0Rechecks, maxRound0Rechecks, uncheckedFixChanges),
			Source: SourceLocation{Path: path},
		})
	}
	if totalFixChanges > maxFixChanges {
		diagnostics = append(diagnostics, Diagnostic{
			Code:     DiagnosticFixChangeSprawl,
			Severity: SeverityWarning,
			Artifact: path,
			Area:     convergenceArea,
			Message: fmt.Sprintf("Ticket carries %d Fix changes (budget %d); consider a separate repair ticket or a design return",
				totalFixChanges, maxFixChanges),
			Source: SourceLocation{Path: path},
		})
	}
	if totalFixChanges > maxFixChangesHard {
		diagnostics = append(diagnostics, Diagnostic{
			Code:     DiagnosticFixChangeCap,
			Severity: SeverityGap,
			Artifact: path,
			Area:     convergenceArea,
			Message: fmt.Sprintf("Ticket carries %d Fix changes (hard cap %d); pause the automated loop: split a repair ticket, return to solution-design, or add an exact waiver",
				totalFixChanges, maxFixChangesHard),
			Source: SourceLocation{Path: path},
		})
	}
	return diagnostics
}

// CheckTicketConvergenceCaps evaluates one ticket file against the convergence
// hard-cap gates (`review-round-cap`, `round0-recheck-cap`, `fix-change-cap`)
// and returns only unwaived gap-severity diagnostics. Non-executable artifacts,
// terminal tickets, and pending-verify tickets return nil, nil.
func CheckTicketConvergenceCaps(ticketPath string, opts Options) ([]Diagnostic, error) {
	artifact, _, err := discoverArtifact(ticketPath)
	if err != nil {
		return nil, err
	}
	if !artifact.Executable || artifact.Ticket == nil {
		return nil, nil
	}
	if artifact.Ticket.Status.IsTerminal() || artifact.Ticket.Status == StatusPendingVerify {
		return nil, nil
	}
	all := discoverConvergenceDiagnostics(ticketPath, artifact.Body, artifact.Ticket.Status, opts)
	var unwaived []Diagnostic
	for _, d := range all {
		if d.Severity != SeverityGap {
			continue
		}
		if hasExactConvergenceWaiver(artifact.Waivers, d) {
			continue
		}
		unwaived = append(unwaived, d)
	}
	return unwaived, nil
}

// hasExactConvergenceWaiver mirrors Catalog.applyWaiver's exact matching rules
// so single-ticket verify checks honor the same waiver contract as full catalog
// discovery: blank fields and blanket "*" targets are rejected.
func hasExactConvergenceWaiver(waivers []Waiver, d Diagnostic) bool {
	for _, w := range waivers {
		if w.Diagnostic == "" || w.Target == "" || strings.TrimSpace(w.Reason) == "" || w.Target == "*" {
			continue
		}
		if w.Diagnostic == d.Code && w.Target == d.Area {
			return true
		}
	}
	return false
}

// countFixChanges returns the total and unchecked Fix: Change counts of a
// ticket's Changes section. Both checked and unchecked Fix: items count toward
// sprawl; only unchecked ones signal an unconverged round.
func countFixChanges(changes string) (total, unchecked int) {
	for _, match := range fixChangeRe.FindAllStringSubmatch(changes, -1) {
		total++
		if match[1] == " " {
			unchecked++
		}
	}
	return total, unchecked
}

// discoverProposalBloatDiagnostics reports every regular file inside an active
// proposal directory that exceeds its per-file budget: ticket Markdown files
// (`issues/*.md`) use maxTicketBytes (default 64 KiB) while other regular files
// use maxArtifactBytes (default 256 KiB). `closed/` is an archive: it is
// skipped both when scanning the proposals root and when `--dir` points
// directly at an archived proposal, while `--dir <single-proposal>` still scans
// files sitting directly in that proposal's root directory.
func discoverProposalBloatDiagnostics(root string, opts Options) []Diagnostic {
	if hasPathSegment(filepath.Clean(root), "closed") {
		return nil
	}
	maxArtifactBytes := opts.MaxArtifactBytes
	if maxArtifactBytes <= 0 {
		maxArtifactBytes = DefaultMaxArtifactBytes
	}
	maxTicketBytes := opts.MaxTicketBytes
	if maxTicketBytes <= 0 {
		maxTicketBytes = DefaultMaxTicketBytes
	}
	var diagnostics []Diagnostic
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		segments := strings.Split(rel, string(filepath.Separator))
		if segments[0] == "closed" {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return nil
		}
		isTicketFile := filepath.Base(filepath.Dir(path)) == "issues" && strings.HasSuffix(strings.ToLower(info.Name()), ".md")
		if isTicketFile {
			if info.Size() > maxTicketBytes {
				diagnostics = append(diagnostics, warning(DiagnosticVerificationArtifactBloat, path,
					fmt.Sprintf("Proposal ticket is %d bytes (budget %d); keep a single compact `## Implementation note` section and let `flowforge verify` store raw output under .flowforge/verify-logs/",
						info.Size(), maxTicketBytes)))
			}
			return nil
		}
		if info.Size() > maxArtifactBytes {
			diagnostics = append(diagnostics, warning(DiagnosticVerificationArtifactBloat, path,
				fmt.Sprintf("Proposal artifact is %d bytes (budget %d); keep the proposal tree light and let `flowforge verify` store raw output under .flowforge/verify-logs/",
					info.Size(), maxArtifactBytes)))
		}
		return nil
	})
	if walkErr != nil {
		return nil
	}
	return diagnostics
}

// discoverBatchSprawlDiagnostics reports progressive ticket-slicing pressure
// (design pending-verify-and-batch-design 1.2): an active proposal whose
// non-terminal ticket count exceeds the budget should be sliced into waves
// instead of planned and dispatched as one batch. `closed/` is an archive: it is
// skipped both when scanning the proposals root and when `--dir` points
// directly at an archived proposal.
func discoverBatchSprawlDiagnostics(root string, catalog *Catalog, opts Options) []Diagnostic {
	if hasPathSegment(filepath.Clean(root), "closed") {
		return nil
	}
	maxActiveTickets := opts.MaxActiveTickets
	if maxActiveTickets <= 0 {
		maxActiveTickets = DefaultMaxActiveTickets
	}
	active := map[string]int{}
	for _, artifact := range catalog.Artifacts {
		if !artifact.Executable || artifact.Ticket == nil || artifact.Ticket.Status.IsTerminal() {
			continue
		}
		dir := proposalDir(artifact.Path)
		if hasPathSegment(dir, "closed") {
			continue
		}
		active[dir]++
	}
	dirs := make([]string, 0, len(active))
	for dir := range active {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	var diagnostics []Diagnostic
	for _, dir := range dirs {
		if active[dir] <= maxActiveTickets {
			continue
		}
		diagnostics = append(diagnostics, warning(DiagnosticTicketBatchSprawl, dir,
			fmt.Sprintf("Proposal carries %d non-terminal tickets (budget %d); slice the work into waves of tickets instead of one batch",
				active[dir], maxActiveTickets)))
	}
	return diagnostics
}

// proposalDir returns the proposal directory an artifact belongs to, mirroring
// featureForPath's one-level lift for the conventional subdirectories.
func proposalDir(path string) string {
	dir := filepath.Dir(path)
	if base := filepath.Base(dir); base == "issues" || base == "evidence" || base == "design" {
		return filepath.Dir(dir)
	}
	return dir
}

func hasPathSegment(path, target string) bool {
	for _, seg := range strings.Split(filepath.Clean(path), string(filepath.Separator)) {
		if seg == target {
			return true
		}
	}
	return false
}
