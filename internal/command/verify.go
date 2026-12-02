package command

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/verify"
)

// defaultMaxFailures is the consecutive-failure threshold of the verify
// circuit breaker (design 1.5).
const defaultMaxFailures = 3

// verifyOutput is the machine-readable (and text) result of one verify run.
type verifyOutput struct {
	Ticket      string `json:"ticket"`
	Command     string `json:"command"`
	Changes     []int  `json:"changes"`
	Checked     []int  `json:"checked"`
	ExitCode    int    `json:"exit_code"`
	Summary     string `json:"summary"`
	Log         string `json:"log"`
	MaxFailures int    `json:"max_failures"`
	Tripped     bool   `json:"tripped"`
	Refused     bool   `json:"refused"`
	Reason      string `json:"reason,omitempty"`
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
}

// newVerifyCmd builds `flowforge verify`: run an explicit verification command
// at the repository root, persist the full output, write the evidence
// quadruple into the ticket's Changes section, and enforce the
// consecutive-failure circuit breaker.
func newVerifyCmd() *cobra.Command {
	var (
		changesSpec  string
		artifact     string
		check        bool
		resetBreaker bool
		maxFailures  int
		jsonOut      bool
	)

	cmd := &cobra.Command{
		Use:   "verify <ticket-path> --changes <spec> --artifact <repo-rel-path> [--check] [--reset-breaker] [--max-failures 3] [--json] -- <cmd...>",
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

Repeated non-zero exits of the same command on the same ticket trip a circuit
breaker (default 3) that refuses to run again until the working tree changes or
--reset-breaker is passed, and that appends a "## Blocked evidence" section to
the ticket.

Exit codes: 0 success, 1 usage/IO error, 2 verification command failed,
3 circuit breaker tripped.`,
		Example: `  flowforge verify ff-wiki/proposals/demo/issues/01.md --changes 1-3 \
    --artifact internal/foo/foo.go --check -- go test ./internal/foo`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVerify(cmd, verifyRunOptions{
				Ticket:       args[0],
				Command:      args[1:],
				ChangesSpec:  changesSpec,
				Artifact:     artifact,
				Check:        check,
				ResetBreaker: resetBreaker,
				MaxFailures:  maxFailures,
				JSON:         jsonOut,
			})
		},
	}

	cmd.Flags().StringVar(&changesSpec, "changes", "", "Change numbers to cover: 1, 1,3, 1-5 or 1-3,6")
	cmd.Flags().StringVar(&artifact, "artifact", "", "Repository-relative delivered artifact path")
	cmd.Flags().BoolVar(&check, "check", false, "Check off covered Changes when exit is 0 and the artifact exists; without it an already-checked Change is reset to `- [ ]`")
	cmd.Flags().BoolVar(&resetBreaker, "reset-breaker", false, "Clear this ticket/command consecutive-failure counter")
	cmd.Flags().IntVar(&maxFailures, "max-failures", defaultMaxFailures, "Consecutive failure threshold before the breaker trips")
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
		Changes:     []int{},
		Checked:     []int{},
		MaxFailures: threshold,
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
	key := verify.BreakerKey(ticketRel, commandLine)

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
	})
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}
	result.ExitCode = run.ExitCode
	result.Log = run.LogPath
	result.Summary = verify.FormatSummary(run.Output, run.LogPath, verify.MaxSummaryLen)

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
		Check: opts.Check,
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
	default:
		return nil
	}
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
	cmd.Printf("  changes: %s\n", joinIntList(out.Changes))
	cmd.Printf("  exit:    %d\n", out.ExitCode)
	if len(out.Checked) > 0 {
		cmd.Printf("  checked: %s\n", joinIntList(out.Checked))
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
}

func joinIntList(values []int) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts, strconv.Itoa(v))
	}
	return strings.Join(parts, ", ")
}
