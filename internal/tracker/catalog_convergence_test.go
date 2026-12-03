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
	body := reviewRounds("1", "2", "3") + "\n## Changes\n\n" + fixChanges(6, 0)
	pending := writeConvergenceTicket(t, root, "pending", "01-pending.md", "pending-verify", body)
	open := writeConvergenceTicket(t, root, "open", "01-open.md", "open", body)
	catalog, err := DiscoverArtifactsWithConfig(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []DiagnosticCode{DiagnosticReviewRoundCap, DiagnosticFixChangeSprawl} {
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
// names: the exact waiver (diagnostic + design-area target + reason) is applied
// to the retained gap, while a blanket target is rejected instead of skipping
// the gate.
func TestConvergenceWaiverReleasesRoundCap(t *testing.T) {
	cases := []struct {
		name       string
		waiver     string
		wantWaived bool
	}{
		{
			name:       "exact-target",
			waiver:     "    - {diagnostic: review-round-cap, target: " + convergenceArea + ", reason: \"User approved a third review round\"}\n",
			wantWaived: true,
		},
		{
			name:       "blanket-target-rejected",
			waiver:     "    - {diagnostic: review-round-cap, target: '*', reason: \"blanket skip\"}\n",
			wantWaived: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "waived-"+tc.name, "issues")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "01-waived.md")
			body := "---\nflowforge:\n  schema: 1\n  role: ticket\n  waivers:\n" + tc.waiver +
				"---\n# 01-waived.md\n\n**Status:** open\n**Blocked by:** None\n\n" +
				reviewRounds("0", "1", "2") + "\n## Changes\n\n" + fixChanges(2, 1) +
				"\n\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}

			catalog, err := DiscoverArtifactsWithConfig(root, Options{})
			if err != nil {
				t.Fatal(err)
			}
			got := convergenceCodes(catalog, path, DiagnosticReviewRoundCap)
			if len(got) != 1 {
				t.Fatalf("review-round-cap must stay reported once, got %d", len(got))
			}
			if tc.wantWaived && got[0].Waiver == nil {
				t.Fatalf("exact waiver must be applied to review-round-cap, got %+v", got[0])
			}
			if !tc.wantWaived {
				if got[0].Waiver != nil {
					t.Fatal("blanket waiver must not be applied to review-round-cap")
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
}
