package brief

import (
	"strings"
	"testing"

	"flowforge/internal/tracker"
)

func TestCompileImplementBriefFrontendAndPriorFailures(t *testing.T) {
	ticket := &tracker.Issue{
		ID:             "02",
		Feature:        "2026/12/cart",
		Title:          "Sidebar UI",
		Capability:     "frontend",
		Mode:           "guided",
		WriteSet:       []string{"web/cart/**"},
		ProtectedTests: []string{"web/cart/contract.test.ts"},
		VerifyCmd:      []string{"pnpm test"},
		Body:           "## Goal\nRender sidebar cleanly.\n",
	}

	out, err := CompileImplementBrief(ImplementBriefOptions{
		Ticket:  ticket,
		Branch:  "feat/cart",
		BaseSHA: "abc1234",
		Attempt: 2,
		PriorFailures: []FailureRecord{
			{
				Attempt:  1,
				Kind:     "verify",
				ExitCode: 2,
				Summary:  "overflow at 320px",
				Details:  []string{"protected_tests clean"},
				LogTail:  "FAIL Sidebar overflow",
			},
		},
	})
	if err != nil {
		t.Fatalf("CompileImplementBrief failed: %v", err)
	}
	for _, want := range []string{
		"FORBIDDEN protected_tests",
		"Frontend Visual Self-Review Contract",
		"Prior Failed Attempts (DO NOT REPEAT)",
		"overflow at 320px",
		"Render sidebar cleanly.",
		"BLOCKED:",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("brief missing %q:\n%s", want, out)
		}
	}
}

func TestCompileReviewBriefRound2AntiGoalpost(t *testing.T) {
	ticket := &tracker.Issue{
		ID:         "01",
		Feature:    "2026/12/api",
		Title:      "API endpoint",
		Capability: "backend",
		Body:       "## Goal\nAdd GET /health.\n",
	}
	out, err := CompileReviewBrief(ReviewBriefOptions{
		Ticket:  ticket,
		BaseSHA: "aaa1111",
		HeadSHA: "bbb2222",
		Round:   2,
	})
	if err != nil {
		t.Fatalf("CompileReviewBrief failed: %v", err)
	}
	for _, want := range []string{
		"git diff aaa1111..bbb2222",
		"Round 2+ lock",
		"Anti-Goalpost-Moving",
		`"design_return":false`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("review brief missing %q:\n%s", want, out)
		}
	}
}

func TestBriefSingleRepoAndSubrepoTargets(t *testing.T) {
	ticket := &tracker.Issue{
		ID:      "01",
		Title:   "Demo",
		Feature: "2026/12/demo",
		WriteSet: []string{
			"worktrees/svc/feat/pkg/a.go",
		},
	}

	singleImpl, err := CompileImplementBrief(ImplementBriefOptions{
		Ticket:  ticket,
		Branch:  "main",
		BaseSHA: "aaa",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(singleImpl, "Target Git Checkout:") {
		t.Fatalf("single-repo implement brief should not include Target Git Checkout:\n%s", singleImpl)
	}

	singleRev, err := CompileReviewBrief(ReviewBriefOptions{
		Ticket:  ticket,
		BaseSHA: "aaa",
		HeadSHA: "bbb",
		Round:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(singleRev, "`git diff aaa..bbb`") {
		t.Fatalf("expected standard git diff in single-repo review brief:\n%s", singleRev)
	}

	subImpl, err := CompileImplementBrief(ImplementBriefOptions{
		Ticket:    ticket,
		Branch:    "feat/x",
		BaseSHA:   "aaa",
		TargetKey: "worktrees/svc/feat",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subImpl, "Target Git Checkout:** `worktrees/svc/feat`") || !strings.Contains(subImpl, "inside `worktrees/svc/feat`") {
		t.Fatalf("expected subrepo guidance in implement brief:\n%s", subImpl)
	}

	subRev, err := CompileReviewBrief(ReviewBriefOptions{
		Ticket:    ticket,
		BaseSHA:   "aaa",
		HeadSHA:   "bbb",
		TargetKey: "worktrees/svc/feat",
		Round:     1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subRev, "git -C worktrees/svc/feat diff aaa..bbb") || !strings.Contains(subRev, "git -C worktrees/svc/feat log aaa..bbb --oneline") {
		t.Fatalf("expected git -C diff/log in subrepo review brief:\n%s", subRev)
	}
}
