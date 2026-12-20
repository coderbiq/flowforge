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
