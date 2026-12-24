package orca

import (
	"errors"
	"fmt"
	"strings"
)

// ErrorKind separates infrastructure/quota failures from task/code failures.
type ErrorKind string

const (
	ErrKindInfra ErrorKind = "infra"
	ErrKindTask  ErrorKind = "task"
)

// OrcaError carries a classified Orca failure.
type OrcaError struct {
	Kind    ErrorKind
	Command string
	Message string
	Err     error
}

func (e *OrcaError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("orca [%s] %s: %s: %v", e.Kind, e.Command, e.Message, e.Err)
	}
	return fmt.Sprintf("orca [%s] %s: %s", e.Kind, e.Command, e.Message)
}

func (e *OrcaError) Unwrap() error { return e.Err }

// IsInfraError reports whether err represents an infrastructure, rate-limit,
// quota, connectivity, or agent readiness failure (which must NOT penalize a
// ticket's code attempt counter or trip the verify circuit breaker).
func IsInfraError(err error) bool {
	if err == nil {
		return false
	}
	var oe *OrcaError
	if errors.As(err, &oe) {
		return oe.Kind == ErrKindInfra
	}
	return looksLikeInfraMessage(err.Error())
}

// ClassifyError wraps an Orca command failure with Infra vs Task classification.
func ClassifyError(command string, output string, err error) error {
	msg := strings.TrimSpace(output)
	if msg == "" && err != nil {
		msg = err.Error()
	}
	kind := ErrKindTask
	if looksLikeInfraMessage(msg) {
		kind = ErrKindInfra
	}
	return &OrcaError{
		Kind:    kind,
		Command: command,
		Message: msg,
		Err:     err,
	}
}

func looksLikeInfraMessage(s string) bool {
	low := strings.ToLower(s)
	for _, needle := range []string{
		"429",
		"rate limit",
		"rate_limit",
		"too many requests",
		"quota",
		"insufficient_quota",
		"agent_readiness",
		"runtime_timeout",
		"runtime_unavailable",
		"connection refused",
		"connection reset",
		"network unreachable",
		"broken pipe",
		"ssh:",
		"auth expired",
		"unauthorized",
		"executable file not found",
		"econnrefused",
		"etimedout",
		"temporarily unavailable",
	} {
		if strings.Contains(low, needle) {
			return true
		}
	}
	return false
}
