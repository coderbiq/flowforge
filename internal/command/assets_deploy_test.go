package command

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"flowforge/internal/config"
)

var localMarkdownLink = regexp.MustCompile(`\[[^]]+\]\(([^)]+)\)`)

func readSkillBody(t *testing.T, relPath string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "assets", "skills", relPath))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestApplyAgentsBlockPreservesUserContentOutsideBlock covers the four
// boundaries around a managed FLOWFORGE block: content both before and after
// it, content only after it, content only before it, and neither — plus the
// idempotency of a repeat application at each shape.
func TestApplyAgentsBlockPreservesUserContentOutsideBlock(t *testing.T) {
	const startMarker = "<!-- FLOWFORGE:START -->"
	const endMarker = "<!-- FLOWFORGE:END -->"
	const newBlock = "## Agent skills\nnew managed body\n"
	wrapped := startMarker + "\n" + strings.TrimSpace(newBlock) + "\n" + endMarker

	for _, tc := range []struct {
		name   string
		input  string
		prefix string
		suffix string
	}{
		{
			name:   "before and after",
			input:  "# Project notes\n\n" + startMarker + "\nstale block\n" + endMarker + "\n\n## Local additions\nkeep me\n",
			prefix: "# Project notes\n\n",
			suffix: "\n\n## Local additions\nkeep me\n",
		},
		{
			name:   "after only",
			input:  startMarker + "\nstale block\n" + endMarker + "\n\n## Local additions\nkeep me\n",
			prefix: "",
			suffix: "\n\n## Local additions\nkeep me\n",
		},
		{
			name:   "before only",
			input:  "# Project notes\n\n" + startMarker + "\nstale block\n" + endMarker + "\n",
			prefix: "# Project notes\n\n",
			suffix: "\n",
		},
		{
			name:   "neither",
			input:  startMarker + "\nstale block\n" + endMarker + "\n",
			prefix: "",
			suffix: "\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targetPath := filepath.Join(t.TempDir(), "AGENTS.md")
			if err := os.WriteFile(targetPath, []byte(tc.input), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := applyAgentsBlock(targetPath, []byte(newBlock)); err != nil {
				t.Fatal(err)
			}
			got := readFileString(t, targetPath)
			want := tc.prefix + wrapped + tc.suffix
			if got != want {
				t.Fatalf("block replacement lost surrounding content\n got: %q\nwant: %q", got, want)
			}
			if strings.Contains(got, "stale block") {
				t.Fatalf("stale managed block content survived: %q", got)
			}

			// The same call twice must be a no-op (idempotent replacement).
			if err := applyAgentsBlock(targetPath, []byte(newBlock)); err != nil {
				t.Fatal(err)
			}
			if again := readFileString(t, targetPath); again != got {
				t.Fatalf("second apply changed AGENTS.md\nfirst:  %q\nsecond: %q", got, again)
			}
		})
	}
}

// readFileString reads a file as a string, failing the test on error.
func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPackagedSkillPointersResolve(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	assertSkillPointersResolve(t, filepath.Join(repoRoot, "assets", "skills"))
	assertRequiredArtifactContractPointers(t, filepath.Join(repoRoot, "assets", "skills"))

	target := t.TempDir()
	if err := deployManagedAssets(target, filepath.Join(target, "docs")); err != nil {
		t.Fatal(err)
	}
	assertSkillPointersResolve(t, filepath.Join(target, ".agents", "skills"))
	assertRequiredArtifactContractPointers(t, filepath.Join(target, ".agents", "skills"))

	// Verify AGENTS.md deployment includes Subagent delegation
	deployedAgents, err := os.ReadFile(filepath.Join(target, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(deployedAgents)
	if !strings.Contains(content, "<!-- FLOWFORGE:START -->") || !strings.Contains(content, "<!-- FLOWFORGE:END -->") {
		t.Fatal("deployed AGENTS.md missing FLOWFORGE markers")
	}
	blockStart := strings.Index(content, "<!-- FLOWFORGE:START -->")
	blockEnd := strings.Index(content, "<!-- FLOWFORGE:END -->")
	if blockStart < 0 || blockEnd < 0 || blockEnd <= blockStart {
		t.Fatal("deployed AGENTS.md FLOWFORGE markers invalid")
	}
	block := content[blockStart:blockEnd]
	if !strings.Contains(block, "Subagent delegation") {
		t.Fatal("deployed AGENTS.md FLOWFORGE block missing Subagent delegation section")
	}
}

func TestAgentRulesDescribeOptionalSpecNavigation(t *testing.T) {
	agentRules, err := os.ReadFile(filepath.Join("..", "..", "assets", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(agentRules)
	if !strings.Contains(content, "optional non-authoritative navigation; skip compact work") {
		t.Fatal("AGENTS.md must trigger optional spec navigation without making it authority")
	}
	if strings.Contains(content, "Synthesize consensus into unambiguous specification") {
		t.Fatal("stale authoritative To-Spec pointer returned")
	}
}

func TestAgentRulesDescribeSubagentDelegation(t *testing.T) {
	agentRules, err := os.ReadFile(filepath.Join("..", "..", "assets", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(agentRules)
	if !strings.Contains(content, "Subagent delegation") {
		t.Fatal("AGENTS.md missing Subagent delegation section")
	}
	requiredSubagents := []string{
		"flowforge-analyst",
		"flowforge-architect",
		"flowforge-planner",
		"flowforge-implementer",
		"flowforge-reviewer",
		"flowforge-investigator",
	}
	for _, subagent := range requiredSubagents {
		if !strings.Contains(content, subagent) {
			t.Fatalf("AGENTS.md missing subagent %q in delegation table", subagent)
		}
	}
}

func TestAgentRulesDescribeGenericCapabilityDispatch(t *testing.T) {
	agentRules, err := os.ReadFile(filepath.Join("..", "..", "assets", "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(agentRules)
	if !strings.Contains(content, "## Generic capability dispatch") {
		t.Fatal("AGENTS.md missing Generic capability dispatch section")
	}
	skillsIdx := strings.Index(content, "## Agent skills")
	dispatchIdx := strings.Index(content, "## Generic capability dispatch")
	delegationIdx := strings.Index(content, "## Subagent delegation")
	if dispatchIdx < skillsIdx || dispatchIdx > delegationIdx {
		t.Fatal("Generic capability dispatch section must sit between Agent skills and Subagent delegation")
	}
	requiredRoles := []string{
		"flowforge-investigator",
		"flowforge-batch-analyst",
		"flowforge-scribe",
		"flowforge-executor",
	}
	for _, role := range requiredRoles {
		if !strings.Contains(content, role) {
			t.Fatalf("AGENTS.md missing role %q in capability dispatch table", role)
		}
	}
	requiredAnchors := []string{
		"【目标】",
		"flash",
		"research/",
	}
	for _, anchor := range requiredAnchors {
		if !strings.Contains(content, anchor) {
			t.Fatalf("AGENTS.md missing generic dispatch anchor %q", anchor)
		}
	}
}

func TestDeployManagedAssetsUsesAbsoluteDocsRoot(t *testing.T) {
	projectRoot := t.TempDir()
	docsRoot := filepath.Join(t.TempDir(), "wiki")
	if err := deployManagedAssets(projectRoot, docsRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(docsRoot, "agents", "issue-tracker.md")); err != nil {
		t.Fatalf("agent rules were not deployed to configured docs root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectRoot, "docs", "agents", "issue-tracker.md")); !os.IsNotExist(err) {
		t.Fatalf("default docs root was unexpectedly populated: %v", err)
	}
}

// TestDeployCleansRemovedSkillDirs verifies that after a source removes a
// skill, the target's corresponding skill directory is cleaned during deploy.
// It exercises the cleanupRemovedSkillDirs helper that deployManagedAssets
// invokes right after the skills copyDir. Because deployManagedAssets locates
// its own source assets dir, this test drives the cleanup helper directly with
// temp dirs standing in for the two-source scenario: source v2 ships
// flowforge-A only; the target carries flowforge-A from a prior v1 deploy
// plus a stale flowforge-B that v2 of the source no longer ships. Asserts
// flowforge-A is preserved (still in source) and flowforge-B is cleaned
// (absent from source), plus idempotency on a second cleanup run.
func TestDeployCleansRemovedSkillDirs(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()

	// Source v1 ships flowforge-A only.
	sourceSkillA := filepath.Join(source, "flowforge-A")
	if err := os.MkdirAll(sourceSkillA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceSkillA, "SKILL.md"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Target reflects a prior deploy of v1 (skill A present) plus a stale
	// skill B that v2 of the source no longer ships.
	targetSkillA := filepath.Join(target, "flowforge-A")
	if err := os.MkdirAll(targetSkillA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetSkillA, "SKILL.md"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetSkillB := filepath.Join(target, "flowforge-B")
	if err := os.MkdirAll(targetSkillB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetSkillB, "SKILL.md"), []byte("B-stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run the cleanup step that deployManagedAssets runs after copyDir.
	if err := cleanupRemovedSkillDirs(source, target); err != nil {
		t.Fatal(err)
	}

	// Skill A (still in source) must be preserved.
	if _, err := os.Stat(filepath.Join(targetSkillA, "SKILL.md")); err != nil {
		t.Fatalf("skill A still present in source was wrongly deleted: %v", err)
	}
	// Stale skill B (removed from source) must be cleaned.
	if _, err := os.Stat(targetSkillB); !os.IsNotExist(err) {
		t.Fatalf("stale skill B (not in source) was not cleaned: stat err=%v", err)
	}

	// Idempotency: a second cleanup run on the same state must be a no-op
	// and must not error.
	if err := cleanupRemovedSkillDirs(source, target); err != nil {
		t.Fatalf("idempotent second cleanup run failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetSkillA, "SKILL.md")); err != nil {
		t.Fatalf("skill A disappeared after idempotent rerun: %v", err)
	}
	if _, err := os.Stat(targetSkillB); !os.IsNotExist(err) {
		t.Fatalf("stale skill B reappeared after idempotent rerun: stat err=%v", err)
	}
}

// TestDeployPreservesSharedDirs verifies the conservative deletion rule does
// not touch non-flowforge-* directories in target .agents/skills/, regardless
// of whether they exist in source. _shared (source-shipped) and a user-created
// non-flowforge-* skill dir are both preserved; only flowforge-* dirs absent
// from source are deleted.
func TestDeployPreservesSharedDirs(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()

	// _shared ships in source.
	sourceShared := filepath.Join(source, "_shared")
	if err := os.MkdirAll(sourceShared, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceShared, "ARTIFACT-CONTRACT.md"), []byte("contract"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Target carries: _shared (also in source), a user-created non-flowforge-*
	// dir (not in source), and a stale flowforge-* dir (not in source).
	targetShared := filepath.Join(target, "_shared")
	if err := os.MkdirAll(targetShared, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetShared, "ARTIFACT-CONTRACT.md"), []byte("contract"), 0o644); err != nil {
		t.Fatal(err)
	}
	userCreated := filepath.Join(target, "my-custom-skill")
	if err := os.MkdirAll(userCreated, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userCreated, "SKILL.md"), []byte("user"), 0o644); err != nil {
		t.Fatal(err)
	}
	staleFlowforge := filepath.Join(target, "flowforge-stale")
	if err := os.MkdirAll(staleFlowforge, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleFlowforge, "SKILL.md"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := cleanupRemovedSkillDirs(source, target); err != nil {
		t.Fatal(err)
	}

	// _shared (in source) preserved.
	if _, err := os.Stat(filepath.Join(targetShared, "ARTIFACT-CONTRACT.md")); err != nil {
		t.Fatalf("_shared (in source) was wrongly deleted: %v", err)
	}
	// User-created non-flowforge-* dir preserved (conservative rule).
	if _, err := os.Stat(filepath.Join(userCreated, "SKILL.md")); err != nil {
		t.Fatalf("user-created non-flowforge-* dir was wrongly deleted: %v", err)
	}
	// Stale flowforge-* dir (not in source) cleaned.
	if _, err := os.Stat(staleFlowforge); !os.IsNotExist(err) {
		t.Fatalf("stale flowforge-* dir (not in source) was not cleaned: stat err=%v", err)
	}
}

func TestRefineTicketSkillIsPackagedAndLinked(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	source := filepath.Join(repoRoot, "assets", "skills", "flowforge-refine-ticket", "SKILL.md")
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("flowforge-refine-ticket SKILL.md not found: %v", err)
	}
	body := readSkillBody(t, filepath.Join("flowforge-refine-ticket", "SKILL.md"))
	for _, anchor := range []string{"hand-offs", "information-value"} {
		needle := "../_shared/ARTIFACT-CONTRACT.md#" + anchor
		if !strings.Contains(body, needle) {
			t.Errorf("flowforge-refine-ticket missing contract pointer %s", needle)
		}
	}
	if !strings.Contains(body, "Verified contracts") ||
		!strings.Contains(body, "Execution scenarios") ||
		!strings.Contains(body, "Expected tests") ||
		!strings.Contains(body, "Generated artifacts") ||
		!strings.Contains(body, "Conventions") {
		t.Error("flowforge-refine-ticket must name all five execution-contract sections")
	}

	target := t.TempDir()
	if err := deployManagedAssets(target, filepath.Join(target, "docs")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, ".agents", "skills", "flowforge-refine-ticket", "SKILL.md")); err != nil {
		t.Fatalf("refine-ticket skill not deployed: %v", err)
	}
}

// TestRefineSkillConsumesBlockedEvidence verifies the refine-ticket skill
// consumes blocked evidence before filling the execution contract: when a
// ticket carries a `## Blocked evidence` section, the skill transcribes every
// failure fact into a Verified contracts entry (a correct invocation is
// written only when verified — no guesses), removes the consumed section,
// and re-runs flowforge check until the blocked-evidence-present diagnostic
// is gone — all before the five execution-contract sections are filled.
func TestRefineSkillConsumesBlockedEvidence(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-refine-ticket", "SKILL.md"))
	for _, needle := range []string{
		"Blocked evidence",
		"Verified contracts",
		"no guesses",
		"Remove the consumed",
		"flowforge check",
		"blocked-evidence-present",
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("flowforge-refine-ticket missing blocked-evidence consumption element %q", needle)
		}
	}
	// Consumption must precede the five-section contract fill: a blocked
	// ticket digests its failure history before its contract is written.
	consume := strings.Index(body, "Consume blocked evidence")
	fill := strings.Index(body, "Fill the five execution-contract sections")
	if consume < 0 || fill < 0 || consume >= fill {
		t.Error("flowforge-refine-ticket must consume blocked evidence before filling the five execution-contract sections")
	}
}

func TestPlanPublishesExecutionDetailSkeleton(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-plan", "SKILL.md"))
	if !strings.Contains(body, "Execution detail") {
		t.Fatal("Plan must publish an Execution detail skeleton")
	}
	if !strings.Contains(body, "refine-ticket") {
		t.Fatal("Plan must delegate fact-backed execution-contract content to flowforge-refine-ticket")
	}
}

func TestImplementSkillCarriesWeakExecutorContract(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-implement", "SKILL.md"))
	// Design rev4 replaces the two exhaustive restatements with one execution
	// confirmation. The safety pins below still apply to that confirmation.
	assertCostAwareClauses(t, body, "execution confirmation", []string{
		`(one|single|once).{0,100}(execution confirmation|execution check-in)`,
		`(constraint|failure condition)`,
		`Write set`,
		`(preset|protected).{0,80}test`,
	})
	for _, needle := range []string{
		"**Mode:** lightweight",
		"STATUS: BLOCKED",
		"at most 2 times",
		"5 failed repair rounds",
		"exit: 0",
		"same edit",
		"verbatim",
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("flowforge-implement weak-executor contract missing %q", needle)
		}
	}
}

// TestImplementerPromptPinsLoopContracts verifies the implementer subagent
// definition pins the loop-hardening contracts (fail-fast verification cap,
// repair-round cap, budget closure) in an always-injected Non-negotiables
// section, anchored verbatim to the flowforge-implement SKILL.md single
// source of truth and carried through deployment into the per-session host
// artifact (.opencode/agent/flowforge-implementer.md).
func TestImplementerPromptPinsLoopContracts(t *testing.T) {
	anchors := []string{
		"at most 2 times",
		"STATUS: BLOCKED",
		"failed repair rounds",
	}

	// SKILL.md owns the contract wording; every anchor must remain present
	// there verbatim so the pinned summary never outlives its source.
	skillBody := readSkillBody(t, filepath.Join("flowforge-implement", "SKILL.md"))
	for _, anchor := range anchors {
		if !strings.Contains(skillBody, anchor) {
			t.Errorf("flowforge-implement SKILL.md missing loop-contract anchor %q", anchor)
		}
	}

	// The definition source pins the contracts as a Non-negotiables section.
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	defData, err := os.ReadFile(filepath.Join(repoRoot, "assets", "subagents", "flowforge-implementer.md"))
	if err != nil {
		t.Fatal(err)
	}
	assertPinnedLoopContracts(t, string(defData), "definition source", anchors)

	// Deployment carries the pinned contracts into the host injection layer
	// (same deployManagedAssets + deploySubagents sequence init runs).
	projectRoot := t.TempDir()
	if err := initializeTestProject(projectRoot); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := deployManagedAssets(projectRoot, filepath.Join(projectRoot, "docs")); err != nil {
		t.Fatal(err)
	}
	if _, err := deploySubagents(projectRoot, cfg, ""); err != nil {
		t.Fatal(err)
	}
	deployedData, err := os.ReadFile(filepath.Join(projectRoot, ".opencode", "agent", "flowforge-implementer.md"))
	if err != nil {
		t.Fatal(err)
	}
	assertPinnedLoopContracts(t, string(deployedData), "deployed artifact", anchors)
}

// assertPinnedLoopContracts checks that an implementer definition body
// (authoritative source or compiled host artifact) carries the
// Non-negotiables section between Identity and Boundaries with the
// SKILL.md anchor wording intact.
func assertPinnedLoopContracts(t *testing.T, body, where string, anchors []string) {
	t.Helper()
	section := strings.Index(body, "## Non-negotiables")
	if section < 0 {
		t.Fatalf("%s: missing ## Non-negotiables section", where)
	}
	identity := strings.Index(body, "## Identity")
	boundaries := strings.Index(body, "## Boundaries")
	if identity < 0 || boundaries < 0 || identity >= section || section >= boundaries {
		t.Errorf("%s: ## Non-negotiables must sit between ## Identity and ## Boundaries", where)
	}
	for _, anchor := range anchors {
		if !strings.Contains(body, anchor) {
			t.Errorf("%s: missing loop-contract anchor %q", where, anchor)
		}
	}
}

// blockAndRecordSentence is the fourth Non-negotiables sentence pinned from
// the flowforge-implement SKILL.md block-and-record contract; wording drift
// here must be synced with the skill source of truth.
const blockAndRecordSentence = "Block and record: When you must return STATUS: BLOCKED, first append a `## Blocked evidence` section to the ticket (verbatim error, commands tried with exit codes, next hypothesis)."

// TestBlockAndRecordContractPinned verifies the block-and-record write
// contract: the implement skill instructs every BLOCKED exit to append a
// `## Blocked evidence` section before returning (three elements: verbatim
// error, commands tried with exit codes, next hypothesis), and the fourth
// Non-negotiables sentence carries the same anchor from the definition
// source through deployment into the per-session host artifact
// (.opencode/agent/flowforge-implementer.md).
func TestBlockAndRecordContractPinned(t *testing.T) {
	// (a) SKILL.md owns the instruction sentence with all three elements.
	skillBody := readSkillBody(t, filepath.Join("flowforge-implement", "SKILL.md"))
	for _, needle := range []string{
		"## Blocked evidence",
		"verbatim error",
		"commands tried with exit codes",
		"next hypothesis",
	} {
		if !strings.Contains(skillBody, needle) {
			t.Errorf("flowforge-implement SKILL.md missing block-and-record element %q", needle)
		}
	}

	// (b) The definition source pins the fourth sentence in Non-negotiables.
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	defData, err := os.ReadFile(filepath.Join(repoRoot, "assets", "subagents", "flowforge-implementer.md"))
	if err != nil {
		t.Fatal(err)
	}
	assertBlockAndRecordPinned(t, string(defData), "definition source")

	// (c) Deployment carries the fourth sentence into the host injection
	// layer (same deployManagedAssets + deploySubagents sequence init runs).
	projectRoot := t.TempDir()
	if err := initializeTestProject(projectRoot); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := deployManagedAssets(projectRoot, filepath.Join(projectRoot, "docs")); err != nil {
		t.Fatal(err)
	}
	if _, err := deploySubagents(projectRoot, cfg, ""); err != nil {
		t.Fatal(err)
	}
	deployedData, err := os.ReadFile(filepath.Join(projectRoot, ".opencode", "agent", "flowforge-implementer.md"))
	if err != nil {
		t.Fatal(err)
	}
	assertBlockAndRecordPinned(t, string(deployedData), "deployed artifact")
}

// assertBlockAndRecordPinned checks that an implementer definition body
// (authoritative source or compiled host artifact) carries the fourth
// block-and-record sentence inside the Non-negotiables section between
// Identity and Boundaries, reusing the pinned-loop-contracts placement rule.
// Whitespace is normalized so line wrapping in the source cannot break the
// verbatim sentence pin.
func assertBlockAndRecordPinned(t *testing.T, body, where string) {
	t.Helper()
	assertPinnedLoopContracts(t, body, where, []string{"## Blocked evidence"})
	section := body
	if start := strings.Index(section, "## Non-negotiables"); start >= 0 {
		section = section[start:]
	}
	if end := strings.Index(section, "## Boundaries"); end >= 0 {
		section = section[:end]
	}
	if !strings.Contains(strings.Join(strings.Fields(section), " "), strings.Join(strings.Fields(blockAndRecordSentence), " ")) {
		t.Errorf("%s: Non-negotiables missing fourth block-and-record sentence", where)
	}
}

func TestImplementPreflightRejectsIncompleteExecutionContract(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-implement", "SKILL.md"))
	if !strings.Contains(body, "execution-contract-incomplete") {
		t.Fatal("Implement preflight must reject execution-contract-incomplete")
	}
	if !strings.Contains(body, "include-gaps") && !strings.Contains(body, "include_gaps") {
		t.Fatal("Implement preflight must not treat include-gaps as permission to bypass")
	}
}

func TestArtifactContractDocumentsExecutionContractSections(t *testing.T) {
	body := readSkillBody(t, filepath.Join("_shared", "ARTIFACT-CONTRACT.md"))
	for _, section := range []string{"Verified contracts", "Execution scenarios", "Expected tests", "Generated artifacts", "Conventions"} {
		if !strings.Contains(body, section) {
			t.Errorf("ARTIFACT-CONTRACT.md must document execution-contract section %q", section)
		}
	}
}

func TestAgentsBlockContainsExecutionUnitPolicy(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	data, err := os.ReadFile(filepath.Join(repoRoot, "assets", "AGENTS.md"))
	if err != nil {
		t.Fatalf("assets/AGENTS.md not found: %v", err)
	}
	body := string(data)
	for _, needle := range []string{
		"## Execution unit policy",
		"One ticket, one fresh execution context",
		"artifacts, not conversation history",
		"permission",
		"disallowedTools",
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("assets/AGENTS.md execution unit policy missing %q", needle)
		}
	}
}

func TestPlanSkillDeclaresModeLine(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-plan", "SKILL.md"))
	if !strings.Contains(body, "**Mode:** lightweight") {
		t.Fatal("Plan ticket template must declare **Mode:** lightweight for mechanical tickets")
	}
	if !strings.Contains(body, "never self-selects") {
		t.Fatal("Plan must state the mode is declared, not self-selected by the implementer")
	}
	refine := readSkillBody(t, filepath.Join("flowforge-refine-ticket", "SKILL.md"))
	if !strings.Contains(refine, "**Mode:** lightweight") {
		t.Fatal("refine-ticket must backfill **Mode:** lightweight when Plan omitted it")
	}
}

func TestReviewSkillCarriesRound0Audit(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-review", "SKILL.md"))
	for _, needle := range []string{
		"Round 0",
		"converge audit",
		"missing",
		"partial",
		"contradicts",
		"unrequested",
		"file:line",
		"zero Round 0 gaps",
		"affect an acceptance term",
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("flowforge-review Round 0 audit missing %q", needle)
		}
	}
}

func TestReviewSkillDescribesRepairEscalation(t *testing.T) {
	body := readSkillBody(t, filepath.Join("flowforge-review", "SKILL.md"))
	if !strings.Contains(body, "repair") {
		t.Fatal("Review skill must describe repair-ticket escalation for substantive findings")
	}
	if !strings.Contains(body, "needs-repair") {
		t.Fatal("Review skill must reference needs-repair status for original ticket")
	}
	if !strings.Contains(body, "Repair of:") {
		t.Fatal("Review skill must reference Repair of: provenance header")
	}
}

func TestArtifactContractDescribesRepairLoop(t *testing.T) {
	body := readSkillBody(t, filepath.Join("_shared", "ARTIFACT-CONTRACT.md"))
	if !strings.Contains(body, "repair") {
		t.Fatal("ARTIFACT-CONTRACT.md must describe the repair escalation path")
	}
}

func TestIssueTrackerDescribesRepairWorkflow(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "ff-wiki", "agents", "issue-tracker.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "repair") {
		t.Fatal("issue-tracker.md must describe the repair workflow")
	}
}

func assertRequiredArtifactContractPointers(t *testing.T, root string) {
	t.Helper()
	required := map[string][]string{
		"flowforge-import":          {"source-intake-and-semantic-rewrite", "roles-and-authority", "information-value"},
		"flowforge-align":           {"roles-and-authority", "hand-offs", "information-value"},
		"flowforge-to-spec":         {"roles-and-authority", "hand-offs", "information-value"},
		"flowforge-plan":            {"packaging", "hand-offs", "information-value"},
		"flowforge-wayfinder":       {"packaging", "hand-offs"},
		"flowforge-roadmap":         {"packaging"},
		"flowforge-implement":       {"hand-offs", "diagnostics"},
		"flowforge-tdd":             {"hand-offs", "diagnostics"},
		"flowforge-review":          {"roles-and-authority", "information-value"},
		"flowforge-refine-ticket":   {"hand-offs", "information-value"},
		"flowforge-handoff":         {"hand-offs"},
		"flowforge-solution-design": {"roles-and-authority", "packaging", "hand-offs", "diagnostics", "information-value"},
	}
	for skill, anchors := range required {
		data, err := os.ReadFile(filepath.Join(root, skill, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, anchor := range anchors {
			needle := "../_shared/ARTIFACT-CONTRACT.md#" + anchor
			if !strings.Contains(string(data), needle) {
				t.Errorf("%s is missing required contract pointer %s", skill, needle)
			}
		}
	}
}

func assertSkillPointersResolve(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range localMarkdownLink.FindAllStringSubmatch(string(data), -1) {
			parts := strings.SplitN(match[1], "#", 2)
			target := parts[0]
			if target == "" || target == "link" || strings.Contains(target, "://") {
				continue
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(path), filepath.FromSlash(target)))
			if _, err := os.Stat(resolved); err != nil {
				t.Errorf("broken Skill pointer %s -> %s", path, match[1])
				continue
			}
			if len(parts) == 2 && parts[1] != "" {
				body, err := os.ReadFile(resolved)
				if err != nil {
					return err
				}
				if !markdownHasAnchor(string(body), parts[1]) {
					t.Errorf("broken Skill anchor %s -> %s", path, match[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func markdownHasAnchor(body, wanted string) bool {
	for _, line := range strings.Split(body, "\n") {
		title := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if title == line {
			continue
		}
		slug := strings.ToLower(title)
		slug = strings.ReplaceAll(slug, " ", "-")
		slug = strings.ReplaceAll(slug, "/", "")
		if slug == wanted {
			return true
		}
	}
	return false
}

// TestRealWorldProbesAndE2EGatesContracts pins each independently owned
// clause in the six managed assets. A phrase in a different asset cannot
// satisfy the contract for the file that owns it.
func TestRealWorldProbesAndE2EGatesContracts(t *testing.T) {
	for _, tc := range []struct {
		path    string
		clauses []struct{ phrase, rule string }
	}{
		{"skills/flowforge-solution-design/SKILL.md", []struct{ phrase, rule string }{
			{"Runtime boundary", "declare the runtime boundary"},
			{"external-runtime", "classify external runtime work"},
			{"internal-only", "exempt internal-only work with a reason"},
			{"real command", "probe a real constraint before Plan"},
			{"before Plan", "run the probe before tickets are planned"},
			{"mock", "forbid a mock in place of that probe"},
			{"high uncertainty", "limit prototype escalation to uncertain work"},
			{"flowforge-prototype", "prototype high-uncertainty changes"},
			{"end-to-end", "plan real end-to-end acceptance"},
		}},
		{"skills/flowforge-plan/SKILL.md", []struct{ phrase, rule string }{
			{"Progressive waves", "split large work into progressive waves"},
			{"first wave", "verify the first minimal end-to-end slice"},
			{"minimal end-to-end", "make the first wave an end-to-end slice"},
			{"ticket-batch-sprawl", "align the active-ticket budget with the diagnostic"},
			{"default `6`", "default to at most six active tickets"},
			{"external-runtime", "require real acceptance for external runtime work"},
			{"real environment", "name a real-environment acceptance command"},
		}},
		{"skills/flowforge-implement/SKILL.md", []struct{ phrase, rule string }{
			{"exit code `4`", "block on a verified write-set violation"},
			{"--allow-outside-writeset", "document the explicit override"},
			{"[head=<sha>]", "tie verify evidence to a committed HEAD"},
			{"separate commit", "persist an independent commit before review"},
			{"before review", "commit the change set before handing it to review"},
		}},
		{"skills/flowforge-review/SKILL.md", []struct{ phrase, rule string }{
			{"pending-verify", "enter the restricted-environment intermediate state"},
			{"NOT_RUN", "distinguish unrun dynamic checks from static convergence"},
			{"static review", "require clean static review before entering pending-verify"},
			{"exact command", "record the deferred real-environment command"},
			{"environment", "record the environment required for follow-up"},
			{"real check passes", "close only after the deferred real check passes"},
			{"Fixed point: <commit SHA>", "name the exact commit SHA in review rounds"},
		}},
		{"skills/_shared/ARTIFACT-CONTRACT.md", []struct{ phrase, rule string }{
			{"pending-verify", "define the intermediate state"},
			{"non-executable", "keep pending verification out of dispatch"},
			{"non-terminal", "block dependent tickets and proposal close"},
			{"proposal close", "block proposal archive until dynamic verification passes"},
			{"exact command", "record how to finish real verification"},
			{"commit SHA", "require a committed fixed point"},
			{"ticket-batch-sprawl", "describe the progressive-wave diagnostic"},
			{"plan.max_active_tickets", "name the active-ticket budget setting"},
			{"exit code `4`", "describe verify's write-set failure"},
			{"--allow-outside-writeset", "describe the explicit override"},
			{"[head=<sha>]", "anchor verification evidence to HEAD"},
		}},
		{"agents/issue-tracker.md", []struct{ phrase, rule string }{
			{"pending-verify", "show the intermediate state in tracker guidance"},
			{"non-executable", "keep pending verification out of dispatch"},
			{"non-terminal", "block dependent tickets and proposal close"},
			{"proposal close", "block proposal archive until dynamic verification passes"},
			{"exact command", "record how to finish real verification"},
			{"commit SHA", "require an explicit fixed point"},
			{"ticket-batch-sprawl", "explain the progressive-wave warning"},
			{"plan.max_active_tickets", "name the configurable active-ticket limit"},
			{"exit code `4`", "list verify's write-set failure"},
			{"--allow-outside-writeset", "list the explicit override"},
			{"[head=<sha>]", "show the verification HEAD marker"},
		}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			var body string
			if strings.HasPrefix(tc.path, "skills/") {
				body = readSkillBody(t, strings.TrimPrefix(tc.path, "skills/"))
			} else {
				body = readFileString(t, filepath.Join("..", "..", "assets", filepath.FromSlash(tc.path)))
			}
			for _, clause := range tc.clauses {
				if !strings.Contains(body, clause.phrase) {
					t.Errorf("assets/%s missing clause %q (%s)", tc.path, clause.phrase, clause.rule)
				}
			}
		})
	}

	// These two clauses must be present in every asset that governs the
	// handoff. The existing checks above retain their original coverage.
	for _, clause := range []struct {
		name    string
		phrases []string
		paths   []string
	}{
		{
			name:    "cross-proposal isolation",
			phrases: []string{"concurrent cross-proposal edits require an independent branch or worktree"},
			paths: []string{
				"skills/flowforge-implement/SKILL.md",
				"skills/flowforge-review/SKILL.md",
				"skills/_shared/ARTIFACT-CONTRACT.md",
				"agents/issue-tracker.md",
			},
		},
		{
			name: "implementation fixed point and WIP exception",
			phrases: []string{
				"implementation ticket must have a separate commit before review",
				"independent WIP read-only review cannot serve as an implementation ticket's Fixed point",
			},
			paths: []string{
				"skills/flowforge-review/SKILL.md",
				"skills/_shared/ARTIFACT-CONTRACT.md",
				"agents/issue-tracker.md",
			},
		},
	} {
		t.Run(clause.name, func(t *testing.T) {
			for _, path := range clause.paths {
				var body string
				if strings.HasPrefix(path, "skills/") {
					body = readSkillBody(t, strings.TrimPrefix(path, "skills/"))
				} else {
					body = readFileString(t, filepath.Join("..", "..", "assets", filepath.FromSlash(path)))
				}
				for _, phrase := range clause.phrases {
					if !strings.Contains(body, phrase) {
						t.Errorf("assets/%s missing clause %q (%s)", path, phrase, clause.name)
					}
				}
			}
		})
	}

	// Round 1 Fix Change 6: both execution modes must hand off blocked real
	// checks honestly. Scope each check to its mode so one mode cannot satisfy
	// the other's contract.
	implement := readSkillBody(t, "flowforge-implement/SKILL.md")
	for _, mode := range []struct{ name, start, end string }{
		{"lightweight mode", "### 3. Lightweight mode", "### 4. Full mode"},
		{"full mode", "### 4. Full mode", "### 5. Publish the next frontier"},
	} {
		t.Run("restricted environment in "+mode.name, func(t *testing.T) {
			_, section, found := strings.Cut(implement, mode.start)
			if !found {
				t.Fatalf("assets/skills/flowforge-implement/SKILL.md missing section %q", mode.start)
			}
			section, _, found = strings.Cut(section, mode.end)
			if !found {
				t.Fatalf("assets/skills/flowforge-implement/SKILL.md missing section boundary %q", mode.end)
			}
			for _, clause := range []struct{ phrase, rule string }{
				{"NOT_RUN", "mark the inaccessible real check as not run rather than passed"},
				{"required environment", "identify where the real check can run"},
				{"exact command", "preserve the command for later real verification"},
				{"reason it cannot run", "record why this environment blocks the check"},
				{"candidate commit SHA", "identify the committed implementation sent for static review"},
				{"all runnable prescribed checks", "complete available scheduled checks before handoff"},
				{"commit before static review", "submit committed work for static review while real checks remain pending"},
				{"pending-verify", "leave the intermediate-state decision to Review after static convergence"},
				{"do not close until the real check passes", "prevent premature closeout"},
			} {
				if !strings.Contains(section, clause.phrase) {
					t.Errorf("assets/skills/flowforge-implement/SKILL.md %s missing clause %q (%s)", mode.name, clause.phrase, clause.rule)
				}
			}
		})
	}

	// Review must compare a committed implementation against a separate base
	// even when the reviewed commit is HEAD.
	t.Run("reviewed commit and diff base", func(t *testing.T) {
		body := readSkillBody(t, "flowforge-review/SKILL.md")
		for _, clause := range []struct{ phrase, rule string }{
			{"reviewed commit SHA", "pin the implementation commit under review"},
			{"separate base SHA", "choose a diff base distinct from the reviewed commit"},
			{"Fixed point: <commit SHA>", "record the reviewed commit in the review round"},
			{"git diff <base>...<reviewed-commit>", "capture the committed implementation diff from its base"},
			{"git log <base>..<reviewed-commit>", "capture the same committed scope's history"},
			{"reviewed-commit equals HEAD", "retain a nonempty scope when reviewing current HEAD"},
		} {
			if !strings.Contains(body, clause.phrase) {
				t.Errorf("assets/skills/flowforge-review/SKILL.md missing clause %q (%s)", clause.phrase, clause.rule)
			}
		}
	})

	// Round 0 must escalate declared restricted-environment NOT_RUN real checks
	// to Step 4 static dual-axis review instead of bouncing them as gaps.
	t.Run("round 0 restricted-environment NOT_RUN exception", func(t *testing.T) {
		body := readSkillBody(t, "flowforge-review/SKILL.md")
		_, round0, found := strings.Cut(body, "### 3b. Round 0:")
		if !found {
			t.Fatal("assets/skills/flowforge-review/SKILL.md missing Round 0 section")
		}
		round0, _, found = strings.Cut(round0, "### 4. Dispatch both axes in parallel")
		if !found {
			t.Fatal("assets/skills/flowforge-review/SKILL.md missing Step 4 boundary after Round 0")
		}
		for _, clause := range []struct{ phrase, rule string }{
			{"Restricted-environment exception", "allow honest NOT_RUN real checks to clear Round 0"},
			{"NOT_RUN", "reference the restricted-environment real-check status"},
			{"not a Round 0 gap", "prevent Round 0 from bouncing declared NOT_RUN real checks"},
			{"pending-verify", "route static convergence to pending-verify rather than closed"},
		} {
			if !strings.Contains(round0, clause.phrase) {
				t.Errorf("assets/skills/flowforge-review/SKILL.md Round 0 missing clause %q (%s)", clause.phrase, clause.rule)
			}
		}
	})
}

// TestConvergenceAndPlainCommsContracts locks the per-round non-blocking
// `[Low]` convergence rules, the anti-verification-bloat red line, and the
// two-layer human-facing communication rule shipped in assets/.
func TestConvergenceAndPlainCommsContracts(t *testing.T) {
	// The Review Skill is asserted at clause level, not word level: each entry
	// below is a distinctive phrase from one independent rule, so deleting the
	// Round 1 rule, the Round 2+ rule, the round cap, or the per-entry reason
	// requirement on its own fails this test.
	reviewSkill := readSkillBody(t, filepath.Join("flowforge-review", "SKILL.md"))
	for _, tc := range []struct {
		phrase string
		clause string
	}{
		{"**Round 1**", "the Round 1 rule (blocking findings take the Fix path; a pure `[Low]` remainder is recorded as deferred)"},
		{"**Round 2 and later**", "the Round 2+ rule (a new non-blocking `[Low]` never opens a Fix batch or a further round)"},
		{"**Round cap**", "the two-round convergence cap wired to the CLI `review-round-cap` gap"},
		{"one-line reason", "the per-entry reason every deferred `[Low]` must carry"},
		{"- Deferred:", "the Review rounds template's `Deferred` field"},
		{"**If zero blocking findings", "the closeout gate allowing review-deferred `[Low]` items without blocking closure"},
	} {
		if !strings.Contains(reviewSkill, tc.phrase) {
			t.Errorf("assets/skills/flowforge-review/SKILL.md missing distinctive phrase %q — it carries %s", tc.phrase, tc.clause)
		}
	}

	for _, tc := range []struct {
		path    string
		clauses []string
	}{
		{"skills/flowforge-review/SKILL.md", []string{
			"Deferred:", "review-round-cap", "needs-repair", "verification-artifact-bloat",
		}},
		{"skills/_shared/ARTIFACT-CONTRACT.md", []string{
			"Deferred:", "review-round-cap", "fix-change-sprawl", "verification-artifact-bloat",
			"flowforge verify", ".flowforge/verify-logs/",
		}},
		{"skills/flowforge-implement/SKILL.md", []string{
			"fix-change-sprawl", "verification-artifact-bloat", "flowforge verify", ".flowforge/verify-logs/",
		}},
		{"agents/issue-tracker.md", []string{
			"Deferred:", "review-round-cap", "fix-change-sprawl", "verification-artifact-bloat",
			"target: cli-convergence-gates",
		}},
		{"subagents/flowforge-reviewer.md", []string{"Severity labels", "[Low]", "Deferred"}},
		{"subagents/flowforge-reviewer-lite.md", []string{"Severity labels", "[Low]", "Deferred"}},
		{"AGENTS.md", []string{
			"## Human-facing communication", "Never hand the user an unexplained internal term",
		}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			body := readFileString(t, filepath.Join("..", "..", "assets", filepath.FromSlash(tc.path)))
			for _, needle := range tc.clauses {
				if !strings.Contains(body, needle) {
					t.Errorf("assets/%s missing convergence/plain-comms clause %q", tc.path, needle)
				}
			}
		})
	}

	for _, skill := range []string{
		"flowforge-align", "flowforge-solution-design", "flowforge-plan",
		"flowforge-review", "flowforge-roadmap", "flowforge-handoff",
	} {
		body := readSkillBody(t, filepath.Join(skill, "SKILL.md"))
		for _, needle := range []string{"plain business language", "Human-facing communication"} {
			if !strings.Contains(body, needle) {
				t.Errorf("%s/SKILL.md must carry the plain-language reporting rule (%q)", skill, needle)
			}
		}
	}
}

// TestConvergenceHardeningAntiDriftContracts pins the anti-drift, Round 0
// recheck scope lock, narrowed [Medium] definition, dual-track convergence
// caps, 64 KiB ticket budget, verify exit code 5, and single-section
// Implementation note rules across the six managed assets.
func TestConvergenceHardeningAntiDriftContracts(t *testing.T) {
	cutSection := func(t *testing.T, body, start, end, where string) string {
		t.Helper()
		_, rest, found := strings.Cut(body, start)
		if !found {
			t.Fatalf("%s missing section start %q", where, start)
		}
		if end != "" {
			rest, _, found = strings.Cut(rest, end)
			if !found {
				t.Fatalf("%s missing section boundary %q after %q", where, end, start)
			}
		}
		return strings.Join(strings.Fields(rest), " ")
	}

	assertClauses := func(t *testing.T, haystack, where string, clauses []struct{ phrase, rule string }) {
		t.Helper()
		for _, c := range clauses {
			if !strings.Contains(haystack, c.phrase) {
				t.Errorf("%s missing clause %q (%s)", where, c.phrase, c.rule)
			}
		}
	}

	t.Run("flowforge-review/SKILL.md", func(t *testing.T) {
		body := readSkillBody(t, filepath.Join("flowforge-review", "SKILL.md"))

		round0 := cutSection(t, body, "### 3b. Round 0:", "### 4. Dispatch both axes in parallel", "flowforge-review/SKILL.md")
		assertClauses(t, round0, "flowforge-review/SKILL.md §3b", []struct{ phrase, rule string }{
			{"Spec-clause anchoring", "anchor findings to literal specification clauses"},
			{"RFC/protocol edge-case details outside those specification clauses", "forbid external-standard creep in Round 0"},
			{"MUST NOT be marked as Round 0 `partial`", "prevent bouncing external edge cases as Round 0 partial"},
			{"concrete security vulnerability, data-corruption, or real runtime failure counterexample", "require a concrete failure counterexample to block"},
			{"`[Low]` / `- Deferred:`", "route unrequested external edge cases to Low/Deferred"},
			{"Recheck scope lock", "lock Round 0 recheck scope"},
			{"### Round 0 (recheck N)", "standardize Round 0 recheck heading format"},
			{"verifying whether the previous round's listed gaps are closed", "limit Round 0 recheck to closing prior gaps"},
			{"never escalate new lexical, stylistic, or scope standards", "forbid escalating new standards during recheck"},
			{"Round 0 recheck cap", "enforce default Round 0 recheck cap"},
			{"review.max_round0_rechecks", "name the Round 0 recheck config key"},
			{"round0-recheck-cap", "align with CLI round0-recheck-cap gap"},
		})

		aggregate := cutSection(t, body, "### 5. Aggregate", "### 6. Fix planning", "flowforge-review/SKILL.md")
		assertClauses(t, aggregate, "flowforge-review/SKILL.md §5", []struct{ phrase, rule string }{
			{"**[Medium]** (functional or boundary defect affecting a declared acceptance scenario or contract boundary)", "narrow [Medium] to declared acceptance scenarios or contract boundaries"},
			{"External-standard/RFC edge cases and defensive preferences not requested by the specification", "classify out-of-spec defensive edge cases as [Low]"},
			{"belong in **[Low]**", "route out-of-spec defensive edge cases to [Low]"},
		})

		fixPlanning := cutSection(t, body, "### 6. Fix planning", "### 7. Return", "flowforge-review/SKILL.md")
		assertClauses(t, fixPlanning, "flowforge-review/SKILL.md §6", []struct{ phrase, rule string }{
			{"round0-recheck-cap", "reference Round 0 recheck cap in Fix planning"},
			{"review.max_round0_rechecks", "name Round 0 recheck config key in Fix planning"},
			{"fix-change-cap", "reference Fix Change hard cap"},
			{"review.max_fix_changes_hard", "name Fix Change hard-cap config key"},
			{"exit code `5`", "document flowforge verify exit code 5 interception"},
			{"### Round 0 (recheck N)", "include Round 0 recheck entry in Review rounds template"},
			{"64 KiB", "document 64 KiB active ticket bloat threshold"},
		})
	})

	for _, name := range []string{"flowforge-reviewer.md", "flowforge-reviewer-lite.md"} {
		t.Run("subagents/"+name, func(t *testing.T) {
			body := readFileString(t, filepath.Join("..", "..", "assets", "subagents", name))
			sev := cutSection(t, body, "## Severity labels", "## Workflow Position", "assets/subagents/"+name)
			assertClauses(t, sev, "assets/subagents/"+name+" ## Severity labels", []struct{ phrase, rule string }{
				{"`[Medium]` (functional or boundary defect affecting a declared acceptance scenario or contract boundary)", "narrow [Medium] definition"},
				{"external-standard or RFC edge-case details outside the specification", "forbid external-standard creep"},
				{"concrete security vulnerability, data-corruption, or real runtime failure counterexample", "require concrete failure counterexample"},
				{"MUST NOT be up-labeled to `[Medium]` or `[High]`", "forbid up-labeling out-of-spec edge cases"},
				{"`- Deferred:`", "route out-of-spec edge cases for main-session deferral"},
			})
		})
	}

	t.Run("flowforge-implement/SKILL.md", func(t *testing.T) {
		body := readSkillBody(t, filepath.Join("flowforge-implement", "SKILL.md"))

		selfCheck := cutSection(t, body, "#### 3b. Mechanical self-check", "#### 3c. Check off completed Changes", "flowforge-implement/SKILL.md")
		assertClauses(t, selfCheck, "flowforge-implement/SKILL.md §3b", []struct{ phrase, rule string }{
			{"exit code `5`", "document verify exit code 5 convergence cap gate"},
			{"review-round-cap", "list review-round-cap among convergence hard caps"},
			{"round0-recheck-cap", "list round0-recheck-cap among convergence hard caps"},
			{"fix-change-cap", "list fix-change-cap among convergence hard caps"},
			{"STATUS: BLOCKED", "stop and escalate on exit code 5"},
			{"64 KiB", "document 64 KiB active ticket size threshold"},
			{"review.max_ticket_bytes", "name ticket byte threshold config key"},
			{"256 KiB", "retain 256 KiB non-ticket proposal file threshold"},
			{"review.max_fix_changes_hard", "name Fix hard-cap config key"},
		})

		implNote := cutSection(t, body, "#### 3d. Write Implementation note", "#### 3e. Stop", "flowforge-implement/SKILL.md")
		assertClauses(t, implNote, "flowforge-implement/SKILL.md §3d", []struct{ phrase, rule string }{
			{"Single-section discipline", "establish single Implementation note discipline"},
			{"at most one `## Implementation note` heading", "limit each ticket to one Implementation note heading"},
			{"before `## Review rounds`", "place Implementation note strictly before Review rounds"},
			{"append compact `###` subsections inside it", "require ### subsections for multi-round Fix notes"},
			{"NEVER create a new `## Implementation note ...`", "forbid new level-2 Implementation note headings after Review rounds"},
			{"64 KiB", "tie single-section compactness to the 64 KiB ticket budget"},
		})
	})

	t.Run("skills/_shared/ARTIFACT-CONTRACT.md", func(t *testing.T) {
		body := strings.Join(strings.Fields(readSkillBody(t, filepath.Join("_shared", "ARTIFACT-CONTRACT.md"))), " ")
		assertClauses(t, body, "assets/skills/_shared/ARTIFACT-CONTRACT.md", []struct{ phrase, rule string }{
			{"exactly one `## Implementation note` section per ticket", "single Implementation note section rule"},
			{"strictly before `## Review rounds`", "Implementation note placement before Review rounds"},
			{"never create a new `## Implementation note ...` level-2 heading after `## Review rounds`", "forbid post-Review-rounds level-2 Implementation note"},
			{"round0-recheck-cap", "document Round 0 recheck cap"},
			{"review.max_round0_rechecks", "name Round 0 recheck config key"},
			{"fix-change-cap", "document Fix Change hard cap"},
			{"review.max_fix_changes_hard", "name Fix Change hard-cap config key"},
			{"`review-round-cap`, `round0-recheck-cap`, `fix-change-sprawl`, `fix-change-cap`", "exempt all four convergence diagnostics for pending-verify"},
			{"exit code `5`", "document flowforge verify exit code 5"},
			{"64 KiB", "document 64 KiB ticket bloat threshold"},
			{"review.max_ticket_bytes", "name ticket size budget config key"},
			{"256 KiB", "retain 256 KiB non-ticket file threshold"},
			{"target: cli-convergence-gates", "document exact convergence waiver target"},
		})
	})

	t.Run("agents/issue-tracker.md", func(t *testing.T) {
		body := strings.Join(strings.Fields(readFileString(t, filepath.Join("..", "..", "assets", "agents", "issue-tracker.md"))), " ")
		assertClauses(t, body, "assets/agents/issue-tracker.md", []struct{ phrase, rule string }{
			{"single `## Implementation note`", "single Implementation note discipline in Tier 3"},
			{"never creating a new `## Implementation note ...` level-2 heading after `## Review rounds`", "forbid post-Review-rounds level-2 Implementation note"},
			{"exempt from `review-round-cap`, `round0-recheck-cap`, `fix-change-sprawl`, and `fix-change-cap`", "exempt all four convergence diagnostics for pending-verify"},
			{"exit code `5`", "document flowforge verify exit code 5"},
			{"round0-recheck-cap", "document round0-recheck-cap diagnostic"},
			{"review.max_round0_rechecks", "name Round 0 recheck config key"},
			{"diagnostic: round0-recheck-cap, target: cli-convergence-gates", "document exact waiver for round0-recheck-cap"},
			{"fix-change-cap", "document fix-change-cap diagnostic"},
			{"review.max_fix_changes_hard", "name Fix hard-cap config key"},
			{"diagnostic: fix-change-cap, target: cli-convergence-gates", "document exact waiver for fix-change-cap"},
			{"review.max_ticket_bytes", "name ticket size budget config key"},
			{"64 KiB", "document 64 KiB active ticket threshold"},
			{"256 KiB", "retain 256 KiB non-ticket proposal file threshold"},
		})
	})

	// Ensure managed assets never leak repository-specific multi-host topology,
	// local machine paths, or Repo IDs.
	for _, rel := range []string{
		"skills/flowforge-review/SKILL.md",
		"skills/flowforge-implement/SKILL.md",
		"skills/_shared/ARTIFACT-CONTRACT.md",
		"agents/issue-tracker.md",
		"subagents/flowforge-reviewer.md",
		"subagents/flowforge-reviewer-lite.md",
	} {
		body := readFileString(t, filepath.Join("..", "..", "assets", filepath.FromSlash(rel)))
		for _, forbidden := range []string{"MacBook", "10.11.12.20", "/Users/", "/vol3/", "410de0de-", "362ff5b9-"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("assets/%s must not contain repo-specific topology/path/id %q", rel, forbidden)
			}
		}
	}
}
