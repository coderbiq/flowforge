package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

type journalProbe struct {
	FlowForge struct {
		Schema int                    `yaml:"schema"`
		Role   string                 `yaml:"role"`
		ID     string                 `yaml:"id"`
		Events []tracker.JournalEvent `yaml:"events"`
	} `yaml:"flowforge"`
}

// journalTestProject builds a temporary FlowForge project (docs_dir=docs).
func journalTestProject(t *testing.T) (root, docsDir string) {
	t.Helper()
	root = t.TempDir()
	if err := initializeTestProject(root); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(root, "docs")
}

func journalWriteProposal(t *testing.T, docsDir, name string, artifacts ...string) {
	t.Helper()
	dir := filepath.Join(docsDir, "proposals", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, artifact := range artifacts {
		path := filepath.Join(dir, artifact)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# "+artifact+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func journalWriteTicket(t *testing.T, docsDir, proposal, file, status string) {
	t.Helper()
	path := filepath.Join(docsDir, "proposals", proposal, "issues", file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# " + file + "\n\n**Status:** " + status + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func journalWriteJournal(t *testing.T, docsDir, proposal, content string) string {
	t.Helper()
	path := filepath.Join(docsDir, "proposals", proposal, "journal.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// executeJournalInit runs `flowforge journal init [args...]` in the current
// working directory and returns combined output plus the command error.
func executeJournalInit(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newJournalCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(append([]string{"init"}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func journalPath(docsDir, proposal string) string {
	return filepath.Join(docsDir, "proposals", proposal, "journal.md")
}

func readJournalProbe(t *testing.T, path string) journalProbe {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		t.Fatalf("%s: journal frontmatter is missing:\n%s", path, text)
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		t.Fatalf("%s: journal frontmatter is not closed", path)
	}
	var probe journalProbe
	if err := yaml.Unmarshal([]byte(rest[:end]), &probe); err != nil {
		t.Fatalf("%s: parsing journal frontmatter: %v\n%s", path, err, text)
	}
	return probe
}

func readJournalEvents(t *testing.T, path string) []tracker.JournalEvent {
	t.Helper()
	return readJournalProbe(t, path).FlowForge.Events
}

// journalInvalidEventDiagnostics lists the journal-invalid-event warnings a
// directory's journals produce.
func journalInvalidEventDiagnostics(t *testing.T, dir string) []tracker.Diagnostic {
	t.Helper()
	catalog, err := tracker.DiscoverArtifacts(dir)
	if err != nil {
		t.Fatalf("discovering artifacts in %s: %v", dir, err)
	}
	found := []tracker.Diagnostic{}
	for _, diagnostic := range catalog.Diagnostics {
		if diagnostic.Code == tracker.DiagnosticJournalInvalidEvent {
			found = append(found, diagnostic)
		}
	}
	return found
}

func assertRFC3339(t *testing.T, label, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("%s = %q is not RFC3339: %v", label, value, err)
	}
	return parsed
}

func TestJournalInitBackfillsMissingJournals(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)

	// full-open: three artifacts plus a non-terminal ticket -> round stays open.
	journalWriteProposal(t, docsDir, "full-open", "requirements.md", "design.md")
	journalWriteTicket(t, docsDir, "full-open", "01-a.md", "open")

	// closed: every ticket terminal -> round-close appended.
	journalWriteProposal(t, docsDir, "closed", "requirements.md", "design.md")
	journalWriteTicket(t, docsDir, "closed", "01-a.md", "closed")
	journalWriteTicket(t, docsDir, "closed", "02-b.md", "resolved")

	// partial: only requirements.md -> align + round-close.
	journalWriteProposal(t, docsDir, "partial", "requirements.md")

	// empty: no artifacts at all -> round-close only.
	journalWriteProposal(t, docsDir, "empty")

	// existing: already has a journal -> skipped by name, content untouched.
	existing := "---\nflowforge:\n  schema: 1\n  role: journal\n  id: existing-journal\n  events:\n    - {round: 1, stage: align, action: done, ts: \"2020-01-01T00:00:00Z\", by: flowforge-align, backfill: false}\n---\n# Journal\n"
	existingPath := journalWriteJournal(t, docsDir, "existing", existing)

	out, err := executeJournalInit(t)
	if err != nil {
		t.Fatalf("journal init: %v\n%s", err, out)
	}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if !cfg.Journal.Migrated {
		t.Fatal("journal.migrated must be true after init")
	}
	migratedAt := assertRFC3339(t, "journal.migrated_at", cfg.Journal.MigratedAt)
	if drift := time.Since(migratedAt); drift < -time.Minute || drift > 5*time.Minute {
		t.Fatalf("migrated_at %s is not the init run time", cfg.Journal.MigratedAt)
	}

	expectations := map[string]struct {
		stages     map[string]string
		roundClose bool
	}{
		"full-open": {stages: map[string]string{"align": "done", "design": "done", "plan": "done"}},
		"closed":    {stages: map[string]string{"align": "done", "design": "done", "plan": "done"}, roundClose: true},
		"partial":   {stages: map[string]string{"align": "done"}, roundClose: true},
		"empty":     {stages: map[string]string{}, roundClose: true},
	}
	for name, want := range expectations {
		path := journalPath(docsDir, name)
		probe := readJournalProbe(t, path)
		if probe.FlowForge.Schema != 1 || probe.FlowForge.Role != "journal" {
			t.Fatalf("%s: frontmatter schema/role = %d/%q, want 1/journal", path, probe.FlowForge.Schema, probe.FlowForge.Role)
		}
		if probe.FlowForge.ID != name+"-journal" {
			t.Fatalf("%s: frontmatter id = %q, want %q", path, probe.FlowForge.ID, name+"-journal")
		}
		state := tracker.FoldJournal(probe.FlowForge.Events)
		if state.ActiveRound != 1 {
			t.Fatalf("%s: active round = %d, want 1", path, state.ActiveRound)
		}
		for stage, action := range want.stages {
			if got := state.Stages[1][stage]; got != action {
				t.Fatalf("%s: round-1 stage %s = %q, want %q", path, stage, got, action)
			}
		}
		if want.stages["plan"] == "" && state.Stages[1]["plan"] != "" {
			t.Fatalf("%s: plan event must be absent when issues/ is absent", path)
		}
		hasClose := false
		for _, event := range probe.FlowForge.Events {
			if event.Action == "round-close" {
				hasClose = true
			}
			if event.Action == "round-close" || event.Stage != "" {
				if !event.Backfill {
					t.Fatalf("%s: event %+v must carry backfill: true", path, event)
				}
				if event.By != "journal init" {
					t.Fatalf("%s: event by = %q, want %q", path, event.By, "journal init")
				}
				if event.Ts != cfg.Journal.MigratedAt {
					t.Fatalf("%s: event ts = %q, want the init run time %q", path, event.Ts, cfg.Journal.MigratedAt)
				}
			}
		}
		if hasClose != want.roundClose {
			t.Fatalf("%s: round-close present = %v, want %v (events %+v)", path, hasClose, want.roundClose, probe.FlowForge.Events)
		}
	}

	// The pre-existing journal is skipped by name and left byte-identical.
	data, err := os.ReadFile(existingPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != existing {
		t.Fatalf("existing journal.md must not be rewritten, got:\n%s", string(data))
	}
	if !strings.Contains(out, "skip: existing") {
		t.Fatalf("init output must name the skipped proposal, got:\n%s", out)
	}

	// Generated backfill events must all be whitelist-legal.
	if diagnostics := journalInvalidEventDiagnostics(t, filepath.Join(docsDir, "proposals")); len(diagnostics) != 0 {
		t.Fatalf("backfilled journals must not produce journal-invalid-event, got %+v", diagnostics)
	}
}

func TestJournalInitRefusesRerunAfterMigration(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "full-open", "requirements.md", "design.md")
	journalWriteTicket(t, docsDir, "full-open", "01-a.md", "open")

	if _, err := executeJournalInit(t); err != nil {
		t.Fatalf("first init: %v", err)
	}
	before, err := os.ReadFile(journalPath(docsDir, "full-open"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}

	out, err := executeJournalInit(t)
	if err == nil {
		t.Fatal("re-running init on a migrated repository must fail")
	}
	if !strings.Contains(err.Error(), cfg.Journal.MigratedAt) {
		t.Fatalf("refusal must report the migrated time %q, got: %v", cfg.Journal.MigratedAt, err)
	}
	if !strings.Contains(out, "full-open") {
		t.Fatalf("refusal must list proposals, got:\n%s", out)
	}
	after, err := os.ReadFile(journalPath(docsDir, "full-open"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("refused re-run must not touch journals")
	}
	reloaded, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Journal.MigratedAt != cfg.Journal.MigratedAt {
		t.Fatalf("refused re-run must not change migrated_at: %q -> %q", cfg.Journal.MigratedAt, reloaded.Journal.MigratedAt)
	}
}

func TestJournalInitForceValidationRejectsMissingInputs(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "full-open", "requirements.md")
	if _, err := executeJournalInit(t); err != nil {
		t.Fatalf("first init: %v", err)
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"force without reason", []string{"--force", "--proposal", "full-open"}, "--reason"},
		{"force without proposal", []string{"--force", "--reason", "reopen"}, "--proposal"},
		{"force with blank reason", []string{"--force", "--reason", "   ", "--proposal", "full-open"}, "--reason"},
		{"force with unknown proposal", []string{"--force", "--reason", "reopen", "--proposal", "nope"}, "not found"},
		{"force escapes proposals dir", []string{"--force", "--reason", "reopen", "--proposal", "../escape"}, "single proposal"},
		{"reason without force", []string{"--reason", "reopen"}, "--force"},
		{"proposal without force", []string{"--proposal", "full-open"}, "--force"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := executeJournalInit(t, tc.args...)
			if err == nil {
				t.Fatalf("args %v must be rejected, output:\n%s", tc.args, out)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error must mention %q, got: %v", tc.want, err)
			}
		})
	}
}

func TestJournalInitForceRequiresMigratedRepository(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "full-open", "requirements.md")

	if _, err := executeJournalInit(t, "--force", "--reason", "reopen", "--proposal", "full-open"); err == nil {
		t.Fatal("--force before migration must be rejected")
	}
	if _, err := os.Stat(journalPath(docsDir, "full-open")); !os.IsNotExist(err) {
		t.Fatal("rejected --force must not create a journal")
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Journal.Migrated {
		t.Fatal("rejected --force must not set journal.migrated")
	}
}

func TestJournalInitForceAppendsTraceEntry(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "full-open", "requirements.md", "design.md")
	journalWriteTicket(t, docsDir, "full-open", "01-a.md", "open")

	if _, err := executeJournalInit(t); err != nil {
		t.Fatalf("first init: %v", err)
	}
	cfgBefore, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	before := readJournalEvents(t, journalPath(docsDir, "full-open"))
	if len(before) != 3 {
		t.Fatalf("expected 3 backfill events before force, got %+v", before)
	}

	out, err := executeJournalInit(t, "--force", "--proposal", "full-open", "--reason", "reopen C7: gate needed design redo")
	if err != nil {
		t.Fatalf("force init: %v\n%s", err, out)
	}

	after := readJournalEvents(t, journalPath(docsDir, "full-open"))
	if len(after) != len(before)+1 {
		t.Fatalf("force must append exactly one entry, got %d events: %+v", len(after), after)
	}
	for i, event := range before {
		if !reflect.DeepEqual(after[i], event) {
			t.Fatalf("force must not rewrite existing entry %d: %+v -> %+v", i, event, after[i])
		}
	}
	trace := after[len(after)-1]
	if trace.Action != "force-init" {
		t.Fatalf("force entry action = %q, want force-init", trace.Action)
	}
	if trace.Source != "user" {
		t.Fatalf("force entry source = %q, want user", trace.Source)
	}
	if trace.Reason != "reopen C7: gate needed design redo" {
		t.Fatalf("force entry reason = %q", trace.Reason)
	}
	if trace.Stage != "" {
		t.Fatalf("force entry must carry no stage, got %q", trace.Stage)
	}
	assertRFC3339(t, "force entry ts", trace.Ts)

	cfgAfter, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !cfgAfter.Journal.Migrated || cfgAfter.Journal.MigratedAt != cfgBefore.Journal.MigratedAt {
		t.Fatalf("force must not change the migration marker: %+v -> %+v", cfgBefore.Journal, cfgAfter.Journal)
	}
}

// A proposal created after the migration has no journal: --force re-runs the
// backfill for that one proposal and still records the audit entry.
func TestJournalInitForceBackfillsNewProposal(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "first", "requirements.md")
	if _, err := executeJournalInit(t); err != nil {
		t.Fatalf("first init: %v", err)
	}

	journalWriteProposal(t, docsDir, "late", "requirements.md", "design.md")
	journalWriteTicket(t, docsDir, "late", "01-a.md", "open")

	out, err := executeJournalInit(t, "--force", "--proposal", "late", "--reason", "proposal created after migration")
	if err != nil {
		t.Fatalf("force init: %v\n%s", err, out)
	}

	events := readJournalEvents(t, journalPath(docsDir, "late"))
	if len(events) != 4 {
		t.Fatalf("late proposal must be backfilled (align/design/plan) plus the force entry, got %+v", events)
	}
	state := tracker.FoldJournal(events)
	if state.Stages[1]["align"] != "done" || state.Stages[1]["design"] != "done" || state.Stages[1]["plan"] != "done" {
		t.Fatalf("late proposal backfill stages = %+v", state.Stages)
	}
	if events[len(events)-1].Action != "force-init" {
		t.Fatalf("force entry must be last, got %+v", events)
	}
	if _, err := os.Stat(journalPath(docsDir, "first")); err != nil {
		t.Fatal("force on one proposal must not touch the others")
	}
}

// A journal that declares an empty inline events list still accepts an
// appended audit entry and stays valid YAML afterwards.
func TestJournalInitForceAppendsToInlineEmptyEventsList(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "empty-list", "requirements.md")
	journalWriteJournal(t, docsDir, "empty-list", "---\nflowforge:\n  schema: 1\n  role: journal\n  id: empty-list-journal\n  events: []\n---\n# Journal\n")

	if _, err := executeJournalInit(t); err != nil {
		t.Fatalf("first init: %v", err)
	}
	if _, err := executeJournalInit(t, "--force", "--proposal", "empty-list", "--reason", "reopen"); err != nil {
		t.Fatalf("force init: %v", err)
	}

	events := readJournalEvents(t, journalPath(docsDir, "empty-list"))
	if len(events) != 1 || events[0].Action != "force-init" {
		t.Fatalf("inline empty events list must hold exactly the force entry, got %+v", events)
	}
}

func TestJournalMigratedConfigKeyRoundTrip(t *testing.T) {
	root, _ := journalTestProject(t)
	t.Chdir(root)

	svc, err := config.New(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.Close() }()

	value, err := svc.Get("journal.migrated")
	if err != nil {
		t.Fatalf("get journal.migrated: %v", err)
	}
	if value != "false" {
		t.Fatalf("fresh project journal.migrated = %q, want false", value)
	}
	if err := svc.Set("journal.migrated", "true"); err != nil {
		t.Fatalf("set journal.migrated: %v", err)
	}
	value, err = svc.Get("journal.migrated")
	if err != nil {
		t.Fatal(err)
	}
	if value != "true" {
		t.Fatalf("journal.migrated = %q after set, want true", value)
	}
	reloaded, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Journal.Migrated {
		t.Fatal("journal.migrated must survive a reload")
	}
	if err := svc.Set("journal.migrated", "maybe"); err == nil {
		t.Fatal("non-boolean journal.migrated must be rejected")
	}
}

// Force-init audit entries are stage-less round-level events: the tracker
// whitelist (design#B2 as revised 2026-10-12) accepts them when they carry
// source=user and a reason, so a force-run journal stays free of
// journal-invalid-event diagnostics.
func TestJournalInitForceTraceStaysWhitelistLegal(t *testing.T) {
	root, docsDir := journalTestProject(t)
	t.Chdir(root)
	journalWriteProposal(t, docsDir, "p", "requirements.md")
	journalWriteTicket(t, docsDir, "p", "01-a.md", "open")

	if _, err := executeJournalInit(t); err != nil {
		t.Fatalf("first init: %v", err)
	}
	if _, err := executeJournalInit(t); err == nil {
		t.Fatal("re-run on a migrated repository must be refused")
	}
	if _, err := executeJournalInit(t, "--force", "--proposal", "p", "--reason", "reopen after gate block"); err != nil {
		t.Fatalf("force init: %v", err)
	}

	events := readJournalEvents(t, journalPath(docsDir, "p"))
	last := events[len(events)-1]
	if last.Action != "force-init" || last.Source != "user" || last.Reason != "reopen after gate block" {
		t.Fatalf("force entry = %+v", last)
	}

	diagnostics := journalInvalidEventDiagnostics(t, filepath.Join(docsDir, "proposals"))
	if len(diagnostics) != 0 {
		t.Fatalf("force-run journal must stay whitelist-legal, got %+v", diagnostics)
	}
}

// --- 02: `flowforge journal record` ---

// executeJournalRecord runs `flowforge journal record [args...]` in the current
// working directory, keeping stdout and stderr apart so the stream contract is
// observable.
func executeJournalRecord(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := newJournalCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(append([]string{"record"}, args...))
	err = cmd.Execute()
	return out.String(), errBuf.String(), err
}

// readJournalFrontmatterText returns the raw text between the journal's
// frontmatter delimiters; every generated event must live inside it.
func readJournalFrontmatterText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		t.Fatalf("%s: journal frontmatter is missing:\n%s", path, text)
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		t.Fatalf("%s: journal frontmatter is not closed:\n%s", path, text)
	}
	return rest[:end]
}

func TestJournalRecordCreatesSkeletonAndAppendsEvents(t *testing.T) {
	root, docsDir := journalTestProject(t)
	withWorkingDir(t, root)
	journalWriteProposal(t, docsDir, "demo", "requirements.md")
	path := journalPath(docsDir, "demo")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("fixture must start without journal.md")
	}

	stdout, stderr, err := executeJournalRecord(t, "--proposal", "demo",
		"--stage", "align", "--action", "done", "--by", "flowforge-align", "--artifacts", "requirements.md")
	if err != nil {
		t.Fatalf("journal record: %v (stderr: %s)", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("a successful record must keep stderr clean, got %q", stderr)
	}
	if !strings.Contains(stdout, "round 1") || !strings.Contains(stdout, "align") {
		t.Fatalf("stdout must report the recorded event, got %q", stdout)
	}

	probe := readJournalProbe(t, path)
	if probe.FlowForge.Schema != 1 || probe.FlowForge.Role != "journal" || probe.FlowForge.ID != "demo-journal" {
		t.Fatalf("skeleton frontmatter = %+v, want schema 1 / role journal / id demo-journal", probe.FlowForge)
	}
	if len(probe.FlowForge.Events) != 1 {
		t.Fatalf("a fresh skeleton must hold exactly the first event, got %+v", probe.FlowForge.Events)
	}
	first := probe.FlowForge.Events[0]
	if first.Round != 1 || first.Stage != "align" || first.Action != "done" || first.By != "flowforge-align" {
		t.Fatalf("first event = %+v", first)
	}
	if !reflect.DeepEqual(first.Artifacts, []string{"requirements.md"}) {
		t.Fatalf("first event artifacts = %+v, want [requirements.md]", first.Artifacts)
	}
	if ts := assertRFC3339(t, "first event ts", first.Ts); ts.Location() != time.UTC || !strings.HasSuffix(first.Ts, "Z") {
		t.Fatalf("ts %q must be UTC RFC3339", first.Ts)
	}

	steps := [][]string{
		{"--stage", "design", "--action", "done", "--by", "flowforge-solution-design"},
		{"--stage", "plan", "--action", "done", "--by", "flowforge-plan"},
		{"--stage", "review", "--action", "done", "--by", "flowforge-review"},
		{"--action", "round-close"},
		{"--action", "round-open", "--source", "user", "--reason", "rework after review"},
	}
	for _, step := range steps {
		if _, stderr, err := executeJournalRecord(t, append([]string{"--proposal", "demo"}, step...)...); err != nil {
			t.Fatalf("record %v: %v (stderr: %s)", step, err, stderr)
		}
	}

	probe = readJournalProbe(t, path)
	events := probe.FlowForge.Events
	if len(events) != 1+len(steps) {
		t.Fatalf("journal must hold %d events, got %d: %+v", 1+len(steps), len(events), events)
	}
	if !reflect.DeepEqual(events[0], first) {
		t.Fatalf("appending must not rewrite the first event: %+v -> %+v", first, events[0])
	}
	for _, event := range events[:len(events)-1] {
		if event.Round != 1 {
			t.Fatalf("round-1 event drifted to round %d: %+v", event.Round, event)
		}
		if event.Ts == "" {
			t.Fatalf("event lost its ts: %+v", event)
		}
	}
	if got := events[len(events)-1].Round; got != 2 {
		t.Fatalf("round-open must open round 2, got round %d: %+v", got, events)
	}

	state := tracker.FoldJournal(events)
	if state.ActiveRound != 2 {
		t.Fatalf("active round = %d, want 2", state.ActiveRound)
	}
	for _, stage := range []string{"align", "design", "plan", "review"} {
		if got := state.Stages[1][stage]; got != "done" {
			t.Fatalf("round-1 stage %s = %q, want done", stage, got)
		}
	}

	// Every event stayed inside the frontmatter as one single-line mapping with
	// exactly one ts key: no write may land outside the closing --- or push a
	// duplicate key into the YAML.
	frontmatter := readJournalFrontmatterText(t, path)
	if got := strings.Count(frontmatter, "- {"); got != len(events) {
		t.Fatalf("frontmatter holds %d event lines, want %d:\n%s", got, len(events), frontmatter)
	}
	if got := strings.Count(frontmatter, ", ts: "); got != len(events) {
		t.Fatalf("frontmatter carries %d ts keys for %d events (duplicate key?):\n%s", got, len(events), frontmatter)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n---\n# Journal: demo\n") {
		t.Fatalf("closing delimiter and journal body must stay intact:\n%s", string(data))
	}
}

func TestJournalRecordResolvesDirTargetAndExplicitRound(t *testing.T) {
	root, docsDir := journalTestProject(t)
	withWorkingDir(t, root)
	journalWriteProposal(t, docsDir, "demo", "design.md")
	dir := filepath.Join(docsDir, "proposals", "demo")

	if _, stderr, err := executeJournalRecord(t, "--dir", dir, "--stage", "design", "--action", "done"); err != nil {
		t.Fatalf("journal record --dir: %v (stderr: %s)", err, stderr)
	}
	probe := readJournalProbe(t, journalPath(docsDir, "demo"))
	if probe.FlowForge.ID != "demo-journal" {
		t.Fatalf("--dir must derive the skeleton id from the directory name, got %q", probe.FlowForge.ID)
	}
	if len(probe.FlowForge.Events) != 1 || probe.FlowForge.Events[0].Round != 1 {
		t.Fatalf("--dir event = %+v, want one round-1 event", probe.FlowForge.Events)
	}

	// An explicit --round wins over inference, both up and back down.
	for _, round := range []int{7, 3} {
		if _, stderr, err := executeJournalRecord(t, "--proposal", "demo", "--stage", "review", "--action", "done",
			"--round", strconv.Itoa(round)); err != nil {
			t.Fatalf("journal record --round %d: %v (stderr: %s)", round, err, stderr)
		}
	}
	events := readJournalEvents(t, journalPath(docsDir, "demo"))
	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %+v", events)
	}
	if events[1].Round != 7 || events[2].Round != 3 {
		t.Fatalf("explicit rounds must be honoured, got %d and %d", events[1].Round, events[2].Round)
	}
}

func TestJournalRecordRejectsInvalidInputWithoutTouchingDisk(t *testing.T) {
	root, docsDir := journalTestProject(t)
	withWorkingDir(t, root)
	journalWriteProposal(t, docsDir, "demo", "requirements.md")
	path := journalPath(docsDir, "demo")
	if _, _, err := executeJournalRecord(t, "--proposal", "demo", "--stage", "align", "--action", "done"); err != nil {
		t.Fatalf("seed record: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		args   []string
		want   string
		onDisk bool // the whitelist rejection also reports itself on stderr
	}{
		{name: "unknown stage", args: []string{"--stage", "bogus", "--action", "done"}, want: `stage "bogus" is not allowed`, onDisk: true},
		{name: "unknown action", args: []string{"--stage", "align", "--action", "maybe"}, want: `action "maybe" is not allowed`, onDisk: true},
		{name: "skipped without reason", args: []string{"--stage", "align", "--action", "skipped"}, want: "skipped is missing reason", onDisk: true},
		{name: "round-open with bad source", args: []string{"--action", "round-open", "--source", "bad", "--reason", "x"}, want: `source "bad" is not allowed`, onDisk: true},
		{name: "round-open without reason", args: []string{"--action", "round-open", "--source", "user"}, want: "round-open is missing reason", onDisk: true},
		{name: "reason over 500 bytes", args: []string{"--stage", "align", "--action", "done", "--reason", strings.Repeat("x", 501)}, want: "over the 500-byte limit"},
		{name: "both targets", args: []string{"--proposal", "demo", "--dir", filepath.Join(docsDir, "proposals", "demo"), "--stage", "align", "--action", "done"}, want: "not both"},
		{name: "unknown proposal", args: []string{"--proposal", "nope", "--stage", "align", "--action", "done"}, want: "not found"},
		{name: "proposal escapes proposals dir", args: []string{"--proposal", "../escape", "--stage", "align", "--action", "done"}, want: "single proposal"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := executeJournalRecord(t, append([]string{"--proposal", "demo"}, tc.args...)...)
			if err == nil {
				t.Fatalf("%v must be rejected, stdout:\n%s", tc.args, stdout)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error must mention %q, got: %v", tc.want, err)
			}
			if tc.onDisk && !strings.Contains(stderr, tc.want) {
				// Whitelist rejections report the offending event on stderr.
				t.Fatalf("stderr must report %q, got %q", tc.want, stderr)
			}
			after, rerr := os.ReadFile(path)
			if rerr != nil {
				t.Fatal(rerr)
			}
			if string(before) != string(after) {
				t.Fatalf("rejected record must not touch %s", path)
			}
		})
	}

	// --dir target resolution: a missing directory and a plain file are both
	// refused without creating a journal.
	for _, dirCase := range []struct {
		name string
		dir  string
	}{
		{"unknown dir", filepath.Join(docsDir, "proposals", "missing")},
		{"dir is a file", path},
	} {
		t.Run(dirCase.name, func(t *testing.T) {
			if _, _, err := executeJournalRecord(t, "--dir", dirCase.dir, "--stage", "align", "--action", "done"); err == nil {
				t.Fatalf("--dir %s must be rejected", dirCase.dir)
			} else if !strings.Contains(err.Error(), "not found") {
				t.Fatalf("error must mention \"not found\", got: %v", err)
			}
		})
	}

	// A record without any target is refused before any disk access.
	if _, _, err := executeJournalRecord(t, "--stage", "align", "--action", "done"); err == nil {
		t.Fatal("a record without --proposal or --dir must be rejected")
	} else if !strings.Contains(err.Error(), "--proposal") {
		t.Fatalf("target error must name the flags, got: %v", err)
	}

	// A rejected record on a proposal without a journal must not create one.
	journalWriteProposal(t, docsDir, "fresh", "requirements.md")
	if _, _, err := executeJournalRecord(t, "--proposal", "fresh", "--stage", "bogus", "--action", "done"); err == nil {
		t.Fatal("invalid event must be rejected")
	}
	if _, err := os.Stat(journalPath(docsDir, "fresh")); !os.IsNotExist(err) {
		t.Fatal("a rejected record must not create journal.md")
	}

	// Exactly 500 bytes is still accepted: the limit is inclusive.
	if _, stderr, err := executeJournalRecord(t, "--proposal", "demo",
		"--stage", "plan", "--action", "done", "--reason", strings.Repeat("y", 500)); err != nil {
		t.Fatalf("a 500-byte reason must be accepted: %v (stderr: %s)", err, stderr)
	}
	events := readJournalEvents(t, path)
	if len(events) != 2 || len(events[1].Reason) != 500 {
		t.Fatalf("500-byte reason event = %+v", events)
	}
}

func TestJournalRecordAppendsToInlineEmptyEventsListPreservingBody(t *testing.T) {
	root, docsDir := journalTestProject(t)
	withWorkingDir(t, root)
	journalWriteProposal(t, docsDir, "inline", "requirements.md")
	body := "---\nflowforge:\n  schema: 1\n  role: journal\n  id: inline-journal\n  events: []\n---\n# Journal\n\nHand-written notes after the frontmatter.\n"
	path := journalWriteJournal(t, docsDir, "inline", body)

	if _, stderr, err := executeJournalRecord(t, "--proposal", "inline",
		"--stage", "align", "--action", "done", "--artifacts", "requirements.md,design.md"); err != nil {
		t.Fatalf("journal record on an inline empty events list: %v (stderr: %s)", err, stderr)
	}

	events := readJournalEvents(t, path)
	if len(events) != 1 || events[0].Stage != "align" || events[0].Action != "done" {
		t.Fatalf("inline empty events list must hold exactly one event, got %+v", events)
	}
	if !reflect.DeepEqual(events[0].Artifacts, []string{"requirements.md", "design.md"}) {
		t.Fatalf("--artifacts must split on commas, got %+v", events[0].Artifacts)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "---\n# Journal\n\nHand-written notes after the frontmatter.\n") {
		t.Fatalf("markdown body after the frontmatter must stay byte-identical:\n%s", string(data))
	}
}

func TestJournalRecordJSONOutputAndCatalogStaysClean(t *testing.T) {
	root, docsDir := journalTestProject(t)
	withWorkingDir(t, root)
	journalWriteProposal(t, docsDir, "demo", "requirements.md", "design.md")

	stdout, stderr, err := executeJournalRecord(t, "--proposal", "demo",
		"--stage", "align", "--action", "done", "--by", "flowforge-align",
		"--artifacts", "requirements.md", "--json")
	if err != nil {
		t.Fatalf("journal record --json: %v (stderr: %s)", err, stderr)
	}
	var payload struct {
		Proposal string               `json:"proposal"`
		Journal  string               `json:"journal"`
		Created  bool                 `json:"created"`
		Event    tracker.JournalEvent `json:"event"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("--json must print a JSON object on stdout, got %q: %v", stdout, err)
	}
	gotJournal, err := filepath.EvalSymlinks(payload.Journal)
	if err != nil {
		gotJournal = filepath.Clean(payload.Journal)
	}
	wantJournal, err := filepath.EvalSymlinks(journalPath(docsDir, "demo"))
	if err != nil {
		wantJournal = filepath.Clean(journalPath(docsDir, "demo"))
	}
	if payload.Proposal != "demo" || gotJournal != wantJournal || !payload.Created {
		t.Fatalf("--json payload = %+v (want journal %q)", payload, wantJournal)
	}
	if payload.Event.Stage != "align" || payload.Event.Action != "done" || payload.Event.Round != 1 {
		t.Fatalf("--json event = %+v", payload.Event)
	}
	assertRFC3339(t, "--json event ts", payload.Event.Ts)

	// The second call reports created=false and reuses the existing skeleton.
	stdout, stderr, err = executeJournalRecord(t, "--proposal", "demo",
		"--stage", "design", "--action", "skipped", "--reason", "tiny change", "--json")
	if err != nil {
		t.Fatalf("second journal record --json: %v (stderr: %s)", err, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("second --json payload: %v (stdout %q)", err, stdout)
	}
	if payload.Created {
		t.Fatalf("an existing journal must report created=false, got %+v", payload)
	}
	if payload.Event.Stage != "design" || payload.Event.Action != "skipped" || payload.Event.Reason != "tiny change" {
		t.Fatalf("second --json event = %+v", payload.Event)
	}

	// Recorded events must be exactly what the checker accepts: a written
	// journal stays free of journal diagnostics.
	if diagnostics := journalInvalidEventDiagnostics(t, filepath.Join(docsDir, "proposals")); len(diagnostics) != 0 {
		t.Fatalf("recorded journal must not produce journal-invalid-event, got %+v", diagnostics)
	}
	catalog, err := tracker.DiscoverArtifacts(filepath.Join(docsDir, "proposals"))
	if err != nil {
		t.Fatalf("discovering artifacts: %v", err)
	}
	path := journalPath(docsDir, "demo")
	for _, diagnostic := range catalog.Diagnostics {
		if diagnostic.Artifact == path {
			t.Fatalf("recorded journal must stay diagnostic-free, got %+v", diagnostic)
		}
	}
	events := readJournalEvents(t, path)
	state := tracker.FoldJournal(events)
	if state.ActiveRound != 1 || state.Stages[1]["align"] != "done" || state.Stages[1]["design"] != "skipped" {
		t.Fatalf("folded recorded journal = %+v", state)
	}
}

func TestJournalRecordPreservesFlowMetacharactersAndProtectsDiskOnError(t *testing.T) {
	root, docsDir := journalTestProject(t)
	withWorkingDir(t, root)
	journalWriteProposal(t, docsDir, "demo", "requirements.md")

	reasonWithComma := "aligned, no changes: ok"
	if _, stderr, err := executeJournalRecord(t, "--proposal", "demo",
		"--stage", "align", "--action", "skipped", "--by", "flowforge-align",
		"--reason", reasonWithComma); err != nil {
		t.Fatalf("journal record comma reason failed: %v (stderr: %s)", err, stderr)
	}

	reasonWithBrackets := "fix {brace} and [bracket], 中文保留"
	if _, stderr, err := executeJournalRecord(t, "--proposal", "demo",
		"--stage", "design", "--action", "done", "--by", "team [core]",
		"--reason", reasonWithBrackets,
		"--artifacts", "docs/v1[draft].md,docs/{spec}.md"); err != nil {
		t.Fatalf("journal record brackets failed: %v (stderr: %s)", err, stderr)
	}

	path := journalPath(docsDir, "demo")
	events := readJournalEvents(t, path)
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d: %+v", len(events), events)
	}
	if events[0].Reason != reasonWithComma {
		t.Fatalf("comma reason truncated/corrupted: got %q want %q", events[0].Reason, reasonWithComma)
	}
	if events[1].Reason != reasonWithBrackets || events[1].By != "team [core]" {
		t.Fatalf("bracket fields corrupted: got %+v", events[1])
	}
	if len(events[1].Artifacts) != 2 || events[1].Artifacts[0] != "docs/v1[draft].md" || events[1].Artifacts[1] != "docs/{spec}.md" {
		t.Fatalf("bracket artifacts corrupted: got %#v", events[1].Artifacts)
	}
	if diagnostics := journalInvalidEventDiagnostics(t, filepath.Join(docsDir, "proposals")); len(diagnostics) != 0 {
		t.Fatalf("expected 0 journal diagnostics, got %+v", diagnostics)
	}

	// Pre-write validation must reject corrupted candidate content without
	// mutating an existing journal on disk.
	beforeBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	corrupted := "---\nflowforge:\n  schema: 1\n  role: journal\n  events:\n    - {round: 1, action: done, reason: bad, split}\n---\n"
	if err := verifyJournalFrontmatterContent(path, corrupted, &tracker.JournalEvent{Round: 1, Action: "done", Reason: "bad, split"}); err == nil {
		t.Fatalf("expected pre-write content verifier to reject split flow mapping")
	}
	afterBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(beforeBytes) != string(afterBytes) {
		t.Fatalf("journal file changed despite pre-write rejection")
	}
}
