package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/tracker"
)

func TestFrontierPendingVerifyJSONAndTextAndFeatureFilter(t *testing.T) {
	root := t.TempDir()
	write := func(feature, filename, status, blockedBy string) {
		t.Helper()
		issues := filepath.Join(root, feature, "issues")
		if err := os.MkdirAll(issues, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# " + strings.TrimSuffix(filename, ".md") + "\n\n**Status:** " + status + "\n**Blocked by:** " + blockedBy + "\n\n## Notes\n\nPending verification.\n"
		if err := os.WriteFile(filepath.Join(issues, filename), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("alpha", "01-pending.md", "pending-verify", "None")
	write("alpha", "02-waiting.md", "open", "01")
	write("beta", "03-pending.md", "pending-verify", "None")
	run := func(jsonMode, full, quiet, pi bool, feature string) (string, string) {
		t.Helper()
		cmd := newFrontierCmd()
		frontierDir, frontierJSON, frontierFull, frontierQuiet, frontierPiWorkflow = root, jsonMode, full, quiet, pi
		frontierStrict, frontierIncludeGaps, frontierFeature = false, false, feature
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		if err := cmd.RunE(cmd, nil); err != nil {
			t.Fatalf("frontier failed: %v stderr=%s", err, stderr.String())
		}
		return stdout.String(), stderr.String()
	}
	for _, tc := range []struct {
		name, feature string
		full          bool
		want          []string
	}{
		{"compact", "", false, []string{"alpha/01", "beta/03"}},
		{"scoped", "alpha", false, []string{"alpha/01"}},
		{"full", "alpha", true, []string{"alpha/01"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := run(true, tc.full, false, false, tc.feature)
			var result struct {
				Ready   []json.RawMessage `json:"ready"`
				Pending []struct {
					ID      string `json:"id"`
					Feature string `json:"feature"`
					Body    string `json:"body"`
				} `json:"pending_verify"`
				Blocked []struct {
					ID    string `json:"id"`
					Issue struct {
						ID string `json:"id"`
					} `json:"issue"`
					WaitingOn []string `json:"waiting_on"`
				} `json:"blocked"`
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil {
				t.Fatalf("invalid JSON: %v output=%s", err, out)
			}
			blockedID := ""
			if len(result.Blocked) == 1 {
				blockedID = result.Blocked[0].ID
				if tc.full {
					blockedID = result.Blocked[0].Issue.ID
				}
			}
			if len(result.Ready) != 0 || len(result.Pending) != len(tc.want) || len(result.Blocked) != 1 || blockedID != "02" || len(result.Blocked[0].WaitingOn) != 1 || result.Blocked[0].WaitingOn[0] != "01" {
				t.Fatalf("incorrect pending/blocked projection: %s", out)
			}
			for i, p := range result.Pending {
				if p.Feature+"/"+p.ID != tc.want[i] {
					t.Fatalf("pending order/filter = %s/%s, want %s", p.Feature, p.ID, tc.want[i])
				}
				if tc.full && p.Body == "" {
					t.Fatalf("--full missing body: %s", out)
				}
				if !tc.full && strings.Contains(out, `"body"`) {
					t.Fatalf("compact JSON exposed full body: %s", out)
				}
			}
		})
	}
	text, _ := run(false, false, false, false, "alpha")
	if !strings.Contains(text, "=== PENDING VERIFY (Static-Reviewed, Awaiting Real-Env Check) ===") || !strings.Contains(text, "⏸ [alpha] #01") || !strings.Contains(text, "Waiting on: [01]") || strings.Contains(text, "#03") || strings.Contains(text, "are resolved/closed") {
		t.Fatalf("pending text group/blocked ticket incorrect: %q", text)
	}
	// Even when this is the only remaining issue, the empty-queue message is false.
	lone := filepath.Join(root, "alpha", "issues", "02-waiting.md")
	if err := os.Remove(lone); err != nil {
		t.Fatal(err)
	}
	text, _ = run(false, false, false, false, "alpha")
	if !strings.Contains(text, "PENDING VERIFY") || strings.Contains(text, "are resolved/closed") {
		t.Fatalf("pending-only proposal misreported resolved: %q", text)
	}
	quiet, _ := run(false, false, true, false, "alpha")
	if strings.Contains(quiet, "01-pending") || strings.Contains(quiet, "#01") {
		t.Fatalf("--quiet dispatched pending ticket: %q", quiet)
	}
	pi, _ := run(false, false, false, true, "alpha")
	if strings.Contains(pi, "01-pending") || strings.Contains(pi, "runs.run(") {
		t.Fatalf("--pi-workflow dispatched pending ticket: %q", pi)
	}
	statusCmd := newStatusCmd()
	statusDir = root
	var statusOutput bytes.Buffer
	statusCmd.SetOut(&statusOutput)
	if err := statusCmd.RunE(statusCmd, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusOutput.String(), "Pending Verify: 2") || !strings.Contains(statusOutput.String(), "⏸ #01") {
		t.Fatalf("status omitted pending summary or icon: %q", statusOutput.String())
	}
}

func TestFrontierPendingVerifyOutputBudget(t *testing.T) {
	root := t.TempDir()
	issues := filepath.Join(root, "alpha", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 100; i++ {
		id := fmt.Sprintf("%02d", i)
		body := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# " + id + ": " + strings.Repeat("x", 170) + "\n\n**Status:** pending-verify\n**Blocked by:** None\n\n## Notes\n\nPending verification.\n"
		if err := os.WriteFile(filepath.Join(issues, id+"-pending.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	run := func(full bool) string {
		t.Helper()
		cmd := newFrontierCmd()
		frontierDir, frontierFeature = root, "alpha"
		frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps, frontierPiWorkflow, frontierFull = false, false, false, false, false, false
		if full {
			cmd.SetArgs([]string{"--full"})
		}
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("frontier (full=%v) failed: %v stderr=%q", full, err, stderr.String())
		}
		return stdout.String()
	}

	compact := run(false)
	if len([]byte(compact)) > MaxAgentOutputBytes {
		t.Fatalf("default pending-verify output emitted %d bytes > MaxAgentOutputBytes %d", len([]byte(compact)), MaxAgentOutputBytes)
	}
	if count := strings.Count(compact, "⏸ [alpha] #"); count != 6 {
		t.Fatalf("default pending-verify output displayed %d tickets, want first 6; output: %.500s", count, compact)
	}
	for i := 1; i <= 6; i++ {
		if !strings.Contains(compact, fmt.Sprintf("⏸ [alpha] #%02d ", i)) {
			t.Fatalf("default pending-verify output omitted ticket %02d", i)
		}
	}
	if !strings.Contains(compact, "94 more") && !strings.Contains(compact, "94 remaining") && !strings.Contains(compact, "remaining 94") {
		t.Fatalf("default pending-verify output omitted the 94 remaining tickets hint: %q", compact)
	}

	full := run(true)
	if count := strings.Count(full, "⏸ [alpha] #"); count != 100 {
		t.Fatalf("--full pending-verify output displayed %d tickets, want 100", count)
	}
	for i := 1; i <= 100; i++ {
		if !strings.Contains(full, fmt.Sprintf("⏸ [alpha] #%02d ", i)) {
			t.Fatalf("--full pending-verify output omitted ticket %02d", i)
		}
	}
}

func TestClassifyReadyByUnwaivedDiagnosticFact(t *testing.T) {
	clean := &tracker.Issue{ID: "01", FilePath: "01.md"}
	warned := &tracker.Issue{ID: "02", FilePath: "02.md"}
	gapped := &tracker.Issue{ID: "03", FilePath: "03.md"}
	waived := &tracker.Issue{ID: "04", FilePath: "04.md"}
	legacy := &tracker.Issue{ID: "05", FilePath: "05.md"}
	blocked := &tracker.Issue{ID: "06", FilePath: "06.md"}
	gapThenBlocked := &tracker.Issue{ID: "07", FilePath: "07.md"}
	gapThenWarning := &tracker.Issue{ID: "08", FilePath: "08.md"}
	diagnostics := []tracker.Diagnostic{
		{Code: "risk", Severity: tracker.SeverityWarning, Artifact: warned.FilePath},
		{Code: "missing", Severity: tracker.SeverityGap, Artifact: gapped.FilePath},
		{Code: "reviewed", Severity: tracker.SeverityWarning, Artifact: waived.FilePath, Waiver: &tracker.AppliedWaiver{Reason: "reviewed"}},
		{Code: tracker.DiagnosticLegacyMetadata, Severity: tracker.SeverityWarning, Artifact: legacy.FilePath},
		{Code: "external", Severity: tracker.SeverityBlocker, Artifact: blocked.FilePath},
		{Code: "gap-first", Severity: tracker.SeverityGap, Artifact: gapThenBlocked.FilePath},
		{Code: "blocker-second", Severity: tracker.SeverityBlocker, Artifact: gapThenBlocked.FilePath},
		{Code: "gap-first", Severity: tracker.SeverityGap, Artifact: gapThenWarning.FilePath},
		{Code: "warning-second", Severity: tracker.SeverityWarning, Artifact: gapThenWarning.FilePath},
	}

	gotClean, gotWarnings, gotNeedsRefine, gotGaps, gotBlocked := classifyReady([]*tracker.Issue{clean, warned, gapped, waived, legacy, blocked, gapThenBlocked, gapThenWarning}, diagnostics)
	if len(gotClean) != 3 || len(gotWarnings) != 1 || gotWarnings[0] != warned || len(gotNeedsRefine) != 0 || len(gotGaps) != 2 || gotGaps[0] != gapped || gotGaps[1] != gapThenWarning || len(gotBlocked) != 2 || gotBlocked[0] != blocked || gotBlocked[1] != gapThenBlocked {
		t.Fatalf("unexpected classification: clean=%v warnings=%v needsRefine=%v gaps=%v", gotClean, gotWarnings, gotNeedsRefine, gotGaps)
	}
}

func TestCheckJSONIncludesCatalogWhenThereAreNoTickets(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "design.md"), []byte("---\nflowforge:\n  schema: 1\n---\n# Design\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newCheckCmd()
	checkDir, checkJSON, checkStrict, checkFull = root, true, false, true
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	checkFull = false
	if output := stdout.String(); !strings.Contains(output, `"issues_count": 0`) || !strings.Contains(output, `"diagnostics"`) || !strings.Contains(output, `"artifacts_count": 1`) {
		t.Fatalf("incomplete JSON: %s", output)
	}
}

func TestStrictCheckValidatesRequirementAndDesignWithoutTickets(t *testing.T) {
	root := t.TempDir()
	previousDir, previousJSON, previousStrict, previousFull := checkDir, checkJSON, checkStrict, checkFull
	defer func() {
		checkDir, checkJSON, checkStrict, checkFull = previousDir, previousJSON, previousStrict, previousFull
	}()
	requirements := `---
flowforge:
  schema: 1
  role: requirement
  id: intake-requirements
  revision: 1
---
<a id="intake-requirements"></a>
# Requirements
`
	design := `---
flowforge:
  schema: 1
  role: design
  id: intake-design
  revision: 1
  areas:
    publication: {revision: 1, anchor: publication}
  consumes:
    requirements:
      intake-requirements: 1
---
<a id="intake-design"></a>
<a id="publication"></a>
# Design

See [requirements](requirements.md#intake-requirements).
`
	if err := os.WriteFile(filepath.Join(root, "requirements.md"), []byte(requirements), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(body string, strict, json bool) (string, error) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "design.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := newCheckCmd()
		checkDir, checkJSON, checkStrict, checkFull = root, json, strict, true
		var stdout bytes.Buffer
		cmd.SetOut(&stdout)
		err := cmd.RunE(cmd, nil)
		return stdout.String(), err
	}
	if _, err := run(design, true, false); err != nil {
		t.Fatalf("valid authority-only feature rejected: %v", err)
	}

	invalid := map[tracker.DiagnosticCode]string{
		tracker.DiagnosticMissingAnchor: strings.Replace(design, `anchor: publication`, `anchor: missing-publication`, 1),
		tracker.DiagnosticInvalidOpenItem: strings.Replace(design, `  consumes:`, `  open_items:
    - {id: unresolved-publication, diagnostic: publication-gap, severity: gap, affects: [publication], anchor: missing-open-item}
  consumes:`, 1),
		tracker.DiagnosticFutureRevision:   strings.Replace(design, `intake-requirements: 1`, `intake-requirements: 2`, 1),
		tracker.DiagnosticMissingHumanLink: strings.Replace(design, `requirements.md#intake-requirements`, `unlinked.md#intake-requirements`, 1),
	}
	for diagnostic, body := range invalid {
		output, err := run(body, false, true)
		if err != nil {
			t.Fatalf("non-strict check rejected %s: %v", diagnostic, err)
		}
		if !strings.Contains(output, `"issues_count": 0`) || !strings.Contains(output, `"code": "`+string(diagnostic)+`"`) {
			t.Fatalf("non-strict JSON omitted authority diagnostic %s: %s", diagnostic, output)
		}
		output, err = run(body, true, true)
		if err == nil || !strings.Contains(output, `"code": "`+string(diagnostic)+`"`) {
			t.Fatalf("strict check accepted or hid authority diagnostic %s: output=%s err=%v", diagnostic, output, err)
		}
	}
}

func TestCheckReportsClosedTicketWithoutCompletionEvidence(t *testing.T) {
	root := t.TempDir()
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01: Closed too early\n\n**Blocked by:** None\n**Status:** closed\n"
	if err := os.WriteFile(filepath.Join(issues, "01-closed.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := newCheckCmd()
	checkDir, checkJSON, checkStrict, checkFull = root, true, false, true
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	checkFull = false
	if output := stdout.String(); !strings.Contains(output, `"code": "missing-completion-evidence"`) {
		t.Fatalf("check omitted completion evidence diagnostic: %s", output)
	}

	strict := newCheckCmd()
	checkDir, checkJSON, checkStrict = root, false, true
	strict.SetOut(&bytes.Buffer{})
	strict.SetErr(&bytes.Buffer{})
	if err := strict.RunE(strict, nil); err == nil {
		t.Fatal("strict check must reject a closed ticket without completion evidence")
	}
}

func TestFrontierPolicyNeverOverridesBlocker(t *testing.T) {
	frontierStrict, frontierIncludeGaps = false, true
	if err := catalogPolicyError([]tracker.Diagnostic{{Severity: tracker.SeverityBlocker}}, false); err == nil {
		t.Fatal("blocker must remain non-executable under include-gaps")
	}
	frontierStrict = true
	if err := catalogPolicyError([]tracker.Diagnostic{{Severity: tracker.SeverityWarning}}, true); err == nil {
		t.Fatal("strict warning must return non-zero policy result")
	}
}

func TestStrictTakesPrecedenceOverGapOverride(t *testing.T) {
	clean := []*tracker.Issue{{ID: "01"}}
	warnings := []*tracker.Issue{{ID: "02"}}
	gaps := []*tracker.Issue{{ID: "03"}}
	ready := effectiveReady(clean, warnings, nil, gaps, true, true)
	if len(ready) != 1 || ready[0].ID != "01" {
		t.Fatalf("strict leaked non-clean work: %#v", ready)
	}
}

func TestFrontierQuietStrictAndGapOverride(t *testing.T) {
	root := frontierGapFixture(t)
	run := func(strict, include bool) (string, string, error) {
		cmd := newFrontierCmd()
		frontierDir, frontierQuiet, frontierJSON, frontierStrict, frontierIncludeGaps = root, true, false, strict, include
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		err := cmd.RunE(cmd, nil)
		return stdout.String(), stderr.String(), err
	}
	stdout, stderr, err := run(true, true)
	if err == nil || stdout != "" || !strings.Contains(stderr, "verification-unselected") {
		t.Fatalf("strict override contract failed stdout=%q stderr=%q err=%v", stdout, stderr, err)
	}
	stdout, stderr, err = run(false, true)
	if err != nil || !strings.Contains(stdout, "01-gap.md") || !strings.Contains(stderr, "verification-unselected") {
		t.Fatalf("explicit gap override failed stdout=%q stderr=%q err=%v", stdout, stderr, err)
	}
}

func TestFrontierExcludesIncompleteExecutionContractsUnlessGapsAreIncluded(t *testing.T) {
	root := executionContractFrontierFixture(t)
	run := func(include bool) (string, string, error) {
		cmd := newFrontierCmd()
		frontierDir, frontierQuiet, frontierJSON, frontierStrict, frontierIncludeGaps = root, true, false, false, include
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		err := cmd.RunE(cmd, nil)
		return stdout.String(), stderr.String(), err
	}

	stdout, stderr, err := run(false)
	if err != nil || !strings.Contains(stdout, "01-complete.md") || strings.Contains(stdout, "02-incomplete.md") || !strings.Contains(stderr, "execution-contract-incomplete") {
		t.Fatalf("default execution-contract projection failed stdout=%q stderr=%q err=%v", stdout, stderr, err)
	}
	stdout, stderr, err = run(true)
	if err != nil || !strings.Contains(stdout, "01-complete.md") || !strings.Contains(stdout, "02-incomplete.md") || !strings.Contains(stderr, "execution-contract-incomplete") {
		t.Fatalf("include-gaps execution-contract projection failed stdout=%q stderr=%q err=%v", stdout, stderr, err)
	}
}

func TestFrontierJSONCarriesAllGroupsAndDiagnostics(t *testing.T) {
	root := frontierGapFixture(t)
	cmd := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps, frontierFeature, frontierFull = root, true, false, false, false, "", false
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	out := stdout.String()
	for _, key := range []string{`"ready"`, `"ready_with_warnings"`, `"needs_refine"`, `"gaps"`, `"claimed"`, `"blocked"`, `"diagnostics"`, `"counts"`, `"detail"`} {
		if !strings.Contains(out, key) {
			t.Fatalf("JSON missing %s: %s", key, out)
		}
	}
	if strings.Contains(out, `"body"`) {
		t.Fatalf("default JSON must not carry ticket bodies: %s", out)
	}

	cmdFull := newFrontierCmd()
	// Flag registration resets package vars to defaults; re-assert dir and
	// both modes -- missing dir here silently scans the repo notebook.
	frontierDir, frontierJSON, frontierFull = root, true, true
	var stdoutFull bytes.Buffer
	cmdFull.SetOut(&stdoutFull)
	if err := cmdFull.RunE(cmdFull, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdoutFull.String(), `"body"`) {
		t.Fatalf("--full JSON must carry ticket bodies: %s", stdoutFull.String())
	}
	frontierFull = false
}

// refineRoutingFixture publishes one proposal with four tickets: a complete
// execution contract (READY), a skeleton whose only unwaived gap is
// `execution-contract-incomplete` (NEEDS REFINE), a ticket carrying only
// `verification-unselected` (GAPS), and a ticket mixing that gap with an
// incomplete execution contract (GAPS, so the pending verification decision is
// never masked by the refine queue).
func refineRoutingFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	feature := filepath.Join(root, "feature")
	issues := filepath.Join(feature, "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	design := `---
flowforge:
  schema: 1
  role: design
  areas:
    seam: {revision: 1, anchor: seam}
  open_items:
    - {id: verification-unselected, diagnostic: verification-unselected, severity: gap, affects: [03, 04], anchor: seam}
---
<a id="seam"></a>
`
	complete := "## Execution detail\n\n### Verified contracts\n\n- catalog.go supplies diagnostics.\n\n### Execution scenarios\n\n- Success: ticket is ready.\n- Failure: missing sections are gaps.\n\n### Expected tests\n\n- go test ./internal/tracker/...\n\n### Generated artifacts\n\n- Not applicable — no generated output.\n\n### Conventions\n\n- Reuse existing gap projection.\n"
	skeleton := "## Execution detail\n\n### Verified contracts\n\n- TODO\n"
	write := func(name, detail string) {
		t.Helper()
		body := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# " + strings.TrimSuffix(name, ".md") + "\n**Status:** open\n**Blocked by:** None\n\n" + detail
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01-ready.md", complete)
	write("02-skeleton.md", skeleton)
	write("03-gap.md", complete)
	write("04-mixed.md", skeleton)
	if err := os.WriteFile(filepath.Join(feature, "design.md"), []byte(design), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestFrontierKeepsMixedGapTicketsOutOfNeedsRefine pins the counterexample:
// only a ticket whose sole unwaived gap is `execution-contract-incomplete`
// reaches the refine queue; any second unwaived gap keeps it in `gaps`, and a
// waived incomplete contract leaves the ticket clean.
func TestFrontierKeepsMixedGapTicketsOutOfNeedsRefine(t *testing.T) {
	incompleteOnly := &tracker.Issue{ID: "01", FilePath: "01.md"}
	mixed := &tracker.Issue{ID: "02", FilePath: "02.md"}
	waivedIncomplete := &tracker.Issue{ID: "03", FilePath: "03.md"}
	diagnostics := []tracker.Diagnostic{
		{Code: tracker.DiagnosticExecutionContractIncomplete, Severity: tracker.SeverityGap, Artifact: incompleteOnly.FilePath},
		{Code: tracker.DiagnosticExecutionContractIncomplete, Severity: tracker.SeverityGap, Artifact: mixed.FilePath},
		{Code: "verification-unselected", Severity: tracker.SeverityGap, Artifact: mixed.FilePath},
		{Code: tracker.DiagnosticExecutionContractIncomplete, Severity: tracker.SeverityGap, Artifact: waivedIncomplete.FilePath, Waiver: &tracker.AppliedWaiver{Reason: "accepted for this round"}},
	}
	clean, warnings, needsRefine, gaps, blocked := classifyReady([]*tracker.Issue{incompleteOnly, mixed, waivedIncomplete}, diagnostics)
	if len(clean) != 1 || clean[0] != waivedIncomplete {
		t.Fatalf("waived incomplete contract must stay ready: clean=%#v", clean)
	}
	if len(needsRefine) != 1 || needsRefine[0] != incompleteOnly {
		t.Fatalf("refine-only ticket bucket wrong: needsRefine=%#v", needsRefine)
	}
	if len(gaps) != 1 || gaps[0] != mixed {
		t.Fatalf("mixed-gap ticket must stay in gaps: gaps=%#v", gaps)
	}
	if len(warnings) != 0 || len(blocked) != 0 {
		t.Fatalf("unexpected buckets: warnings=%#v blocked=%#v", warnings, blocked)
	}
}

// TestFrontierRoutesNeedsRefineSeparatelyFromGaps is the three-way routing
// scenario: one proposal publishes READY, NEEDS REFINE, and GAPS queues that
// stay mutually exclusive in both the JSON and the text projection, in the
// required text order, and under --feature scoping.
func TestFrontierRoutesNeedsRefineSeparatelyFromGaps(t *testing.T) {
	root := refineRoutingFixture(t)
	type ref struct {
		ID string `json:"id"`
	}
	ids := func(refs []ref) []string {
		got := make([]string, 0, len(refs))
		for _, r := range refs {
			got = append(got, r.ID)
		}
		return got
	}
	runJSON := func(feature string) (ready, needsRefine, gaps []string) {
		t.Helper()
		cmd := newFrontierCmd()
		frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps, frontierFeature, frontierFull = root, true, false, false, false, feature, false
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		if err := cmd.RunE(cmd, nil); err != nil {
			t.Fatalf("frontier --json (feature %q) failed: %v stdout=%q stderr=%q", feature, err, stdout.String(), stderr.String())
		}
		var out struct {
			Ready       []ref `json:"ready"`
			NeedsRefine []ref `json:"needs_refine"`
			Gaps        []ref `json:"gaps"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal: %v stdout=%q", err, stdout.String())
		}
		return ids(out.Ready), ids(out.NeedsRefine), ids(out.Gaps)
	}

	ready, needsRefine, gaps := runJSON("")
	if got := strings.Join(ready, ","); got != "01" {
		t.Fatalf("ready = %q, want 01", got)
	}
	if got := strings.Join(needsRefine, ","); got != "02" {
		t.Fatalf("needs_refine = %q, want 02", got)
	}
	if got := strings.Join(gaps, ","); got != "03,04" {
		t.Fatalf("gaps = %q, want 03,04", got)
	}
	seen := map[string]int{}
	for _, id := range append(append(append([]string{}, ready...), needsRefine...), gaps...) {
		seen[id]++
	}
	for id, count := range seen {
		if count != 1 {
			t.Fatalf("ticket %q appeared %d times across READY/NEEDS REFINE/GAPS", id, count)
		}
	}

	// --feature scopes the refine queue with the other groups (graph stays
	// global, projection is filtered).
	ready, needsRefine, gaps = runJSON("feature")
	if strings.Join(ready, ",") != "01" || strings.Join(needsRefine, ",") != "02" || strings.Join(gaps, ",") != "03,04" {
		t.Fatalf("feature-scoped routing drifted: ready=%q needs_refine=%q gaps=%q", ready, needsRefine, gaps)
	}
	ready, needsRefine, gaps = runJSON("other-feature")
	if len(ready) != 0 || len(needsRefine) != 0 || len(gaps) != 0 {
		t.Fatalf("out-of-feature projection leaked: ready=%q needs_refine=%q gaps=%q", ready, needsRefine, gaps)
	}

	frontierFeature = ""
	txt := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps, frontierFeature, frontierFull = root, false, false, false, false, "", false
	var stdout, stderr bytes.Buffer
	txt.SetOut(&stdout)
	txt.SetErr(&stderr)
	if err := txt.RunE(txt, nil); err != nil {
		t.Fatalf("frontier text failed: %v stderr=%q", err, stderr.String())
	}
	body := stdout.String()
	readyAt := strings.Index(body, "=== READY")
	refineAt := strings.Index(body, "=== NEEDS REFINE (Run flowforge-refine-ticket) ===")
	gapsAt := strings.Index(body, "=== GAPS ===")
	if readyAt < 0 || refineAt < 0 || gapsAt < 0 || readyAt >= refineAt || refineAt >= gapsAt {
		t.Fatalf("text sections must appear as READY < NEEDS REFINE < GAPS:\n%s", body)
	}
	readySection, refineSection, gapsSection := body[readyAt:refineAt], body[refineAt:gapsAt], body[gapsAt:]
	if !strings.Contains(readySection, "01-ready.md") {
		t.Fatalf("READY section missing the complete ticket:\n%s", readySection)
	}
	if !strings.Contains(refineSection, "02-skeleton.md") || strings.Contains(refineSection, "03-gap.md") || strings.Contains(refineSection, "04-mixed.md") {
		t.Fatalf("NEEDS REFINE section must carry only the refine-only ticket:\n%s", refineSection)
	}
	if !strings.Contains(gapsSection, "03-gap.md") || !strings.Contains(gapsSection, "04-mixed.md") || strings.Contains(gapsSection, "02-skeleton.md") {
		t.Fatalf("GAPS section must carry the gap and mixed-gap tickets:\n%s", gapsSection)
	}
}

func featureProjectionFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	fm := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n"
	execContract := "\n\n## Execution detail\n\n### Verified contracts\n\n- frontier.go owns the frontier projection.\n\n### Execution scenarios\n\n- Success: scoped output lists only the feature's tickets.\n- Failure: cross-feature references stay visible.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable.\n\n### Conventions\n\n- Reuse existing frontier logic.\n"

	write := func(feature, name, blockedBy string) {
		issues := filepath.Join(root, feature, "issues")
		if err := os.MkdirAll(issues, 0o755); err != nil {
			t.Fatal(err)
		}
		body := fm + "# " + strings.TrimSuffix(name, ".md") + "\n**Status:** open\n**Blocked by:** " + blockedBy + "\n" + execContract
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("featureA", "01-ready.md", "None")
	write("featureA", "02-waiting.md", "01")
	write("featureB", "03-other.md", "None")
	return root
}

func TestFrontierFeatureProjection(t *testing.T) {
	cmd := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps, frontierFeature, frontierFull = featureProjectionFixture(t), true, false, false, false, "featureA", false
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("frontier failed: %v", err)
	}
	var result struct {
		Ready []struct {
			ID      string `json:"id"`
			Feature string `json:"feature"`
		} `json:"ready"`
		Blocked []struct {
			ID        string   `json:"id"`
			WaitingOn []string `json:"waiting_on"`
		} `json:"blocked"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v stdout=%q", err, stdout.String())
	}
	for _, entry := range result.Ready {
		if entry.Feature != "featureA" {
			t.Fatalf("scoped ready must contain only featureA tickets, got feature %q", entry.Feature)
		}
		if entry.ID == "03" {
			t.Fatal("scoped ready must not contain featureB tickets")
		}
	}
	foundWaiting := false
	for _, b := range result.Blocked {
		if b.ID == "02" {
			foundWaiting = true
			if len(b.WaitingOn) == 0 || !strings.Contains(b.WaitingOn[0], "01") {
				t.Fatalf("blocked 02 must keep its waiting_on reference to 01, got %v", b.WaitingOn)
			}
		}
		if b.ID == "03" {
			t.Fatal("scoped blocked must not contain featureB tickets")
		}
	}
	if !foundWaiting {
		t.Fatal("in-feature blocked ticket 02 must appear in scoped output")
	}
	if len(stdout.String()) > MaxAgentOutputBytes {
		t.Fatalf("scoped JSON exceeds MaxAgentOutputBytes: %d bytes", len(stdout.String()))
	}
}

func TestFrontierTextModeSummary(t *testing.T) {
	// A ready ticket keeps the text path past its empty-queue early exit; a
	// contract-less ticket in another feature supplies gap diagnostics.
	root := featureProjectionFixture(t)
	brokenDir := filepath.Join(root, "featureB", "issues")
	if err := os.MkdirAll(brokenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	broken := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 04-broken\n**Status:** open\n**Blocked by:** None\n"
	if err := os.WriteFile(filepath.Join(brokenDir, "04-broken.md"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps, frontierFeature, frontierFull = root, false, false, false, false, "", false
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("frontier failed: %v", err)
	}
	errText := stderr.String()
	if !strings.Contains(errText, "diagnostics gap:execution-contract-incomplete:") {
		t.Fatalf("summary must carry a count line, stderr=%q", errText)
	}
	if !strings.Contains(errText, "--full for all diagnostics") {
		t.Fatalf("summary must carry the --full hint, stderr=%q", errText)
	}
	if strings.Contains(errText, " — ") {
		t.Fatalf("default text mode must not print verbatim diagnostic messages, stderr=%q", errText)
	}

	cmdFull := newFrontierCmd()
	// Flag registration resets package vars to defaults; re-assert dir too.
	frontierDir, frontierFull = root, true
	var stdoutFull, stderrFull bytes.Buffer
	cmdFull.SetOut(&stdoutFull)
	cmdFull.SetErr(&stderrFull)
	if err := cmdFull.RunE(cmdFull, nil); err != nil {
		t.Fatalf("frontier --full failed: %v", err)
	}
	if !strings.Contains(stderrFull.String(), " — ") {
		t.Fatalf("--full must print verbatim diagnostics with messages, stderr=%q", stderrFull.String())
	}
	frontierFull = false
}

func TestBlockedEvidenceFrontierClassification(t *testing.T) {
	clean := &tracker.Issue{ID: "01", FilePath: "01-clean.md"}
	blockedEvidence := &tracker.Issue{ID: "02", FilePath: "02-blocked.md"}
	diagnostics := []tracker.Diagnostic{
		{Code: tracker.DiagnosticBlockedEvidencePresent, Severity: tracker.SeverityWarning, Artifact: blockedEvidence.FilePath},
	}
	gotClean, gotWarnings, gotNeedsRefine, gotGaps, gotBlocked := classifyReady([]*tracker.Issue{clean, blockedEvidence}, diagnostics)
	if len(gotClean) != 1 || gotClean[0] != clean || len(gotWarnings) != 1 || gotWarnings[0] != blockedEvidence || len(gotNeedsRefine) != 0 || len(gotGaps) != 0 || len(gotBlocked) != 0 {
		t.Fatalf("blocked-evidence warning must land in warnings bucket, not clean ready: clean=%v warnings=%v needsRefine=%v gaps=%v blocked=%v", gotClean, gotWarnings, gotNeedsRefine, gotGaps, gotBlocked)
	}

	root := blockedEvidenceFrontierFixture(t)
	ticketPath := filepath.Join(root, "feature", "issues", "01-blocked.md")
	original, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	restore := func() {
		if err := os.WriteFile(ticketPath, original, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps = root, true, false, false, false
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("frontier failed: %v stdout=%q", err, stdout.String())
	}
	var result struct {
		Ready            []*tracker.Issue `json:"ready"`
		ReadyWithWarning []*tracker.Issue `json:"ready_with_warnings"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v stdout=%q", err, stdout.String())
	}
	for _, issue := range result.Ready {
		if issue.ID == "01" {
			t.Fatal("blocked-evidence ticket must not enter clean ready")
		}
	}
	var inWarnings bool
	for _, issue := range result.ReadyWithWarning {
		if issue.ID == "01" {
			inWarnings = true
		}
	}
	if !inWarnings {
		t.Fatalf("blocked-evidence ticket missing from ready_with_warnings: %s", stdout.String())
	}

	runFrontier := func(strict bool) (string, string, error) {
		cmd := newFrontierCmd()
		frontierDir, frontierQuiet, frontierJSON, frontierStrict, frontierIncludeGaps = root, true, false, strict, false
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		err := cmd.RunE(cmd, nil)
		return stdout.String(), stderr.String(), err
	}
	stdoutText, stderrText, err := runFrontier(false)
	if err != nil || !strings.Contains(stdoutText, "01-blocked.md") || !strings.Contains(stderrText, "blocked-evidence-present") {
		t.Fatalf("default frontier projection failed stdout=%q stderr=%q err=%v", stdoutText, stderrText, err)
	}
	stdoutText, stderrText, err = runFrontier(true)
	if err == nil || strings.Contains(stdoutText, "01-blocked.md") || !strings.Contains(stderrText, "blocked-evidence-present") {
		t.Fatalf("strict frontier must exclude the blocked-evidence ticket stdout=%q stderr=%q err=%v", stdoutText, stderrText, err)
	}

	runCheck := func(strict bool) (string, error) {
		cmd := newCheckCmd()
		checkDir, checkJSON, checkStrict = root, false, strict
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		err := cmd.RunE(cmd, nil)
		return stderr.String(), err
	}
	stderrText, err = runCheck(false)
	if err != nil || !strings.Contains(stderrText, "blocked-evidence-present") {
		t.Fatalf("default check must print the diagnostic and stay valid stderr=%q err=%v", stderrText, err)
	}
	stderrText, err = runCheck(true)
	if err == nil || !strings.Contains(stderrText, "blocked-evidence-present") {
		t.Fatalf("strict check must fail on blocked-evidence warning stderr=%q err=%v", stderrText, err)
	}

	closed := strings.Replace(string(original), "**Status:** open", "**Status:** closed\n\n## Completion evidence\n\n- go test ./internal/... passed.", 1)
	if err := os.WriteFile(ticketPath, []byte(closed), 0o644); err != nil {
		t.Fatal(err)
	}
	if stderrText, err = runCheck(true); err != nil || strings.Contains(stderrText, "blocked-evidence-present") {
		t.Fatalf("closed ticket must not report blocked evidence stderr=%q err=%v", stderrText, err)
	}

	consumed := strings.Replace(string(original), "\n## Blocked evidence\n\n- Verbatim: exit status 1\n- cmd: go test ./... (exit 1)\n- Next: inspect the failing package\n", "", 1)
	if err := os.WriteFile(ticketPath, []byte(consumed), 0o644); err != nil {
		t.Fatal(err)
	}
	if stderrText, err = runCheck(true); err != nil || strings.Contains(stderrText, "blocked-evidence-present") {
		t.Fatalf("consumed section must clear the diagnostic stderr=%q err=%v", stderrText, err)
	}
	restore()
}

func blockedEvidenceFrontierFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	execContract := "## Execution detail\n\n### Verified contracts\n\n- catalog.go owns ticket diagnostics.\n\n### Execution scenarios\n\n- Success: open ticket reports blocked evidence.\n- Failure: closed or consumed tickets stay silent.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable — diagnostics are computed at runtime.\n\n### Conventions\n\n- Reuse existing warning projection.\n"
	blockedSection := "\n## Blocked evidence\n\n- Verbatim: exit status 1\n- cmd: go test ./... (exit 1)\n- Next: inspect the failing package\n"
	ticket := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01: Blocked\n**Status:** open\n**Blocked by:** None\n\n" + execContract + blockedSection
	if err := os.WriteFile(filepath.Join(issues, "01-blocked.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func frontierGapFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	feature := filepath.Join(root, "feature")
	issues := filepath.Join(feature, "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	design := `---
flowforge:
  schema: 1
  role: design
  areas:
    seam: {revision: 1, anchor: seam}
  open_items:
    - {id: verification-unselected, diagnostic: verification-unselected, severity: gap, affects: [01], anchor: seam}
---
<a id="seam"></a>
`
	ticket := `---
flowforge:
  schema: 1
  role: ticket
---
# 01: Gap
**Status:** open
**Blocked by:** None
`
	if err := os.WriteFile(filepath.Join(feature, "design.md"), []byte(design), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issues, "01-gap.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func executionContractFrontierFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	complete := "## Execution detail\n\n### Verified contracts\n\n- catalog.go supplies diagnostics.\n\n### Execution scenarios\n\n- Success: ticket is ready.\n- Failure: missing sections are gaps.\n\n### Expected tests\n\n- go test ./internal/tracker/...\n\n### Generated artifacts\n\n- Not applicable — no generated output.\n\n### Conventions\n\n- Reuse existing gap projection.\n"
	write := func(name, detail string) {
		t.Helper()
		body := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# " + name + "\n**Status:** open\n**Blocked by:** None\n\n" + detail
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01-complete.md", complete)
	write("02-incomplete.md", "## Execution detail\n\n### Verified contracts\n\n- TODO\n")
	return root
}

func TestFrontierExcludesNeedsRepairAndDispatchesRepair(t *testing.T) {
	root := t.TempDir()
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	fm := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n"
	execContract := "\n\n## Execution detail\n\n### Verified contracts\n\n- parser.go owns header parsing.\n\n### Execution scenarios\n\n- Success: repair is dispatched.\n- Failure: needs-repair is excluded.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable.\n\n### Conventions\n\n- Reuse existing frontier logic.\n"
	writeTicket := func(name, status, blockedBy, repairOf string) {
		header := "# " + strings.TrimSuffix(name, ".md") + "\n**Status:** " + status + "\n"
		if repairOf != "" {
			header += "**Repair of:** " + repairOf + "\n"
		}
		header += "**Blocked by:** " + blockedBy + "\n"
		body := fm + header + execContract
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeTicket("01-original.md", "needs-repair", "None", "")
	writeTicket("02-repair.md", "open", "None", "01")
	writeTicket("03-downstream.md", "open", "02", "")

	cmd := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict, frontierIncludeGaps = root, true, false, false, false
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("frontier failed: %v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	var result struct {
		Ready   []*tracker.Issue `json:"ready"`
		Blocked []struct {
			ID        string   `json:"id"`
			WaitingOn []string `json:"waiting_on"`
		} `json:"blocked"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v stdout=%q", err, stdout.String())
	}
	for _, issue := range result.Ready {
		if issue.ID == "01" {
			t.Fatal("needs-repair ticket must not be in ready")
		}
	}
	var repairReady bool
	for _, issue := range result.Ready {
		if issue.ID == "02" {
			repairReady = true
		}
	}
	if !repairReady {
		t.Fatal("repair ticket must be in ready")
	}
	var downstreamBlocked bool
	for _, b := range result.Blocked {
		if b.ID == "03" {
			downstreamBlocked = true
			found := false
			for _, w := range b.WaitingOn {
				if w == "02" {
					found = true
				}
			}
			if !found {
				t.Fatalf("downstream 03 should wait on 02, got %v", b.WaitingOn)
			}
		}
	}
	if !downstreamBlocked {
		t.Fatal("downstream ticket 03 should be blocked waiting on repair 02")
	}
}

func TestRenderPiWorkflow(t *testing.T) {
	// Titles/paths carry quotes, backticks, and newlines to prove every dynamic
	// string lands in JSON-encoded form and cannot break the script syntax.
	nastyTitle := "quote \" backtick ` newline\nand 'single'"
	nastyPath := "docs/proposals/x\"y/issues/01-a`b.md"
	ready := []*tracker.Issue{
		{ID: "01", FilePath: nastyPath, Title: nastyTitle},
		{ID: "02", FilePath: "docs/proposals/demo/issues/02-clean.md", Title: "Clean title"},
	}
	out := renderPiWorkflow(ready, "docs/proposals")

	if !strings.HasPrefix(out, "const tickets = [") {
		t.Fatalf("output must start with the tickets array, got: %q", out)
	}
	if strings.Contains(out, "function") || strings.Contains(out, "=>") {
		t.Fatalf("workflowScript must not contain function or arrow tokens: %q", out)
	}
	if got := strings.Count(out, "runs.run("); got != len(ready) {
		t.Fatalf("expected exactly %d runs.run calls, got %d", len(ready), got)
	}
	if got := strings.Count(out, `agent: "flowforge-implementer"`); got != len(ready) {
		t.Fatalf("expected each runs.run to pin the flowforge-implementer agent, got %d occurrences", got)
	}
	// context: "fresh" must be pinned on every launch: omitting it lets
	// pi-subagents global defaultSubagentContext/defaultContext settings fork
	// the parent session instead of guaranteeing a fresh execution context.
	if got := strings.Count(out, `context: "fresh"`); got != len(ready) {
		t.Fatalf("expected each runs.run to pin context: \"fresh\", got %d occurrences", got)
	}
	if got := strings.Count(out, `gate: { command: "flowforge check --dir docs/proposals" }`); got != len(ready) {
		t.Fatalf("expected each runs.run to carry the structural gate, got %d occurrences", got)
	}
	// Nasty strings must appear exactly in json.Marshal encoded form.
	for _, s := range []string{nastyTitle, nastyPath, "01", "02"} {
		encoded, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, string(encoded)) {
			t.Fatalf("expected encoded form %s of %q to appear verbatim in output:\n%s", encoded, s, out)
		}
	}
	// A raw newline inside a string literal would break JS syntax; the encoded
	// title must sit on one line, so line count matches structural newlines only.
	if !strings.Contains(out, "newline\\nand") {
		t.Fatalf("newline in title must be encoded as \\n, got:\n%s", out)
	}
	// Guidance bracketing: static prefix/suffix concatenated with the indexed path.
	if !strings.Contains(out, jsString(piWorkflowTaskPrefix)+" + tickets[0].path + "+jsString(piWorkflowTaskSuffix)) {
		t.Fatalf("task must compose prefix + ticket path + suffix, got:\n%s", out)
	}
	// Fail-fast return and final success return are explicit.
	if !strings.Contains(out, "return \"STOPPED at ticket \" + tickets[0].key") {
		t.Fatalf("missing fail-fast STOPPED return:\n%s", out)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "ticket(s) dispatched and verified.\";") {
		t.Fatalf("missing explicit success return:\n%s", out)
	}
	// Idempotent rendering.
	if again := renderPiWorkflow(ready, "docs/proposals"); again != out {
		t.Fatal("renderPiWorkflow must be deterministic for identical input")
	}
}

func TestRenderPiWorkflowEmptyBatch(t *testing.T) {
	out := renderPiWorkflow(nil, "docs/proposals")
	if !strings.HasPrefix(out, "return 'No ready tickets") {
		t.Fatalf("empty batch must start with the no-ready return, got: %q", out)
	}
	if strings.Contains(out, "for") || strings.Contains(out, "runs.run") {
		t.Fatalf("empty batch must not emit the loop skeleton, got: %q", out)
	}
}

func standardsGateFrontierFixture(t *testing.T, gatedConstraints string) string {
	t.Helper()
	root := t.TempDir()
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	execContract := "## Execution detail\n\n### Verified contracts\n\n- catalog.go owns ticket diagnostics.\n\n### Execution scenarios\n\n- Success: marked ticket stays ready.\n- Failure: unmarked ticket leaves the queue.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable — diagnostics are computed at runtime.\n\n### Conventions\n\n- Reuse existing blocker projection.\n"
	write := func(name, constraints string) {
		t.Helper()
		body := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# " + name + "\n**Status:** open\n**Blocked by:** None\n\n" + execContract + "\n## Constraints\n\n" + constraints + "\n"
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01-marked.md", "- must keep behavior\n- Write set: internal/tracker/\n")
	write("02-gated.md", gatedConstraints)
	return root
}

func runStandardsGateFrontier(t *testing.T, root string) (string, string, error) {
	t.Helper()
	cmd := newFrontierCmd()
	frontierDir, frontierQuiet, frontierJSON, frontierStrict, frontierIncludeGaps = root, true, false, false, false
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	err := cmd.RunE(cmd, nil)
	return stdout.String(), stderr.String(), err
}

// TestFrontierExcludesStandardsMarkerMissingTickets pins the blocker arm: a
// Write-set ticket without any standards marker leaves the dispatch queue and
// frontier prints the repair guidance on stderr.
func TestFrontierExcludesStandardsMarkerMissingTickets(t *testing.T) {
	root := standardsGateFrontierFixture(t, "- keep the change small\n- Write set: internal/tracker/\n")
	stdoutText, stderrText, err := runStandardsGateFrontier(t, root)
	if err != errPolicyViolation {
		t.Fatalf("blocker must fail the frontier policy: err=%v stdout=%q stderr=%q", err, stdoutText, stderrText)
	}
	if !strings.Contains(stdoutText, "01-marked.md") || strings.Contains(stdoutText, "02-gated.md") {
		t.Fatalf("missing-marker ticket must leave the ready queue: stdout=%q", stdoutText)
	}
	if !strings.Contains(stderrText, string(tracker.DiagnosticStandardsMarkerMissing)) || !strings.Contains(stderrText, "return to Plan and rerun standards extraction") {
		t.Fatalf("stderr must carry the standards gate guidance: stderr=%q", stderrText)
	}
}

// TestFrontierExcludesStandardsPendingTickets pins the warning arm: a pending
// ticket is escalated out of ready (the implementer preflight would only
// bounce it) while the diagnostic itself stays a warning, not a blocker.
func TestFrontierExcludesStandardsPendingTickets(t *testing.T) {
	root := standardsGateFrontierFixture(t, "- standards: pending\n- Write set: internal/tracker/\n")
	stdoutText, stderrText, err := runStandardsGateFrontier(t, root)
	if err != nil {
		t.Fatalf("pending ticket must not raise a blocker policy error: err=%v stdout=%q stderr=%q", err, stdoutText, stderrText)
	}
	if !strings.Contains(stdoutText, "01-marked.md") || strings.Contains(stdoutText, "02-gated.md") {
		t.Fatalf("pending ticket must leave the ready queue: stdout=%q", stdoutText)
	}
	if !strings.Contains(stderrText, string(tracker.DiagnosticStandardsPending)) || !strings.Contains(stderrText, "return to Plan and rerun standards extraction") {
		t.Fatalf("stderr must carry the standards gate guidance: stderr=%q", stderrText)
	}
}

// --- 03: journal stage gate exclusion (arming) ---

// journalGateFrontierFixture writes a project config plus one marker-complete
// Write-set ticket and deliberately no journal.md, so the armed stage gate is
// the only gate in play.
func journalGateFrontierFixture(t *testing.T, configBody string) string {
	t.Helper()
	root := t.TempDir()
	configDir := filepath.Join(root, ".flowforge")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte("version: 5.0.0\n"+configBody), 0o644); err != nil {
		t.Fatal(err)
	}
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	execContract := "## Execution detail\n\n### Verified contracts\n\n- catalog.go owns ticket diagnostics.\n\n### Execution scenarios\n\n- Success: gated ticket stays out.\n- Failure: missing journal blocks dispatch.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable — diagnostics are computed at runtime.\n\n### Conventions\n\n- Reuse existing blocker projection.\n"
	body := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01-gated.md\n**Status:** open\n**Blocked by:** None\n\n" + execContract + "\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"
	if err := os.WriteFile(filepath.Join(issues, "01-gated.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// writeJournalGateJournal gives the fixture's proposal a complete active-round
// journal (align skipped with reason, design done).
func writeJournalGateJournal(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "feature")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nflowforge:\n  schema: 1\n  role: journal\n  id: feature-journal\n  events:\n" +
		"  - {round: 1, stage: align, action: skipped, reason: \"fast-track\"}\n" +
		"  - {round: 1, stage: design, action: done}\n" +
		"---\n# Journal\n"
	if err := os.WriteFile(filepath.Join(dir, "journal.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFrontierExcludesJournalGateBlockers pins the generic blocker channel both
// journal gate codes ride: SeverityBlocker alone moves them out of ready, so
// classifyReady needs no journal-specific branch.
func TestFrontierExcludesJournalGateBlockers(t *testing.T) {
	missing := &tracker.Issue{ID: "01", FilePath: "01.md"}
	incomplete := &tracker.Issue{ID: "02", FilePath: "02.md"}
	clean := &tracker.Issue{ID: "03", FilePath: "03.md"}
	diagnostics := []tracker.Diagnostic{
		{Code: tracker.DiagnosticJournalMissing, Severity: tracker.SeverityBlocker, Artifact: missing.FilePath},
		{Code: tracker.DiagnosticJournalStageIncomplete, Severity: tracker.SeverityBlocker, Artifact: incomplete.FilePath},
	}

	gotClean, gotWarnings, gotNeedsRefine, gotGaps, gotBlocked := classifyReady([]*tracker.Issue{missing, incomplete, clean}, diagnostics)
	if len(gotClean) != 1 || gotClean[0] != clean {
		t.Fatalf("clean = %#v, want only %s", gotClean, clean.FilePath)
	}
	if len(gotBlocked) != 2 || gotBlocked[0] != missing || gotBlocked[1] != incomplete {
		t.Fatalf("journal gate blockers must leave ready: blocked=%#v", gotBlocked)
	}
	if len(gotWarnings) != 0 || len(gotNeedsRefine) != 0 || len(gotGaps) != 0 {
		t.Fatalf("unexpected buckets: warnings=%#v needsRefine=%#v gaps=%#v", gotWarnings, gotNeedsRefine, gotGaps)
	}
}

// TestFrontierJournalGateUsesConfigMarker is the end-to-end arming check:
// catalog_discovery passes config journal.migrated into tracker.Options, so a
// migrated project with no journal.md drops the ticket and names the code.
func TestFrontierJournalGateUsesConfigMarker(t *testing.T) {
	root := journalGateFrontierFixture(t, "journal:\n  migrated: true\n  migrated_at: \"2026-10-12T09:00:00Z\"\n")
	stdoutText, stderrText, err := runStandardsGateFrontier(t, root)
	if err != errPolicyViolation {
		t.Fatalf("journal-missing blocker must fail the frontier policy: err=%v stdout=%q stderr=%q", err, stdoutText, stderrText)
	}
	if strings.Contains(stdoutText, "01-gated.md") {
		t.Fatalf("gated ticket must leave the ready queue: stdout=%q", stdoutText)
	}
	if !strings.Contains(stderrText, string(tracker.DiagnosticJournalMissing)) {
		t.Fatalf("stderr must name the journal gate code: stderr=%q", stderrText)
	}
}

// TestFrontierJournalGateSilentWhenMarkerUnset pins the arming lever end to
// end: the same proposal without the marker keeps its ticket ready.
func TestFrontierJournalGateSilentWhenMarkerUnset(t *testing.T) {
	root := journalGateFrontierFixture(t, "journal:\n  migrated: false\n")
	stdoutText, stderrText, err := runStandardsGateFrontier(t, root)
	if err != nil {
		t.Fatalf("unarmed gate must not block: err=%v stdout=%q stderr=%q", err, stdoutText, stderrText)
	}
	if !strings.Contains(stdoutText, "01-gated.md") {
		t.Fatalf("unarmed gate must keep the ticket ready: stdout=%q stderr=%q", stdoutText, stderrText)
	}
	if strings.Contains(stderrText, string(tracker.DiagnosticJournalMissing)) {
		t.Fatalf("unarmed gate must stay silent: stderr=%q", stderrText)
	}
}

// TestFrontierJournalGatePassesCompleteActiveRound pins the success scenario:
// an armed project whose journal finished align and design dispatches normally.
func TestFrontierJournalGatePassesCompleteActiveRound(t *testing.T) {
	root := journalGateFrontierFixture(t, "journal:\n  migrated: true\n")
	writeJournalGateJournal(t, root)
	stdoutText, stderrText, err := runStandardsGateFrontier(t, root)
	if err != nil {
		t.Fatalf("complete active round must stay ready: err=%v stdout=%q stderr=%q", err, stdoutText, stderrText)
	}
	if !strings.Contains(stdoutText, "01-gated.md") {
		t.Fatalf("complete active round must keep the ticket ready: stdout=%q stderr=%q", stdoutText, stderrText)
	}
}

// TestRootFrontierQuietSeparatesStdoutAndStderr pins Change 2 for the text
// frontier path through the real entry path: `frontier --quiet` writes only
// ready ticket paths to stdout while diagnostics stay on stderr. Before the
// fix the ready paths went through Cobra's OutOrStderr() default and landed on
// stderr together with the diagnostics.
func TestRootFrontierQuietSeparatesStdoutAndStderr(t *testing.T) {
	root := standardsGateFrontierFixture(t, "- standards: pending\n- Write set: internal/tracker/\n")
	stdoutText, stderrText, err := captureRootStreams(t, "frontier", "--dir", root, "--quiet")
	if err != nil {
		t.Fatalf("pending ticket must not raise a blocker policy error: err=%v stdout=%q stderr=%q", err, stdoutText, stderrText)
	}
	if !strings.Contains(stdoutText, "01-marked.md") {
		t.Fatalf("ready ticket path must land on stdout, stdout=%q stderr=%q", stdoutText, stderrText)
	}
	lines := strings.Split(strings.TrimSpace(stdoutText), "\n")
	if strings.TrimSpace(stdoutText) == "" || len(lines) == 0 {
		t.Fatalf("stdout must carry at least one ready path, stdout=%q", stdoutText)
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			t.Fatalf("stdout must not carry blank ready lines, stdout=%q", stdoutText)
		}
		if !strings.HasPrefix(line, string(filepath.Separator)) {
			t.Fatalf("every stdout line must be an absolute ticket path, got %q in %q", line, stdoutText)
		}
		if _, statErr := os.Stat(line); statErr != nil {
			t.Fatalf("stdout ready path %q must exist: %v", line, statErr)
		}
	}
	if !strings.Contains(stderrText, "warning:") || !strings.Contains(stderrText, "standards-pending") {
		t.Fatalf("diagnostics must stay on stderr, stderr=%q stdout=%q", stderrText, stdoutText)
	}
	if strings.Contains(stderrText, "01-marked.md") {
		t.Fatalf("ready ticket paths must not be echoed on stderr, stderr=%q", stderrText)
	}
}

// reviewRoundCapFrontierFixture publishes one clean ticket and one ticket that
// has already converged Round 2 with an unchecked Fix: Change. With waived set
// the capped ticket carries the exact waiver that releases the gate.
func reviewRoundCapFrontierFixture(t *testing.T, waived bool) string {
	t.Helper()
	root := t.TempDir()
	issues := filepath.Join(root, "feature", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	execContract := "## Execution detail\n\n### Verified contracts\n\n- catalog_convergence.go owns the review convergence gate.\n\n### Execution scenarios\n\n- Success: a waived ticket stays ready.\n- Failure: a capped ticket leaves the queue.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable — diagnostics are computed at runtime.\n\n### Conventions\n\n- Reuse the existing gap projection.\n"
	constraints := "\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"

	clean := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01-clean.md\n**Status:** open\n**Blocked by:** None\n\n" + execContract + constraints
	if err := os.WriteFile(filepath.Join(issues, "01-clean.md"), []byte(clean), 0o644); err != nil {
		t.Fatal(err)
	}

	frontmatter := "---\nflowforge:\n  schema: 1\n  role: ticket\n"
	if waived {
		frontmatter += "  waivers:\n    - {diagnostic: review-round-cap, target: cli-convergence-gates, reason: \"User approved a third review round\"}\n"
	}
	frontmatter += "---\n"
	capped := frontmatter + "# 02-capped.md\n**Status:** open\n**Blocked by:** None\n\n" + execContract +
		"\n## Review rounds\n\n### Round 0\n\n- axis: standards\n\n### Round 1\n\n- axis: standards\n\n### Round 2\n\n- axis: standards\n\n" +
		"## Changes\n\n- [ ] 2. Fix: repair the round two finding\n" + constraints
	if err := os.WriteFile(filepath.Join(issues, "02-capped.md"), []byte(capped), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

type frontierQueueEntry struct {
	FilePath string `json:"file_path"`
}

func runReviewRoundCapFrontier(t *testing.T, root string) map[string][]frontierQueueEntry {
	t.Helper()
	cmd := newFrontierCmd()
	frontierDir, frontierJSON, frontierQuiet, frontierStrict = root, true, false, false
	frontierIncludeGaps, frontierFeature, frontierFull, frontierPiWorkflow = false, "", false, false
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatalf("frontier with a gap-only violation must not fail the policy: %v stderr=%q", err, stderr.String())
	}
	if len(stdout.Bytes()) > MaxAgentOutputBytes {
		t.Fatalf("frontier JSON emitted %d bytes > MaxAgentOutputBytes %d", len(stdout.Bytes()), MaxAgentOutputBytes)
	}
	var out struct {
		Ready       []frontierQueueEntry `json:"ready"`
		NeedsRefine []frontierQueueEntry `json:"needs_refine"`
		Gaps        []frontierQueueEntry `json:"gaps"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("frontier JSON must parse: %v: %s", err, stdout.String())
	}
	return map[string][]frontierQueueEntry{
		"ready":        out.Ready,
		"needs_refine": out.NeedsRefine,
		"gaps":         out.Gaps,
	}
}

func queueHasFilePath(entries []frontierQueueEntry, name string) bool {
	for _, entry := range entries {
		if strings.HasSuffix(entry.FilePath, name) {
			return true
		}
	}
	return false
}

// TestFrontierRoutesReviewRoundCapTicketsToGaps pins the channel the design
// relies on: a non-waived `review-round-cap` gap moves the ticket out of READY
// and NEEDS REFINE into GAPS without touching classifyReady, the exact waiver
// releases it back to READY, and the projected output stays inside the
// MaxAgentOutputBytes budget.
func TestFrontierRoutesReviewRoundCapTicketsToGaps(t *testing.T) {
	blocked := runReviewRoundCapFrontier(t, reviewRoundCapFrontierFixture(t, false))
	if !queueHasFilePath(blocked["ready"], "01-clean.md") {
		t.Fatalf("the clean ticket must stay ready: %v", blocked["ready"])
	}
	if !queueHasFilePath(blocked["gaps"], "02-capped.md") {
		t.Fatalf("review-round-cap must land the ticket in gaps: %v", blocked["gaps"])
	}
	if queueHasFilePath(blocked["ready"], "02-capped.md") || queueHasFilePath(blocked["needs_refine"], "02-capped.md") {
		t.Fatalf("capped ticket must leave ready and needs_refine: ready=%v needs_refine=%v", blocked["ready"], blocked["needs_refine"])
	}

	waived := runReviewRoundCapFrontier(t, reviewRoundCapFrontierFixture(t, true))
	if !queueHasFilePath(waived["ready"], "02-capped.md") {
		t.Fatalf("the exact waiver must release the ticket back to ready: %v", waived["ready"])
	}
	if queueHasFilePath(waived["gaps"], "02-capped.md") {
		t.Fatalf("a waived ticket must leave gaps: %v", waived["gaps"])
	}
}

// TestFrontierRoutesConvergenceHardCapsToGaps pins design
// cli-convergence-hardening 1.2: unwaived `round0-recheck-cap` and
// `fix-change-cap` tickets automatically route into GAPS (never READY or
// NEEDS REFINE) without modifying classifyReady, stay within the 16KB output
// budget, and leave GAPS once exact waivers are applied.
func TestFrontierRoutesConvergenceHardCapsToGaps(t *testing.T) {
	buildFixture := func(waived bool) string {
		t.Helper()
		root := t.TempDir()
		issues := filepath.Join(root, "feature", "issues")
		if err := os.MkdirAll(issues, 0o755); err != nil {
			t.Fatal(err)
		}
		execContract := "## Execution detail\n\n### Verified contracts\n\n- catalog_convergence.go owns the convergence caps.\n\n### Execution scenarios\n\n- Success: waived tickets leave gaps.\n- Failure: unwaived caps land in gaps.\n\n### Expected tests\n\n- go test ./internal/command/...\n\n### Generated artifacts\n\n- Not applicable — diagnostics are computed at runtime.\n\n### Conventions\n\n- Reuse the existing gap projection.\n"
		constraints := "\n## Constraints\n\n- must keep behavior\n- Write set: internal/tracker/\n"

		clean := "---\nflowforge:\n  schema: 1\n  role: ticket\n---\n# 01-clean.md\n**Status:** open\n**Blocked by:** None\n\n" + execContract + constraints
		if err := os.WriteFile(filepath.Join(issues, "01-clean.md"), []byte(clean), 0o644); err != nil {
			t.Fatal(err)
		}

		r0FM := "---\nflowforge:\n  schema: 1\n  role: ticket\n"
		if waived {
			r0FM += "  waivers:\n    - {diagnostic: round0-recheck-cap, target: cli-convergence-gates, reason: \"User approved extra Round 0 recheck\"}\n"
		}
		r0FM += "---\n"
		round0Capped := r0FM + "# 02-round0-capped.md\n**Status:** open\n**Blocked by:** None\n\n" + execContract +
			"\n## Review rounds\n\n### Round 0\n\n- status: partial\n\n### Round 0 (recheck 1)\n\n- status: partial\n\n### Round 0 (recheck 2)\n\n- status: partial\n\n" +
			"## Changes\n\n- [ ] 2. Fix: close round 0 gap\n" + constraints
		if err := os.WriteFile(filepath.Join(issues, "02-round0-capped.md"), []byte(round0Capped), 0o644); err != nil {
			t.Fatal(err)
		}

		fixFM := "---\nflowforge:\n  schema: 1\n  role: ticket\n"
		if waived {
			fixFM += "  waivers:\n    - {diagnostic: fix-change-cap, target: cli-convergence-gates, reason: \"User approved fix continuation\"}\n"
		}
		fixFM += "---\n"
		var fixes strings.Builder
		for i := 1; i <= 11; i++ {
			fixes.WriteString(fmt.Sprintf("- [ ] %d. Fix: repair item %d\n", i, i))
		}
		fixCapped := fixFM + "# 03-fix-capped.md\n**Status:** open\n**Blocked by:** None\n\n" + execContract +
			"\n## Review rounds\n\n### Round 1\n\n- axis: standards\n\n## Changes\n\n" + fixes.String() + constraints
		if err := os.WriteFile(filepath.Join(issues, "03-fix-capped.md"), []byte(fixCapped), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}

	runJSON := func(root string) map[string][]frontierQueueEntry {
		t.Helper()
		cmd := newFrontierCmd()
		frontierDir, frontierJSON, frontierQuiet, frontierStrict = root, true, false, false
		frontierIncludeGaps, frontierFeature, frontierFull, frontierPiWorkflow = false, "", false, false
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		if err := cmd.RunE(cmd, nil); err != nil {
			t.Fatalf("frontier failed: %v stderr=%q", err, stderr.String())
		}
		if len(stdout.Bytes()) > MaxAgentOutputBytes {
			t.Fatalf("frontier JSON emitted %d bytes > MaxAgentOutputBytes %d", len(stdout.Bytes()), MaxAgentOutputBytes)
		}
		var out struct {
			Ready             []frontierQueueEntry `json:"ready"`
			ReadyWithWarnings []frontierQueueEntry `json:"ready_with_warnings"`
			NeedsRefine       []frontierQueueEntry `json:"needs_refine"`
			Gaps              []frontierQueueEntry `json:"gaps"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatalf("frontier JSON unmarshal: %v (%s)", err, stdout.String())
		}
		return map[string][]frontierQueueEntry{
			"ready":               out.Ready,
			"ready_with_warnings": out.ReadyWithWarnings,
			"needs_refine":        out.NeedsRefine,
			"gaps":                out.Gaps,
		}
	}

	blocked := runJSON(buildFixture(false))
	if !queueHasFilePath(blocked["ready"], "01-clean.md") {
		t.Fatalf("clean ticket must stay ready: %v", blocked["ready"])
	}
	for _, name := range []string{"02-round0-capped.md", "03-fix-capped.md"} {
		if !queueHasFilePath(blocked["gaps"], name) {
			t.Fatalf("%s must land in gaps: %v", name, blocked["gaps"])
		}
		if queueHasFilePath(blocked["ready"], name) || queueHasFilePath(blocked["ready_with_warnings"], name) || queueHasFilePath(blocked["needs_refine"], name) {
			t.Fatalf("%s must stay out of ready/ready_with_warnings/needs_refine", name)
		}
	}

	waived := runJSON(buildFixture(true))
	if !queueHasFilePath(waived["ready"], "02-round0-capped.md") {
		t.Fatalf("waived round0-recheck-cap ticket must return to ready: %v", waived["ready"])
	}
	if !queueHasFilePath(waived["ready_with_warnings"], "03-fix-capped.md") {
		t.Fatalf("waived fix-change-cap ticket (still warning fix-change-sprawl) must move to ready_with_warnings: %v", waived["ready_with_warnings"])
	}
	if queueHasFilePath(waived["gaps"], "02-round0-capped.md") || queueHasFilePath(waived["gaps"], "03-fix-capped.md") {
		t.Fatalf("waived tickets must leave gaps: %v", waived["gaps"])
	}
}
