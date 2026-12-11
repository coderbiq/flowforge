package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/tracker"
	"flowforge/internal/verify"
)

// verifyTicketBody is the minimal executable ticket used by the verify CLI
// tests: a Changes block with three unchecked items, a Write set line (so the
// tracker's evidence diagnostics run) and a later section that must never be
// touched by the writer.
const verifyTicketBody = `---
flowforge:
  schema: 1
  role: ticket
---

# 01: Verify sample

**Blocked by:** None
**Status:** open
**Mode:** lightweight

## Delivery

Runs a verification command and records the evidence.

## Changes

- [ ] 1. First thing.
- [ ] 2. Second thing.
- [ ] 3. Third thing.

## Constraints

- must not break existing CLI signatures

- Write set: ` + "`internal/foo/`" + `

## Done and verify

- go test ./internal/foo
`

type verifyFixture struct {
	root        string
	ticketRel   string
	ticketPath  string
	artifactRel string
}

func newVerifyFixture(t *testing.T) verifyFixture {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("POSIX shell required")
	}

	root := t.TempDir()
	writeCommandFile(t, filepath.Join(root, ".flowforge", "config.yaml"), "version: 1\ndocs_dir: ff-wiki\n")

	ticketRel := "ff-wiki/proposals/demo/issues/01-sample.md"
	ticketPath := filepath.Join(root, filepath.FromSlash(ticketRel))
	writeCommandFile(t, ticketPath, verifyTicketBody)

	artifactRel := "internal/foo/foo.go"
	writeCommandFile(t, filepath.Join(root, filepath.FromSlash(artifactRel)), "package foo\n")

	withWorkingDir(t, root)
	return verifyFixture{root: root, ticketRel: ticketRel, ticketPath: ticketPath, artifactRel: artifactRel}
}

func (f verifyFixture) execute(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := NewRootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(append([]string{"verify"}, args...))
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func (f verifyFixture) read(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(f.ticketPath)
	if err != nil {
		t.Fatalf("reading ticket: %v", err)
	}
	return string(data)
}

func TestVerifyMissingGitFailsClosed(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available for repository setup")
	}
	shellPath, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("POSIX shell required")
	}
	shellPath, err = filepath.Abs(shellPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build outside the test repository before removing git from PATH; invoke
	// both the CLI and its command by absolute path after PATH is restricted.
	cliPath := filepath.Join(t.TempDir(), "flowforge")
	build := exec.Command("go", "build", "-o", cliPath, "../../cmd/flowforge")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building verify CLI: %v\n%s", err, out)
	}

	for _, override := range []bool{false, true} {
		name := "without override"
		if override {
			name = "with override"
		}
		t.Run(name, func(t *testing.T) {
			f := newVerifyFixture(t)
			gitInit(t, f.root)
			before := f.read(t)
			args := []string{"verify", f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check"}
			if override {
				args = append(args, "--allow-outside-writeset")
			}
			args = append(args, "--", shellPath, "-c", ": > command-ran")
			cmd := exec.Command(cliPath, args...)
			cmd.Dir = f.root
			cmd.Env = append(os.Environ(), "PATH="+t.TempDir())
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			runErr := cmd.Run()
			if exitErr, ok := runErr.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
				t.Errorf("missing Git CLI exit = %v, want exit 1 (stdout: %q stderr: %q)", runErr, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), "inspect") || !strings.Contains(stderr.String(), "git rev-parse") {
				t.Errorf("stderr must identify Git identity probe failure: %q", stderr.String())
			}
			if _, statErr := os.Stat(filepath.Join(f.root, "command-ran")); !os.IsNotExist(statErr) {
				t.Errorf("command must not run when Git cannot be probed: %v", statErr)
			}
			if got := f.read(t); got != before || !strings.Contains(got, "- [ ] 1. First thing.") {
				t.Errorf("inspection failure must leave Change unchecked and ticket untouched:\n%s", got)
			}
		})
	}
}

func TestVerifyWorkspaceInspectionFailure(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	for _, override := range []bool{false, true} {
		name := "before command"
		if override {
			name = "before command with override"
		}
		t.Run(name, func(t *testing.T) {
			f := newVerifyFixture(t)
			gitInit(t, f.root)
			writeCommandFile(t, filepath.Join(f.root, ".git/index"), "broken-index\n")
			before := f.read(t)
			args := []string{f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check"}
			if override {
				args = append(args, "--allow-outside-writeset")
			}
			args = append(args, "--json", "--", "sh", "-c", "touch command-ran")
			stdout, stderr, err := f.execute(t, args...)
			if got := ExitCode(err); got != 1 {
				t.Fatalf("pre-run inspection ExitCode = %d, want 1 (stdout: %q stderr: %q err: %v)", got, stdout, stderr, err)
			}
			if _, statErr := os.Stat(filepath.Join(f.root, "command-ran")); !os.IsNotExist(statErr) {
				t.Fatalf("command must not run after pre-run inspection failure: %v", statErr)
			}
			if got := f.read(t); got != before {
				t.Fatalf("pre-run failure must leave ticket and Change untouched:\n%s", got)
			}
			logs, globErr := filepath.Glob(filepath.Join(f.root, ".flowforge/verify-logs/demo/*.log"))
			if globErr != nil || len(logs) != 0 {
				t.Fatalf("pre-run failure must not write command logs: %v (%v)", logs, globErr)
			}
			if !strings.Contains(stderr, "git status") {
				t.Fatalf("pre-run stderr must identify failed git status: %q (err: %v)", stderr, err)
			}
		})
	}

	t.Run("after command resets previous check", func(t *testing.T) {
		f := newVerifyFixture(t)
		gitInit(t, f.root)
		_, stderr, err := f.execute(t, f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
			"--check", "--", "sh", "-c", "echo first-pass")
		if err != nil {
			t.Fatalf("initial successful check: %v (stderr: %s)", err, stderr)
		}
		if !strings.Contains(f.read(t), "- [x] 1. First thing.") {
			t.Fatal("fixture must start with Change 1 checked")
		}
		beforeLogs, globErr := filepath.Glob(filepath.Join(f.root, ".flowforge/verify-logs/demo/*.log"))
		if globErr != nil || len(beforeLogs) != 1 {
			t.Fatalf("initial verification must leave one command log: %v (%v)", beforeLogs, globErr)
		}
		stdout, stderr, err := f.execute(t, f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
			"--check", "--allow-outside-writeset", "--json", "--", "sh", "-c", "printf 'broken-index\\n' > .git/index; echo command-finished")
		if got := ExitCode(err); got != 1 {
			t.Fatalf("post-run inspection ExitCode = %d, want 1 (stdout: %q stderr: %q err: %v)", got, stdout, stderr, err)
		}
		logs, globErr := filepath.Glob(filepath.Join(f.root, ".flowforge/verify-logs/demo/*.log"))
		if globErr != nil || len(logs) != 2 {
			t.Fatalf("post-run failure must preserve command log: %v (%v)", logs, globErr)
		}
		var postLog string
		for _, logPath := range logs {
			body, readErr := os.ReadFile(logPath)
			if readErr != nil {
				t.Fatalf("reading command log %s: %v", logPath, readErr)
			}
			if strings.Contains(string(body), "command-finished") {
				postLog = logPath
			}
		}
		if postLog == "" {
			t.Fatalf("post-run log must contain command output: %v", logs)
		}
		body := f.read(t)
		if !strings.Contains(body, "- [ ] 1. First thing.") || strings.Contains(body, "- [x] 1. First thing.") {
			t.Fatalf("post-run inspection failure must reset the previous check:\n%s", body)
		}
		if !strings.Contains(body, filepath.Base(postLog)) ||
			!strings.Contains(strings.ToLower(body), "inspect") && !strings.Contains(body, "无法核验") {
			t.Fatalf("post-run failure must record inspection failure and retained log in ticket evidence:\n%s", body)
		}
		if !strings.Contains(stderr, "git status") {
			t.Fatalf("post-run stderr must identify failed git status: %q (err: %v)", stderr, err)
		}
	})
}

func TestVerifyOutsidePathsOutputChannels(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	for _, tc := range []struct {
		name string
		json bool
	}{
		{name: "text"},
		{name: "JSON", json: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVerifyFixture(t)
			gitInit(t, f.root)
			writeCommandFile(t, filepath.Join(f.root, "README.md"), "outside\n")
			args := []string{f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check"}
			if tc.json {
				args = append(args, "--json")
			}
			args = append(args, "--", "sh", "-c", "echo ok")
			stdout, stderr, err := f.execute(t, args...)
			if got := ExitCode(err); got != 4 {
				t.Fatalf("outside Write set ExitCode = %d, want 4 (stdout: %q stderr: %q)", got, stdout, stderr)
			}
			if !strings.Contains(stderr, "README.md") {
				t.Fatalf("stderr must list outside path: %q", stderr)
			}
			if tc.json {
				var payload map[string]any
				if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
					t.Fatalf("JSON stdout: %v (%q)", err, stdout)
				}
				paths, ok := payload["out_of_write_set"].([]any)
				if !ok || !containsJSONPath(paths, "README.md") {
					t.Fatalf("JSON stdout must retain out_of_write_set path: %v", payload["out_of_write_set"])
				}
			} else if strings.Contains(stdout, "README.md") {
				t.Fatalf("text stdout must not list outside path: %q", stdout)
			}
			if !strings.Contains(f.read(t), "- [ ] 1. First thing.") {
				t.Fatalf("outside Write set must keep Change unchecked:\n%s", f.read(t))
			}
		})
	}
}

func TestVerifyWriteSetViolationBlocksCheckAndExitsFour(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	for _, tc := range []struct {
		name           string
		initiallyCheck bool
		command        string
		wantCode       int
	}{
		{name: "unchecked and command creates leak", command: "mkdir -p internal/other; echo leak > internal/other/leak.go; echo passed", wantCode: 4},
		{name: "previous check reset by tracked edit", initiallyCheck: true, command: "echo passed", wantCode: 4},
		{name: "command failure precedes violation", command: "mkdir -p internal/other; echo leak > internal/other/leak.go; exit 7", wantCode: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVerifyFixture(t)
			writeCommandFile(t, filepath.Join(f.root, "README.md"), "original tracked source\n")
			gitInit(t, f.root)
			if tc.initiallyCheck {
				if _, stderr, err := f.execute(t, f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
					"--check", "--", "sh", "-c", "echo first-pass"); err != nil {
					t.Fatalf("initial successful check: %v (stderr: %s)", err, stderr)
				}
				if !strings.Contains(f.read(t), "- [x] 1. First thing.") {
					t.Fatal("fixture's first verification must check Change 1")
				}
				writeCommandFile(t, filepath.Join(f.root, "README.md"), "outside tracked source\n")
			}
			wantPath := "internal/other/leak.go"
			if tc.initiallyCheck {
				wantPath = "README.md"
			}
			stdout, stderr, err := f.execute(t, f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
				"--check", "--json", "--", "sh", "-c", tc.command)
			if got := ExitCode(err); got != tc.wantCode {
				t.Fatalf("ExitCode = %d, want %d (stdout: %s stderr: %s)", got, tc.wantCode, stdout, stderr)
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
				t.Fatalf("stdout must be only JSON: %v (%q)", err, stdout)
			}
			if checked, ok := payload["checked"].([]any); !ok || len(checked) != 0 {
				t.Fatalf("checked = %v, want empty", payload["checked"])
			}
			out, ok := payload["out_of_write_set"].([]any)
			if !ok || !containsJSONPath(out, wantPath) {
				t.Fatalf("out_of_write_set = %v, missing %q", payload["out_of_write_set"], wantPath)
			}
			if !strings.Contains(stderr, wantPath) || !strings.Contains(stderr, "--allow-outside-writeset") {
				t.Fatalf("stderr must identify violation and override: %q", stderr)
			}
			if !strings.Contains(f.read(t), "- [ ] 1. First thing.") {
				t.Fatalf("violation must reset or leave Change 1 unchecked:\n%s", f.read(t))
			}
		})
	}
}

func TestVerifyAllowOutsideWriteSetOverride(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	f := newVerifyFixture(t)
	gitInit(t, f.root)
	writeCommandFile(t, filepath.Join(f.root, "internal/other/leak.go"), "package other\n")
	stdout, stderr, err := f.execute(t, f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
		"--check", "--allow-outside-writeset", "--json", "--", "sh", "-c", "echo passed")
	if got := ExitCode(err); got != 0 {
		t.Fatalf("override ExitCode = %d, want 0 (stdout: %s stderr: %s)", got, stdout, stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout must be JSON: %v (%q)", err, stdout)
	}
	if checked, ok := payload["checked"].([]any); !ok || len(checked) != 1 || checked[0] != float64(1) {
		t.Fatalf("checked = %v, want [1]", payload["checked"])
	}
	out, ok := payload["out_of_write_set"].([]any)
	if !ok || !containsJSONPath(out, "internal/other/leak.go") {
		t.Fatalf("override must still report out_of_write_set for audit: %v", payload["out_of_write_set"])
	}
	if !strings.Contains(f.read(t), "- [x] 1. First thing.") {
		t.Fatalf("override must allow checking Change 1:\n%s", f.read(t))
	}
}

func TestVerifyGitHeadRecordedInSummaryLogAndJSON(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	f := newVerifyFixture(t)
	gitInit(t, f.root)
	headCmd := exec.Command("git", "-c", "commit.gpgsign=false", "rev-parse", "--short", "HEAD")
	headCmd.Dir = f.root
	headBytes, err := headCmd.Output()
	if err != nil {
		t.Fatalf("reading setup commit: %v", err)
	}
	head := strings.TrimSpace(string(headBytes))
	writeCommandFile(t, filepath.Join(f.root, filepath.FromSlash(f.artifactRel)), "package foo\n// in Write set\n")
	writeCommandFile(t, filepath.Join(f.root, "ff-wiki/proposals/demo/journal.md"), "journal\n")
	writeCommandFile(t, filepath.Join(f.root, ".flowforge/verify-logs/demo/previous.log"), "prior run\n")

	stdout, stderr, err := f.execute(t, f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
		"--check", "--json", "--", "sh", "-c", "echo passed")
	if got := ExitCode(err); got != 0 {
		t.Fatalf("allowed dirty workspace ExitCode = %d, want 0 (stdout: %s stderr: %s)", got, stdout, stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout must be only JSON: %v (%q)", err, stdout)
	}
	if payload["git_head"] != head {
		t.Fatalf("git_head = %v, want %q", payload["git_head"], head)
	}
	if payload["git_dirty"] != true {
		t.Fatalf("git_dirty = %v, want true", payload["git_dirty"])
	}
	if out, ok := payload["out_of_write_set"].([]any); !ok || len(out) != 0 {
		t.Fatalf("allowed changes should have no out_of_write_set: %v", payload["out_of_write_set"])
	}
	if checked, ok := payload["checked"].([]any); !ok || len(checked) != 1 || checked[0] != float64(1) {
		t.Fatalf("checked = %v, want [1]", payload["checked"])
	}
	logRel, ok := payload["log"].(string)
	if !ok {
		t.Fatalf("log = %v, want path", payload["log"])
	}
	logBytes, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(logRel)))
	if err != nil {
		t.Fatalf("reading verify log: %v", err)
	}
	if !strings.Contains(string(logBytes), "git_head: "+head+"\n") {
		t.Fatalf("log header missing git_head: %s", logBytes)
	}
	anchor := "passed [head=" + head + "] (log: " + logRel + ")"
	if summary, ok := payload["summary"].(string); !ok || !strings.Contains(summary, anchor) || !strings.Contains(f.read(t), "  - output: "+anchor) {
		t.Fatalf("ticket and JSON summary must carry the pre-run HEAD %q (ticket: %s, JSON: %v)", head, f.read(t), payload["summary"])
	}
	if stderr != "" {
		t.Fatalf("allowed changes should not print a violation on stderr: %q", stderr)
	}
}

func containsJSONPath(paths []any, want string) bool {
	for _, path := range paths {
		if path == want {
			return true
		}
	}
	return false
}

func TestVerifySuccessChecksChangesAndWritesLog(t *testing.T) {
	f := newVerifyFixture(t)

	stdout, stderr, err := f.execute(t,
		f.ticketRel, "--changes", "1-2", "--artifact", f.artifactRel, "--check",
		"--", "sh", "-c", "echo verify-ok; echo noise >&2",
	)
	if err != nil {
		t.Fatalf("verify returned error: %v (stderr: %s)", err, stderr)
	}
	if code := ExitCode(err); code != 0 {
		t.Fatalf("ExitCode = %d, want 0", code)
	}
	if !strings.Contains(stdout, "verify: sh -c") {
		t.Fatalf("stdout should report the run, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "checked: 1, 2") {
		t.Fatalf("stdout should report the checked Changes, got:\n%s", stdout)
	}

	body := f.read(t)
	if !strings.Contains(body, "- [x] 1. First thing.") || !strings.Contains(body, "- [x] 2. Second thing.") {
		t.Fatalf("Changes 1-2 were not checked:\n%s", body)
	}
	if !strings.Contains(body, "- [ ] 3. Third thing.") {
		t.Fatalf("Change 3 must stay unchecked:\n%s", body)
	}
	if !strings.Contains(body, "  - exit: 0") || !strings.Contains(body, "  - artifact: "+f.artifactRel) {
		t.Fatalf("quadruple incomplete:\n%s", body)
	}
	if !strings.Contains(body, "- must not break existing CLI signatures") {
		t.Fatalf("## Constraints content must be preserved:\n%s", body)
	}

	logs, err := filepath.Glob(filepath.Join(f.root, ".flowforge", "verify-logs", "demo", "01-sample-*.log"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("expected one log file under .flowforge/verify-logs/demo, got %v (err: %v)", logs, err)
	}
}

func TestVerifyJSONGoesToStdout(t *testing.T) {
	f := newVerifyFixture(t)

	stdout, stderr, err := f.execute(t,
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check", "--json",
		"--", "sh", "-c", "echo json-ok",
	)
	if err != nil {
		t.Fatalf("verify returned error: %v (stderr: %s)", err, stderr)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout is not valid JSON (%v): %q", err, stdout)
	}
	if payload["exit_code"] != float64(0) {
		t.Fatalf("exit_code = %v, want 0", payload["exit_code"])
	}
	if payload["tripped"] != false {
		t.Fatalf("tripped = %v, want false", payload["tripped"])
	}
	checked, ok := payload["checked"].([]any)
	if !ok || len(checked) != 1 || checked[0] != float64(1) {
		t.Fatalf("checked = %v, want [1]", payload["checked"])
	}
	logPath, _ := payload["log"].(string)
	if !strings.Contains(logPath, ".flowforge/verify-logs/demo/01-sample-") {
		t.Fatalf("log = %q, want a verify-logs path", logPath)
	}
	if strings.Contains(stderr, "json-ok") {
		t.Fatalf("summary leaked to stderr: %s", stderr)
	}
}

func TestVerifyNonZeroExitKeepsUncheckedWithExitTwo(t *testing.T) {
	f := newVerifyFixture(t)

	stdout, stderr, err := f.execute(t,
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check",
		"--", "sh", "-c", "echo boom >&2; exit 7",
	)
	if code := ExitCode(err); code != 2 {
		t.Fatalf("ExitCode = %d, want 2 (err: %v, stderr: %s)", code, err, stderr)
	}
	if !strings.Contains(stdout, "exit:    7") {
		t.Fatalf("stdout should report exit 7, got:\n%s", stdout)
	}

	body := f.read(t)
	if strings.Contains(body, "- [x] 1. First thing.") {
		t.Fatalf("a non-zero command must never check off a Change:\n%s", body)
	}
	if !strings.Contains(body, "  - exit: 7") {
		t.Fatalf("non-zero exit must still be recorded:\n%s", body)
	}
}

func TestVerifyBreakerTripsAfterThreeFailuresAndRefusesFourth(t *testing.T) {
	f := newVerifyFixture(t)
	marker := filepath.Join(f.root, "runs.txt")
	args := []string{
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check",
		"--", "sh", "-c", "echo run >> runs.txt; echo boom >&2; exit 7",
	}

	for i := 1; i <= 2; i++ {
		_, stderr, err := f.execute(t, args...)
		if code := ExitCode(err); code != 2 {
			t.Fatalf("run %d ExitCode = %d, want 2 (stderr: %s)", i, code, stderr)
		}
	}

	stdout, stderr, err := f.execute(t, args...)
	if code := ExitCode(err); code != 3 {
		t.Fatalf("third run ExitCode = %d, want 3 (stdout: %s stderr: %s)", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "circuit breaker tripped") {
		t.Fatalf("third run should explain the trip on stderr, got: %s", stderr)
	}
	body := f.read(t)
	if !strings.Contains(body, "## Blocked evidence") ||
		!strings.Contains(body, "- consecutive_failures: 3 (threshold 3)") ||
		!strings.Contains(body, "- log: .flowforge/verify-logs/demo/") {
		t.Fatalf("third run should append blocked evidence:\n%s", body)
	}

	stdout, stderr, err = f.execute(t, args...)
	if code := ExitCode(err); code != 3 {
		t.Fatalf("fourth run ExitCode = %d, want 3 (stdout: %s stderr: %s)", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "circuit breaker tripped") {
		t.Fatalf("refusal should be reported on stderr, got: %s", stderr)
	}
	if strings.Contains(stdout, "circuit breaker tripped") {
		t.Fatalf("breaker diagnostics must not go to stdout, got: %s", stdout)
	}

	runs, readErr := os.ReadFile(marker)
	if readErr != nil {
		t.Fatalf("reading marker: %v", readErr)
	}
	if got := strings.Count(string(runs), "run\n"); got != 3 {
		t.Fatalf("command executed %d times, want 3 (the fourth call must be refused)", got)
	}
}

func TestVerifyResetBreakerRecovers(t *testing.T) {
	f := newVerifyFixture(t)
	marker := filepath.Join(f.root, "runs.txt")
	args := []string{
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
		"--", "sh", "-c", "echo run >> runs.txt; exit 7",
	}

	for i := 0; i < 3; i++ {
		if _, _, err := f.execute(t, args...); ExitCode(err) == 0 {
			t.Fatalf("run %d unexpectedly succeeded", i+1)
		}
	}

	stdout, stderr, err := f.execute(t, append([]string{"--reset-breaker"}, args...)...)
	if code := ExitCode(err); code != 2 {
		t.Fatalf("--reset-breaker run ExitCode = %d, want 2 (stdout: %s stderr: %s)", code, stdout, stderr)
	}

	runs, readErr := os.ReadFile(marker)
	if readErr != nil {
		t.Fatalf("reading marker: %v", readErr)
	}
	if got := strings.Count(string(runs), "run\n"); got != 4 {
		t.Fatalf("command executed %d times, want 4 (reset must re-run it)", got)
	}
}

func TestVerifyBreakerRecoversAfterWorkingTreeChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	f := newVerifyFixture(t)
	gitInit(t, f.root)

	marker := filepath.Join(f.root, "runs.txt")
	args := []string{
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
		"--", "sh", "-c", "echo run >> runs.txt; exit 7",
	}
	for i := 0; i < 3; i++ {
		if _, _, err := f.execute(t, args...); ExitCode(err) == 0 {
			t.Fatalf("run %d unexpectedly succeeded", i+1)
		}
	}
	if _, stderr, err := f.execute(t, args...); ExitCode(err) != 3 || !strings.Contains(stderr, "circuit breaker tripped") {
		t.Fatalf("expected a refusal before the tree changed (exit %d, stderr %s)", ExitCode(err), stderr)
	}

	// A real source edit must refresh the tripped breaker.
	writeCommandFile(t, filepath.Join(f.root, filepath.FromSlash(f.artifactRel)), "package foo\n\n// changed\n")
	stdout, stderr, err := f.execute(t, args...)
	if code := ExitCode(err); code != 2 {
		t.Fatalf("after a tree change ExitCode = %d, want 2 (stdout: %s stderr: %s)", code, stdout, stderr)
	}

	runs, readErr := os.ReadFile(marker)
	if readErr != nil {
		t.Fatalf("reading marker: %v", readErr)
	}
	if got := strings.Count(string(runs), "run\n"); got != 4 {
		t.Fatalf("command executed %d times, want 4 (tree change must refresh the breaker)", got)
	}
}

func TestVerifyMissingChangeNumberExitsOneWithoutTouchingTicket(t *testing.T) {
	f := newVerifyFixture(t)
	before := f.read(t)

	_, _, err := f.execute(t,
		f.ticketRel, "--changes", "99", "--artifact", f.artifactRel, "--check",
		"--", "sh", "-c", "echo should-not-run",
	)
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode = %d, want 1 (err: %v)", code, err)
	}
	if got := f.read(t); got != before {
		t.Fatalf("ticket must stay byte-identical when a Change number is missing:\n%s", got)
	}
}

func TestVerifyMissingArtifactExitsOneWithoutTouchingTicket(t *testing.T) {
	f := newVerifyFixture(t)
	before := f.read(t)

	_, _, err := f.execute(t,
		f.ticketRel, "--changes", "1", "--artifact", "nonexistent.go", "--check",
		"--", "sh", "-c", "echo ok",
	)
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode = %d, want 1 (err: %v)", code, err)
	}
	if got := f.read(t); got != before {
		t.Fatalf("ticket must stay byte-identical when the artifact is missing:\n%s", got)
	}
}

func TestVerifyWithoutCheckResetsCheckedChange(t *testing.T) {
	f := newVerifyFixture(t)

	if _, stderr, err := f.execute(t,
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check",
		"--", "sh", "-c", "echo first-ok",
	); err != nil {
		t.Fatalf("the --check run returned error: %v (stderr: %s)", err, stderr)
	}
	if body := f.read(t); !strings.Contains(body, "- [x] 1. First thing.") {
		t.Fatalf("Change 1 should be checked after the --check run:\n%s", body)
	}

	// exit 0 but no --check: the checkbox is recomputed from this run alone, so
	// the Change goes back to `- [ ]` while the quadruple is refreshed.
	stdout, stderr, err := f.execute(t,
		f.ticketRel, "--changes", "1", "--artifact", f.artifactRel,
		"--", "sh", "-c", "echo second-ok",
	)
	if code := ExitCode(err); code != 0 {
		t.Fatalf("ExitCode = %d, want 0 (stdout: %s stderr: %s)", code, stdout, stderr)
	}

	body := f.read(t)
	if !strings.Contains(body, "- [ ] 1. First thing.") {
		t.Fatalf("an exit 0 run without --check must reset the checkbox to `- [ ]`:\n%s", body)
	}
	if !strings.Contains(body, "second-ok") {
		t.Fatalf("the quadruple must be refreshed for the run without --check:\n%s", body)
	}
	if strings.Contains(body, "first-ok") {
		t.Fatalf("the previous run's output must be replaced:\n%s", body)
	}
	if !strings.Contains(body, "  - exit: 0") || !strings.Contains(body, "  - artifact: "+f.artifactRel) {
		t.Fatalf("quadruple incomplete after the reset:\n%s", body)
	}
	if !strings.Contains(body, "- must not break existing CLI signatures") {
		t.Fatalf("`## Constraints` must stay intact:\n%s", body)
	}
}

func TestVerifyRejectsAbsoluteArtifactPath(t *testing.T) {
	cases := []struct {
		name     string
		artifact func(f verifyFixture) string
	}{
		{name: "absolute", artifact: func(f verifyFixture) string {
			return filepath.Join(f.root, filepath.FromSlash(f.artifactRel))
		}},
		{name: "escapes the project", artifact: func(verifyFixture) string {
			return "../../../outside.go"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newVerifyFixture(t)
			before := f.read(t)
			marker := filepath.Join(f.root, "runs.txt")

			stdout, stderr, err := f.execute(t,
				f.ticketRel, "--changes", "1", "--artifact", tc.artifact(f), "--check",
				"--", "sh", "-c", "echo run >> runs.txt; echo should-not-run",
			)
			if code := ExitCode(err); code != 1 {
				t.Fatalf("ExitCode = %d, want 1 (stdout: %s stderr: %s)", code, stdout, stderr)
			}
			if err == nil || !strings.Contains(err.Error(), "must be a repository-relative path inside the project") {
				t.Fatalf("the error must explain the artifact requirement, got: %v", err)
			}
			if got := f.read(t); got != before {
				t.Fatalf("ticket must stay byte-identical when --artifact is rejected:\n%s", got)
			}
			if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("the verification command must not run when --artifact is rejected (marker err: %v)", statErr)
			}
		})
	}
}

func TestVerifyLeavesNoEvidenceDiagnostics(t *testing.T) {
	f := newVerifyFixture(t)

	if _, stderr, err := f.execute(t,
		f.ticketRel, "--changes", "1-3", "--artifact", f.artifactRel, "--check",
		"--", "sh", "-c", "echo ok",
	); err != nil {
		t.Fatalf("verify returned error: %v (stderr: %s)", err, stderr)
	}

	proposalsDir := filepath.Join(f.root, "ff-wiki", "proposals")
	catalog, err := tracker.DiscoverArtifactsWithConfig(proposalsDir, tracker.Options{})
	if err != nil {
		t.Fatalf("discovering catalog: %v", err)
	}
	for _, diagnostic := range catalog.Diagnostics {
		if strings.HasPrefix(string(diagnostic.Code), "evidence-") {
			t.Fatalf("unexpected evidence diagnostic after a successful verify: %s - %s", diagnostic.Code, diagnostic.Message)
		}
	}
}

func TestVerifyRejectsMissingChangesFlag(t *testing.T) {
	f := newVerifyFixture(t)

	_, _, err := f.execute(t, f.ticketRel, "--artifact", f.artifactRel, "--", "sh", "-c", "echo ok")
	if err == nil {
		t.Fatal("expected an error when --changes is missing")
	}
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode = %d, want 1", code)
	}
}

func TestExitCodeMapsErrors(t *testing.T) {
	if got := ExitCode(nil); got != 0 {
		t.Fatalf("ExitCode(nil) = %d, want 0", got)
	}
	if got := ExitCode(errors.New("boom")); got != 1 {
		t.Fatalf("ExitCode(generic) = %d, want 1", got)
	}
	if got := ExitCode(&ExitError{Code: 2, Err: errors.New("cmd failed")}); got != 2 {
		t.Fatalf("ExitCode(ExitError 2) = %d, want 2", got)
	}
	wrapped := errors.Join(errors.New("outer"), &ExitError{Code: 3, Err: errors.New("tripped")})
	if got := ExitCode(wrapped); got != 3 {
		t.Fatalf("ExitCode(wrapped ExitError 3) = %d, want 3", got)
	}
	if err := (&ExitError{Code: 2, Err: errors.New("inner")}); !strings.Contains(err.Error(), "inner") {
		t.Fatalf("ExitError should expose its cause, got %q", err.Error())
	}
	if got := ExitCode(&ExitError{Code: exitCodeConvergenceCap, Err: errors.New("convergence cap")}); got != 5 {
		t.Fatalf("ExitCode(exitCodeConvergenceCap) = %d, want 5", got)
	}
}

func TestVerifyConvergenceCapGate(t *testing.T) {
	buildTicket := func(waiver, extraChanges, reviewSection string) string {
		fm := "---\nflowforge:\n  schema: 1\n  role: ticket\n"
		if waiver != "" {
			fm += "  waivers:\n" + waiver
		}
		fm += "---\n\n"
		return fm + "# 01: Verify convergence sample\n\n" +
			"**Blocked by:** None\n**Status:** open\n**Mode:** lightweight\n\n" +
			"## Delivery\n\nRuns a verification command and records the evidence.\n\n" +
			"## Changes\n\n- [ ] 1. First thing.\n" + extraChanges + "\n" +
			"## Constraints\n\n- must not break existing CLI signatures\n- Write set: `internal/foo/`\n\n" +
			"## Done and verify\n\n- go test ./internal/foo\n\n" +
			reviewSection
	}

	var elevenFixesBuilder strings.Builder
	for i := 2; i <= 12; i++ {
		elevenFixesBuilder.WriteString(fmt.Sprintf("- [ ] %d. Fix: repair item %d\n", i, i))
	}
	elevenFixes := elevenFixesBuilder.String()

	sixFixes := "- [ ] 2. Fix: one\n- [ ] 3. Fix: two\n- [ ] 4. Fix: three\n- [ ] 5. Fix: four\n- [ ] 6. Fix: five\n- [ ] 7. Fix: six\n"

	cases := []struct {
		name          string
		ticketBody    string
		wantGapCode   string
	}{
		{
			name: "review-round-cap-with-interleaved-impl-note",
			ticketBody: buildTicket("", "- [ ] 2. Fix: repair round two\n",
				"## Review rounds\n\n### Round 1\n\n- axis: standards\n\n"+
					"## Implementation note — Fix 2\n\n- updated\n\n"+
					"### Round 2\n\n- axis: standards\n"),
			wantGapCode: "review-round-cap",
		},
		{
			name: "round0-recheck-cap",
			ticketBody: buildTicket("", "- [ ] 2. Fix: close round 0\n",
				"## Review rounds\n\n### Round 0\n\n- partial\n\n### Round 0 (recheck 1)\n\n- partial\n\n### Round 0 (recheck 2)\n\n- partial\n"),
			wantGapCode: "round0-recheck-cap",
		},
		{
			name: "fix-change-cap",
			ticketBody: buildTicket("", elevenFixes,
				"## Review rounds\n\n### Round 1\n\n- axis: standards\n"),
			wantGapCode: "fix-change-cap",
		},
		{
			name: "blanket-star-waiver-rejected",
			ticketBody: buildTicket(
				"    - {diagnostic: review-round-cap, target: '*', reason: \"blanket\"}\n",
				"- [ ] 2. Fix: repair round two\n",
				"## Review rounds\n\n### Round 1\n\n### Round 2\n",
			),
			wantGapCode: "review-round-cap",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newVerifyFixture(t)
			writeCommandFile(t, f.ticketPath, tc.ticketBody)
			beforeTicket := f.read(t)

			// Pre-seed a breaker state file to verify convergence refusal does
			// not read-modify-write or advance it.
			breakerPath := filepath.Join(f.root, filepath.FromSlash(verify.StateFileRelPath))
			seedBreaker := `{"existing":{"count":1}}`
			writeCommandFile(t, breakerPath, seedBreaker)

			sentinel := filepath.Join(f.root, "command-ran")
			stdout, stderr, err := f.execute(t,
				f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check", "--json",
				"--", "sh", "-c", "touch command-ran; echo should-not-run",
			)
			if code := ExitCode(err); code != 5 {
				t.Fatalf("ExitCode = %d, want 5 (stdout: %q stderr: %q err: %v)", code, stdout, stderr, err)
			}
			if _, statErr := os.Stat(sentinel); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("command must not execute when convergence cap fires (stat err: %v)", statErr)
			}
			if got := f.read(t); got != beforeTicket {
				t.Fatalf("ticket must stay byte-identical on convergence refusal")
			}
			if gotBreaker, readErr := os.ReadFile(breakerPath); readErr != nil || string(gotBreaker) != seedBreaker {
				t.Fatalf("breaker state must stay untouched: %q (err: %v)", string(gotBreaker), readErr)
			}
			logs, globErr := filepath.Glob(filepath.Join(f.root, ".flowforge/verify-logs/demo/*.log"))
			if globErr != nil || len(logs) != 0 {
				t.Fatalf("convergence refusal must not create verify logs: %v (%v)", logs, globErr)
			}

			var payload map[string]any
			if unmarshalErr := json.Unmarshal([]byte(stdout), &payload); unmarshalErr != nil {
				t.Fatalf("stdout must be valid JSON: %v (%q)", unmarshalErr, stdout)
			}
			if payload["refused"] != true || payload["exit_code"] != float64(5) || payload["reason"] != "convergence-cap" {
				t.Fatalf("unexpected JSON refusal payload: %v", payload)
			}
			gapsRaw, ok := payload["convergence_gaps"].([]any)
			if !ok || !containsJSONPath(gapsRaw, tc.wantGapCode) {
				t.Fatalf("convergence_gaps = %v, want %q", payload["convergence_gaps"], tc.wantGapCode)
			}
			if !strings.Contains(stderr, tc.wantGapCode) || !strings.Contains(stderr, "waivers:") {
				t.Fatalf("stderr must explain cap and exact waiver path: %q", stderr)
			}
		})
	}

	t.Run("exact-waiver-releases-gate", func(t *testing.T) {
		f := newVerifyFixture(t)
		body := buildTicket(
			"    - {diagnostic: review-round-cap, target: cli-convergence-gates, reason: \"User approved round 3\"}\n",
			"- [ ] 2. Fix: repair round two\n",
			"## Review rounds\n\n### Round 1\n\n### Round 2\n",
		)
		writeCommandFile(t, f.ticketPath, body)
		stdout, stderr, err := f.execute(t,
			f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check", "--json",
			"--", "sh", "-c", "echo waived-ok",
		)
		if code := ExitCode(err); code != 0 {
			t.Fatalf("exact waiver must allow verify to run, got exit %d (stdout: %q stderr: %q err: %v)", code, stdout, stderr, err)
		}
		if !strings.Contains(f.read(t), "- [x] 1. First thing.") {
			t.Fatalf("exact waiver run must check Change 1:\n%s", f.read(t))
		}
	})

	t.Run("config-threshold-override-allows-run", func(t *testing.T) {
		f := newVerifyFixture(t)
		writeCommandFile(t, filepath.Join(f.root, ".flowforge", "config.yaml"),
			"version: 5.0.0\ndocs_dir: ff-wiki\nreview:\n  max_round0_rechecks: 3\n")
		body := buildTicket("", "- [ ] 2. Fix: close round 0\n",
			"## Review rounds\n\n### Round 0\n\n### Round 0 (recheck 1)\n\n### Round 0 (recheck 2)\n")
		writeCommandFile(t, f.ticketPath, body)
		stdout, stderr, err := f.execute(t,
			f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check",
			"--", "sh", "-c", "echo config-ok",
		)
		if code := ExitCode(err); code != 0 {
			t.Fatalf("raised review.max_round0_rechecks must allow verify, got exit %d (stdout: %q stderr: %q)", code, stdout, stderr)
		}
	})

	t.Run("warning-only-fix-sprawl-does-not-block-verify", func(t *testing.T) {
		f := newVerifyFixture(t)
		body := buildTicket("", sixFixes, "## Review rounds\n\n### Round 1\n")
		writeCommandFile(t, f.ticketPath, body)
		stdout, stderr, err := f.execute(t,
			f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check",
			"--", "sh", "-c", "echo warn-ok",
		)
		if code := ExitCode(err); code != 0 {
			t.Fatalf("warning-only fix-change-sprawl must not block verify, got exit %d (stdout: %q stderr: %q)", code, stdout, stderr)
		}
	})

	t.Run("text-mode-reports-refusal-cleanly", func(t *testing.T) {
		f := newVerifyFixture(t)
		body := buildTicket("", "- [ ] 2. Fix: repair round two\n", "## Review rounds\n\n### Round 1\n\n### Round 2\n")
		writeCommandFile(t, f.ticketPath, body)
		stdout, stderr, err := f.execute(t,
			f.ticketRel, "--changes", "1", "--artifact", f.artifactRel, "--check",
			"--", "sh", "-c", "echo should-not-run",
		)
		if code := ExitCode(err); code != 5 {
			t.Fatalf("text mode ExitCode = %d, want 5 (stdout: %q stderr: %q)", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "refused: convergence-cap (review-round-cap)") {
			t.Fatalf("text stdout must note convergence-cap refusal: %q", stdout)
		}
		if !strings.Contains(stderr, "review-round-cap") {
			t.Fatalf("text stderr must explain review-round-cap: %q", stderr)
		}
	})
}

func writeCommandFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		// commit.gpgsign=false keeps the helper independent of the developer's
		// global git configuration: a signing hook would otherwise make the
		// setup commit fail before any assertion runs.
		cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_DATE=2024-01-01T00:00:00Z",
			"GIT_COMMITTER_DATE=2024-01-01T00:00:00Z",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q")
	run("add", "-A")
	run("-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")
}
