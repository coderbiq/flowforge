package command

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

// journalInitBy is the `by` stamp carried by events that `journal init`
// reconstructs from a proposal's current state (design B5).
const journalInitBy = "journal init"

// journalReasonMaxBytes caps `journal record --reason`: the CLI never carries
// long prose (AGENTS.md core design principle 1), so a journal reason stays a
// short single-line value.
const journalReasonMaxBytes = 500

// newJournalCmd builds the `flowforge journal` command group:
//
//	init   — one repository-level migration that backfills a round-1 journal for
//	         every proposal without one, then sets config journal.migrated.
//	record — appends one whitelist-validated event to a single proposal journal.
//
// Design: docs/proposals/process-execution-gates/design.md (B5) and
// ff-wiki/proposals/cli-deterministic-verification/design.md (2.2).
func newJournalCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "journal",
		Short: "Manage proposal journals",
	}
	cmd.AddCommand(newJournalInitCmd(), newJournalRecordCmd())
	return cmd
}

func newJournalInitCmd() *cobra.Command {
	var (
		force        bool
		reason       string
		proposalName string
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Backfill proposal journals and set the journal migration marker",
		Long: `Reconstruct round-1 journal events for every proposal under docs_dir that
has no journal.md yet (requirements.md → align done, design.md → design done,
issues/ → plan done, all tickets terminal → round-close), stamping each event
with backfill: true and the init run time, then record
config journal.migrated: true (+ migrated_at).

A migrated repository refuses to run again. --force re-runs one proposal
(--proposal <name>) and appends a force-init audit entry with the mandatory
--reason, leaving the migration marker untouched.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runJournalInit(cmd, force, reason, proposalName)
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "re-run one proposal after migration (requires --reason and --proposal)")
	cmd.Flags().StringVar(&reason, "reason", "", "why the init is re-run (required with --force)")
	cmd.Flags().StringVar(&proposalName, "proposal", "", "single proposal to re-run (required with --force)")

	return cmd
}

func runJournalInit(cmd *cobra.Command, force bool, reason, proposalName string) error {
	ts := time.Now().UTC().Format(time.RFC3339)

	svc, err := config.New(".")
	if err != nil {
		return fmt.Errorf("locating project root: %w", err)
	}
	defer func() { _ = svc.Close() }()

	cfg := svc.FileStore().Config()
	proposalsDir := cfg.ProposalsDir(svc.ProjectRoot())

	names, err := listProposals(proposalsDir)
	if err != nil {
		return err
	}

	if force {
		return runJournalInitForce(cmd, cfg, proposalsDir, reason, proposalName, ts)
	}

	if strings.TrimSpace(proposalName) != "" || strings.TrimSpace(reason) != "" {
		return fmt.Errorf("--proposal and --reason are only valid together with --force")
	}
	if cfg.Journal.Migrated {
		printMigratedProposals(cmd, cfg, names)
		return fmt.Errorf("journal migration already ran at %s; re-run a single proposal with --force --proposal <name> --reason <reason>", migratedAt(cfg))
	}

	written, skipped, err := backfillJournals(cmd, proposalsDir, names, ts)
	if err != nil {
		return err
	}

	cfg.Journal.Migrated = true
	cfg.Journal.MigratedAt = ts
	if err := svc.FileStore().Save(); err != nil {
		return fmt.Errorf("saving journal migration marker: %w", err)
	}

	cmd.Printf("journal init: %d journal(s) backfilled, %d already present\n", len(written), len(skipped))
	cmd.Printf("journal.migrated: true (migrated_at %s)\n", ts)
	return nil
}

// runJournalInitForce re-runs the backfill for exactly one proposal and always
// appends a force-init audit entry carrying the mandatory reason. The
// repository migration marker is left untouched (design B5).
func runJournalInitForce(cmd *cobra.Command, cfg *config.Config, proposalsDir, reason, proposalName, ts string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("--force requires a non-empty --reason")
	}
	if strings.ContainsAny(reason, "\r\n") {
		return fmt.Errorf("--reason must be a single line")
	}

	name := strings.TrimSpace(proposalName)
	if name == "" {
		return fmt.Errorf("--force requires --proposal <name>")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("--proposal must be a single proposal directory name, got %q", name)
	}
	if !cfg.Journal.Migrated {
		return fmt.Errorf("repository is not migrated; run `flowforge journal init` without --force")
	}

	dir := filepath.Join(proposalsDir, name)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("proposal %q not found under %s", name, proposalsDir)
	}

	if err := backfillJournal(cmd, dir, name, ts); err != nil {
		return err
	}

	journalPath := filepath.Join(dir, "journal.md")
	if err := appendForceInitEvent(journalPath, reason, ts); err != nil {
		return err
	}
	cmd.Printf("journal init --force: appended force-init entry to %s/journal.md (reason %q)\n", name, reason)
	return nil
}

// journalRecordOptions carries the parsed flags of one `journal record` call.
type journalRecordOptions struct {
	Proposal  string
	Dir       string
	Stage     string
	Action    string
	Round     int
	By        string
	Source    string
	Reason    string
	Artifacts string
	JSON      bool
}

// journalRecordOutput is the `--json` payload of one recorded event.
type journalRecordOutput struct {
	Proposal string               `json:"proposal"`
	Journal  string               `json:"journal"`
	Created  bool                 `json:"created"`
	Event    tracker.JournalEvent `json:"event"`
}

// newJournalRecordCmd builds `flowforge journal record`: one short-argument
// command that appends a whitelist-validated event inside a proposal journal's
// frontmatter, replacing hand-edited journal.md writes (design 2.2).
func newJournalRecordCmd() *cobra.Command {
	var opts journalRecordOptions

	cmd := &cobra.Command{
		Use:   "record",
		Short: "Append one validated event to a proposal journal",
		Long: `Append a single event to <docs_dir>/proposals/<slug>/journal.md without
hand-editing YAML.

The event lands at the end of the frontmatter events list, never outside the
closing ---, never rewriting or deleting a historical line, and never emitting
a duplicate key. A missing journal.md is created as a standard schema v1
skeleton (role: journal, id: <slug>-journal) holding this first event.

The stage/action/source/reason combination is checked with the same whitelist
flowforge check uses, so an invalid combination is refused before anything is
written. ts is stamped in UTC RFC3339 and the round is inferred from the
existing events unless --round is given (round-open opens activeRound+1, every
other action stays on max(1, activeRound)).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runJournalRecord(cmd, opts)
		},
	}

	cmd.Flags().StringVar(&opts.Proposal, "proposal", "", "proposal slug under <docs_dir>/proposals")
	cmd.Flags().StringVar(&opts.Dir, "dir", "", "proposal directory to write into (alternative to --proposal)")
	cmd.Flags().StringVar(&opts.Stage, "stage", "", "stage: align, design, plan, or review")
	cmd.Flags().StringVar(&opts.Action, "action", "", "action: done, skipped, round-open, or round-close")
	cmd.Flags().IntVar(&opts.Round, "round", 0, "journal round (default: inferred from the existing journal)")
	cmd.Flags().StringVar(&opts.By, "by", "", "actor recording the event")
	cmd.Flags().StringVar(&opts.Source, "source", "", "round-open source: user, review, or verification")
	cmd.Flags().StringVar(&opts.Reason, "reason", "", "short reason (required for skipped and round-open, max 500 bytes)")
	cmd.Flags().StringVar(&opts.Artifacts, "artifacts", "", "comma-separated artifact paths the event covers")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "emit the recorded event as JSON on stdout")

	return cmd
}

func runJournalRecord(cmd *cobra.Command, opts journalRecordOptions) error {
	ts := time.Now().UTC().Format(time.RFC3339)

	if len(opts.Reason) > journalReasonMaxBytes {
		return fmt.Errorf("journal record: --reason is %d bytes, over the %d-byte limit; long prose belongs in the proposal files",
			len(opts.Reason), journalReasonMaxBytes)
	}

	dir, proposalName, err := resolveJournalTarget(opts.Proposal, opts.Dir)
	if err != nil {
		return err
	}
	journalPath := filepath.Join(dir, "journal.md")
	exists, err := journalFileExists(journalPath)
	if err != nil {
		return err
	}

	round := opts.Round
	if round <= 0 {
		events, err := journalEventsFromFile(journalPath)
		if err != nil {
			return err
		}
		round = inferJournalRound(events, strings.TrimSpace(opts.Action))
	}

	event := tracker.JournalEvent{
		Round:     round,
		Stage:     strings.TrimSpace(opts.Stage),
		Action:    strings.TrimSpace(opts.Action),
		Ts:        ts,
		By:        strings.TrimSpace(opts.By),
		Reason:    opts.Reason,
		Source:    strings.TrimSpace(opts.Source),
		Artifacts: splitJournalArtifacts(opts.Artifacts),
	}

	// The checker's own whitelist gates the write: an event flowforge check
	// would warn about is refused here, leaving the file untouched.
	if diagnostics := tracker.ValidateJournalEvent(journalPath, event); len(diagnostics) > 0 {
		details := make([]string, 0, len(diagnostics))
		for _, diagnostic := range diagnostics {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s — %s\n", diagnostic.Severity, diagnostic.Code, diagnostic.Message)
			details = append(details, diagnostic.Message)
		}
		return fmt.Errorf("journal record: refusing to write an invalid event to %s: %s", journalPath, strings.Join(details, "; "))
	}

	if err := appendJournalEvent(journalPath, proposalName, event); err != nil {
		return err
	}

	if opts.JSON {
		data, err := json.MarshalIndent(journalRecordOutput{
			Proposal: proposalName,
			Journal:  journalPath,
			Created:  !exists,
			Event:    event,
		}, "", "  ")
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), string(data))
		return nil
	}

	label := event.Action
	if event.Stage != "" {
		label = event.Stage + " " + event.Action
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "journal record: appended %s event (round %d) to %s\n", label, event.Round, journalPath)
	return nil
}

// resolveJournalTarget turns --proposal or --dir into the proposal directory
// and the proposal name used for the skeleton id.
func resolveJournalTarget(proposalName, dir string) (string, string, error) {
	name := strings.TrimSpace(proposalName)
	explicitDir := strings.TrimSpace(dir)

	switch {
	case name != "" && explicitDir != "":
		return "", "", fmt.Errorf("journal record: pass either --proposal <slug> or --dir <proposal-dir>, not both")
	case name == "" && explicitDir == "":
		return "", "", fmt.Errorf("journal record requires --proposal <slug> or --dir <proposal-dir>")
	case explicitDir != "":
		clean := filepath.Clean(explicitDir)
		if info, err := os.Stat(clean); err != nil || !info.IsDir() {
			return "", "", fmt.Errorf("journal record: proposal directory %q not found", explicitDir)
		}
		return clean, filepath.Base(clean), nil
	}

	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", "", fmt.Errorf("journal record: --proposal must be a single proposal directory name, got %q", name)
	}
	proposalsDir, err := config.ResolveProposalsDir(".")
	if err != nil {
		return "", "", err
	}
	target := filepath.Join(proposalsDir, name)
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return "", "", fmt.Errorf("journal record: proposal %q not found under %s", name, proposalsDir)
	}
	return target, name, nil
}

// inferJournalRound picks the round for an event that carries no explicit
// --round: round-open opens the next round, every other action stays on the
// active one, and an empty journal starts at round 1.
func inferJournalRound(events []tracker.JournalEvent, action string) int {
	activeRound := tracker.FoldJournal(events).ActiveRound
	if action == "round-open" {
		return activeRound + 1
	}
	if activeRound < 1 {
		return 1
	}
	return activeRound
}

// splitJournalArtifacts parses the comma-separated --artifacts value.
func splitJournalArtifacts(value string) []string {
	var artifacts []string
	for _, item := range strings.Split(value, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			artifacts = append(artifacts, trimmed)
		}
	}
	return artifacts
}

func backfillJournals(cmd *cobra.Command, proposalsDir string, names []string, ts string) (written, skipped []string, err error) {
	written, skipped = []string{}, []string{}
	for _, name := range names {
		journalPath := filepath.Join(proposalsDir, name, "journal.md")
		exists, err := journalFileExists(journalPath)
		if err != nil {
			return nil, nil, err
		}
		if exists {
			skipped = append(skipped, name)
			cmd.Printf("skip: %s (journal.md already present)\n", name)
			continue
		}
		events, err := journalBackfillEvents(filepath.Join(proposalsDir, name), ts)
		if err != nil {
			return nil, nil, err
		}
		if err := writeJournalFile(journalPath, name, events); err != nil {
			return nil, nil, err
		}
		written = append(written, name)
		cmd.Printf("write: %s (%d backfill event(s))\n", name, len(events))
	}
	return written, skipped, nil
}

func backfillJournal(cmd *cobra.Command, dir, name, ts string) error {
	journalPath := filepath.Join(dir, "journal.md")
	exists, err := journalFileExists(journalPath)
	if err != nil {
		return err
	}
	if exists {
		cmd.Printf("skip: %s (journal.md already present)\n", name)
		return nil
	}
	events, err := journalBackfillEvents(dir, ts)
	if err != nil {
		return err
	}
	if err := writeJournalFile(journalPath, name, events); err != nil {
		return err
	}
	cmd.Printf("write: %s (%d backfill event(s))\n", name, len(events))
	return nil
}

// journalBackfillEvents maps a proposal's current artifacts onto round-1
// events (design B5). The round stays open while any ticket is non-terminal.
func journalBackfillEvents(dir, ts string) ([]tracker.JournalEvent, error) {
	events := []tracker.JournalEvent{}
	if journalArtifactExists(filepath.Join(dir, "requirements.md")) {
		events = append(events, backfillStageEvent("align", ts))
	}
	if journalArtifactExists(filepath.Join(dir, "design.md")) {
		events = append(events, backfillStageEvent("design", ts))
	}

	issuesDir := filepath.Join(dir, "issues")
	info, err := os.Stat(issuesDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat %s: %w", issuesDir, err)
	}
	if err == nil && info.IsDir() {
		events = append(events, backfillStageEvent("plan", ts))
		open, err := hasNonTerminalTicket(issuesDir)
		if err != nil {
			return nil, err
		}
		if open {
			return events, nil
		}
	}

	return append(events, tracker.JournalEvent{
		Round:    1,
		Action:   "round-close",
		Ts:       ts,
		By:       journalInitBy,
		Backfill: true,
	}), nil
}

func backfillStageEvent(stage, ts string) tracker.JournalEvent {
	return tracker.JournalEvent{
		Round:    1,
		Stage:    stage,
		Action:   "done",
		Ts:       ts,
		By:       journalInitBy,
		Backfill: true,
	}
}

func hasNonTerminalTicket(issuesDir string) (bool, error) {
	entries, err := os.ReadDir(issuesDir)
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", issuesDir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		issue, err := tracker.ParseIssueFile(filepath.Join(issuesDir, entry.Name()))
		if err != nil {
			return false, fmt.Errorf("parsing %s: %w", entry.Name(), err)
		}
		if !issue.Status.IsTerminal() {
			return true, nil
		}
	}
	return false, nil
}

func listProposals(proposalsDir string) ([]string, error) {
	entries, err := os.ReadDir(proposalsDir)
	if os.IsNotExist(err) {
		// A repository without proposals still completes its one-shot migration.
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", proposalsDir, err)
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func renderJournalFile(proposalName string, events []tracker.JournalEvent) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("flowforge:\n")
	b.WriteString("  schema: 1\n")
	b.WriteString("  role: journal\n")
	b.WriteString("  id: " + yamlScalar(proposalName+"-journal") + "\n")
	b.WriteString("  events:\n")
	for _, event := range events {
		b.WriteString(journalEventLine("    ", event) + "\n")
	}
	b.WriteString("---\n")
	b.WriteString("# Journal: " + proposalName + "\n")
	return b.String()
}

func writeJournalFile(path, proposalName string, events []tracker.JournalEvent) error {
	content := renderJournalFile(proposalName, events)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// appendForceInitEvent inserts one force-init audit entry (design B5) into an
// existing journal's events list without touching the rest of the file.
func appendForceInitEvent(path, reason, ts string) error {
	proposalName := filepath.Base(filepath.Dir(path))
	return appendJournalEvent(path, proposalName, tracker.JournalEvent{
		Action: "force-init",
		Source: "user",
		Reason: reason,
		Ts:     ts,
	})
}

// appendJournalEvent writes one event into a proposal journal: a missing file
// is created as a standard schema v1 skeleton holding that first event, and an
// existing file receives the entry at the end of its `events:` block, never
// outside the closing `---`, never rewriting or deleting a historical line.
// The rendered content is validated in memory before writing to disk, followed
// by a post-write frontmatter YAML re-read so a malformed insertion can never
// corrupt journal.md (design 2.2).
func appendJournalEvent(path, proposalName string, event tracker.JournalEvent) error {
	exists, err := journalFileExists(path)
	if err != nil {
		return err
	}
	if !exists {
		candidate := renderJournalFile(proposalName, []tracker.JournalEvent{event})
		if err := verifyJournalFrontmatterContent(path, candidate, &event); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(candidate), 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
		return verifyJournalFrontmatter(path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read journal %s: %w", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return fmt.Errorf("journal %s has no frontmatter to append to", path)
	}

	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return fmt.Errorf("journal %s frontmatter is not closed", path)
	}

	eventsIdx := -1
	for i := 1; i < closeIdx; i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "events:") {
			eventsIdx = i
			break
		}
	}
	if eventsIdx < 0 {
		return fmt.Errorf("journal %s frontmatter has no events list", path)
	}

	keyIndent := leadingSpaces(lines[eventsIdx])
	inline := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[eventsIdx]), "events:"))
	if inline != "" && inline != "[]" {
		return fmt.Errorf("journal %s declares its events inline; cannot append safely", path)
	}

	// Walk the events block to its end so the new entry joins the existing
	// sequence at the same indentation.
	itemIndent := keyIndent + 2
	blockEnd := eventsIdx + 1
	for blockEnd < closeIdx {
		line := lines[blockEnd]
		if strings.TrimSpace(line) == "" {
			blockEnd++
			continue
		}
		if leadingSpaces(line) <= keyIndent {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(line), "-") && itemIndent == keyIndent+2 {
			itemIndent = leadingSpaces(line)
		}
		blockEnd++
	}
	if itemIndent <= keyIndent {
		itemIndent = keyIndent + 2
	}

	keyLine := lines[eventsIdx]
	if inline == "[]" {
		keyLine = strings.TrimRight(strings.Replace(keyLine, "[]", "", 1), " \t")
	}
	entry := journalEventLine(strings.Repeat(" ", itemIndent), event)

	updated := make([]string, 0, len(lines)+1)
	updated = append(updated, lines[:eventsIdx]...)
	updated = append(updated, keyLine)
	updated = append(updated, lines[eventsIdx+1:blockEnd]...)
	updated = append(updated, entry)
	updated = append(updated, lines[blockEnd:]...)
	candidate := strings.Join(updated, "\n")

	if err := verifyJournalFrontmatterContent(path, candidate, &event); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(candidate), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return verifyJournalFrontmatter(path)
}

// splitJournalFrontmatter returns the YAML body between the opening and
// closing `---` delimiters of a journal file.
func splitJournalFrontmatter(path, content string) (string, error) {
	text := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", fmt.Errorf("journal %s has no frontmatter", path)
	}
	rest := strings.TrimPrefix(text, "---\n")
	if end := strings.Index(rest, "\n---\n"); end >= 0 {
		return rest[:end], nil
	}
	if trimmed, ok := strings.CutSuffix(rest, "\n---"); ok {
		return trimmed, nil
	}
	return "", fmt.Errorf("journal %s frontmatter is not closed", path)
}

// journalFrontmatter reads a journal file and returns its frontmatter body.
func journalFrontmatter(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read journal %s: %w", path, err)
	}
	return splitJournalFrontmatter(path, string(data))
}

// journalEventsFromFile reads the events already recorded in a journal; a
// missing journal yields no events.
func journalEventsFromFile(path string) ([]tracker.JournalEvent, error) {
	exists, err := journalFileExists(path)
	if err != nil || !exists {
		return nil, err
	}
	frontmatter, err := journalFrontmatter(path)
	if err != nil {
		return nil, err
	}
	var probe struct {
		FlowForge struct {
			Events []tracker.JournalEvent `yaml:"events"`
		} `yaml:"flowforge"`
	}
	if err := yaml.Unmarshal([]byte(frontmatter), &probe); err != nil {
		return nil, fmt.Errorf("parsing %s frontmatter: %w", path, err)
	}
	return probe.FlowForge.Events, nil
}

// verifyJournalFrontmatter re-reads a journal after a write and proves its
// frontmatter still parses as YAML, keeping a malformed insertion from landing
// silently (requirement: the file must parse warning-free afterwards).
func verifyJournalFrontmatter(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("journal self-check failed: read journal %s: %w", path, err)
	}
	return verifyJournalFrontmatterContent(path, string(data), nil)
}

// verifyJournalFrontmatterContent parses candidate journal markdown in memory
// and, when wantLast is non-nil, verifies that the final parsed event matches
// the intended event fields (catching silent YAML flow-mapping splits before
// writing to disk).
func verifyJournalFrontmatterContent(path, content string, wantLast *tracker.JournalEvent) error {
	frontmatter, err := splitJournalFrontmatter(path, content)
	if err != nil {
		return fmt.Errorf("journal self-check failed: %w", err)
	}
	var probe struct {
		FlowForge struct {
			Role   string                 `yaml:"role"`
			Events []tracker.JournalEvent `yaml:"events"`
		} `yaml:"flowforge"`
	}
	if err := yaml.Unmarshal([]byte(frontmatter), &probe); err != nil {
		return fmt.Errorf("journal self-check failed: %s is not valid YAML: %w", path, err)
	}
	if wantLast != nil {
		if len(probe.FlowForge.Events) == 0 {
			return fmt.Errorf("journal self-check failed: %s parsed 0 events after append", path)
		}
		got := probe.FlowForge.Events[len(probe.FlowForge.Events)-1]
		if got.Round != wantLast.Round ||
			got.Stage != wantLast.Stage ||
			got.Action != wantLast.Action ||
			got.Reason != wantLast.Reason ||
			got.Source != wantLast.Source ||
			got.Ts != wantLast.Ts ||
			got.By != wantLast.By ||
			strings.Join(got.Artifacts, "\x00") != strings.Join(wantLast.Artifacts, "\x00") {
			return fmt.Errorf("journal self-check failed: rendered event round-trip mismatch in %s", path)
		}
	}
	return nil
}

// journalEventLine renders one event as a single-line YAML flow mapping that
// carries exactly the fields in play, keeping generated journals readable.
func journalEventLine(indent string, event tracker.JournalEvent) string {
	fields := []string{}
	if event.Round != 0 {
		fields = append(fields, "round: "+strconv.Itoa(event.Round))
	}
	if event.Stage != "" {
		fields = append(fields, "stage: "+event.Stage)
	}
	if event.Action != "" {
		fields = append(fields, "action: "+event.Action)
	}
	if event.Reason != "" {
		fields = append(fields, "reason: "+yamlScalar(event.Reason))
	}
	if event.Source != "" {
		fields = append(fields, "source: "+event.Source)
	}
	if event.Ts != "" {
		fields = append(fields, "ts: "+yamlScalar(event.Ts))
	}
	if event.By != "" {
		fields = append(fields, "by: "+yamlScalar(event.By))
	}
	if len(event.Artifacts) > 0 {
		// Escape every element so a path carrying flow-sequence metacharacters
		// cannot break the single-line mapping (design Conventions).
		quoted := make([]string, 0, len(event.Artifacts))
		for _, artifact := range event.Artifacts {
			quoted = append(quoted, yamlScalar(artifact))
		}
		fields = append(fields, "artifacts: ["+strings.Join(quoted, ", ")+"]")
	}
	if event.Backfill {
		fields = append(fields, "backfill: true")
	}
	return indent + "- {" + strings.Join(fields, ", ") + "}"
}

// yamlScalar renders a single-line YAML scalar safe inside YAML flow
// collections (`{...}` and `[...]`). Block-level yaml.Marshal leaves flow
// indicators like `,`, `[`, `]`, `{`, `}` unquoted, which would silently split
// or break a flow mapping/sequence, so any value containing flow indicators or
// special punctuation is emitted as a double-quoted YAML scalar (preserving
// readable UTF-8).
func yamlScalar(value string) string {
	quoteDouble := func(v string) string {
		node := &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: v,
			Style: yaml.DoubleQuotedStyle,
		}
		data, err := yaml.Marshal(node)
		if err != nil {
			return strconv.Quote(v)
		}
		rendered := strings.TrimSuffix(string(data), "\n")
		if strings.Contains(rendered, "\n") {
			return strconv.Quote(v)
		}
		return rendered
	}
	if value == "" || strings.TrimSpace(value) != value || strings.ContainsAny(value, ",[]{}?:&*!|>'\"%@`#\n\r\t") {
		return quoteDouble(value)
	}
	data, err := yaml.Marshal(value)
	if err != nil {
		return quoteDouble(value)
	}
	rendered := strings.TrimSuffix(string(data), "\n")
	if strings.ContainsAny(rendered, ",[]{}\n\r") {
		return quoteDouble(value)
	}
	return rendered
}

func printMigratedProposals(cmd *cobra.Command, cfg *config.Config, names []string) {
	cmd.Printf("repository already migrated at %s\n", migratedAt(cfg))
	if len(names) == 0 {
		cmd.Printf("proposals (0): none\n")
		return
	}
	cmd.Printf("proposals (%d):\n", len(names))
	for _, name := range names {
		cmd.Printf("  - %s\n", name)
	}
}

func migratedAt(cfg *config.Config) string {
	if strings.TrimSpace(cfg.Journal.MigratedAt) == "" {
		return "(timestamp not recorded)"
	}
	return cfg.Journal.MigratedAt
}

func journalFileExists(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	return true, nil
}

// journalArtifactExists reports whether a proposal artifact is present; a
// stat error other than not-exist is folded into "absent" because the caller
// only needs the existence bit to pick backfill events.
func journalArtifactExists(path string) bool {
	exists, err := journalFileExists(path)
	return err == nil && exists
}

func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}
