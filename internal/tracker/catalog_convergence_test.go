package tracker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const convergenceTicketFrontmatter = "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n"

// writeConvergenceTicket writes one ticket under <root>/<feature>/issues and
// returns its path. The Constraints carry a must clause so the standards gate
// stays out of the convergence assertions.
func writeConvergenceTicket(t *testing.T, root, feature, name, status, body string) string {
	t.Helper()
	dir := filepath.Join(root, feature, "issues")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	content := convergenceTicketFrontmatter + "# " + name + "\n\n**Status:** " + status + "\n**Blocked by:** None\n\n" + body +
		"\n\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// convergenceCodes returns the diagnostics of one code attached to path.
func convergenceCodes(catalog *Catalog, path string, code DiagnosticCode) []Diagnostic {
	var matched []Diagnostic
	for _, d := range catalog.Diagnostics {
		if d.Artifact == path && d.Code == code {
			matched = append(matched, d)
		}
	}
	return matched
}

func convergenceNumber(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

// fixChanges renders count Fix: Changes, the first checked of which are [x].
func fixChanges(count, checked int) string {
	var b strings.Builder
	for i := 1; i <= count; i++ {
		box := "[ ]"
		if i <= checked {
			box = "[x]"
		}
		b.WriteString("- " + box + " " + convergenceNumber(i) + ". Fix: repair finding " + convergenceNumber(i) + "\n")
	}
	return b.String()
}

func reviewRounds(headings ...string) string {
	var b strings.Builder
	b.WriteString("## Review rounds\n\n")
	for _, heading := range headings {
		b.WriteString("### Round " + heading + "\n\n- axis: standards\n- findings: none\n\n")
	}
	return b.String()
}

// TestConvergenceReviewRoundCap pins the gap arm of design cli-convergence-gates
// 1.2: Round 0 never counts, a converged Round 2 passes, an unconverged Round 2
// or a third round fires, terminal tickets stay silent, and a project-configured
// cap replaces the default.
func TestConvergenceSkipsPendingVerify(t *testing.T) {
	root := t.TempDir()
	body := reviewRounds("0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)", "1", "2", "3") + "\n## Changes\n\n" + fixChanges(11, 0)
	pending := writeConvergenceTicket(t, root, "pending", "01-pending.md", "pending-verify", body)
	open := writeConvergenceTicket(t, root, "open", "01-open.md", "open", body)
	catalog, err := DiscoverArtifactsWithConfig(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []DiagnosticCode{
		DiagnosticReviewRoundCap,
		DiagnosticRound0RecheckCap,
		DiagnosticFixChangeSprawl,
		DiagnosticFixChangeCap,
	} {
		if got := convergenceCodes(catalog, pending, code); len(got) != 0 {
			t.Fatalf("pending-verify must not report %s: %+v", code, got)
		}
		if got := convergenceCodes(catalog, open, code); len(got) != 1 {
			t.Fatalf("same unconverged open ticket must report %s once: %+v", code, got)
		}
	}
}

func TestBatchSprawlActiveProposalWarnsAndClosedSkipped(t *testing.T) {
	root := t.TempDir()
	for _, fixture := range []struct {
		feature string
		count   int
	}{
		{"seven", 7}, {"six", 6}, {"closed/2026/old", 10},
	} {
		for i := 1; i <= fixture.count; i++ {
			status := "open"
			if fixture.feature == "seven" && i == 7 {
				status = "pending-verify"
			}
			writeConvergenceTicket(t, root, fixture.feature, convergenceNumber(i)+"-work.md", status, "")
		}
	}
	count := func(opts Options) []Diagnostic {
		t.Helper()
		catalog, err := DiscoverArtifactsWithConfig(root, opts)
		if err != nil {
			t.Fatal(err)
		}
		var found []Diagnostic
		for _, d := range catalog.Diagnostics {
			if d.Code == DiagnosticTicketBatchSprawl {
				found = append(found, d)
			}
		}
		return found
	}
	seven := filepath.Join(root, "seven")
	if got := count(Options{}); len(got) != 1 || got[0].Artifact != seven || got[0].Severity != SeverityWarning || !strings.Contains(got[0].Message, "7 non-terminal tickets (budget 6)") {
		t.Fatalf("default budget must warn once only for the active 7-ticket proposal: %+v", got)
	}
	if got := count(Options{MaxActiveTickets: 8}); len(got) != 0 {
		t.Fatalf("raised budget should silence active proposal and archive: %+v", got)
	}
	if got := count(Options{MaxActiveTickets: 0}); len(got) != 1 {
		t.Fatalf("zero must fall back to default budget: %+v", got)
	}
	writeConvergenceTicket(t, root, "seven", convergenceNumber(7)+"-work.md", "closed", "")
	if got := count(Options{}); len(got) != 0 {
		t.Fatalf("terminal ticket must reduce active count to six: %+v", got)
	}
	archived, err := DiscoverArtifactsWithConfig(filepath.Join(root, "closed", "2026", "old"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range archived.Diagnostics {
		if d.Code == DiagnosticTicketBatchSprawl {
			t.Fatalf("direct archived proposal scan must stay silent: %+v", d)
		}
	}
}

func TestConvergenceReviewRoundCap(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		rounds  []string
		changes string
		opts    Options
		want    int
	}{
		{
			name:    "round-zero-ignored-and-round-two-converged",
			status:  "open",
			rounds:  []string{"0", "1", "2"},
			changes: "- [x] 1. Add the gate\n" + fixChanges(1, 1),
			want:    0,
		},
		{
			name:    "round-two-with-unchecked-fix",
			status:  "open",
			rounds:  []string{"0", "1", "2"},
			changes: "- [x] 1. Add the gate\n" + fixChanges(2, 1),
			want:    1,
		},
		{
			name:    "round-three",
			status:  "open",
			rounds:  []string{"0", "1", "2", "3"},
			changes: "- [x] 1. Add the gate\n" + fixChanges(1, 1),
			want:    1,
		},
		{
			name:    "terminal-ticket-skipped",
			status:  "closed",
			rounds:  []string{"0", "1", "2", "3", "4"},
			changes: fixChanges(3, 0),
			want:    0,
		},
		{
			name:    "custom-cap-raises-threshold",
			status:  "open",
			rounds:  []string{"0", "1", "2"},
			changes: fixChanges(2, 1),
			opts:    Options{MaxReviewRounds: 3},
			want:    0,
		},
		{
			name:    "custom-cap-fires-at-the-configured-round",
			status:  "open",
			rounds:  []string{"0", "1", "2", "3"},
			changes: fixChanges(2, 1),
			opts:    Options{MaxReviewRounds: 3},
			want:    1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			body := reviewRounds(tc.rounds...) + "\n## Changes\n\n" + tc.changes
			path := writeConvergenceTicket(t, root, "feature-"+tc.name, "01-"+tc.name+".md", tc.status, body)
			catalog, err := DiscoverArtifactsWithConfig(root, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			got := convergenceCodes(catalog, path, DiagnosticReviewRoundCap)
			if len(got) != tc.want {
				t.Fatalf("review-round-cap count = %d, want %d", len(got), tc.want)
			}
			for _, d := range got {
				if d.Severity != SeverityGap {
					t.Fatalf("review-round-cap severity = %q, want %q", d.Severity, SeverityGap)
				}
				if d.Area != convergenceArea {
					t.Fatalf("review-round-cap Area = %q, want %q", d.Area, convergenceArea)
				}
			}
		})
	}
}

// TestConvergenceInterleavedImplementationNoteAndCodeFence pins design
// cli-convergence-hardening 1.2: interleaved `## Implementation note ...`
// headings must not truncate `## Review rounds` scanning, fenced code blocks
// (``` / ~~~) must not produce false round headings or false truncation, and
// a real `## Completion evidence` heading stops scanning.
func TestConvergenceInterleavedImplementationNoteAndCodeFence(t *testing.T) {
	t.Run("interleaved-implementation-note-counts-later-rounds", func(t *testing.T) {
		root := t.TempDir()
		body := "## Changes\n\n- [x] 1. Base work\n" + fixChanges(2, 2) + "\n" +
			"## Review rounds\n\n" +
			"### Round 0\n\n- status: pass\n\n" +
			"### Round 1\n\n- axis: standards\n\n" +
			"## Implementation note — Fix 1–2 回验\n\n- applied fixes\n\n" +
			"### Round 2\n\n- axis: standards\n\n" +
			"## Implementation note — Fix 3–4 回验\n\n- applied more fixes\n\n" +
			"### Round 3\n\n- axis: standards\n"
		path := writeConvergenceTicket(t, root, "interleaved", "01-interleaved.md", "open", body)
		catalog, err := DiscoverArtifactsWithConfig(root, Options{})
		if err != nil {
			t.Fatal(err)
		}
		got := convergenceCodes(catalog, path, DiagnosticReviewRoundCap)
		if len(got) != 1 {
			t.Fatalf("interleaved Implementation note must not hide Round 2-3, got %+v", got)
		}
		if !strings.Contains(got[0].Message, "3 review rounds (cap 2)") {
			t.Fatalf("expected roundCount=3 in message, got %q", got[0].Message)
		}
	})

	t.Run("code-fences-ignored-and-do-not-truncate", func(t *testing.T) {
		root := t.TempDir()
		body := "## Changes\n\n- [x] 1. Base work\n" + fixChanges(1, 1) + "\n" +
			"## Review rounds\n\n" +
			"### Round 0\n\n- status: pass\n\n" +
			"```markdown\n" +
			"### Round 0 (recheck 1)\n" +
			"### Round 0 (recheck 2)\n" +
			"### Round 0 (recheck 3)\n" +
			"### Round 9\n" +
			"## Completion evidence\n" +
			"```\n\n" +
			"~~~markdown\n" +
			"### Round 10\n" +
			"### Round 11\n" +
			"~~~\n\n" +
			"### Round 1\n\n- axis: standards\n\n" +
			"### Round 2\n\n- axis: standards\n\n" +
			"## Completion evidence\n\n" +
			"### Round 3\n\n- historical quote after completion evidence\n"
		path := writeConvergenceTicket(t, root, "fenced", "01-fenced.md", "open", body)
		catalog, err := DiscoverArtifactsWithConfig(root, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := convergenceCodes(catalog, path, DiagnosticReviewRoundCap); len(got) != 0 {
			t.Fatalf("fenced headings and post-Completion-evidence headings must not trigger review-round-cap: %+v", got)
		}
		if got := convergenceCodes(catalog, path, DiagnosticRound0RecheckCap); len(got) != 0 {
			t.Fatalf("fenced Round 0 headings must not trigger round0-recheck-cap: %+v", got)
		}
	})

	t.Run("fenced-completion-evidence-does-not-hide-real-round-3", func(t *testing.T) {
		root := t.TempDir()
		body := "## Changes\n\n- [x] 1. Base work\n\n" +
			"## Review rounds\n\n" +
			"### Round 1\n\n" +
			"```markdown\n## Completion evidence\n```\n\n" +
			"### Round 2\n\n### Round 3\n"
		path := writeConvergenceTicket(t, root, "fenced-ce", "01-fenced-ce.md", "open", body)
		catalog, err := DiscoverArtifactsWithConfig(root, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := convergenceCodes(catalog, path, DiagnosticReviewRoundCap); len(got) != 1 {
			t.Fatalf("fenced Completion evidence must not truncate real Round 3: %+v", got)
		}
	})
}

// TestConvergenceRound0RecheckCap pins the Round 0 rail and its roundCount == 0
// guard (design cli-convergence-hardening 1.2).
func TestConvergenceRound0RecheckCap(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		rounds  []string
		changes string
		opts    Options
		want    int
	}{
		{
			name:    "single-round0-unchecked-ok",
			status:  "open",
			rounds:  []string{"0"},
			changes: fixChanges(1, 0),
			want:    0,
		},
		{
			name:    "one-recheck-unchecked-ok",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)"},
			changes: fixChanges(1, 0),
			want:    0,
		},
		{
			name:    "two-rechecks-converged-ok",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)"},
			changes: fixChanges(2, 2),
			want:    0,
		},
		{
			name:    "two-rechecks-with-unchecked-fix-at-round0-fires",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)"},
			changes: fixChanges(2, 1),
			want:    1,
		},
		{
			name:    "two-rechecks-then-round1-unchecked-fix-guarded",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)", "1"},
			changes: fixChanges(2, 1),
			want:    0,
		},
		{
			name:    "three-rechecks-unconditional-even-with-round1-and-checked-fixes",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)", "1"},
			changes: fixChanges(2, 2),
			want:    1,
		},
		{
			name:    "custom-cap-raises-threshold",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)"},
			changes: fixChanges(2, 1),
			opts:    Options{MaxRound0Rechecks: 3},
			want:    0,
		},
		{
			name:    "custom-cap-fires-at-configured-recheck",
			status:  "open",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)"},
			changes: fixChanges(2, 1),
			opts:    Options{MaxRound0Rechecks: 3},
			want:    1,
		},
		{
			name:    "terminal-closed-skipped",
			status:  "closed",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)"},
			changes: fixChanges(2, 0),
			want:    0,
		},
		{
			name:    "terminal-resolved-skipped",
			status:  "resolved",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)"},
			changes: fixChanges(2, 0),
			want:    0,
		},
		{
			name:    "pending-verify-skipped",
			status:  "pending-verify",
			rounds:  []string{"0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)"},
			changes: fixChanges(2, 0),
			want:    0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			body := reviewRounds(tc.rounds...) + "\n## Changes\n\n" + tc.changes
			path := writeConvergenceTicket(t, root, "feature-"+tc.name, "01-"+tc.name+".md", tc.status, body)
			catalog, err := DiscoverArtifactsWithConfig(root, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			got := convergenceCodes(catalog, path, DiagnosticRound0RecheckCap)
			if len(got) != tc.want {
				t.Fatalf("round0-recheck-cap count = %d, want %d (%+v)", len(got), tc.want, got)
			}
			for _, d := range got {
				if d.Severity != SeverityGap {
					t.Fatalf("round0-recheck-cap severity = %q, want %q", d.Severity, SeverityGap)
				}
				if d.Area != convergenceArea {
					t.Fatalf("round0-recheck-cap Area = %q, want %q", d.Area, convergenceArea)
				}
			}
		})
	}
}

// TestConvergenceFixChangeCap pins the two-tier Fix ladder (warning at >5,
// hard gap at >10) and anti-inversion when only MaxFixChanges > 10 is set.
func TestConvergenceFixChangeCap(t *testing.T) {
	cases := []struct {
		name       string
		status     string
		changes    string
		opts       Options
		wantSprawl int
		wantCap    int
	}{
		{name: "five-fixes-quiet", status: "open", changes: fixChanges(5, 5), wantSprawl: 0, wantCap: 0},
		{name: "six-fixes-warn-only", status: "open", changes: fixChanges(6, 6), wantSprawl: 1, wantCap: 0},
		{name: "ten-fixes-warn-only", status: "open", changes: fixChanges(10, 10), wantSprawl: 1, wantCap: 0},
		{name: "eleven-fixes-warn-and-cap", status: "open", changes: fixChanges(11, 11), wantSprawl: 1, wantCap: 1},
		{name: "eleven-unchecked-fixes-warn-and-cap", status: "open", changes: fixChanges(11, 0), wantSprawl: 1, wantCap: 1},
		{
			name:       "warn-budget-above-default-hard-prevents-inversion-at-eleven",
			status:     "open",
			changes:    fixChanges(11, 11),
			opts:       Options{MaxFixChanges: 12},
			wantSprawl: 0,
			wantCap:    0,
		},
		{
			name:       "warn-budget-above-default-hard-fires-both-at-thirteen",
			status:     "open",
			changes:    fixChanges(13, 13),
			opts:       Options{MaxFixChanges: 12},
			wantSprawl: 1,
			wantCap:    1,
		},
		{
			name:       "custom-hard-cap-raises-gap-threshold",
			status:     "open",
			changes:    fixChanges(11, 11),
			opts:       Options{MaxFixChangesHard: 14},
			wantSprawl: 1,
			wantCap:    0,
		},
		{
			name:       "custom-hard-cap-fires-above-threshold",
			status:     "open",
			changes:    fixChanges(15, 15),
			opts:       Options{MaxFixChangesHard: 14},
			wantSprawl: 1,
			wantCap:    1,
		},
		{
			name:       "terminal-closed-skipped",
			status:     "closed",
			changes:    fixChanges(12, 0),
			wantSprawl: 0,
			wantCap:    0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			body := reviewRounds("1") + "\n## Changes\n\n" + tc.changes
			path := writeConvergenceTicket(t, root, "feature-"+tc.name, "01-"+tc.name+".md", tc.status, body)
			catalog, err := DiscoverArtifactsWithConfig(root, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			sprawl := convergenceCodes(catalog, path, DiagnosticFixChangeSprawl)
			if len(sprawl) != tc.wantSprawl {
				t.Fatalf("fix-change-sprawl count = %d, want %d", len(sprawl), tc.wantSprawl)
			}
			capDiags := convergenceCodes(catalog, path, DiagnosticFixChangeCap)
			if len(capDiags) != tc.wantCap {
				t.Fatalf("fix-change-cap count = %d, want %d", len(capDiags), tc.wantCap)
			}
			for _, d := range capDiags {
				if d.Severity != SeverityGap {
					t.Fatalf("fix-change-cap severity = %q, want %q", d.Severity, SeverityGap)
				}
				if d.Area != convergenceArea {
					t.Fatalf("fix-change-cap Area = %q, want %q", d.Area, convergenceArea)
				}
			}
		})
	}
}

// TestConvergenceFixChangeSprawl pins the warning arm: Fix: changes beyond the
// budget warn regardless of check state, and the configured budget replaces the
// default.
func TestConvergenceFixChangeSprawl(t *testing.T) {
	cases := []struct {
		name    string
		changes string
		opts    Options
		want    int
	}{
		{name: "five-fix-changes-ok", changes: fixChanges(5, 5), want: 0},
		{name: "six-fix-changes-warn", changes: fixChanges(6, 6), want: 1},
		{name: "unchecked-fix-changes-count", changes: fixChanges(6, 0), want: 1},
		{name: "custom-budget", changes: fixChanges(6, 6), opts: Options{MaxFixChanges: 8}, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			body := reviewRounds("1", "2") + "\n## Changes\n\n" + tc.changes
			path := writeConvergenceTicket(t, root, "feature-"+tc.name, "01-"+tc.name+".md", "open", body)
			catalog, err := DiscoverArtifactsWithConfig(root, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			got := convergenceCodes(catalog, path, DiagnosticFixChangeSprawl)
			if len(got) != tc.want {
				t.Fatalf("fix-change-sprawl count = %d, want %d", len(got), tc.want)
			}
			for _, d := range got {
				if d.Severity != SeverityWarning {
					t.Fatalf("fix-change-sprawl severity = %q, want %q", d.Severity, SeverityWarning)
				}
			}
		})
	}
}

// TestConvergenceWaiverReleasesRoundCap pins the release path the requirement
// names: exact waivers (diagnostic + design-area target + reason) are applied
// to review-round-cap, round0-recheck-cap, and fix-change-cap, while a blanket
// "*" target is rejected instead of skipping the gate.
func TestConvergenceWaiverReleasesRoundCap(t *testing.T) {
	fixtures := []struct {
		code DiagnosticCode
		body string
	}{
		{
			code: DiagnosticReviewRoundCap,
			body: reviewRounds("0", "1", "2") + "\n## Changes\n\n" + fixChanges(2, 1),
		},
		{
			code: DiagnosticRound0RecheckCap,
			body: reviewRounds("0", "0 (recheck 1)", "0 (recheck 2)") + "\n## Changes\n\n" + fixChanges(2, 1),
		},
		{
			code: DiagnosticFixChangeCap,
			body: reviewRounds("1") + "\n## Changes\n\n" + fixChanges(11, 11),
		},
	}
	for _, fx := range fixtures {
		cases := []struct {
			name       string
			waiver     string
			wantWaived bool
		}{
			{
				name:       string(fx.code) + "/exact-target",
				waiver:     "    - {diagnostic: " + string(fx.code) + ", target: " + convergenceArea + ", reason: \"User approved continuation\"}\n",
				wantWaived: true,
			},
			{
				name:       string(fx.code) + "/blanket-target-rejected",
				waiver:     "    - {diagnostic: " + string(fx.code) + ", target: '*', reason: \"blanket skip\"}\n",
				wantWaived: false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				dir := filepath.Join(root, "waived", "issues")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, "01-waived.md")
				body := "---\nflowforge:\n  schema: 1\n  role: ticket\n  waivers:\n" + tc.waiver +
					"---\n# 01-waived.md\n\n**Status:** open\n**Blocked by:** None\n\n" +
					fx.body +
					"\n\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}

				catalog, err := DiscoverArtifactsWithConfig(root, Options{})
				if err != nil {
					t.Fatal(err)
				}
				got := convergenceCodes(catalog, path, fx.code)
				if len(got) != 1 {
					t.Fatalf("%s must stay reported once, got %d", fx.code, len(got))
				}
				if tc.wantWaived && got[0].Waiver == nil {
					t.Fatalf("exact waiver must be applied to %s, got %+v", fx.code, got[0])
				}
				if !tc.wantWaived {
					if got[0].Waiver != nil {
						t.Fatalf("blanket waiver must not be applied to %s", fx.code)
					}
					var invalid bool
					for _, d := range catalog.Diagnostics {
						if d.Artifact == path && d.Code == DiagnosticInvalidWaiver {
							invalid = true
						}
					}
					if !invalid {
						t.Fatalf("blanket waiver must be reported as invalid-waiver: %v", catalog.Diagnostics)
					}
				}
			})
		}
	}
}

// TestProposalBloatActiveProposalWarnsAndClosedSkipped pins the anti-bloat arm:
// a large file in an active proposal warns, the same file under closed/ never
// does, and a configured budget replaces the default.
func TestProposalBloatActiveProposalWarnsAndClosedSkipped(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("x", 300*1024)

	active := filepath.Join(root, "active-proposal", "evidence")
	if err := os.MkdirAll(active, 0o755); err != nil {
		t.Fatal(err)
	}
	activeDump := filepath.Join(active, "dump.json")
	if err := os.WriteFile(activeDump, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}

	archived := filepath.Join(root, "closed", "2026", "old-proposal", "evidence")
	if err := os.MkdirAll(archived, 0o755); err != nil {
		t.Fatal(err)
	}
	archivedDump := filepath.Join(archived, "dump.json")
	if err := os.WriteFile(archivedDump, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}

	// A small file next to the dump must stay quiet, so the gate is about size
	// and not about any non-Markdown artifact.
	smallDump := filepath.Join(active, "small.json")
	if err := os.WriteFile(smallDump, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	catalog, err := DiscoverArtifactsWithConfig(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := convergenceCodes(catalog, activeDump, DiagnosticVerificationArtifactBloat)
	if len(got) != 1 {
		t.Fatalf("active 300 KiB file must warn once, got %d", len(got))
	}
	if got[0].Severity != SeverityWarning {
		t.Fatalf("verification-artifact-bloat severity = %q, want %q", got[0].Severity, SeverityWarning)
	}
	if closed := convergenceCodes(catalog, archivedDump, DiagnosticVerificationArtifactBloat); len(closed) != 0 {
		t.Fatalf("closed/ artifacts must never warn, got %d", len(closed))
	}
	if small := convergenceCodes(catalog, smallDump, DiagnosticVerificationArtifactBloat); len(small) != 0 {
		t.Fatalf("small artifacts must not warn, got %d", len(small))
	}

	// A configured budget above the file size keeps the proposal quiet.
	raised, err := DiscoverArtifactsWithConfig(root, Options{MaxArtifactBytes: 512 * 1024})
	if err != nil {
		t.Fatal(err)
	}
	if got := convergenceCodes(raised, activeDump, DiagnosticVerificationArtifactBloat); len(got) != 0 {
		t.Fatalf("configured budget must silence the warning, got %d", len(got))
	}

	// Single-proposal `--dir <proposal-dir>` scans must also flag oversized
	// files sitting directly in the proposal root, while `--dir` pointing inside
	// `closed/` stays quiet.
	activeProposalDir := filepath.Join(root, "active-proposal")
	rootDump := filepath.Join(activeProposalDir, "root-dump.json")
	if err := os.WriteFile(rootDump, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	singleProposalCatalog, err := DiscoverArtifactsWithConfig(activeProposalDir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := convergenceCodes(singleProposalCatalog, rootDump, DiagnosticVerificationArtifactBloat); len(got) != 1 {
		t.Fatalf("single-proposal scan must warn on oversized root file, got %d", len(got))
	}
	if got := convergenceCodes(singleProposalCatalog, activeDump, DiagnosticVerificationArtifactBloat); len(got) != 1 {
		t.Fatalf("single-proposal scan must still warn on nested oversized file, got %d", len(got))
	}

	archivedProposalCatalog, err := DiscoverArtifactsWithConfig(filepath.Join(root, "closed", "2026", "old-proposal"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := convergenceCodes(archivedProposalCatalog, archivedDump, DiagnosticVerificationArtifactBloat); len(got) != 0 {
		t.Fatalf("single-proposal scan inside closed/ must stay quiet, got %d", len(got))
	}

	// Ticket files (`issues/*.md`) apply the tighter 64 KiB threshold while
	// non-ticket files stay on 256 KiB; closed/ tickets stay silent.
	midArtifact := filepath.Join(active, "mid.json")
	if err := os.WriteFile(midArtifact, []byte(strings.Repeat("m", 100*1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	largeTicket := writeConvergenceTicket(t, root, "active-proposal", "01-large.md", "open", strings.Repeat("t", 70*1024))
	smallTicket := writeConvergenceTicket(t, root, "active-proposal", "02-small.md", "open", strings.Repeat("s", 32*1024))
	archivedTicket := writeConvergenceTicket(t, root, "closed/2026/old-proposal", "01-archived.md", "closed", strings.Repeat("a", 100*1024))

	splitCatalog, err := DiscoverArtifactsWithConfig(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := convergenceCodes(splitCatalog, largeTicket, DiagnosticVerificationArtifactBloat); len(got) != 1 || !strings.Contains(got[0].Message, "Implementation note") {
		t.Fatalf("70 KiB active ticket must warn with Implementation note hint, got %+v", got)
	}
	if got := convergenceCodes(splitCatalog, smallTicket, DiagnosticVerificationArtifactBloat); len(got) != 0 {
		t.Fatalf("32 KiB active ticket must not warn, got %+v", got)
	}
	if got := convergenceCodes(splitCatalog, midArtifact, DiagnosticVerificationArtifactBloat); len(got) != 0 {
		t.Fatalf("100 KiB non-ticket artifact must stay below 256 KiB budget, got %+v", got)
	}
	if got := convergenceCodes(splitCatalog, archivedTicket, DiagnosticVerificationArtifactBloat); len(got) != 0 {
		t.Fatalf("100 KiB archived ticket under closed/ must not warn, got %+v", got)
	}

	raisedTicketBudget, err := DiscoverArtifactsWithConfig(root, Options{MaxTicketBytes: 128 * 1024})
	if err != nil {
		t.Fatal(err)
	}
	if got := convergenceCodes(raisedTicketBudget, largeTicket, DiagnosticVerificationArtifactBloat); len(got) != 0 {
		t.Fatalf("custom MaxTicketBytes must silence 70 KiB ticket warning, got %+v", got)
	}
	if got := convergenceCodes(raisedTicketBudget, activeDump, DiagnosticVerificationArtifactBloat); len(got) != 1 {
		t.Fatalf("raising MaxTicketBytes must not alter 256 KiB non-ticket budget, got %+v", got)
	}
}

// TestCheckTicketConvergenceCaps pins single-ticket convergence cap checking
// used by `flowforge verify`: returns only unwaived gap-severity convergence
// caps, honors exact waivers while rejecting "*", ignores warning-only sprawl,
// and skips terminal / pending-verify / non-ticket files.
func TestCheckTicketConvergenceCaps(t *testing.T) {
	root := t.TempDir()
	issuesDir := filepath.Join(root, "demo", "issues")
	if err := os.MkdirAll(issuesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRaw := func(name, content string) string {
		t.Helper()
		p := filepath.Join(issuesDir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// All three hard caps triggered at once.
	allThree := writeConvergenceTicket(t, root, "demo", "01-all.md", "open",
		reviewRounds("0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)", "1", "2", "3")+"\n## Changes\n\n"+fixChanges(11, 0))
	gaps, err := CheckTicketConvergenceCaps(allThree, Options{})
	if err != nil {
		t.Fatalf("CheckTicketConvergenceCaps(allThree): %v", err)
	}
	if len(gaps) != 3 {
		t.Fatalf("expected 3 unwaived hard caps, got %d: %+v", len(gaps), gaps)
	}

	// Warning-only fix-change-sprawl (6 fixes) is not a hard cap.
	warnOnly := writeConvergenceTicket(t, root, "demo", "02-warn.md", "open",
		reviewRounds("1")+"\n## Changes\n\n"+fixChanges(6, 6))
	gaps, err = CheckTicketConvergenceCaps(warnOnly, Options{})
	if err != nil {
		t.Fatalf("CheckTicketConvergenceCaps(warnOnly): %v", err)
	}
	if len(gaps) != 0 {
		t.Fatalf("warning-only sprawl must not return hard caps, got %+v", gaps)
	}

	// Exact waiver releases its matching cap; blanket "*" is ignored.
	waivedPartial := writeRaw("03-waived.md", "---\nflowforge:\n  schema: 1\n  role: ticket\n  waivers:\n"+
		"    - {diagnostic: review-round-cap, target: "+convergenceArea+", reason: \"approved\"}\n"+
		"    - {diagnostic: fix-change-cap, target: '*', reason: \"blanket\"}\n"+
		"---\n# 03-waived\n\n**Status:** open\n**Blocked by:** None\n\n"+
		reviewRounds("1", "2", "3")+"\n## Changes\n\n"+fixChanges(11, 11)+
		"\n\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n")
	gaps, err = CheckTicketConvergenceCaps(waivedPartial, Options{})
	if err != nil {
		t.Fatalf("CheckTicketConvergenceCaps(waivedPartial): %v", err)
	}
	if len(gaps) != 1 || gaps[0].Code != DiagnosticFixChangeCap {
		t.Fatalf("expected only unwaived fix-change-cap (blanket * rejected), got %+v", gaps)
	}

	// Terminal and pending-verify tickets return empty.
	for _, status := range []string{"closed", "resolved", "wontfix", "pending-verify"} {
		p := writeConvergenceTicket(t, root, "demo", "04-"+status+".md", status,
			reviewRounds("0", "0 (recheck 1)", "0 (recheck 2)", "0 (recheck 3)", "1", "2", "3")+"\n## Changes\n\n"+fixChanges(12, 0))
		got, err := CheckTicketConvergenceCaps(p, Options{})
		if err != nil {
			t.Fatalf("CheckTicketConvergenceCaps(%s): %v", status, err)
		}
		if len(got) != 0 {
			t.Fatalf("%s ticket must return no hard caps, got %+v", status, got)
		}
	}

	// Non-ticket file outside issues/ returns empty.
	nonTicket := filepath.Join(root, "demo", "design.md")
	if err := os.WriteFile(nonTicket, []byte("---\nflowforge:\n  schema: 1\n  role: design\n---\n# Design\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := CheckTicketConvergenceCaps(nonTicket, Options{})
	if err != nil || len(got) != 0 {
		t.Fatalf("non-ticket artifact must return nil, nil; got %+v, %v", got, err)
	}
}
