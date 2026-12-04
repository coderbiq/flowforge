package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func seedInitializedProject(t *testing.T, docsDir string) string {
	t.Helper()
	projectRoot := t.TempDir()
	configDir := filepath.Join(projectRoot, ".flowforge")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgYAML := "version: 5.0.0\nversion_check: true\ndocs_dir: " + docsDir + "\nagents:\n  hosts: [codex, pi]\n"
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newInitCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{projectRoot})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("seed init failed: %v\nstderr=%s", err, errBuf.String())
	}
	return projectRoot
}

func TestRootCmdRegistersSyncAsIndependentCommand(t *testing.T) {
	root := NewRootCmd()
	syncCmd, _, err := root.Find([]string{"sync"})
	if err != nil {
		t.Fatalf("finding sync command: %v", err)
	}
	if syncCmd.Name() != "sync" {
		t.Fatalf("sync resolved to %q, want independent 'sync' command", syncCmd.Name())
	}

	initCmd, _, err := root.Find([]string{"init"})
	if err != nil {
		t.Fatalf("finding init command: %v", err)
	}
	for _, alias := range initCmd.Aliases {
		if alias == "sync" {
			t.Fatalf("init command still declares 'sync' as an alias: %v", initCmd.Aliases)
		}
	}
}

func TestSyncUpdatesManagedIssueTrackerAndPreservesCustomisableAgentDocs(t *testing.T) {
	projectRoot := seedInitializedProject(t, "wiki")

	issueTrackerPath := filepath.Join(projectRoot, "wiki", "agents", "issue-tracker.md")
	standardsPath := filepath.Join(projectRoot, "wiki", "agents", "standards.md")
	domainPath := filepath.Join(projectRoot, "wiki", "agents", "domain.md")
	triagePath := filepath.Join(projectRoot, "wiki", "agents", "triage-labels.md")

	bundledIssueTracker, err := os.ReadFile(issueTrackerPath)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an older project with stale issue-tracker.md, customised project templates,
	// a removed legacy skill, a custom workspace skill, and drifted AGENTS.md.
	if err := os.WriteFile(issueTrackerPath, []byte("# Old v5.14 issue tracker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	customStandards := "# Custom Project Standards\n- must follow company style\n"
	customDomain := "# Custom Domain\n"
	customTriage := "# Custom Triage\n"
	for path, body := range map[string]string{
		standardsPath: customStandards,
		domainPath:    customDomain,
		triagePath:    customTriage,
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	staleSkillDir := filepath.Join(projectRoot, ".agents", "skills", "flowforge-obsolete-legacy")
	if err := os.MkdirAll(staleSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleSkillDir, "SKILL.md"), []byte("obsolete"), 0o644); err != nil {
		t.Fatal(err)
	}

	customSkillFile := filepath.Join(projectRoot, ".agents", "skills", "bais-proposal", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(customSkillFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customSkillFile, []byte("# Custom workspace skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	agentsMD := filepath.Join(projectRoot, "AGENTS.md")
	if err := os.WriteFile(agentsMD, []byte("# Header\n\n<!-- FLOWFORGE:START -->\nstale\n<!-- FLOWFORGE:END -->\n\n# Footer\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := newSyncCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{projectRoot})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("flowforge sync failed: %v\nstderr=%s", err, stderr.String())
	}

	// issue-tracker.md must be refreshed to current bundled version.
	gotIssueTracker, err := os.ReadFile(issueTrackerPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotIssueTracker, bundledIssueTracker) {
		t.Fatalf("issue-tracker.md was not updated to bundled version")
	}

	// Project-customisable templates must be preserved verbatim.
	for path, want := range map[string]string{
		standardsPath: customStandards,
		domainPath:    customDomain,
		triagePath:    customTriage,
	} {
		got, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(got) != want {
			t.Fatalf("%s was unexpectedly modified: got %q want %q", path, string(got), want)
		}
	}
	if !strings.Contains(stderr.String(), "project-customised") {
		t.Fatalf("expected project-customised preservation info on stderr, got: %q", stderr.String())
	}

	// Stale flowforge-* skill removed; user skill preserved.
	if _, err := os.Stat(staleSkillDir); !os.IsNotExist(err) {
		t.Fatalf("stale skill dir was not removed: %v", err)
	}
	if got, err := os.ReadFile(customSkillFile); err != nil || string(got) != "# Custom workspace skill\n" {
		t.Fatalf("custom non-flowforge skill was not preserved: %q, %v", got, err)
	}

	// AGENTS.md updated while preserving surrounding user content.
	gotAgents, err := os.ReadFile(agentsMD)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotAgents), "# Header") || !strings.Contains(string(gotAgents), "# Footer") || strings.Contains(string(gotAgents), "\nstale\n") {
		t.Fatalf("AGENTS.md managed block was not cleanly updated:\n%s", gotAgents)
	}
}

func TestSyncOverwriteAgentsReplacesCustomisableTemplates(t *testing.T) {
	projectRoot := seedInitializedProject(t, "wiki")
	configPath := filepath.Join(projectRoot, ".flowforge", "config.yaml")
	origConfig, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	standardsPath := filepath.Join(projectRoot, "wiki", "agents", "standards.md")
	bundledStandards, err := os.ReadFile(standardsPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standardsPath, []byte("# Custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := newSyncCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--overwrite-agents", projectRoot})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("flowforge sync --overwrite-agents failed: %v", err)
	}

	gotStandards, err := os.ReadFile(standardsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotStandards, bundledStandards) {
		t.Fatalf("standards.md was not overwritten when --overwrite-agents was passed")
	}

	gotConfig, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotConfig, origConfig) {
		t.Fatalf(".flowforge/config.yaml must stay preserved even with --overwrite-agents")
	}
}

func TestSyncDryRunHasZeroSideEffects(t *testing.T) {
	projectRoot := seedInitializedProject(t, "wiki")

	// Introduce drift across gitignore, issue-tracker, standards, stale skill, AGENTS.md, and pi extension.
	gitignorePath := filepath.Join(projectRoot, ".gitignore")
	if err := os.Remove(gitignorePath); err != nil {
		t.Fatal(err)
	}
	issueTrackerPath := filepath.Join(projectRoot, "wiki", "agents", "issue-tracker.md")
	if err := os.WriteFile(issueTrackerPath, []byte("stale-tracker"), 0o644); err != nil {
		t.Fatal(err)
	}
	standardsPath := filepath.Join(projectRoot, "wiki", "agents", "standards.md")
	if err := os.WriteFile(standardsPath, []byte("custom-standards"), 0o644); err != nil {
		t.Fatal(err)
	}
	staleSkillDir := filepath.Join(projectRoot, ".agents", "skills", "flowforge-stale-test")
	if err := os.MkdirAll(staleSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	agentsMD := filepath.Join(projectRoot, "AGENTS.md")
	if err := os.WriteFile(agentsMD, []byte("<!-- FLOWFORGE:START -->\nstale\n<!-- FLOWFORGE:END -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	piExt := filepath.Join(projectRoot, piExtensionRelPath)
	if err := os.WriteFile(piExt, []byte("stale-ext"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Default dry-run: preserves customisable docs, mutates nothing.
	cmd := newSyncCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--dry-run", projectRoot})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("flowforge sync --dry-run failed: %v", err)
	}

	out := stdout.String()
	for _, want := range []string{
		"[dry-run] Offline project upgrade preview",
		".gitignore: would add",
		"managed assets: would sync",
		"issue-tracker.md",
		"stale skills: would remove",
		"customisable agent docs: would preserve",
		"standards.md",
		"AGENTS.md: would update managed block",
		"subagents: would sync",
		"No files were modified.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run output missing %q:\n%s", want, out)
		}
	}

	// Verify zero filesystem mutations.
	if _, err := os.Stat(gitignorePath); !os.IsNotExist(err) {
		t.Fatalf("dry-run created .gitignore")
	}
	if got, _ := os.ReadFile(issueTrackerPath); string(got) != "stale-tracker" {
		t.Fatalf("dry-run mutated issue-tracker.md: %q", got)
	}
	if got, _ := os.ReadFile(standardsPath); string(got) != "custom-standards" {
		t.Fatalf("dry-run mutated standards.md: %q", got)
	}
	if _, err := os.Stat(staleSkillDir); err != nil {
		t.Fatalf("dry-run deleted stale skill dir: %v", err)
	}
	if got, _ := os.ReadFile(piExt); string(got) != "stale-ext" {
		t.Fatalf("dry-run mutated pi extension: %q", got)
	}

	// Dry-run with --overwrite-agents reports overwrite intent without writing.
	cmdOverwrite := newSyncCmd()
	var outOverwrite bytes.Buffer
	cmdOverwrite.SetOut(&outOverwrite)
	cmdOverwrite.SetArgs([]string{"--dry-run", "--overwrite-agents", projectRoot})
	if err := cmdOverwrite.Execute(); err != nil {
		t.Fatalf("flowforge sync --dry-run --overwrite-agents failed: %v", err)
	}
	if !strings.Contains(outOverwrite.String(), "would overwrite") {
		t.Fatalf("dry-run --overwrite-agents should report overwrite intent:\n%s", outOverwrite.String())
	}
	if got, _ := os.ReadFile(standardsPath); string(got) != "custom-standards" {
		t.Fatalf("dry-run --overwrite-agents mutated standards.md: %q", got)
	}

	// After real sync, dry-run reports up to date.
	applyCmd := newSyncCmd()
	applyCmd.SetOut(&bytes.Buffer{})
	applyCmd.SetErr(&bytes.Buffer{})
	applyCmd.SetArgs([]string{projectRoot})
	if err := applyCmd.Execute(); err != nil {
		t.Fatalf("real sync failed: %v", err)
	}

	cleanCmd := newSyncCmd()
	var cleanOut bytes.Buffer
	cleanCmd.SetOut(&cleanOut)
	cleanCmd.SetArgs([]string{"--dry-run", projectRoot})
	if err := cleanCmd.Execute(); err != nil {
		t.Fatalf("post-sync dry-run failed: %v", err)
	}
	if !strings.Contains(cleanOut.String(), "Project is already up to date. No files were modified.") {
		t.Fatalf("post-sync dry-run expected up-to-date summary:\n%s", cleanOut.String())
	}
}

func TestUpgradeOfflineRunsProjectUpgradeWithoutNetwork(t *testing.T) {
	projectRoot := seedInitializedProject(t, "wiki")
	issueTrackerPath := filepath.Join(projectRoot, "wiki", "agents", "issue-tracker.md")
	standardsPath := filepath.Join(projectRoot, "wiki", "agents", "standards.md")
	bundledIssueTracker, err := os.ReadFile(issueTrackerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(issueTrackerPath, []byte("outdated"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standardsPath, []byte("custom"), 0o644); err != nil {
		t.Fatal(err)
	}

	nested := filepath.Join(projectRoot, "src", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	withWorkingDir(t, nested)

	// --offline --version must fail fast.
	badCmd := newUpgradeCmd()
	badCmd.SetOut(&bytes.Buffer{})
	badCmd.SetErr(&bytes.Buffer{})
	badCmd.SetArgs([]string{"--offline", "--version", "v5.16.0"})
	if err := badCmd.Execute(); err == nil || !strings.Contains(err.Error(), "--offline cannot be combined with --version") {
		t.Fatalf("expected conflict error for --offline --version, got %v", err)
	}

	// --offline --dry-run must preview offline without mutating files.
	dryCmd := newUpgradeCmd()
	var dryOut bytes.Buffer
	dryCmd.SetOut(&dryOut)
	dryCmd.SetErr(&bytes.Buffer{})
	dryCmd.SetArgs([]string{"--offline", "--dry-run"})
	if err := dryCmd.Execute(); err != nil {
		t.Fatalf("upgrade --offline --dry-run failed: %v", err)
	}
	if !strings.Contains(dryOut.String(), "[dry-run] Offline project upgrade preview") {
		t.Fatalf("expected offline preview output:\n%s", dryOut.String())
	}
	if got, _ := os.ReadFile(issueTrackerPath); string(got) != "outdated" {
		t.Fatalf("upgrade --offline --dry-run modified issue-tracker.md")
	}

	// --offline executes full local project upgrade from nested dir.
	runCmd := newUpgradeCmd()
	var runOut, runErr bytes.Buffer
	runCmd.SetOut(&runOut)
	runCmd.SetErr(&runErr)
	runCmd.SetArgs([]string{"--offline"})
	if err := runCmd.Execute(); err != nil {
		t.Fatalf("upgrade --offline failed: %v\nstderr=%s", err, runErr.String())
	}
	if !strings.Contains(runOut.String(), "Project upgraded offline") {
		t.Fatalf("missing offline success message:\n%s", runOut.String())
	}
	gotIssueTracker, err := os.ReadFile(issueTrackerPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotIssueTracker, bundledIssueTracker) {
		t.Fatalf("upgrade --offline did not update issue-tracker.md")
	}
	if got, _ := os.ReadFile(standardsPath); string(got) != "custom" {
		t.Fatalf("upgrade --offline overwrote customised standards.md: %q", got)
	}
}

func TestSyncAndUpgradeOfflineRejectUninitializedDirectory(t *testing.T) {
	emptyDir := t.TempDir()

	syncCmd := newSyncCmd()
	syncCmd.SetOut(&bytes.Buffer{})
	syncCmd.SetErr(&bytes.Buffer{})
	syncCmd.SetArgs([]string{emptyDir})
	if err := syncCmd.Execute(); err == nil || !strings.Contains(err.Error(), "not a FlowForge project") {
		t.Fatalf("sync on uninitialized dir must fail clearly, got %v", err)
	}

	// Regression: a non-FlowForge repo with a plain AGENTS.md (no .flowforge/config.yaml)
	// must be rejected without mutating AGENTS.md or creating FlowForge directories.
	plainRepo := t.TempDir()
	plainAgents := filepath.Join(plainRepo, "AGENTS.md")
	const origPlainAgents = "# Unrelated repo instructions\n"
	if err := os.WriteFile(plainAgents, []byte(origPlainAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	plainSyncCmd := newSyncCmd()
	plainSyncCmd.SetOut(&bytes.Buffer{})
	plainSyncCmd.SetErr(&bytes.Buffer{})
	plainSyncCmd.SetArgs([]string{plainRepo})
	if err := plainSyncCmd.Execute(); err == nil || !strings.Contains(err.Error(), "not a FlowForge project") {
		t.Fatalf("sync on repo with bare AGENTS.md must fail clearly, got %v", err)
	}
	if got, _ := os.ReadFile(plainAgents); string(got) != origPlainAgents {
		t.Fatalf("sync mutated plain AGENTS.md in non-FlowForge repo: %q", got)
	}
	if _, err := os.Stat(filepath.Join(plainRepo, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("sync created .agents in non-FlowForge repo")
	}

	missingPath := filepath.Join(emptyDir, "does-not-exist")
	missingCmd := newSyncCmd()
	missingCmd.SetOut(&bytes.Buffer{})
	missingCmd.SetErr(&bytes.Buffer{})
	missingCmd.SetArgs([]string{missingPath})
	if err := missingCmd.Execute(); err == nil {
		t.Fatalf("sync on nonexistent path must fail")
	}

	filePath := filepath.Join(emptyDir, "plain.txt")
	if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileCmd := newSyncCmd()
	fileCmd.SetOut(&bytes.Buffer{})
	fileCmd.SetErr(&bytes.Buffer{})
	fileCmd.SetArgs([]string{filePath})
	if err := fileCmd.Execute(); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("sync on regular file must fail with not-a-directory error, got %v", err)
	}

	withWorkingDir(t, plainRepo)
	upCmd := newUpgradeCmd()
	upCmd.SetOut(&bytes.Buffer{})
	upCmd.SetErr(&bytes.Buffer{})
	upCmd.SetArgs([]string{"--offline"})
	if err := upCmd.Execute(); err == nil || !strings.Contains(err.Error(), "not a FlowForge project") {
		t.Fatalf("upgrade --offline in non-FlowForge repo must fail clearly, got %v", err)
	}
}

func TestSyncDryRunDetectsDeselectedHostSubagentRemovals(t *testing.T) {
	projectRoot := seedInitializedProject(t, "wiki")

	// Deselect pi in config while its previously deployed .pi/agents/*.md and
	// .pi/extensions/flowforge.ts remain on disk.
	cfgPath := filepath.Join(projectRoot, ".flowforge", "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("version: 5.0.0\nversion_check: true\ndocs_dir: wiki\nagents:\n  hosts: [codex]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	piAgentFile := filepath.Join(projectRoot, ".pi", "agents", "flowforge-reviewer.md")
	piExtFile := filepath.Join(projectRoot, piExtensionRelPath)
	if _, err := os.Stat(piAgentFile); err != nil {
		t.Fatalf("expected seeded pi subagent %s: %v", piAgentFile, err)
	}

	dryCmd := newSyncCmd()
	var dryOut bytes.Buffer
	dryCmd.SetOut(&dryOut)
	dryCmd.SetErr(&bytes.Buffer{})
	dryCmd.SetArgs([]string{"--dry-run", projectRoot})
	if err := dryCmd.Execute(); err != nil {
		t.Fatalf("sync --dry-run failed: %v", err)
	}
	out := dryOut.String()
	if strings.Contains(out, "Project is already up to date") {
		t.Fatalf("dry-run falsely reported up-to-date despite deselected host files:\n%s", out)
	}
	if !strings.Contains(out, "remove "+piAgentFile) || !strings.Contains(out, "remove "+piExtFile) {
		t.Fatalf("dry-run missing deselected host removal entries:\n%s", out)
	}
	// Files must remain untouched on disk after dry-run.
	if _, err := os.Stat(piAgentFile); err != nil {
		t.Fatalf("dry-run removed %s", piAgentFile)
	}
	if _, err := os.Stat(piExtFile); err != nil {
		t.Fatalf("dry-run removed %s", piExtFile)
	}

	// Real sync removes them, then dry-run reports up to date.
	applyCmd := newSyncCmd()
	applyCmd.SetOut(&bytes.Buffer{})
	applyCmd.SetErr(&bytes.Buffer{})
	applyCmd.SetArgs([]string{projectRoot})
	if err := applyCmd.Execute(); err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	if _, err := os.Stat(piAgentFile); !os.IsNotExist(err) {
		t.Fatalf("real sync did not remove deselected %s", piAgentFile)
	}
	if _, err := os.Stat(piExtFile); !os.IsNotExist(err) {
		t.Fatalf("real sync did not remove deselected %s", piExtFile)
	}
}

func TestAssetsVerifyJSONIncludesCustomisableAndFailsOnIssueTrackerDrift(t *testing.T) {
	projectRoot := seedInitializedProject(t, "wiki")
	issueTrackerPath := filepath.Join(projectRoot, "wiki", "agents", "issue-tracker.md")
	standardsPath := filepath.Join(projectRoot, "wiki", "agents", "standards.md")

	runVerify := func() (struct {
		Current bool                `json:"current"`
		Entries []assetsVerifyEntry `json:"entries"`
	}, error) {
		cmd := NewRootCmd()
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs([]string{"assets", "verify", "--json", projectRoot})
		err := cmd.Execute()
		var parsed struct {
			Current bool                `json:"current"`
			Entries []assetsVerifyEntry `json:"entries"`
		}
		if jsonErr := json.Unmarshal(stdout.Bytes(), &parsed); jsonErr != nil {
			t.Fatalf("unmarshaling assets verify --json: %v\nraw=%s", jsonErr, stdout.String())
		}
		return parsed, err
	}

	// Customising standards.md keeps current=true and marks customisable=true.
	if err := os.WriteFile(standardsPath, []byte("# Custom standards\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err := runVerify()
	if err != nil || !parsed.Current {
		t.Fatalf("customised standards.md should remain current=true, err=%v current=%v", err, parsed.Current)
	}
	foundStandards, foundTracker := false, false
	for _, entry := range parsed.Entries {
		switch entry.Target {
		case standardsPath:
			foundStandards = true
			if !entry.Customisable || entry.State != string(managedAssetDrifted) {
				t.Errorf("standards.md entry = %+v, want customisable=true state=drifted", entry)
			}
		case issueTrackerPath:
			foundTracker = true
			if entry.Customisable || entry.State != string(managedAssetCurrent) {
				t.Errorf("issue-tracker.md entry = %+v, want customisable=false state=current", entry)
			}
		}
	}
	if !foundStandards || !foundTracker {
		t.Fatalf("missing expected agent entries: foundStandards=%v foundTracker=%v", foundStandards, foundTracker)
	}

	// Drifting issue-tracker.md must fail verify because it is FlowForge-managed (customisable=false).
	if err := os.WriteFile(issueTrackerPath, []byte("# Stale tracker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	parsed, err = runVerify()
	if err == nil || parsed.Current {
		t.Fatalf("drifted issue-tracker.md must fail assets verify, err=%v current=%v", err, parsed.Current)
	}
	for _, entry := range parsed.Entries {
		if entry.Target == issueTrackerPath {
			if entry.Customisable || entry.State != string(managedAssetDrifted) {
				t.Errorf("drifted issue-tracker.md entry = %+v, want customisable=false state=drifted", entry)
			}
		}
	}
}

func TestReExecSyncArgsUsesSyncCommand(t *testing.T) {
	if got, want := reExecSyncArgs("/tmp/proj", false), []string{"sync", "/tmp/proj"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reExecSyncArgs(false) = %v, want %v", got, want)
	}
	if got, want := reExecSyncArgs("/tmp/proj", true), []string{"sync", "/tmp/proj", "--overwrite-agents"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reExecSyncArgs(true) = %v, want %v", got, want)
	}
}
