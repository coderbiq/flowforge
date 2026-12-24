package verify

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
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
	return string(out)
}

func TestInspectWorkspaceWithRulesCatchesCommittedProtectedAndWriteSetViolations(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	if err := os.MkdirAll(filepath.Join(dir, "pkg", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pkg", "other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "api", "handler.go"), []byte("package api\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "api", "contract_test.go"), []byte("package api\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "other", "x.go"), []byte("package other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "base")
	baseSHA := runGit(t, dir, "rev-parse", "HEAD")
	baseSHA = baseSHA[:len(baseSHA)-1]

	// Worker commits edits to handler.go (allowed), contract_test.go (inside write_set glob BUT protected!),
	// and pkg/other/x.go (outside write_set).
	if err := os.WriteFile(filepath.Join(dir, "pkg", "api", "handler.go"), []byte("package api\n// changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "api", "contract_test.go"), []byte("package api\n// weakened\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "other", "x.go"), []byte("package other\n// stray\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "worker commit")

	ws, err := InspectWorkspaceWithRules(dir, "", GuardRules{
		WriteSet:       []string{"pkg/api/**"},
		ProtectedTests: []string{"pkg/api/contract_test.go"},
		BaseSHA:        baseSHA,
	})
	if err != nil {
		t.Fatalf("InspectWorkspaceWithRules failed: %v", err)
	}
	if !reflect.DeepEqual(ws.ProtectedViolations, []string{"pkg/api/contract_test.go"}) {
		t.Fatalf("ProtectedViolations = %v, want [pkg/api/contract_test.go]", ws.ProtectedViolations)
	}
	if !reflect.DeepEqual(ws.OutOfWriteSet, []string{"pkg/other/x.go"}) {
		t.Fatalf("OutOfWriteSet = %v, want [pkg/other/x.go]", ws.OutOfWriteSet)
	}
}

func TestParseCommandArgv(t *testing.T) {
	got := ParseCommandArgv(`go test "./internal/foo" -run TestBar`)
	want := []string{"go", "test", "./internal/foo", "-run", "TestBar"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseCommandArgv simple = %v, want %v", got, want)
	}
	shell := ParseCommandArgv(`FOO=1 go test ./... && echo ok`)
	if len(shell) != 3 || shell[1] != "-c" {
		t.Fatalf("ParseCommandArgv shell = %v, want sh -c ...", shell)
	}
}

func TestInspectWorkspaceSubrepoCoordinatesAndFingerprintCommitRefresh(t *testing.T) {
	outer := t.TempDir()
	if r, err := filepath.EvalSymlinks(outer); err == nil {
		outer = r
	}
	runGit(t, outer, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(outer, ".gitignore"), []byte("/worktrees/\n"), 0o644)
	runGit(t, outer, "add", "-A")
	runGit(t, outer, "commit", "-m", "outer")

	sub := filepath.Join(outer, "worktrees", "svc", "feat")
	_ = os.MkdirAll(filepath.Join(sub, "pkg"), 0o755)
	runGit(t, sub, "init", "-b", "feat/x")
	_ = os.WriteFile(filepath.Join(sub, "pkg", "ok.go"), []byte("v1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(sub, "pkg", "locked_test.go"), []byte("locked\n"), 0o644)
	_ = os.WriteFile(filepath.Join(sub, "pkg", "other.go"), []byte("other\n"), 0o644)
	_ = os.WriteFile(filepath.Join(sub, "pkg", "baseline_dirty.go"), []byte("base\n"), 0o644)
	runGit(t, sub, "add", "-A")
	runGit(t, sub, "commit", "-m", "sub base")
	baseSHA := runGit(t, sub, "rev-parse", "HEAD")
	baseSHA = baseSHA[:len(baseSHA)-1]

	fpBefore := TreeFingerprint(sub)
	// Edit + commit ok.go: clean tree must STILL produce a different fingerprint because HEAD changed.
	_ = os.WriteFile(filepath.Join(sub, "pkg", "ok.go"), []byte("v2\n"), 0o644)
	runGit(t, sub, "add", "pkg/ok.go")
	runGit(t, sub, "commit", "-m", "update ok")
	fpAfterCommit := TreeFingerprint(sub)
	if fpBefore == "" || fpAfterCommit == "" || fpBefore == fpAfterCommit {
		t.Fatalf("TreeFingerprint must change after commit: before=%q after=%q", fpBefore, fpAfterCommit)
	}

	// Commit violations + leave baseline_dirty.go uncommitted.
	_ = os.WriteFile(filepath.Join(sub, "pkg", "locked_test.go"), []byte("tampered\n"), 0o644)
	_ = os.WriteFile(filepath.Join(sub, "pkg", "other.go"), []byte("stray\n"), 0o644)
	runGit(t, sub, "add", "pkg/locked_test.go", "pkg/other.go")
	runGit(t, sub, "commit", "-m", "violations")
	_ = os.WriteFile(filepath.Join(sub, "pkg", "baseline_dirty.go"), []byte("wip\n"), 0o644)

	ws, err := InspectWorkspaceWithRules(outer, "", GuardRules{
		WriteSet:         []string{"worktrees/svc/feat/pkg/**"},
		ProtectedTests:   []string{"worktrees/svc/feat/pkg/locked_test.go"},
		BaseSHA:          baseSHA,
		TargetRepoRoot:   sub,
		TargetRelPrefix:  "worktrees/svc/feat/",
		AdditionalExempt: []string{"worktrees/svc/feat/pkg/baseline_dirty.go"},
	})
	if err != nil {
		t.Fatalf("InspectWorkspaceWithRules subrepo failed: %v", err)
	}
	if !reflect.DeepEqual(ws.ProtectedViolations, []string{"worktrees/svc/feat/pkg/locked_test.go"}) {
		t.Fatalf("ProtectedViolations = %v", ws.ProtectedViolations)
	}
	if len(ws.OutOfWriteSet) != 0 {
		t.Fatalf("expected OutOfWriteSet empty (baseline exempt, other covered by glob), got %v", ws.OutOfWriteSet)
	}
	if len(ws.UncommittedFiles) != 0 {
		t.Fatalf("expected UncommittedFiles empty due to AdditionalExempt, got %v", ws.UncommittedFiles)
	}

	// Without AdditionalExempt, baseline_dirty.go shows up in UncommittedFiles.
	ws2, err := InspectWorkspaceWithRules(outer, "", GuardRules{
		TargetRepoRoot:  sub,
		TargetRelPrefix: "worktrees/svc/feat/",
	})
	if err != nil {
		t.Fatalf("InspectWorkspaceWithRules uncommitted failed: %v", err)
	}
	if !reflect.DeepEqual(ws2.UncommittedFiles, []string{"worktrees/svc/feat/pkg/baseline_dirty.go"}) {
		t.Fatalf("UncommittedFiles = %v, want [worktrees/svc/feat/pkg/baseline_dirty.go]", ws2.UncommittedFiles)
	}
}
