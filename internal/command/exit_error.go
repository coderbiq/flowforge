package command

import (
	"errors"
	"fmt"
)

// Process exit codes owned by the `verify` contract (design 1.2).
const (
	// exitCodeOK — the verification command succeeded and evidence/checkbox
	// write-back completed.
	exitCodeOK = 0
	// exitCodeUsage — invalid arguments, missing ticket/artifact, missing
	// Change number, or I/O failure.
	exitCodeUsage = 1
	// exitCodeCommandFailed — the verification command returned non-zero
	// before the breaker threshold was reached.
	exitCodeCommandFailed = 2
	// exitCodeBreakerTripped — the consecutive-failure breaker tripped: either
	// this run reached the threshold or an already tripped breaker refused to
	// run.
	exitCodeBreakerTripped = 3
	// exitCodeWriteSetViolation — the command itself did not fail, but the Git
	// working tree carries changes outside the ticket's `Write set:` (or the
	// run added some), so no Change may be checked off. It is a dedicated code
	// so callers and the breaker can tell "green command, dirty tree" apart from
	// "the command failed" (2) and "bad arguments" (1).
	exitCodeWriteSetViolation = 4
	// exitCodeConvergenceCap — the ticket has reached an unwaived review
	// convergence hard cap (`review-round-cap`, `round0-recheck-cap`, or
	// `fix-change-cap`), so verify refused before running the command, touching
	// the ticket, or advancing the circuit breaker.
	exitCodeConvergenceCap = 5
)

// ExitError carries a process exit code with its underlying error so
// cmd/flowforge/main.go can preserve richer exit contracts (0/1/2/3/4/5) instead
// of collapsing every failure into 1.
type ExitError struct {
	// Code is the process exit code to return.
	Code int
	// Err is the underlying cause.
	Err error
}

// Error implements error.
func (e *ExitError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

// Unwrap exposes the underlying cause to errors.Is/As.
func (e *ExitError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// newExitError builds an ExitError with a formatted cause.
func newExitError(code int, format string, args ...any) error {
	return &ExitError{Code: code, Err: fmt.Errorf(format, args...)}
}

// ExitCode maps an error to the process exit code: 0 for nil, the carried code
// for an ExitError, and 1 for every other error (existing CLI behavior).
func ExitCode(err error) int {
	if err == nil {
		return exitCodeOK
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) && exitErr.Code > 0 {
		return exitErr.Code
	}
	return exitCodeUsage
}
