// Package verify implements the deterministic acceptance engine behind
// `flowforge verify`: direct command execution at the project root, raw output
// persistence under `.flowforge/verify-logs/`, single-line safe summaries,
// evidence quadruple write-back into a ticket's Changes section, and a
// consecutive-failure circuit breaker.
//
// The package is deliberately free of Cobra/CLI concerns so the engine can be
// unit-tested without a command tree; `internal/command/verify.go` only parses
// flags, resolves the project root, and maps results onto exit codes.
package verify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// MaxOutputBytes is the hard capture cap for merged child output. It keeps
	// a runaway command from exhausting memory while still recording far more
	// than any single-line summary needs.
	MaxOutputBytes = 1 << 20 // 1 MiB
	// MaxSummaryLen is the default summary width consumed by the ticket
	// evidence quadruple (`output:`), before the `(log: ...)` suffix.
	MaxSummaryLen = 200
	// logDirName is the repository-relative log directory.
	logDirName = ".flowforge/verify-logs"
)

// Options configures one command execution.
type Options struct {
	// ProjectRoot is the working directory for the child command and the base
	// for the repository-relative log path.
	ProjectRoot string
	// Feature is the log sub-directory name (proposal slug).
	Feature string
	// TicketStem is the log file prefix (ticket file name without extension).
	TicketStem string
	// Command is the argv to execute; it is never interpreted by a shell.
	Command []string
	// GitHead is the short HEAD hash captured before the command ran. It is
	// optional: when empty (non-Git workspace, empty repository) the log header
	// simply omits it.
	GitHead string
}

// Result is the observable outcome of one execution.
type Result struct {
	// Command is the space-joined argv that ran.
	Command string
	// ExitCode is the child's exit status (0 on success).
	ExitCode int
	// Output is the merged stdout+stderr capture, capped at MaxOutputBytes.
	Output string
	// Truncated reports whether output beyond the cap was dropped.
	Truncated bool
	// LogPath is the repository-relative path of the persisted raw log.
	LogPath string
	// Duration is the wall-clock run time.
	Duration time.Duration
}

// RunCommand executes opts.Command directly (no shell wrapper) in
// opts.ProjectRoot, merges stdout and stderr, and persists the captured output
// to `.flowforge/verify-logs/<feature>/<ticket-stem>-<YYYYMMDD-HHMMSS>.log`
// with a `cmd`/`cwd`/`ts`/`exit`/`duration` metadata header. When a second run
// finishes inside the same second the log name gets a `-N` suffix
// (`<ticket-stem>-<YYYYMMDD-HHMMSS>-1.log`, `-2`, ...), so every run's raw
// output stays addressable and nothing is overwritten.
func RunCommand(ctx context.Context, opts Options) (*Result, error) {
	if len(opts.Command) == 0 {
		return nil, errors.New("verify: no command to run")
	}
	if opts.ProjectRoot == "" {
		return nil, errors.New("verify: project root is required")
	}

	cmd := exec.CommandContext(ctx, opts.Command[0], opts.Command[1:]...)
	cmd.Dir = opts.ProjectRoot
	buf := &limitedBuffer{limit: MaxOutputBytes}
	cmd.Stdout = buf
	cmd.Stderr = buf

	start := time.Now()
	runErr := cmd.Run()
	duration := time.Since(start)

	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return nil, fmt.Errorf("verify: running %q: %w", strings.Join(opts.Command, " "), runErr)
		}
		exitCode = exitErr.ExitCode()
	}

	result := &Result{
		Command:   strings.Join(opts.Command, " "),
		ExitCode:  exitCode,
		Output:    buf.String(),
		Truncated: buf.truncated,
		Duration:  duration,
	}

	logPath, err := writeLog(opts, result, start)
	if err != nil {
		return nil, err
	}
	result.LogPath = logPath
	return result, nil
}

// writeLog persists the captured output with its metadata header and returns
// the repository-relative log path.
func writeLog(opts Options, result *Result, started time.Time) (string, error) {
	feature := opts.Feature
	if feature == "" {
		feature = "default"
	}
	stem := opts.TicketStem
	if stem == "" {
		stem = "ticket"
	}
	prefix := fmt.Sprintf("%s-%s", stem, started.Format("20060102-150405"))
	dirRel := filepath.ToSlash(filepath.Join(logDirName, feature))
	if err := os.MkdirAll(filepath.Join(opts.ProjectRoot, filepath.FromSlash(dirRel)), 0o755); err != nil {
		return "", fmt.Errorf("verify: creating log directory: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "cmd: %s\n", result.Command)
	fmt.Fprintf(&b, "cwd: %s\n", opts.ProjectRoot)
	fmt.Fprintf(&b, "ts: %s\n", started.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "exit: %d\n", result.ExitCode)
	fmt.Fprintf(&b, "duration: %s\n", result.Duration.Round(time.Millisecond))
	if opts.GitHead != "" {
		fmt.Fprintf(&b, "git_head: %s\n", opts.GitHead)
	}
	if result.Truncated {
		fmt.Fprintf(&b, "truncated: true (capture capped at %d bytes)\n", MaxOutputBytes)
	}
	b.WriteString("---\n")
	b.WriteString(result.Output)
	if result.Output != "" && !strings.HasSuffix(result.Output, "\n") {
		b.WriteString("\n")
	}

	file, relPath, err := createLogFile(opts.ProjectRoot, dirRel, prefix)
	if err != nil {
		return "", err
	}
	if _, err := file.WriteString(b.String()); err != nil {
		_ = file.Close()
		return "", fmt.Errorf("verify: writing log %s: %w", relPath, err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("verify: closing log %s: %w", relPath, err)
	}
	return relPath, nil
}

// createLogFile opens a fresh log file. Two runs finishing inside the same
// second would otherwise overwrite each other's evidence, so a numeric suffix
// keeps every run's raw output addressable while the documented
// `<stem>-<YYYYMMDD-HHMMSS>` prefix stays intact.
func createLogFile(projectRoot, dirRel, prefix string) (*os.File, string, error) {
	for attempt := 0; attempt < 1000; attempt++ {
		name := prefix + ".log"
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d.log", prefix, attempt)
		}
		relPath := filepath.ToSlash(filepath.Join(dirRel, name))
		absPath := filepath.Join(projectRoot, filepath.FromSlash(relPath))
		file, err := os.OpenFile(absPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return file, relPath, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, "", fmt.Errorf("verify: creating log %s: %w", relPath, err)
		}
	}
	return nil, "", fmt.Errorf("verify: no free log file name for %s in %s", prefix, dirRel)
}

// FormatSummary compresses raw command output into a single-line, non-empty
// value safe for the ticket evidence quadruple.
//
// It keeps the last meaningful output line (failures usually surface there),
// removes newlines, tabs and backticks, collapses whitespace runs, truncates
// the result to maxLen runes, and appends ` (log: <logRelPath>)` so a reader
// can always reach the verbatim output.
func FormatSummary(raw, logRelPath string, maxLen int) string {
	return FormatSummaryWithHead(raw, logRelPath, "", maxLen)
}

// FormatSummaryWithHead is FormatSummary plus the fixed point the run happened
// at: when headSHA is non-empty the summary becomes
// `<line> [head=<sha>] (log: <logRelPath>)`, so the evidence quadruple names the
// exact commit the verification result belongs to. An empty headSHA keeps the
// original FormatSummary output byte for byte.
func FormatSummaryWithHead(raw, logRelPath, headSHA string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = MaxSummaryLen
	}

	line := lastMeaningfulLine(raw)
	line = sanitizeOneLine(line)
	line = truncateRunes(line, maxLen)
	if line == "" {
		line = "(no output)"
	}
	if headSHA != "" {
		line += " [head=" + headSHA + "]"
	}
	if logRelPath == "" {
		return line
	}
	return line + " (log: " + logRelPath + ")"
}

// lastMeaningfulLine returns the last non-blank line of raw.
func lastMeaningfulLine(raw string) string {
	lines := strings.Split(raw, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// sanitizeOneLine strips characters that would break the single-line evidence
// contract and collapses the remaining whitespace runs.
func sanitizeOneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "`", "")
	return strings.Join(strings.Fields(s), " ")
}

// truncateRunes cuts s to at most maxLen runes.
func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

// ParseCommandArgv converts a verify_cmd string into an argv slice. Simple
// commands run directly without a shell; commands containing shell
// metacharacters fall back to sh -c (cmd /C on Windows).
func ParseCommandArgv(cmdStr string) []string {
	cmdStr = strings.TrimSpace(cmdStr)
	if cmdStr == "" {
		return nil
	}
	if strings.ContainsAny(cmdStr, "|&;><$=") {
		if runtime.GOOS == "windows" {
			return []string{"cmd", "/C", cmdStr}
		}
		return []string{"sh", "-c", cmdStr}
	}
	var args []string
	var cur strings.Builder
	var quote rune
	escaped := false
	for _, r := range cmdStr {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' {
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}

// FeatureForTicket derives the log sub-directory name from a ticket path such
// as `<docs>/proposals/<YYYY>/<MM>/<feature>/tickets/01-slug.md` or legacy
// `<docs>/proposals/<feature>/issues/01-slug.md`, falling back to "default".
func FeatureForTicket(ticketPath string) string {
	dir := filepath.Dir(filepath.Clean(ticketPath))
	base := filepath.Base(dir)
	if base != "issues" && base != "tickets" {
		return "default"
	}
	feature := filepath.Base(filepath.Dir(dir))
	if feature == "" || feature == "." || feature == string(filepath.Separator) {
		return "default"
	}
	return feature
}

// TicketStem derives the log file prefix from a ticket path.
func TicketStem(ticketPath string) string {
	base := filepath.Base(ticketPath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// limitedBuffer accumulates writes up to limit bytes and silently discards the
// remainder while still reporting a fully consumed write, so the child process
// never blocks or sees a short write.
type limitedBuffer struct {
	mu        sync.Mutex
	buf       strings.Builder
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		b.truncated = true
		return len(p), nil
	}
	if len(p) > remaining {
		b.buf.Write(p[:remaining])
		b.truncated = true
		return len(p), nil
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
