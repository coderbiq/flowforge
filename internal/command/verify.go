package command

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
	"flowforge/internal/verify"
)

// defaultMaxFailures is the consecutive-failure threshold of the verify
// circuit breaker (design 1.5).
const defaultMaxFailures = 3

// verifyOutput is the machine-readable (and text) result of one verify run.
type verifyOutput struct {
	Ticket        string   `json:"ticket"`
	Command       string   `json:"command"`
	Changes       []int    `json:"changes"`
	Checked       []int    `json:"checked"`
	ExitCode      int      `json:"exit_code"`
	Summary       string   `json:"summary"`
	Log           string   `json:"log"`
	MaxFailures   int      `json:"max_failures"`
	Tripped       bool     `json:"tripped"`
	Refused       bool     `json:"refused"`
	Reason        string   `json:"reason,omitempty"`
	GitHead         string   `json:"git_head"`
	GitDirty        bool     `json:"git_dirty"`
	OutOfWriteSet   []string `json:"out_of_write_set"`
	ConvergenceGaps []string `json:"convergence_gaps,omitempty"`
}

// verifyRunOptions carries the parsed command line of one verify invocation.
type verifyRunOptions struct {
	Ticket       string
	Command      []string
	ChangesSpec  string
	Artifact     string
	Check        bool
	ResetBreaker bool
	MaxFailures  int
	JSON         bool
	// AllowOutsideWriteSet is the explicit escape hatch for a run whose working
	// tree legitimately carries files outside the ticket's `Write set:`.
	AllowOutsideWriteSet bool
}

// newVerifyCmd builds `flowforge verify`: run an explicit verification command
// at the repository root, persist the full output, write the evidence
// quadruple into the ticket's Changes section, and enforce the
// consecutive-failure circuit breaker.
func newVerifyCmd() *cobra.Command {
	var (
		changesSpec          string
		artifact             string
		check                bool
		resetBreaker         bool
		maxFailures          int
		jsonOut              bool
		allowOutsideWriteSet bool
	)

	cmd := &cobra.Command{
		Use:   "verify <ticket-path> --changes <spec> --artifact <repo-rel-path> [--check] [--reset-breaker] [--max-failures 3] [--allow-outside-writeset] [--json] -- <cmd...>",
		Short: "Run a verification command and write ticket evidence quadruples",
		Long: `Runs the command after "--" directly (no shell layer) with the repository
root as working directory, merges stdout+stderr, and persists the full output
under .flowforge/verify-logs/<feature>/. It then writes a single-line safe
evidence quadruple (cmd/exit/output/artifact) under every Change named by
--changes and only checks them off when the command exited 0 and --artifact
exists.

A Change named by --changes is re-stated by every run. The checkbox is
recomputed from that run alone: a Change that is already checked is reset to
"- [ ]" whenever the run does not satisfy exit == 0 && --check && the artifact
exists, which includes an exit 0 run that omits --check. Checking a Change off
always requires passing --check explicitly.

In a Git repository the run is pinned to a real fixed point: the short HEAD hash
is recorded in the log header and appended to the summary as [head=<sha>], and
the working tree is compared with the ticket's Write set using
git status --porcelain -z -uall. Dirty files outside that write set (.flowforge/,
the ticket itself and its proposal directory are exempt) block the checkbox:
the Change stays or returns to "- [ ]", the violation is listed on stderr and
the command exits 4. Pass --allow-outside-writeset to record the run anyway; the
JSON out_of_write_set field still reports the offending paths for audit.
Non-Git directories and tickets without a Write set: line are never blocked.

Repeated non-zero exits of the same command on the same ticket trip a circuit
breaker (default 3) that refuses to run again until the working tree changes or
--reset-breaker is passed, and that appends a "## Blocked evidence" section to
the ticket.

Before executing the command, verify checks whether the ticket carries an
unwaived convergence hard cap (review-round-cap, round0-recheck-cap, or
fix-change-cap). When capped, verify refuses to run the command, leaves the
ticket and circuit breaker untouched, prints the waiver/escalation guidance on
stderr, and exits 5.

Exit codes: 0 success, 1 usage/IO error, 2 verification command failed,
3 circuit breaker tripped, 4 files outside the ticket's Write set,
5 convergence hard cap reached.`,
		Example: `  flowforge verify ff-wiki/proposals/demo/issues/01.md --changes 1-3 \
    --artifact internal/foo/foo.go --check -- go test ./internal/foo`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVerify(cmd, verifyRunOptions{
				Ticket:               args[0],
				Command:              args[1:],
				ChangesSpec:          changesSpec,
				Artifact:             artifact,
				Check:                check,
				ResetBreaker:         resetBreaker,
				MaxFailures:          maxFailures,
				JSON:                 jsonOut,
				AllowOutsideWriteSet: allowOutsideWriteSet,
			})
		},
	}

	cmd.Flags().StringVar(&changesSpec, "changes", "", "Change numbers to cover: 1, 1,3, 1-5 or 1-3,6")
	cmd.Flags().StringVar(&artifact, "artifact", "", "Repository-relative delivered artifact path")
	cmd.Flags().BoolVar(&check, "check", false, "Check off covered Changes when exit is 0 and the artifact exists; without it an already-checked Change is reset to `- [ ]`")
	cmd.Flags().BoolVar(&resetBreaker, "reset-breaker", false, "Clear this ticket/command consecutive-failure counter")
	cmd.Flags().IntVar(&maxFailures, "max-failures", defaultMaxFailures, "Consecutive failure threshold before the breaker trips")
	cmd.Flags().BoolVar(&allowOutsideWriteSet, "allow-outside-writeset", false, "Record the run even when dirty files fall outside the ticket's `Write set:`")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Emit the result as JSON on stdout")
	_ = cmd.MarkFlagRequired("changes")
	_ = cmd.MarkFlagRequired("artifact")

	return cmd
}

func runVerify(cmd *cobra.Command, opts verifyRunOptions) error {
	threshold := opts.MaxFailures
	if threshold <= 0 {
		threshold = defaultMaxFailures
	}
	result := &verifyOutput{
		Changes:       []int{},
		Checked:       []int{},
		MaxFailures:   threshold,
		OutOfWriteSet: []string{},
	}

	projectRoot, err := config.FindProjectRoot(".")
	if err != nil {
		return newExitError(exitCodeUsage, "verify: %v", err)
	}

	ticketPath := opts.Ticket
	if !filepath.IsAbs(ticketPath) {
		ticketPath = filepath.Join(projectRoot, filepath.FromSlash(ticketPath))
	}
	ticketRel := filepath.ToSlash(opts.Ticket)
	if rel, relErr := filepath.Rel(projectRoot, ticketPath); relErr == nil {
		ticketRel = filepath.ToSlash(rel)
	}
	result.Ticket = ticketRel

	// Reject an --artifact that cannot name a file inside the project before the
	// verification command runs or the ticket is touched: the tracker resolves
	// the recorded artifact against the repository root, so an absolute or
	// escaping path would check a Change off and still be reported missing.
	if err := validateArtifactPath(opts.Artifact); err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}

	numbers, err := verify.ParseChangeSpec(opts.ChangesSpec)
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}
	result.Changes = numbers

	missing, err := verify.MissingChangeNumbers(ticketPath, numbers)
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}
	if len(missing) > 0 {
		return newExitError(exitCodeUsage, "verify: %s has no Change %s inside `## Changes`", ticketRel, verify.FormatChangeNumbers(missing))
	}

	commandLine := verify.NormalizeCommand(strings.Join(opts.Command, " "))
	result.Command = commandLine

	// Pre-flight convergence hard-cap gate (design cli-convergence-hardening
	// 1.3): run before workspace inspection, breaker reads/writes, or external
	// command execution so a capped ticket cannot silently loop through verify.
	trackerOpts := tracker.Options{}
	if cfg, cfgErr := config.Load(projectRoot); cfgErr == nil {
		trackerOpts = trackerOptionsFromConfig(cfg)
	} else if !os.IsNotExist(cfgErr) {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"warning: loading %s: %v (using default review convergence thresholds)\n",
			config.ConfigPath(projectRoot), cfgErr)
	}
	convergenceGaps, capErr := tracker.CheckTicketConvergenceCaps(ticketPath, trackerOpts)
	if capErr != nil {
		return newExitError(exitCodeUsage, "verify: checking convergence caps for %s: %v", ticketRel, capErr)
	}
	if len(convergenceGaps) > 0 {
		codes := make([]string, 0, len(convergenceGaps))
		for _, g := range convergenceGaps {
			codes = append(codes, string(g.Code))
		}
		sort.Strings(codes)
		result.Refused = true
		result.ExitCode = exitCodeConvergenceCap
		result.Reason = "convergence-cap"
		result.ConvergenceGaps = codes
		reportConvergenceCapRefusal(cmd, ticketRel, convergenceGaps)
		emitVerifyOutput(cmd, result, opts.JSON)
		return newExitError(exitCodeConvergenceCap,
			"verify: refused to run `%s`: ticket %s hit unwaived convergence cap(s): %s",
			commandLine, ticketRel, strings.Join(codes, ", "))
	}

	key := verify.BreakerKey(ticketRel, commandLine)

	// Snapshot the fixed point before anything runs: the recorded HEAD must be
	// the commit the verification command started from, not one this run might
	// create. A failed inspection means the working tree is unknown, so the run
	// stops before the command executes and before any evidence is written;
	// --allow-outside-writeset only ever overrides a *confirmed* violation.
	preWorkspace, inspectErr := verify.InspectWorkspace(projectRoot, ticketPath)
	if inspectErr != nil {
		return newExitError(exitCodeUsage,
			"verify: cannot inspect the working tree before running `%s`: %v", commandLine, inspectErr)
	}
	result.GitHead = preWorkspace.HeadSHA

	breaker, err := verify.LoadBreaker(projectRoot)
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}

	check := breaker.Check(key, verify.TreeFingerprint(projectRoot), threshold, opts.ResetBreaker)
	if saveErr := breaker.Save(); saveErr != nil {
		return newExitError(exitCodeUsage, "%v", saveErr)
	}
	if check.Refused {
		result.Refused = true
		result.Tripped = true
		result.Reason = check.Reason
		result.ExitCode = exitCodeBreakerTripped
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"verify: circuit breaker tripped: `%s` failed %d times in a row on %s; fix the code or pass --reset-breaker to retry\n",
			commandLine, check.Count, ticketRel)
		emitVerifyOutput(cmd, result, opts.JSON)
		return newExitError(exitCodeBreakerTripped,
			"verify: refused to run `%s`: circuit breaker tripped after %d consecutive failures", commandLine, check.Count)
	}

	run, err := verify.RunCommand(cmd.Context(), verify.Options{
		ProjectRoot: projectRoot,
		Feature:     verify.FeatureForTicket(ticketPath),
		TicketStem:  verify.TicketStem(ticketPath),
		Command:     opts.Command,
		GitHead:     preWorkspace.HeadSHA,
	})
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}
	result.ExitCode = run.ExitCode
	result.Log = run.LogPath
	result.Summary = verify.FormatSummaryWithHead(run.Output, run.LogPath, preWorkspace.HeadSHA, verify.MaxSummaryLen)

	// Re-inspect after the run so files the command itself created are caught
	// too, then decide whether this run may check anything off. A failed
	// post-run inspection cannot be guessed at: the command log is kept and its
	// own result still feeds the breaker, but the selected Changes are reset to
	// `- [ ]` with an explicit "cannot verify" note instead of a green report.
	workspace, inspectErr := verify.InspectWorkspace(projectRoot, ticketPath)
	if inspectErr != nil {
		failureNote := fmt.Sprintf("workspace inspection failed after the command ran; this run cannot be verified: %v (log: %s)", inspectErr, run.LogPath)
		if _, writeErr := verify.WriteEvidence(verify.WriteRequest{
			TicketPath:  ticketPath,
			ProjectRoot: projectRoot,
			Numbers:     numbers,
			Evidence: verify.Evidence{
				Command:  run.Command,
				ExitCode: run.ExitCode,
				Output:   failureNote,
				Artifact: opts.Artifact,
			},
			Check: false,
		}); writeErr != nil {
			return newExitError(exitCodeUsage, "%v", writeErr)
		}
		trippedPostRun := 0
		if run.ExitCode == 0 {
			breaker.RecordSuccess(key)
		} else {
			// The command's own result stays real: only the Write set verdict is
			// unknowable, not whether the command passed.
			pending := breaker.PendingCount(key)
			if pending >= threshold {
				trippedPostRun = pending
				if blockedErr := verify.AppendBlockedEvidence(ticketPath, verify.BlockedEvidence{
					Command:     commandLine,
					ExitCode:    run.ExitCode,
					Failures:    pending,
					MaxFailures: threshold,
					Summary:     verify.FormatSummary(run.Output, "", verify.MaxSummaryLen),
					LogPath:     run.LogPath,
					RecordedAt:  time.Now().UTC().Format(time.RFC3339),
				}); blockedErr != nil {
					return newExitError(exitCodeUsage, "%v", blockedErr)
				}
			}
			breaker.RecordFailure(key, verify.TreeFingerprint(projectRoot), run.LogPath, run.ExitCode, threshold)
		}
		if saveErr := breaker.Save(); saveErr != nil {
			return newExitError(exitCodeUsage, "%v", saveErr)
		}
		if trippedPostRun > 0 {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
				"verify: circuit breaker tripped: `%s` failed %d times in a row; next run is refused until the tree changes or --reset-breaker is passed\n",
				commandLine, trippedPostRun)
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"verify: working tree not verifiable after `%s` exited %d: %v\nverify: Change(s) %s stay unchecked; the command log is kept at %s\n",
			commandLine, run.ExitCode, inspectErr, verify.FormatChangeNumbers(numbers), run.LogPath)
		return newExitError(exitCodeUsage, "verify: cannot inspect the working tree after the run: %v", inspectErr)
	}
	result.GitDirty = len(workspace.DirtyFiles) > 0
	result.OutOfWriteSet = workspace.OutOfWriteSet
	writeSetViolation := len(workspace.OutOfWriteSet) > 0 && !opts.AllowOutsideWriteSet
	effectiveCheck := opts.Check
	if writeSetViolation {
		// Never check off a Change from a run that changed files outside the
		// ticket's declared write set; with effectiveCheck false an already
		// checked Change is reset to `- [ ]` instead.
		effectiveCheck = false
	}

	checked, err := verify.WriteEvidence(verify.WriteRequest{
		TicketPath:  ticketPath,
		ProjectRoot: projectRoot,
		Numbers:     numbers,
		Evidence: verify.Evidence{
			Command:  run.Command,
			ExitCode: run.ExitCode,
			Output:   result.Summary,
			Artifact: opts.Artifact,
		},
		Check: effectiveCheck,
	})
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}
	if len(checked) > 0 {
		result.Checked = checked
	}

	trippedCount := 0
	if run.ExitCode == 0 {
		breaker.RecordSuccess(key)
	} else {
		pending := breaker.PendingCount(key)
		if pending >= threshold {
			trippedCount = pending
			blockedErr := verify.AppendBlockedEvidence(ticketPath, verify.BlockedEvidence{
				Command:     commandLine,
				ExitCode:    run.ExitCode,
				Failures:    pending,
				MaxFailures: threshold,
				Summary:     verify.FormatSummary(run.Output, "", verify.MaxSummaryLen),
				LogPath:     run.LogPath,
				RecordedAt:  time.Now().UTC().Format(time.RFC3339),
			})
			if blockedErr != nil {
				return newExitError(exitCodeUsage, "%v", blockedErr)
			}
			result.Tripped = true
		}
		// The fingerprint is taken after every write this run performed, so the
		// next invocation compares like with like: only an external change
		// (a real code edit) refreshes a tripped breaker.
		fingerprint := verify.TreeFingerprint(projectRoot)
		if _, tripped := breaker.RecordFailure(key, fingerprint, run.LogPath, run.ExitCode, threshold); tripped {
			result.Tripped = true
		}
	}
	if saveErr := breaker.Save(); saveErr != nil {
		return newExitError(exitCodeUsage, "%v", saveErr)
	}

	emitVerifyOutput(cmd, result, opts.JSON)

	if writeSetViolation {
		reportWriteSetViolation(cmd, workspace.OutOfWriteSet)
	}

	switch {
	case trippedCount > 0:
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"verify: circuit breaker tripped: `%s` failed %d times in a row; next run is refused until the tree changes or --reset-breaker is passed\n",
			commandLine, trippedCount)
		return newExitError(exitCodeBreakerTripped, "verify: `%s` failed %d times in a row (threshold %d, log: %s)",
			commandLine, trippedCount, threshold, run.LogPath)
	case run.ExitCode != 0:
		return newExitError(exitCodeCommandFailed, "verify: `%s` exited with code %d (log: %s)",
			commandLine, run.ExitCode, run.LogPath)
	case writeSetViolation:
		return newExitError(exitCodeWriteSetViolation,
			"verify: %d file(s) outside the ticket's Write set, no Change was checked (log: %s)",
			len(workspace.OutOfWriteSet), run.LogPath)
	default:
		return nil
	}
}

// reportConvergenceCapRefusal prints the unwaived convergence hard-cap
// diagnostics and escalation/waiver guidance on stderr, keeping stdout clean
// for the structured (or text) verify report.
func reportConvergenceCapRefusal(cmd *cobra.Command, ticketRel string, gaps []tracker.Diagnostic) {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
		"verify: convergence hard cap reached on %s; refusing to run command or modify ticket:\n",
		ticketRel)
	for _, g := range gaps {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "  - gap:%s (%s): %s\n", g.Code, g.Area, g.Message)
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
		"verify: pause the automated loop and ask the user to decide, split a repair ticket (needs-repair), return to flowforge-solution-design, or add an exact waiver (waivers: [{diagnostic: <code>, target: cli-convergence-gates, reason: \"...\"}])\n")
}

// reportWriteSetViolation prints the out-of-write-set list and the escape hatch
// on stderr, keeping stdout reserved for the (optionally JSON) run report.
func reportWriteSetViolation(cmd *cobra.Command, outside []string) {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "verify: %d changed file(s) outside the ticket's Write set:\n", len(outside))
	for _, file := range outside {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "  - %s\n", file)
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
		"verify: Changes stay unchecked; extend the ticket's Write set or pass --allow-outside-writeset to record this run anyway\n")
}

// validateArtifactPath rejects an --artifact that is absolute or escapes the
// repository root once cleaned.
func validateArtifactPath(artifact string) error {
	escape := func() error {
		return fmt.Errorf("verify: --artifact must be a repository-relative path inside the project, got %q", artifact)
	}
	if filepath.IsAbs(artifact) {
		return escape()
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(artifact)))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return escape()
	}
	return nil
}

func emitVerifyOutput(cmd *cobra.Command, out *verifyOutput, asJSON bool) {
	if out.Changes == nil {
		out.Changes = []int{}
	}
	if out.Checked == nil {
		out.Checked = []int{}
	}

	if out.OutOfWriteSet == nil {
		out.OutOfWriteSet = []string{}
	}

	if asJSON {
		data, err := json.Marshal(out)
		if err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "verify: encoding result: %v\n", err)
			return
		}
		cmd.Println(string(data))
		return
	}

	cmd.Printf("verify: %s\n", out.Command)
	cmd.Printf("  ticket:  %s\n", out.Ticket)
	cmd.Printf("  changes: %s\n", verify.FormatChangeNumbers(out.Changes))
	cmd.Printf("  exit:    %d\n", out.ExitCode)
	if len(out.Checked) > 0 {
		cmd.Printf("  checked: %s\n", verify.FormatChangeNumbers(out.Checked))
	}
	if out.GitHead != "" {
		cmd.Printf("  head:    %s\n", out.GitHead)
	}
	if out.GitDirty {
		cmd.Printf("  dirty:   true\n")
	}
	if n := len(out.OutOfWriteSet); n > 0 {
		// Text mode reports the count only: the item-level paths belong to
		// stderr (reportWriteSetViolation), while --json keeps the structured
		// out_of_write_set array on stdout for machine readers.
		cmd.Printf("  outside: %d file(s)\n", n)
	}
	if out.Log != "" {
		cmd.Printf("  log:     %s\n", out.Log)
	}
	if out.Summary != "" {
		cmd.Printf("  output:  %s\n", out.Summary)
	}
	if out.Tripped {
		cmd.Printf("  breaker: tripped (threshold %d)\n", out.MaxFailures)
	}
	if len(out.ConvergenceGaps) > 0 {
		cmd.Printf("  refused: convergence-cap (%s)\n", strings.Join(out.ConvergenceGaps, ", "))
	}
}
