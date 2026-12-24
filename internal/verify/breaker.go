package verify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// StateFileRelPath is the repository-relative breaker state file.
const StateFileRelPath = ".flowforge/verify-state.json"

// BreakerState is one `(ticket, normalized command)` failure counter.
type BreakerState struct {
	Count           int    `json:"count"`
	LastExit        int    `json:"last_exit"`
	LastTS          string `json:"last_ts"`
	LastLog         string `json:"last_log"`
	TreeFingerprint string `json:"tree_fingerprint"`
}

// Breaker persists consecutive-failure counters per ticket and command.
type Breaker struct {
	path    string
	entries map[string]BreakerState
}

// CheckResult reports the pre-run circuit-breaker verdict.
type CheckResult struct {
	// Refused reports that the command must not run.
	Refused bool
	// Count is the recorded consecutive failure count.
	Count int
	// Reason is one of "", "reset", "freshened", "tripped".
	Reason string
}

// NormalizeCommand collapses whitespace runs so trivially different spellings
// of one command share a breaker key. It mirrors the tracker's evidence
// normalization so both surfaces agree on command identity.
func NormalizeCommand(cmd string) string {
	return strings.Join(strings.Fields(cmd), " ")
}

// BreakerKey builds the state key for one ticket/command pair.
func BreakerKey(ticketRelPath, cmd string) string {
	return ticketRelPath + "\x00" + NormalizeCommand(cmd)
}

// LoadBreaker reads the breaker state for a project. A missing state file is an
// empty breaker, not an error.
func LoadBreaker(projectRoot string) (*Breaker, error) {
	b := &Breaker{
		path:    filepath.Join(projectRoot, filepath.FromSlash(StateFileRelPath)),
		entries: map[string]BreakerState{},
	}
	data, err := os.ReadFile(b.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return b, nil
		}
		return nil, fmt.Errorf("verify: reading breaker state %s: %w", StateFileRelPath, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return b, nil
	}
	if err := json.Unmarshal(data, &b.entries); err != nil {
		return nil, fmt.Errorf("verify: parsing breaker state %s: %w", StateFileRelPath, err)
	}
	if b.entries == nil {
		b.entries = map[string]BreakerState{}
	}
	return b, nil
}

// Entry returns the recorded state for key.
func (b *Breaker) Entry(key string) (BreakerState, bool) {
	state, ok := b.entries[key]
	return state, ok
}

// Save persists the breaker state.
func (b *Breaker) Save() error {
	if err := os.MkdirAll(filepath.Dir(b.path), 0o755); err != nil {
		return fmt.Errorf("verify: creating breaker state directory: %w", err)
	}
	data, err := json.MarshalIndent(b.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("verify: encoding breaker state: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(b.path, data, 0o644); err != nil {
		return fmt.Errorf("verify: writing breaker state %s: %w", StateFileRelPath, err)
	}
	return nil
}

// Check decides whether the run must be refused before any command executes.
//
// `reset` clears the key unconditionally. Otherwise, when the recorded count
// already reached maxFailures, a *changed* tree fingerprint auto-clears the key
// (the developer changed something, so the run is worth retrying); an unchanged
// tree keeps the breaker tripped and the command is refused.
//
// The fingerprint is only trusted when both sides are non-empty: an unknown
// fingerprint (a non-git directory, or a transient `git status`/`git diff`
// failure) proves nothing about the working tree, so it must not be read as
// "the source changed" and silently freshen a tripped breaker. When either side
// is empty the breaker stays tripped and only --reset-breaker clears it.
func (b *Breaker) Check(key, fingerprint string, maxFailures int, reset bool) CheckResult {
	if reset {
		delete(b.entries, key)
		return CheckResult{Reason: "reset"}
	}
	state, ok := b.entries[key]
	if !ok {
		return CheckResult{}
	}
	if maxFailures <= 0 {
		maxFailures = 3
	}
	if state.Count < maxFailures {
		return CheckResult{Count: state.Count}
	}
	if state.TreeFingerprint != "" && fingerprint != "" && state.TreeFingerprint != fingerprint {
		delete(b.entries, key)
		return CheckResult{Reason: "freshened"}
	}
	return CheckResult{Refused: true, Count: state.Count, Reason: "tripped"}
}

// PendingCount returns the failure count key would hold after one more
// failure, letting callers decide whether to write blocked evidence before the
// final tree fingerprint is recorded.
func (b *Breaker) PendingCount(key string) int {
	return b.entries[key].Count + 1
}

// RecordSuccess clears the counter for key (any successful run resets the
// consecutive-failure streak).
func (b *Breaker) RecordSuccess(key string) {
	delete(b.entries, key)
}

// RecordFailure increments the counter for key and reports whether the breaker
// is now tripped.
func (b *Breaker) RecordFailure(key, fingerprint, logRelPath string, exitCode, maxFailures int) (int, bool) {
	if maxFailures <= 0 {
		maxFailures = 3
	}
	state := b.entries[key]
	state.Count++
	state.LastExit = exitCode
	state.LastTS = time.Now().UTC().Format(time.RFC3339)
	state.LastLog = logRelPath
	state.TreeFingerprint = fingerprint
	b.entries[key] = state
	return state.Count, state.Count >= maxFailures
}

// TreeFingerprint hashes the HEAD commit plus working-tree state (`git rev-parse HEAD`,
// `git status --porcelain`, and `git diff HEAD`) so the breaker can tell "same broken tree"
// from "developer changed or committed something". Non-git directories and unreadable repos yield "".
func TreeFingerprint(projectRoot string) string {
	if !isGitWorkTree(projectRoot) {
		return ""
	}
	head := ""
	if out, err := gitOutput(projectRoot, "rev-parse", "HEAD"); err == nil {
		head = strings.TrimSpace(out)
	}
	status, err := gitOutput(projectRoot, "status", "--porcelain")
	if err != nil {
		return ""
	}
	diff := ""
	for _, args := range [][]string{{"diff", "HEAD"}, {"diff", "--cached"}, {"diff"}} {
		if out, diffErr := gitOutput(projectRoot, args...); diffErr == nil {
			diff = out
			break
		}
	}

	h := sha256.New()
	h.Write([]byte(head))
	h.Write([]byte{0})
	h.Write([]byte(status))
	h.Write([]byte{0})
	h.Write([]byte(diff))
	return hex.EncodeToString(h.Sum(nil))
}

func isGitWorkTree(dir string) bool {
	out, err := gitOutput(dir, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) == "true"
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}
