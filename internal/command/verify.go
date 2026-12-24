package command

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
	"flowforge/internal/verify"
	"flowforge/internal/workspace"
)

const defaultMaxFailures = 3

// verifyOutput is the machine-readable result of one verify run.
type verifyOutput struct {
	Ticket              string   `json:"ticket"`
	Command             string   `json:"command,omitempty"`
	Commands            []string `json:"commands,omitempty"`
	Changes             []int    `json:"changes,omitempty"`
	Checked             []int    `json:"checked,omitempty"`
	ExitCode            int      `json:"exit_code"`
	Summary             string   `json:"summary,omitempty"`
	Log                 string   `json:"log,omitempty"`
	MaxFailures         int      `json:"max_failures"`
	Tripped             bool     `json:"tripped,omitempty"`
	Refused             bool     `json:"refused,omitempty"`
	Reason              string   `json:"reason,omitempty"`
	GitHead             string   `json:"git_head,omitempty"`
	GitDirty            bool     `json:"git_dirty"`
	OutOfWriteSet       []string `json:"out_of_write_set,omitempty"`
	ProtectedViolations []string `json:"protected_violations,omitempty"`
	Manual              string   `json:"manual,omitempty"`
	RepairTicket        string   `json:"repair_ticket,omitempty"`
}

type verifyRunOptions struct {
	Ticket               string
	Command              []string
	Workdir              string
	BaseSHA              string
	ChangesSpec          string
	Artifact             string
	Check                bool
	ResetBreaker         bool
	MaxFailures          int
	JSON                 bool
	AllowOutsideWriteSet bool
	ManualPass           bool
	ManualFail           bool
	Note                 string
	Reason               string
}

func newVerifyCmd() *cobra.Command {
	var opts verifyRunOptions
	cmd := &cobra.Command{
		Use:   "verify <ticket-path> [--workdir <dir>] [--base-sha <sha>] [--manual-pass --note <text> | --manual-fail --reason <text>] [--json] [-- <cmd...>]",
		Short: "Run deterministic verification gates, write_set/protected_tests guards, and breaker",
		Long: `Runs the command(s) after "--" (or the ticket's YAML verify_cmd list when
omitted), persists merged output under .flowforge/verify-logs/<feature>/,
validates dirty + committed (base-sha..HEAD) files against write_set and
protected_tests, and enforces the SHA-256 tree-fingerprint circuit breaker.

Exit codes:
  0  PASS
  1  usage / missing file / git-probe / I/O error
  2  verification command failed (pre-breaker)
  3  circuit breaker tripped or refused
  4  write_set or protected_tests violation`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Ticket = args[0]
			if len(args) > 1 {
				opts.Command = args[1:]
			}
			return runVerify(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.Workdir, "workdir", "", "Working directory for running commands and git guard (default: project root)")
	cmd.Flags().StringVar(&opts.BaseSHA, "base-sha", "", "Base commit SHA to union committed diff (base-sha..HEAD) into write_set/protected_tests guard")
	cmd.Flags().StringVar(&opts.ChangesSpec, "changes", "", "Optional Change numbers for markdown evidence write-back")
	cmd.Flags().StringVar(&opts.Artifact, "artifact", "", "Optional repository-relative artifact path (used with --changes)")
	cmd.Flags().BoolVar(&opts.Check, "check", false, "Check off --changes when exit is 0 and artifact exists")
	cmd.Flags().BoolVar(&opts.ResetBreaker, "reset-breaker", false, "Clear this ticket/command consecutive-failure counter")
	cmd.Flags().IntVar(&opts.MaxFailures, "max-failures", defaultMaxFailures, "Consecutive failure threshold before breaker trips")
	cmd.Flags().BoolVar(&opts.AllowOutsideWriteSet, "allow-outside-writeset", false, "Record run even when files fall outside write_set or match protected_tests")
	cmd.Flags().BoolVar(&opts.ManualPass, "manual-pass", false, "Record manual/physical verification PASS and close ticket")
	cmd.Flags().BoolVar(&opts.ManualFail, "manual-fail", false, "Record manual/physical verification FAIL and spawn repair ticket")
	cmd.Flags().StringVar(&opts.Note, "note", "", "Note required with --manual-pass")
	cmd.Flags().StringVar(&opts.Reason, "reason", "", "Reason required with --manual-fail")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "Emit machine-readable JSON on stdout")
	return cmd
}

func runVerify(cmd *cobra.Command, opts verifyRunOptions) error {
	threshold := opts.MaxFailures
	if threshold <= 0 {
		threshold = defaultMaxFailures
	}
	result := &verifyOutput{
		MaxFailures: threshold,
	}

	projectRoot, err := config.FindProjectRoot(".")
	if err != nil {
		if opts.Workdir != "" {
			projectRoot, _ = filepath.Abs(opts.Workdir)
		} else {
			projectRoot, _ = os.Getwd()
		}
	}
	workdir := projectRoot
	if opts.Workdir != "" {
		workdir, err = filepath.Abs(opts.Workdir)
		if err != nil {
			return newExitError(exitCodeUsage, "verify: invalid --workdir: %v", err)
		}
	}

	ticketPath := opts.Ticket
	if !filepath.IsAbs(ticketPath) {
		cand := filepath.Join(workdir, filepath.FromSlash(ticketPath))
		if _, statErr := os.Stat(cand); statErr == nil {
			ticketPath = cand
		} else {
			ticketPath = filepath.Join(projectRoot, filepath.FromSlash(ticketPath))
		}
	}
	ticketRel := filepath.ToSlash(opts.Ticket)
	if rel, relErr := filepath.Rel(projectRoot, ticketPath); relErr == nil {
		ticketRel = filepath.ToSlash(rel)
	}
	result.Ticket = ticketRel

	issue, err := tracker.ParseIssueFile(ticketPath)
	if err != nil {
		return newExitError(exitCodeUsage, "verify: reading ticket %s: %v", ticketRel, err)
	}

	// Manual physical verification routes (M1/M4 pending_verify loop).
	if opts.ManualPass && opts.ManualFail {
		return newExitError(exitCodeUsage, "verify: --manual-pass and --manual-fail are mutually exclusive")
	}
	if opts.ManualPass {
		return runManualPass(cmd, workdir, issue, opts, result)
	}
	if opts.ManualFail {
		return runManualFail(cmd, workdir, issue, opts, result)
	}

	// Optional legacy Change-checkbox write-back validation.
	var numbers []int
	if opts.ChangesSpec != "" {
		if err := validateArtifactPath(opts.Artifact); err != nil {
			return newExitError(exitCodeUsage, "%v", err)
		}
		numbers, err = verify.ParseChangeSpec(opts.ChangesSpec)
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
	}

	// Resolve command list: explicit CLI args after "--", else ticket YAML verify_cmd.
	var cmdList [][]string
	if len(opts.Command) > 0 {
		cmdList = append(cmdList, opts.Command)
	} else if len(issue.VerifyCmd) > 0 {
		for _, raw := range issue.VerifyCmd {
			argv := verify.ParseCommandArgv(raw)
			if len(argv) > 0 {
				cmdList = append(cmdList, argv)
			}
		}
	}
	if len(cmdList) == 0 {
		return newExitError(exitCodeUsage, "verify: no command given and ticket %s defines no verify_cmd", ticketRel)
	}

	joinedCmds := make([]string, 0, len(cmdList))
	for _, argv := range cmdList {
		joinedCmds = append(joinedCmds, verify.NormalizeCommand(strings.Join(argv, " ")))
	}
	commandKey := strings.Join(joinedCmds, " && ")
	result.Command = commandKey
	result.Commands = joinedCmds

	cfg, _ := config.Load(projectRoot)
	target, targetErr := workspace.ResolveTicketTarget(workdir, cfg, issue.WriteSet, issue.ProtectedTests)
	if targetErr != nil {
		return newExitError(exitCodeUsage, "verify: %v", targetErr)
	}
	rules := verify.GuardRules{
		WriteSet:        issue.WriteSet,
		ProtectedTests:  issue.ProtectedTests,
		BaseSHA:         opts.BaseSHA,
		TargetRepoRoot:  target.RepoRoot,
		TargetRelPrefix: target.RelPrefix,
	}
	fingerprintDir := workdir
	if target.InGitRepo && target.RepoRoot != "" {
		fingerprintDir = target.RepoRoot
	}

	preWorkspace, inspectErr := verify.InspectWorkspaceWithRules(workdir, ticketPath, rules)
	if inspectErr != nil {
		return newExitError(exitCodeUsage, "verify: cannot inspect workspace before running `%s`: %v", commandKey, inspectErr)
	}
	result.GitHead = preWorkspace.HeadSHA

	breaker, err := verify.LoadBreaker(projectRoot)
	if err != nil {
		return newExitError(exitCodeUsage, "%v", err)
	}
	key := verify.BreakerKey(ticketRel, commandKey)
	fp := verify.TreeFingerprint(fingerprintDir)
	check := breaker.Check(key, fp, threshold, opts.ResetBreaker)
	if saveErr := breaker.Save(); saveErr != nil {
		return newExitError(exitCodeUsage, "%v", saveErr)
	}
	if check.Refused {
		result.Refused = true
		result.Tripped = true
		result.Reason = check.Reason
		result.ExitCode = exitCodeBreakerTripped
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"verify: circuit breaker tripped: `%s` failed %d times in a row on %s; change the code or pass --reset-breaker\n",
			commandKey, check.Count, ticketRel)
		emitVerifyOutput(cmd, result, opts.JSON)
		return newExitError(exitCodeBreakerTripped,
			"verify: refused to run `%s`: circuit breaker tripped after %d consecutive failures", commandKey, check.Count)
	}

	var lastRun *verify.Result
	for _, argv := range cmdList {
		run, runErr := verify.RunCommand(cmd.Context(), verify.Options{
			ProjectRoot: workdir,
			Feature:     verify.FeatureForTicket(ticketPath),
			TicketStem:  verify.TicketStem(ticketPath),
			Command:     argv,
			GitHead:     preWorkspace.HeadSHA,
		})
		if runErr != nil {
			return newExitError(exitCodeUsage, "%v", runErr)
		}
		lastRun = run
		if run.ExitCode != 0 {
			break
		}
	}

	result.ExitCode = lastRun.ExitCode
	result.Log = lastRun.LogPath
	result.Summary = verify.FormatSummaryWithHead(lastRun.Output, lastRun.LogPath, preWorkspace.HeadSHA, verify.MaxSummaryLen)

	workspaceStatus, inspectErr := verify.InspectWorkspaceWithRules(workdir, ticketPath, rules)
	if inspectErr != nil {
		if lastRun.ExitCode != 0 {
			breaker.RecordFailure(key, verify.TreeFingerprint(fingerprintDir), lastRun.LogPath, lastRun.ExitCode, threshold)
		} else {
			breaker.RecordSuccess(key)
		}
		_ = breaker.Save()
		return newExitError(exitCodeUsage, "verify: cannot inspect workspace after running command: %v", inspectErr)
	}

	result.GitDirty = len(workspaceStatus.DirtyFiles) > 0
	result.OutOfWriteSet = workspaceStatus.OutOfWriteSet
	result.ProtectedViolations = workspaceStatus.ProtectedViolations

	guardViolation := (len(workspaceStatus.OutOfWriteSet) > 0 || len(workspaceStatus.ProtectedViolations) > 0) && !opts.AllowOutsideWriteSet

	if len(numbers) > 0 {
		checked, writeErr := verify.WriteEvidence(verify.WriteRequest{
			TicketPath:  ticketPath,
			ProjectRoot: workdir,
			Numbers:     numbers,
			Evidence: verify.Evidence{
				Command:  lastRun.Command,
				ExitCode: lastRun.ExitCode,
				Output:   result.Summary,
				Artifact: opts.Artifact,
			},
			Check: opts.Check && !guardViolation,
		})
		if writeErr != nil {
			return newExitError(exitCodeUsage, "%v", writeErr)
		}
		result.Checked = checked
	}

	if lastRun.ExitCode != 0 {
		count, tripped := breaker.RecordFailure(key, verify.TreeFingerprint(fingerprintDir), lastRun.LogPath, lastRun.ExitCode, threshold)
		result.Tripped = tripped
		if saveErr := breaker.Save(); saveErr != nil {
			return newExitError(exitCodeUsage, "%v", saveErr)
		}
		if tripped {
			result.ExitCode = exitCodeBreakerTripped
			if opts.ChangesSpec != "" {
				_ = verify.AppendBlockedEvidence(ticketPath, verify.BlockedEvidence{
					Command:     commandKey,
					ExitCode:    lastRun.ExitCode,
					Failures:    count,
					MaxFailures: threshold,
					Summary:     verify.FormatSummary(lastRun.Output, "", verify.MaxSummaryLen),
					LogPath:     lastRun.LogPath,
					RecordedAt:  time.Now().UTC().Format(time.RFC3339),
				})
			}
			emitVerifyOutput(cmd, result, opts.JSON)
			return newExitError(exitCodeBreakerTripped, "verify: circuit breaker tripped after %d failures (%s)", count, lastRun.LogPath)
		}
		emitVerifyOutput(cmd, result, opts.JSON)
		return newExitError(exitCodeCommandFailed, "verify: command failed with exit %d (%s)", lastRun.ExitCode, lastRun.LogPath)
	}

	breaker.RecordSuccess(key)
	if saveErr := breaker.Save(); saveErr != nil {
		return newExitError(exitCodeUsage, "%v", saveErr)
	}

	if guardViolation {
		result.ExitCode = exitCodeWriteSetViolation
		if len(workspaceStatus.ProtectedViolations) > 0 {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "verify: protected_tests violated: %s\n", strings.Join(workspaceStatus.ProtectedViolations, ", "))
		}
		if len(workspaceStatus.OutOfWriteSet) > 0 {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "verify: files outside write_set: %s\n", strings.Join(workspaceStatus.OutOfWriteSet, ", "))
		}
		emitVerifyOutput(cmd, result, opts.JSON)
		return newExitError(exitCodeWriteSetViolation, "verify: guard violation (out_of_write_set=%d, protected_violations=%d)", len(workspaceStatus.OutOfWriteSet), len(workspaceStatus.ProtectedViolations))
	}

	emitVerifyOutput(cmd, result, opts.JSON)
	return nil
}

func runManualPass(cmd *cobra.Command, workdir string, issue *tracker.Issue, opts verifyRunOptions, result *verifyOutput) error {
	if strings.TrimSpace(opts.Note) == "" {
		return newExitError(exitCodeUsage, "verify: --manual-pass requires --note")
	}
	cfg, _ := config.Load(workdir)
	target, _ := workspace.ResolveTicketTarget(workdir, cfg, issue.WriteSet, issue.ProtectedTests)
	ws, err := verify.InspectWorkspaceWithRules(workdir, issue.FilePath, verify.GuardRules{
		TargetRepoRoot:  target.RepoRoot,
		TargetRelPrefix: target.RelPrefix,
	})
	head := ""
	if err == nil {
		head = ws.HeadSHA
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := tracker.MutateTicketFrontmatter(issue.FilePath, func(fm map[string]any) {
		fm["status"] = string(tracker.StatusDone)
		fm["verified_at"] = now
		if head != "" {
			fm["commit_sha"] = head
		}
	}); err != nil {
		return newExitError(exitCodeUsage, "verify: updating ticket %s: %v", issue.FilePath, err)
	}
	appendSimpleEvidenceLine(issue.ProposalDir, fmt.Sprintf("- `%s` manual-pass (%s): %s [head=%s]", issue.ID, now[:10], opts.Note, head))
	result.Manual = "pass"
	result.GitHead = head
	result.ExitCode = exitCodeOK
	result.Summary = "manual-pass: " + opts.Note
	emitVerifyOutput(cmd, result, opts.JSON)
	return nil
}

func runManualFail(cmd *cobra.Command, _ string, issue *tracker.Issue, opts verifyRunOptions, result *verifyOutput) error {
	if strings.TrimSpace(opts.Reason) == "" {
		return newExitError(exitCodeUsage, "verify: --manual-fail requires --reason")
	}
	repairPath, repairID, err := createRepairTicketFor(issue, nil, opts.Reason)
	if err != nil {
		return newExitError(exitCodeUsage, "verify: creating repair ticket: %v", err)
	}
	appendSimpleEvidenceLine(issue.ProposalDir, fmt.Sprintf("- `%s` manual-fail → repair `%s`: %s", issue.ID, repairID, opts.Reason))
	result.Manual = "fail"
	result.RepairTicket = repairPath
	result.ExitCode = exitCodeOK
	result.Summary = fmt.Sprintf("manual-fail: spawned repair ticket %s", repairID)
	emitVerifyOutput(cmd, result, opts.JSON)
	return nil
}

func appendSimpleEvidenceLine(proposalDir, line string) {
	if proposalDir == "" {
		return
	}
	evPath := filepath.Join(proposalDir, "EVIDENCE.md")
	existing, err := os.ReadFile(evPath)
	var content string
	if err != nil {
		content = "# Evidence\n\n## Manual & Adjudication Log\n\n" + line + "\n"
	} else {
		content = strings.TrimRight(string(existing), "\n") + "\n" + line + "\n"
	}
	_ = os.WriteFile(evPath, []byte(content), 0o644)
}

func validateArtifactPath(artifact string) error {
	trimmed := strings.TrimSpace(artifact)
	if trimmed == "" {
		return fmt.Errorf("verify: --artifact must be a non-empty repository-relative path")
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return fmt.Errorf("verify: --artifact must be repository-relative, got %q", artifact)
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(trimmed)))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned == "." {
		return fmt.Errorf("verify: --artifact %q must stay inside the project root", artifact)
	}
	return nil
}

func emitVerifyOutput(cmd *cobra.Command, result *verifyOutput, jsonOut bool) {
	if jsonOut {
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		_ = enc.Encode(result)
		return
	}
	if result.Manual != "" {
		cmd.Printf("verify %s: %s\n", result.Ticket, result.Summary)
		return
	}
	cmd.Printf("verify %s: exit=%d head=%s log=%s\n", result.Ticket, result.ExitCode, result.GitHead, result.Log)
	if result.Summary != "" {
		cmd.Printf("  %s\n", result.Summary)
	}
}
