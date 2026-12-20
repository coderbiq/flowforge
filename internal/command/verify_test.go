package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTestGitRepo(t *testing.T, dir string) string {
	t.Helper()
	run := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	run("init")
	_ = os.MkdirAll(filepath.Join(dir, "pkg"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "pkg", "a.txt"), []byte("v1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "pkg", "protected_test.txt"), []byte("locked\n"), 0o644)
	run("add", "-A")
	run("commit", "-m", "init")
	return run("rev-parse", "HEAD")
}

func TestStandaloneVerifyProtectedTestsAndBreaker(t *testing.T) {
	dir := t.TempDir()
	baseSHA := initTestGitRepo(t, dir)
	_ = os.MkdirAll(filepath.Join(dir, ".flowforge"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".flowforge", "config.yaml"), []byte("version: \"6.0.0\"\ndocs_dir: ff-wiki\n"), 0o644)
	tDir := filepath.Join(dir, "ff-wiki", "proposals", "2026", "12", "demo", "tickets")
	_ = os.MkdirAll(tDir, 0o755)
	ticketPath := filepath.Join(tDir, "01-demo.md")
	ticket := `---
id: "01"
title: Demo
status: open
write_set:
  - "pkg/**"
protected_tests:
  - "pkg/protected_test.txt"
verify_cmd:
  - "test -f pkg/a.txt"
---
`
	_ = os.WriteFile(ticketPath, []byte(ticket), 0o644)

	oldWD, _ := os.Getwd()
	defer func() { _ = os.Chdir(oldWD) }()
	_ = os.Chdir(dir)

	// Clean pass (no --changes required!).
	if _, _, err := execCLI(t, "verify", ticketPath, "--workdir", dir, "--base-sha", baseSHA, "--json"); err != nil {
		t.Fatalf("expected standalone verify pass, got %v", err)
	}

	// Commit an edit to protected_test.txt → must exit 4 even though pkg/** covers it.
	_ = os.WriteFile(filepath.Join(dir, "pkg", "protected_test.txt"), []byte("tampered\n"), 0o644)
	cmd := exec.Command("git", "commit", "-am", "tamper")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@e.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@e.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit failed: %v\n%s", err, string(out))
	}
	_, stderr, err := execCLI(t, "verify", ticketPath, "--workdir", dir, "--base-sha", baseSHA, "--json")
	if ExitCode(err) != exitCodeWriteSetViolation {
		t.Fatalf("expected exit %d for protected_tests violation, got %d (err=%v, stderr=%s)", exitCodeWriteSetViolation, ExitCode(err), err, stderr)
	}

	// Verify breaker trips on repeated failure with unchanged tree.
	var lastCode int
	for i := 0; i < 3; i++ {
		_, _, ferr := execCLI(t, "verify", ticketPath, "--workdir", dir, "--max-failures", "2", "--", "sh", "-c", "exit 1")
		lastCode = ExitCode(ferr)
	}
	if lastCode != exitCodeBreakerTripped {
		t.Fatalf("expected breaker exit %d, got %d", exitCodeBreakerTripped, lastCode)
	}
}
