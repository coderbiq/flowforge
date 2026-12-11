package tracker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type ArtifactRole string

const (
	RoleUnknown     ArtifactRole = "unknown"
	RoleRequirement ArtifactRole = "requirement"
	RoleDesign      ArtifactRole = "design"
	RoleSpec        ArtifactRole = "spec"
	RoleTicket      ArtifactRole = "ticket"
	RoleEvidence    ArtifactRole = "evidence"
	RoleResearch    ArtifactRole = "research"
	RoleMap         ArtifactRole = "map"
	RoleJournal     ArtifactRole = "journal"
)

type DiagnosticCode string
type DiagnosticSeverity string

const (
	SeverityWarning DiagnosticSeverity = "warning"
	SeverityGap     DiagnosticSeverity = "gap"
	SeverityBlocker DiagnosticSeverity = "blocker"

	DiagnosticLegacyMetadata              DiagnosticCode = "legacy-metadata"
	DiagnosticInvalidFrontmatter          DiagnosticCode = "invalid-frontmatter"
	DiagnosticUnsupportedSchema           DiagnosticCode = "unsupported-schema"
	DiagnosticMissingMetadata             DiagnosticCode = "missing-required-metadata"
	DiagnosticInvalidMetadata             DiagnosticCode = "invalid-metadata"
	DiagnosticRoleLocation                DiagnosticCode = "role-location-conflict"
	DiagnosticDuplicateIdentity           DiagnosticCode = "duplicate-semantic-id"
	DiagnosticMissingAuthority            DiagnosticCode = "missing-authority"
	DiagnosticUpstreamChanged             DiagnosticCode = "upstream-changed"
	DiagnosticFutureRevision              DiagnosticCode = "future-consumed-revision"
	DiagnosticMissingHumanLink            DiagnosticCode = "missing-human-link"
	DiagnosticInvalidOpenItem             DiagnosticCode = "invalid-open-item"
	DiagnosticInvalidWaiver               DiagnosticCode = "invalid-waiver"
	DiagnosticStaleWaiver                 DiagnosticCode = "stale-waiver"
	DiagnosticMissingAnchor               DiagnosticCode = "missing-anchor"
	DiagnosticUntrackedLink               DiagnosticCode = "untracked-upstream"
	DiagnosticMissingEvidence             DiagnosticCode = "missing-completion-evidence"
	DiagnosticExecutionContractIncomplete DiagnosticCode = "execution-contract-incomplete"
	DiagnosticBlockedEvidencePresent      DiagnosticCode = "blocked-evidence-present"
	DiagnosticEvidenceMissing             DiagnosticCode = "evidence-missing"
	DiagnosticEvidenceIncomplete          DiagnosticCode = "evidence-incomplete"
	DiagnosticEvidenceExitNonzero         DiagnosticCode = "evidence-exit-nonzero"
	DiagnosticEvidenceArtifactMissing     DiagnosticCode = "evidence-artifact-missing"
	DiagnosticEvidenceRepeatFailure       DiagnosticCode = "evidence-repeat-failure"
	DiagnosticDanglingRepairReference     DiagnosticCode = "dangling-repair-reference"
	DiagnosticMissingReciprocalRepair     DiagnosticCode = "missing-reciprocal-repair"
	DiagnosticJournalInvalidEvent         DiagnosticCode = "journal-invalid-event"
	DiagnosticJournalMissing              DiagnosticCode = "journal-missing"
	DiagnosticJournalStageIncomplete      DiagnosticCode = "journal-stage-incomplete"
	DiagnosticStandardsMarkerMissing      DiagnosticCode = "standards-marker-missing"
	DiagnosticStandardsPending            DiagnosticCode = "standards-pending"
	DiagnosticStandardsClausesMissing     DiagnosticCode = "standards-clauses-missing"
	DiagnosticRoadmapDeadLink             DiagnosticCode = "roadmap-dead-link"
	DiagnosticReviewRoundCap              DiagnosticCode = "review-round-cap"
	DiagnosticRound0RecheckCap            DiagnosticCode = "round0-recheck-cap"
	DiagnosticFixChangeSprawl             DiagnosticCode = "fix-change-sprawl"
	DiagnosticFixChangeCap                DiagnosticCode = "fix-change-cap"
	DiagnosticTicketBatchSprawl           DiagnosticCode = "ticket-batch-sprawl"
	DiagnosticVerificationArtifactBloat   DiagnosticCode = "verification-artifact-bloat"
)

type Diagnostic struct {
	Code     DiagnosticCode     `json:"code"`
	Severity DiagnosticSeverity `json:"severity"`
	Artifact string             `json:"artifact"`
	Area     string             `json:"area,omitempty"`
	Message  string             `json:"message"`
	Source   SourceLocation     `json:"source"`
	Waiver   *AppliedWaiver     `json:"waiver,omitempty"`
}

type AppliedWaiver struct {
	Reason string `json:"reason"`
}
type AuthorityArea struct {
	Revision int    `yaml:"revision" json:"revision"`
	Anchor   string `yaml:"anchor" json:"anchor"`
}
type OpenItem struct {
	ID         string             `yaml:"id"`
	Diagnostic DiagnosticCode     `yaml:"diagnostic"`
	Severity   DiagnosticSeverity `yaml:"severity"`
	Affects    []string           `yaml:"affects"`
	Anchor     string             `yaml:"anchor"`
}
type Waiver struct {
	Diagnostic DiagnosticCode `yaml:"diagnostic"`
	Target     string         `yaml:"target"`
	Reason     string         `yaml:"reason"`
}
type authorityRef struct {
	artifact *Artifact
	revision int
}

type SourceLocation struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

type Artifact struct {
	Path       string                    `json:"path"`
	Role       ArtifactRole              `json:"role"`
	Schema     int                       `json:"schema,omitempty"`
	ID         string                    `json:"id,omitempty"`
	Revision   int                       `json:"revision,omitempty"`
	Executable bool                      `json:"executable"`
	Ticket     *Issue                    `json:"ticket,omitempty"`
	Feature    string                    `json:"feature"`
	Areas      map[string]AuthorityArea  `json:"areas,omitempty"`
	Consumes   map[string]map[string]int `json:"consumes,omitempty"`
	OpenItems  []OpenItem                `json:"open_items,omitempty"`
	Waivers    []Waiver                  `json:"waivers,omitempty"`
	Journal    *JournalState             `json:"journal,omitempty"`
	Body       string                    `json:"-"`

	journalEvents []JournalEvent
}

type Catalog struct {
	Artifacts   []*Artifact  `json:"artifacts"`
	Tickets     []*Issue     `json:"tickets"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

func (c *Catalog) ExecutableTickets() []*Issue {
	return append([]*Issue(nil), c.Tickets...)
}

func (c *Catalog) validateRepairReferences() {
	byID := make(map[string]*Issue)
	for _, t := range c.Tickets {
		byID[issueKey(t)] = t
		if _, ok := byID[t.ID]; !ok {
			byID[t.ID] = t
		}
	}
	repairTargets := make(map[string]bool)
	for _, t := range c.Tickets {
		if t.RepairOf == "" {
			continue
		}
		target, ok := byID[t.RepairOf]
		if !ok {
			c.Diagnostics = append(c.Diagnostics, Diagnostic{
				Code:     DiagnosticDanglingRepairReference,
				Severity: SeverityWarning,
				Artifact: t.FilePath,
				Message:  "Repair of: references a non-existent ticket " + t.RepairOf,
				Source:   SourceLocation{Path: t.FilePath},
			})
			continue
		}
		repairTargets[issueKey(target)] = true
	}
	for _, t := range c.Tickets {
		if t.Status != StatusNeedsRepair {
			continue
		}
		if !repairTargets[issueKey(t)] {
			c.Diagnostics = append(c.Diagnostics, Diagnostic{
				Code:     DiagnosticMissingReciprocalRepair,
				Severity: SeverityWarning,
				Artifact: t.FilePath,
				Message:  "needs-repair ticket has no reciprocal Repair of: reference",
				Source:   SourceLocation{Path: t.FilePath},
			})
		}
	}
}

type catalogEnvelope struct {
	FlowForge catalogMetadata `yaml:"flowforge"`
}

type catalogMetadata struct {
	Schema    int                       `yaml:"schema"`
	Role      ArtifactRole              `yaml:"role"`
	ID        string                    `yaml:"id"`
	Revision  int                       `yaml:"revision"`
	Areas     map[string]AuthorityArea  `yaml:"areas"`
	Consumes  map[string]map[string]int `yaml:"consumes"`
	OpenItems []OpenItem                `yaml:"open_items"`
	Waivers   []Waiver                  `yaml:"waivers"`
	Events    []JournalEvent            `yaml:"events"`
}

func DiscoverArtifacts(root string) (*Catalog, error) {
	return DiscoverArtifactsWithConfig(root, Options{})
}

// DiscoverArtifactsWithConfig walks proposal artifacts with discovery
// options (evidence exemptions) applied.
func DiscoverArtifactsWithConfig(root string, opts Options) (*Catalog, error) {
	catalog := &Catalog{Artifacts: []*Artifact{}, Tickets: []*Issue{}, Diagnostics: []Diagnostic{}}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return catalog, nil
	}

	exempt := make(map[string]bool, len(opts.ExemptProposals))
	for _, name := range opts.ExemptProposals {
		exempt[name] = true
	}
	standardsExempt := make(map[string]bool, len(opts.StandardsExemptProposals))
	for _, name := range opts.StandardsExemptProposals {
		standardsExempt[name] = true
	}
	artifactBase := resolveArtifactBase(root)

	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		artifact, diagnostics, err := discoverArtifact(path)
		if err != nil {
			return err
		}
		if artifact.Executable && !exempt[featureForPath(path)] {
			diagnostics = append(diagnostics, discoverEvidenceDiagnostics(artifactBase, path, artifact.Body)...)
		}
		if artifact.Executable && !standardsExempt[featureForPath(path)] {
			diagnostics = append(diagnostics, discoverStandardsDiagnostics(path, artifact.Body, artifact.Ticket.Status.IsTerminal())...)
		}
		if artifact.Executable && artifact.Ticket != nil {
			diagnostics = append(diagnostics, discoverConvergenceDiagnostics(path, artifact.Body, artifact.Ticket.Status, opts)...)
		}
		if artifact.Role == RoleJournal {
			diagnostics = append(diagnostics, discoverJournalDiagnostics(path, artifact.journalEvents)...)
		}
		catalog.Artifacts = append(catalog.Artifacts, artifact)
		if artifact.Executable && artifact.Ticket != nil {
			catalog.Tickets = append(catalog.Tickets, artifact.Ticket)
		}
		catalog.Diagnostics = append(catalog.Diagnostics, diagnostics...)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk proposal artifacts: %w", err)
	}

	sort.Slice(catalog.Artifacts, func(i, j int) bool { return catalog.Artifacts[i].Path < catalog.Artifacts[j].Path })
	catalog.Diagnostics = append(catalog.Diagnostics, discoverStageGateDiagnostics(catalog, opts)...)
	catalog.buildSemanticDiagnostics(standardsExempt)
	catalog.Diagnostics = append(catalog.Diagnostics, discoverRoadmapDeadLinkDiagnostics(root)...)
	catalog.validateRepairReferences()
	catalog.Diagnostics = append(catalog.Diagnostics, discoverProposalBloatDiagnostics(root, opts)...)
	catalog.Diagnostics = append(catalog.Diagnostics, discoverBatchSprawlDiagnostics(root, catalog, opts)...)
	return catalog, nil
}

func discoverArtifact(path string) (*Artifact, []Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read artifact %s: %w", path, err)
	}

	inIssues := filepath.Base(filepath.Dir(path)) == "issues"
	frontmatter, body, hasFrontmatter := splitFrontmatter(data)
	hasOpening := strings.HasPrefix(string(data), "---\n") || strings.HasPrefix(string(data), "---\r\n")
	artifact := &Artifact{Path: path, Role: RoleUnknown, Feature: featureForPath(path), Body: string(body)}
	diagnostics := []Diagnostic{}

	if hasOpening && !hasFrontmatter {
		diagnostics = append(diagnostics, warning(DiagnosticInvalidFrontmatter, path, "FlowForge frontmatter is not closed by a delimiter line"))
		if inIssues {
			artifact.Role = RoleTicket
		}
	} else if hasFrontmatter {
		var envelope catalogEnvelope
		if err := yaml.Unmarshal(frontmatter, &envelope); err != nil {
			diagnostics = append(diagnostics, warning(DiagnosticInvalidFrontmatter, path, "FlowForge frontmatter is invalid"))
			if inIssues {
				artifact.Role = RoleTicket
			}
		} else {
			metadata := envelope.FlowForge
			artifact.Schema, artifact.Role, artifact.ID, artifact.Revision = metadata.Schema, metadata.Role, metadata.ID, metadata.Revision
			artifact.Areas, artifact.Consumes, artifact.OpenItems, artifact.Waivers = metadata.Areas, metadata.Consumes, metadata.OpenItems, metadata.Waivers
			artifact.journalEvents = metadata.Events
			if metadata.Role == RoleJournal {
				state := FoldJournal(metadata.Events)
				artifact.Journal = &state
			}
			if metadata.Schema == 0 || metadata.Role == "" {
				diagnostics = append(diagnostics, warning(DiagnosticMissingMetadata, path, "FlowForge schema and role are required"))
				if inIssues {
					artifact.Role = RoleTicket
				}
			} else if metadata.Schema < 0 || !validRole(metadata.Role) {
				diagnostics = append(diagnostics, warning(DiagnosticInvalidMetadata, path, "FlowForge schema or role is invalid"))
				artifact.Role = RoleUnknown
			}
			if metadata.Schema > 1 {
				diagnostics = append(diagnostics, warning(DiagnosticUnsupportedSchema, path, "FlowForge schema is newer than this CLI understands"))
			}
		}
	} else if inIssues {
		artifact.Role = RoleTicket
		diagnostics = append(diagnostics, warning(DiagnosticLegacyMetadata, path, "Legacy ticket has no FlowForge metadata"))
	} else if filepath.Base(path) == "spec.md" {
		artifact.Role = RoleSpec
	}

	if inIssues && artifact.Role != RoleTicket {
		diagnostics = append(diagnostics, warning(DiagnosticRoleLocation, path, "Non-ticket artifact under issues is not executable"))
	} else if !inIssues && artifact.Role == RoleTicket {
		diagnostics = append(diagnostics, warning(DiagnosticRoleLocation, path, "Ticket outside issues is not executable"))
	} else if inIssues && artifact.Role == RoleTicket {
		issue, err := parseIssueData(path, data)
		if err != nil {
			return nil, nil, err
		}
		artifact.Executable, artifact.Ticket = true, issue
		if issue.Status == StatusClosed && !hasCompletionEvidence(issue.Body) {
			diagnostics = append(diagnostics, warning(DiagnosticMissingEvidence, path, "Closed ticket has no observable completion evidence"))
		}
		if artifact.Schema > 0 && issue.Status.IsExecutable() && !hasCompleteExecutionContract(issue.Body) {
			diagnostics = append(diagnostics, Diagnostic{
				Code:     DiagnosticExecutionContractIncomplete,
				Severity: SeverityGap,
				Artifact: path,
				Message:  "Open ticket is missing a complete machine execution contract",
				Source:   SourceLocation{Path: path},
			})
		}
		if issue.Status.IsExecutable() && blockedEvidenceHeading.MatchString(issue.Body) {
			diagnostics = append(diagnostics, warning(DiagnosticBlockedEvidencePresent, path, "Open ticket carries blocked evidence; run flowforge-refine-ticket to consume it before redispatch"))
		}
	}

	return artifact, diagnostics, nil
}

var markdownHeading = regexp.MustCompile(`(?m)^#{2,6}\s+(.+?)\s*$`)

var (
	executionDetailHeading   = regexp.MustCompile(`(?mi)^##\s+Execution detail\s*$`)
	blockedEvidenceHeading   = regexp.MustCompile(`(?mi)^##\s+Blocked evidence\s*$`)
	executionDetailBoundary  = regexp.MustCompile(`(?m)^#{1,2}\s+`)
	executionContractHeading = regexp.MustCompile(`(?m)^#{1,3}\s+`)
	executionTaskPlaceholder = regexp.MustCompile(`(?m)^\s*[-*]\s+\[[ xX]\]\s*`)
)

var executionContractSections = []string{
	"Verified contracts",
	"Execution scenarios",
	"Expected tests",
	"Generated artifacts",
	"Conventions",
}

var executionContractSectionHeadings = func() []*regexp.Regexp {
	hs := make([]*regexp.Regexp, len(executionContractSections))
	for i, section := range executionContractSections {
		hs[i] = regexp.MustCompile(`(?mi)^###\s+` + regexp.QuoteMeta(section) + `\s*$`)
	}
	return hs
}()

func hasCompleteExecutionContract(body string) bool {
	detailLocation := executionDetailHeading.FindStringIndex(body)
	if detailLocation == nil {
		return false
	}
	detail := body[detailLocation[1]:]
	if boundary := executionDetailBoundary.FindStringIndex(detail); boundary != nil {
		detail = detail[:boundary[0]]
	}
	for _, heading := range executionContractSectionHeadings {
		location := heading.FindStringIndex(detail)
		if location == nil {
			return false
		}
		content := detail[location[1]:]
		if next := executionContractHeading.FindStringIndex(content); next != nil {
			content = content[:next[0]]
		}
		if isExecutionContractPlaceholder(content) {
			return false
		}
	}
	return true
}

func isExecutionContractPlaceholder(content string) bool {
	normalized := strings.ToLower(strings.TrimSpace(content))
	normalized = executionTaskPlaceholder.ReplaceAllString(normalized, "")
	normalized = strings.Trim(normalized, "-*_` \t\r\n")
	if normalized == "" {
		return true
	}
	switch normalized {
	case "todo", "tbd", "tba", "placeholder", "fill in", "to be completed", "n/a", "not applicable":
		return true
	}
	return strings.HasPrefix(normalized, "<") && strings.HasSuffix(normalized, ">")
}

func hasCompletionEvidence(body string) bool {
	matches := markdownHeading.FindAllStringSubmatchIndex(body, -1)
	for i, match := range matches {
		title := strings.TrimSpace(body[match[2]:match[3]])
		if !strings.EqualFold(title, "Completion evidence") {
			continue
		}
		end := len(body)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		if strings.TrimSpace(body[match[1]:end]) != "" {
			return true
		}
	}
	return false
}

func featureForPath(path string) string {
	dir := filepath.Dir(path)
	if filepath.Base(dir) == "issues" || filepath.Base(dir) == "evidence" || filepath.Base(dir) == "design" {
		dir = filepath.Dir(dir)
	}
	return filepath.Base(dir)
}

func warning(code DiagnosticCode, path, message string) Diagnostic {
	return Diagnostic{Code: code, Severity: SeverityWarning, Artifact: path, Message: message, Source: SourceLocation{Path: path}}
}

func validRole(role ArtifactRole) bool {
	switch role {
	case RoleRequirement, RoleDesign, RoleSpec, RoleTicket, RoleEvidence, RoleResearch, RoleMap, RoleJournal:
		return true
	default:
		return false
	}
}
