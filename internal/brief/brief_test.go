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
