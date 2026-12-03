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

// Review convergence and anti-bloat gates (design cli-convergence-gates 1.2).
// Thresholds are plain data: a zero Options field always means "use the
// shipped default", so an unconfigured repository behaves exactly like the
// documented 2 rounds / 5 Fix changes / 256 KiB budgets.
const (
	// DefaultReviewRoundCap is the number of recorded positive review rounds a
	// non-terminal ticket may accumulate before review-round-cap fires: Round 1
	// (first review) plus Round 2 (one repair review).
	DefaultReviewRoundCap = 2
	// DefaultMaxFixChanges is the per-ticket Fix: Change budget above which
	// fix-change-sprawl suggests a repair ticket or a design return.
	DefaultMaxFixChanges = 5
	// DefaultMaxArtifactBytes is the per-file budget inside an active proposal
	// directory; 256 KiB keeps raw command output out of the proposal tree.
	DefaultMaxArtifactBytes int64 = 256 * 1024
	// DefaultMaxActiveTickets is the per-proposal budget above which
	// ticket-batch-sprawl suggests slicing the work into waves instead of one
	// batch. It bounds how many tickets one planning round hands downstream.
	DefaultMaxActiveTickets = 6
)

// convergenceArea is the Area carried by the two ticket-level convergence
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
	reviewRoundsSectionRe = regexp.MustCompile(`(?mi)^##\s+Review rounds\s*$`)
	// reviewRoundHeadingRe deliberately starts at 1: the Round 0 audit is not a
	// review round and never counts toward the cap.
	reviewRoundHeadingRe = regexp.MustCompile(`(?mi)^###\s+Round\s+([1-9][0-9]*)\b`)
	fixChangeRe          = regexp.MustCompile(`(?mi)^\s*-\s+\[( |x)\]\s+[0-9]+\.\s+Fix:`)
)

// discoverConvergenceDiagnostics reports the review round cap (gap) and the Fix
// sprawl (warning) of one executable ticket. Terminal tickets are skipped so
// every archived proposal stays silent. pending-verify tickets are skipped too:
// their work is delivered and statically reviewed, so a recorded round count or
// an open Fix item is no longer convergence pressure (design
// pending-verify-and-batch-design 1.1).
func discoverConvergenceDiagnostics(path, body string, status Status, opts Options) []Diagnostic {
	if status.IsTerminal() || status == StatusPendingVerify {
		return nil
	}
	maxRounds := opts.MaxReviewRounds
	if maxRounds <= 0 {
		maxRounds = DefaultReviewRoundCap
	}
	maxFixChanges := opts.MaxFixChanges
	if maxFixChanges <= 0 {
		maxFixChanges = DefaultMaxFixChanges
	}

	rounds := map[int]bool{}
	for _, match := range reviewRoundHeadingRe.FindAllStringSubmatch(sectionBetween(body, reviewRoundsSectionRe), -1) {
		round, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		rounds[round] = true
	}
	roundCount := len(rounds)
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
	return diagnostics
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
// proposal directory that exceeds the per-file budget. `closed/` is an archive:
// it is skipped both when scanning the proposals root and when `--dir` points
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
