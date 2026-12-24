package brief

import (
	"fmt"
	"os"
	"strings"

	"flowforge/internal/tracker"
)

// FailureRecord captures one prior failed attempt or review blocker so the next
// worker attempt does not repeat the same mistake without bloating the ticket.
type FailureRecord struct {
	Attempt  int      `json:"attempt"`
	Kind     string   `json:"kind"` // verify | guard | review | integration
	Summary  string   `json:"summary"`
	Details  []string `json:"details,omitempty"`
	LogTail  string   `json:"log_tail,omitempty"`
	ExitCode int      `json:"exit_code,omitempty"`
}

// ImplementBriefOptions configures compiling a self-contained worker brief.
type ImplementBriefOptions struct {
	Ticket        *tracker.Issue
	Branch        string
	BaseSHA       string
	TargetKey     string // "" or "." for single-repo; relative path for nested subrepo checkout
	Attempt       int
	PriorFailures []FailureRecord
}

// ReviewBriefOptions configures compiling an independent dual-axis review brief.
type ReviewBriefOptions struct {
	Ticket    *tracker.Issue
	BaseSHA   string
	HeadSHA   string
	TargetKey string // "" or "." for single-repo; relative path for nested subrepo checkout
	Round     int
}

const frontendVisualContract = `
## Frontend Visual Self-Review Contract
- Verify rendered UI across target viewports (no horizontal overflow, clipped controls, or broken layout).
- Capture/check screenshot evidence and ensure any quantified layout metrics match actual screenshots.
- Honor design-system tokens/components referenced in the ticket's Constraints & Standards.
`

// CompileImplementBrief builds a single self-contained execution spec wrapping
// the read-only ticket contract, boundaries, optional frontend visual contract,
// and compact prior failure memory.
func CompileImplementBrief(opts ImplementBriefOptions) (string, error) {
	if opts.Ticket == nil {
		return "", fmt.Errorf("brief: ticket is required")
	}
	t := opts.Ticket
	var b strings.Builder

	attempt := opts.Attempt
	if attempt <= 0 {
		attempt = 1
	}

	b.WriteString("# FlowForge v6 Execution Brief\n\n")
	fmt.Fprintf(&b, "- **Proposal:** `%s`\n", t.Feature)
	fmt.Fprintf(&b, "- **Ticket:** `%s` — %s\n", t.ID, t.Title)
	fmt.Fprintf(&b, "- **Mode:** `%s` | **Capability:** `%s` | **Attempt:** %d\n", t.EffectiveMode(), nonEmpty(t.Capability, "default"), attempt)
	if opts.Branch != "" {
		fmt.Fprintf(&b, "- **Branch:** `%s`\n", opts.Branch)
	}
	if isSubrepoTarget(opts.TargetKey) {
		fmt.Fprintf(&b, "- **Target Git Checkout:** `%s`\n", opts.TargetKey)
	}
	if opts.BaseSHA != "" {
		fmt.Fprintf(&b, "- **Base SHA:** `%s`\n", opts.BaseSHA)
	}
	if len(t.WriteSet) > 0 {
		fmt.Fprintf(&b, "- **Allowed write_set:** `%s`\n", strings.Join(t.WriteSet, "`, `"))
	}
	if len(t.ProtectedTests) > 0 {
		fmt.Fprintf(&b, "- **FORBIDDEN protected_tests:** `%s`\n", strings.Join(t.ProtectedTests, "`, `"))
	}
	if len(t.VerifyCmd) > 0 {
		fmt.Fprintf(&b, "- **Verify command(s):** `%s`\n", strings.Join(t.VerifyCmd, "` ; `"))
	}

	b.WriteString("\n## Hard Anti-Drift Rules\n")
	b.WriteString("- Modify ONLY files inside `write_set`. Do NOT edit or weaken `protected_tests`.\n")
	b.WriteString("- Do NOT edit ticket status or append logs/notes into the ticket Markdown file.\n")
	if isSubrepoTarget(opts.TargetKey) {
		fmt.Fprintf(&b, "- Run git commands and commit cleanly inside `%s` (do NOT commit in the outer workspace repo).\n", opts.TargetKey)
	}
	b.WriteString("- Run the verify command(s), commit cleanly on the branch when green, and return a concise summary.\n")
	if t.EffectiveMode() == "guided" {
		b.WriteString("- Mode is `guided`: if a contract/symbol is missing or requires changes outside `write_set`, stop and return `BLOCKED: <reason>`.\n")
	}

	if strings.EqualFold(t.Capability, "frontend") {
		b.WriteString(frontendVisualContract)
	}

	if len(opts.PriorFailures) > 0 {
		b.WriteString("\n## Prior Failed Attempts (DO NOT REPEAT)\n")
		for _, f := range opts.PriorFailures {
			fmt.Fprintf(&b, "\n### Attempt %d (%s", f.Attempt, f.Kind)
			if f.ExitCode != 0 {
				fmt.Fprintf(&b, ", exit=%d", f.ExitCode)
			}
			b.WriteString(")\n")
			if f.Summary != "" {
				fmt.Fprintf(&b, "%s\n", truncateText(f.Summary, 400))
			}
			for _, d := range f.Details {
				fmt.Fprintf(&b, "- %s\n", truncateText(d, 260))
			}
			if strings.TrimSpace(f.LogTail) != "" {
				fmt.Fprintf(&b, "```\n%s\n```\n", truncateText(strings.TrimSpace(f.LogTail), 900))
			}
		}
	}

	body := strings.TrimSpace(t.Body)
	if body == "" && t.FilePath != "" {
		if raw, err := os.ReadFile(t.FilePath); err == nil {
			body = strings.TrimSpace(string(raw))
		}
	}
	if body != "" {
		b.WriteString("\n---\n\n")
		b.WriteString(body)
		b.WriteString("\n")
	}
	return b.String(), nil
}

// CompileReviewBrief builds a read-only dual-axis (+ Visual for frontend) review
// brief enforcing anti-Goalpost-Moving clause anchoring and JSON verdict output.
func CompileReviewBrief(opts ReviewBriefOptions) (string, error) {
	if opts.Ticket == nil {
		return "", fmt.Errorf("brief: ticket is required")
	}
	t := opts.Ticket
	round := opts.Round
	if round <= 0 {
		round = 1
	}

	var b strings.Builder
	b.WriteString("# FlowForge v6 Independent Review Brief (Read-Only)\n\n")
	fmt.Fprintf(&b, "- **Proposal:** `%s` | **Ticket:** `%s` — %s\n", t.Feature, t.ID, t.Title)
	fmt.Fprintf(&b, "- **Review Round:** %d\n", round)
	if opts.BaseSHA != "" && opts.HeadSHA != "" {
		if isSubrepoTarget(opts.TargetKey) {
			fmt.Fprintf(&b, "- **Target Git Checkout:** `%s`\n", opts.TargetKey)
			fmt.Fprintf(&b, "- **Fixed Diff:** `git -C %s diff %s..%s` (run `git -C %s log %s..%s --oneline`)\n", opts.TargetKey, opts.BaseSHA, opts.HeadSHA, opts.TargetKey, opts.BaseSHA, opts.HeadSHA)
		} else {
			fmt.Fprintf(&b, "- **Fixed Diff:** `git diff %s..%s` (run `git log %s..%s --oneline`)\n", opts.BaseSHA, opts.HeadSHA, opts.BaseSHA, opts.HeadSHA)
		}
	}
	b.WriteString("\n## Review Axes\n")
	b.WriteString("1. **Standards**: conformance to ticket Constraints & Standards, repo standards, and clear code smells (duplication, dead/speculative code, swallowed errors, broken boundaries).\n")
	b.WriteString("2. **Spec**: every change, happy path, and failure scenario in the ticket is genuinely implemented (not just mocked) with no unrequested scope creep.\n")
	if strings.EqualFold(t.Capability, "frontend") {
		b.WriteString("3. **Visual (frontend)**: verify delivered screenshots against UI/layout clauses and cross-check any quantified metrics. Missing visual evidence is a blocker.\n")
	}

	b.WriteString("\n## Anti-Goalpost-Moving Guardrails\n")
	b.WriteString("- Do NOT edit any file, run destructive commands, or close tickets.\n")
	b.WriteString("- Anchor every blocker to a literal ticket clause or concrete crash/security/data-loss/runtime failure path.\n")
	b.WriteString("- External RFC/protocol nitpicks, stylistic preferences, and speculative edge cases outside the ticket MUST go into `deferred`, NEVER blockers.\n")
	if round >= 2 {
		b.WriteString("- **Round 2+ lock**: all newly discovered non-blocking `[Low]` items MUST go into `deferred`.\n")
	}
	b.WriteString("- Set `\"design_return\": true` if fixing a blocker requires changing module responsibility, interface, seam, or widening `write_set`.\n")

	b.WriteString("\n## Mandatory JSON Verdict Output\n")
	b.WriteString("End your response with exactly one fenced JSON block:\n")
	b.WriteString("```json\n")
	b.WriteString(`{"verdict":"pass","design_return":false,"standards_blockers":[],"spec_blockers":[],"deferred":[],"summary":"one concise sentence"}`)
	b.WriteString("\n```\n")

	if strings.TrimSpace(t.Body) != "" {
		b.WriteString("\n---\n\n")
		b.WriteString(strings.TrimSpace(t.Body))
		b.WriteString("\n")
	}
	return b.String(), nil
}

func truncateText(s string, maxChars int) string {
	r := []rune(s)
	if len(r) <= maxChars {
		return s
	}
	return string(r[:maxChars]) + "...(truncated)"
}

func nonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func isSubrepoTarget(targetKey string) bool {
	k := strings.TrimSpace(targetKey)
	return k != "" && k != "."
}
