package command

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/tracker"
)

func execCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := NewRootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestProposalLifecycleAndImmutablePaths(t *testing.T) {
	proposalsRoot := filepath.Join(t.TempDir(), "ff-wiki", "proposals")

	out, _, err := execCLI(t, "proposal", "new", "cart-sync", "--dir", proposalsRoot, "--module", "cart", "--owner", "alice", "--title", "Cart Sync", "--runtime", "external")
	if err != nil {
		t.Fatalf("proposal new failed: %v", err)
	}
	if !strings.Contains(out, "cart-sync") {
		t.Fatalf("unexpected output: %s", out)
	}

	// Verify directory sits under <YYYY>/<MM>/cart-sync.
	proposals, err := tracker.DiscoverProposals(proposalsRoot)
	if err != nil || len(proposals) != 1 {
		t.Fatalf("expected 1 proposal, got %d (err=%v)", len(proposals), err)
	}
	p := proposals[0]
	if _, err := os.Stat(filepath.Join(p.DirPath, "design.md")); err != nil {
		t.Fatalf("standard proposal missing design.md: %v", err)
	}

	// Add ticket 01 (auto) and ticket 02 (local-physical).
	t1 := filepath.Join(p.DirPath, "tickets", "01-api.md")
	t2 := filepath.Join(p.DirPath, "tickets", "02-e2e.md")
	_ = os.WriteFile(t1, []byte("---\nid: \"01\"\ntitle: API\nstatus: done\ncapability: backend\nverify_env: auto\n---\n"), 0o644)
	_ = os.WriteFile(t2, []byte("---\nid: \"02\"\ntitle: E2E\nstatus: open\ncapability: frontend\nverify_env: local-physical\nblocked_by: [\"01\"]\n---\n"), 0o644)

	// Completing while ticket 02 is open must fail.
	if _, _, err := execCLI(t, "proposal", "set", p.ID, "--dir", proposalsRoot, "--status", "completed"); err == nil {
		t.Fatal("expected completion refusal when ticket 02 is open")
	}

	// Mark ticket 02 done via --manual-pass.
	if _, _, err := execCLI(t, "verify", t2, "--manual-pass", "--note", "tested on device"); err != nil {
		t.Fatalf("verify --manual-pass failed: %v", err)
	}

	// Now completion succeeds and directory NEVER moves!
	if _, _, err := execCLI(t, "proposal", "set", p.ID, "--dir", proposalsRoot, "--status", "completed"); err != nil {
		t.Fatalf("proposal set completed failed: %v", err)
	}
	if _, err := os.Stat(p.DirPath); err != nil {
		t.Fatalf("proposal directory must stay immutable after completion: %v", err)
	}
	listOut, _, err := execCLI(t, "proposal", "list", "--dir", proposalsRoot, "--status", "completed", "--module", "cart", "--owner", "alice")
	if err != nil || !strings.Contains(listOut, p.ID) {
		t.Fatalf("expected completed proposal in filtered list, got %q (err=%v)", listOut, err)
	}
}

func TestTicketRepairAndResolveCommands(t *testing.T) {
	proposalsRoot := filepath.Join(t.TempDir(), "ff-wiki", "proposals")
	_, _, err := execCLI(t, "proposal", "new", "demo", "--dir", proposalsRoot, "--compact", "--runtime", "internal", "--exempt-reason", "unit test")
	if err != nil {
		t.Fatal(err)
	}
	proposals, _ := tracker.DiscoverProposals(proposalsRoot)
	p := proposals[0]
	t1 := filepath.Join(p.DirPath, "tickets", "01-base.md")
	t2 := filepath.Join(p.DirPath, "tickets", "02-down.md")
	_ = os.WriteFile(t1, []byte("---\nid: \"01\"\ntitle: Base\nstatus: done\ncapability: backend\nwrite_set: [pkg/base/**]\n---\n"), 0o644)
	_ = os.WriteFile(t2, []byte("---\nid: \"02\"\ntitle: Downstream\nstatus: open\ncapability: backend\nblocked_by: [\"01\"]\n---\n"), 0o644)

	if _, _, err := execCLI(t, "ticket", "repair", t1, "--dir", proposalsRoot, "--reason", "missed edge case"); err != nil {
		t.Fatalf("ticket repair failed: %v", err)
	}
	got1, _ := tracker.ParseIssueFile(t1)
	if got1.Status != tracker.StatusNeedsRepair {
		t.Fatalf("expected 01 status needs_repair, got %s", got1.Status)
	}
	got2, _ := tracker.ParseIssueFile(t2)
	found := false
	for _, b := range got2.BlockedBy {
		if b == "01-r1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected downstream 02 to be rewired to 01-r1, got %v", got2.BlockedBy)
	}

	if _, _, err := execCLI(t, "ticket", "resolve", t1, "--dir", proposalsRoot, "--accept-deferred", "--reason", "accepted by lead"); err != nil {
		t.Fatalf("ticket resolve failed: %v", err)
	}
	got1After, _ := tracker.ParseIssueFile(t1)
	if got1After.Status != tracker.StatusDone {
		t.Fatalf("expected 01 resolved to done, got %s", got1After.Status)
	}
}
